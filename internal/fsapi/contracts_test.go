package fsapi

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"strom/internal/ai"
)

// capabilityKeys are the keys /api/system "capabilities" always has
// (DESIGN.md "/api/system").
var capabilityKeys = []string{"models", "mcp", "experimental", "pilot", "trashRestore", "thumbnails",
	"quickLookThumbnails", "quickLook", "spotlight", "tags", "finderFavorites", "quit"}

func systemOf(t *testing.T, f *bxFix) map[string]any {
	t.Helper()
	var sys map[string]any
	if code := f.do("GET", "/api/system", nil, &sys); code != 200 {
		t.Fatalf("system %d", code)
	}
	return sys
}

func TestSystemAPIVersionAndCapabilities(t *testing.T) {
	f := bxNew(t)
	sys := systemOf(t, f)
	if v, ok := sys["apiVersion"].(float64); !ok || int(v) != APIVersion || APIVersion != 1 {
		t.Errorf("apiVersion %v", sys["apiVersion"])
	}
	// the fields of earlier versions stay (the UI, the smoke scripts and older clients read them)
	for _, k := range []string{"version", "experimental", "models", "build", "licenses", "os", "locale", "region", "fullDiskAccess", "automationFinder", "paths"} {
		if _, ok := sys[k]; !ok {
			t.Errorf("/api/system lost %q", k)
		}
	}
	caps, ok := sys["capabilities"].(map[string]any)
	if !ok {
		t.Fatalf("capabilities %T %v", sys["capabilities"], sys["capabilities"])
	}
	if len(caps) != len(capabilityKeys) {
		t.Errorf("capabilities has %d keys, want %d (add new ones to capabilityKeys and DESIGN.md): %v", len(caps), len(capabilityKeys), caps)
	}
	for _, k := range capabilityKeys {
		if _, ok := caps[k].(bool); !ok {
			t.Errorf("capability %q is %v, want a bool", k, caps[k])
		}
	}
	if caps["models"] != sys["models"] || caps["experimental"] != sys["experimental"] || caps["mcp"] != sys["models"] || caps["pilot"] != sys["experimental"] {
		t.Errorf("capabilities disagree with the old fields: %v / models %v experimental %v", caps, sys["models"], sys["experimental"])
	}
	// --test mode: no Quick Look, no Spotlight (unless the test hook names a fake mdfind), Finder integration on
	if caps["quickLook"] != false || caps["quickLookThumbnails"] != false || caps["finderFavorites"] != true || caps["trashRestore"] != true {
		t.Errorf("test-mode capabilities %v", caps)
	}
	if os.Getenv("STROM_MDFIND") == "" && caps["spotlight"] != false {
		t.Errorf("spotlight without mdfind: %v", caps["spotlight"])
	}
	if caps["quit"] != false {
		t.Errorf("quit without a handler: %v", caps["quit"])
	}
	f.api.SetQuitHandler(func() {})
	if c := systemOf(t, f)["capabilities"].(map[string]any); c["quit"] != true {
		t.Errorf("quit with a handler: %v", c["quit"])
	}

	// a normal build: no models, no agents
	ai.ModelsAllowed = func() bool { return false }
	t.Cleanup(func() { ai.ModelsAllowed = func() bool { return true } })
	if c := systemOf(t, f)["capabilities"].(map[string]any); c["models"] != false || c["mcp"] != false {
		t.Errorf("normal build capabilities %v", c)
	}
}

type codeResp struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

func doErr(t *testing.T, h http.Handler, req *http.Request) (int, codeResp) {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	var e codeResp
	if err := json.Unmarshal(w.Body.Bytes(), &e); err != nil {
		t.Fatalf("%s %s: %v %q", req.Method, req.URL, err, w.Body)
	}
	return w.Code, e
}

func TestErrorCodes(t *testing.T) {
	f := bxNew(t)
	f.write("Documents/a.txt", "a")
	f.write("Documents/Taken.txt", "b")
	docs := filepath.Join(f.root, "Documents")
	zip := makeZip(t, filepath.Join(docs, "x.zip"), []arcEnt{{name: "sub/", body: ""}, {name: "sub/a.txt", body: "a"}})
	cases := []struct {
		method, path string
		body         any
		status       int
		code         string
	}{
		{"GET", "/api/list?path=" + filepath.Join(docs, "missing"), nil, 404, CodeNotFound},
		{"GET", "/api/list?path=relative/path", nil, 400, CodeInvalid},
		{"POST", "/api/rename", map[string]string{"path": filepath.Join(docs, "a.txt"), "newName": "Taken.txt"}, 409, CodeExists},
		{"POST", "/api/mkdir", map[string]string{"path": zip + "!/sub", "name": "n"}, 400, CodeReadOnly},
		{"POST", "/api/mkdir", map[string]string{"path": docs, "name": "a/b"}, 400, CodeInvalid},
		{"GET", "/api/nope", nil, 404, CodeNotFound},
		{"PUT", "/api/list", nil, 405, CodeMethod},
		{"POST", "/api/actions/run", map[string]string{"id": "script:nope"}, 404, CodeNotFound},
	}
	for _, c := range cases {
		var e codeResp
		if code := f.do(c.method, c.path, c.body, &e); code != c.status || e.Code != c.code || e.Error == "" {
			t.Errorf("%s %s: %d %+v, want %d code %q", c.method, c.path, code, e, c.status, c.code)
		}
	}

	// agents: a route that is not theirs, and a path they may not see
	req := httptest.NewRequest("GET", "/api/system", nil)
	req.Header.Set(MCPClientHeader, MCPClientValue)
	if code, e := doErr(t, f.api, req); code != 403 || e.Code != CodeScope {
		t.Errorf("agent on a closed route: %d %+v", code, e)
	}
	w := httptest.NewRecorder()
	MCPDeny(w, "/x")
	var e codeResp
	json.Unmarshal(w.Body.Bytes(), &e)
	if w.Code != 403 || e.Code != CodeOutsideScope {
		t.Errorf("hidden path: %d %+v", w.Code, e)
	}

	// the guard: token, host
	g := Guard("secret", 4242, f.api)
	req = httptest.NewRequest("GET", "http://127.0.0.1:4242/api/system", nil)
	req.Header.Set("X-Strom-Token", "wrong")
	if code, e := doErr(t, g, req); code != 403 || e.Code != CodeAuth || e.Error != "invalid token" {
		t.Errorf("wrong token: %d %+v", code, e)
	}
	req = httptest.NewRequest("GET", "http://evil.example:4242/api/system", nil)
	req.Header.Set("X-Strom-Token", "secret")
	if code, e := doErr(t, g, req); code != 403 || e.Code != CodeAuth {
		t.Errorf("foreign host: %d %+v", code, e)
	}

	// a normal build: the model and agent routes are not in it
	ai.ModelsAllowed = func() bool { return false }
	t.Cleanup(func() { ai.ModelsAllowed = func() bool { return true } })
	if code, e := doErr(t, f.api, httptest.NewRequest("GET", "/api/mind/chats", nil)); code != 404 || e.Code != CodeNotInBuild {
		t.Errorf("model route in a normal build: %d %+v", code, e)
	}
	req = httptest.NewRequest("GET", "/api/list?path="+docs, nil)
	req.Header.Set(MCPClientHeader, MCPClientValue)
	if code, e := doErr(t, f.api, req); code != 403 || e.Code != CodeNotInBuild {
		t.Errorf("agent in a normal build: %d %+v", code, e)
	}
}

func TestErrCodeOfErrors(t *testing.T) {
	for _, c := range []struct {
		err  error
		code string
	}{
		{&fs.PathError{Op: "open", Path: "/x", Err: fs.ErrNotExist}, CodeNotFound},
		{&fs.PathError{Op: "mkdir", Path: "/x", Err: fs.ErrExist}, CodeExists},
		{&fs.PathError{Op: "open", Path: "/x", Err: syscall.EACCES}, CodePermission},
		{&fs.PathError{Op: "rename", Path: "/x", Err: syscall.EROFS}, CodeReadOnly},
		// rename onto a folder that is not empty: the message says "already exists" (ENOTEMPTY is fs.ErrExist)
		{&fs.PathError{Op: "rename", Path: "/x", Err: syscall.ENOTEMPTY}, CodeExists},
		{&fs.PathError{Op: "rename", Path: "/x", Err: syscall.EBUSY}, CodeConflict},
		{&fs.PathError{Op: "write", Path: "/x", Err: syscall.ENOSPC}, CodeNoSpace},
		{&fs.PathError{Op: "open", Path: "/x", Err: syscall.ENAMETOOLONG}, CodeInvalid},
		{&fs.PathError{Op: "stat", Path: "/file/x", Err: syscall.ENOTDIR}, CodeNotFound},
		{&fs.PathError{Op: "stat", Path: "/loop/x", Err: syscall.ELOOP}, CodeInvalid},
		{errReadOnly(), CodeReadOnly},
		{errCloudOnly, CodeNotLocal},
		{errVolumeStalled, CodeTimeout},
		{errSysUnsupported, CodeUnsupported},
		{badRequest("x"), CodeInvalid},
		{conflict("x"), CodeConflict},
		{&httpError{http.StatusServiceUnavailable, "Search cancelled"}, CodeUnavailable},
		{os.ErrClosed, CodeInternal},
	} {
		if got := errCode(c.err); got != c.code {
			t.Errorf("errCode(%v) = %q, want %q", c.err, got, c.code)
		}
	}
	// the status and message of a coded error are those of the error it wraps
	if err := errReadOnly(); statusOf(err) != http.StatusBadRequest || errMessage(err) != ReadOnlyMsg {
		t.Errorf("read-only: %d %q", statusOf(err), errMessage(err))
	}
	// a permission error keeps its Full Disk Access link
	w := httptest.NewRecorder()
	fail(w, &fs.PathError{Op: "open", Path: "/x", Err: fs.ErrPermission})
	var body map[string]string
	json.Unmarshal(w.Body.Bytes(), &body)
	if w.Code != 403 || body["code"] != CodePermission || body["settingsUrl"] != FullDiskAccessURL {
		t.Errorf("permission: %d %v", w.Code, body)
	}
	// an error body of its own gets the status's code unless it has one
	w = httptest.NewRecorder()
	writeJSON(w, http.StatusConflict, map[string]any{"error": "x", "needsConfirm": true})
	json.Unmarshal(w.Body.Bytes(), &body)
	if body["code"] != CodeConflict {
		t.Errorf("own error body: %v", body)
	}
}

// Routes with no caller (PLAN §3): removed, or internal and test-mode only;
// agents reach none of them.
func TestRoutesWithNoCaller(t *testing.T) {
	f := bxNew(t)
	f.write("Documents/a.txt", "a")
	for _, c := range []struct{ method, path string }{
		{"POST", "/api/finder/prefs"}, {"POST", "/api/mind/recluster"}, {"GET", "/api/mind/digest"}, {"GET", "/api/mind/packs"},
	} {
		var e codeResp
		if code := f.do(c.method, c.path, map[string]any{}, &e); code != 404 || e.Code == "" {
			t.Errorf("%s %s: %d %+v, want 404 (removed)", c.method, c.path, code, e)
		}
	}
	// proposals/run: internal, only in --test mode (the smoke scripts use it)
	if code := f.do("POST", "/api/mind/proposals/run", map[string]any{}, nil); code != 200 {
		t.Errorf("proposals/run in test mode: %d", code)
	}
	for _, c := range []struct{ method, path string }{
		{"POST", "/api/finder/prefs"}, {"POST", "/api/mind/recluster"}, {"GET", "/api/mind/digest"}, {"GET", "/api/mind/packs"},
		{"POST", "/api/mind/proposals/run"},
	} {
		req := httptest.NewRequest(c.method, c.path, nil)
		req.Header.Set(MCPClientHeader, MCPClientValue)
		if code, e := doErr(t, f.api, req); code != 403 || e.Code != CodeScope {
			t.Errorf("agent %s %s: %d %+v", c.method, c.path, code, e)
		}
		if _, ok := mcpRouteFor(c.path); ok {
			t.Errorf("%s is on the agent allow-list", c.path)
		}
	}
	// outside --test mode proposals/run is unknown (and Strom Mind is not even started for it)
	api := New(Options{Platform: &nonTestPlatform{}, Home: f.root, ConfigDir: t.TempDir()})
	if code, e := doErr(t, api, httptest.NewRequest("POST", "/api/mind/proposals/run", nil)); code != 404 || e.Code != CodeNotFound {
		t.Errorf("proposals/run outside test mode: %d %+v", code, e)
	}
	if _, ok := api.lookupState("mind"); ok {
		t.Error("proposals/run started Strom Mind outside test mode")
	}
}

// nonTestPlatform is a platform that is not platform.Test (so actTestMode is
// false) and does nothing.
type nonTestPlatform struct{}

func (nonTestPlatform) Open(string) error            { return nil }
func (nonTestPlatform) Reveal(string) error          { return nil }
func (nonTestPlatform) Terminal(string) error        { return nil }
func (nonTestPlatform) Trash(string) (string, error) { return "", nil }
