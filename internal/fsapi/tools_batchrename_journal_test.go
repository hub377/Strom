package fsapi

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"strom/internal/platform"
)

// A batch rename that is cut short (Strom quits, crashes or is killed, the
// volume goes away) must never leave items under temporary hidden names
// with their old names lost: the batch is rolled back, at the latest when
// Strom next starts.

// brRestart starts a new API on the data folder of f (Strom starting
// again) and waits until it has dealt with leftover batch renames.
func brRestart(t *testing.T, f *bxFix) *API {
	t.Helper()
	p := platform.NewTest(nil)
	p.Dir = t.TempDir()
	a := New(Options{Platform: p, Home: f.root, ConfigDir: f.cfg})
	t.Cleanup(a.Close)
	deadline := time.Now().Add(10 * time.Second)
	for {
		busy := false
		for _, name := range a.BackgroundRunning() {
			if strings.HasPrefix(name, "batchrename") {
				busy = true
			}
		}
		if !busy {
			return a
		}
		if time.Now().After(deadline) {
			t.Fatal("recovery of batch renames did not finish")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// brDie makes the k-th rename step of brRename end the goroutine that runs
// the batch, like a killed process: before the rename, or right after it.
// It returns the function that puts brRename back.
func brDie(k int, after bool) (restore func()) {
	orig := brRename
	n := 0
	brRename = func(from, to string) error {
		n++
		if n == k {
			if after {
				orig(from, to)
			}
			runtime.Goexit()
		}
		return orig(from, to)
	}
	return func() { brRename = orig }
}

// brRunDying runs the batch in its own goroutine (which brDie may end) and
// reports whether it finished.
func brRunDying(f *bxFix, items []brItem) (finished bool) {
	done := make(chan bool, 1)
	go func() {
		ok := false
		defer func() { done <- ok }()
		f.api.runBatchRename(items, true)
		ok = true
	}()
	return <-done
}

func brHidden(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && strings.HasPrefix(d.Name(), ".strom-rename-") {
			out = append(out, p)
		}
		return nil
	})
	return out
}

// brDirNames lists the names in dir, sorted.
func brDirNames(t *testing.T, dir string) []string {
	t.Helper()
	des, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var out []string
	for _, de := range des {
		out = append(out, de.Name())
	}
	sort.Strings(out)
	return out
}

func brJournals(t *testing.T, cfg string) []string {
	t.Helper()
	des, _ := os.ReadDir(filepath.Join(cfg, brJournalDir))
	var out []string
	for _, de := range des {
		out = append(out, de.Name())
	}
	return out
}

func TestBatchRenameCutShortIsRolledBackAtNextStart(t *testing.T) {
	type file struct{ name, content string }
	before := []file{{"a.txt", "A"}, {"b.txt", "B"}, {"c.txt", "C"}, {"y.txt", "Y"}, {"sub/z.txt", "Z"}}
	rename := map[string]string{
		"a.txt": "b.txt", "b.txt": "a.txt", // swap
		"c.txt": "x.txt", "y.txt": "c.txt", // chain: y waits for c
		"sub/z.txt": "Z2.txt",
	}
	completed := false
	for k := 1; !completed && k < 40; k++ {
		for _, after := range []bool{false, true} {
			f := bxNew(t)
			var items []brItem
			for _, fl := range before {
				items = append(items, brItem{Path: f.write(fl.name, fl.content), NewName: rename[fl.name]})
			}
			restore := brDie(k, after)
			finished := brRunDying(f, items)
			restore()
			brRestart(t, f)
			if finished {
				// a batch that finished stays renamed after the restart
				completed = true
				if f.read("a.txt") != "B" || f.read("b.txt") != "A" || f.read("x.txt") != "C" || f.read("c.txt") != "Y" || f.read("sub/Z2.txt") != "Z" {
					t.Fatalf("k=%d: a finished batch was changed at the next start", k)
				}
			} else {
				for _, fl := range before {
					if !f.exists(fl.name) || f.read(fl.name) != fl.content {
						t.Fatalf("k=%d after=%v: %s does not hold its own content after the restart; hidden: %v", k, after, fl.name, brHidden(t, f.root))
					}
				}
				if f.exists("x.txt") || f.exists("sub/Z2.txt") {
					t.Fatalf("k=%d after=%v: new names left after the rollback", k, after)
				}
			}
			if h := brHidden(t, f.root); len(h) != 0 {
				t.Fatalf("k=%d after=%v: hidden items left: %v", k, after, h)
			}
			if j := brJournals(t, f.cfg); len(j) != 0 {
				t.Fatalf("k=%d after=%v: journal left: %v", k, after, j)
			}
		}
	}
	if !completed {
		t.Fatal("the batch never completed")
	}
}

// Renames that need no temporary name (nothing in the batch holds the new
// name) are done directly: a volume that goes away mid-batch leaves no
// hidden items, and the answer says which items kept their new names
// instead of claiming a rollback.
func TestBatchRenameVolumeLostMidBatch(t *testing.T) {
	f := bxNew(t)
	vol := filepath.Join(f.root, "vol")
	away := filepath.Join(f.root, "vol-away")
	var items []brItem
	for _, n := range []string{"a", "b", "c"} {
		items = append(items, brItem{Path: f.write("vol/"+n+".txt", n), NewName: "trip " + n + ".txt"})
	}
	orig := brRename
	n := 0
	brRename = func(from, to string) error {
		n++
		if n == 2 { // the volume goes away
			os.Rename(vol, away)
		}
		return orig(from, to)
	}
	defer func() { brRename = orig }()
	res, err := f.api.runBatchRename(items, true)
	brRename = orig
	os.Rename(away, vol) // and comes back
	if err == nil {
		t.Fatal("batch should fail")
	}
	if h := brHidden(t, vol); len(h) != 0 {
		t.Fatalf("items left under hidden names: %v", h)
	}
	if !strings.Contains(errMessage(err), "“a.txt” is now named “trip a.txt”") {
		t.Fatalf("error does not say where a.txt is: %q", errMessage(err))
	}
	if strings.HasPrefix(res[0].Error, "Rolled back") {
		t.Fatalf("a.txt was not rolled back but its result says so: %+v", res)
	}
	if !f.exists("vol/trip a.txt") || !f.exists("vol/b.txt") || !f.exists("vol/c.txt") {
		t.Fatalf("names: %v", brDirNames(t, vol))
	}
	if !strings.Contains(errMessage(err), "Strom tries again when it next starts") {
		t.Fatalf("error does not say what happens next: %q", errMessage(err))
	}
	// the next start gives a.txt its old name back
	brRestart(t, f)
	if got := strings.Join(brDirNames(t, vol), ","); got != "a.txt,b.txt,c.txt" || f.read("vol/a.txt") != "a" {
		t.Fatalf("names after the restart: %v", got)
	}
	if j := brJournals(t, f.cfg); len(j) != 0 {
		t.Fatalf("journal left: %v", j)
	}
}

// A swap needs a temporary name. When the rollback can't reach the item
// (its volume went away), the answer names the hidden item, and Strom gives
// it its name back when it next starts.
func TestBatchRenameHiddenItemGetsItsNameBackAtNextStart(t *testing.T) {
	f := bxNew(t)
	vol := filepath.Join(f.root, "vol")
	away := filepath.Join(f.root, "vol-away")
	a := f.write("vol/a.txt", "A")
	b := f.write("vol/b.txt", "B")
	orig := brRename
	n := 0
	brRename = func(from, to string) error {
		n++
		if n == 2 { // a.txt is under its temporary name now
			os.Rename(vol, away)
		}
		return orig(from, to)
	}
	defer func() { brRename = orig }()
	_, err := f.api.runBatchRename([]brItem{{Path: a, NewName: "b.txt"}, {Path: b, NewName: "a.txt"}}, true)
	brRename = orig
	os.Rename(away, vol)
	if err == nil {
		t.Fatal("batch should fail")
	}
	hidden := brHidden(t, vol)
	if len(hidden) != 1 || !strings.Contains(errMessage(err), "“a.txt” is now named “"+filepath.Base(hidden[0])+"”") {
		t.Fatalf("error %q, hidden %v", errMessage(err), hidden)
	}
	brRestart(t, f)
	if f.read("vol/a.txt") != "A" || f.read("vol/b.txt") != "B" {
		t.Fatalf("names after the restart: %v", brDirNames(t, vol))
	}
	if h := brHidden(t, vol); len(h) != 0 {
		t.Fatalf("hidden items left: %v", h)
	}
	if j := brJournals(t, f.cfg); len(j) != 0 {
		t.Fatalf("journal left: %v", j)
	}
}

// Without a place to record the batch, nothing is renamed.
func TestBatchRenameRefusedWithoutJournal(t *testing.T) {
	f := bxNew(t)
	if err := os.WriteFile(filepath.Join(f.cfg, brJournalDir), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := f.write("a.txt", "A")
	b := f.write("b.txt", "B")
	_, err := f.api.runBatchRename([]brItem{{Path: a, NewName: "b.txt"}, {Path: b, NewName: "a.txt"}}, true)
	if err == nil {
		t.Fatal("batch should be refused")
	}
	if f.read("a.txt") != "A" || f.read("b.txt") != "B" || len(brHidden(t, f.root)) != 0 {
		t.Fatal("files changed")
	}
}

// A step that can't be recorded in the journal does not run.
func TestBatchRenameStopsWhenAStepCanNotBeRecorded(t *testing.T) {
	f := bxNew(t)
	a := f.write("a.txt", "A")
	b := f.write("b.txt", "B")
	orig := brOpenMarks
	brOpenMarks = func(p string) (*os.File, error) { return os.Open(p) } // read-only: every mark fails
	defer func() { brOpenMarks = orig }()
	_, err := f.api.runBatchRename([]brItem{{Path: a, NewName: "x.txt"}, {Path: b, NewName: "y.txt"}}, true)
	if err == nil || statusOf(err) != 500 {
		t.Fatalf("batch should be refused: %v", err)
	}
	brWant(t, f, "", map[string]string{"a.txt": "A", "b.txt": "B"})
}

// Items whose new name is free move straight to it; only cycles use a
// temporary name, one per cycle.
func TestBatchRenameStepsUseTempNamesOnlyForCycles(t *testing.T) {
	f := bxNew(t)
	var items []brItem
	for _, n := range []string{"1", "2", "3", "4"} {
		items = append(items, brItem{Path: f.write(n+".txt", n)})
	}
	items[0].NewName = "2.txt" // 1→2→3→1 is a cycle
	items[1].NewName = "3.txt"
	items[2].NewName = "1.txt"
	items[3].NewName = "5.txt" // free
	orig := brRename
	var tos []string
	brRename = func(from, to string) error {
		tos = append(tos, filepath.Base(to))
		return orig(from, to)
	}
	defer func() { brRename = orig }()
	if _, err := f.api.runBatchRename(items, true); err != nil {
		t.Fatal(err)
	}
	temps := 0
	for _, to := range tos {
		if strings.HasPrefix(to, ".strom-rename-") {
			temps++
		}
	}
	if len(tos) != 5 || temps != 1 {
		t.Fatalf("renames %v", tos)
	}
	got := brDirNames(t, f.root)
	sort.Strings(got)
	if strings.Join(got, ",") != "1.txt,2.txt,3.txt,5.txt" || f.read("2.txt") != "1" || f.read("3.txt") != "2" || f.read("1.txt") != "3" {
		t.Fatalf("names %v", got)
	}
}

// brPlant writes a journal as an earlier run of Strom would have left it.
func brPlant(t *testing.T, cfg string, steps []brStep, marks string) string {
	t.Helper()
	p := filepath.Join(cfg, brJournalDir, "planted"+brJournalExt)
	if err := brWriteJournal(p, steps, nil); err != nil {
		t.Fatal(err)
	}
	fh, err := os.OpenFile(p, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	fh.WriteString(marks)
	fh.Close()
	return p
}

// brInoOf is the file ID of the item at p.
func brInoOf(t *testing.T, p string) uint64 {
	t.Helper()
	fi, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	return brIno(fi)
}

// A rollback that was itself cut short is finished at the next start,
// whether or not its last undo took place or got its mark.
func TestBatchRenameRecoveryFinishesARollback(t *testing.T) {
	for _, tc := range []struct {
		name  string
		marks string
		// where a's and b's items are when Strom stopped
		atTmp, atA, atB string
	}{
		{"marked", "+0\n+1\n+2\n<2\n-2\n", "A", "B", ""},
		{"last undo not marked", "+0\n+1\n+2\n<2\n", "A", "B", ""},
		{"last undo did not run", "+0\n+1\n+2\n<2\n", "", "B", "A"},
		{"mark cut off", "+0\n+1\n+2\n<2\n-", "A", "B", ""},
		{"second undo not marked", "+0\n+1\n+2\n<2\n-2\n<1\n", "A", "", "B"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := bxNew(t)
			a, b := filepath.Join(f.root, "a.txt"), filepath.Join(f.root, "b.txt")
			tmp := filepath.Join(f.root, brTempPrefix+"0123456789abcdef")
			ino := map[string]uint64{}
			for p, c := range map[string]string{tmp: tc.atTmp, a: tc.atA, b: tc.atB} {
				if c != "" {
					os.WriteFile(p, []byte(c), 0o644)
					ino[c] = brInoOf(t, p)
				}
			}
			// swap a↔b: a→tmp, b→a, tmp→b
			steps := []brStep{{From: a, To: tmp, Item: 0, Ino: ino["A"], Temp: true}, {From: b, To: a, Item: 1, Ino: ino["B"]}, {From: tmp, To: b, Item: 0, Ino: ino["A"]}}
			brPlant(t, f.cfg, steps, tc.marks)
			brRestart(t, f)
			if f.read("a.txt") != "A" || f.read("b.txt") != "B" || len(brHidden(t, f.root)) != 0 || len(brJournals(t, f.cfg)) != 0 {
				t.Fatalf("names %v, journals %v", brDirNames(t, f.root), brJournals(t, f.cfg))
			}
		})
	}
}

// A hidden item whose old name was taken meanwhile gets the next free name.
func TestBatchRenameRecoveryNeverReplaces(t *testing.T) {
	f := bxNew(t)
	a := f.write("a.txt", "OTHER")
	tmp := filepath.Join(f.root, brTempPrefix+"0123456789abcdef")
	os.WriteFile(tmp, []byte("MINE"), 0o644)
	brPlant(t, f.cfg, []brStep{{From: a, To: tmp, Item: 0, Temp: true}, {From: tmp, To: filepath.Join(f.root, "b.txt"), Item: 0}}, "+0\n")
	brRestart(t, f)
	if f.read("a.txt") != "OTHER" || f.read("a 2.txt") != "MINE" || len(brHidden(t, f.root)) != 0 {
		t.Fatalf("names %v", brDirNames(t, f.root))
	}
}

// A finished batch is left alone; a journal with steps no batch makes is
// not acted on.
func TestBatchRenameRecoveryIgnoresFinishedAndForeignJournals(t *testing.T) {
	f := bxNew(t)
	a := f.write("a.txt", "A")
	x := filepath.Join(f.root, "x.txt")
	os.Rename(a, x)
	brPlant(t, f.cfg, []brStep{{From: a, To: x, Item: 0}}, "+0\nok\n")
	brRestart(t, f)
	if !f.exists("x.txt") || f.exists("a.txt") || len(brJournals(t, f.cfg)) != 0 {
		t.Fatalf("finished batch: names %v, journals %v", brDirNames(t, f.root), brJournals(t, f.cfg))
	}
	other := t.TempDir()
	o := filepath.Join(other, "o.txt")
	os.WriteFile(o, []byte("O"), 0o644)
	brPlant(t, f.cfg, []brStep{{From: filepath.Join(f.root, "elsewhere.txt"), To: o, Item: 0}}, "+0\n")
	brRestart(t, f)
	if !exists(o) || f.exists("elsewhere.txt") {
		t.Fatal("a step across folders was acted on")
	}
}

// brCutShort runs a batch that dies at its k-th rename, right after it
// (brDie), and returns the journal it leaves behind.
func brCutShort(t *testing.T, f *bxFix, items []brItem, k int) (journal string, content []byte) {
	t.Helper()
	restore := brDie(k, true)
	finished := brRunDying(f, items)
	restore()
	if finished {
		t.Fatal("the batch finished")
	}
	js := brJournals(t, f.cfg)
	if len(js) != 1 {
		t.Fatalf("journals: %v", js)
	}
	journal = filepath.Join(f.cfg, brJournalDir, js[0])
	content, err := os.ReadFile(journal)
	if err != nil {
		t.Fatal(err)
	}
	return journal, content
}

// brWant checks that the files of f hold exactly names → contents.
func brWant(t *testing.T, f *bxFix, dir string, want map[string]string) {
	t.Helper()
	var names []string
	for n := range want {
		names = append(names, n)
	}
	sort.Strings(names)
	if got := brDirNames(t, filepath.Join(f.root, dir)); strings.Join(got, "|") != strings.Join(names, "|") {
		t.Fatalf("names %v, want %v", got, names)
	}
	for n, c := range want {
		if got := f.read(filepath.Join(dir, n)); got != c {
			t.Fatalf("%s holds %q, want %q", n, got, c)
		}
	}
}

// A journal that the rollback at start has dealt with but that is still
// there at the next start (Strom was killed before it removed it, or the
// removal was lost) changes nothing: the items are back at their old names,
// and the steps are not undone a second time.
func TestBatchRenameJournalThatComesBackChangesNothing(t *testing.T) {
	for _, tc := range []struct {
		name   string
		before map[string]string
		rename map[string]string
		die    int
	}{
		{"renumbering", map[string]string{"Trip 1.jpg": "1", "Trip 2.jpg": "2", "Trip 3.jpg": "3", "Trip 4.jpg": "4", "Trip 5.jpg": "5"},
			map[string]string{"Trip 1.jpg": "Trip 2.jpg", "Trip 2.jpg": "Trip 3.jpg", "Trip 3.jpg": "Trip 4.jpg", "Trip 4.jpg": "Trip 5.jpg", "Trip 5.jpg": "Trip 6.jpg"}, 4},
		{"swap", map[string]string{"a.txt": "A", "b.txt": "B"}, map[string]string{"a.txt": "b.txt", "b.txt": "a.txt"}, 2},
		{"chain", map[string]string{"a.txt": "A", "b.txt": "B", "c.txt": "C"}, map[string]string{"a.txt": "b.txt", "b.txt": "c.txt", "c.txt": "d.txt"}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := bxNew(t)
			var items []brItem
			for n, c := range tc.before {
				items = append(items, brItem{Path: f.write(n, c), NewName: tc.rename[n]})
			}
			journal, content := brCutShort(t, f, items, tc.die)
			brRestart(t, f)
			brWant(t, f, "", tc.before)
			if err := os.WriteFile(journal, content, 0o600); err != nil {
				t.Fatal(err)
			}
			brRestart(t, f)
			brWant(t, f, "", tc.before)
			if j := brJournals(t, f.cfg); len(j) != 0 {
				t.Fatalf("journal left: %v", j)
			}
		})
	}
}

// A rollback at start that is itself cut short (Strom quits or is killed
// again) is finished by the next start, without renaming an item twice.
func TestBatchRenameRollbackAtStartCutShortIsFinishedLater(t *testing.T) {
	for undo := 1; undo <= 3; undo++ {
		f := bxNew(t)
		before := map[string]string{"Trip 1.jpg": "1", "Trip 2.jpg": "2", "Trip 3.jpg": "3", "Trip 4.jpg": "4", "Trip 5.jpg": "5"}
		var items []brItem
		for i := 1; i <= 5; i++ {
			n := "Trip " + string(rune('0'+i)) + ".jpg"
			items = append(items, brItem{Path: f.write(n, before[n]), NewName: "Trip " + string(rune('1'+i)) + ".jpg"})
		}
		brCutShort(t, f, items, 4)
		// the rollback at start dies right after its undo-th rename
		orig := brUndoRename
		n := 0
		brUndoRename = func(from, to string) error {
			n++
			if n == undo {
				orig(from, to)
				runtime.Goexit()
			}
			return orig(from, to)
		}
		brRestart(t, f)
		brUndoRename = orig
		if len(brJournals(t, f.cfg)) != 1 {
			t.Fatalf("undo=%d: the journal must stay for the next start", undo)
		}
		brRestart(t, f)
		brWant(t, f, "", before)
		if j := brJournals(t, f.cfg); len(j) != 0 {
			t.Fatalf("undo=%d: journal left: %v", undo, j)
		}
	}
}

// A journal left behind renames an item back only while it is the same
// item: another item that took its new name since is left alone, and so is
// a folder whose items are already back at their old names.
func TestBatchRenameRecoveryChecksTheItem(t *testing.T) {
	t.Run("another item took the new name", func(t *testing.T) {
		f := bxNew(t)
		a := f.write("a.txt", "MINE")
		ino := brInoOf(t, a)
		// the user moved the item elsewhere, and another file took its new name
		if err := os.Rename(a, filepath.Join(t.TempDir(), "a.txt")); err != nil {
			t.Fatal(err)
		}
		x := f.write("x.txt", "OTHER")
		brPlant(t, f.cfg, []brStep{{From: a, To: x, Item: 0, Ino: ino}}, ">0\n+0\n")
		brRestart(t, f)
		brWant(t, f, "", map[string]string{"x.txt": "OTHER"})
		if j := brJournals(t, f.cfg); len(j) != 0 {
			t.Fatalf("journal left: %v", j)
		}
	})
	t.Run("names already restored", func(t *testing.T) {
		f := bxNew(t)
		a := f.write("a.txt", "A")
		y := f.write("y.txt", "Y")
		x := filepath.Join(f.root, "x.txt")
		// a→x, then y→a; the names were put back by hand before Strom started
		brPlant(t, f.cfg, []brStep{{From: a, To: x, Item: 0, Ino: brInoOf(t, a)}, {From: y, To: a, Item: 1, Ino: brInoOf(t, y)}}, ">0\n+0\n>1\n+1\n")
		brRestart(t, f)
		brWant(t, f, "", map[string]string{"a.txt": "A", "y.txt": "Y"})
		if j := brJournals(t, f.cfg); len(j) != 0 {
			t.Fatalf("journal left: %v", j)
		}
	})
}

// A start while the volume of a batch cut short is not connected keeps the
// journal; the first start with the volume gives the items their names back.
func TestBatchRenameRecoveryWaitsForTheVolume(t *testing.T) {
	f := bxNew(t)
	vol := filepath.Join(f.root, "vol")
	away := filepath.Join(f.root, "vol-away")
	var items []brItem
	for _, n := range []string{"a", "b", "c"} {
		items = append(items, brItem{Path: f.write("vol/"+n+".txt", n), NewName: "trip " + n + ".txt"})
	}
	brCutShort(t, f, items, 2) // a and b renamed, then Strom is killed
	if err := os.Rename(vol, away); err != nil {
		t.Fatal(err)
	}
	brRestart(t, f)
	if j := brJournals(t, f.cfg); len(j) != 1 {
		t.Fatalf("a start without the volume must keep the journal: %v", j)
	}
	brRestart(t, f) // and another one
	if err := os.Rename(away, vol); err != nil {
		t.Fatal(err)
	}
	brRestart(t, f)
	brWant(t, f, "vol", map[string]string{"a.txt": "a", "b.txt": "b", "c.txt": "c"})
	if j := brJournals(t, f.cfg); len(j) != 0 {
		t.Fatalf("journal left: %v", j)
	}
}

// When the items of a batch cut short were renamed again after Strom
// stopped (the user finished or redid the rename), the next start leaves
// the visible names of that folder as they are; an item still under a
// temporary name gets its old name, or the next free one, back.
func TestBatchRenameRecoveryLeavesAChangedFolderAlone(t *testing.T) {
	t.Run("redone in Strom after the volume came back", func(t *testing.T) {
		f := bxNew(t)
		vol := filepath.Join(f.root, "vol")
		away := filepath.Join(f.root, "vol-away")
		var items []brItem
		for _, n := range []string{"a", "b", "c"} {
			items = append(items, brItem{Path: f.write("vol/"+n+".txt", n), NewName: "trip " + n + ".txt"})
		}
		orig := brRename
		n := 0
		brRename = func(from, to string) error {
			n++
			if n == 2 {
				os.Rename(vol, away)
			}
			return orig(from, to)
		}
		_, err := f.api.runBatchRename(items, true)
		brRename = orig
		os.Rename(away, vol)
		if err == nil {
			t.Fatal("batch should fail")
		}
		// the user renames the other two as well
		if _, err := f.api.runBatchRename(items[1:], true); err != nil {
			t.Fatal(err)
		}
		brRestart(t, f)
		brWant(t, f, "vol", map[string]string{"trip a.txt": "a", "trip b.txt": "b", "trip c.txt": "c"})
		if j := brJournals(t, f.cfg); len(j) != 0 {
			t.Fatalf("journal left: %v", j)
		}
	})
	t.Run("finished by hand", func(t *testing.T) {
		f := bxNew(t)
		var items []brItem
		for _, n := range []string{"a", "b", "c"} {
			items = append(items, brItem{Path: f.write(n+".txt", n), NewName: "trip " + n + ".txt"})
		}
		brCutShort(t, f, items, 2)
		if err := os.Rename(filepath.Join(f.root, "c.txt"), filepath.Join(f.root, "trip c.txt")); err != nil {
			t.Fatal(err)
		}
		brRestart(t, f)
		brWant(t, f, "", map[string]string{"trip a.txt": "a", "trip b.txt": "b", "trip c.txt": "c"})
	})
	t.Run("hidden item", func(t *testing.T) {
		f := bxNew(t)
		a := f.write("a.txt", "A")
		b := f.write("b.txt", "B")
		brCutShort(t, f, []brItem{{Path: a, NewName: "b.txt"}, {Path: b, NewName: "a.txt"}}, 1) // a is hidden
		// the user renames b.txt to a.txt by hand
		if err := os.Rename(b, a); err != nil {
			t.Fatal(err)
		}
		brRestart(t, f)
		brWant(t, f, "", map[string]string{"a.txt": "B", "a 2.txt": "A"})
		if j := brJournals(t, f.cfg); len(j) != 0 {
			t.Fatalf("journal left: %v", j)
		}
	})
	t.Run("one item renamed since", func(t *testing.T) {
		// an item renamed to a name the batch does not use is left alone;
		// the others are rolled back
		f := bxNew(t)
		var items []brItem
		for _, n := range []string{"a", "b", "c"} {
			items = append(items, brItem{Path: f.write(n+".txt", n), NewName: "trip " + n + ".txt"})
		}
		brCutShort(t, f, items, 2)
		if err := os.Rename(filepath.Join(f.root, "trip a.txt"), filepath.Join(f.root, "mine.txt")); err != nil {
			t.Fatal(err)
		}
		brRestart(t, f)
		brWant(t, f, "", map[string]string{"mine.txt": "a", "b.txt": "b", "c.txt": "c"})
	})
}

// When the rollback can't reach many items, the message names the first
// few and counts the rest; the per-item results name every one.
func TestBatchRenameLeftMessageIsShort(t *testing.T) {
	f := bxNew(t)
	vol := filepath.Join(f.root, "vol")
	away := filepath.Join(f.root, "vol-away")
	var items []brItem
	for i := 0; i < 20; i++ {
		n := fmt.Sprintf("f%02d.txt", i)
		items = append(items, brItem{Path: f.write("vol/"+n, n), NewName: "trip " + n})
	}
	orig := brRename
	k := 0
	brRename = func(from, to string) error {
		k++
		if k == 20 {
			os.Rename(vol, away)
		}
		return orig(from, to)
	}
	res, err := f.api.runBatchRename(items, true)
	brRename = orig
	os.Rename(away, vol)
	if err == nil {
		t.Fatal("batch should fail")
	}
	msg := errMessage(err)
	if strings.Count(msg, "” is now named “") != brNameMax || !strings.Contains(msg, "and 15 more") {
		t.Fatalf("message %q", msg)
	}
	for i, r := range res[:19] {
		if r.Error != "Not rolled back: now named “trip "+fmt.Sprintf("f%02d.txt", i)+"”" {
			t.Fatalf("result %d: %+v", i, r)
		}
	}
	if res[19].Error != "Not rolled back: Strom can't reach it now" {
		t.Fatalf("result 19: %+v", res[19])
	}
	brRestart(t, f)
	if got := brDirNames(t, vol); len(got) != 20 || got[0] != "f00.txt" || got[19] != "f19.txt" {
		t.Fatalf("names after the restart: %v", got)
	}
}

// A batch started while Strom rolls back a batch of its last run waits for
// that rollback.
func TestBatchRenameWaitsForTheRollbackAtStart(t *testing.T) {
	f := bxNew(t)
	a := f.write("a.txt", "A")
	b := f.write("b.txt", "B")
	brCutShort(t, f, []brItem{{Path: a, NewName: "x.txt"}, {Path: b, NewName: "y.txt"}}, 1)
	orig := brUndoRename
	held := make(chan struct{})
	brUndoRename = func(from, to string) error {
		<-held
		return orig(from, to)
	}
	defer func() { brUndoRename = orig }()
	p := platform.NewTest(nil)
	p.Dir = t.TempDir()
	api := New(Options{Platform: p, Home: f.root, ConfigDir: f.cfg})
	t.Cleanup(api.Close)
	done := make(chan error, 1)
	go func() {
		_, err := api.runBatchRename([]brItem{{Path: b, NewName: "z.txt"}}, true)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("the batch ran during the rollback: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	close(held)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	brWant(t, f, "", map[string]string{"a.txt": "A", "z.txt": "B"})
}

// When an item can't be renamed back and still holds the old name of
// another item of the batch, that other item keeps its new name too (it
// does not get a numbered name), and the next start gives both their names
// back.
func TestBatchRenameRollbackWaitsForTheItemHoldingTheOldName(t *testing.T) {
	f := bxNew(t)
	c := f.write("c.txt", "C")
	y := f.write("y.txt", "Y")
	orig, origUndo := brRename, brUndoRename
	n := 0
	brRename = func(from, to string) error {
		n++
		if n == 2 { // y→c takes place but reports an error
			orig(from, to)
			return os.ErrPermission
		}
		return orig(from, to)
	}
	u := 0
	brUndoRename = func(from, to string) error {
		u++
		if u == 1 { // y can't be renamed back
			return os.ErrPermission
		}
		return origUndo(from, to)
	}
	_, err := f.api.runBatchRename([]brItem{{Path: c, NewName: "x.txt"}, {Path: y, NewName: "c.txt"}}, true)
	brRename, brUndoRename = orig, origUndo
	if err == nil {
		t.Fatal("batch should fail")
	}
	brWant(t, f, "", map[string]string{"x.txt": "C", "c.txt": "Y"})
	msg := errMessage(err)
	if !strings.Contains(msg, "“c.txt” is now named “x.txt”") || !strings.Contains(msg, "“y.txt” is now named “c.txt”") || !strings.Contains(msg, "tries again") {
		t.Fatalf("message %q", msg)
	}
	brRestart(t, f)
	brWant(t, f, "", map[string]string{"c.txt": "C", "y.txt": "Y"})
	if j := brJournals(t, f.cfg); len(j) != 0 {
		t.Fatalf("journal left: %v", j)
	}
}
