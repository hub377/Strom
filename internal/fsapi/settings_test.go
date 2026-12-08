package fsapi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

type setResp struct {
	Settings map[string]any `json:"settings"`
	Defaults map[string]any `json:"defaults"`
	Store    string         `json:"store"`
	Domain   string         `json:"domain"`
	File     string         `json:"file"`
	Error    string         `json:"error"`
}

func TestPlistRoundTrip(t *testing.T) {
	doc := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>view</key>
	<string>icons &amp; more</string>
	<key>iconSize</key>
	<integer>128</integer>
	<key>ratio</key>
	<real>1.5</real>
	<key>on</key>
	<true/>
	<key>off</key>
	<false/>
	<key>when</key>
	<date>2026-11-20T10:00:00Z</date>
	<key>blob</key>
	<data>
	aGVsbG8=
	</data>
	<key>list</key>
	<array>
		<string>a</string>
		<integer>-2</integer>
		<dict/>
		<array/>
	</array>
	<key>empty</key>
	<string></string>
</dict>
</plist>
`)
	v, err := parsePlistXML(doc)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"view": "icons & more", "iconSize": int64(128), "ratio": 1.5, "on": true, "off": false,
		"when": time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC), "blob": []byte("hello"),
		"list": []any{"a", int64(-2), map[string]any{}, []any{}}, "empty": "",
	}
	if !reflect.DeepEqual(v, want) {
		t.Fatalf("got %#v", v)
	}
	out, err := marshalPlistXML(v)
	if err != nil {
		t.Fatal(err)
	}
	back, err := parsePlistXML(out)
	if err != nil || !reflect.DeepEqual(back, want) {
		t.Fatalf("round trip %v\n%s\n%#v", err, out, back)
	}
	if v, err := parsePlistXML([]byte(`<plist version="1.0"/>`)); err != nil || len(v.(map[string]any)) != 0 {
		t.Errorf("empty plist %v %v", v, err)
	}
	for _, bad := range []string{``, `<foo/>`, `<plist><dict><string>x</string></dict></plist>`, `<plist><integer>x</integer></plist>`, `<plist><dict><key>a</key></dict></plist>`, `<plist><unknown/></plist>`} {
		if _, err := parsePlistXML([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	frag, _ := plistFragment(map[string]any{"b": json.Number("2"), "a": []any{true, "<x>"}})
	if frag != "<dict><key>a</key><array><true/><string>&lt;x&gt;</string></array><key>b</key><integer>2</integer></dict>" {
		t.Errorf("fragment %s", frag)
	}
	if _, err := plistFragment([]any{nil}); err == nil {
		t.Error("null encoded")
	}
}

func TestSettingsFileStore(t *testing.T) {
	f := bxNew(t)
	var r setResp
	if code := f.do("GET", "/api/settings", nil, &r); code != 200 {
		t.Fatal(code)
	}
	if r.Store != "file" || r.Domain != "cz.strom.app" || r.File != filepath.Join(f.cfg, "cz.strom.app.json") {
		t.Fatalf("%+v", r)
	}
	wantDefaults := map[string]any{
		"view": "details", "foldersFirst": true, "singleClick": false, "confirmTrash": false,
		"showFinderFavorites": true, "showVolumes": true, "showCloud": true, "showTags": true, "extensionWarning": true,
		"dateStyle": "absolute", "iconSize": float64(96), "shortcutsInActions": true,
		"newWindowPath": "", "lastPath": "", "globalHotkey": "off",
	}
	for k, v := range wantDefaults {
		if r.Settings[k] != v || r.Defaults[k] != v {
			t.Errorf("%s: %v / %v", k, r.Settings[k], r.Defaults[k])
		}
	}
	if nw := r.Settings["newWindow"]; nw != "finder" && nw != "home" {
		t.Errorf("newWindow %v", nw)
	}
	if _, ok := r.Settings["theme"]; ok {
		t.Error("theme must not exist")
	}

	patch := map[string]any{"view": "icons", "iconSize": 128, "confirmTrash": true, "newWindow": "custom",
		"newWindowPath": "~/Documents", "customKey": map[string]any{"x": []any{1, "y"}}}
	if code := f.do("POST", "/api/settings", map[string]any{"settings": patch}, &r); code != 200 {
		t.Fatalf("%d %+v", code, r)
	}
	if r.Settings["view"] != "icons" || r.Settings["iconSize"] != float64(128) || r.Settings["confirmTrash"] != true ||
		r.Settings["newWindowPath"] != "~/Documents" || !reflect.DeepEqual(r.Settings["customKey"], map[string]any{"x": []any{float64(1), "y"}}) {
		t.Fatalf("after post %+v", r.Settings)
	}
	fi, err := os.Stat(filepath.Join(f.cfg, "cz.strom.app.json"))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("file %v %v", err, fi)
	}
	// persisted: a fresh API sees the values; null removes a key
	api2 := New(Options{Platform: f.api.opts.Platform, Home: f.root, ConfigDir: f.cfg})
	f2 := &bxFix{t: t, root: f.root, cfg: f.cfg, api: api2}
	f2.do("POST", "/api/settings", map[string]any{"settings": map[string]any{"view": nil, "lastPath": "/tmp"}}, &r)
	f = f2 // f's 2 s read cache would still show the old values
	if r.Settings["view"] != "details" || r.Settings["iconSize"] != float64(128) || r.Settings["lastPath"] != "/tmp" || r.Settings["customKey"] == nil {
		t.Fatalf("second api %+v", r.Settings)
	}

	for _, bad := range []map[string]any{
		{"view": "columns"}, {"iconSize": 300}, {"iconSize": 100.5}, {"iconSize": "128"}, {"confirmTrash": "yes"},
		{"newWindow": "desktop"}, {"newWindowPath": "relative/path"}, {"lastPath": 5}, {"bad key": 1},
		{"x": []any{nil}}, {"dateStyle": "relative ", "view": "list"},
	} {
		r = setResp{}
		if code := f.do("POST", "/api/settings", map[string]any{"settings": bad}, &r); code != 400 || r.Error == "" {
			t.Errorf("accepted %v: %d", bad, code)
		}
	}
	r = setResp{}
	f.do("GET", "/api/settings", nil, &r)
	if r.Settings["view"] != "details" {
		t.Error("invalid batch partially applied")
	}
	if code := f.do("POST", "/api/settings", map[string]any{"settings": map[string]any{"big": strings.Repeat("x", 70<<10)}}, &r); code != 413 {
		t.Errorf("64 KiB limit: %d", code)
	}
	if code := f.do("POST", "/api/settings", map[string]any{}, &r); code != 400 {
		t.Errorf("missing settings %d", code)
	}
	if code := f.do("PUT", "/api/settings", nil, &r); code != 405 {
		t.Errorf("PUT %d", code)
	}

	// reset
	r = setResp{}
	if code := f.do("POST", "/api/settings", map[string]any{"reset": true}, &r); code != 200 || r.Settings["iconSize"] != float64(96) || r.Settings["customKey"] != nil {
		t.Fatalf("reset %d %+v", code, r.Settings)
	}

	// a corrupt file is ignored (defaults), invalid stored values fall back
	os.WriteFile(filepath.Join(f.cfg, "cz.strom.app.json"), []byte(`{"view":"bogus","iconSize":9999,"singleClick":true}`), 0o600)
	api3 := New(Options{Platform: f.api.opts.Platform, Home: f.root, ConfigDir: f.cfg})
	f3 := &bxFix{t: t, root: f.root, cfg: f.cfg, api: api3}
	f3.do("GET", "/api/settings", nil, &r)
	if r.Settings["view"] != "details" || r.Settings["iconSize"] != float64(96) || r.Settings["singleClick"] != true {
		t.Fatalf("sanitize %+v", r.Settings)
	}
}

func TestSettingsMigration(t *testing.T) {
	f := bxNew(t)
	os.WriteFile(filepath.Join(f.cfg, "settings.json"), []byte(`{"settings":{"theme":"dark","showHidden":true,"view":"list",
		"startFolder":"custom","startPath":"/srv","dateFormat":"relative","iconSize":500,"futureKey":"kept"}}`), 0o600)
	var r setResp
	f.do("GET", "/api/settings", nil, &r)
	s := r.Settings
	if s["view"] != "list" || s["newWindow"] != "custom" || s["newWindowPath"] != "/srv" || s["dateStyle"] != "relative" ||
		s["futureKey"] != "kept" || s["theme"] != nil || s["showHidden"] != nil || s["iconSize"] != float64(96) {
		t.Fatalf("migrated %+v", s)
	}
	if _, err := os.Stat(filepath.Join(f.cfg, "settings.json")); !os.IsNotExist(err) {
		t.Error("legacy file not renamed")
	}
	if _, err := os.Stat(filepath.Join(f.cfg, "settings.json.migrated")); err != nil {
		t.Error(err)
	}
	// existing values win over legacy ones
	os.WriteFile(filepath.Join(f.cfg, "settings.json"), []byte(`{"view":"icons","foldersFirst":false}`), 0o600)
	api2 := New(Options{Platform: f.api.opts.Platform, Home: f.root, ConfigDir: f.cfg})
	(&bxFix{t: t, api: api2}).do("GET", "/api/settings", nil, &r)
	if r.Settings["view"] != "list" || r.Settings["foldersFirst"] != false {
		t.Fatalf("second migration %+v", r.Settings)
	}
}

// fakeDefaults installs a fake `defaults` tool that logs its argv (one
// line per call, arguments separated by "|") and exports fixture.
func fakeDefaults(t *testing.T, fixture string) (logf string) {
	dir := t.TempDir()
	logf = filepath.Join(dir, "calls")
	fix := filepath.Join(dir, "export.plist")
	if fixture != "" {
		os.WriteFile(fix, []byte(fixture), 0o644)
	}
	bin := filepath.Join(dir, "defaults")
	os.WriteFile(bin, []byte(`#!/bin/sh
printf '%s|' "$@" >> `+logf+`; echo >> `+logf+`
case "$1" in
export) if [ -f `+fix+` ]; then cat `+fix+`; else echo "Domain $2 does not exist" >&2; exit 1; fi;;
delete) if [ "$3" = missing ]; then echo "Domain ($2) not found." >&2; exit 1; fi;;
esac
`), 0o755)
	old := settingsDefaultsBin
	settingsDefaultsBin = bin
	t.Cleanup(func() { settingsDefaultsBin = old })
	return logf
}

func TestSettingsDefaultsStore(t *testing.T) {
	logf := fakeDefaults(t, `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>view</key><string>list</string><key>iconSize</key><integer>200</integer>
<key>foreign</key><date>2026-01-02T03:04:05Z</date></dict></plist>`)
	s := NewSettings(NewSettingsStore(t.TempDir(), true), "")
	eff, err := s.Effective()
	if err != nil {
		t.Fatal(err)
	}
	if eff["view"] != "list" || eff["iconSize"] != int64(200) || eff["foreign"] != time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) {
		t.Fatalf("%v", eff)
	}
	// unchanged values are not rewritten; each changed key → one defaults write
	_, err = s.Update(map[string]any{"view": "list", "iconSize": json.Number("128"), "singleClick": true,
		"dateStyle": "relative", "custom": []any{"a", json.Number("1.5")}, "missing": nil, "foreign": nil})
	if err != nil {
		t.Fatal(err)
	}
	calls, _ := os.ReadFile(logf)
	want := "export|cz.strom.app|-|\n" +
		"write|cz.strom.app|custom|<array><string>a</string><real>1.5</real></array>|\n" +
		"write|cz.strom.app|dateStyle|-string|relative|\n" +
		"write|cz.strom.app|iconSize|-int|128|\n" +
		"write|cz.strom.app|singleClick|-bool|true|\n" +
		"delete|cz.strom.app|foreign|\n"
	if string(calls) != want {
		t.Fatalf("calls:\n%s\nwant:\n%s", calls, want)
	}
	os.Remove(logf)
	if _, err := s.Reset(); err != nil {
		t.Fatal(err)
	}
	if calls, _ := os.ReadFile(logf); string(calls) != "delete|cz.strom.app|\n" {
		t.Fatalf("reset %q", calls)
	}
	// deleting a key that is gone is fine
	if err := s.Store().Apply(nil, []string{"missing"}); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsDefaultsMissingDomain(t *testing.T) {
	fakeDefaults(t, "")
	s := NewSettings(NewSettingsStore(t.TempDir(), true), "")
	eff, err := s.Effective()
	if err != nil || eff["view"] != "details" {
		t.Fatalf("%v %v", eff, err)
	}
	if args, _ := defaultsWriteArgs(false); strings.Join(args, " ") != "-bool false" {
		t.Error(args)
	}
	if args, _ := defaultsWriteArgs(2.5); strings.Join(args, " ") != "-float 2.5" {
		t.Error(args)
	}
	if args, _ := defaultsWriteArgs("<dict/>"); strings.Join(args, " ") != "-string <dict/>" {
		t.Error(args)
	}
}

func TestStartFolder(t *testing.T) {
	// on macOS a resolver for Finder's real "New Finder windows show" preference is registered
	saved := finderNewWindow
	RegisterFinderNewWindow(nil)
	defer RegisterFinderNewWindow(saved)
	home := t.TempDir()
	docs := filepath.Join(home, "Documents")
	os.Mkdir(docs, 0o755)
	cases := []struct {
		eff  map[string]any
		want string
	}{
		{map[string]any{"newWindow": "home", "lastPath": docs}, home},
		{map[string]any{"newWindow": "last", "lastPath": docs}, docs},
		{map[string]any{"newWindow": "last", "lastPath": filepath.Join(home, "gone")}, home},
		{map[string]any{"newWindow": "custom", "newWindowPath": "~/Documents"}, docs},
		{map[string]any{"newWindow": "custom", "newWindowPath": ""}, home},
		{map[string]any{"newWindow": "finder"}, home},
		{map[string]any{}, home},
	}
	for _, c := range cases {
		if got := StartFolder(c.eff, home); got != c.want {
			t.Errorf("%v: %s", c.eff, got)
		}
	}
	RegisterFinderNewWindow(func(h string) (string, bool) { return docs, true })
	if got := StartFolder(map[string]any{"newWindow": "finder"}, home); got != docs {
		t.Errorf("finder resolver: %s", got)
	}
}

// A "Connect to Server" password must not be kept with the recent servers:
// not in the store, not in a `defaults write` argv, not in GET
// /api/settings. Addresses an earlier version stored with a password are
// cleaned on the first read.
func TestSettingsRecentServersDropPassword(t *testing.T) {
	// the same cases as web/jstest/connect.test.js (withoutPassword)
	for in, want := range map[string]string{
		"smb://user-a:S3cret@nas.local/share":               "smb://user-a@nas.local/share",
		"smb://user-a:@nas.local/share":                     "smb://user-a@nas.local/share",
		"afp://user-a:pa%40ss@server.example:548/Vol?x=1#f": "afp://user-a@server.example:548/Vol?x=1#f",
		"smb://WORKGROUP;user-a:pw@nas":                     "smb://WORKGROUP;user-a@nas",
		"smb://user-a@nas.local/share":                      "smb://user-a@nas.local/share",
		"smb://nas.local/share@2":                           "smb://nas.local/share@2",
		"nfs://server.example/export":                       "nfs://server.example/export",
		"user-a:pw@nas.local/share":                         "user-a@nas.local/share",
	} {
		if got := serverURLWithoutPassword(in); got != want {
			t.Errorf("%s → %s, want %s", in, got, want)
		}
	}
	logf := fakeDefaults(t, `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>recentServers</key><array><string>smb://user-a:0ldSecret@nas.local/old</string></array></dict></plist>`)
	s := NewSettings(NewSettingsStore(t.TempDir(), true), "")
	eff, err := s.Effective()
	if err != nil {
		t.Fatal(err)
	}
	if got := fmtJSON(eff["recentServers"]); got != `["smb://user-a@nas.local/old"]` {
		t.Errorf("stored address shown with its password: %s", got)
	}
	eff, err = s.Update(map[string]any{"recentServers": []any{"smb://user-a:S3cret@nas.local/share", "afp://server.example/Vol"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := fmtJSON(eff["recentServers"]); got != `["smb://user-a@nas.local/share","afp://server.example/Vol"]` {
		t.Errorf("effective %s", got)
	}
	calls, _ := os.ReadFile(logf)
	if strings.Contains(string(calls), "S3cret") || strings.Contains(string(calls), "0ldSecret") {
		t.Errorf("password in a defaults argv:\n%s", calls)
	}
	if !strings.Contains(string(calls), "write|cz.strom.app|recentServers|<array><string>smb://user-a@nas.local/old</string></array>|") {
		t.Errorf("the stored password was not cleaned:\n%s", calls)
	}

	// file store (Linux, --test) and the HTTP route
	f := bxNew(t)
	if code := f.do("POST", "/api/settings", map[string]any{"settings": map[string]any{"recentServers": []any{"smb://user-a:S3cret@nas.local/share"}}}, nil); code != 200 {
		t.Fatal(code)
	}
	var res setResp
	f.do("GET", "/api/settings", nil, &res)
	if got := fmtJSON(res.Settings["recentServers"]); got != `["smb://user-a@nas.local/share"]` {
		t.Errorf("GET /api/settings: %s", got)
	}
	filepath.WalkDir(f.cfg, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if b, _ := os.ReadFile(p); strings.Contains(string(b), "S3cret") {
				t.Errorf("password stored in %s", p)
			}
		}
		return nil
	})
}

func fmtJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
