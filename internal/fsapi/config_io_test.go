package fsapi

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type cfgFix struct {
	*bxFix
}

func newCfgFix(t *testing.T) cfgFix {
	t.Helper()
	f := bxNew(t)
	t.Cleanup(func() {
		if m := f.api.existingMind(); m != nil {
			m.Close()
		}
		f.api.Close()
	})
	return cfgFix{f}
}

func (f cfgFix) privacy(path, level string) {
	f.t.Helper()
	if err := f.api.aiService().Privacy.Set(path, level); err != nil {
		f.t.Fatal(err)
	}
}

func (f cfgFix) raw(method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	f.api.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func (f cfgFix) level(path string) string { return f.api.aiService().Privacy.Level(path) }

// a configuration with one of everything, made through the API
func (f cfgFix) seed() {
	t := f.t
	f.mkdirB("Projects/Alpha")
	f.mkdirB("Downloads")
	f.mkdirB("Private")
	if code := f.do("POST", "/api/pins", map[string]any{"pins": []Pin{{Name: "Alpha", Path: filepath.Join(f.root, "Projects/Alpha")}}}, nil); code != 200 {
		t.Fatal("pins", code)
	}
	rule := map[string]any{"name": "Tidy downloads", "enabled": true, "folder": filepath.Join(f.root, "Downloads"),
		"conditions": []map[string]any{{"field": "ext", "op": "is", "value": "pdf"}},
		"actions":    []map[string]any{{"type": "move", "to": "~/Projects/Alpha"}}}
	if code := f.do("POST", "/api/rules", map[string]any{"rules": []any{rule}}, nil); code != 200 {
		t.Fatal("rules", code)
	}
	ws := []map[string]any{{"name": "Project Alpha", "panes": []map[string]any{{"tabs": []map[string]any{{"path": filepath.Join(f.root, "Projects/Alpha")}}}}}}
	if code := f.do("POST", "/api/workspaces", map[string]any{"workspaces": ws}, nil); code != 200 {
		t.Fatal("workspaces", code)
	}
	sm := []map[string]any{{"name": "Recent PDFs", "scope": filepath.Join(f.root, "Projects"), "kinds": []string{"pdf"}, "query": "report"}}
	if code := f.do("POST", "/api/smart", map[string]any{"smart": sm}, nil); code != 200 {
		t.Fatal("smart", code)
	}
	if code := f.do("POST", "/api/settings", map[string]any{"settings": map[string]any{"view": "icons", "iconSize": 128, "lastPath": filepath.Join(f.root, "Private"), "someUnknownKey": "x"}}, nil); code != 200 {
		t.Fatal("settings", code)
	}
	f.privacy(filepath.Join(f.root, "Private"), "off")
}

func (f cfgFix) export(privacy bool) (ConfigFile, string) {
	f.t.Helper()
	var r struct {
		Path   string
		Counts map[string]int
	}
	if code := f.do("POST", "/api/config/export", map[string]any{"privacy": privacy}, &r); code != 200 {
		f.t.Fatal("export", code)
	}
	b, err := os.ReadFile(r.Path)
	if err != nil {
		f.t.Fatal(err)
	}
	if fi, _ := os.Stat(r.Path); fi.Mode().Perm() != 0o600 {
		f.t.Fatalf("export mode %v", fi.Mode())
	}
	var cf ConfigFile
	if err := json.Unmarshal(b, &cf); err != nil {
		f.t.Fatal(err)
	}
	return cf, string(b)
}

func TestConfigExportContents(t *testing.T) {
	f := newCfgFix(t)
	f.seed()
	cf, raw := f.export(false)
	if cf.Format != "strom-config" || cf.Version != configVersion {
		t.Fatalf("format %q %d", cf.Format, cf.Version)
	}
	if strings.Contains(raw, f.root) {
		t.Fatal("home folder path in the export (should be ~):\n" + raw)
	}
	if cf.Pins == nil || len(*cf.Pins) != 1 || (*cf.Pins)[0].Path != "~/Projects/Alpha" {
		t.Fatalf("pins %+v", cf.Pins)
	}
	if cf.Rules == nil || len(*cf.Rules) != 1 || (*cf.Rules)[0].Folder != "~/Downloads" || (*cf.Rules)[0].EnabledAt != 0 {
		t.Fatalf("rules %+v", cf.Rules)
	}
	if cf.Workspaces == nil || len(*cf.Workspaces) != 1 || cf.SmartFolders == nil || len(*cf.SmartFolders) != 1 {
		t.Fatal("workspaces/smart folders missing")
	}
	if cf.Settings["view"] != "icons" {
		t.Fatalf("settings %v", cf.Settings)
	}
	for _, k := range []string{"lastPath", "someUnknownKey", "recentServers", "workspaces", "smartFolders"} {
		if _, ok := cf.Settings[k]; ok {
			t.Fatalf("settings carry %s", k)
		}
	}
	if cf.Privacy != nil || strings.Contains(raw, "Private") {
		t.Fatal("privacy levels exported without the box ticked")
	}
	for _, bad := range []string{"apiKey", "token", "secret"} {
		if strings.Contains(strings.ToLower(raw), strings.ToLower(bad)) {
			t.Fatalf("%s in export", bad)
		}
	}
	cf, _ = f.export(true)
	if cf.Privacy == nil || len(cf.Privacy.Folders) != 1 || cf.Privacy.Folders[0].Path != "~/Private" || cf.Privacy.Folders[0].Level != "off" {
		t.Fatalf("privacy %+v", cf.Privacy)
	}
	// the own export, previewed: nothing would change
	var pv ConfigPreview
	if code := f.do("POST", "/api/config/preview", map[string]any{"config": cf}, &pv); code != 200 {
		t.Fatal(code)
	}
	for name, s := range pv.Sections {
		if s.Add+s.Change+s.Remove != 0 {
			t.Errorf("%s: own export shows changes %+v", name, s)
		}
	}
	// GET is a download
	rec := f.raw("GET", "/api/config/export?privacy=1")
	if !strings.Contains(rec.Header().Get("Content-Disposition"), "Strom-config-") || !strings.Contains(rec.Body.String(), `"strom-config"`) {
		t.Fatalf("download: %v %q", rec.Header(), rec.Body.String()[:80])
	}
}

func TestConfigRefusesNewerAndForeign(t *testing.T) {
	f := newCfgFix(t)
	for _, c := range []map[string]any{
		{"format": "strom-config", "version": configVersion + 1},
		{"format": "something-else", "version": 1},
		{"version": 1},
	} {
		var e struct{ Error string }
		if code := f.do("POST", "/api/config/preview", map[string]any{"config": c}, &e); code != 400 {
			t.Fatalf("%v: %d", c, code)
		}
		if c["version"] == configVersion+1 && !strings.Contains(e.Error, "newer Strom") {
			t.Fatal(e.Error)
		}
	}
}

// another Mac: other home folder, a folder that does not exist here
func TestConfigImportPreviewAndApply(t *testing.T) {
	src := newCfgFix(t)
	src.seed()
	src.mkdirB("OnlyThere")
	src.do("POST", "/api/pins", map[string]any{"pins": []Pin{
		{Name: "Alpha", Path: filepath.Join(src.root, "Projects/Alpha")},
		{Name: "Gone", Path: filepath.Join(src.root, "OnlyThere")}}}, nil)
	cf, _ := src.export(false)

	dst := newCfgFix(t)
	dst.mkdirB("Projects/Alpha")
	dst.mkdirB("Downloads")
	dst.do("POST", "/api/pins", map[string]any{"pins": []Pin{{Name: "Old", Path: filepath.Join(dst.root, "Downloads")}}}, nil)

	var pv ConfigPreview
	if code := dst.do("POST", "/api/config/preview", map[string]any{"config": cf}, &pv); code != 200 {
		t.Fatal(code)
	}
	pins := pv.Sections["pins"]
	if pins.Add != 2 || pins.Remove != 1 || pins.Missing != 1 {
		t.Fatalf("pins preview %+v", pins)
	}
	if pv.Sections["rules"].Add != 1 || pv.Sections["privacy"].Present {
		t.Fatalf("rules/privacy preview %+v %+v", pv.Sections["rules"], pv.Sections["privacy"])
	}
	var res struct {
		OK     bool
		Backup string
	}
	if code := dst.do("POST", "/api/config/import", map[string]any{"config": cf, "skipMissing": true}, &res); code != 200 || !res.OK || res.Backup == "" {
		t.Fatalf("import %d %+v", code, res)
	}
	got := dst.api.loadPins()
	if len(got) != 1 || got[0].Path != filepath.Join(dst.root, "Projects/Alpha") {
		t.Fatalf("pins after import %+v (the missing one should be left out, ~ expanded to this home)", got)
	}
	rules := dst.api.rulesEngine().snapshot()
	if len(rules) != 1 || rules[0].Enabled || rules[0].Folder != filepath.Join(dst.root, "Downloads") {
		t.Fatalf("rules after import %+v (must arrive turned off)", rules)
	}
	eff, _ := dst.api.Settings().Effective()
	if eff["view"] != "icons" {
		t.Fatalf("settings %v", eff["view"])
	}
	if _, ok := eff["someUnknownKey"]; ok {
		t.Fatal("unknown key imported")
	}
	// undo puts back the old pins and the empty rule list
	var und struct{ OK bool }
	if code := dst.do("POST", "/api/config/undo", map[string]any{"backup": res.Backup}, &und); code != 200 {
		t.Fatal("undo", code)
	}
	got = dst.api.loadPins()
	if len(got) != 1 || got[0].Name != "Old" {
		t.Fatalf("pins after undo %+v", got)
	}
	if len(dst.api.rulesEngine().snapshot()) != 0 {
		t.Fatal("rules after undo")
	}
	eff, _ = dst.api.Settings().Effective()
	if eff["view"] != "details" {
		t.Fatalf("view after undo %v", eff["view"])
	}
	var files struct{ Backups []ConfigFileInfo }
	dst.do("GET", "/api/config/files", nil, &files)
	if len(files.Backups) != 2 {
		t.Fatalf("backups %+v", files.Backups)
	}
	// a backup name from outside the backups folder is refused
	if code := dst.do("POST", "/api/config/undo", map[string]any{"backup": "../pins.json"}, nil); code != 400 {
		t.Fatal("path traversal", code)
	}
}

// never lower a privacy level silently
func TestConfigImportPrivacyNeverLowersSilently(t *testing.T) {
	f := newCfgFix(t)
	secret := f.mkdirB("Secret")
	work := f.mkdirB("Work")
	share := f.mkdirB("Share")
	f.privacy(secret, "off")
	cfg := map[string]any{"format": "strom-config", "version": 1, "privacy": map[string]any{"folders": []map[string]string{
		{"path": "~/Secret", "level": "cloud"}, // less private: Off → Cloud
		{"path": "~/Work", "level": "off"},     // stricter: Local → Off
		{"path": "~/Share", "level": "cloud"},  // less private: Local → Cloud
	}}}
	var pv ConfigPreview
	f.do("POST", "/api/config/preview", map[string]any{"config": cfg}, &pv)
	if len(pv.Privacy.Less) != 2 || len(pv.Privacy.Stricter) != 1 {
		t.Fatalf("preview %+v", pv.Privacy)
	}
	// without the privacy box: nothing changes
	if code := f.do("POST", "/api/config/import", map[string]any{"config": cfg}, nil); code != 200 {
		t.Fatal(code)
	}
	if f.level(secret) != "off" || f.level(work) != "local" || f.level(share) != "local" {
		t.Fatal("privacy changed without the box ticked")
	}
	// with the box, without allowLess: only the stricter level
	if code := f.do("POST", "/api/config/import", map[string]any{"config": cfg, "privacy": true}, nil); code != 200 {
		t.Fatal(code)
	}
	if f.level(secret) != "off" || f.level(work) != "off" || f.level(share) != "local" {
		t.Fatalf("levels %s %s %s", f.level(secret), f.level(work), f.level(share))
	}
	// an import never removes a level: Work stays Off when the file lacks it
	cfg2 := map[string]any{"format": "strom-config", "version": 1, "privacy": map[string]any{"folders": []any{}}}
	var res struct{ Backup string }
	f.do("POST", "/api/config/import", map[string]any{"config": cfg2, "privacy": true}, &res)
	if f.level(work) != "off" {
		t.Fatal("import removed a level")
	}
	// explicitly allowed: less private
	if code := f.do("POST", "/api/config/import", map[string]any{"config": cfg, "privacy": true, "allowLess": true}, &res); code != 200 {
		t.Fatal(code)
	}
	if f.level(secret) != "cloud" || f.level(share) != "cloud" {
		t.Fatal("allowLess not applied")
	}
	// undo restores exactly
	f.do("POST", "/api/config/undo", map[string]any{"backup": res.Backup}, nil)
	if f.level(secret) != "off" || f.level(share) != "local" || f.level(work) != "off" {
		t.Fatalf("after undo %s %s %s", f.level(secret), f.level(share), f.level(work))
	}
}

func TestConfigInvalidImportChangesNothing(t *testing.T) {
	f := newCfgFix(t)
	f.mkdirB("A")
	f.do("POST", "/api/pins", map[string]any{"pins": []Pin{{Name: "A", Path: filepath.Join(f.root, "A")}}}, nil)
	cfg := map[string]any{"format": "strom-config", "version": 1,
		"pins":     []map[string]string{{"name": "B", "path": "relative/path"}},
		"settings": map[string]any{"view": "icons"}}
	if code := f.do("POST", "/api/config/import", map[string]any{"config": cfg}, nil); code != 400 {
		t.Fatal(code)
	}
	eff, _ := f.api.Settings().Effective()
	if eff["view"] != "details" || len(f.api.loadPins()) != 1 {
		t.Fatal("a refused import changed something")
	}
	if _, err := os.Stat(f.api.configBackupsDir()); err == nil {
		t.Fatal("a refused import wrote a backup")
	}
}

func TestConfigRoutesClosedToAgents(t *testing.T) {
	f := newMCPFixture(t)
	for _, r := range []struct{ m, p string }{{"GET", "/api/config/export"}, {"POST", "/api/config/import"}, {"GET", "/api/health"}, {"GET", "/api/health/report"}, {"POST", "/api/config/undo"}} {
		if code := f.do(true, r.m, r.p, nil, map[string]any{}, nil); code != 403 {
			t.Fatalf("%s %s: agent got %d", r.m, r.p, code)
		}
	}
}

// Every known setting is either exported or left out on purpose, so a new
// setting can't silently go missing from an export.
func TestConfigExportCoversEverySetting(t *testing.T) {
	known := map[string]bool{}
	for _, k := range configSettingKeys {
		known[k] = true
	}
	for _, k := range configSettingExcluded {
		if known[k] {
			t.Errorf("%q is both exported and excluded", k)
		}
		known[k] = true
	}
	for k := range settingSpecs {
		if !known[k] {
			t.Errorf("setting %q is neither in configSettingKeys nor in configSettingExcluded", k)
		}
	}
	for k := range known {
		if _, ok := settingSpecs[k]; !ok {
			t.Errorf("%q is listed for export but is not a known setting", k)
		}
	}
}
