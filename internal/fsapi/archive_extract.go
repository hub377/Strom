package fsapi

// Extraction of archive members to the real file system. Member names were
// validated when the index was built (no "..", no absolute names), files
// are created exclusively and symlinks are created last, so no write can
// escape the target through a symlink planted by the archive.

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"strom/internal/platform"
)

// skipOnExtract drops macOS resource-fork folders when a whole archive or
// folder is extracted (Archive Utility does the same).
func skipOnExtract(top, c *archNode) bool {
	return c != top && c.name == "__MACOSX" && c.isDir
}

// subtree returns n and its descendants in parent-first order.
func (n *archNode) subtree() []*archNode {
	var out []*archNode
	n.walk(func(c *archNode) bool {
		if skipOnExtract(n, c) {
			return false
		}
		out = append(out, c)
		return true
	})
	return out
}

func extractPerm(n *archNode) fs.FileMode {
	perm := n.mode.Perm()
	if n.isDir {
		if perm == 0 {
			perm = 0o755
		}
		return (perm | 0o700) &^ 0o022
	}
	if perm == 0 {
		perm = 0o644
	}
	return (perm | 0o600) &^ 0o022
}

// archiveBaseName is the folder name used when extracting a whole archive:
// "x.tar.gz" → "x".
func archiveBaseName(archive string) string {
	base, _ := platform.SplitName(filepath.Base(archive))
	if l := strings.ToLower(base); strings.HasSuffix(l, ".tar") && len(base) > 4 {
		base = base[:len(base)-4]
	}
	if base == "" {
		base = filepath.Base(archive)
	}
	return base
}

// extractNode writes node n to target. For a directory, target may already
// exist as a directory (children are written into it). It returns the
// number of items written (the archive root itself is not counted).
//
// target must be a new folder (or a private temp folder). Every extracted
// file and folder gets the archive's com.apple.quarantine attribute as soon
// as it is written (DESIGN 12.2, Gatekeeper; QA2-02).
func (ix *archIndex) extractNode(n *archNode, target string) (int, error) {
	count, _, err := ix.extractNodeCtl(n, target, nil)
	return count, err
}

// extractNodeCtl is extractNode with progress, pause and cancel. Members
// that can't be read (encrypted, broken hard link, corrupt data, larger
// than 4 GiB) are skipped and reported as warnings (QA2-22); write errors
// and cancel abort. On abort the partially written file is removed;
// completed items stay.
func (ix *archIndex) extractNodeCtl(n *archNode, target string, ctl *platform.CopyControl) (int, []string, error) {
	q := platform.Quarantine(ix.ref.Archive)
	count, warns, err := ix.extractNodeRaw(n, target, ctl, q)
	// belt and braces, also after an error or cancel
	if pathExists(target) {
		platform.ApplyQuarantine(target, q)
	}
	return count, warns, err
}

// readError marks errors that come from reading an archive member (as
// opposed to writing the extracted file).
type readError struct{ err error }

func (e *readError) Error() string { return e.err.Error() }
func (e *readError) Unwrap() error { return e.err }

type readTagger struct{ r io.Reader }

func (t readTagger) Read(p []byte) (int, error) {
	n, err := t.r.Read(p)
	if err != nil && err != io.EOF {
		err = &readError{err}
	}
	return n, err
}

// skippable reports whether a member error should skip just that member.
func skippable(err error) bool {
	var re *readError
	if isCancel(err) {
		return false
	}
	var he *httpError
	return errors.As(err, &re) || errors.As(err, &he)
}

// subtreeSize returns the item count and total file bytes of n's subtree
// as extractNode would write it (the archive root itself is not counted).
func (ix *archIndex) subtreeSize(n *archNode) (items, bytes int64) {
	for _, c := range n.subtree() {
		if c == ix.root {
			continue
		}
		items++
		if !c.isDir && !c.isLink {
			bytes += c.size
		}
	}
	return items, bytes
}

// ctlReader reports progress and honours pause/cancel while reading.
type ctlReader struct {
	r   io.Reader
	ctl *platform.CopyControl
}

func (c *ctlReader) Read(p []byte) (int, error) {
	if c.ctl.Wait != nil {
		if err := c.ctl.Wait(); err != nil {
			return 0, err
		}
	}
	if len(p) > platform.CopyBufferSize {
		p = p[:platform.CopyBufferSize]
	}
	n, err := c.r.Read(p)
	if n > 0 && c.ctl.Progress != nil {
		c.ctl.Progress(int64(n))
	}
	return n, err
}

func ctlItem(ctl *platform.CopyControl, p string) {
	if ctl != nil && ctl.Item != nil {
		ctl.Item(p)
	}
}

func (ix *archIndex) extractNodeRaw(n *archNode, target string, ctl *platform.CopyControl, q []byte) (int, []string, error) {
	nodes := n.subtree()
	count := len(nodes)
	if n == ix.root {
		count--
	}
	var warns []string
	skip := func(c *archNode, err error) {
		count--
		warns = append(warns, "Skipped “"+c.name+"”: "+errMessage(err))
	}
	quarantine := func(p string) {
		if q != nil {
			platform.SetXattr(p, platform.QuarantineXattr, q)
		}
	}
	if ix.ref.Format == fmtBsdtar {
		if ctl != nil && ctl.Wait != nil {
			if err := ctl.Wait(); err != nil {
				return 0, nil, err
			}
		}
		ctx := context.Background()
		if ctl != nil && ctl.Ctx != nil {
			ctx = ctl.Ctx
		}
		if err := ix.extractBsdtar(ctx, n, target, q); err != nil {
			return 0, nil, err
		}
		if ctl != nil {
			for _, c := range nodes {
				if c == ix.root {
					continue
				}
				if !c.isDir && !c.isLink && ctl.Progress != nil {
					ctl.Progress(c.size)
				}
				ctlItem(ctl, ix.vpath(c))
			}
		}
		return count, nil, nil
	}
	dest := func(c *archNode) string {
		if c == n {
			return target
		}
		rel := c.inner
		if n != ix.root {
			rel = strings.TrimPrefix(c.inner, n.inner+"/")
		}
		return filepath.Join(target, filepath.FromSlash(rel))
	}
	// 1. directories (parents first)
	var dirs, files, links []*archNode
	for _, c := range nodes {
		switch {
		case c.isDir:
			dirs = append(dirs, c)
			if err := os.Mkdir(dest(c), 0o700); err != nil && !(c == n && isDirPath(target)) {
				return 0, nil, err
			}
			if c != ix.root || !isDirPath(target) {
				quarantine(dest(c))
			}
			if c != ix.root {
				ctlItem(ctl, ix.vpath(c))
			}
		case c.isLink:
			links = append(links, c)
		default:
			files = append(files, c)
		}
	}
	// 2. regular files
	write := func(c *archNode, r io.Reader) error {
		p := dest(c)
		if ctl != nil && ctl.Current != nil {
			ctl.Current(ix.vpath(c))
		}
		f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		quarantine(p)
		var src io.Reader = readTagger{&capReader{r: r}}
		if ctl != nil {
			src = &ctlReader{r: src, ctl: ctl}
		}
		if _, err := io.Copy(f, src); err != nil {
			f.Close()
			os.Remove(p) // never leave a partial file behind
			return err
		}
		if err := f.Close(); err != nil {
			os.Remove(p)
			return err
		}
		defer ctlItem(ctl, ix.vpath(c))
		os.Chmod(p, extractPerm(c))
		if !c.mtime.IsZero() {
			os.Chtimes(p, c.mtime, c.mtime)
		}
		return nil
	}
	writeVia := func(c *archNode) error {
		rc, err := ix.open(c)
		if err != nil {
			return &readError{err}
		}
		defer rc.Close()
		return write(c, rc)
	}
	if ix.ref.Format == fmtTar && len(files) > 1 {
		// one sequential pass over the stream
		byOrd := map[int]*archNode{}
		var rest []*archNode
		for _, c := range files {
			if c.hardlink == "" {
				byOrd[c.ord] = c
			} else {
				rest = append(rest, c)
			}
		}
		if len(byOrd) > 0 {
			tr, closeFn, err := openTarStream(ix.ref.Archive)
			if err != nil {
				return 0, nil, err
			}
			for ord := 0; len(byOrd) > 0; ord++ {
				if _, err := tr.Next(); err != nil {
					closeFn()
					if err == io.EOF {
						err = io.ErrUnexpectedEOF
					}
					return 0, nil, err
				}
				if c := byOrd[ord]; c != nil {
					delete(byOrd, ord)
					if err := write(c, tr); err != nil {
						if !skippable(err) {
							closeFn()
							return 0, nil, err
						}
						skip(c, err)
					}
				}
			}
			closeFn()
		}
		files = rest
	}
	for _, c := range files {
		if err := writeVia(c); err != nil {
			if !skippable(err) {
				return 0, nil, err
			}
			skip(c, err)
		}
	}
	// 3. symlinks (last: nothing is written through them)
	for _, c := range links {
		if c.link != "" {
			os.Symlink(c.link, dest(c))
		}
		ctlItem(ctl, ix.vpath(c))
	}
	// 4. directory modes and times, children first
	for i := len(dirs) - 1; i >= 0; i-- {
		c := dirs[i]
		if c == ix.root {
			continue
		}
		p := dest(c)
		os.Chmod(p, extractPerm(c))
		if !c.mtime.IsZero() {
			os.Chtimes(p, c.mtime, c.mtime)
		}
	}
	return count, warns, nil
}

func isDirPath(p string) bool {
	fi, err := os.Lstat(p)
	return err == nil && fi.IsDir()
}

// extractBsdtar extracts via a hidden temp folder next to target, then
// moves the result into place.
//
// The extracted tree is quarantined (q) in the temp folder, before anything
// is moved into place.
func (ix *archIndex) extractBsdtar(ctx context.Context, n *archNode, target string, q []byte) error {
	tmp, err := platform.MkdirStaging(filepath.Dir(target))
	if err != nil {
		return err
	}
	defer platform.RemoveStaging(tmp)
	if err := bsdtarExtractCtx(ctx, ix.ref.Archive, n.inner, tmp); err != nil {
		return err
	}
	platform.ApplyQuarantine(tmp, q)
	if n != ix.root {
		return platform.MovePath(filepath.Join(tmp, filepath.FromSlash(n.inner)), target)
	}
	os.RemoveAll(filepath.Join(tmp, "__MACOSX"))
	if !isDirPath(target) {
		return platform.MovePath(tmp, target)
	}
	des, err := os.ReadDir(tmp)
	if err != nil {
		return err
	}
	for _, de := range des {
		if err := platform.MovePath(filepath.Join(tmp, de.Name()), filepath.Join(target, de.Name())); err != nil {
			return err
		}
	}
	return nil
}

// copyFromArchive extracts node n into the real directory dest using the
// usual conflict naming. It returns the created path.
//
// A symlink member is recreated as a symlink with its literal target
// (nothing is ever written through it, like a full extract).
func (ix *archIndex) copyFromArchive(n *archNode, dest string) (string, error) {
	t, _, err := ix.copyFromArchiveCtl(n, dest, nil)
	return t, err
}

// copyFromArchiveCtl is copyFromArchive with progress, pause and cancel
// that also returns warnings for skipped members. A failed or cancelled
// copy is removed completely.
func (ix *archIndex) copyFromArchiveCtl(n *archNode, dest string, ctl *platform.CopyControl) (string, []string, error) {
	name := n.name
	if n == ix.root {
		name = archiveBaseName(ix.ref.Archive)
	}
	var warns []string
	// under a hidden temp name until complete (adverse-storage#1)
	target, err := stageNew(dest, name, n.isDir, func(tmp string) error {
		var err error
		_, warns, err = ix.extractNodeCtl(n, tmp, ctl)
		if err == nil && !pathExists(tmp) {
			// a single member that was skipped (or an empty link)
			if len(warns) > 0 {
				err = badRequest("%s", strings.TrimPrefix(warns[0], "Skipped “"+n.name+"”: "))
			} else {
				err = badRequest("Nothing to copy: %s", n.name)
			}
		}
		return err
	}, false)
	if err != nil {
		return "", nil, err
	}
	return target, warns, nil
}
