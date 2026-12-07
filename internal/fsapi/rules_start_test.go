package fsapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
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

// While the first arm still waits for a rule folder that does not answer,
// the rules can be saved: turning off the rule on the dead share is the
// user's way out and must not hang until the share answers.
func TestRulesSaveWhileFolderDead(t *testing.T) {
	newRulesFix(t) // test tunables
	root, cfg := t.TempDir(), t.TempDir()
	dead := filepath.Join(root, "NAS", "Scans")
	if err := os.MkdirAll(dead, 0o755); err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	var once sync.Once
	free := func() { once.Do(func() { close(release) }) }
	t.Cleanup(free)
	hook := func(dir string) ([]os.DirEntry, error) {
		if dir == dead {
			<-release // the share answers again
			return nil, errors.New("host is down")
		}
		return os.ReadDir(dir)
	}
	ruleReadDirHook.Store(&hook)
	t.Cleanup(func() { ruleReadDirHook.Store(nil) })
	rule := map[string]any{"id": "nas", "name": "Scans", "enabled": true,
		"folder": dead, "recursive": true, "applyTo": "new", "match": "all",
		"conditions": []any{cond("ext", "is", "pdf")},
		"actions":    []any{map[string]any{"type": "tag", "tags": []string{"Red"}}}}
	data, _ := json.Marshal(map[string]any{"version": 1, "rules": []any{rule}})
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
		free()
		(<-done).Close()
		t.Fatal("New waited for a rule folder that does not answer")
	}
	defer api.Close()
	defer free()

	save := func(what string) {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"rules": []any{rule}})
		saved := make(chan int, 1)
		go func() {
			req := httptest.NewRequest(http.MethodPost, "/api/rules", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			api.ServeHTTP(rec, req)
			saved <- rec.Code
		}()
		select {
		case code := <-saved:
			if code != 200 {
				t.Fatalf("%s: %d", what, code)
			}
		case <-time.After(3 * time.Second):
			free()
			<-saved
			t.Fatalf("%s waited for a rule folder that does not answer", what)
		}
	}
	// a save that keeps the rule on (its own arm waits for the share too)
	rule["name"] = "Scans from the share"
	save("renaming the rule")
	rule["enabled"] = false
	save("turning the rule off")
	if got := api.rulesEngine().ruleFolders(); len(got) != 0 {
		t.Fatalf("rule still on: %v", got)
	}
	// the stale first arm, once the share answers, must not bring the old
	// rules back
	free()
	<-api.rulesEngine().armed
	e := api.rulesEngine()
	e.mu.Lock()
	_, base := e.base["nas"]
	ticking := e.ticking
	e.mu.Unlock()
	if base || ticking {
		t.Fatalf("stale arm applied: base=%v ticking=%v", base, ticking)
	}
}
