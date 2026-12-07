package fsapi

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"strom/internal/mind"
	"strom/internal/platform"
)

func homeFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
		if err == nil && fi.Mode().IsRegular() {
			b, _ := os.ReadFile(p)
			out[p] = string(b)
		}
		return nil
	})
	return out
}

func checkSameFiles(t *testing.T, when string, before, after map[string]string) {
	t.Helper()
	if len(before) != len(after) {
		t.Errorf("%s: %d user files, want %d", when, len(after), len(before))
	}
	for p, c := range before {
		if after[p] != c {
			t.Errorf("%s: user file %s changed or gone", when, p)
		}
	}
}

func TestMindForgetFolderRoute(t *testing.T) {
	f := newMindFix(t)
	f.drainPassages()
	work := filepath.Join(f.root, "Documents", "Work")
	kick := filepath.Join(work, "PYCH-12 Kickoff.txt")
	contract := filepath.Join(f.root, "Downloads", "PYCH-12 Contract.pdf")
	// what the tree learned: opens in Work and in Downloads, a pair across both
	learned := map[string]any{
		"uses":  map[string]int{kick: 3, contract: 1},
		"fav":   map[string]bool{kick: true},
		"times": map[string][]int64{kick: {time.Now().UnixMilli()}},
		"links": map[string]int{contract + "\n" + kick: 2},
		"slots": map[string]any{"folder": map[string]any{"Work": map[string]any{"i": 1, "tb": 0.5, "main": 0}}},
	}
	b, _ := json.Marshal(learned)
	os.MkdirAll(filepath.Dir(f.api.treeLearnedPath()), 0o700)
	os.WriteFile(f.api.treeLearnedPath(), b, 0o600)
	var node map[string]any
	if code := f.do("GET", "/api/mind/node?path="+url.QueryEscape(kick), nil, &node); code != 200 {
		t.Fatalf("setup: node %d", code)
	}
	files := homeFiles(t, f.root)

	// agents may not
	if code := f.mcp("POST", "/api/mind/forget", map[string]any{"path": work}, nil); code != 403 {
		t.Errorf("agent forget = %d, want 403", code)
	}
	if code := f.do("POST", "/api/mind/forget", map[string]any{"path": "Documents"}, nil); code != 400 {
		t.Errorf("relative path = %d, want 400", code)
	}
	var res struct {
		OK        bool          `json:"ok"`
		Files     int           `json:"files"`
		Unwatched []string      `json:"unwatched"`
		Excluded  bool          `json:"excluded"`
		Settings  mind.Settings `json:"settings"`
		Error     string        `json:"error"`
	}
	if code := f.do("POST", "/api/mind/forget", map[string]any{"path": "~/Documents/Work"}, &res); code != 200 || !res.OK {
		t.Fatalf("forget = %d %s", code, res.Error)
	}
	if res.Files != 6 || !res.Excluded || len(res.Unwatched) != 0 || !strings.Contains(strings.Join(res.Settings.Ignores, ","), work+"/**") {
		t.Errorf("forget result %+v", res)
	}
	if code := f.do("GET", "/api/mind/node?path="+url.QueryEscape(kick), nil, nil); code != 404 {
		t.Errorf("node of a forgotten file = %d, want 404", code)
	}
	if code := f.do("GET", "/api/mind/node?path="+url.QueryEscape(contract), nil, nil); code != 200 {
		t.Errorf("node of a file elsewhere = %d, want 200", code)
	}
	var ents struct {
		Entities []mind.EntityInfo `json:"entities"`
	}
	f.do("GET", "/api/mind/entities?q=pych", nil, &ents)
	if len(ents.Entities) != 1 || ents.Entities[0].Count != 1 {
		t.Errorf("entity after forget: %+v (only the contract should be left)", ents.Entities)
	}
	tl, _ := os.ReadFile(f.api.treeLearnedPath())
	if strings.Contains(string(tl), "Work/") || !strings.Contains(string(tl), "Contract.pdf") || !strings.Contains(string(tl), `"Work"`) {
		t.Errorf("tree-learned.json after forget: %s", tl)
	}
	checkSameFiles(t, "after forget", files, homeFiles(t, f.root))
}

func TestMindDeleteAllRoute(t *testing.T) {
	f := newMindFix(t)
	f.drainPassages()
	os.WriteFile(f.api.treeLearnedPath(), []byte(`{"uses":{"`+filepath.Join(f.root, "Downloads", "PYCH-12 Contract.pdf")+`":1}}`), 0o600)
	dir := f.api.mindDir()
	os.WriteFile(filepath.Join(dir, "privacy.json"), []byte(`{"folders":{}}`), 0o600)
	if code := f.do("POST", "/api/mind/forget", map[string]any{"path": filepath.Join(f.root, "Documents", "Work")}, nil); code != 200 {
		t.Fatalf("forget %d", code)
	}
	old := f.api.Mind()
	files := homeFiles(t, f.root)

	if code := f.mcp("POST", "/api/mind/delete-all", map[string]any{"confirm": true}, nil); code != 403 {
		t.Errorf("agent delete-all = %d, want 403", code)
	}
	if code := f.do("POST", "/api/mind/delete-all", map[string]any{}, nil); code != 400 {
		t.Errorf("delete-all without confirm = %d, want 400", code)
	}
	var res struct {
		OK       bool          `json:"ok"`
		Settings mind.Settings `json:"settings"`
		Error    string        `json:"error"`
	}
	if code := f.do("POST", "/api/mind/delete-all", map[string]any{"confirm": true}, &res); code != 200 || !res.OK {
		t.Fatalf("delete-all = %d %s", code, res.Error)
	}
	nu := f.api.Mind()
	if nu == nil || nu == old {
		t.Fatal("Strom Mind did not start again")
	}
	if _, err := os.Stat(f.api.treeLearnedPath()); !os.IsNotExist(err) {
		t.Errorf("tree-learned.json remains: %v", err)
	}
	for _, ig := range res.Settings.Ignores {
		if strings.Contains(ig, "Work") {
			t.Errorf("the folder choice was not reset: %v", res.Settings.Ignores)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "privacy.json")); string(b) != `{"folders":{}}` {
		t.Errorf("privacy levels changed: %s", b)
	}
	checkSameFiles(t, "after delete-all", files, homeFiles(t, f.root))
	// the new Mind works (here, outside the app, the default folders count as chosen and are read again)
	var st mind.Status
	if code := f.do("GET", "/api/mind/status", nil, &st); code != 200 || len(st.Roots) != 3 {
		t.Errorf("status after delete-all = %d %+v", code, st)
	}
}

// In the app (folders are picked) Strom Mind reads nothing after "Delete
// Strom Mind data" until the owner chooses again, and its folder is empty.
func TestMindDeleteAllInTheApp(t *testing.T) {
	root, cfg := t.TempDir(), t.TempDir()
	p := platform.NewTest(nil)
	p.Dir = t.TempDir()
	api := New(Options{Platform: p, Home: root, ConfigDir: cfg, PickFolders: true})
	t.Cleanup(func() { api.Close() })
	f := &bxFix{t: t, root: root, cfg: cfg, api: api}
	f.write("Documents/Examplecorp/Plan.txt", "examplecorp plan of person a")
	if code := f.do("POST", "/api/mind/roots", map[string]any{"roots": []string{"~/Documents"}}, nil); code != 200 {
		t.Fatalf("choose %d", code)
	}
	m := api.Mind()
	m.SetModels(mind.Lexical{})
	m.Scan()
	m.ProcessAll()
	if m.Status().Files == 0 {
		t.Fatal("setup: nothing indexed")
	}
	m.Save()
	files := homeFiles(t, root)
	if code := f.do("POST", "/api/mind/delete-all", map[string]any{"confirm": true}, nil); code != 200 {
		t.Fatalf("delete-all %d", code)
	}
	var rd struct {
		Settings mind.Settings `json:"settings"`
	}
	f.do("GET", "/api/mind/roots", nil, &rd)
	if len(rd.Settings.Roots) != 0 || rd.Settings.Chosen {
		t.Errorf("folder choice after delete-all: %+v", rd.Settings)
	}
	m2 := api.Mind()
	m2.Scan()
	if st := m2.Status(); st.Files != 0 || st.Entities != 0 {
		t.Errorf("Strom Mind knows files after delete-all: %+v", st)
	}
	des, _ := os.ReadDir(api.mindDir())
	var left []string
	for _, de := range des {
		left = append(left, de.Name())
	}
	sort.Strings(left)
	for _, n := range left {
		switch n {
		case "roots.json", "privacy.json", "ai-settings.json", "ai-usage.json", "keys.json", "garden.json", "passages":
		default:
			if n == "graph.json.gz" || n == "vectors.bin" || n == "events.log" || n == "learn.json" || n == "off-swept.json" {
				continue // the empty store the new Mind may have written already
			}
			t.Errorf("left in Strom Mind's folder: %s (all: %v)", n, left)
		}
	}
	checkSameFiles(t, "after delete-all", files, homeFiles(t, root))
}
