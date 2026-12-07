package fsapi

import (
	"testing"
)

// A folder name with a control character must not reach the defaults
// domain: `defaults export` writes such characters as they are, the XML
// reader can't read them back, and every setting then stopped loading and
// saving (lastPath is written 2 s after any navigation).
func TestSettingsRefuseTextAPlistCannotCarry(t *testing.T) {
	s := NewSettings(NewSettingsStore(t.TempDir(), false), "")
	for _, p := range []string{
		"/Users/demo/Downloads/evil\x01dir",
		"/Users/demo/a\x1fb",
		"/Users/demo/a\rb", // read back as "a\nb": another folder
		"/Users/demo/a\uFFFEb",
		"/Users/demo/a\uFFFFb",
	} {
		for _, k := range []string{"lastPath", "newWindowPath"} {
			if _, err := s.Update(map[string]any{k: p}); err == nil {
				t.Errorf("%s %q accepted", k, p)
			}
		}
	}
	for _, v := range []any{"a\x01b", []any{"x", "a\x02b"}, map[string]any{"k\x03": "v"}} {
		if _, err := s.Update(map[string]any{"someTool": v}); err == nil {
			t.Errorf("unknown key value %q accepted", v)
		}
	}
	// what a property list carries is still stored
	eff, err := s.Update(map[string]any{"lastPath": "/Users/demo/Příloha\tA\nB", "someTool": "line 1\r\nline 2"})
	if err != nil || eff["lastPath"] != "/Users/demo/Příloha\tA\nB" {
		t.Fatalf("%v %v", eff["lastPath"], err)
	}
}

// One value that the XML reader can't read (stored by an older version or
// by hand) must not make every other setting unreadable and unsaveable.
func TestSettingsDefaultsLoadSurvivesUnreadableCharacters(t *testing.T) {
	fakeDefaults(t, "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<plist version=\"1.0\"><dict>"+
		"<key>view</key><string>list</string>"+
		"<key>lastPath</key><string>/Users/demo/evil\x01dir\uFFFE</string>"+
		"<key>note\x02</key><string>a\x1fb</string></dict></plist>\n")
	s := NewSettings(NewSettingsStore(t.TempDir(), true), "")
	eff, err := s.Effective()
	if err != nil {
		t.Fatal(err)
	}
	if eff["view"] != "list" || eff["lastPath"] != "/Users/demo/evil\uFFFDdir\uFFFD" || eff["note\uFFFD"] != "a\uFFFDb" {
		t.Fatalf("%q", eff)
	}
	if _, err := s.Update(map[string]any{"lastPath": "/Users/demo/Documents"}); err != nil {
		t.Fatal(err)
	}
}
