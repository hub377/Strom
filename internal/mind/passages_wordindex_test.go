package mind

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// synthPassageStore writes n synthetic documents as stored passage files
// and an index of the current format without a word index, as a crash
// during a build or a conversion from format 1 leaves it.
func synthPassageStore(t testing.TB, n int) (*passageStore, int) {
	dir := t.TempDir()
	ps := newPassageStore(dir)
	d := passageIndexDisk{Version: passageStoreVersion, Files: map[string]*PassageFileMeta{}}
	passages := 0
	for i, texts := range synthDocs(n) {
		p := fmt.Sprintf("/d/%05d.txt", i)
		var pp []Passage
		for k, tx := range texts {
			pp = append(pp, Passage{Text: tx, Offset: k * 1000})
		}
		key := passageKey(p)
		if err := writeGobGz(ps.docPath(key), passageDoc{Path: p, Passages: pp}); err != nil {
			t.Fatal(err)
		}
		d.Files[p] = &PassageFileMeta{Path: p, Key: key, N: len(pp), Mtime: 1, Size: 1}
		passages += len(pp)
	}
	if err := writeGobGz(ps.indexPath(), &d); err != nil {
		t.Fatal(err)
	}
	return ps, passages
}

// The word index is built without holding the passage lock: loading the
// index returns at once, and the lock is never held for long while the
// build runs (measured against the build as one locked step, as before).
func TestWordIndexBuildDoesNotHoldLock(t *testing.T) {
	ps, passages := synthPassageStore(t, 3000)
	defer ps.close()

	// before (1.3.0 snapshot): the whole build under ps.mu
	start := time.Now()
	old := NewBM25()
	for _, p := range sortedKeys(func() map[string]*PassageFileMeta {
		var d passageIndexDisk
		readGobGz(ps.indexPath(), &d)
		return d.Files
	}()) {
		var doc passageDoc
		if err := readGobGz(ps.docPath(passageKey(p)), &doc); err != nil {
			t.Fatal(err)
		}
		old.Add(p, passageTexts(doc.Passages))
	}
	lockedBuild := time.Since(start)

	start = time.Now()
	ps.mu.Lock()
	ps.ensureLocked()
	building := ps.bmBuild != nil
	ps.mu.Unlock()
	load := time.Since(start)
	if !building {
		t.Fatal("no build started for an index without a word index")
	}
	// meanwhile: queries and writers get the lock at once
	var maxWait time.Duration
	samples := 0
	for {
		w0 := time.Now()
		ps.mu.Lock()
		w := time.Since(w0)
		done := ps.bmBuild == nil
		ps.mu.Unlock()
		w0 = time.Now()
		ps.mu.RLock()
		ps.bm.Search([]string{"rechnung"}, 10, nil)
		ps.mu.RUnlock()
		if r := time.Since(w0); r > w {
			w = r
		}
		maxWait = max(maxWait, w)
		samples++
		if done {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if os.Getenv("STROM_MEASURE") != "" || testing.Verbose() {
		t.Logf("%d files, %d passages: build under the lock (before) %s; now: load %s, longest lock wait during the build %s (%d samples)",
			3000, passages, lockedBuild.Round(time.Millisecond), load.Round(time.Millisecond), maxWait.Round(time.Microsecond), samples)
	}
	if load > lockedBuild/4 || load > 500*time.Millisecond {
		t.Errorf("loading held the lock %s (the build takes %s)", load, lockedBuild)
	}
	if maxWait > lockedBuild/4 || maxWait > 500*time.Millisecond {
		t.Errorf("the lock was held %s during the build (the build takes %s)", maxWait, lockedBuild)
	}
	ps.mu.RLock()
	got, want := ps.bm.LiveN, old.LiveN
	files := len(ps.bm.ByFile)
	ps.mu.RUnlock()
	if got != want || files != 3000 {
		t.Errorf("built index: %d passages in %d files, want %d in 3000", got, files, want)
	}
}

// wordIndexFix indexes two folders, then leaves the index on disk without
// a word index, so the next open builds it in the background.
func wordIndexFix(t *testing.T) (f *fix, keep, gone string) {
	f = newFix(t)
	f.m.SetModels(&testModels{})
	f.m.SetOSText(nil)
	keep = f.write("Documents/Alpha/budget.txt", "The budget of Project Alpha for the spring, reviewed by Alice.", 0)
	gone = f.write("Documents/Vault/secret.txt", "Zephyrine harbour agreement with the payroll volume of the quarter.", 0)
	for i := 0; i < 40; i++ { // enough files that the build takes a few steps
		f.write(fmt.Sprintf("Documents/Alpha/note%02d.txt", i), fmt.Sprintf("Meeting notes number %d about the spring planning of Project Alpha.", i), 0)
	}
	f.index()
	f.m.IndexPassagesNow(context.Background())
	ps := f.m.passages()
	if err := ps.save(true); err != nil {
		t.Fatal(err)
	}
	var d passageIndexDisk
	if err := readGobGz(ps.indexPath(), &d); err != nil || d.Files[gone] == nil {
		t.Fatalf("setup: %v", err)
	}
	f.m.Close()
	d.BM = nil
	if err := writeGobGz(ps.indexPath(), &d); err != nil {
		t.Fatal(err)
	}
	return f, keep, gone
}

// holdBuild makes the next builders wait after their read pass until
// release is closed (or the store closes).
func holdBuild(t *testing.T) (reached chan struct{}, release chan struct{}) {
	reached, release = make(chan struct{}, 4), make(chan struct{})
	bmBuildHook = func(b *bmBuild) {
		reached <- struct{}{}
		select {
		case <-release:
		case <-b.stop:
		}
	}
	t.Cleanup(func() { bmBuildHook = nil })
	return reached, release
}

// An Off purge while the word index is built does not wait for it, and
// nothing of the purged file is in the index that is swapped in, nor in
// the index saved after it.
func TestWordIndexPurgeDuringBuild(t *testing.T) {
	f, keep, gone := wordIndexFix(t)
	reached, release := holdBuild(t)
	tm := &testModels{}
	f.open()
	f.m.SetModels(tm)
	f.m.SetOSText(nil)
	ps := f.m.passages() // starts the build
	select {
	case <-reached: // the builder holds every file's words in its own index now
	case <-time.After(10 * time.Second):
		t.Fatal("builder did not reach the catch-up")
	}
	// while it is built: search answers at once and says so
	if res, err := f.m.SearchMeaning("zephyrine", MeaningOptions{}); err != nil || res.Note == "" {
		t.Errorf("search during the build: note %q %v", res.Note, err)
	}
	vault := filepath.Dir(gone)
	tm.off = []string{vault}
	done := make(chan int, 1)
	go func() { done <- f.m.PurgeDerived(vault) }()
	select {
	case n := <-done:
		if n == 0 {
			t.Fatal("nothing purged")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the purge waited for the word index build")
	}
	close(release)
	if !ps.waitWordIndex(10 * time.Second) {
		t.Fatal("word index not built")
	}
	ps.mu.RLock()
	_, inFiles := ps.bm.ByFile[gone]
	var leftDocs int
	for _, d := range ps.bm.Docs {
		if d.File == gone {
			leftDocs++
		}
	}
	_, word := ps.bm.Post["zephyrine"]
	_, kept := ps.bm.ByFile[keep]
	ps.mu.RUnlock()
	if inFiles || leftDocs > 0 || word {
		t.Errorf("purged file survived the swap: byFile=%v docs=%d word=%v", inFiles, leftDocs, word)
	}
	if !kept {
		t.Error("a kept file is missing from the built index")
	}
	if res, _ := f.m.SearchMeaning("budget", MeaningOptions{}); res.Note != "" {
		t.Errorf("note after the build: %q", res.Note)
	}
	if err := ps.save(true); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(ps.indexPath())
	if err != nil {
		t.Fatal(err)
	}
	var d passageIndexDisk
	if err := readGobGz(ps.indexPath(), &d); err != nil || d.BM == nil {
		t.Fatalf("saved index: %v", err)
	}
	if _, ok := d.BM.Post["zephyrine"]; ok || strings.Contains(string(raw), "zephyrine") {
		t.Error("the saved index holds a word of the purged file")
	}
	for _, x := range d.BM.Docs {
		if x.File == gone {
			t.Error("the saved index holds a passage of the purged file")
		}
	}
}

// A file read again (or dropped) while the word index is built ends up in
// the swapped-in index as it is now, not as the snapshot had it.
func TestWordIndexChangesDuringBuild(t *testing.T) {
	f, keep, _ := wordIndexFix(t)
	reached, release := holdBuild(t)
	f.open()
	f.m.SetModels(&testModels{})
	f.m.SetOSText(nil)
	ps := f.m.passages()
	<-reached
	os.WriteFile(keep, []byte("Quokka figures for the kickoff of Project Alpha."), 0o644)
	later := t0.Add(time.Hour)
	os.Chtimes(keep, later, later)
	f.index()
	ps.mu.Lock()
	ps.force[keep] = true
	ps.mu.Unlock()
	f.m.indexPassageFile(context.Background(), keep)
	close(release)
	if !ps.waitWordIndex(10 * time.Second) {
		t.Fatal("word index not built")
	}
	ps.mu.RLock()
	defer ps.mu.RUnlock()
	if _, ok := ps.bm.Post["quokka"]; !ok {
		t.Error("the new text of a file read during the build is missing")
	}
	for _, p := range ps.bm.Post["budget"] {
		if d := ps.bm.Docs[p.Doc]; d.Live && d.File == keep {
			t.Error("the old text of a file read during the build survived")
		}
	}
	if got := len(ps.bm.ByFile[keep]); got != 1 {
		t.Errorf("file has %d passages in the index, want 1", got)
	}
}

// A quit (or crash) during the build of a converted index keeps the rules
// of AD-3: the copy of format 1 stays until a build has finished and the
// new index was written and read back; the index saved meanwhile has no
// word index, so the next start builds it again from the stored passages.
func TestWordIndexQuitDuringBuildKeepsCopy(t *testing.T) {
	f, _, _ := wordIndexFix(t)
	ps := f.m.passages()
	// make the index on disk one of format 1 (conversion drops its word index)
	var d passageIndexDisk
	if err := readGobGz(ps.indexPath(), &d); err != nil {
		t.Fatal(err)
	}
	d.Version = 1
	if err := writeGobGz(ps.indexPath(), &d); err != nil {
		t.Fatal(err)
	}
	reached, _ := holdBuild(t)
	f.open()
	f.m.SetModels(&testModels{})
	f.m.SetOSText(nil)
	ps = f.m.passages()
	<-reached
	if err := ps.save(true); err != nil { // a periodic save during the build
		t.Fatal(err)
	}
	copyPath := ps.indexPath() + ".v1"
	if _, err := os.Stat(copyPath); err != nil {
		t.Fatalf("copy of format 1 dropped during the build: %v", err)
	}
	f.m.Close() // quit while the build waits: the build stops
	var back passageIndexDisk
	if err := readGobGz(ps.indexPath(), &back); err != nil || back.Version != passageStoreVersion || back.BM != nil {
		t.Fatalf("index saved during the build: version %d, word index %v, %v", back.Version, back.BM != nil, err)
	}
	if _, err := os.Stat(copyPath); err != nil {
		t.Fatalf("copy of format 1 dropped at quit: %v", err)
	}
	bmBuildHook = nil
	f.open()
	f.m.SetModels(&testModels{})
	f.m.SetOSText(nil)
	ps = f.m.passages()
	if !ps.waitWordIndex(10 * time.Second) {
		t.Fatal("word index not built after the restart")
	}
	if n := f.m.IndexPassagesNow(context.Background()); n != 0 {
		t.Errorf("the build read %d files again", n)
	}
	res, err := f.m.Retrieve(context.Background(), "budget", ChatScope{}, 4, nil)
	if err != nil || len(res.Sources) == 0 {
		t.Fatalf("rebuilt index finds nothing: %v", err)
	}
	if err := ps.save(true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(copyPath); !os.IsNotExist(err) {
		t.Errorf("copy kept after the new index was proven: %v", err)
	}
}

// Off and Forget while a build runs: concurrent purges and queries never
// deadlock with the builder (run with -race).
func TestWordIndexConcurrentPurge(t *testing.T) {
	f, _, gone := wordIndexFix(t)
	tm := &testModels{}
	f.open()
	f.m.SetModels(tm)
	f.m.SetOSText(nil)
	ps := f.m.passages()
	tm.off = []string{filepath.Dir(gone)} // set before the goroutines (testModels reads it unlocked)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 20; i++ {
			f.m.SearchMeaning("spring planning", MeaningOptions{})
		}
	}()
	go func() {
		defer wg.Done()
		f.m.PurgeDerived(filepath.Dir(gone))
	}()
	wg.Wait()
	if !ps.waitWordIndex(10 * time.Second) {
		t.Fatal("word index not built")
	}
	ps.mu.RLock()
	defer ps.mu.RUnlock()
	if _, ok := ps.bm.Post["zephyrine"]; ok {
		t.Error("purged word in the index")
	}
}
