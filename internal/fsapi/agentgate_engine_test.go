package fsapi

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// mcpVis is the visibility check every agent route uses.
func (f *mcpFixture) mcpVis() func(string) bool {
	req := httptest.NewRequest("GET", "/api/list", nil)
	req.Header.Set(MCPClientHeader, MCPClientValue)
	return f.api.MCPVisibleFunc(req)
}

// handEditPrivacy replaces privacy.json behind the engine's back.
func (f *mcpFixture) handEditPrivacy(levels map[string]string) {
	f.t.Helper()
	b, _ := json.Marshal(map[string]any{"folders": levels})
	if err := os.WriteFile(filepath.Join(f.cfg, "mind", "privacy.json"), b, 0o600); err != nil {
		f.t.Fatal(err)
	}
}

// Agents are judged by the evaluator Strom Mind uses (AD-5): the engine's own
// ai.Privacy, not only by what privacy.json says on disk. The gate may be
// stricter (it also reads the file), never looser.
func TestMCPGateFollowsTheEngineEvaluator(t *testing.T) {
	t.Run("hand edits", testMCPGateHandEdits)
	t.Run("renamed Off folder", testMCPGateRenamedOffFolder)
}

// A hand edit that opens an Off folder does not reach agents while Strom
// Mind still treats the folder as Off; one that closes a folder does at once
// (the stricter answer wins); a change made through the engine reaches both.
func testMCPGateHandEdits(t *testing.T) {
	f := newMCPFixture(t)
	vis := f.mcpVis()
	if vis(f.p("Documents/Off/secret.txt")) || !vis(f.p("Documents/proj/contract.txt")) {
		t.Fatal("fixture: Off hidden, the share visible")
	}

	// opened by hand: the engine (and so Strom Mind) still says Off
	f.handEditPrivacy(map[string]string{f.p("Documents"): PrivacyCloud})
	if got := f.api.aiService().Privacy.Level(f.p("Documents/Off/secret.txt")); got != PrivacyOff {
		t.Fatalf("the engine's level after a hand edit = %s, want off", got)
	}
	if f.mcpVis()(f.p("Documents/Off/secret.txt")) {
		t.Error("a hand edit opened an Off folder to agents that Strom Mind still keeps Off")
	}
	q := url.Values{"path": {f.p("Documents/Off/secret.txt")}}
	if code := f.do(true, "GET", "/api/text", q, nil, nil); code != 403 {
		t.Errorf("/api/text of the Off file after a hand edit: %d, want 403", code)
	}

	// closed by hand: at once
	f.handEditPrivacy(map[string]string{f.p("Documents"): PrivacyCloud, f.p("Documents/Off"): PrivacyOff, f.p("Documents/proj"): PrivacyOff})
	if f.mcpVis()(f.p("Documents/proj/contract.txt")) {
		t.Error("a folder closed in privacy.json stayed visible to agents")
	}

	// through the engine, as the app does: both agree
	pv := f.api.aiService().Privacy
	if err := pv.Set(f.p("Documents/proj"), PrivacyOff); err != nil {
		t.Fatal(err)
	}
	if err := pv.Set(f.p("Documents/Off"), PrivacyCloud); err != nil {
		t.Fatal(err)
	}
	vis = f.mcpVis()
	if !vis(f.p("Documents/Off/secret.txt")) || vis(f.p("Documents/proj/contract.txt")) {
		t.Error("a level set through the engine did not reach agents")
	}
}

// Agents never see a path that Strom Mind's evaluator keeps from cloud
// models, also after the user renamed an Off folder inside the share: when
// that evaluator follows a renamed folder (by its identity), the gate does
// too.
func testMCPGateRenamedOffFolder(t *testing.T) {
	f := newMCPFixture(t)
	pv := f.api.aiService().Privacy
	if err := os.Rename(f.p("Documents/Off"), f.p("Documents/Moved")); err != nil {
		t.Fatal(err)
	}
	vis := f.mcpVis()
	for _, rel := range []string{
		"Documents/Moved", "Documents/Moved/secret.txt", "Documents/Off", "Documents/proj/contract.txt",
		"Documents/Local/notes.txt", "Documents",
	} {
		p := f.p(rel)
		if l := pv.Level(p); vis(p) && l != PrivacyCloud {
			t.Errorf("%s: visible to agents, but Strom Mind's level is %s", rel, l)
		}
	}
	if !vis(f.p("Documents/proj/contract.txt")) {
		t.Fatal("the share must stay visible")
	}
}

// A folder set to Off through a link to it (the level follows the real
// folder, PRIVACY.md) stays Off for agents that ask for it by its real path.
func TestMCPGateOffFolderSetThroughALink(t *testing.T) {
	f := newMCPFixture(t)
	if err := os.MkdirAll(f.p("Documents/Archive/Finance"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.p("Documents/Archive/Finance/salary.txt"), []byte("salary"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(f.p("Links"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(f.p("Documents/Archive/Finance"), f.p("Links/Finance")); err != nil {
		t.Fatal(err)
	}
	// the user set Off on the folder where they found it: through the link
	if err := f.api.aiService().Privacy.Set(f.p("Links/Finance"), PrivacyOff); err != nil {
		t.Fatal(err)
	}

	vis := f.mcpVis()
	for _, rel := range []string{"Documents/Archive/Finance", "Documents/Archive/Finance/salary.txt"} {
		if vis(f.p(rel)) {
			t.Errorf("visible(%s) = true: the Off folder set through its link is open by its real path", rel)
		}
	}
	if !vis(f.p("Documents/Archive")) || !vis(f.p("Documents/proj/contract.txt")) {
		t.Fatal("the rest of the share must stay visible")
	}
	for _, c := range []struct{ route, rel, q string }{
		{"/api/list", "Documents/Archive/Finance", ""},
		{"/api/text", "Documents/Archive/Finance/salary.txt", ""},
		{"/api/search", "Documents/Archive/Finance", "salary"},
	} {
		q := url.Values{"path": {f.p(c.rel)}}
		if c.q != "" {
			q.Set("q", c.q)
		}
		if code := f.do(true, "GET", c.route, q, nil, nil); code != 403 {
			t.Errorf("%s %s: %d, want 403", c.route, c.rel, code)
		}
	}
	var list struct {
		Entries []struct{ Name string }
	}
	if code := f.do(true, "GET", "/api/list", url.Values{"path": {f.p("Documents/Archive")}}, nil, &list); code != 200 {
		t.Fatalf("list of Archive: %d", code)
	}
	for _, e := range list.Entries {
		if e.Name == "Finance" {
			t.Error("the listing shows the Off folder")
		}
	}
}

// The pack folder is compared by identity, not by name: on a volume that
// ignores case "Documents/packs" is the pack folder "Documents/Packs". The
// volume is emulated here (no root, no special file system needed).
func TestMCPScopePackFolderByIdentity(t *testing.T) {
	home := t.TempDir()
	for _, d := range []string{"Documents/Packs/p1/files", "Documents/proj"} {
		if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{"Documents/Packs/p1/files/copy.txt", "Documents/proj/a.txt"} {
		if err := os.WriteFile(filepath.Join(home, p), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	docs := filepath.Join(home, "Documents")
	pol := MCPPolicy{
		Roots:    []string{docs},
		Level:    func(string) string { return PrivacyCloud },
		PacksDir: filepath.Join(docs, "Packs"),
	}
	s := newMCPScopeStat(pol, foldCaseStat(home))
	for _, rel := range []string{"Packs", "packs", "PACKS/p1", "packs/p1/files/copy.txt", "Packs/P1/Files/COPY.txt"} {
		if s.visible(filepath.Join(docs, rel)) {
			t.Errorf("visible(Documents/%s) = true: another spelling of the pack folder", rel)
		}
	}
	for _, rel := range []string{"proj", "proj/a.txt", "PROJ/A.txt", "Packs2"} {
		if !s.visible(filepath.Join(docs, rel)) {
			t.Errorf("visible(Documents/%s) = false, want true", rel)
		}
	}
}

// foldCaseStat is os.Stat on a volume that ignores case below base: each
// name is looked up among the folder's entries without regard to case.
func foldCaseStat(base string) func(string) (os.FileInfo, error) {
	return func(p string) (os.FileInfo, error) {
		rel, err := filepath.Rel(base, p)
		if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
			return os.Stat(p)
		}
		cur := base
		for _, name := range strings.Split(rel, string(filepath.Separator)) {
			ents, err := os.ReadDir(cur)
			if err != nil {
				return nil, err
			}
			found := ""
			for _, e := range ents {
				if strings.EqualFold(e.Name(), name) {
					found = e.Name()
					break
				}
			}
			if found == "" {
				return nil, os.ErrNotExist
			}
			cur = filepath.Join(cur, found)
		}
		return os.Stat(cur)
	}
}
