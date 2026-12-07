package mind

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"strom/internal/store"
)

// stores#4: a passage index written by a newer Strom is reported and never
// overwritten, and neither are its per-file passage documents (DESIGN §12.1,
// AD-3).
func TestNewerPassageIndexIsReportedAndNeverOverwritten(t *testing.T) {
	f := newFix(t)
	a := f.write("Documents/minutes.txt", "Meeting minutes for Project Alpha", 0)
	f.index()
	f.m.IndexPassagesNow(context.Background())
	ps := f.m.passages()
	idx, doc := ps.indexPath(), ps.docPath(passageKey(a))
	t.Cleanup(func() { store.Clear(idx) })
	if err := f.m.Close(); err != nil {
		t.Fatal(err)
	}

	// what a newer Strom left: its index, its document for the file and the
	// document of a file this version does not know
	var d passageIndexDisk
	if err := readGobGz(idx, &d); err != nil {
		t.Fatal(err)
	}
	d.Version, d.LastRun = passageStoreVersion+1, 4242
	if err := writeGobGz(idx, d); err != nil {
		t.Fatal(err)
	}
	newer := passageDoc{Path: a, Passages: []Passage{{Text: "passage text of the newer format"}}}
	if err := writeGobGz(doc, newer); err != nil {
		t.Fatal(err)
	}
	other := ps.docPath(passageKey(filepath.Join(f.docs, "elsewhere.txt")))
	if err := writeGobGz(other, newer); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * orphanGrace)
	os.Chtimes(other, old, old)

	f.open()
	f.index()
	f.m.IndexPassagesNow(context.Background())
	f.m.sweepOrphanPassages(true)
	if err := f.m.Close(); err != nil {
		t.Fatal(err)
	}

	if is, ok := store.IssueOf(idx); !ok || is.Kind != store.KindNewer || !store.ReadOnly(idx) {
		t.Errorf("newer passage index not reported read-only: issue %+v (%v), read-only %v", is, ok, store.ReadOnly(idx))
	}
	var back passageIndexDisk
	if err := readGobGz(idx, &back); err != nil || back.Version != passageStoreVersion+1 || back.LastRun != 4242 {
		t.Errorf("the newer index was overwritten: version %d, last run %d, err %v", back.Version, back.LastRun, err)
	}
	var bd passageDoc
	if err := readGobGz(doc, &bd); err != nil || len(bd.Passages) != 1 || bd.Passages[0].Text != newer.Passages[0].Text {
		t.Errorf("the newer passage document was overwritten: %+v, err %v", bd, err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Errorf("a passage document of the newer index was deleted: %v", err)
	}

	// "Delete Strom Mind data" (or removing the folder) starts a new index,
	// which is saved again
	if err := os.RemoveAll(ps.dir); err != nil {
		t.Fatal(err)
	}
	f.open()
	f.m.IndexPassagesNow(context.Background())
	if err := f.m.Close(); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.IssueOf(idx); ok || store.ReadOnly(idx) {
		t.Error("the issue of the newer index outlived the index")
	}
	if err := readGobGz(idx, &back); err != nil || back.Version != passageStoreVersion || back.Files[a] == nil {
		t.Errorf("the new passage index was not saved: version %d, err %v", back.Version, err)
	}
}
