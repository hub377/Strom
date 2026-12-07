package mind

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

// wrongNodes lists the file nodes whose path is not on disk or that are
// marked gone although their file exists.
func (f *fix) wrongNodes() []string {
	f.t.Helper()
	f.m.mu.RLock()
	defer f.m.mu.RUnlock()
	var bad []string
	for _, n := range f.m.g.Nodes {
		if n.Kind != KindFile {
			continue
		}
		_, err := os.Stat(n.Path)
		switch {
		case err != nil && n.Gone == 0:
			bad = append(bad, "not on disk: "+n.Path)
		case err == nil && n.Gone != 0:
			bad = append(bad, "marked gone: "+n.Path)
		case f.m.g.byPath[n.Path] != n.ID:
			bad = append(bad, "not listed under its path: "+n.Path)
		}
	}
	sort.Strings(bad)
	return bad
}

func (f *fix) purgeGoneAfter(d time.Duration) int {
	f.clock.t = f.clock.t.Add(d)
	f.m.mu.Lock()
	defer f.m.mu.Unlock()
	return f.m.purgeGoneLocked()
}

// concurrent-actors#3: a batch rename that shifts folder names (Ch1→Ch2,
// Ch2→Ch3, Ch3→Ch4) and is told to Strom Mind as a change of the parent
// keeps every file at its real path, none marked gone, and the user's link
// survives the purge of gone nodes.
func TestFolderShiftRenameKeepsChildren(t *testing.T) {
	f := newFix(t)
	f.write("Documents/Ch1/a1.txt", "alpha one", 0)
	b2 := f.write("Documents/Ch2/b2.txt", "bravo two", 0)
	f.write("Documents/Ch2/Sub/deep.txt", "delta deep", 0)
	f.write("Documents/Ch3/c3.txt", "charlie three", 0)
	f.write("Documents/Ch1/same.txt", "one", 0)
	f.write("Documents/Ch2/same.txt", "two", 0)
	other := f.write("Documents/notes.txt", "notes", 0)
	f.index()
	if _, err := f.m.Link(b2, other, "see also", ""); err != nil {
		t.Fatal(err)
	}
	d := f.docs
	for _, mv := range [][2]string{{"Ch3", "Ch4"}, {"Ch2", "Ch3"}, {"Ch1", "Ch2"}} {
		if err := os.Rename(filepath.Join(d, mv[0]), filepath.Join(d, mv[1])); err != nil {
			t.Fatal(err)
		}
	}
	f.m.ObserveDirs([]string{d})
	if bad := f.wrongNodes(); len(bad) > 0 {
		t.Fatalf("after the parent rescan: %v", bad)
	}
	if n := f.purgeGoneAfter(11 * time.Minute); n != 0 {
		t.Fatalf("purged %d nodes", n)
	}
	nb := f.node(filepath.Join(d, "Ch3", "b2.txt"))
	no := f.node(other)
	f.m.mu.RLock()
	linked := f.m.g.edge(EdgeLinked, nb.ID, no.ID) != nil
	f.m.mu.RUnlock()
	if !linked {
		t.Fatal("the user's link from b2.txt was lost")
	}
}

// concurrent-actors#3: Archive→Archive 2023 and Current→Archive in one batch.
func TestFolderRotateRenameKeepsChildren(t *testing.T) {
	f := newFix(t)
	f.write("Documents/Archive/old.txt", "old stuff", 0)
	f.write("Documents/Current/new.txt", "new stuff", 0)
	f.index()
	d := f.docs
	os.Rename(filepath.Join(d, "Archive"), filepath.Join(d, "Archive 2023"))
	os.Rename(filepath.Join(d, "Current"), filepath.Join(d, "Archive"))
	f.m.ObserveDirs([]string{d})
	if bad := f.wrongNodes(); len(bad) > 0 {
		t.Fatalf("after the parent rescan: %v", bad)
	}
	if n := f.purgeGoneAfter(11 * time.Minute); n != 0 {
		t.Fatalf("purged %d nodes", n)
	}
}

// concurrent-actors#3: a folder deleted and another renamed to its name: only
// the deleted folder's files are gone.
func TestFolderReplacedByRenameMarksOnlyDeletedGone(t *testing.T) {
	f := newFix(t)
	gone := f.write("Documents/Archive/old.txt", "old stuff", 0)
	f.write("Documents/Current/new.txt", "new stuff", 0)
	f.index()
	d := f.docs
	os.RemoveAll(filepath.Join(d, "Archive"))
	os.Rename(filepath.Join(d, "Current"), filepath.Join(d, "Archive"))
	f.m.ObserveDirs([]string{d})
	f.m.mu.RLock()
	var oldGone bool
	for _, n := range f.m.g.Nodes {
		if n.Name == "old.txt" {
			oldGone = n.Gone != 0
		}
	}
	f.m.mu.RUnlock()
	if !oldGone {
		t.Fatalf("the deleted %s is not marked gone", gone)
	}
	if bad := f.wrongNodes(); len(bad) > 0 {
		t.Fatalf("after the parent rescan: %v", bad)
	}
}

// A deleted folder that holds a nested watched folder marks that folder's
// files gone too: the nested root's node has no "in" edge, and the files
// below it are reached through it.
func TestDeletedFolderMarksNestedRootFilesGone(t *testing.T) {
	f := newFix(t)
	in := f.write("Documents/Proj/Inner/in.txt", "inner notes", 0)
	f.write("Documents/Proj/Inner/Deeper/deep.txt", "deeper notes", 0)
	inner := filepath.Join(f.docs, "Proj", "Inner")
	if _, err := f.m.UpdateSettings(SettingsPatch{Roots: append(f.m.Roots(), inner)}); err != nil {
		t.Fatal(err)
	}
	f.index()
	if !f.known(in) {
		t.Fatal("setup: in.txt not known")
	}
	os.RemoveAll(filepath.Join(f.docs, "Proj"))
	f.m.ObserveDirs([]string{f.docs})
	if bad := f.wrongNodes(); len(bad) > 0 {
		t.Fatalf("after the folder was deleted: %v", bad)
	}
}
