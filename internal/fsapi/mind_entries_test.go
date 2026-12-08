package fsapi

import "testing"

// The rows of a meaning search (and of Ask, Related and chat sources) get
// their list entries in one batch: one storage classifier per answer, so a
// linked parent folder is resolved once, not once per row on every key.
func TestMindResultsClassifiedInOneBatch(t *testing.T) {
	f := newMindFix(t)
	var res struct {
		Results []struct {
			Path  string         `json:"path"`
			Entry map[string]any `json:"entry"`
		} `json:"results"`
	}
	before := storageClassifiersMade.Load()
	if code := f.do("POST", "/api/mind/search", map[string]any{"q": "payroll"}, &res); code != 200 || len(res.Results) < 4 {
		t.Fatalf("search %d %+v", code, res)
	}
	if n := storageClassifiersMade.Load() - before; n != 1 {
		t.Errorf("%d storage classifiers for %d rows, want 1", n, len(res.Results))
	}
	for _, r := range res.Results {
		if r.Entry == nil || r.Entry["path"] != r.Path {
			t.Errorf("row without its entry: %+v", r)
		}
	}
}
