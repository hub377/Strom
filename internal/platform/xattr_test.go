package platform

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSplitNames(t *testing.T) {
	got := splitNames([]byte("user.a\x00user.b\x00\x00user.c"))
	if len(got) != 3 || got[0] != "user.a" || got[2] != "user.c" {
		t.Errorf("%q", got)
	}
	if len(splitNames(nil)) != 0 {
		t.Error("nil")
	}
}

func TestXattrNameMapping(t *testing.T) {
	want := "com.apple.quarantine"
	if runtime.GOOS == "linux" {
		want = "user.com.apple.quarantine"
	}
	if got := osXattrName(QuarantineXattr); got != want {
		t.Errorf("%s → %s", QuarantineXattr, got)
	}
	if osXattrName("user.x") != "user.x" {
		t.Error("user.x changed")
	}
}

func TestCopyXattrsBestEffort(t *testing.T) {
	dir := t.TempDir()
	if !XattrSupported(dir) {
		t.Skip("no user xattrs")
	}
	src := filepath.Join(dir, "src")
	os.WriteFile(src, []byte("x"), 0o644)
	// real-format values: macOS checks the quarantine format and removes an all-zero FinderInfo
	q := []byte("0083;6740a1b2;Strom;")
	SetXattr(src, QuarantineXattr, q)
	fi := make([]byte, 32)
	copy(fi, "TEXTttxt")
	SetXattr(src, "com.apple.FinderInfo", fi)
	dst := filepath.Join(dir, "dst")
	os.WriteFile(dst, []byte("y"), 0o644)
	CopyXattrs(src, dst)
	if got := string(Quarantine(dst)); !strings.HasPrefix(got, "0083;") {
		t.Errorf("quarantine not copied: %q", got)
	}
	if v, err := GetXattr(dst, "com.apple.FinderInfo"); err != nil || len(v) != 32 || string(v[:4]) != "TEXT" {
		t.Errorf("FinderInfo %v %v", v, err)
	}
	// missing source / symlinks / nil values never panic or fail
	CopyXattrs(filepath.Join(dir, "missing"), dst)
	os.Symlink(src, filepath.Join(dir, "ln"))
	CopyXattrs(filepath.Join(dir, "ln"), dst)
	ApplyQuarantine(dst, nil)
	ApplyQuarantine(filepath.Join(dir, "missing"), []byte("q"))
}

// QA2-23: one unreadable file must not abort a lenient folder copy.
func TestCopyTreeCtlContinuesAfterUnreadable(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src")
	os.MkdirAll(filepath.Join(src, "sub"), 0o755)
	for _, n := range []string{"a.txt", "bad.txt", "sub/c.txt"} {
		os.WriteFile(filepath.Join(src, n), []byte(n), 0o644)
	}
	orig := openSource
	defer func() { openSource = orig }()
	openSource = func(p string) (*os.File, error) {
		if filepath.Base(p) == "bad.txt" {
			return nil, &os.PathError{Op: "open", Path: p, Err: os.ErrPermission}
		}
		return orig(p)
	}
	dst := filepath.Join(t.TempDir(), "dst")
	rep, err := CopyTreeCtl(src, dst, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Failed) != 1 || filepath.Base(rep.Failed[0].Path) != "bad.txt" {
		t.Errorf("report %+v", rep)
	}
	for _, n := range []string{"a.txt", "sub/c.txt"} {
		if _, err := os.Stat(filepath.Join(dst, n)); err != nil {
			t.Errorf("%s not copied", n)
		}
	}
	if _, err := os.Stat(filepath.Join(dst, "bad.txt")); err == nil {
		t.Error("bad.txt exists")
	}
	// strict CopyTree (used by moves) still fails
	if err := CopyTree(src, filepath.Join(t.TempDir(), "strict")); err == nil {
		t.Error("strict copy did not fail")
	}
	// a cancel aborts even a lenient copy
	stop := &CopyControl{Wait: func() error { return os.ErrClosed }}
	if _, err := CopyTreeCtl(src, filepath.Join(t.TempDir(), "c"), stop); err != os.ErrClosed {
		t.Errorf("cancel: %v", err)
	}
}
