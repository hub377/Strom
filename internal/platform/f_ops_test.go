package platform

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func fwrite(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fread(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// forceCrossDevice makes every rename of a non-temp name fail with EXDEV, as
// moving to another volume would.
func forceCrossDevice(t *testing.T, before func(src, dst string)) {
	t.Helper()
	orig := renameFn
	t.Cleanup(func() { renameFn = orig })
	renameFn = func(src, dst string) error {
		if !strings.Contains(filepath.Base(src), ".strom-tmp-") {
			return &os.LinkError{Op: "rename", Old: src, New: dst, Err: syscall.EXDEV}
		}
		if before != nil {
			before(src, dst)
		}
		return renameNoReplaceGeneric(src, dst)
	}
}

func TestFMoveNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	fwrite(t, src, "new")
	fwrite(t, dst, "PRECIOUS")
	err := MovePath(src, dst)
	if !errors.Is(err, fs.ErrExist) {
		t.Fatalf("same-device move over an existing file: %v", err)
	}
	if fread(t, dst) != "PRECIOUS" || fread(t, src) != "new" {
		t.Fatal("a move overwrote or lost a file")
	}
}

func TestFCrossDeviceMoveExistingTargetSurvives(t *testing.T) {
	forceCrossDevice(t, nil)
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	fwrite(t, src, "new")
	fwrite(t, dst, "PRECIOUS")
	err := MovePath(src, dst)
	var te *TargetExistsError
	if !errors.As(err, &te) {
		t.Fatalf("want TargetExistsError, got %v", err)
	}
	if fread(t, dst) != "PRECIOUS" || fread(t, src) != "new" {
		t.Fatal("pre-existing target was removed or source lost")
	}
}

func TestFCrossDeviceMoveRaceKeepsForeignTarget(t *testing.T) {
	// somebody creates dst after the copy finished, before the rename
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	forceCrossDevice(t, func(_, d string) { fwrite(t, d, "FOREIGN") })
	fwrite(t, src, "new")
	if err := MovePath(src, dst); err == nil || !errors.Is(err, fs.ErrExist) {
		t.Fatalf("want exists error, got %v", err)
	}
	if fread(t, dst) != "FOREIGN" || fread(t, src) != "new" {
		t.Fatal("foreign target removed or source lost")
	}
	des, _ := os.ReadDir(dir)
	for _, de := range des {
		if strings.HasPrefix(de.Name(), ".strom-tmp-") {
			t.Errorf("temp left behind: %s", de.Name())
		}
	}
}

func TestFCrossDeviceMoveVerifiesAndKeepsMtime(t *testing.T) {
	forceCrossDevice(t, nil)
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "d"), filepath.Join(dir, "out")
	fwrite(t, filepath.Join(src, "x", "f.txt"), "hello")
	old := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	os.Chtimes(filepath.Join(src, "x", "f.txt"), old, old)
	if _, err := MovePathCtl(src, dst, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(src); err == nil {
		t.Error("source not removed")
	}
	fi, err := os.Stat(filepath.Join(dst, "x", "f.txt"))
	if err != nil || !fi.ModTime().Equal(old) {
		t.Fatalf("copy %v %v, want mtime %v", fi, err, old)
	}
	if err := verifyCopy(filepath.Join(dst), filepath.Join(dst)); err != nil {
		t.Fatal(err)
	}
	// a truncated copy is caught
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	fwrite(t, a, "12345")
	fwrite(t, b, "123")
	if err := verifyCopy(a, b); err == nil {
		t.Fatal("size mismatch not detected")
	}
}

func TestFCleanupFailedCopyKeepsExisting(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	fwrite(t, src, "x")
	fwrite(t, dst, "PRECIOUS")
	_, err := CopyTreeCtl(src, dst, nil)
	var te *TargetExistsError
	if !errors.As(err, &te) {
		t.Fatalf("got %v", err)
	}
	CleanupFailedCopy(dst, err)
	if fread(t, dst) != "PRECIOUS" {
		t.Fatal("existing target removed")
	}
}

// The journal logic of the Finder trash is tested with a fake osascript: it
// "trashes" the file by moving it and answers with the POSIX path, as Finder
// does. The AppleScript text itself can only be confirmed on a Mac.
func TestFFinderTrashIsRestorable(t *testing.T) {
	dir, trash := t.TempDir(), t.TempDir()
	orig := osascriptRun
	t.Cleanup(func() { osascriptRun = orig })
	var gotArgs []string
	osascriptRun = func(args ...string) ([]byte, error) {
		gotArgs = args
		p := args[len(args)-1]
		to := filepath.Join(trash, filepath.Base(p))
		if err := os.Rename(p, to); err != nil {
			return nil, err
		}
		return []byte(to + "\n"), nil
	}
	p := filepath.Join(dir, "a.txt")
	fwrite(t, p, "content")
	d := &Darwin{}
	res, err := d.TrashEx(p)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(trash, "a.txt")
	if res.Target != want || !res.Restorable {
		t.Fatalf("result %+v, want restorable %s", res, want)
	}
	// the path is an argument, never part of the script text
	for _, a := range gotArgs[:len(gotArgs)-1] {
		if strings.Contains(a, dir) {
			t.Errorf("path interpolated into script text: %q", a)
		}
	}
	if err := RestoreFromTrash(res.Target, p); err != nil || fread(t, p) != "content" {
		t.Fatalf("restore: %v", err)
	}
}

func TestFFinderTrashFailureFallsBackToHomeTrash(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	orig := osascriptRun
	t.Cleanup(func() { osascriptRun = orig })
	osascriptRun = func(args ...string) ([]byte, error) { return nil, errors.New("osascript timed out after 30s") }
	p := filepath.Join(t.TempDir(), "a.txt")
	fwrite(t, p, "x")
	res, err := (&Darwin{}).TrashEx(p)
	if err != nil || !res.Restorable || !strings.HasPrefix(res.Target, filepath.Join(home, ".Trash")) {
		t.Fatalf("%+v %v", res, err)
	}
	if err := RestoreFromTrash(res.Target, p); err != nil {
		t.Fatal(err)
	}
}

func TestFRunToolTimeout(t *testing.T) {
	old := ExecTimeouts["sleep"]
	ExecTimeouts["sleep"] = 200 * time.Millisecond
	t.Cleanup(func() {
		if old == 0 {
			delete(ExecTimeouts, "sleep")
		} else {
			ExecTimeouts["sleep"] = old
		}
	})
	start := time.Now()
	_, err := runTool("sleep", "sleep", "30")
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("got %v", err)
	}
	if time.Since(start) > 10*time.Second {
		t.Fatal("not killed")
	}
}
