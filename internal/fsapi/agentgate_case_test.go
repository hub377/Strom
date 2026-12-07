package fsapi

import (
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The agent gate decides by file identity (AD-5). On a volume that ignores
// case or Unicode normalisation (APFS by default) "Documents/off" opens the
// same folder as "Documents/Off": another spelling of an Off or Local folder,
// or of the context pack folder, must not inherit the level of the shared
// folder around it.
func TestMCPGateOtherSpellingOfAFolder(t *testing.T) {
	f := newMCPFixture(t)
	if err := os.MkdirAll(f.p("Documents/Packs/p1/files"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.p("Documents/Packs/p1/files/copy.txt"), []byte("pack copy"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.cfg, "mind", "roots.json"), []byte(`{"packDir":"`+f.p("Documents/Packs")+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, d := range [][2]string{{"Off", "off"}, {"Local", "local"}, {"Packs", "packs"}} {
		if !secondSpelling(t, f.p("Documents/"+d[0]), f.p("Documents/"+d[1])) {
			t.Skip("this volume tells case apart and a bind mount needs root on Linux: no second spelling of a folder here")
		}
	}

	// the check every route uses
	req := httptest.NewRequest("GET", "/api/list", nil)
	req.Header.Set(MCPClientHeader, MCPClientValue)
	vis := f.api.MCPVisibleFunc(req)
	for _, rel := range []string{
		"Documents/off", "Documents/off/secret.txt",
		"Documents/local/notes.txt", "Documents/packs/p1/files/copy.txt",
	} {
		if vis(f.p(rel)) {
			t.Errorf("visible(%s) = true: another spelling got around the level", rel)
		}
	}
	if !vis(f.p("Documents/proj/contract.txt")) {
		t.Fatal("the shared folder itself must stay visible")
	}

	// the routes behind the MCP tools
	for _, c := range []struct{ route, rel, q string }{
		{"/api/list", "Documents/off", ""},
		{"/api/text", "Documents/off/secret.txt", ""},
		{"/api/info", "Documents/off/secret.txt", ""},
		{"/api/search", "Documents/off", "secret"},
		{"/api/mcp/recent", "Documents/off", ""},
		{"/api/text", "Documents/local/notes.txt", ""},
		{"/api/text", "Documents/packs/p1/files/copy.txt", ""},
	} {
		q := url.Values{"path": {f.p(c.rel)}}
		if c.q != "" {
			q.Set("q", c.q)
		}
		if code := f.do(true, "GET", c.route, q, nil, nil); code != 403 {
			t.Errorf("%s %s: %d, want 403", c.route, c.rel, code)
		}
	}

	// listing the shared folder drops the other names of hidden folders
	var list struct {
		Entries []struct{ Name, Path string }
	}
	if code := f.do(true, "GET", "/api/list", url.Values{"path": {f.p("Documents")}}, nil, &list); code != 200 {
		t.Fatalf("list of the shared folder: %d", code)
	}
	for _, e := range list.Entries {
		switch strings.ToLower(e.Name) {
		case "off", "local", "packs":
			t.Errorf("listing shows %s (%s)", e.Name, e.Path)
		}
	}
}

// secondSpelling makes alt open the same folder as dir, as a volume that
// ignores case does: true when the volume already does it, or (Linux, root)
// through a bind mount removed when the test ends.
func secondSpelling(t *testing.T, dir, alt string) bool {
	t.Helper()
	if a, err := os.Stat(alt); err == nil {
		d, err := os.Stat(dir)
		return err == nil && os.SameFile(a, d)
	}
	return bindMount(t, dir, alt)
}
