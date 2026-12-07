package fsapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"strom/internal/store"
)

// mcpFixture: home with Documents (cloud), Documents/Off (off),
// Documents/Local (local), Desktop (local by default), Private (outside
// the roots), plus a symlink from Documents to Private.
type mcpFixture struct {
	t    *testing.T
	api  *API
	home string
	cfg  string
}

func newMCPFixture(t *testing.T) *mcpFixture {
	t.Helper()
	base := t.TempDir()
	home := filepath.Join(base, "home")
	cfg := filepath.Join(base, "cfg")
	files := map[string]string{
		"Documents/proj/contract.txt": "contract text",
		"Documents/proj/.hidden.txt":  "hidden",
		"Documents/.git/config":       "x",
		"Documents/Off/secret.txt":    "secret",
		"Documents/Local/notes.txt":   "notes",
		"Desktop/todo.txt":            "todo",
		"Private/diary.txt":           "diary",
	}
	for rel, body := range files {
		p := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(home, "Private"), filepath.Join(home, "Documents", "escape")); err != nil {
		t.Fatal(err)
	}
	f := &mcpFixture{t: t, home: home, cfg: cfg}
	f.writePrivacy(map[string]string{
		filepath.Join(home, "Documents"):          PrivacyCloud,
		filepath.Join(home, "Documents", "Off"):   PrivacyOff,
		filepath.Join(home, "Documents", "Local"): PrivacyLocal,
	}, false)
	f.api = New(Options{Home: home, ConfigDir: cfg})
	return f
}

func (f *mcpFixture) writePrivacy(levels map[string]string, allowLocal bool) {
	f.t.Helper()
	dir := filepath.Join(f.cfg, "mind")
	os.MkdirAll(dir, 0o700)
	b, _ := json.Marshal(map[string]any{"folders": levels})
	os.WriteFile(filepath.Join(dir, "privacy.json"), b, 0o600)
	b, _ = json.Marshal(map[string]any{"mcp": map[string]any{"allowLocalOnlyForMCP": allowLocal}})
	os.WriteFile(filepath.Join(dir, "ai-settings.json"), b, 0o600)
}

func (f *mcpFixture) do(mcp bool, method, path string, q url.Values, body any, out any) int {
	f.t.Helper()
	u := path
	if q != nil {
		u += "?" + q.Encode()
	}
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, u, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if mcp {
		req.Header.Set(MCPClientHeader, MCPClientValue)
	}
	rec := httptest.NewRecorder()
	f.api.ServeHTTP(rec, req)
	if out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			f.t.Fatalf("%s %s: invalid JSON %q", method, u, rec.Body.String())
		}
	}
	return rec.Code
}

func (f *mcpFixture) p(rel string) string { return filepath.Join(f.home, rel) }

func TestMCPVisibilityRules(t *testing.T) {
	f := newMCPFixture(t)
	req := httptest.NewRequest("GET", "/api/list", nil)
	req.Header.Set(MCPClientHeader, "MCP")
	vis := f.api.MCPVisibleFunc(req)
	cases := map[string]bool{
		"Documents":                        true,
		"Documents/proj/contract.txt":      true,
		"Documents/proj/.hidden.txt":       false, // hidden file
		"Documents/.git/config":            false, // hidden folder
		"Documents/Off":                    false, // off
		"Documents/Off/secret.txt":         false,
		"Documents/Local/notes.txt":        false, // local, not allowed
		"Desktop/todo.txt":                 false, // default level local
		"Private/diary.txt":                false, // outside the roots
		"Documents/escape/diary.txt":       false, // symlink out of scope
		"Documents/proj/a.zip!/inner.txt":  true,  // archive path: judged by the archive
		"Documents/Off/a.zip!/inner.txt":   false, // archive in an off folder
		"Documents/proj/../../Private/x":   false, // .. is cleaned first
		"Documents/proj/not-yet-there.txt": true,
	}
	for rel, want := range cases {
		if got := vis(f.p(rel)); got != want {
			t.Errorf("visible(%s) = %v, want %v", rel, got, want)
		}
	}
	if vis("relative/path") || vis("") {
		t.Error("relative or empty paths must be invisible")
	}
	if !vis("~/Documents/proj") {
		t.Error("~ paths are expanded")
	}
	// Not an MCP request: everything is visible.
	plain := httptest.NewRequest("GET", "/api/list", nil)
	if !f.api.MCPVisible(plain, f.p("Private/diary.txt")) {
		t.Error("non-MCP requests are not filtered")
	}
	// Allow local-only folders.
	f.writePrivacy(map[string]string{
		f.p("Documents"): PrivacyCloud, f.p("Documents/Off"): PrivacyOff, f.p("Documents/Local"): PrivacyLocal,
	}, true)
	vis = f.api.MCPVisibleFunc(req)
	if !vis(f.p("Documents/Local/notes.txt")) || !vis(f.p("Desktop/todo.txt")) {
		t.Error("local folders must be visible when allowLocalOnlyForMCP is on")
	}
	if vis(f.p("Documents/Off/secret.txt")) || vis(f.p("Private/diary.txt")) {
		t.Error("off folders and non-roots stay invisible")
	}
}

func TestMCPPolicyDefaultsFailClosed(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, "Documents"), 0o755)
	api := New(Options{Home: home, ConfigDir: t.TempDir()})
	pol := api.MCPPolicy()
	if len(pol.Roots) != 3 || pol.AllowLocal || pol.Level(filepath.Join(home, "Documents")) != PrivacyLocal {
		t.Fatalf("defaults = %+v", pol)
	}
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set(MCPClientHeader, MCPClientValue)
	if api.MCPVisible(req, filepath.Join(home, "Documents")) {
		t.Fatal("nothing is visible to agents by default")
	}
}

func TestMCPPolicyRootsFileAndOverride(t *testing.T) {
	f := newMCPFixture(t)
	os.WriteFile(filepath.Join(f.cfg, "mind", "roots.json"), []byte(`{"roots":["~/Private"],"packDir":"`+f.p("Private/packs")+`"}`), 0o600)
	// levels change through the engine, as in the app: Private and Documents
	// cloud (a hand edit of privacy.json that opens a folder waits until the
	// engine reads the file again)
	pv := f.api.aiService().Privacy
	for p, l := range map[string]string{f.p("Private"): PrivacyCloud, f.p("Documents/Off"): "inherit", f.p("Documents/Local"): "inherit"} {
		if err := pv.Set(p, l); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set(MCPClientHeader, MCPClientValue)
	if !f.api.MCPVisible(req, f.p("Private/diary.txt")) || f.api.MCPVisible(req, f.p("Documents/proj")) {
		t.Fatal("roots.json must define the roots")
	}
	if got := f.api.mcpPacksDir(); got != f.p("Private/packs") {
		t.Fatalf("packs dir = %s", got)
	}
	SetMCPPolicyFunc(func(a *API) MCPPolicy {
		return MCPPolicy{Roots: []string{f.p("Desktop")}, Level: func(string) string { return PrivacyCloud }}
	})
	defer SetMCPPolicyFunc(nil)
	if !f.api.MCPVisible(req, f.p("Desktop/todo.txt")) || f.api.MCPVisible(req, f.p("Private/diary.txt")) {
		t.Fatal("SetMCPPolicyFunc must override the files")
	}
}

func TestMCPGate(t *testing.T) {
	f := newMCPFixture(t)
	// Endpoints outside the allowlist are refused for MCP clients.
	for _, p := range []string{"/api/trash", "/api/move", "/api/settings", "/api/raw", "/api/events", "/api/rename"} {
		var e struct{ Error string }
		if c := f.do(true, "POST", p, nil, map[string]any{"paths": []string{f.p("Documents/proj/contract.txt")}}, &e); c != 403 || !strings.Contains(e.Error, "Not available to MCP clients") {
			t.Errorf("%s: %d %q", p, c, e.Error)
		}
	}
	if _, err := os.Stat(f.p("Documents/proj/contract.txt")); err != nil {
		t.Fatal("the file must still exist")
	}
	// Listing a visible folder drops hidden / off / symlinked-out entries.
	var l struct {
		Path    string  `json:"path"`
		Parent  *string `json:"parent"`
		Entries []Entry `json:"entries"`
	}
	if c := f.do(true, "GET", "/api/list", url.Values{"path": {f.p("Documents")}, "hidden": {"1"}}, nil, &l); c != 200 {
		t.Fatalf("list: %d", c)
	}
	var names []string
	for _, e := range l.Entries {
		names = append(names, e.Name)
	}
	if strings.Join(names, ",") != "proj" {
		t.Fatalf("MCP list of Documents = %v (want only proj)", names)
	}
	if l.Parent != nil {
		t.Fatalf("parent outside the roots must be null, got %v", *l.Parent)
	}
	// The same listing without the header shows everything.
	f.do(false, "GET", "/api/list", url.Values{"path": {f.p("Documents")}, "hidden": {"1"}}, nil, &l)
	if len(l.Entries) < 5 {
		t.Fatalf("plain list = %d entries", len(l.Entries))
	}
	// Invisible request paths → 403 with the standard message.
	for _, rel := range []string{"Private", "Documents/Off", "Documents/escape", "Desktop"} {
		var e struct {
			Error     string `json:"error"`
			MCPHidden bool   `json:"mcpHidden"`
		}
		if c := f.do(true, "GET", "/api/list", url.Values{"path": {f.p(rel)}}, nil, &e); c != 403 || !e.MCPHidden || !strings.Contains(e.Error, "Not visible to agents") {
			t.Errorf("list %s: %d %+v", rel, c, e)
		}
	}
	// Search: results in off folders are dropped.
	var s struct {
		Entries []Entry `json:"entries"`
	}
	if c := f.do(true, "GET", "/api/search", url.Values{"path": {f.p("Documents")}, "q": {"t"}}, nil, &s); c != 200 {
		t.Fatalf("search: %d", c)
	}
	for _, e := range s.Entries {
		if strings.Contains(e.Path, "/Off") || strings.Contains(e.Path, "/Local") || strings.Contains(e.Path, "escape") {
			t.Errorf("search leaked %s", e.Path)
		}
	}
	// Body paths are checked (meta), visible ones pass.
	if c := f.do(true, "POST", "/api/meta", nil, map[string]any{"paths": []string{f.p("Documents/Off/secret.txt")}}, nil); c != 403 {
		t.Errorf("meta of an off file: %d", c)
	}
	if c := f.do(true, "POST", "/api/meta", nil, map[string]any{"paths": []string{f.p("Documents/proj/contract.txt")}}, nil); c != 200 {
		t.Errorf("meta of a visible file: %d", c)
	}
	// Text and remote.
	if c := f.do(true, "GET", "/api/text", url.Values{"path": {f.p("Private/diary.txt")}}, nil, nil); c != 403 {
		t.Errorf("text of a private file: %d", c)
	}
	if c := f.do(true, "POST", "/api/remote", nil, map[string]any{"cmd": "reveal", "path": f.p("Private/diary.txt")}, nil); c != 403 {
		t.Errorf("remote reveal of a private file: %d", c)
	}
	if c := f.do(true, "POST", "/api/remote", nil, map[string]any{"cmd": "reveal", "path": f.p("Documents/proj/contract.txt")}, nil); c != 200 {
		t.Errorf("remote reveal of a visible file: %d", c)
	}
}

func TestMCPFilterValue(t *testing.T) {
	vis := func(p string) bool { return strings.HasPrefix(p, "/ok") }
	var v any
	json.Unmarshal([]byte(`{"node":{"path":"/no/x","summary":"s"},"edges":[{"path":"/ok/a"},{"path":"/no/b"},{"to":{"path":"/no/c"},"why":"w"}],
		"paths":["/ok/1","/no/2","plain"],"target":"/no/t","q":"/no/not-a-path-key","name":"n"}`), &v)
	out, keep := mcpFilterValue(v, "", vis)
	if !keep {
		t.Fatal("top level kept")
	}
	b, _ := json.Marshal(out)
	want := `{"edges":[{"path":"/ok/a"},{"to":null,"why":"w"}],"name":"n","node":null,"paths":["/ok/1","plain"],"q":"/no/not-a-path-key","target":null}`
	if string(b) != want {
		t.Fatalf("filtered = %s\nwant      %s", b, want)
	}
	if _, keep := mcpFilterValue(map[string]any{"path": "/no"}, "", vis); keep {
		t.Fatal("invisible top-level object must not be kept")
	}
	if bad := mcpFirstHidden(map[string]any{"targets": []any{"Examplecorp", "/ok/x", "/no/y"}}, "", vis); bad != "/no/y" {
		t.Fatalf("first hidden = %q", bad)
	}
	if bad := mcpFirstHidden(map[string]any{"q": "/no/y"}, "", vis); bad != "" {
		t.Fatalf("non-path keys are not checked: %q", bad)
	}
}

func TestMCPScopeAndRecent(t *testing.T) {
	f := newMCPFixture(t)
	os.MkdirAll(f.p("Documents/Strom Context Packs/Example 2026-11-24"), 0o755)
	var sc struct {
		Roots []struct {
			Path, Level string
		} `json:"roots"`
		HiddenRoots int      `json:"hiddenRoots"`
		PacksDir    string   `json:"packsDir"`
		Packs       []string `json:"packs"`
	}
	if c := f.do(true, "GET", "/api/mcp/scope", nil, nil, &sc); c != 200 {
		t.Fatalf("scope: %d", c)
	}
	if len(sc.Roots) != 1 || sc.Roots[0].Path != f.p("Documents") || sc.Roots[0].Level != "cloud" {
		t.Fatalf("scope = %+v", sc)
	}
	// agents get no totals of what they cannot see and no pack folder path (P1)
	if sc.HiddenRoots != 0 || sc.PacksDir != "" || len(sc.Packs) != 0 {
		t.Fatalf("agent scope holds more than the share roots: %+v", sc)
	}
	var ui struct {
		HiddenRoots int    `json:"hiddenRoots"`
		PacksDir    string `json:"packsDir"`
	}
	f.do(false, "GET", "/api/mcp/scope", nil, nil, &ui)
	if ui.HiddenRoots != 2 || ui.PacksDir != f.p("Documents/Strom Context Packs") {
		t.Fatalf("UI scope = %+v", ui)
	}
	// Recent: an old file is excluded, off/local/private ones never appear.
	old := time.Now().Add(-72 * time.Hour)
	os.Chtimes(f.p("Documents/proj/contract.txt"), old, old)
	os.WriteFile(f.p("Documents/proj/new.txt"), []byte("n"), 0o644)
	var rc struct {
		Entries   []Entry `json:"entries"`
		Truncated bool    `json:"truncated"`
	}
	if c := f.do(true, "GET", "/api/mcp/recent", url.Values{"since": {"24h"}}, nil, &rc); c != 200 {
		t.Fatalf("recent: %d", c)
	}
	if len(rc.Entries) != 1 || rc.Entries[0].Name != "new.txt" {
		t.Fatalf("recent = %+v", rc.Entries)
	}
	f.do(true, "GET", "/api/mcp/recent", url.Values{"since": {"7d"}}, nil, &rc)
	if len(rc.Entries) != 2 || rc.Entries[0].Name != "new.txt" {
		t.Fatalf("recent 7d = %+v", rc.Entries)
	}
	if c := f.do(true, "GET", "/api/mcp/recent", url.Values{"since": {"soon"}}, nil, nil); c != 400 {
		t.Fatalf("bad since: %d", c)
	}
	if c := f.do(true, "GET", "/api/mcp/recent", url.Values{"path": {f.p("Private")}}, nil, nil); c != 403 {
		t.Fatalf("recent in a private folder: %d", c)
	}
}

func TestParseSince(t *testing.T) {
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	for in, want := range map[string]time.Time{
		"":                     now.Add(-24 * time.Hour),
		"90m":                  now.Add(-90 * time.Minute),
		"7d":                   now.Add(-7 * 24 * time.Hour),
		"2w":                   now.Add(-14 * 24 * time.Hour),
		"2026-11-01T08:00:00Z": time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC),
		"1700000000":           time.Unix(1700000000, 0),
	} {
		got, err := ParseSince(in, now)
		if err != nil || !got.Equal(want) {
			t.Errorf("ParseSince(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"soon", "-5h", "0d", "x7d"} {
		if _, err := ParseSince(bad, now); err == nil {
			t.Errorf("ParseSince(%q) must fail", bad)
		}
	}
	if d, err := ParseSince("2026-11-01", now); err != nil || d.Day() != 1 {
		t.Errorf("date: %v %v", d, err)
	}
}

func TestMCPFilterGeneric(t *testing.T) {
	f := newMCPFixture(t)
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set(MCPClientHeader, MCPClientValue)
	items := []string{f.p("Documents/proj/contract.txt"), f.p("Private/diary.txt"), f.p("Documents/Off/secret.txt")}
	got := MCPFilter(f.api, req, items, func(s string) string { return s })
	if len(got) != 1 || got[0] != items[0] {
		t.Fatalf("MCPFilter = %v", got)
	}
	if got := MCPFilter(f.api, httptest.NewRequest("GET", "/", nil), items, func(s string) string { return s }); len(got) != 3 {
		t.Fatal("non-MCP requests are not filtered")
	}
	rec := httptest.NewRecorder()
	MCPDeny(rec, "/x")
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "mcpHidden") {
		t.Fatalf("MCPDeny = %d %s", rec.Code, rec.Body.String())
	}
}

// privacy#1 at the agents' boundary: an Off folder inside a Cloud folder is
// renamed. The agents' filter asks the engine's identity evaluator too, so
// the folder stays Off for agents under its new name, right away and after
// a restart (the evaluator remembers the folder's identity in
// privacy.json). A hard link in the Cloud folder to a file of the Off
// folder is not visible either.
func TestMCPAgentsFollowRenamedOffFolder(t *testing.T) {
	cfg := t.TempDir()
	dir := filepath.Join(cfg, "mind")
	os.MkdirAll(dir, 0o700)
	home := t.TempDir()
	docs := filepath.Join(home, "Documents")
	priv := filepath.Join(docs, "Private")
	os.MkdirAll(priv, 0o755)
	os.WriteFile(filepath.Join(priv, "x.txt"), []byte("secret"), 0o644)
	os.WriteFile(filepath.Join(docs, "shared.txt"), []byte("shared"), 0o644)
	b, _ := json.Marshal(map[string]any{"version": 1, "folders": map[string]string{docs: PrivacyCloud, priv: PrivacyOff}})
	os.WriteFile(filepath.Join(dir, "privacy.json"), b, 0o600)
	os.WriteFile(filepath.Join(dir, "roots.json"), []byte(`{"roots":["`+docs+`"]}`), 0o600)
	f := newFixtureCfg(t, cfg)
	agent := map[string]string{MCPClientHeader: MCPClientValue}
	if pol := f.api.MCPPolicy(); pol.Level(filepath.Join(priv, "x.txt")) != PrivacyOff || pol.Level(filepath.Join(docs, "shared.txt")) != PrivacyCloud {
		t.Fatalf("before the rename: %s, %s", pol.Level(filepath.Join(priv, "x.txt")), pol.Level(filepath.Join(docs, "shared.txt")))
	}
	ren := filepath.Join(docs, "Private 2025")
	if err := os.Rename(priv, ren); err != nil {
		t.Fatal(err)
	}
	check := func(when string, f *fixture) {
		t.Helper()
		if l := f.api.MCPPolicy().Level(filepath.Join(ren, "x.txt")); l != PrivacyOff {
			t.Errorf("%s: agents see the renamed Off folder as %s", when, l)
		}
		if rec := f.do("GET", "/api/list", url.Values{"path": {ren}}, agent); rec.Code != http.StatusForbidden {
			t.Errorf("%s: agent listed the renamed Off folder: %d %.200s", when, rec.Code, rec.Body.String())
		}
		if rec := f.do("GET", "/api/list", url.Values{"path": {docs}}, agent); rec.Code != 200 || strings.Contains(rec.Body.String(), "Private 2025") || !strings.Contains(rec.Body.String(), "shared.txt") {
			t.Errorf("%s: agent listing of the Cloud folder: %d %.300s", when, rec.Code, rec.Body.String())
		}
	}
	check("right after the rename", f)
	// the next start: a new engine on the same data folder
	store.Clear(filepath.Join(dir, "privacy.json"))
	check("after a restart", newFixtureCfg(t, cfg))
	// privacy.json changed by hand while the engine runs (another folder
	// added): agents are judged by the stricter of the engine's evaluator
	// and a view of the file, so the renamed folder stays Off. The engine
	// alone already answers Off here; that the view itself follows a rename
	// through the remembered identities is tested in internal/ai
	// (TestPrivacyViewOfFile).
	var doc map[string]any
	raw, _ := os.ReadFile(filepath.Join(dir, "privacy.json"))
	if err := json.Unmarshal(raw, &doc); err != nil || doc["ids"] == nil {
		t.Fatalf("privacy.json keeps no identities: %v %s", err, raw)
	}
	doc["folders"].(map[string]any)[filepath.Join(home, "Elsewhere")] = PrivacyCloud
	raw, _ = json.Marshal(doc)
	os.WriteFile(filepath.Join(dir, "privacy.json"), raw, 0o600)
	for _, fo := range f.api.aiService().Privacy.List() {
		if fo.Path == filepath.Join(home, "Elsewhere") {
			t.Fatal("the engine read the hand edit; this step tests the view")
		}
	}
	check("after a hand edit", f)
	// a second name of an Off file, placed in the Cloud folder
	if err := os.Link(filepath.Join(ren, "x.txt"), filepath.Join(docs, "link.txt")); err != nil {
		t.Skip("no hard links here:", err)
	}
	if l := f.api.MCPPolicy().Level(filepath.Join(docs, "link.txt")); l != PrivacyOff {
		t.Errorf("a hard link to an Off file in the Cloud folder is %s for agents", l)
	}
}
