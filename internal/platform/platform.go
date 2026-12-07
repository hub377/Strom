// Package platform wraps OS integration: opening files, revealing them in the
// file manager, opening a terminal, moving items to the trash and launching
// the UI browser window.
package platform

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"strom/internal/execx"
)

// Platform is the OS integration layer used by the API.
type Platform interface {
	// Open opens path with its default application.
	Open(path string) error
	// Reveal shows path in the system file manager.
	Reveal(path string) error
	// Terminal opens a terminal window at dir.
	Terminal(dir string) error
	// Trash moves path to the trash and returns its new location
	// (best effort; may be empty when unknown).
	Trash(path string) (string, error)
}

// New returns the implementation for the current OS, or the test
// implementation when test is true.
func New(test bool, logger *log.Logger) Platform {
	if logger == nil {
		logger = log.New(io.Discard, "", 0)
	}
	if test {
		return NewTest(logger)
	}
	switch runtime.GOOS {
	case "darwin":
		return &Darwin{Log: logger}
	default:
		return &Linux{Log: logger}
	}
}

// ChromeQuietFlags keep the Chromium app window from talking to the network
// on its own (first-run pages, sync, component updates, translation, cast):
// Strom makes no network calls except to 127.0.0.1 (DESIGN 13, 5.1.1).
var ChromeQuietFlags = []string{
	"--no-first-run",
	"--no-default-browser-check",
	"--disable-background-networking",
	"--disable-sync",
	"--disable-component-update",
	"--disable-features=Translate,MediaRouter",
}

// ---------------------------------------------------------------- helpers

// SplitName splits a file name into base and extension (extension includes
// the dot). Dot-files without a further dot have no extension, and common
// double extensions (.tar.gz, ...) are kept together.
func SplitName(name string) (base, ext string) {
	lower := strings.ToLower(name)
	for _, double := range []string{".tar.gz", ".tar.bz2", ".tar.xz", ".tar.zst"} {
		if strings.HasSuffix(lower, double) && len(name) > len(double) {
			return name[:len(name)-len(double)], name[len(name)-len(double):]
		}
	}
	ext = filepath.Ext(name)
	if ext == name || ext == "." { // ".bashrc" or "name."
		return name, ""
	}
	return name[:len(name)-len(ext)], ext
}

// NumberedName returns name with " n" inserted before the extension (files)
// or appended (directories, when isDir is true).
func NumberedName(name string, n int, isDir bool) string {
	if n <= 1 {
		return name
	}
	if isDir {
		return name + " " + strconv.Itoa(n)
	}
	base, ext := SplitName(name)
	return base + " " + strconv.Itoa(n) + ext
}

// UniquePath returns dir/name, or dir/"name 2.ext", "name 3.ext", ... - the
// first path that does not exist yet.
func UniquePath(dir, name string, isDir bool) string {
	for n := 1; ; n++ {
		p := filepath.Join(dir, NumberedName(name, n, isDir))
		if _, err := os.Lstat(p); errors.Is(err, os.ErrNotExist) {
			return p
		}
		if n > 100000 {
			return filepath.Join(dir, fmt.Sprintf("%s %d", name, time.Now().UnixNano()))
		}
	}
}

// IsCrossDevice reports whether err is an EXDEV ("cross-device link") error.
func IsCrossDevice(err error) bool {
	return errors.Is(err, syscall.EXDEV)
}

// PartialMoveError reports a cross-device move whose copy succeeded but
// whose source could not be removed completely: the item now exists at the
// target and (partly) at the source.
type PartialMoveError struct{ Err error }

func (e *PartialMoveError) Error() string {
	return "The item was copied, but the original couldn't be removed completely: " + e.Err.Error()
}
func (e *PartialMoveError) Unwrap() error { return e.Err }

// MovePath renames src to dst, falling back to a recursive copy followed by
// removal of src when they live on different devices.
func MovePath(src, dst string) error {
	_, err := MovePathReport(src, dst)
	return err
}

// MovePathReport is MovePath that also returns the special files (FIFOs,
// sockets, devices) skipped by a cross-device copy. Before copying it checks
// that the whole source tree is removable, so a permission problem fails
// cleanly instead of leaving a half-deleted source. If removal still fails
// the error is a *PartialMoveError (dst is complete).
func MovePathReport(src, dst string) ([]string, error) {
	return MovePathCtl(src, dst, nil)
}

// MovePathCtl is MovePathReport with progress, pause and cancel for the
// cross-device copy. A cancelled cross-device move removes the partial
// copy; the source is untouched until the copy is complete.
func MovePathCtl(src, dst string, c *CopyControl) ([]string, error) {
	err := RenameNoReplace(src, dst)
	if err == nil || !IsCrossDevice(err) {
		if err != nil && errors.Is(err, fs.ErrExist) {
			return nil, &TargetExistsError{dst}
		}
		return nil, err
	}
	// Different volumes (A-07): copy to a temp name next to dst, verify,
	// rename into place without overwriting, only then remove the source.
	// Only the temp name, which this call created, is ever cleaned up.
	if _, lerr := os.Lstat(dst); lerr == nil {
		return nil, &TargetExistsError{dst}
	}
	if err := CheckRemovable(src); err != nil {
		return nil, err
	}
	tmp := TempSibling(dst)
	// a crash leaves a partial copy there: removed at the next start
	StageBegin(tmp, "")
	st := &copyState{c: c} // strict: a move never leaves items behind silently
	if err := copyTree(src, tmp, st, true); err != nil {
		RemoveStaging(tmp)
		return nil, RetargetErr(unwrapAbort(err), tmp, dst)
	}
	if err := verifyCopy(src, tmp); err != nil {
		RemoveStaging(tmp)
		return nil, RetargetErr(err, tmp, dst)
	}
	if err := RenameNoReplace(tmp, dst); err != nil {
		RemoveStaging(tmp)
		if errors.Is(err, fs.ErrExist) {
			return nil, &TargetExistsError{dst}
		}
		return nil, RetargetErr(err, tmp, dst)
	}
	StageEnd(tmp)
	rm := os.RemoveAll
	if f := testRemoveMovedSource.Load(); f != nil {
		rm = *f
	}
	if err := rm(src); err != nil {
		return st.report.Special, &PartialMoveError{err}
	}
	return st.report.Special, nil
}

// testRemoveMovedSource replaces the removal of a cross-device move's
// source (tests: a removal that fails half-way gives a PartialMoveError).
var testRemoveMovedSource atomic.Pointer[func(path string) error]

// SetTestRemoveMovedSource installs f as the removal of the source of a
// move across volumes (tests). Pass nil to remove it. It returns a function
// that restores the previous hook.
func SetTestRemoveMovedSource(f func(path string) error) (restore func()) {
	prev := testRemoveMovedSource.Load()
	if f == nil {
		testRemoveMovedSource.Store(nil)
	} else {
		testRemoveMovedSource.Store(&f)
	}
	return func() { testRemoveMovedSource.Store(prev) }
}

// mtimeSlack is the modification-time difference tolerated when verifying
// a copy (FAT stores 2 s, some network file systems less).
const mtimeSlack = 2 * time.Second

// verifyCopy checks that dst has the same names, regular-file sizes and
// (within mtimeSlack) modification times as src. Special files skipped by
// the copy are ignored.
func verifyCopy(src, dst string) error {
	si, err := os.Lstat(src)
	if err != nil {
		return err
	}
	di, err := os.Lstat(dst)
	if err != nil {
		return fmt.Errorf("The copy of “%s” is missing: %w", filepath.Base(src), err)
	}
	switch {
	case si.Mode()&os.ModeSymlink != 0:
		if di.Mode()&os.ModeSymlink == 0 {
			return fmt.Errorf("The copy of “%s” is not a link", filepath.Base(src))
		}
	case si.IsDir():
		if !di.IsDir() {
			return fmt.Errorf("The copy of “%s” is not a folder", filepath.Base(src))
		}
		des, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, de := range des {
			if t := de.Type(); t != 0 && t&(os.ModeDir|os.ModeSymlink) == 0 {
				continue // special file: skipped by the copy
			}
			if err := verifyCopy(filepath.Join(src, de.Name()), filepath.Join(dst, de.Name())); err != nil {
				return err
			}
		}
	case si.Mode().IsRegular():
		if !di.Mode().IsRegular() || di.Size() != si.Size() {
			return fmt.Errorf("The copy of “%s” is incomplete (size differs)", filepath.Base(src))
		}
		d := di.ModTime().Sub(si.ModTime())
		if d < -mtimeSlack || d > mtimeSlack {
			return fmt.Errorf("The copy of “%s” didn't keep the modification date", filepath.Base(src))
		}
	}
	return nil
}

// CheckRemovable verifies that src could be deleted recursively: its parent
// directory and every directory inside src (symlinks are not followed) must
// be writable and searchable.
func CheckRemovable(src string) error {
	const rOK, wOK, xOK = 4, 2, 1
	parent := filepath.Dir(src)
	if err := syscall.Access(parent, wOK|xOK); err != nil {
		return &os.PathError{Op: "remove", Path: src, Err: err}
	}
	return filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if err := syscall.Access(p, rOK|wOK|xOK); err != nil {
				return &os.PathError{Op: "remove", Path: p, Err: err}
			}
		}
		return nil
	})
}

// CopyControl lets a caller observe and interrupt a copy (jobs, DESIGN
// 10.2). All fields are optional; a nil *CopyControl copies without
// callbacks.
type CopyControl struct {
	// Ctx, when set, is used for helper processes (bsdtar) so that a cancel
	// kills them. Wait must still report the cancellation.
	Ctx context.Context
	// Wait is called before every file and every chunk. It blocks while the
	// job is paused and returns a non-nil error to abort (cancel).
	Wait func() error
	// Progress reports bytes written.
	Progress func(n int64)
	// Item is called when an item (file, folder or link) has been copied.
	Item func(path string)
	// Current reports the source file being copied.
	Current func(path string)
}

func (c *CopyControl) wait() error {
	if c == nil || c.Wait == nil {
		return nil
	}
	return c.Wait()
}

func (c *CopyControl) progress(n int64) {
	if c != nil && c.Progress != nil && n > 0 {
		c.Progress(n)
	}
}

func (c *CopyControl) item(p string) {
	if c != nil && c.Item != nil {
		c.Item(p)
	}
}

func (c *CopyControl) current(p string) {
	if c != nil && c.Current != nil {
		c.Current(p)
	}
}

// CopyBufferSize is the chunk size of file copies (progress granularity).
const CopyBufferSize = 1 << 20

// CopyTree copies src to dst recursively. Regular files and directories keep
// their permission bits, modification times and extended attributes;
// symlinks are recreated as symlinks. Special files (FIFOs, sockets,
// devices) inside directories are skipped; src itself being one is an
// error. dst must not exist. Any error aborts the copy.
func CopyTree(src, dst string) error {
	return copyTree(src, dst, &copyState{}, true)
}

// CopyFailure is an item inside a folder that could not be copied.
type CopyFailure struct {
	Path string
	Err  error
}

// CopyReport lists the non-fatal problems of a copy.
type CopyReport struct {
	Special []string      // skipped FIFOs, sockets, devices
	Failed  []CopyFailure // unreadable items inside folders (lenient copies)
	// Placed (CopyTreeCtl) is true when dst now holds this copy: complete,
	// or after a cancel the completed items of a folder. When it is false
	// nothing of this copy is at dst, and an item there belongs to someone
	// else (another app may create the name while the copy is staged): a
	// caller must neither remove it nor record it as created.
	Placed bool
}

// CopyTreeReport is CopyTree that returns the skipped special files.
func CopyTreeReport(src, dst string) ([]string, error) {
	st := &copyState{}
	err := copyTree(src, dst, st, true)
	return st.report.Special, unwrapAbort(err)
}

// CopyTreeCtl copies like CopyTree with progress, pause and cancel via c,
// but leniently: an item inside a folder that can't be read or written
// (permission denied, ...) is reported in CopyReport.Failed and the rest is
// still copied (QA2-23). Failing on src itself, or a cancel, returns an
// error; then a partially written file is removed and completed items stay.
//
// The copy is written under a hidden temp name next to dst and renamed to
// dst when it is complete (or, on cancel, holds the completed items of a
// folder), so nothing appears under dst while the copy runs, is paused or
// waits for a stalled source, and a crash or kill leaves no truncated item
// there (adverse-storage#1): only the temp name, which the next start
// removes. A dst that appears meanwhile is never replaced (TargetExistsError).
// On any error the temp name is already removed, so dst is never Strom's to
// clean up; CopyReport.Placed says whether a cancelled copy left its
// completed items at dst. Errors name dst, not the temp name.
func CopyTreeCtl(src, dst string, c *CopyControl) (CopyReport, error) {
	st := &copyState{lenient: true, c: c}
	if _, err := os.Lstat(dst); err == nil {
		return st.report, &TargetExistsError{dst}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return st.report, err
	}
	tmp := TempSibling(dst)
	StageBegin(tmp, "")
	err := copyTree(src, tmp, st, true)
	for i := range st.report.Failed {
		st.report.Failed[i].Err = RetargetErr(st.report.Failed[i].Err, tmp, dst)
	}
	var ae *abortError
	if err != nil && (!errors.As(err, &ae) || !pathPresent(tmp)) {
		RemoveStaging(tmp)
		return st.report, RetargetErr(unwrapAbort(err), tmp, dst)
	}
	if rerr := RenameNoReplace(tmp, dst); rerr != nil {
		RemoveStaging(tmp)
		if err != nil {
			// cancelled, and dst was taken meanwhile: the completed items
			// can't be kept there (the source is untouched)
			return st.report, unwrapAbort(err)
		}
		if errors.Is(rerr, fs.ErrExist) {
			return st.report, &TargetExistsError{dst}
		}
		return st.report, RetargetErr(rerr, tmp, dst)
	}
	StageEnd(tmp)
	st.report.Placed = true
	return st.report, unwrapAbort(err)
}

// InterruptedCopyError: the unfinished (staged) copy for Path, or the folder
// it was being written in, went missing before the copy was complete, so
// nothing of it was placed at Path.
type InterruptedCopyError struct{ Path string }

func (e *InterruptedCopyError) Error() string {
	return "The copy of “" + filepath.Base(e.Path) + "” was interrupted: its unfinished data or its folder went missing (removed by another app or the drive) — try again: " + e.Path
}

// RetargetErr rewrites the paths in err that lie in the hidden temp name
// tmp to the same place under dst, so that an error of a staged write names
// the item the user is copying (“Not enough disk space: …/movie.mp4”), not
// the temp name, which goes away. err is returned (its path fields are
// changed in place: they belong to errors of this write).
//
// When the unfinished copy itself went missing (“no such file” on the temp
// name or inside it: removed by another app or the drive), the error says
// the copy was interrupted (InterruptedCopyError), not that dst does not
// exist: another app may well have created dst meanwhile.
func RetargetErr(err error, tmp, dst string) error {
	if err == nil {
		return nil
	}
	inTmp := func(p string) bool {
		return p == tmp || strings.HasPrefix(p, tmp+string(filepath.Separator))
	}
	fix := func(p string) string {
		if inTmp(p) {
			return dst + p[len(tmp):]
		}
		return p
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		if inTmp(pe.Path) && errors.Is(pe.Err, fs.ErrNotExist) {
			return &InterruptedCopyError{dst}
		}
		pe.Path = fix(pe.Path)
	}
	var le *os.LinkError
	if errors.As(err, &le) {
		if inTmp(le.Old) && errors.Is(le.Err, fs.ErrNotExist) {
			return &InterruptedCopyError{dst}
		}
		le.Old, le.New = fix(le.Old), fix(le.New)
	}
	var te *TargetExistsError
	if errors.As(err, &te) {
		te.Path = fix(te.Path)
	}
	return err
}

type copyState struct {
	report  CopyReport
	lenient bool
	c       *CopyControl
}

// abortError marks errors from CopyControl.Wait (cancel): they always
// abort, even a lenient copy.
type abortError struct{ err error }

func (e *abortError) Error() string { return e.err.Error() }
func (e *abortError) Unwrap() error { return e.err }

func unwrapAbort(err error) error {
	var ae *abortError
	if errors.As(err, &ae) {
		return ae.err
	}
	return err
}

func (st *copyState) wait() error {
	if err := st.c.wait(); err != nil {
		return &abortError{err}
	}
	return nil
}

func copyTree(src, dst string, st *copyState, top bool) error {
	c := st.c
	if err := st.wait(); err != nil {
		return err
	}
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		if err := os.Symlink(target, dst); err != nil {
			return topExists(err, dst, top)
		}
		c.item(src)
		return nil
	case info.IsDir():
		if err := os.Mkdir(dst, info.Mode().Perm()|0o700); err != nil {
			return topExists(err, dst, top)
		}
		CopyXattrs(src, dst)
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, e := range entries {
			cs, cd := filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())
			if err := copyTree(cs, cd, st, false); err != nil {
				var ae *abortError
				if !st.lenient || errors.As(err, &ae) {
					return err
				}
				st.report.Failed = append(st.report.Failed, CopyFailure{cs, err})
			}
		}
		os.Chmod(dst, info.Mode().Perm())
		os.Chtimes(dst, info.ModTime(), info.ModTime())
		c.item(src)
		return nil
	case info.Mode().IsRegular():
		c.current(src)
		if err := copyFile(src, dst, info, st); err != nil {
			return topExists(err, dst, top)
		}
		c.item(src)
		return nil
	default:
		if top {
			return fmt.Errorf("Special files (pipes, sockets, devices) can't be copied: %s", src)
		}
		st.report.Special = append(st.report.Special, src)
		return nil
	}
}

// copyFile copies one regular file in CopyBufferSize chunks. On any error
// (including cancellation through c) the partial dst is removed.
func copyFile(src, dst string, info os.FileInfo, st *copyState) (err error) {
	c := st.c
	in, err := openSource(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm()|0o200)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			out.Close()
			os.Remove(dst)
		}
	}()
	if c == nil {
		if _, err = io.Copy(out, in); err != nil {
			return err
		}
	} else {
		buf := make([]byte, CopyBufferSize)
		for {
			if err = st.wait(); err != nil {
				return err
			}
			n, rerr := in.Read(buf)
			if n > 0 {
				if _, err = out.Write(buf[:n]); err != nil {
					return err
				}
				c.progress(int64(n))
			}
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				return rerr
			}
		}
	}
	if err = out.Close(); err != nil {
		os.Remove(dst)
		return err
	}
	CopyXattrs(src, dst)
	os.Chmod(dst, info.Mode().Perm())
	return os.Chtimes(dst, info.ModTime(), info.ModTime())
}

func run(name string, args ...string) error {
	out, err := runTool(filepath.Base(name), name, args...)
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("%s: %v: %s", name, err, msg)
		}
		return fmt.Errorf("%s: %v", name, err)
	}
	return nil
}

// start launches a command without waiting for it to finish (a GUI app
// that lives on its own: no timeout; the process is reaped when it exits).
func start(name string, args ...string) error {
	return startIn("", name, args...)
}

func startIn(dir, name string, args ...string) error {
	cmd, err := execx.Command(context.Background(), execx.Spec{Name: name, Args: args, Dir: dir, Detached: true})
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

// trashByRename moves path into trashDir under a unique name.
func trashByRename(path, trashDir string) (string, error) {
	if err := os.MkdirAll(trashDir, 0o700); err != nil {
		return "", err
	}
	target := UniquePath(trashDir, filepath.Base(path), isDir(path))
	if err := MovePath(path, target); err != nil {
		var pe *PartialMoveError
		if errors.As(err, &pe) {
			return target, err // copied into the trash, source partly left
		}
		return "", err
	}
	return target, nil
}

func isDir(p string) bool {
	fi, err := os.Lstat(p)
	return err == nil && fi.IsDir()
}

// ---------------------------------------------------------------- test

// Test is the --test implementation: open/reveal/terminal only log, trash
// moves into $STROM_TRASH or <tmp>/strom-trash.
type Test struct {
	Log *log.Logger
	Dir string
}

// NewTest returns a Test platform using $STROM_TRASH or <tmp>/strom-trash.
func NewTest(logger *log.Logger) *Test {
	dir := os.Getenv("STROM_TRASH")
	if dir == "" {
		dir = filepath.Join(os.TempDir(), "strom-trash")
	}
	if logger == nil {
		logger = log.New(io.Discard, "", 0)
	}
	return &Test{Log: logger, Dir: dir}
}

func (t *Test) Open(p string) error     { t.Log.Printf("[test] open %s", p); return nil }
func (t *Test) Reveal(p string) error   { t.Log.Printf("[test] reveal %s", p); return nil }
func (t *Test) Terminal(p string) error { t.Log.Printf("[test] terminal %s", p); return nil }
func (t *Test) Trash(p string) (string, error) {
	target, err := trashByRename(p, t.Dir)
	if err == nil {
		t.Log.Printf("[test] trash %s -> %s", p, target)
	}
	return target, err
}

// openSource opens a file to copy (a seam for tests).
var openSource = os.Open

// topExists turns "dst already exists" on the top-level item of a copy into
// a *TargetExistsError so callers don't clean up somebody else's item.
func topExists(err error, dst string, top bool) error {
	if top && errors.Is(err, fs.ErrExist) {
		return &TargetExistsError{dst}
	}
	return err
}
