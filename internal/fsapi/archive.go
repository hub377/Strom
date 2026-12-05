package fsapi

// Archive virtual file system (DESIGN 9.2): "<archive>!/<inner path>".
// Archives are read-only. Indexes are parsed once and cached (LRU) keyed by
// path + size + mtime.

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// archMaxEntries caps the members of one archive (variable for tests).
var archMaxEntries = 200000

const (
	archMaxFileSize = int64(4) << 30
	archMemLimit    = 64 << 20
	archCacheSize   = 8
)

const (
	fmtZip    = "zip"
	fmtTar    = "tar"
	fmtBsdtar = "bsdtar"
)

// ReadOnlyMsg is the error for mutations targeting a path inside an archive.
const ReadOnlyMsg = "Archive is read-only"

func errReadOnly() error { return withCode(CodeReadOnly, badRequest(ReadOnlyMsg)) }

func errUnsupportedArchive(name string) error {
	return &httpError{http.StatusUnsupportedMediaType, "Archive format is not supported: " + name}
}

func errArchive(err error) error {
	var he *httpError
	if errors.As(err, &he) || errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
		return err
	}
	return badRequest("Can't read the archive: %v", err)
}

var (
	stdArchiveSuffixes    = []string{".zip", ".jar", ".tar", ".tgz", ".tar.gz", ".tbz2", ".tbz", ".tar.bz2"}
	bsdtarArchiveSuffixes = []string{".7z", ".rar", ".xz", ".txz", ".iso", ".cpio"} // .tar.xz ends in .xz
	archiveExts           = map[string]bool{"zip": true, "jar": true, "tar": true, "tgz": true, "gz": true,
		"tbz2": true, "tbz": true, "bz2": true, "7z": true, "rar": true, "xz": true, "txz": true, "iso": true, "cpio": true}
)

// archiveFormatOf classifies a file name. needsBsdtar is true for formats
// only readable through bsdtar.
func archiveFormatOf(name string) (format string, needsBsdtar bool) {
	l := strings.ToLower(name)
	for _, s := range stdArchiveSuffixes {
		if strings.HasSuffix(l, s) && len(l) > len(s) {
			if s == ".zip" || s == ".jar" {
				return fmtZip, false
			}
			return fmtTar, false
		}
	}
	for _, s := range bsdtarArchiveSuffixes {
		if strings.HasSuffix(l, s) && len(l) > len(s) {
			return fmtBsdtar, true
		}
	}
	return "", false
}

// supportedArchive returns the usable format for name ("" if none).
func supportedArchive(name string) string {
	f, nb := archiveFormatOf(name)
	if nb && bsdtarPath() == "" {
		return ""
	}
	return f
}

// isArchiveEntry is a cheap check used by directory listings.
func isArchiveEntry(name, ext string) bool {
	return archiveExts[ext] && supportedArchive(name) != ""
}

// ---------------------------------------------------------------- paths

type archRef struct {
	Archive string // real path of the archive file
	Inner   string // inner path without leading/trailing slash; "" = root
	Format  string
}

// parseArchivePath splits a virtual path. virtual is false for ordinary
// paths. Candidates are "!/" occurrences (and a trailing "!", since cleaned
// paths lose the final slash) scanned left to right; the first prefix that
// is an existing regular file wins. If that file is not a usable archive the
// error is 415.
func parseArchivePath(p string) (ref archRef, virtual bool, err error) {
	if !strings.Contains(p, "!") {
		return ref, false, nil
	}
	for i := 1; i < len(p); i++ {
		if p[i] != '!' || (i+1 < len(p) && p[i+1] != '/') {
			continue
		}
		prefix := p[:i]
		fi, serr := os.Stat(prefix)
		if serr != nil || !fi.Mode().IsRegular() {
			continue
		}
		ref = archRef{Archive: prefix, Inner: strings.Trim(p[i+1:], "/")}
		ref.Format = supportedArchive(prefix)
		if ref.Format == "" {
			return ref, true, errUnsupportedArchive(filepath.Base(prefix))
		}
		return ref, true, nil
	}
	return ref, false, nil
}

// isVirtualPath reports whether p points inside an archive (supported or not).
func isVirtualPath(p string) bool {
	_, v, _ := parseArchivePath(p)
	return v
}

// guardWritable rejects mutations of paths inside archives.
func guardWritable(p string) error {
	if isVirtualPath(p) {
		return errReadOnly()
	}
	return nil
}

func archVPath(archive, inner string) string { return archive + "!/" + inner }

// normalizeMemberName validates and cleans an archive member name. ok is
// false for the root itself ("./"); unsafe is true for absolute names,
// names with ".." components or NUL bytes (zip-slip).
func normalizeMemberName(name string, backslash bool) (clean string, ok, unsafe bool) {
	if backslash {
		name = strings.ReplaceAll(name, "\\", "/")
	}
	if strings.ContainsRune(name, 0) || strings.HasPrefix(name, "/") ||
		(len(name) >= 2 && name[1] == ':' && strings.Contains(name, "/")) {
		return "", false, true
	}
	parts := strings.Split(name, "/")
	out := parts[:0]
	for _, s := range parts {
		switch s {
		case "", ".":
			continue
		case "..":
			return "", false, true
		}
		out = append(out, s)
	}
	if len(out) == 0 {
		return "", false, false
	}
	return strings.Join(out, "/"), true, false
}

// cp437 maps bytes 0x80-0xFF of IBM code page 437 to Unicode.
var cp437 = []rune("ÇüéâäàåçêëèïîìÄÅÉæÆôöòûùÿÖÜ¢£¥₧ƒáíóúñÑªº¿⌐¬½¼¡«»░▒▓│┤╡╢╖╕╣║╗╝╜╛┐└┴┬├─┼╞╟╚╔╩╦╠═╬╧╨╤╥╙╘╒╓╫╪┘┌█▄▌▐▀αßΓπΣσµτΦΘΩδ∞φε∩≡±≥≤⌠⌡÷≈°∙·√ⁿ²■ ")

func decodeCP437(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x80 {
			b.WriteByte(c)
		} else {
			b.WriteRune(cp437[c-0x80])
		}
	}
	return b.String()
}

// ---------------------------------------------------------------- index

type archNode struct {
	name     string
	inner    string // "" for root
	isDir    bool
	isLink   bool
	size     int64
	mtime    time.Time
	mode     fs.FileMode
	link     string // symlink target
	hardlink string // tar hard link: inner path of the target
	ord      int    // member ordinal; -1 = synthesized directory
	zf       *zip.File
	children map[string]*archNode
}

func (n *archNode) hidden() bool {
	return strings.HasPrefix(n.name, ".") || n.inner == "__MACOSX" || strings.HasPrefix(n.inner, "__MACOSX/")
}

type archIndex struct {
	ref   archRef // Archive + Format (Inner unused)
	size  int64
	mtime time.Time
	root  *archNode
	nodes map[string]*archNode
	file  *os.File // zip only: kept open for ReaderAt access
	// Skipped counts unsafe member names that were dropped.
	skipped int

	mu      sync.Mutex
	refs    int
	evicted bool
}

func newArchIndex(ref archRef, fi os.FileInfo) *archIndex {
	ix := &archIndex{ref: archRef{Archive: ref.Archive, Format: ref.Format}, size: fi.Size(), mtime: fi.ModTime(),
		nodes: map[string]*archNode{}}
	ix.root = &archNode{isDir: true, ord: -1, mtime: fi.ModTime(), mode: fs.ModeDir | 0o755, children: map[string]*archNode{}}
	ix.nodes[""] = ix.root
	return ix
}

func (ix *archIndex) acquire() {
	ix.mu.Lock()
	ix.refs++
	ix.mu.Unlock()
}

func (ix *archIndex) release() {
	ix.mu.Lock()
	ix.refs--
	closeNow := ix.evicted && ix.refs <= 0
	ix.mu.Unlock()
	if closeNow && ix.file != nil {
		ix.file.Close()
	}
}

func (ix *archIndex) evict() {
	ix.mu.Lock()
	ix.evicted = true
	closeNow := ix.refs <= 0
	ix.mu.Unlock()
	if closeNow && ix.file != nil {
		ix.file.Close()
	}
}

func (ix *archIndex) ensureDir(dir string) *archNode {
	if dir == "" || dir == "." {
		return ix.root
	}
	if n, ok := ix.nodes[dir]; ok {
		if !n.isDir {
			return nil
		}
		return n
	}
	parent := ix.ensureDir(path.Dir(dir))
	if parent == nil {
		return nil
	}
	n := &archNode{name: path.Base(dir), inner: dir, isDir: true, ord: -1, mtime: ix.mtime,
		mode: fs.ModeDir | 0o755, children: map[string]*archNode{}}
	parent.children[n.name] = n
	ix.nodes[dir] = n
	return n
}

// add inserts n (inner already normalized). Conflicting kinds are dropped;
// for duplicate names the later member wins.
func (ix *archIndex) add(n *archNode) {
	parent := ix.ensureDir(path.Dir(n.inner))
	if parent == nil {
		return
	}
	n.name = path.Base(n.inner)
	if ex := parent.children[n.name]; ex != nil {
		if ex.isDir && n.isDir {
			ex.mtime, ex.mode, ex.ord, ex.zf = n.mtime, n.mode, n.ord, n.zf
			return
		}
		if ex.isDir != n.isDir {
			return
		}
	}
	if n.isDir {
		n.children = map[string]*archNode{}
		n.size = 0
	}
	parent.children[n.name] = n
	ix.nodes[n.inner] = n
}

func (ix *archIndex) vpath(n *archNode) string { return archVPath(ix.ref.Archive, n.inner) }

func (ix *archIndex) entry(n *archNode) Entry {
	e := Entry{Name: n.name, Path: ix.vpath(n), IsDir: n.isDir, IsSymlink: n.isLink, Hidden: n.hidden(),
		Size: n.size, Ext: extOf(n.name)}
	if !n.mtime.IsZero() {
		e.Mtime = n.mtime.UnixMilli()
	}
	if n == ix.root {
		e.Name = filepath.Base(ix.ref.Archive)
	}
	if n.isDir {
		e.Ext, e.Size, e.Kind = "", 0, kindFolder
	} else {
		e.Kind = kindFor(e.Ext, false, false)
	}
	return e
}

// walk visits n and its descendants (parents before children); returning
// false from fn skips a node's children.
func (n *archNode) walk(fn func(*archNode) bool) {
	if !fn(n) {
		return
	}
	for _, c := range n.children {
		c.walk(fn)
	}
}

// ---------------------------------------------------------------- parsing

func parseArchive(ref archRef, fi os.FileInfo) (*archIndex, error) {
	ix := newArchIndex(ref, fi)
	var err error
	switch ref.Format {
	case fmtZip:
		err = ix.parseZip()
	case fmtTar:
		err = ix.parseTar()
	case fmtBsdtar:
		err = ix.parseBsdtar()
	default:
		err = errUnsupportedArchive(filepath.Base(ref.Archive))
	}
	if err != nil {
		if ix.file != nil {
			ix.file.Close()
		}
		return nil, errArchive(err)
	}
	return ix, nil
}

func errTooManyEntries() error {
	return badRequest("The archive contains too many items (max. %d)", archMaxEntries)
}

func (ix *archIndex) parseZip() error {
	f, err := os.Open(ix.ref.Archive)
	if err != nil {
		return err
	}
	ix.file = f
	zr, err := zip.NewReader(f, ix.size)
	if err != nil {
		return err
	}
	if len(zr.File) > archMaxEntries {
		return errTooManyEntries()
	}
	for i, zf := range zr.File {
		name := zf.Name
		if !utf8.ValidString(name) {
			name = decodeCP437(name)
		}
		inner, ok, unsafe := normalizeMemberName(name, true)
		if unsafe {
			ix.skipped++
		}
		if !ok {
			continue
		}
		mode := zf.Mode()
		mt := zf.Modified
		if mt.IsZero() {
			mt = zf.ModTime()
		}
		if mt.Location() == time.UTC { // MS-DOS time only: it is local time
			mt = time.Date(mt.Year(), mt.Month(), mt.Day(), mt.Hour(), mt.Minute(), mt.Second(), 0, time.Local)
		}
		n := &archNode{inner: inner, isDir: strings.HasSuffix(zf.Name, "/") || mode.IsDir(),
			size: int64(zf.UncompressedSize64), mtime: mt, mode: mode, ord: i, zf: zf}
		if !n.isDir && mode&fs.ModeSymlink != 0 {
			n.isLink = true
			n.size = 0
			if zf.UncompressedSize64 < 4096 {
				if rc, err := zf.Open(); err == nil {
					b, _ := io.ReadAll(io.LimitReader(rc, 4096))
					rc.Close()
					n.link = string(b)
				}
			}
		}
		ix.add(n)
	}
	return nil
}

var xzMagic = []byte{0xFD, '7', 'z', 'X', 'Z', 0}

// openTarStream opens a (possibly gzip/bzip2 compressed) tar file. The
// compression is sniffed from the magic bytes, not the extension.
func openTarStream(p string) (*tar.Reader, func(), error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, nil, err
	}
	br := bufio.NewReaderSize(f, 64<<10)
	magic, _ := br.Peek(6)
	var r io.Reader = br
	switch {
	case len(magic) >= 2 && magic[0] == 0x1f && magic[1] == 0x8b:
		gz, err := gzip.NewReader(br)
		if err != nil {
			f.Close()
			return nil, nil, err
		}
		r = gz
	case bytes.HasPrefix(magic, []byte("BZh")):
		r = bzip2.NewReader(br)
	case bytes.Equal(magic, xzMagic):
		f.Close()
		return nil, nil, errUnsupportedArchive(filepath.Base(p) + " (xz)")
	}
	return tar.NewReader(r), func() { f.Close() }, nil
}

func (ix *archIndex) parseTar() error {
	tr, closeFn, err := openTarStream(ix.ref.Archive)
	if err != nil {
		return err
	}
	defer closeFn()
	var hardlinks []*archNode
	for ord := 0; ; ord++ {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if ord >= archMaxEntries {
			return errTooManyEntries()
		}
		inner, ok, unsafe := normalizeMemberName(hdr.Name, false)
		if unsafe {
			ix.skipped++
		}
		if !ok {
			continue
		}
		n := &archNode{inner: inner, size: hdr.Size, mtime: hdr.ModTime, mode: hdr.FileInfo().Mode(), ord: ord}
		switch hdr.Typeflag {
		case tar.TypeDir:
			n.isDir = true
		case tar.TypeReg, tar.TypeGNUSparse:
		case tar.TypeSymlink:
			n.isLink, n.link, n.size = true, hdr.Linkname, 0
		case tar.TypeLink:
			target, ok, _ := normalizeMemberName(hdr.Linkname, false)
			if !ok {
				continue
			}
			n.hardlink = target
			hardlinks = append(hardlinks, n)
		default:
			continue
		}
		ix.add(n)
	}
	for _, n := range hardlinks {
		if t := ix.nodes[n.hardlink]; t != nil && !t.isDir && !t.isLink {
			n.size = t.size
		}
	}
	return nil
}

// ---------------------------------------------------------------- reading

// capReader fails once more than archMaxFileSize bytes were read.
type capReader struct {
	r io.Reader
	n int64
}

func (c *capReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	if c.n > archMaxFileSize {
		return n, badRequest("A file in the archive is larger than 4 GiB")
	}
	return n, err
}

type readCloser struct {
	io.Reader
	close func() error
}

func (r readCloser) Close() error { return r.close() }

func nonRegular(n *archNode) error {
	if n.isDir {
		return badRequest("Is a folder: %s", n.name)
	}
	if n.isLink {
		return badRequest("Not a regular file: %s", n.name)
	}
	return nil
}

// open returns a reader for the content of a file member. The caller must
// hold a reference on ix while reading.
func (ix *archIndex) open(n *archNode) (io.ReadCloser, error) {
	if err := nonRegular(n); err != nil {
		return nil, err
	}
	if n.hardlink != "" {
		t := ix.nodes[n.hardlink]
		if t == nil || t == n || t.hardlink != "" {
			return nil, badRequest("Invalid hard link in the archive: %s", n.name)
		}
		return ix.open(t)
	}
	switch ix.ref.Format {
	case fmtZip:
		if n.zf.Flags&1 != 0 {
			return nil, badRequest("The file in the archive is encrypted: %s", n.name)
		}
		rc, err := n.zf.Open()
		if err != nil {
			return nil, err
		}
		return readCloser{&capReader{r: rc}, rc.Close}, nil
	case fmtTar:
		tr, closeFn, err := openTarStream(ix.ref.Archive)
		if err != nil {
			return nil, err
		}
		for ord := 0; ; ord++ {
			if _, err := tr.Next(); err != nil {
				closeFn()
				if err == io.EOF {
					err = fmt.Errorf("Item %s is missing in the archive", n.inner)
				}
				return nil, err
			}
			if ord == n.ord {
				return readCloser{&capReader{r: tr}, func() error { closeFn(); return nil }}, nil
			}
		}
	case fmtBsdtar:
		return bsdtarOpen(ix.ref.Archive, n.inner)
	}
	return nil, errUnsupportedArchive(ix.ref.Archive)
}

// seeker returns a ReadSeeker over a file member: a direct section of the
// archive for stored zip entries, memory for ≤ 64 MiB, else a temp file.
func (ix *archIndex) seeker(n *archNode) (io.ReadSeeker, func(), error) {
	if err := nonRegular(n); err != nil {
		return nil, nil, err
	}
	if ix.ref.Format == fmtZip && n.hardlink == "" && n.zf.Method == zip.Store && n.zf.Flags&1 == 0 {
		if off, err := n.zf.DataOffset(); err == nil {
			return io.NewSectionReader(ix.file, off, int64(n.zf.UncompressedSize64)), func() {}, nil
		}
	}
	rc, err := ix.open(n)
	if err != nil {
		return nil, nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, archMemLimit+1))
	if err != nil {
		return nil, nil, err
	}
	if len(data) <= archMemLimit {
		return bytes.NewReader(data), func() {}, nil
	}
	tmp, err := os.CreateTemp("", "strom-raw-*")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { tmp.Close(); os.Remove(tmp.Name()) }
	_, err = tmp.Write(data)
	if err == nil {
		_, err = io.Copy(tmp, rc)
	}
	if err == nil {
		_, err = tmp.Seek(0, io.SeekStart)
	}
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	return tmp, cleanup, nil
}

// ---------------------------------------------------------------- cache

type archCache struct {
	mu   sync.Mutex
	list []*archIndex // least recently used first
}

func (a *API) archives() *archCache {
	return a.State("archives", func() any { return &archCache{} }).(*archCache)
}

// acquire returns the (cached) index for ref with a reference held; the
// caller must call release.
func (c *archCache) acquire(ref archRef) (*archIndex, error) {
	fi, err := os.Stat(ref.Archive)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, ix := range c.list {
		if ix.ref.Archive != ref.Archive {
			continue
		}
		c.list = append(c.list[:i], c.list[i+1:]...)
		if ix.size == fi.Size() && ix.mtime.Equal(fi.ModTime()) && ix.ref.Format == ref.Format {
			c.list = append(c.list, ix)
			ix.acquire()
			return ix, nil
		}
		ix.evict()
		break
	}
	ix, err := parseArchive(ref, fi)
	if err != nil {
		return nil, err
	}
	c.list = append(c.list, ix)
	if len(c.list) > archCacheSize {
		c.list[0].evict()
		c.list = c.list[1:]
	}
	ix.acquire()
	return ix, nil
}

// archLookup resolves a virtual path. ok is false for ordinary paths. On
// success the caller must call ix.release().
func (a *API) archLookup(p string) (ix *archIndex, n *archNode, ok bool, err error) {
	ref, virtual, err := parseArchivePath(p)
	if !virtual {
		return nil, nil, false, nil
	}
	if err != nil {
		return nil, nil, true, err
	}
	ix, err = a.archives().acquire(ref)
	if err != nil {
		return nil, nil, true, err
	}
	n = ix.nodes[ref.Inner]
	if n == nil {
		ix.release()
		return nil, nil, true, &fs.PathError{Op: "open", Path: p, Err: fs.ErrNotExist}
	}
	return ix, n, true, nil
}
