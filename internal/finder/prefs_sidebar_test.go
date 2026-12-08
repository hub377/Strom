package finder

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// System Settings › Appearance › Sidebar icon size is the global default
// NSTableViewDefaultSizeMode: 1 small, 2 medium, 3 large, missing = medium.
func TestSidebarSizeFromGlobalDomain(t *testing.T) {
	home := "/Users/h"
	if got := NormalizePrefs(nil, nil, home).SidebarSize; got != "medium" {
		t.Fatalf("missing key: %q, want medium", got)
	}
	cases := []struct {
		v    any
		want string
	}{
		{int64(1), "small"}, {int64(2), "medium"}, {int64(3), "large"},
		{float64(3), "large"}, {"1", "small"}, {" 3 ", "large"},
		{int64(0), "medium"}, {int64(4), "medium"}, {"big", "medium"}, {true, "medium"}, {2.5, "medium"},
	}
	for _, c := range cases {
		g := map[string]any{"NSTableViewDefaultSizeMode": c.v}
		if got := NormalizePrefs(nil, g, home).SidebarSize; got != c.want {
			t.Errorf("%#v: %q, want %q", c.v, got, c.want)
		}
	}
	// The Finder domain does not hold it: only the global one counts.
	if got := NormalizePrefs(map[string]any{"NSTableViewDefaultSizeMode": int64(1)}, nil, home).SidebarSize; got != "medium" {
		t.Fatalf("finder domain read: %q", got)
	}
}

// On a Mac the value comes from `defaults export -g -` (a fake here).
func TestSidebarSizeDarwinDefaults(t *testing.T) {
	for mode, want := range map[string]string{"1": "small", "2": "medium", "3": "large", "": "medium"} {
		global := `<plist><dict><key>AppleShowAllExtensions</key><true/></dict></plist>`
		if mode != "" {
			global = `<plist><dict><key>NSTableViewDefaultSizeMode</key><integer>` + mode + `</integer></dict></plist>`
		}
		fr := &fakeRun{resp: func(name string, args []string) ([]byte, error) {
			if name == "defaults" && len(args) > 1 && args[1] == "-g" {
				return []byte(global), nil
			}
			return nil, errors.New("Domain com.apple.finder does not exist")
		}}
		s := NewService(Options{Home: t.TempDir(), GOOS: "darwin", Run: fr.run})
		if p, _ := s.Prefs(context.Background()); p.SidebarSize != want {
			t.Errorf("mode %q: %q, want %q", mode, p.SidebarSize, want)
		}
	}
}

// --test mode: the fixture may give the raw global key or the normalized one.
func TestSidebarSizeTestFixture(t *testing.T) {
	for body, want := range map[string]string{
		`{"NSGlobalDomain":{"NSTableViewDefaultSizeMode":1}}`: "small",
		`{"sidebarSize":"large"}`:                             "large",
		`{"sidebarSize":"huge"}`:                              "medium",
		`{}`:                                                  "medium",
	} {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "finder-prefs.json"), []byte(body), 0o644)
		s := NewService(Options{Home: "/h", TestDir: dir})
		if p, _ := s.Prefs(context.Background()); p.SidebarSize != want {
			t.Errorf("%s: %q, want %q", body, p.SidebarSize, want)
		}
	}
}

// macOS 26 changed the sidebar's metrics, so the page also gets the major
// version, from SystemVersion.plist (a fake file here).
func TestMacOSMajor(t *testing.T) {
	plist := func(v string) []byte {
		return []byte(`<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict><key>ProductName</key><string>macOS</string><key>ProductVersion</key><string>` + v + `</string></dict></plist>`)
	}
	for v, want := range map[string]int{"26.1": 26, "15.7.2": 15, "13.0": 13, "27": 27, "": 0, "x.1": 0} {
		if got := MacOSMajor(plist(v)); got != want {
			t.Errorf("%q: %d, want %d", v, got, want)
		}
	}
	if MacOSMajor([]byte("not a plist")) != 0 {
		t.Error("garbage")
	}

	old := systemVersionFile
	defer func() { systemVersionFile = old }()
	systemVersionFile = filepath.Join(t.TempDir(), "SystemVersion.plist")
	os.WriteFile(systemVersionFile, plist("26.2"), 0o644)
	fr := &fakeRun{resp: func(name string, args []string) ([]byte, error) { return nil, errors.New("Domain does not exist") }}
	s := NewService(Options{Home: t.TempDir(), GOOS: "darwin", Run: fr.run})
	if p, _ := s.Prefs(context.Background()); p.MacOSMajor != 26 || p.SidebarSize != "medium" {
		t.Fatalf("%+v", p)
	}
	// --test fixtures may name a version; without one it stays unknown
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "finder-prefs.json"), []byte(`{"macOSMajor":15}`), 0o644)
	if p, _ := NewService(Options{Home: "/h", TestDir: dir}).Prefs(context.Background()); p.MacOSMajor != 15 {
		t.Fatalf("fixture: %+v", p)
	}
	if p, _ := NewService(Options{Home: "/h", TestDir: t.TempDir()}).Prefs(context.Background()); p.MacOSMajor != 0 {
		t.Fatalf("no fixture: %+v", p)
	}
}
