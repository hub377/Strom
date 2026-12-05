package fsapi

// bsdtar-backed archive formats (7z, rar, xz, iso, cpio …). bsdtar ships
// with macOS (/usr/bin/bsdtar). Listing uses
//   bsdtar -cf - --format=mtree @archive
// which converts the archive's index into mtree text (names vis-encoded, one
// line per entry with type/size/time/mode/link keywords) — much more robust
// to parse than `tar -tv` output. Single files are read with
//   bsdtar -xOqf archive -- <escaped name>
// and subtrees extracted with
//   bsdtar -xf archive -C dir --no-same-owner [-- <escaped name>]
// (bsdtar refuses ".." and absolute member names by default).

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"strom/internal/execx"
	"strom/internal/platform"
)

var bsdtarListTimeout = platform.ExecTimeout("bsdtar-list")

var (
	bsdtarMu       sync.Mutex
	bsdtarResolved bool
	bsdtarCached   string
)

// findBsdtar looks for bsdtar in the system folders (never $PATH).
func findBsdtar() string {
	p, _ := execx.Tool("bsdtar")
	return p
}

// bsdtarPath returns the bsdtar executable ("" when unavailable).
func bsdtarPath() string {
	bsdtarMu.Lock()
	defer bsdtarMu.Unlock()
	if !bsdtarResolved {
		bsdtarCached = findBsdtar()
		bsdtarResolved = true
	}
	return bsdtarCached
}

// setBsdtarPath overrides the detected binary (tests) and returns a restore func.
func setBsdtarPath(p string) func() {
	bsdtarMu.Lock()
	oldRes, oldPath := bsdtarResolved, bsdtarCached
	bsdtarResolved, bsdtarCached = true, p
	bsdtarMu.Unlock()
	return func() {
		bsdtarMu.Lock()
		bsdtarResolved, bsdtarCached = oldRes, oldPath
		bsdtarMu.Unlock()
	}
}

// globEscape escapes bsdtar pattern metacharacters so name matches literally.
func globEscape(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch r {
		case '*', '?', '[', ']', '\\':
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// ---------------------------------------------------------------- mtree

type mtreeEntry struct {
	name  string
	typ   string // file, dir, link, block, char, fifo, socket
	size  int64
	mtime time.Time
	mode  fs.FileMode
	link  string
}

// mtreeUnvis decodes vis(3)-style escapes used by libarchive's mtree writer
// (\ooo octal, \s, \t, \n, \\ …).
func mtreeUnvis(s string) string {
	if !strings.Contains(s, "\\") {
		return s
	}
	isOct := func(c byte) bool { return c >= '0' && c <= '7' }
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '\\' || i+1 >= len(s) {
			b = append(b, c)
			continue
		}
		if i+3 < len(s) && isOct(s[i+1]) && isOct(s[i+2]) && isOct(s[i+3]) {
			v := (s[i+1]-'0')<<6 | (s[i+2]-'0')<<3 | (s[i+3] - '0')
			b = append(b, v)
			i += 3
			continue
		}
		switch n := s[i+1]; n {
		case 's':
			b = append(b, ' ')
		case 't':
			b = append(b, '\t')
		case 'n':
			b = append(b, '\n')
		case 'r':
			b = append(b, '\r')
		default:
			b = append(b, n)
		}
		i++
	}
	return string(b)
}

// parseMtree parses libarchive mtree output (non-classic: full paths),
// honouring /set and /unset and line continuations.
func parseMtree(r io.Reader, fn func(mtreeEntry) error) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	set := map[string]string{}
	pending := ""
	for sc.Scan() {
		line := sc.Text()
		if n := len(line) - len(strings.TrimRight(line, "\\")); n%2 == 1 { // odd trailing "\" = continuation
			pending += line[:len(line)-1] + " "
			continue
		}
		line = strings.TrimSpace(pending + line)
		pending = ""
		if line == "" || line[0] == '#' {
			continue
		}
		fields := strings.Fields(line)
		switch fields[0] {
		case "/set":
			for _, kv := range fields[1:] {
				if k, v, ok := strings.Cut(kv, "="); ok {
					set[k] = v
				}
			}
			continue
		case "/unset":
			for _, k := range fields[1:] {
				if k == "all" {
					set = map[string]string{}
				}
				delete(set, k)
			}
			continue
		case "..":
			continue
		}
		kw := make(map[string]string, len(set)+6)
		for k, v := range set {
			kw[k] = v
		}
		for _, kv := range fields[1:] {
			if k, v, ok := strings.Cut(kv, "="); ok {
				kw[k] = v
			}
		}
		e := mtreeEntry{name: mtreeUnvis(fields[0]), typ: kw["type"]}
		if e.typ == "" {
			e.typ = "file"
		}
		if s, ok := kw["size"]; ok {
			e.size, _ = strconv.ParseInt(s, 10, 64)
		}
		if s, ok := kw["time"]; ok {
			sec, nsec, _ := strings.Cut(s, ".")
			si, err := strconv.ParseInt(sec, 10, 64)
			if err == nil {
				ni, _ := strconv.ParseInt(nsec, 10, 64)
				if len(nsec) != 9 {
					ni = 0
				}
				e.mtime = time.Unix(si, ni)
			}
		}
		if s, ok := kw["mode"]; ok {
			if m, err := strconv.ParseUint(s, 8, 32); err == nil {
				e.mode = fs.FileMode(m & 0o777)
			}
		}
		if s, ok := kw["link"]; ok {
			e.link = mtreeUnvis(s)
		}
		if err := fn(e); err != nil {
			return err
		}
	}
	return sc.Err()
}

// ---------------------------------------------------------------- index

func (ix *archIndex) parseBsdtar() error {
	bin := bsdtarPath()
	if bin == "" {
		return errUnsupportedArchive(ix.ref.Archive)
	}
	ctx, cancel := context.WithTimeout(context.Background(), bsdtarListTimeout)
	defer cancel()
	stderr := &execx.CapBuffer{Max: 64 << 10}
	cmd, err := execx.Command(ctx, execx.Spec{Name: bin, Args: []string{"-cf", "-", "--format=mtree", "@" + ix.ref.Archive}, Stderr: stderr})
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	ord := 0
	perr := parseMtree(out, func(e mtreeEntry) error {
		if ord >= archMaxEntries {
			return errTooManyEntries()
		}
		ord++
		ix.addMtree(e, ord-1)
		return nil
	})
	if perr != nil {
		cancel()
		cmd.Wait()
		return perr
	}
	if err := cmd.Wait(); err != nil {
		return bsdtarError(err, stderr.String())
	}
	return nil
}

func (ix *archIndex) addMtree(e mtreeEntry, ord int) {
	inner, ok, unsafe := normalizeMemberName(e.name, false)
	if unsafe {
		ix.skipped++
	}
	if !ok {
		return
	}
	n := &archNode{inner: inner, size: e.size, mtime: e.mtime, mode: e.mode, ord: ord}
	switch e.typ {
	case "dir":
		n.isDir = true
		n.mode |= fs.ModeDir
	case "file":
	case "link":
		n.isLink, n.link, n.size = true, e.link, 0
		n.mode |= fs.ModeSymlink
	default:
		return
	}
	ix.add(n)
}

func bsdtarError(err error, stderr string) error {
	msg := strings.TrimSpace(stderr)
	if i := strings.IndexByte(msg, '\n'); i > 0 {
		msg = msg[:i]
	}
	if msg != "" {
		return fmt.Errorf("bsdtar: %s", msg)
	}
	return fmt.Errorf("bsdtar: %v", err)
}

// ---------------------------------------------------------------- reading

type bsdtarReader struct {
	cmd    *exec.Cmd
	out    io.ReadCloser
	stderr *execx.CapBuffer
	cap    *capReader
	done   bool
	cancel context.CancelFunc // ends the timeout context
}

func (b *bsdtarReader) Read(p []byte) (int, error) {
	n, err := b.cap.Read(p)
	if err == io.EOF && !b.done {
		b.done = true
		if werr := b.cmd.Wait(); werr != nil {
			return n, bsdtarError(werr, b.stderr.String())
		}
	}
	return n, err
}

func (b *bsdtarReader) Close() error {
	if !b.done {
		b.done = true
		b.cmd.Process.Kill()
		b.cmd.Wait()
	}
	if b.cancel != nil {
		b.cancel()
	}
	return nil
}

// bsdtarOpen streams one member to the caller.
func bsdtarOpen(archive, inner string) (io.ReadCloser, error) {
	bin := bsdtarPath()
	if bin == "" {
		return nil, errUnsupportedArchive(archive)
	}
	ctx, cancel := context.WithTimeout(context.Background(), platform.ExecTimeout("bsdtar-member"))
	stderr := &execx.CapBuffer{Max: 64 << 10}
	cmd, err := execx.Command(ctx, execx.Spec{Name: bin, Args: []string{"-xOqf", archive, "--", globEscape(inner)}, Stderr: stderr})
	if err != nil {
		cancel()
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, err
	}
	return &bsdtarReader{cmd: cmd, out: out, stderr: stderr, cap: &capReader{r: out}, cancel: cancel}, nil
}

// bsdtarExtract extracts the member inner (with its path) — or everything
// when inner is "" — below dir.
func bsdtarExtract(archive, inner, dir string) error {
	return bsdtarExtractCtx(context.Background(), archive, inner, dir)
}

// bsdtarExtractCtx is bsdtarExtract that kills bsdtar when ctx is done
// (ctx may be nil).
func bsdtarExtractCtx(ctx context.Context, archive, inner, dir string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	bin := bsdtarPath()
	if bin == "" {
		return errUnsupportedArchive(archive)
	}
	args := []string{"-xf", archive, "-C", dir, "--no-same-owner"}
	if inner != "" {
		args = append(args, "--", globEscape(inner))
	}
	res, err := execx.Run(ctx, execx.Spec{Name: bin, Args: args, Timeout: platform.ExecTimeout("bsdtar-extract")})
	if err != nil {
		var te *execx.TimeoutError
		if errors.As(err, &te) {
			return context.DeadlineExceeded
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return bsdtarError(err, string(res.Combined()))
		}
		return err
	}
	return nil
}
