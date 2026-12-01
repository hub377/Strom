package platform

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// otherDeviceDir returns a temp dir on a different device than t.TempDir()
// (/dev/shm on Linux), or skips.
func otherDeviceDir(t *testing.T, ref string) string {
	t.Helper()
	var a, b syscall.Stat_t
	if syscall.Stat(ref, &a) != nil || syscall.Stat("/dev/shm", &b) != nil || a.Dev == b.Dev {
		t.Skip("no second device")
	}
	d, err := os.MkdirTemp("/dev/shm", "strom-xdev-")
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { os.RemoveAll(d) })
	return d
}

func TestMovePathCrossDevice(t *testing.T) {
	src0 := t.TempDir()
	other := otherDeviceDir(t, src0)
	src := filepath.Join(src0, "tree")
	os.MkdirAll(filepath.Join(src, "sub"), 0o755)
	os.WriteFile(filepath.Join(src, "sub", "f.txt"), []byte("f"), 0o644)
	if err := syscall.Mkfifo(filepath.Join(src, "pipe"), 0o644); err != nil {
		t.Skip(err)
	}
	dst := filepath.Join(other, "tree")
	skipped, err := MovePathReport(src, dst)
	if err != nil {
		t.Fatal(err)
	}
	if len(skipped) != 1 || filepath.Base(skipped[0]) != "pipe" {
		t.Errorf("skipped %v", skipped)
	}
	if _, err := os.Stat(src); !errors.Is(err, os.ErrNotExist) {
		t.Error("source left")
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "sub", "f.txt")); string(b) != "f" {
		t.Error("content")
	}
}

func TestMovePathCrossDeviceReadOnlySource(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses permissions")
	}
	src0 := t.TempDir()
	other := otherDeviceDir(t, src0)
	src := filepath.Join(src0, "tree")
	ro := filepath.Join(src, "ro")
	os.MkdirAll(ro, 0o755)
	os.WriteFile(filepath.Join(ro, "keep.txt"), []byte("k"), 0o644)
	os.WriteFile(filepath.Join(src, "top.txt"), []byte("t"), 0o644)
	os.Chmod(ro, 0o555)
	defer os.Chmod(ro, 0o755)
	dst := filepath.Join(other, "tree")
	if err := MovePath(src, dst); err == nil {
		t.Fatal("expected error")
	}
	// nothing copied, nothing deleted
	if _, err := os.Stat(dst); !errors.Is(err, os.ErrNotExist) {
		t.Error("dst created")
	}
	for _, p := range []string{filepath.Join(src, "top.txt"), filepath.Join(ro, "keep.txt")} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("source damaged: %s", p)
		}
	}
}

func TestPartialMoveErrorUnwrap(t *testing.T) {
	e := &PartialMoveError{Err: os.ErrPermission}
	if !errors.Is(e, os.ErrPermission) {
		t.Error("unwrap")
	}
	var pe *PartialMoveError
	if !errors.As(error(e), &pe) {
		t.Error("as")
	}
}
