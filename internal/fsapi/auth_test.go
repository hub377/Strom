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

// AD-1: the route × credential table. Every route the API registers is in
// exactly one of these lists. A new route fails TestRouteCredentialTableComplete
// until it is added here; RouteClass gives it RouteUI (closed to the
// clientToken) unless it is on the CLI, agent or native-bridge lists in
// auth.go / mcp_filter.go.
var authTable = map[string]string{
	RouteUI: `
/api/ /api/actions /api/actions/reveal-dir /api/actions/run /api/batchrename /api/checksum /api/cloud /api/compare
/api/compress /api/connect /api/sharepoint /api/sharepoint/resolve /api/copy /api/diagnostics /api/diagnostics/export /api/duplicates /api/eject /api/events /api/extract
/api/finder /api/finder/favorites /api/jobs /api/jobs/ /api/mcp/claude-desktop /api/mind/chat/attachment
/api/mind/chat/suggestions /api/mind/chats /api/mind/chats/ /api/mind/connections /api/mind/connections/detect /api/mind/connections/meetings /api/mind/delete-all /api/mind/forget /api/mind/garden
/api/mind/hide /api/mind/index/folder /api/mind/index/rebuild /api/mind/index/status /api/mind/link /api/mind/log
/api/mind/models /api/mind/ollama/start /api/mind/ollama/stop /api/mind/passage /api/mind/pin /api/mind/privacy
/api/mind/pull /api/mind/pull/ /api/mind/query /api/mind/reindex /api/mind/rename /api/mind/roots /api/mind/search /api/mind/settings /api/mind/similar
/api/mind/status /api/mind/test/learn /api/mind/tree /api/mind/unlink /api/mkdir /api/move /api/newfile /api/open
/api/organize/collect /api/organize/tidy/plan /api/organize/tidy/apply /api/organize/tag /api/leave /api/leave/check
/api/pins /api/places /api/quicklook /api/quit /api/raw /api/rename /api/rename/mask /api/reveal /api/rules
/api/rules/log /api/rules/run /api/rules/test /api/settings /api/smart /api/smart/run /api/stores /api/stores/reset /api/sync/plan /api/sync/run
/api/system /api/tags /api/tags/set /api/terminal /api/thumb /api/trash /api/tree /api/tree/data /api/tree/learned
/api/undo /api/usage /api/watch /api/workspaces
/api/health /api/health/report /api/health/report/save
/api/config/export /api/config/files /api/config/preview /api/config/import /api/config/undo`,
	RouteAgent: `
/api/info /api/list /api/mcp/recent /api/mcp/scope /api/meta /api/mind/ask /api/mind/changes /api/mind/chat
/api/mind/clusters /api/mind/entities /api/mind/entity /api/mind/list /api/mind/node /api/mind/pack
/api/mind/passages /api/mind/proposals /api/mind/proposals/ /api/mind/related /api/mind/why /api/search /api/text`,
	RouteShell: `
/api/mind/apple /api/mind/apple/next /api/mind/apple/result /api/mind/native /api/mind/native/next
/api/mind/native/result /api/native/power`,
	RouteClient: `/api/handover /api/ping /api/remote`,
}

// authFuture are classified routes that need not be registered yet (none
// now: /api/handover came with the single-engine lock, AD-2).
var authFuture = map[string]bool{}

// concrete turns a subtree pattern ("/api/jobs/") into a path under it.
func concrete(p string) string {
	if strings.HasSuffix(p, "/") {
		return p + "x"
	}
	return p
}

func TestRouteCredentialTableComplete(t *testing.T) {
	a := New(Options{Home: t.TempDir(), ConfigDir: t.TempDir()})
	defer a.Close()
	want := map[string]string{}
	for class, list := range authTable {
		for _, r := range strings.Fields(list) {
			if prev, dup := want[r]; dup {
				t.Errorf("%s is listed as %s and %s", r, prev, class)
			}
			want[r] = class
		}
	}
	for r := range clientRoutes {
		if !authFuture[r] && want[r] != RouteClient {
			t.Errorf("CLI route %s is not in the table as %s", r, RouteClient)
		}
	}
	reg := map[string]bool{}
	for _, r := range a.Routes() {
		reg[r] = true
		class, ok := want[r]
		if !ok {
			t.Errorf("route %s is not classified: add it to authTable (auth_test.go); the clientToken may not call it unless it is a CLI or agent route", r)
			continue
		}
		if got := RouteClass(concrete(r)); got != class {
			t.Errorf("route %s: RouteClass says %s, the table says %s", r, got, class)
		}
	}
	for r := range want {
		if !reg[r] && !authFuture[r] {
			t.Errorf("authTable lists %s, which is not registered", r)
		}
	}
	if len(reg) < 100 {
		t.Fatalf("only %d routes seen: the route recorder misses registrations", len(reg))
	}
}

// authSetup is one credential situation.
type authSetup struct {
	name  string
	creds *Credentials
	tok   string
	cred  Credential
}

func authSetups(t *testing.T) []authSetup {
	browser := NewCredentials(false)
	legacy := NewCredentials(true) // today's shell: --shell, no handshake
	shell := NewCredentials(true)
	shellTok := NewSecret()
	if err := shell.ApplyHandshake([]byte(`{"v":1,"shellToken":"` + shellTok + `","launchKey":"` + NewSecret() + `"}`)); err != nil {
		t.Fatal(err)
	}
	return []authSetup{
		{"ui (browser)", browser, browser.UI, CredUI},
		{"client", browser, browser.Client, CredClient},
		{"ui (shell without handshake)", legacy, legacy.UI, CredUI},
		{"ui (shell after handshake)", shell, shell.UI, CredUI},
		{"shell", shell, shellTok, CredShell},
	}
}

// authAllowed is the expected table: class × setup.
func authAllowed(s authSetup, class string) bool {
	switch s.name {
	case "shell":
		return true
	case "client":
		return class == RouteClient || class == RouteAgent
	case "ui (shell without handshake)":
		return true
	default: // ui in a browser, ui after the handshake
		return class != RouteShell
	}
}

func TestRouteCredentialMatrix(t *testing.T) {
	home, cfg := t.TempDir(), t.TempDir()
	a := New(Options{Home: home, ConfigDir: cfg})
	defer a.Close()
	for _, s := range authSetups(t) {
		h := GuardWith(s.creds, 4321, a)
		for _, r := range a.Routes() {
			class := RouteClass(concrete(r))
			want := authAllowed(s, class)
			if got := s.creds.Allows(s.cred, class); got != want {
				t.Errorf("%s on %s (%s): allowed %v, want %v", s.name, r, class, got, want)
			}
			if want {
				continue // allowed requests would run the handler (quit, trash …): checked by Allows above
			}
			for _, m := range []string{http.MethodGet, http.MethodPost} {
				req := httptest.NewRequest(m, concrete(r), strings.NewReader("{}"))
				req.Host = "127.0.0.1:4321"
				req.Header.Set("X-Strom-Token", s.tok)
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				var body map[string]any
				json.Unmarshal(rec.Body.Bytes(), &body)
				if rec.Code != http.StatusForbidden || body["code"] != "scope" {
					t.Errorf("%s %s %s: %d %s, want 403 code scope", s.name, m, r, rec.Code, rec.Body.String())
				}
			}
		}
	}
}

func TestClientTokenForcesAgentFilter(t *testing.T) {
	home, cfg := t.TempDir(), t.TempDir()
	docs := filepath.Join(home, "Documents")
	os.MkdirAll(docs, 0o755)
	os.WriteFile(filepath.Join(docs, "plan.txt"), []byte("Examplecorp plan"), 0o644)
	a := New(Options{Home: home, ConfigDir: cfg})
	defer a.Close()
	creds := NewCredentials(false)
	h := GuardWith(creds, 4321, a)
	do := func(method, url, tok string, hdr map[string]string, body string) (int, map[string]any) {
		req := httptest.NewRequest(method, url, strings.NewReader(body))
		req.Host = "127.0.0.1:4321"
		req.Header.Set("X-Strom-Token", tok)
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var out map[string]any
		json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	list := "/api/list?path=" + docs
	// the page sees the folder
	if code, _ := do("GET", list, creds.UI, nil, ""); code != 200 {
		t.Fatalf("ui on /api/list: %d", code)
	}
	// the clientToken sees it only through the agent filter (a fresh install shares nothing),
	// whatever the X-Strom-Client header says
	for _, hdr := range []map[string]string{nil, {MCPClientHeader: "cli"}, {MCPClientHeader: MCPClientValue}} {
		code, out := do("GET", list, creds.Client, hdr, "")
		if code != http.StatusForbidden || out["mcpHidden"] != true {
			t.Errorf("client %v on /api/list: %d %v, want the agent filter's 403", hdr, code, out)
		}
	}
	// the CLI's own routes: plain, no agent filter (a path that does not exist is refused by the handler)
	if code, out := do("GET", "/api/ping", creds.Client, nil, ""); code != 200 {
		t.Errorf("client on /api/ping: %d %v", code, out)
	}
	code, out := do("POST", "/api/remote", creds.Client, nil, `{"cmd":"open","path":"`+filepath.Join(home, "missing")+`"}`)
	if code == http.StatusForbidden || out["mcpHidden"] == true {
		t.Errorf("client on /api/remote went through the agent filter: %d %v", code, out)
	}
	// everything else: 403 scope
	code, out = do("POST", "/api/mkdir", creds.Client, nil, `{"path":"`+docs+`","name":"x"}`)
	if code != http.StatusForbidden || out["code"] != "scope" {
		t.Errorf("client on /api/mkdir: %d %v", code, out)
	}
	if _, err := os.Stat(filepath.Join(docs, "x")); err == nil {
		t.Error("the clientToken created a folder")
	}
}

func TestQueryTokenOnlyForPageAndShell(t *testing.T) {
	creds := NewCredentials(true)
	shellTok := NewSecret()
	if err := creds.ApplyHandshake([]byte(`{"v":1,"shellToken":"` + shellTok + `"}`)); err != nil {
		t.Fatal(err)
	}
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	h := GuardWith(creds, 4321, ok)
	for _, c := range []struct {
		path, tok string
		want      int
	}{
		{RawPath, creds.UI, 200}, {ThumbPath, creds.UI, 200}, {EventsPath, creds.UI, 200}, {EventsPath, shellTok, 200},
		{RawPath, creds.Client, 403}, {EventsPath, creds.Client, 403}, {"/api/list", creds.UI, 403},
	} {
		req := httptest.NewRequest("GET", c.path+"?t="+c.tok, nil)
		req.Host = "127.0.0.1:4321"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s ?t=: %d, want %d", c.path, rec.Code, c.want)
		}
	}
}

func TestLaunchKeys(t *testing.T) {
	c := NewCredentials(false)
	k := c.LaunchKey()
	if len(k) != 64 || k != c.LaunchKey() || k == c.UI || k == c.Client || c.UI == c.Client {
		t.Fatal("launch key and tokens must be distinct 64-digit secrets")
	}
	for i := 0; i < 3; i++ {
		if !c.CheckLaunchKey(k, true) {
			t.Fatal("the printed launch key must stay valid")
		}
	}
	for _, bad := range []string{"", "abc", strings.Repeat("0", 64), c.UI, c.Client} {
		if c.CheckLaunchKey(bad, true) {
			t.Errorf("%q accepted as launch key", bad)
		}
	}
	once := c.MintLaunchKey()
	if !c.CheckLaunchKey(once, false) || !c.CheckLaunchKey(once, true) || c.CheckLaunchKey(once, true) {
		t.Fatal("a single-use key works for exactly one page load")
	}
	old := c.MintLaunchKey()
	c.mu.Lock()
	c.once[old] = time.Now().Add(-time.Second)
	c.mu.Unlock()
	if c.CheckLaunchKey(old, true) {
		t.Fatal("an expired single-use key was accepted")
	}
}

func TestShellHandshakeRules(t *testing.T) {
	tok, key := NewSecret(), NewSecret()
	line := func(v int, tk, lk string) []byte {
		b, _ := json.Marshal(Handshake{V: v, ShellToken: tk, LaunchKey: lk})
		return b
	}
	if err := NewCredentials(false).ApplyHandshake(line(1, tok, key)); err == nil {
		t.Error("handshake accepted without --shell")
	}
	c := NewCredentials(true)
	for _, bad := range [][]byte{[]byte("hello"), []byte("{}"), line(2, tok, key), line(1, "short", key), line(1, tok, "short"),
		line(1, strings.Repeat("x", 300), key), line(1, `bad"chars/here/0123456789abcdef0123`, key), line(1, c.UI, key), line(1, c.Client, key)} {
		if err := c.ApplyHandshake(bad); err == nil {
			t.Errorf("handshake %s accepted", bad)
		}
	}
	if c.HasShellToken() {
		t.Fatal("a rejected handshake set the shell token")
	}
	if !c.Allows(CredUI, RouteShell) {
		t.Error("without a handshake today's shell must keep the native bridge with the page token")
	}
	if err := c.ApplyHandshake(line(1, tok, key)); err != nil {
		t.Fatal(err)
	}
	if err := c.ApplyHandshake(line(1, NewSecret(), "")); err == nil {
		t.Error("a second handshake replaced the shell token")
	}
	if c.Allows(CredUI, RouteShell) || !c.Allows(CredShell, RouteShell) {
		t.Error("after the handshake only the shell token reaches the native bridge")
	}
	if c.identify(tok, true, true, true) != CredShell || !c.CheckLaunchKey(key, true) || !c.CheckLaunchKey(c.LaunchKey(), true) {
		t.Error("the shell's token and launch key must work, and the printed key too")
	}
}
