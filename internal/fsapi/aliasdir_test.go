package fsapi

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// Helpers for tests about folders that have more than one spelling, as on
// a Mac: names that differ only in case on the default (case-insensitive)
// APFS volume, and firmlinks such as /System/Volumes/Data/Users for /Users.

// foldsCase reports whether the file system of dir ignores case in names:
// both spellings are the same file system object, as on APFS.
func foldsCase(dir string) bool {
	p := filepath.Join(dir, "CaseProbe")
	if os.WriteFile(p, nil, 0o644) != nil {
		return false
	}
	defer os.Remove(p)
	a, err1 := os.Lstat(p)
	b, err2 := os.Lstat(filepath.Join(dir, "caseprobe"))
	return err1 == nil && err2 == nil && os.SameFile(a, b)
}

// caseInsensitiveDir returns an empty folder on a file system that ignores
// case but keeps it, like the default APFS volume: the test's temp folder
// where it already is one (macOS), else a ciopfs mount (Linux, as root, with
// ciopfs installed). Otherwise the test is skipped.
func caseInsensitiveDir(t *testing.T) string {
	t.Helper()
	if d := t.TempDir(); foldsCase(d) {
		return d
	}
	if runtime.GOOS != "linux" || os.Geteuid() != 0 {
		t.Skip("needs a case-insensitive file system (macOS, or ciopfs as root on Linux)")
	}
	bin, err := exec.LookPath("ciopfs")
	if err != nil {
		t.Skip("needs a case-insensitive file system: ciopfs is not installed")
	}
	back, mnt := t.TempDir(), t.TempDir()
	// use_ino: every spelling of a name has the backing file's inode, as on
	// APFS (otherwise FUSE numbers each spelling on its own). No kernel
	// caching: the kernel keeps one entry per spelling, and a cached one
	// would still show an item that was replaced through another spelling.
	opts := "use_ino,readdir_ino,hard_remove,entry_timeout=0,negative_timeout=0,attr_timeout=0,direct_io"
	if out, err := exec.Command(bin, back, mnt, "-o", opts).CombinedOutput(); err != nil {
		t.Skipf("ciopfs: %v %s", err, out)
	}
	// runs before the temp folders are removed (cleanups run last first)
	t.Cleanup(func() { exec.Command("umount", "-l", mnt).Run() })
	if !foldsCase(mnt) {
		t.Skip("the ciopfs mount does not ignore case like APFS")
	}
	return mnt
}

// aliasDir returns a second path to the folder real that has no symlink in
// it: the firmlink path under /System/Volumes/Data (macOS) or a bind mount
// (Linux, as root). Otherwise the test is skipped.
func aliasDir(t *testing.T, real string) string {
	t.Helper()
	ri, err := os.Stat(real)
	if err != nil {
		t.Fatal(err)
	}
	switch runtime.GOOS {
	case "darwin":
		rr, err := filepath.EvalSymlinks(real)
		if err != nil {
			t.Fatal(err)
		}
		alias := filepath.Join("/System/Volumes/Data", rr)
		if ai, err := os.Stat(alias); err == nil && os.SameFile(ri, ai) {
			return alias
		}
	case "linux":
		if os.Geteuid() == 0 {
			alias := t.TempDir()
			if exec.Command("mount", "--bind", real, alias).Run() == nil {
				t.Cleanup(func() { exec.Command("umount", "-l", alias).Run() })
				return alias
			}
		}
	}
	t.Skip("needs a second path to a folder without symlinks (a firmlink or a bind mount)")
	return ""
}
