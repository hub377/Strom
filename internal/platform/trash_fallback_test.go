package platform

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
)

// otherVolumeDir returns a new folder on another file system than dir
// (tmpfs /dev/shm in the Linux test container), or skips.
func otherVolumeDir(t *testing.T, dir string) string {
	t.Helper()
	var a, b syscall.Stat_t
	if syscall.Stat(dir, &a) != nil || syscall.Stat("/dev/shm", &b) != nil || a.Dev == b.Dev {
		t.Skip("no second file system (/dev/shm) here")
	}
	d, err := os.MkdirTemp("/dev/shm", "strom-vol-")
	if err != nil {
		t.Skip("/dev/shm not writable")
	}
	t.Cleanup(func() { os.RemoveAll(d) })
	return d
}

func failingFinder(t *testing.T, msg string) {
	t.Helper()
	orig := osascriptRun
	t.Cleanup(func() { osascriptRun = orig })
	osascriptRun = func(args ...string) ([]byte, error) { return nil, errors.New(msg) }
}

// adverse-storage#3: when Finder's delete fails, an item on another volume
// is not copied into ~/.Trash on the startup disk (which could fill it,
// with no progress and no cancel); the item stays where it is.
func TestFinderTrashFailureNeverCopiesAcrossVolumes(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	failingFinder(t, "exit status 1: Not authorized to send Apple events to Finder. (-1743)")
	vol := otherVolumeDir(t, home)
	p := filepath.Join(vol, "Big folder")
	fwrite(t, filepath.Join(p, "part.bin"), "data")
	res, err := (&Darwin{}).TrashEx(p)
	if err == nil {
		t.Fatalf("trash of an item on another volume fell back to a copy: %+v", res)
	}
	if fread(t, filepath.Join(p, "part.bin")) != "data" {
		t.Fatal("the item was removed from its volume")
	}
	if des, _ := os.ReadDir(filepath.Join(home, ".Trash")); len(des) > 0 {
		t.Fatalf("something was copied into ~/.Trash: %v", des)
	}
}

// adverse-storage#3: Cancel in Finder's "delete immediately" prompt (or any
// other "user cancelled", AppleScript error -128) means: leave the item.
func TestFinderTrashCancelledLeavesItem(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	failingFinder(t, "exit status 1: 31:45: execution error: Finder got an error: User canceled. (-128)")
	p := filepath.Join(home, "Documents", "report.txt")
	fwrite(t, p, "keep")
	res, err := (&Darwin{}).TrashEx(p)
	if err == nil {
		t.Fatalf("a trash cancelled in Finder still moved the item: %+v", res)
	}
	if fread(t, p) != "keep" {
		t.Fatal("the item was moved")
	}
}

// The fallback uses the Trash of the item's own volume (.Trashes/<uid> at
// its root) when that volume has one, by rename.
func TestFinderTrashFailureUsesVolumeTrash(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	failingFinder(t, "osascript timed out after 30s")
	vol := otherVolumeDir(t, home) // /dev/shm/strom-vol-*: its volume root is /dev/shm
	trashes := filepath.Join(filepath.Dir(vol), ".Trashes")
	if _, err := os.Lstat(trashes); err == nil {
		t.Skip("a .Trashes folder already exists there")
	}
	if err := os.Mkdir(trashes, 0o755); err != nil {
		t.Skip("can't create a volume Trash here")
	}
	t.Cleanup(func() { os.RemoveAll(trashes) })
	p := filepath.Join(vol, "clip.mov")
	fwrite(t, p, "frames")
	res, err := (&Darwin{}).TrashEx(p)
	want := filepath.Join(trashes, strconv.Itoa(os.Getuid()), "clip.mov")
	if err != nil || res.Target != want || !res.Restorable || pathPresent(p) {
		t.Fatalf("%+v %v, want %s", res, err, want)
	}
	if err := RestoreFromTrash(res.Target, p); err != nil || fread(t, p) != "frames" {
		t.Fatalf("restore: %v", err)
	}
}
