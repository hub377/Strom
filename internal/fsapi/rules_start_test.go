package fsapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"strom/internal/platform"
)

// A rule folder that does not answer (a network share that stopped
// responding) must not hold up the start of the engine: New returns and the
// API answers while the folder still hangs.
func TestRulesStartDoesNotWaitForDeadFolder(t *testing.T) {
	newRulesFix(t) // test tunables
	root, cfg := t.TempDir(), t.TempDir()
	dead := filepath.Join(root, "NAS", "Scans")
	if err := os.MkdirAll(dead, 0o755); err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	hook := func(dir string) ([]os.DirEntry, error) {
		if dir == dead {
			<-release // the share answers again
			return nil, errors.New("host is down")
		}
		return os.ReadDir(dir)
	}
	ruleReadDirHook.Store(&hook)
	t.Cleanup(func() { ruleReadDirHook.Store(nil) })
	doc := map[string]any{"version": 1, "rules": []map[string]any{{"id": "nas", "name": "Scans", "enabled": true,
		"folder": dead, "recursive": true, "applyTo": "new", "match": "all",
		"conditions": []any{cond("ext", "is", "pdf")},
		"actions":    []any{map[string]any{"type": "tag", "tags": []string{"Red"}}}}}}
	data, _ := json.Marshal(doc)
	if err := os.WriteFile(filepath.Join(cfg, "rules.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	p := platform.NewTest(nil)
	p.Dir = t.TempDir()
	done := make(chan *API, 1)
	go func() { done <- New(Options{Platform: p, Home: root, ConfigDir: cfg}) }()
	var api *API
	select {
	case api = <-done:
	case <-time.After(3 * time.Second):
		close(release)
		(<-done).Close()
		t.Fatal("New waited for a rule folder that does not answer")
	}
	req := httptest.NewRequest(http.MethodGet, "/api/rules", nil)
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	var got struct {
		Rules []Rule `json:"rules"`
	}
	json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != 200 || len(got.Rules) != 1 || got.Rules[0].ID != "nas" {
		t.Fatalf("GET /api/rules while the folder hangs: %d %s", rec.Code, rec.Body.String())
	}
	close(release)
	api.Close()
}
