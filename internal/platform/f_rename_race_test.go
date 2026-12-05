package platform

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

// Folder rename race (F): a folder that appears at the destination after the
// check (here: just before the rename) is never replaced, and the renamed
// folder never receives the other party's items.
func TestFRenameFolderRaceNeverReplacesNewFolder(t *testing.T) {
	if !exclusiveRename {
		t.Skip("no atomic exclusive rename on this platform")
	}
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "Project Examplecorp"), filepath.Join(dir, "Archive")
	fwrite(t, filepath.Join(src, "plan.txt"), "mine")
	renameExclHook = func(_, d string) {
		if err := os.Mkdir(d, 0o755); err != nil { // a job creates its target folder
			t.Error(err)
		}
	}
	t.Cleanup(func() { renameExclHook = nil })
	err := RenameNoReplace(src, dst)
	if !errors.Is(err, fs.ErrExist) {
		t.Fatalf("rename over a folder created at the last moment: %v", err)
	}
	if fread(t, filepath.Join(src, "plan.txt")) != "mine" {
		t.Fatal("source lost")
	}
	if es, err := os.ReadDir(dst); err != nil || len(es) != 0 {
		t.Fatalf("the job's new folder was replaced or filled: %v %v", es, err)
	}
	// the same for a file that appears at the destination
	f := filepath.Join(dir, "a.txt")
	fwrite(t, f, "new")
	renameExclHook = func(_, d string) { os.WriteFile(d, []byte("PRECIOUS"), 0o644) }
	if err := RenameNoReplace(f, filepath.Join(dir, "b.txt")); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("file: %v", err)
	}
	if fread(t, filepath.Join(dir, "b.txt")) != "PRECIOUS" || fread(t, f) != "new" {
		t.Fatal("file overwritten")
	}
	// without a competitor the rename works, folders and files
	renameExclHook = nil
	if err := RenameNoReplace(src, filepath.Join(dir, "Renamed")); err != nil {
		t.Fatal(err)
	}
	if fread(t, filepath.Join(dir, "Renamed", "plan.txt")) != "mine" {
		t.Fatal("renamed folder lost its content")
	}
}

// Stress: one goroutine renames a folder back and forth while another keeps
// creating the destination folder and putting its own file in it. Items are
// never lost and never end up in the other party's folder.
func TestFRenameFolderRaceStress(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "A"), filepath.Join(dir, "B")
	fwrite(t, filepath.Join(a, "mine.txt"), "mine")
	var wg sync.WaitGroup
	var misplaced atomic.Bool
	stop := make(chan struct{})
	wg.Add(1)
	go func() { // the competitor: creates B, puts theirs.txt in, removes both
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			if os.Mkdir(b, 0o755) == nil {
				if os.WriteFile(filepath.Join(b, "theirs.txt"), []byte("theirs"), 0o644) == nil {
					if _, err := os.Stat(filepath.Join(b, "mine.txt")); err == nil {
						misplaced.Store(true) // our folder replaced theirs: theirs.txt is now in it
					}
					os.Remove(filepath.Join(b, "theirs.txt"))
				}
				os.Remove(b) // only if empty: never removes the renamed folder
			}
		}
	}()
	cur := a
	for i := 0; i < 2000; i++ {
		next := b
		if cur == b {
			next = a
		}
		if err := RenameNoReplace(cur, next); err == nil {
			cur = next
		} else if !errors.Is(err, fs.ErrExist) {
			if _, serr := os.Stat(filepath.Join(cur, "mine.txt")); serr != nil {
				close(stop)
				wg.Wait()
				t.Fatalf("rename %d: %v (and mine.txt is gone)", i, err)
			}
		}
	}
	close(stop)
	wg.Wait()
	if !exclusiveRename {
		return // the generic fallback keeps a narrow window
	}
	if fread(t, filepath.Join(cur, "mine.txt")) != "mine" {
		t.Fatal("mine.txt lost")
	}
	if misplaced.Load() {
		t.Fatal("a rename replaced the competitor's new folder")
	}
	es, _ := os.ReadDir(cur)
	if len(es) != 1 {
		t.Fatalf("the renamed folder holds foreign items: %v", es)
	}
}
