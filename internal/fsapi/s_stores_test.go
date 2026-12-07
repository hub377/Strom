package fsapi

import (
	"os"
	"path/filepath"
	"testing"

	"strom/internal/ai"
	"strom/internal/platform"
	"strom/internal/store"
)

func newFixtureCfg(t *testing.T, cfg string) *fixture {
	t.Helper()
	root := t.TempDir()
	p := platform.NewTest(nil)
	p.Dir = t.TempDir()
	f := &fixture{t: t, root: root, trash: p.Dir, api: New(Options{Platform: p, Home: root, ConfigDir: cfg})}
	t.Cleanup(f.api.Close)
	return f
}

// AD-3 at the engine: privacy.json unreadable with no backup → agents see
// nothing, Strom Mind is paused, the banner lists it; the owner starts over
// through POST /api/stores/reset.
func TestPrivacyFailClosedEngine(t *testing.T) {
	cfg := t.TempDir()
	os.MkdirAll(filepath.Join(cfg, "mind"), 0o700)
	os.WriteFile(filepath.Join(cfg, "mind", "privacy.json"), []byte(`{"folders":`), 0o600)
	f := newFixtureCfg(t, cfg)
	docs := f.mkdir("Documents")

	pol := f.api.MCPPolicy()
	if len(pol.Roots) != 0 || pol.Level(docs) != PrivacyOff {
		t.Fatalf("agents see something: roots %v level %s", pol.Roots, pol.Level(docs))
	}
	var st struct {
		Issues []store.Issue `json:"issues"`
	}
	if code := f.get("/api/stores", nil, &st); code != 200 {
		t.Fatalf("stores: %d", code)
	}
	found := false
	for _, is := range st.Issues {
		found = found || is.File == "mind/privacy.json" && is.Kind == store.KindFailClosed
	}
	if !found {
		t.Fatalf("no fail-closed issue: %+v", st.Issues)
	}
	var ms map[string]any
	if code := f.get("/api/mind/status", nil, &ms); code == 200 && ms["paused"] != true {
		t.Fatalf("Strom Mind not paused: %v", ms["paused"])
	}
	// agents may not read the banner
	if rec := f.do("GET", "/api/stores", nil, map[string]string{MCPClientHeader: MCPClientValue}); rec.Code == 200 {
		t.Fatalf("agent read /api/stores: %d", rec.Code)
	}
	// only privacy can be started over
	if code := f.post("/api/stores/reset", map[string]any{"file": "pins.json"}, nil); code != 400 {
		t.Fatalf("reset pins: %d", code)
	}
	if code := f.post("/api/stores/reset", map[string]any{"file": "mind/privacy.json"}, &st); code != 200 {
		t.Fatalf("reset: %d", code)
	}
	if f.api.aiService().Privacy.FailClosed() {
		t.Fatal("still fail-closed")
	}
	for _, is := range st.Issues {
		if is.Kind == store.KindFailClosed && is.File == "mind/privacy.json" {
			t.Fatalf("issue kept: %+v", is)
		}
	}
	if pol := f.api.MCPPolicy(); pol.Level(docs) == PrivacyOff {
		t.Fatal("agents still see nothing after the reset")
	}
}

// The next start after failing closed: privacy.json was moved aside as a
// quarantined copy and the owner has not chosen Start Over. Agents still see
// nothing and Strom Mind stays paused; it is not a fresh install.
func TestPrivacyFailClosedAfterRestartEngine(t *testing.T) {
	cfg := t.TempDir()
	os.MkdirAll(filepath.Join(cfg, "mind"), 0o700)
	os.WriteFile(filepath.Join(cfg, "mind", "privacy.json.corrupt-20260101-101010"), []byte(`{"folders":`), 0o600)
	f := newFixtureCfg(t, cfg)
	docs := f.mkdir("Documents")
	if pol := f.api.MCPPolicy(); len(pol.Roots) != 0 || pol.Level(docs) != PrivacyOff {
		t.Fatalf("agents see something: roots %v level %s", pol.Roots, pol.Level(docs))
	}
	if !f.api.aiService().Privacy.FailClosed() {
		t.Fatal("Strom Mind not paused")
	}
}

// "Delete Strom Mind data" while privacy fails closed, then a restart: the
// quarantined copy of privacy.json stays, so the next start still fails
// closed. Only Start Over may put Off folders back at the default level.
func TestPrivacyFailClosedSurvivesDeleteAll(t *testing.T) {
	cfg := t.TempDir()
	dir := filepath.Join(cfg, "mind")
	os.MkdirAll(dir, 0o700)
	pp := filepath.Join(dir, "privacy.json")
	os.WriteFile(pp, []byte(`{"version":1,"folders":{"/x/Private":"off"`), 0o600)
	f := newFixtureCfg(t, cfg)
	if !f.api.aiService().Privacy.FailClosed() {
		t.Fatal("not failing closed at the start")
	}
	if code := f.post("/api/mind/delete-all", map[string]any{"confirm": true}, nil); code != 200 {
		t.Fatalf("delete-all: %d", code)
	}
	if !f.api.aiService().Privacy.FailClosed() {
		t.Fatal("delete-all ended failing closed")
	}
	if q, _ := filepath.Glob(pp + ".corrupt-*"); len(q) == 0 {
		t.Fatal("delete-all removed the quarantined copy of privacy.json")
	}
	// the next start (a new process: no issue in the registry)
	store.Clear(pp)
	p := ai.NewPrivacy(pp)
	if !p.FailClosed() || p.Level("/x/Private/a.txt") != ai.LevelOff {
		t.Fatalf("after delete-all and a restart: failClosed=%v level=%s", p.FailClosed(), p.Level("/x/Private/a.txt"))
	}
	f2 := newFixtureCfg(t, cfg)
	docs := f2.mkdir("Documents")
	if pol := f2.api.MCPPolicy(); len(pol.Roots) != 0 || pol.Level(docs) != PrivacyOff {
		t.Fatalf("agents see something after delete-all and a restart: roots %v level %s", pol.Roots, pol.Level(docs))
	}
}

// The handover route only works on a headless engine; agents can't call it.
func TestHandoverRoute(t *testing.T) {
	f := newFixture(t)
	if rec := f.do("POST", "/api/handover", nil, nil); rec.Code != 409 {
		t.Fatalf("window engine: %d %s", rec.Code, rec.Body)
	}
	done := make(chan struct{})
	f.api.SetHandoverHandler(func() { close(done) })
	if rec := f.do("POST", "/api/handover", nil, map[string]string{MCPClientHeader: MCPClientValue}); rec.Code != 403 {
		t.Fatalf("agent: %d", rec.Code)
	}
	if rec := f.do("POST", "/api/handover", nil, nil); rec.Code != 200 {
		t.Fatalf("headless: %d %s", rec.Code, rec.Body)
	}
	<-done
}

// A store from a newer Strom is used read-only: the change is refused with a
// clear message and the file stays as it was.
func TestNewerRulesFileReadOnly(t *testing.T) {
	cfg := t.TempDir()
	content := `{"version":99,"rules":[]}`
	os.WriteFile(filepath.Join(cfg, "pins.json"), []byte(`{"version":99,"pins":[{"name":"A","path":"/tmp"}]}`), 0o600)
	os.WriteFile(filepath.Join(cfg, "rules.json"), []byte(content), 0o600)
	f := newFixtureCfg(t, cfg)
	var r struct {
		Pins  []Pin  `json:"pins"`
		Error string `json:"error"`
	}
	if code := f.get("/api/pins", nil, &r); code != 200 || len(r.Pins) != 1 {
		t.Fatalf("newer pins not used: %d %+v", code, r)
	}
	if code := f.post("/api/pins", map[string]any{"pins": []Pin{}}, &r); code == 200 {
		t.Fatal("newer pins.json overwritten")
	}
	f.api.loadRules()
	if err := f.api.saveRules(nil); err == nil {
		t.Fatal("newer rules.json overwritten")
	}
	if b, _ := os.ReadFile(filepath.Join(cfg, "rules.json")); string(b) != content {
		t.Fatalf("changed: %s", b)
	}
}
