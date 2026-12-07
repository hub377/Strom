package fsapi

// Copies, compression and extraction write under a hidden temp name and
// rename into place when complete (adverse-storage#1, concurrent-actors#1):
// a paused, stalled or killed job never shows a partial item under the real
// name, so rules, sync and Strom Mind never act on one.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// pausedJob starts a job, waits until it has written something and pauses it.
func (f *fixture) pausedJob(req map[string]any) string {
	f.t.Helper()
	id := f.startJob(req)
	f.waitJob(id, func(v JobView) bool { return v.Done.Bytes > 0 })
	if v, c, _ := f.jobAction(id, "pause", nil); c != 200 || v.State != jobPaused {
		f.t.Fatalf("pause %d %+v", c, v)
	}
	time.Sleep(50 * time.Millisecond) // the worker reaches its checkpoint
	return id
}

func TestPausedCopyJobShowsNothingUnderFinalName(t *testing.T) {
	f := newFixture(t)
	withJobDelay(t, 15*time.Millisecond)
	old := time.Now().Add(-48 * time.Hour)
	big := strings.Repeat("z", 8<<20)
	src := f.write("src/movie.mp4", big)
	os.Chtimes(src, old, old)
	dest := f.mkdir("Downloads")
	id := f.pausedJob(map[string]any{"kind": "copy", "sources": []string{src}, "dest": dest})
	final := filepath.Join(dest, "movie.mp4")
	if fi, err := os.Lstat(final); err == nil {
		t.Fatalf("a paused copy shows %d of %d bytes under the final name", fi.Size(), len(big))
	}
	if len(hiddenTemps(t, dest)) != 1 {
		t.Errorf("the partial copy should be one hidden temp: %v", hiddenTemps(t, dest))
	}
	f.jobAction(id, "resume", nil)
	v := f.waitJob(id, finished)
	fi, err := os.Lstat(final)
	if v.State != jobDone || err != nil || fi.Size() != int64(len(big)) || !fi.ModTime().Equal(old) {
		t.Fatalf("after resume: %+v %v", v, err)
	}
	if tmp := hiddenTemps(t, dest); len(tmp) != 0 {
		t.Errorf("temp left behind: %v", tmp)
	}
	if v.Results[0].Target != final {
		t.Errorf("result %+v", v.Results)
	}
}

func TestPausedFolderCopyJobShowsNothingUntilCancel(t *testing.T) {
	f := newFixture(t)
	withJobDelay(t, 15*time.Millisecond)
	for _, n := range []string{"a.jpg", "b.jpg", "c.jpg"} {
		f.write("src/Album/"+n, strings.Repeat("p", 2<<20))
	}
	dest := f.mkdir("Inbox")
	id := f.pausedJob(map[string]any{"kind": "copy", "sources": []string{filepath.Join(f.root, "src/Album")}, "dest": dest})
	final := filepath.Join(dest, "Album")
	if exists(final) {
		t.Fatal("a paused folder copy shows a partial folder under the final name")
	}
	// DESIGN 10.2: cancel keeps the completed items (and records undo)
	f.waitJob(id, func(v JobView) bool { return v.State == jobPaused })
	f.jobAction(id, "resume", nil)
	f.waitJob(id, func(v JobView) bool { return v.Done.Bytes > 2<<20 })
	f.jobAction(id, "cancel", nil)
	v := f.waitJob(id, finished)
	if v.State != jobCancelled || !exists(filepath.Join(final, "a.jpg")) {
		t.Fatalf("cancel: %+v, a.jpg kept %v", v, exists(filepath.Join(final, "a.jpg")))
	}
	if readFile(t, filepath.Join(final, "a.jpg")) != strings.Repeat("p", 2<<20) {
		t.Error("completed item damaged")
	}
	des, _ := os.ReadDir(final)
	for _, de := range des {
		if fi, _ := de.Info(); fi.Size() != 2<<20 {
			t.Errorf("partial file kept after cancel: %s %d", de.Name(), fi.Size())
		}
	}
	if tmp := hiddenTemps(t, dest); len(tmp) != 0 {
		t.Errorf("temp left behind: %v", tmp)
	}
	if l := f.undoLabels(); len(l) == 0 || l[0] != "Copy “Album”" {
		t.Errorf("undo after cancel %v", l)
	}
}

func TestPausedCompressAndExtractShowNothingUnderFinalName(t *testing.T) {
	f := newFixture(t)
	big := strings.Repeat("c", 8<<20)
	f.write("pack/big.bin", big)
	f.write("pack/small.txt", "s")
	out := f.mkdir("out")
	zp := f.write("out/pack.zip", "")
	if err := writeZip(zp, []string{filepath.Join(f.root, "pack")}, f.root); err != nil {
		t.Fatal(err)
	}
	withJobDelay(t, 15*time.Millisecond)

	// compress
	id := f.pausedJob(map[string]any{"kind": "compress", "sources": []string{filepath.Join(f.root, "pack")}, "dest": f.root, "name": "Backup.zip"})
	if exists(filepath.Join(f.root, "Backup.zip")) {
		t.Fatal("a paused compression shows a partial archive under the final name")
	}
	if v := f.job(id); v.Label != "Compressing “Backup.zip”" {
		t.Errorf("label %q", v.Label)
	}
	f.jobAction(id, "resume", nil)
	v := f.waitJob(id, finished)
	if v.State != jobDone || v.Path != filepath.Join(f.root, "Backup.zip") || !exists(v.Path) {
		t.Fatalf("compress %+v", v)
	}
	if tmp := hiddenTemps(t, f.root); len(tmp) != 0 {
		t.Errorf("temp left behind: %v", tmp)
	}

	// extract into a new folder
	id = f.pausedJob(map[string]any{"kind": "extract", "archive": zp, "dest": out, "mode": "folder"})
	if exists(filepath.Join(out, "pack")) {
		t.Fatal("a paused extraction shows a partial folder under the final name")
	}
	f.jobAction(id, "resume", nil)
	v = f.waitJob(id, finished)
	if v.State != jobDone || v.Path != filepath.Join(out, "pack") || readFile(t, filepath.Join(out, "pack/pack/big.bin")) != big {
		t.Fatalf("extract %+v", v)
	}
	if tmp := hiddenTemps(t, out); len(tmp) != 0 {
		t.Errorf("temp left behind: %v", tmp)
	}
	if u, c := f.undo(); c != 200 || exists(filepath.Join(out, "pack")) {
		t.Errorf("undo extract %d %+v", c, u)
	}
}

// Compare and sync never list Strom's own temp names, also with hidden
// items shown: a copy in progress there must not be copied or deleted.
func TestSyncPlanSkipsStromTemps(t *testing.T) {
	f := newFixture(t)
	left := f.mkdir("Work")
	right := f.mkdir("Backup")
	f.write("Work/.strom-tmp-0123456789ab", "partial")
	f.write("Work/.hidden", "h")
	f.write("Backup/.strom-x-12345", "staged")
	var plan struct {
		Items []SyncItem `json:"items"`
	}
	if c := f.post("/api/sync/plan", map[string]any{"left": left, "right": right, "mode": "mirror", "hidden": true, "deleteExtra": true}, &plan); c != 200 {
		t.Fatalf("plan %d", c)
	}
	var rels []string
	for _, it := range plan.Items {
		rels = append(rels, it.Rel+" "+it.Op)
		if strings.HasPrefix(it.Rel, ".strom-") {
			t.Errorf("plan acts on a Strom temp: %+v", it)
		}
	}
	if len(plan.Items) != 1 || plan.Items[0].Rel != ".hidden" {
		t.Errorf("plan %v", rels)
	}
}

// concurrent-actors#1 (1): a rule in the destination of a paused copy job
// does not copy the partial file.
func TestRuleIgnoresPausedCopyJob(t *testing.T) {
	f := newRulesFix(t)
	withJobDelay(t, 15*time.Millisecond)
	big := strings.Repeat("z", 8<<20)
	src := f.write("src/movie.mp4", big)
	in := f.mkdirB("Downloads")
	f.saveRules(map[string]any{"id": "c", "name": "Backup", "enabled": true, "folder": in,
		"conditions": []any{cond("ext", "is", "mp4")},
		"actions":    []any{map[string]any{"type": "copy", "to": "~/Backup"}}})
	time.Sleep(100 * time.Millisecond)
	var st jobStart
	if c := f.do("POST", "/api/jobs", map[string]any{"kind": "copy", "sources": []string{src}, "dest": in}, &st); c != 202 {
		t.Fatalf("start %d", c)
	}
	waitJob := func(cond func(JobView) bool) JobView {
		var v JobView
		waitFor(t, 10*time.Second, "job", func() bool { f.do("GET", "/api/jobs/"+st.ID, nil, &v); return cond(v) })
		return v
	}
	waitJob(func(v JobView) bool { return v.Done.Bytes > 0 })
	var pv JobView
	f.do("POST", "/api/jobs/"+st.ID+"/pause", map[string]any{}, &pv)
	time.Sleep(600 * time.Millisecond) // debounce + stable wait, several times over
	if f.exists("Backup/movie.mp4") {
		fi, _ := os.Stat(filepath.Join(f.root, "Backup/movie.mp4"))
		t.Fatalf("the rule copied the partial file of a paused job (%d of %d bytes)", fi.Size(), len(big))
	}
	f.do("POST", "/api/jobs/"+st.ID+"/resume", map[string]any{}, &pv)
	if v := waitJob(finished); v.State != jobDone {
		t.Fatalf("job %+v", v)
	}
	waitFor(t, 5*time.Second, "rule copy of the complete file", func() bool {
		fi, err := os.Stat(filepath.Join(f.root, "Backup/movie.mp4"))
		return err == nil && fi.Size() == int64(len(big))
	})
}
