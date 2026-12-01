package fsapi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMCPScopeForUI(t *testing.T) {
	f := newMCPFixture(t)
	var sc struct {
		Roots []struct {
			Path, Level string
		} `json:"roots"`
		AllRoots []struct {
			Path, Level string
			Visible     bool
		} `json:"allRoots"`
		HiddenRoots int  `json:"hiddenRoots"`
		AllowLocal  bool `json:"allowLocalOnlyForMCP"`
	}
	// Without the MCP header (the Settings UI): visible roots + all roots.
	if c := f.do(false, "GET", "/api/mcp/scope", nil, nil, &sc); c != 200 {
		t.Fatalf("scope: %d", c)
	}
	if len(sc.Roots) != 1 || sc.Roots[0].Path != f.p("Documents") || sc.Roots[0].Level != "cloud" {
		t.Fatalf("roots = %+v", sc.Roots)
	}
	if len(sc.AllRoots) != 3 || sc.HiddenRoots != 2 || sc.AllowLocal {
		t.Fatalf("allRoots = %+v hidden %d", sc.AllRoots, sc.HiddenRoots)
	}
	for _, r := range sc.AllRoots {
		if r.Visible != (r.Path == f.p("Documents")) || r.Level == "" {
			t.Errorf("root %+v", r)
		}
	}
	// allow local → Desktop (local) becomes visible; an off root never.
	f.writePrivacy(map[string]string{f.p("Documents"): PrivacyCloud, f.p("Downloads"): PrivacyOff}, true)
	sc.AllRoots = nil
	f.do(false, "GET", "/api/mcp/scope", nil, nil, &sc)
	if len(sc.Roots) != 2 || !sc.AllowLocal || sc.HiddenRoots != 1 {
		t.Fatalf("with allowLocal: %+v", sc)
	}
	// MCP requests do not get allRoots.
	sc.AllRoots = nil
	f.do(true, "GET", "/api/mcp/scope", nil, nil, &sc)
	if sc.AllRoots != nil {
		t.Fatal("allRoots must not be sent to MCP clients")
	}
}

func claudeFixture(t *testing.T) (*mcpFixture, string) {
	f := newMCPFixture(t)
	old := mcpExecutable
	mcpExecutable = func() (string, error) { return "/Applications/Strom.app/Contents/MacOS/strom-server", nil }
	t.Cleanup(func() { mcpExecutable = old })
	return f, f.api.claudeDesktopConfigPath()
}

type claudeResp struct {
	Path, Before, After, Diff, Backup, Error string
	Unchanged, Exists, OK                    bool
}

func TestClaudeDesktopCreate(t *testing.T) {
	f, path := claudeFixture(t)
	if !strings.HasPrefix(path, f.home) {
		t.Fatalf("config path %s must be under the test home", path)
	}
	var r claudeResp
	if c := f.do(false, "POST", "/api/mcp/claude-desktop", nil, map[string]any{"dryRun": true}, &r); c != 200 || r.Exists || r.Unchanged || r.Path != path {
		t.Fatalf("dry run: %d %+v", c, r)
	}
	if !strings.Contains(r.Diff, `+     "strom": {`) || !strings.Contains(r.After, `"--mcp"`) {
		t.Fatalf("diff = %s", r.Diff)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("dry run must not write")
	}
	if c := f.do(false, "POST", "/api/mcp/claude-desktop", nil, map[string]any{"apply": true}, &r); c != 200 || !r.OK || r.Backup != "" {
		t.Fatalf("apply: %d %+v", c, r)
	}
	var cfg struct {
		MCPServers map[string]struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"mcpServers"`
	}
	b, _ := os.ReadFile(path)
	if err := json.Unmarshal(b, &cfg); err != nil || cfg.MCPServers["strom"].Command != "/Applications/Strom.app/Contents/MacOS/strom-server" || cfg.MCPServers["strom"].Args[0] != "--mcp" {
		t.Fatalf("written %s (%v)", b, err)
	}
	// Second time: unchanged, nothing written.
	if c := f.do(false, "POST", "/api/mcp/claude-desktop", nil, map[string]any{"dryRun": true}, &r); c != 200 || !r.Unchanged {
		t.Fatalf("second dry run %+v", r)
	}
	f.do(false, "POST", "/api/mcp/claude-desktop", nil, map[string]any{"apply": true}, &r)
	if !r.Unchanged || r.Backup != "" {
		t.Fatalf("second apply %+v", r)
	}
	if c := f.do(false, "POST", "/api/mcp/claude-desktop", nil, map[string]any{}, nil); c != 400 {
		t.Fatalf("no mode: %d", c)
	}
}

func TestClaudeDesktopMergePreserves(t *testing.T) {
	f, path := claudeFixture(t)
	os.MkdirAll(filepath.Dir(path), 0o700)
	orig := "{\n    \"globalShortcut\": \"Cmd+Shift+Space\",\n    \"mcpServers\": {\n        \"files\": {\"command\": \"npx\", \"args\": [\"-y\", \"fs\"]}\n    },\n    \"zeta\": [1, 2]\n}\n"
	os.WriteFile(path, []byte(orig), 0o644)
	var r claudeResp
	if c := f.do(false, "POST", "/api/mcp/claude-desktop", nil, map[string]any{"apply": true}, &r); c != 200 || r.Backup == "" {
		t.Fatalf("apply: %d %+v", c, r)
	}
	if b, _ := os.ReadFile(r.Backup); string(b) != orig {
		t.Fatalf("backup = %q", b)
	}
	b, _ := os.ReadFile(path)
	got := string(b)
	for _, keep := range []string{`"globalShortcut": "Cmd+Shift+Space",`, `"files": {"command": "npx", "args": ["-y", "fs"]}`, `"zeta": [1, 2]`} {
		if !strings.Contains(got, keep) {
			t.Errorf("lost %s in\n%s", keep, got)
		}
	}
	if strings.Index(got, "globalShortcut") > strings.Index(got, "zeta") {
		t.Error("key order changed")
	}
	if !strings.Contains(got, "\n        \"strom\": {\n            \"command\"") {
		t.Errorf("indentation not kept:\n%s", got)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o644 {
		t.Errorf("mode = %v", fi.Mode())
	}
	// An existing strom entry with another command is replaced in place.
	os.WriteFile(path, []byte(`{"mcpServers": {"strom": {"command": "/old/strom", "args": []}, "x": {}}, "a": 1}`), 0o600)
	f.do(false, "POST", "/api/mcp/claude-desktop", nil, map[string]any{"apply": true}, &r)
	b, _ = os.ReadFile(path)
	var v struct {
		MCPServers map[string]map[string]any `json:"mcpServers"`
	}
	if json.Unmarshal(b, &v) != nil || v.MCPServers["strom"]["command"] != "/Applications/Strom.app/Contents/MacOS/strom-server" || v.MCPServers["x"] == nil || !strings.HasSuffix(strings.TrimSpace(string(b)), `"x": {}}, "a": 1}`) {
		t.Fatalf("replaced = %s", b)
	}
	// No mcpServers yet; empty object.
	for _, in := range []string{`{"a": true}`, `{}`, "  \n"} {
		out, unchanged, err := mergeClaudeConfig([]byte(in), "/x/strom-server")
		var m map[string]any
		if err != nil || unchanged || json.Unmarshal(out, &m) != nil || m["mcpServers"] == nil {
			t.Errorf("merge %q = %s %v", in, out, err)
		}
	}
}

func TestClaudeDesktopInvalid(t *testing.T) {
	f, path := claudeFixture(t)
	os.MkdirAll(filepath.Dir(path), 0o700)
	for _, bad := range []string{`{"mcpServers": `, `[1,2]`, `{"mcpServers": []}`, `// comment
{}`} {
		os.WriteFile(path, []byte(bad), 0o600)
		var r claudeResp
		for _, mode := range []string{"dryRun", "apply"} {
			if c := f.do(false, "POST", "/api/mcp/claude-desktop", nil, map[string]any{mode: true}, &r); c != 409 || !strings.Contains(r.Error, "did not change it") {
				t.Errorf("%q %s: %d %q", bad, mode, c, r.Error)
			}
		}
		if b, _ := os.ReadFile(path); string(b) != bad {
			t.Errorf("invalid file was changed: %q", b)
		}
	}
	matches, _ := filepath.Glob(path + ".backup-*")
	if len(matches) != 0 {
		t.Errorf("no backup for refused writes: %v", matches)
	}
	// Agents can't call it.
	if c := f.do(true, "POST", "/api/mcp/claude-desktop", nil, map[string]any{"apply": true}, nil); c != 403 {
		t.Fatalf("MCP client: %d", c)
	}
}

func TestLineDiff(t *testing.T) {
	if d := lineDiff("a\nb\nc\n", "a\nx\nc\n"); d != "  a\n- b\n+ x\n  c\n" {
		t.Fatalf("diff = %q", d)
	}
	if d := lineDiff("", "a\n"); d != "+ a\n" {
		t.Fatalf("diff = %q", d)
	}
	if detectIndent([]byte("{\n\t\"a\": 1\n}")) != "\t" || detectIndent([]byte(`{"a":1}`)) != "  " {
		t.Fatal("indent")
	}
}
