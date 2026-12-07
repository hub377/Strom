package mind

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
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

// passageDataHolds reports the files under the passages folder (index,
// copies, passage files; gzip or not) whose content holds needle.
func passageDataHolds(t *testing.T, dir, needle string) []string {
	t.Helper()
	var out []string
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		if zr, err := gzip.NewReader(bytes.NewReader(b)); err == nil {
			if u, err := io.ReadAll(zr); err == nil {
				b = u
			}
		}
		if bytes.Contains(b, []byte(needle)) {
			out = append(out, p)
		}
		return nil
	})
	return out
}

// stores#4 (review): Off and Forget still delete the passages of their
// files when the passage index was written by a newer Strom and is left
// read-only: the newer index (its word index lists the file) and the file's
// passage document go, no copy of them is kept, and a restart does not bring
// them back (PRIVACY.md).
func TestNewerPassageIndexStillPurgedByOffAndForget(t *testing.T) {
	for _, how := range []string{"off", "forget"} {
		t.Run(how, func(t *testing.T) {
			f := newFix(t)
			priv := filepath.Join(f.docs, "Private")
			o := &offSwitch{dir: priv}
			f.m.SetModels(o)
			secret := f.write("Documents/Private/secret.txt", "quayside zircon settlement for Project Alpha", 0)
			keep := f.write("Documents/Public/keep.txt", "public meeting notes", 0)
			f.index()
			f.m.IndexPassagesNow(context.Background())
			ps := f.m.passages()
			idx := ps.indexPath()
			t.Cleanup(func() { store.Clear(idx) })
			if err := f.m.Close(); err != nil {
				t.Fatal(err)
			}
			var d passageIndexDisk
			if err := readGobGz(idx, &d); err != nil {
				t.Fatal(err)
			}
			if d.Files[secret] == nil || d.Files[keep] == nil {
				t.Fatalf("setup: files not indexed: %v", d.Files)
			}
			d.Version = passageStoreVersion + 1 // what a newer Strom left
			if err := writeGobGz(idx, d); err != nil {
				t.Fatal(err)
			}
			old := time.Now().Add(-2 * orphanGrace)
			for _, m := range d.Files {
				os.Chtimes(ps.docPath(m.Key), old, old)
			}

			f.open()
			f.m.SetModels(o)
			f.index()
			f.m.IndexPassagesNow(context.Background())
			if !store.ReadOnly(idx) {
				t.Error("the newer passage index is not reported read-only")
			}
			if how == "off" {
				o.off.Store(true)
				f.m.PurgeDerived(priv)
			} else if _, err := f.m.ForgetFolder(priv); err != nil {
				t.Fatal(err)
			}
			f.m.sweepOrphanPassages(true)
			ps = f.m.passages()
			for _, needle := range []string{secret, "zircon"} {
				if got := passageDataHolds(t, ps.dir, needle); len(got) > 0 {
					t.Errorf("after the purge, %q is still in %v", needle, got)
				}
			}
			if _, ok := store.IssueOf(idx); ok || store.ReadOnly(idx) {
				t.Error("the newer-index issue outlived the deleted index")
			}

			// a restart indexes the files that may still be indexed, and only those
			if err := f.m.Close(); err != nil {
				t.Fatal(err)
			}
			f.open()
			f.m.SetModels(o)
			f.index()
			f.m.ReconcilePassages()
			f.m.IndexPassagesNow(context.Background())
			f.m.sweepOrphanPassages(true)
			if err := f.m.Close(); err != nil {
				t.Fatal(err)
			}
			for _, needle := range []string{secret, "zircon"} {
				if got := passageDataHolds(t, ps.dir, needle); len(got) > 0 {
					t.Errorf("after a restart, %q is back in %v", needle, got)
				}
			}
			var back passageIndexDisk
			if err := readGobGz(idx, &back); err != nil || back.Version != passageStoreVersion || back.Files[keep] == nil {
				t.Errorf("the passage index was not rebuilt for the other files: version %d, err %v", back.Version, err)
			}
		})
	}
}
