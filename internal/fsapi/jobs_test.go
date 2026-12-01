package fsapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type jobStart struct {
	ID    string  `json:"id"`
	Job   JobView `json:"job"`
	Error string  `json:"error"`
}

func (f *fixture) startJob(req map[string]any) string {
	f.t.Helper()
	var r jobStart
	if c := f.post("/api/jobs", req, &r); c != http.StatusAccepted || r.ID == "" {
		f.t.Fatalf("start job %v: %d %+v", req, c, r)
	}
	return r.ID
}

func (f *fixture) job(id string) JobView {
	f.t.Helper()
	var v JobView
	if c := f.get("/api/jobs/"+id, nil, &v); c != 200 {
		f.t.Fatalf("get job %s: %d", id, c)
	}
	return v
}

// waitJob polls until cond holds (or fails after 10 s).
func (f *fixture) waitJob(id string, cond func(JobView) bool) JobView {
	f.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		v := f.job(id)
		if cond(v) {
			return v
		}
		if time.Now().After(deadline) {
			f.t.Fatalf("job %s: timeout, last %+v", id, v)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func finished(v JobView) bool {
	return v.State == jobDone || v.State == jobFailed || v.State == jobCancelled
}

func (f *fixture) runJob(req map[string]any) JobView {
	f.t.Helper()
	return f.waitJob(f.startJob(req), finished)
}

func (f *fixture) jobAction(id, action string, body any) (JobView, int, string) {
	f.t.Helper()
	if body == nil {
		body = map[string]any{}
	}
	var raw json.RawMessage
	c := f.post("/api/jobs/"+id+"/"+action, body, &raw)
	var v JobView
	var e struct {
		Error string `json:"error"`
	}
	json.Unmarshal(raw, &v)
	json.Unmarshal(raw, &e)
	return v, c, e.Error
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func withJobDelay(t *testing.T, d time.Duration) {
	jobTestDelay = d
	t.Cleanup(func() { jobTestDelay = 0 })
}

func TestJobCopyBasicAndUndo(t *testing.T) {
	f := newFixture(t)
	a := f.write("src/a.txt", "hello")
	d := f.mkdir("src/dir")
	f.write("src/dir/x.bin", strings.Repeat("x", 3000))
	dest := f.mkdir("dest")
	v := f.runJob(map[string]any{"kind": "copy", "sources": []string{a, d}, "dest": dest, "conflict": "ask"})
	if v.State != jobDone || len(v.Results) != 2 || v.Results[0].Target != filepath.Join(dest, "a.txt") {
		t.Fatalf("job %+v", v)
	}
	if v.Total.Bytes != 3005 || v.Total.Items != 3 || v.Done != v.Total {
		t.Errorf("counts total %+v done %+v", v.Total, v.Done)
	}
	if v.Kind != "copy" || v.Label != "Copying 2 items" || v.Started == nil || v.Finished == nil || v.Conflict != nil {
		t.Errorf("meta %+v", v)
	}
	if readFile(t, filepath.Join(dest, "dir", "x.bin")) != strings.Repeat("x", 3000) {
		t.Error("content")
	}
	if l := f.undoLabels(); len(l) != 1 || l[0] != "Copy 2 items" {
		t.Fatalf("undo labels %v", l)
	}
	if u, c := f.undo(); c != 200 || exists(filepath.Join(dest, "a.txt")) || exists(filepath.Join(dest, "dir")) {
		t.Errorf("undo %d %+v", c, u)
	}
	// list
	var lr struct {
		Jobs []JobView `json:"jobs"`
	}
	if c := f.get("/api/jobs", nil, &lr); c != 200 || len(lr.Jobs) != 1 || lr.Jobs[0].ID != v.ID {
		t.Errorf("list %d %+v", c, lr)
	}
	// copy into the same folder = duplicate ("a 2.txt"), never a conflict
	v = f.runJob(map[string]any{"kind": "copy", "sources": []string{a}, "dest": filepath.Dir(a), "conflict": "ask"})
	if v.State != jobDone || v.Results[0].Target != filepath.Join(filepath.Dir(a), "a 2.txt") {
		t.Errorf("duplicate %+v", v)
	}
}

func TestJobValidation(t *testing.T) {
	f := newFixture(t)
	a := f.write("a.txt", "x")
	cases := []map[string]any{
		{"kind": "bogus"},
		{"kind": "copy", "sources": []string{}, "dest": f.root},
		{"kind": "copy", "sources": []string{a}, "dest": a},
		{"kind": "copy", "sources": []string{a}, "dest": f.root, "conflict": "maybe"},
		{"kind": "extract", "archive": a, "dest": f.root},
		{"kind": "extract", "archive": a, "mode": "x"},
		{"kind": "compress", "sources": []string{}, "dest": f.root},
		{"kind": "trash"},
	}
	for _, c := range cases {
		var r jobStart
		if code := f.post("/api/jobs", c, &r); code < 400 || r.Error == "" {
			t.Errorf("%v: %d %+v", c, code, r)
		}
	}
	var e struct{ Error string }
	if c := f.get("/api/jobs/j99", nil, &e); c != 404 || e.Error != "Job not found" {
		t.Errorf("missing job %d %q", c, e.Error)
	}
}

func TestJobConflictReplaceSkipKeepBoth(t *testing.T) {
	f := newFixture(t)
	f.write("src/a.txt", "new a")
	f.write("src/b.txt", "new b")
	f.write("src/c.txt", "new c")
	f.write("dest/a.txt", "old a")
	f.write("dest/b.txt", "old b")
	f.write("dest/c.txt", "old c")
	dest := filepath.Join(f.root, "dest")
	srcs := []string{filepath.Join(f.root, "src/a.txt"), filepath.Join(f.root, "src/b.txt"), filepath.Join(f.root, "src/c.txt")}
	id := f.startJob(map[string]any{"kind": "copy", "sources": srcs, "dest": dest, "conflict": "ask"})
	v := f.waitJob(id, func(v JobView) bool { return v.State == jobWaiting })
	if v.Conflict == nil || v.Conflict.Source.Name != "a.txt" || v.Conflict.Target.Path != filepath.Join(dest, "a.txt") ||
		v.Conflict.Remaining != 2 || !v.Conflict.CanReplace || v.Conflict.Target.Size != 5 {
		t.Fatalf("conflict %+v", v.Conflict)
	}
	if _, c, _ := f.jobAction(id, "resolve", map[string]any{"action": "nope"}); c != 400 {
		t.Errorf("bad action %d", c)
	}
	if _, c, _ := f.jobAction(id, "pause", nil); c != 409 {
		t.Errorf("pause while waiting %d", c)
	}
	if _, c, _ := f.jobAction(id, "resolve", map[string]any{"action": "replace"}); c != 200 {
		t.Fatalf("resolve %d", c)
	}
	v = f.waitJob(id, func(v JobView) bool { return v.State == jobWaiting && v.Conflict.Source.Name == "b.txt" })
	if v.Conflict.Remaining != 1 {
		t.Errorf("remaining %d", v.Conflict.Remaining)
	}
	f.jobAction(id, "resolve", map[string]any{"action": "skip"})
	v = f.waitJob(id, func(v JobView) bool { return v.State == jobWaiting && v.Conflict.Source.Name == "c.txt" })
	f.jobAction(id, "resolve", map[string]any{"action": "keepboth"})
	v = f.waitJob(id, finished)
	if v.State != jobDone || len(v.Results) != 3 || !v.Results[1].Skipped || v.Results[2].Target != filepath.Join(dest, "c 2.txt") {
		t.Fatalf("results %+v", v.Results)
	}
	if readFile(t, filepath.Join(dest, "a.txt")) != "new a" || readFile(t, filepath.Join(dest, "b.txt")) != "old b" ||
		readFile(t, filepath.Join(dest, "c.txt")) != "old c" || readFile(t, filepath.Join(dest, "c 2.txt")) != "new c" {
		t.Error("contents after resolve")
	}
	// the replaced file went to the Trash and comes back with undo
	if readFile(t, filepath.Join(f.trash, "a.txt")) != "old a" {
		t.Error("old a not in trash")
	}
	if u, c := f.undo(); c != 200 {
		t.Fatalf("undo %d %+v", c, u)
	}
	if readFile(t, filepath.Join(dest, "a.txt")) != "old a" || exists(filepath.Join(dest, "c 2.txt")) {
		t.Error("undo did not restore")
	}
}

func TestJobApplyAllAndPolicies(t *testing.T) {
	f := newFixture(t)
	for _, n := range []string{"a", "b", "c"} {
		f.write("src/"+n, "new")
		f.write("dest/"+n, "old")
	}
	f.mkdir("src/d")
	f.write("dest/d", "file named d") // file vs folder
	dest := filepath.Join(f.root, "dest")
	var srcs []string
	for _, n := range []string{"a", "b", "c", "d"} {
		srcs = append(srcs, filepath.Join(f.root, "src", n))
	}
	id := f.startJob(map[string]any{"kind": "copy", "sources": srcs, "dest": dest, "conflict": "ask"})
	f.waitJob(id, func(v JobView) bool { return v.State == jobWaiting })
	f.jobAction(id, "resolve", map[string]any{"action": "replace", "applyAll": true})
	// b and c are replaced silently; d (folder onto file) asks again
	v := f.waitJob(id, func(v JobView) bool { return v.State == jobWaiting && v.Conflict.Source.Name == "d" })
	if v.Conflict.CanReplace || v.Conflict.Remaining != 0 {
		t.Errorf("mismatch conflict %+v", v.Conflict)
	}
	if _, c, msg := f.jobAction(id, "resolve", map[string]any{"action": "replace"}); c != 400 || !strings.Contains(msg, "Keep both") {
		t.Errorf("replace on mismatch %d %q", c, msg)
	}
	f.jobAction(id, "resolve", map[string]any{"action": "keepboth"})
	v = f.waitJob(id, finished)
	if v.State != jobDone || readFile(t, filepath.Join(dest, "c")) != "new" || !isDirPath(filepath.Join(dest, "d 2")) {
		t.Fatalf("after apply-all %+v", v)
	}
	// conflict:"skip" up front
	f.write("src/a", "newer")
	v = f.runJob(map[string]any{"kind": "copy", "sources": srcs[:1], "dest": dest, "conflict": "skip"})
	if !v.Results[0].Skipped || readFile(t, filepath.Join(dest, "a")) != "new" {
		t.Errorf("skip policy %+v", v.Results)
	}
	// conflict:"replace" up front on a mismatch keeps both
	v = f.runJob(map[string]any{"kind": "copy", "sources": srcs[3:], "dest": dest, "conflict": "replace"})
	if v.Results[0].Target != filepath.Join(dest, "d 3") {
		t.Errorf("replace mismatch %+v", v.Results)
	}
	// default policy = keepboth (like /api/copy)
	v = f.runJob(map[string]any{"kind": "copy", "sources": srcs[:1], "dest": dest})
	if v.Results[0].Target != filepath.Join(dest, "a 2") {
		t.Errorf("default policy %+v", v.Results)
	}
}

func TestJobMergeFoldersCopyAndMove(t *testing.T) {
	f := newFixture(t)
	f.write("src/proj/a.txt", "new a")
	f.write("src/proj/sub/b.txt", "b")
	f.write("dest/proj/a.txt", "old a")
	f.write("dest/proj/c.txt", "c")
	src := filepath.Join(f.root, "src/proj")
	dest := filepath.Join(f.root, "dest")
	v := f.runJob(map[string]any{"kind": "move", "sources": []string{src}, "dest": dest, "conflict": "replace"})
	if v.State != jobDone || v.Results[0].Target != filepath.Join(dest, "proj") || v.Results[0].Error != "" {
		t.Fatalf("merge move %+v", v)
	}
	if readFile(t, filepath.Join(dest, "proj/a.txt")) != "new a" || readFile(t, filepath.Join(dest, "proj/sub/b.txt")) != "b" ||
		readFile(t, filepath.Join(dest, "proj/c.txt")) != "c" || exists(src) {
		t.Fatal("merged tree")
	}
	if l := f.undoLabels(); l[0] != "Move “proj”" {
		t.Errorf("label %v", l)
	}
	if u, c := f.undo(); c != 200 {
		t.Fatalf("undo %d %+v", c, u)
	}
	if readFile(t, filepath.Join(src, "a.txt")) != "new a" || readFile(t, filepath.Join(src, "sub/b.txt")) != "b" ||
		readFile(t, filepath.Join(dest, "proj/a.txt")) != "old a" || exists(filepath.Join(dest, "proj/sub")) {
		t.Fatal("undo of merge move")
	}
	// copy merge keeps the source
	v = f.runJob(map[string]any{"kind": "copy", "sources": []string{src}, "dest": dest, "conflict": "replace"})
	if v.State != jobDone || readFile(t, filepath.Join(dest, "proj/a.txt")) != "new a" || !exists(src) {
		t.Fatalf("merge copy %+v", v)
	}
	// moving a folder into itself fails per item
	v = f.runJob(map[string]any{"kind": "move", "sources": []string{src}, "dest": filepath.Join(src, "sub")})
	if v.State != jobFailed || !strings.Contains(v.Results[0].Error, "into itself") || v.Error == "" {
		t.Errorf("into itself %+v", v)
	}
}

func TestJobPauseResumeCancel(t *testing.T) {
	f := newFixture(t)
	withJobDelay(t, 15*time.Millisecond)
	big := strings.Repeat("z", 6<<20) // 6 chunks
	src := f.write("big.bin", big)
	dest := f.mkdir("dest")
	id := f.startJob(map[string]any{"kind": "copy", "sources": []string{src}, "dest": dest})
	f.waitJob(id, func(v JobView) bool { return v.State == jobRunning && v.Done.Bytes > 0 })
	v, c, _ := f.jobAction(id, "pause", nil)
	if c != 200 || v.State != jobPaused || !v.Paused {
		t.Fatalf("pause %d %+v", c, v)
	}
	time.Sleep(60 * time.Millisecond)
	d1 := f.job(id).Done.Bytes
	time.Sleep(60 * time.Millisecond)
	if d2 := f.job(id).Done.Bytes; d2 != d1 || d1 >= int64(len(big)) {
		t.Errorf("progress while paused %d → %d", d1, d2)
	}
	if v, c, _ = f.jobAction(id, "resume", nil); c != 200 || v.State != jobRunning {
		t.Fatalf("resume %d %+v", c, v)
	}
	v = f.waitJob(id, finished)
	if v.State != jobDone || readFile(t, filepath.Join(dest, "big.bin")) != big {
		t.Fatalf("after resume %+v", v.State)
	}
	if _, c, _ := f.jobAction(id, "pause", nil); c != 409 {
		t.Errorf("pause finished %d", c)
	}

	// cancel: the partial file is removed, the completed one stays and is undoable
	small := f.write("small.txt", "s")
	dest2 := f.mkdir("dest2")
	id = f.startJob(map[string]any{"kind": "copy", "sources": []string{small, src}, "dest": dest2})
	f.waitJob(id, func(v JobView) bool { return v.Done.Bytes > 1 })
	v, c, _ = f.jobAction(id, "cancel", nil)
	if c != 200 {
		t.Fatalf("cancel %d", c)
	}
	v = f.waitJob(id, finished)
	if v.State != jobCancelled || len(v.Results) != 2 || v.Results[1].Error != "Cancelled" {
		t.Fatalf("cancelled %+v", v)
	}
	if exists(filepath.Join(dest2, "big.bin")) || !exists(filepath.Join(dest2, "small.txt")) {
		t.Error("partial file kept or completed file removed")
	}
	if l := f.undoLabels(); l[0] != "Copy “small.txt”" {
		t.Errorf("undo after cancel %v", l)
	}
}

func TestJobQueueMaxTwo(t *testing.T) {
	f := newFixture(t)
	withJobDelay(t, 20*time.Millisecond)
	src := f.write("big.bin", strings.Repeat("q", 4<<20))
	var ids []string
	for i := 0; i < 3; i++ {
		ids = append(ids, f.startJob(map[string]any{"kind": "copy", "sources": []string{src}, "dest": f.mkdir("d" + string(rune('0'+i)))}))
	}
	f.waitJob(ids[1], func(v JobView) bool { return v.State == jobRunning })
	if v := f.job(ids[2]); v.State != jobQueued || v.Started != nil {
		t.Errorf("third job %s", v.State)
	}
	// a queued job can be cancelled immediately
	if v, c, _ := f.jobAction(ids[2], "cancel", nil); c != 200 || v.State != jobCancelled {
		t.Errorf("cancel queued %d %+v", c, v.State)
	}
	for _, id := range ids[:2] {
		f.jobAction(id, "cancel", nil)
		f.waitJob(id, finished)
	}
}

func TestJobTrashExtractCompress(t *testing.T) {
	f := newFixture(t)
	a := f.write("a.txt", "a")
	b := f.write("b.txt", "b")
	v := f.runJob(map[string]any{"kind": "trash", "paths": []string{a, b, filepath.Join(f.root, "missing")}})
	if v.State != jobDone || len(v.Results) != 3 || v.Results[2].Error == "" || exists(a) || v.Done.Items != 3 {
		t.Fatalf("trash %+v", v)
	}
	if v.Label != "Moving 3 items to the Trash" {
		t.Errorf("label %q", v.Label)
	}
	if u, c := f.undo(); c != 200 || u.Label != "Move to Trash (2)" || !exists(a) {
		t.Errorf("undo trash %d %+v", c, u)
	}

	// compress
	f.write("pack/x.txt", "x")
	f.write("pack/y/z.txt", "zz")
	v = f.runJob(map[string]any{"kind": "compress", "sources": []string{a, filepath.Join(f.root, "pack")}, "dest": f.root})
	zp := filepath.Join(f.root, "Archive.zip")
	if v.State != jobDone || v.Path != zp || !exists(zp) || v.Label != "Compressing “Archive.zip”" {
		t.Fatalf("compress %+v", v)
	}
	if l := f.undoLabels(); l[0] != "Compress “Archive.zip”" {
		t.Errorf("label %v", l)
	}

	// extract to a new folder
	out := f.mkdir("out")
	v = f.runJob(map[string]any{"kind": "extract", "archive": zp, "dest": out, "mode": "folder"})
	if v.State != jobDone || v.Path != filepath.Join(out, "Archive") || readFile(t, filepath.Join(out, "Archive/pack/y/z.txt")) != "zz" {
		t.Fatalf("extract folder %+v", v)
	}
	if v.Done != v.Total || v.Total.Bytes != 4 {
		t.Errorf("extract counts %+v %+v", v.Done, v.Total)
	}
	// extract here with a conflict on "a.txt" → ask → replace
	f.write("out/a.txt", "old")
	id := f.startJob(map[string]any{"kind": "extract", "archive": zp, "dest": out, "mode": "here", "conflict": "ask"})
	v = f.waitJob(id, func(v JobView) bool { return v.State == jobWaiting })
	if v.Conflict.Source.Path != zp+"!/a.txt" || v.Conflict.Target.Path != filepath.Join(out, "a.txt") {
		t.Errorf("extract conflict %+v", v.Conflict)
	}
	f.jobAction(id, "resolve", map[string]any{"action": "replace"})
	v = f.waitJob(id, finished)
	if v.State != jobDone || readFile(t, filepath.Join(out, "a.txt")) != "a" || len(v.Results) != 2 {
		t.Fatalf("extract here %+v", v)
	}
	des, _ := os.ReadDir(out)
	for _, de := range des {
		if strings.HasPrefix(de.Name(), ".strom-x-") {
			t.Error("temp folder left behind")
		}
	}
	if u, c := f.undo(); c != 200 || u.Label != "Extract “Archive.zip”" || readFile(t, filepath.Join(out, "a.txt")) != "old" || exists(filepath.Join(out, "pack")) {
		t.Errorf("undo extract %d %+v", c, u)
	}

	// copy out of an archive with a conflict → keepboth
	v = f.runJob(map[string]any{"kind": "copy", "sources": []string{zp + "!/pack"}, "dest": out})
	if v.State != jobDone || v.Results[0].Target != filepath.Join(out, "pack") || readFile(t, filepath.Join(out, "pack/x.txt")) != "x" {
		t.Fatalf("archive copy %+v", v)
	}
	v = f.runJob(map[string]any{"kind": "copy", "sources": []string{zp + "!/pack"}, "dest": out, "conflict": "keepboth"})
	if v.Results[0].Target != filepath.Join(out, "pack 2") || v.Results[0].Source != zp+"!/pack" {
		t.Errorf("archive keepboth %+v", v.Results)
	}
	// moving out of an archive is refused per item
	v = f.runJob(map[string]any{"kind": "move", "sources": []string{zp + "!/a.txt"}, "dest": out})
	if v.State != jobFailed || v.Results[0].Error != ReadOnlyMsg {
		t.Errorf("archive move %+v", v.Results)
	}
}

func TestJobEvents(t *testing.T) {
	f := newFixture(t)
	hub := f.api.eventHub()
	ch := hub.subscribe()
	defer hub.unsubscribe(ch)
	a := f.write("a.txt", "a")
	v := f.runJob(map[string]any{"kind": "copy", "sources": []string{a}, "dest": f.mkdir("d")})
	states := map[string]bool{}
	timeout := time.After(2 * time.Second)
	for !states[jobDone] {
		select {
		case data := <-ch:
			var ev struct {
				Type string  `json:"type"`
				Job  JobView `json:"job"`
			}
			json.Unmarshal(data, &ev)
			if ev.Type == "job" && ev.Job.ID == v.ID {
				states[ev.Job.State] = true
			}
		case <-timeout:
			t.Fatalf("no done event, saw %v", states)
		}
	}
	if !states[jobQueued] || !states[jobRunning] {
		t.Errorf("states %v", states)
	}
}

func TestJobRoutesMethods(t *testing.T) {
	f := newFixture(t)
	a := f.write("a.txt", "a")
	v := f.runJob(map[string]any{"kind": "copy", "sources": []string{a}, "dest": f.mkdir("d")})
	for _, c := range []struct {
		method, path string
		want         int
	}{
		{"DELETE", "/api/jobs", 405},
		{"POST", "/api/jobs/" + v.ID, 405},
		{"GET", "/api/jobs/" + v.ID + "/pause", 405},
		{"POST", "/api/jobs/" + v.ID + "/explode", 404},
		{"POST", "/api/jobs/" + v.ID + "/resolve", 400}, // empty body → bad JSON
	} {
		req := httptest.NewRequest(c.method, c.path, nil)
		rec := httptest.NewRecorder()
		f.api.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s %s = %d, want %d", c.method, c.path, rec.Code, c.want)
		}
	}
	if _, c, _ := f.jobAction(v.ID, "resolve", map[string]any{"action": "skip"}); c != 409 {
		t.Errorf("resolve when not waiting %d", c)
	}
}
