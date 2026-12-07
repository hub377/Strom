package mind

import (
	"os"
	"path/filepath"
	"testing"

	"strom/internal/store"
)

// adverse-storage#6: a failed write of the passage index leaves the store
// dirty, so the next save (the periodic one, or the one at quit) writes it.
func TestPassageSaveFailureKeepsDirty(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "passages")
	ps := newPassageStore(dir)
	ps.mu.Lock()
	ps.ensureLocked()
	ps.files["/example/notes.txt"] = &PassageFileMeta{Key: passageKey("/example/notes.txt")}
	ps.dirty = true
	ps.mu.Unlock()
	// a folder where the index goes makes the final rename fail
	if err := os.MkdirAll(filepath.Join(ps.indexPath(), "obstacle"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := ps.save(false); err == nil {
		t.Fatal("save over a folder succeeded")
	}
	ps.mu.Lock()
	dirty := ps.dirty
	ps.mu.Unlock()
	if !dirty {
		t.Fatal("the store is not dirty after a failed save")
	}
	if is, ok := store.IssueOf(ps.indexPath()); !ok || is.Kind != store.KindWriteFailed || is.ReadOnly {
		t.Fatalf("no write-failed issue for the banner: %+v %v", is, ok)
	}
	os.RemoveAll(ps.indexPath())
	if err := ps.save(false); err != nil {
		t.Fatal(err)
	}
	var back passageIndexDisk
	if err := readGobGz(ps.indexPath(), &back); err != nil || back.Files["/example/notes.txt"] == nil {
		t.Fatalf("the retried save did not write the index: %v", err)
	}
	if is, ok := store.IssueOf(ps.indexPath()); ok {
		t.Fatalf("the write-failed issue stayed after a good save: %+v", is)
	}
}

// adverse-storage#6: a failed write of graph.json.gz is reported for the
// banner and cleared by the next good save.
func TestMindSaveFailureIsReported(t *testing.T) {
	f := newFix(t)
	f.write("Documents/notes.txt", "notes for Example Ltd", 0)
	f.index()
	gpath := filepath.Join(f.dir, "graph.json.gz")
	os.Remove(gpath)
	if err := os.MkdirAll(filepath.Join(gpath, "obstacle"), 0o700); err != nil {
		t.Fatal(err)
	}
	f.m.mu.Lock()
	f.m.dirty = true
	f.m.mu.Unlock()
	if err := f.m.Save(); err == nil {
		t.Fatal("save over a folder succeeded")
	}
	if is, ok := store.IssueOf(gpath); !ok || is.Kind != store.KindWriteFailed {
		t.Fatalf("no write-failed issue for the banner: %+v %v", is, ok)
	}
	os.RemoveAll(gpath)
	if err := f.m.Save(); err != nil {
		t.Fatal(err)
	}
	if is, ok := store.IssueOf(gpath); ok {
		t.Fatalf("the write-failed issue stayed after a good save: %+v", is)
	}
}
