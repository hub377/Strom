package fsapi

import (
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

// dirNames lists the names in dir, sorted.
func dirNames(t *testing.T, dir string) []string {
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
		t.Fatalf("names: %v", dirNames(t, vol))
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
		t.Fatalf("names after the restart: %v", dirNames(t, vol))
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
	got := dirNames(t, f.root)
	sort.Strings(got)
	if strings.Join(got, ",") != "1.txt,2.txt,3.txt,5.txt" || f.read("2.txt") != "1" || f.read("3.txt") != "2" || f.read("1.txt") != "3" {
		t.Fatalf("names %v", got)
	}
}

// brPlant writes a journal as an earlier run of Strom would have left it.
func brPlant(t *testing.T, cfg string, steps []brStep, marks string) string {
	t.Helper()
	p := filepath.Join(cfg, brJournalDir, "planted"+brJournalExt)
	if err := brWriteHead(p, steps); err != nil {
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

// A rollback that was itself cut short is finished at the next start,
// whether or not its last rename got its mark.
func TestBatchRenameRecoveryFinishesARollback(t *testing.T) {
	for _, tc := range []struct {
		name  string
		marks string
		// where a's and b's items are when Strom stopped
		atTmp, atA, atB string
	}{
		{"marked", "+0\n+1\n+2\n-2\n", "A", "B", ""},
		{"last rename not marked", "+0\n+1\n+2\n", "A", "B", ""},
		{"mark cut off", "+0\n+1\n+2\n-", "A", "B", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := bxNew(t)
			a, b := filepath.Join(f.root, "a.txt"), filepath.Join(f.root, "b.txt")
			tmp := filepath.Join(f.root, brTempPrefix+"0123456789abcdef")
			// swap a↔b: a→tmp, b→a, tmp→b
			steps := []brStep{{From: a, To: tmp, Item: 0, Temp: true}, {From: b, To: a, Item: 1}, {From: tmp, To: b, Item: 0}}
			for p, c := range map[string]string{tmp: tc.atTmp, a: tc.atA, b: tc.atB} {
				if c != "" {
					os.WriteFile(p, []byte(c), 0o644)
				}
			}
			brPlant(t, f.cfg, steps, tc.marks)
			brRestart(t, f)
			if f.read("a.txt") != "A" || f.read("b.txt") != "B" || len(brHidden(t, f.root)) != 0 || len(brJournals(t, f.cfg)) != 0 {
				t.Fatalf("names %v, journals %v", dirNames(t, f.root), brJournals(t, f.cfg))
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
		t.Fatalf("names %v", dirNames(t, f.root))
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
		t.Fatalf("finished batch: names %v, journals %v", dirNames(t, f.root), brJournals(t, f.cfg))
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
