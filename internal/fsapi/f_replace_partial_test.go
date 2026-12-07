package fsapi

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"strom/internal/platform"
)

// refusingTrash is a platform whose Trash always fails, as on a network
// share without a Trash.
type refusingTrash struct{ t *platform.Test }

func (p *refusingTrash) Open(path string) error     { return p.t.Open(path) }
func (p *refusingTrash) Reveal(path string) error   { return p.t.Reveal(path) }
func (p *refusingTrash) Terminal(path string) error { return p.t.Terminal(path) }
func (p *refusingTrash) Trash(path string) (string, error) {
	return "", errors.New("The volume has no Trash")
}

// secondVolume returns a new folder on another file system than dir
// (tmpfs /dev/shm), or skips the test.
func secondVolume(t *testing.T, dir string) string {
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

// A replace by move across volumes whose copy is complete but whose source
// could only partly be removed (a PartialMoveError) holds the only complete
// copy of what already left the source in its temp name. When the old item
// then can't go to the Trash, the rollback must keep that copy (visible next
// to the target), never remove it.
func TestReplaceRollbackKeepsPartlyMovedContent(t *testing.T) {
	root := t.TempDir()
	vol := secondVolume(t, root)
	tp := platform.NewTest(nil)
	tp.Dir = t.TempDir()
	api := New(Options{Platform: &refusingTrash{tp}, Home: root, ConfigDir: t.TempDir()})
	t.Cleanup(api.Close)
	src := filepath.Join(root, "Inbox", "Photos")
	files := []string{"a.jpg", "b.jpg", "c.jpg"}
	for _, n := range files {
		if err := os.MkdirAll(src, 0o755); err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(src, n), []byte("photo "+n), 0o644)
	}
	target := filepath.Join(vol, "Backup", "Photos")
	os.MkdirAll(target, 0o755)
	os.WriteFile(filepath.Join(target, "old.jpg"), []byte("old"), 0o644)
	// removing the source stops half-way: a.jpg and b.jpg are gone
	defer platform.SetTestRemoveMovedSource(func(p string) error {
		os.Remove(filepath.Join(p, "a.jpg"))
		os.Remove(filepath.Join(p, "b.jpg"))
		return &os.PathError{Op: "unlinkat", Path: filepath.Join(p, "c.jpg"), Err: syscall.EBUSY}
	})()

	_, err := api.replaceInto(src, target, true, nil)
	if err == nil {
		t.Fatal("the replace should fail: the old item can't go to the Trash")
	}
	if b, _ := os.ReadFile(filepath.Join(target, "old.jpg")); string(b) != "old" {
		t.Fatal("the old item was changed")
	}
	kept := filepath.Join(vol, "Backup", "Photos 2")
	for _, n := range files {
		b, rerr := os.ReadFile(filepath.Join(kept, n))
		if rerr != nil || string(b) != "photo "+n {
			_, inSrc := os.Lstat(filepath.Join(src, n))
			t.Fatalf("the moved %s is lost (still in the source: %v): %v; error: %v", n, inSrc == nil, rerr, err)
		}
	}
	if !strings.Contains(err.Error(), "Photos 2") {
		t.Errorf("the error should say where the moved content is: %v", err)
	}
	if tmp := hiddenTemps(t, filepath.Join(vol, "Backup")); len(tmp) != 0 {
		t.Errorf("temp left behind: %v", tmp)
	}
}
