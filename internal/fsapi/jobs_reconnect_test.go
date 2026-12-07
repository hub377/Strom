package fsapi

import (
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

// A job waiting for a conflict decision, or paused, emits nothing until
// someone acts on it. A page that loads again (reload, or the web content
// process restarted) must still learn about it, or its conflict dialog and
// Cancel button are gone and the job holds a worker slot for good.
func TestEventsSendUnfinishedJobsToANewPage(t *testing.T) {
	f := newFixture(t)
	srv := httptest.NewServer(f.api)
	t.Cleanup(srv.Close)
	done := f.runJob(map[string]any{"kind": "trash", "paths": []string{f.write("x.txt", "x")}}).ID
	src := f.write("src/a.txt", "new")
	var waiting []string
	for _, d := range []string{"d1", "d2"} {
		f.write(d+"/a.txt", "old")
		id := f.startJob(map[string]any{"kind": "copy", "sources": []string{src}, "dest": filepath.Join(f.root, d), "conflict": "ask"})
		f.waitJob(id, func(v JobView) bool { return v.State == jobWaiting })
		waiting = append(waiting, id)
	}
	// both slots are taken: the next job stays queued; pause it as well
	queued := f.startJob(map[string]any{"kind": "copy", "sources": []string{src}, "dest": f.mkdir("d3"), "conflict": "ask"})
	if _, c, msg := f.jobAction(queued, "pause", nil); c != 200 {
		t.Fatalf("pause: %d %s", c, msg)
	}

	// the reloaded page connects
	s := bxConnect(t, srv.URL+"/api/events", nil)
	got := map[string]map[string]any{}
	deadline := time.After(2 * time.Second)
	for got[waiting[0]] == nil || got[waiting[1]] == nil || got[queued] == nil {
		select {
		case ev := <-s.events:
			if ev["type"] == "job" {
				j := ev["job"].(map[string]any)
				got[j["id"].(string)] = j
			}
		case <-deadline:
			t.Fatalf("the new page learned only about %v (want %v waiting and %s paused)", jobIDs(got), waiting, queued)
		}
	}
	for _, id := range waiting {
		if j := got[id]; j == nil || j["state"] != jobWaiting || j["conflict"] == nil {
			t.Errorf("job %s: %v", id, j)
		}
	}
	if j := got[queued]; j == nil || j["state"] != jobPaused {
		t.Errorf("paused job %s: %v", queued, j)
	}
	if j := got[done]; j != nil {
		t.Errorf("a finished job was sent again: %v", j)
	}
	// the page can now resolve the conflict, which frees the slot
	if _, c, msg := f.jobAction(waiting[0], "resolve", map[string]any{"action": "skip"}); c != 200 {
		t.Fatalf("resolve: %d %s", c, msg)
	}
	f.waitJob(waiting[0], finished)
	f.jobAction(waiting[1], "cancel", nil)
	f.jobAction(queued, "cancel", nil)
}

func jobIDs(m map[string]map[string]any) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}
