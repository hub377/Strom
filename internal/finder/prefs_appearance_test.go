package finder

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A Mac as installed has none of the keys: Light, Multicolour, automatic
// scroll bars, paging clicks, wallpaper tinting on, no accessibility switch.
func TestAppearanceDefaults(t *testing.T) {
	want := Appearance{Accent: "multicolor", ScrollBars: "automatic", ScrollClick: "page", WallpaperTinting: true}
	if got := NormalizePrefs(nil, nil, "/Users/h").Appearance; got != want {
		t.Fatalf("no domains: %+v", got)
	}
	if got := NormalizeAppearance(map[string]any{}, map[string]any{}); got != want {
		t.Fatalf("empty domains: %+v", got)
	}
	if got := DefaultPrefs("/Users/h").Appearance; got != want {
		t.Fatalf("DefaultPrefs: %+v", got)
	}
}

// AppleAccentColor: -1 graphite, 0 red, 1 orange, 2 yellow, 3 green, 4 blue,
// 5 purple, 6 pink; missing or anything else = multicolour.
func TestAppearanceAccent(t *testing.T) {
	cases := []struct {
		v    any
		want string
	}{
		{int64(-1), "graphite"}, {int64(0), "red"}, {int64(1), "orange"}, {int64(2), "yellow"}, {int64(3), "green"},
		{int64(4), "blue"}, {int64(5), "purple"}, {int64(6), "pink"},
		{float64(5), "purple"}, {"-1", "graphite"}, {" 6 ", "pink"},
		{int64(7), "multicolor"}, {int64(-2), "multicolor"}, {"blue", "multicolor"}, {true, "multicolor"}, {1.5, "multicolor"}, {nil, "multicolor"},
	}
	for _, c := range cases {
		g := map[string]any{"AppleAccentColor": c.v}
		if got := NormalizeAppearance(g, nil).Accent; got != c.want {
			t.Errorf("%#v: %q, want %q", c.v, got, c.want)
		}
	}
}

// AppleHighlightColor is "r g b Name" with components 0…1.
func TestAppearanceHighlight(t *testing.T) {
	cases := []struct {
		v         any
		hex, name string
	}{
		{"0.968627 0.831373 1.000000 Purple", "#F7D4FF", "Purple"},
		{"1.000000 0.733333 0.721569 Red", "#FFBBB8", "Red"},
		{"0.698039 0.843137 1.000000", "#B2D7FF", ""},
		{"0.5 0.25 0.125 Other", "#804020", "Other"},
		{"0 0 0 Jet Black", "#000000", "Jet Black"},
		{"1.2 0 0 Red", "", ""}, {"-0.1 0 0", "", ""}, {"a b c", "", ""}, {"0.5 0.5", "", ""}, {"", "", ""}, {"NaN 0 0", "", ""},
		{int64(3), "", ""}, {nil, "", ""},
	}
	for _, c := range cases {
		a := NormalizeAppearance(map[string]any{"AppleHighlightColor": c.v}, nil)
		if a.Highlight != c.hex || a.HighlightName != c.name {
			t.Errorf("%#v: %q %q, want %q %q", c.v, a.Highlight, a.HighlightName, c.hex, c.name)
		}
	}
	long := NormalizeAppearance(map[string]any{"AppleHighlightColor": "0 0 0 " + strings.Repeat("x", 100)}, nil)
	if len(long.HighlightName) > 40 {
		t.Errorf("name not bounded: %d", len(long.HighlightName))
	}
}

func TestAppearanceOtherKeys(t *testing.T) {
	g := map[string]any{
		"AppleInterfaceStyle": "Dark", "AppleInterfaceStyleSwitchesAutomatically": true,
		"AppleShowScrollBars": "Always", "AppleScrollerPagingBehavior": int64(1), "AppleReduceDesktopTinting": true,
	}
	acc := map[string]any{"reduceTransparency": true, "increaseContrast": int64(1), "reduceMotion": "1", "differentiateWithoutColor": true}
	a := NormalizeAppearance(g, acc)
	want := Appearance{Dark: true, Auto: true, Accent: "multicolor", ScrollBars: "always", ScrollClick: "spot",
		ReduceTransparency: true, IncreaseContrast: true, ReduceMotion: true, DifferentiateWithoutColor: true}
	if a != want {
		t.Fatalf("%+v\nwant %+v", a, want)
	}
	for v, want := range map[string]string{"Automatic": "automatic", "WhenScrolling": "scrolling", "Always": "always", "Never": "automatic", "": "automatic"} {
		if got := NormalizeAppearance(map[string]any{"AppleShowScrollBars": v}, nil).ScrollBars; got != want {
			t.Errorf("AppleShowScrollBars %q: %q, want %q", v, got, want)
		}
	}
	// Light is the absence of the key; any other value is Light too.
	if NormalizeAppearance(map[string]any{"AppleInterfaceStyle": "Light"}, nil).Dark {
		t.Error("Light read as Dark")
	}
	// The Finder domain holds none of these, and the accessibility switches
	// are not taken from the global domain.
	p := NormalizePrefs(map[string]any{"AppleAccentColor": int64(5), "AppleInterfaceStyle": "Dark"}, map[string]any{"reduceTransparency": true}, "/Users/h")
	if p.Appearance != DefaultAppearance() {
		t.Errorf("wrong domain read: %+v", p.Appearance)
	}
}

// On a Mac the values come from `defaults export -g -` and, when macOS
// allows, `defaults export com.apple.universalaccess -` (fakes here).
func TestAppearanceDarwinDefaults(t *testing.T) {
	global := `<plist><dict>
		<key>AppleAccentColor</key><integer>5</integer>
		<key>AppleHighlightColor</key><string>0.968627 0.831373 1.000000 Purple</string>
		<key>AppleInterfaceStyle</key><string>Dark</string>
		<key>AppleShowScrollBars</key><string>WhenScrolling</string>
		<key>NSTableViewDefaultSizeMode</key><integer>3</integer>
	</dict></plist>`
	access := `<plist><dict><key>reduceTransparency</key><true/><key>increaseContrast</key><false/></dict></plist>`
	for _, readable := range []bool{true, false} {
		fr := &fakeRun{resp: func(name string, args []string) ([]byte, error) {
			if name != "defaults" || len(args) < 2 {
				return nil, errors.New("unexpected command")
			}
			switch args[1] {
			case "-g":
				return []byte(global), nil
			case "com.apple.universalaccess":
				if readable {
					return []byte(access), nil
				}
				return nil, errors.New("Could not export domain com.apple.universalaccess")
			}
			return nil, errors.New("Domain com.apple.finder does not exist")
		}}
		s := NewService(Options{Home: t.TempDir(), GOOS: "darwin", Run: fr.run})
		p, warns := s.Prefs(context.Background())
		a := p.Appearance
		if a.Accent != "purple" || a.Highlight != "#F7D4FF" || a.HighlightName != "Purple" || !a.Dark || a.ScrollBars != "scrolling" {
			t.Errorf("readable=%v: %+v", readable, a)
		}
		if a.ReduceTransparency != readable || a.IncreaseContrast {
			t.Errorf("readable=%v: accessibility %+v", readable, a)
		}
		if p.SidebarSize != "large" {
			t.Errorf("sidebar size lost: %q", p.SidebarSize)
		}
		// A protected accessibility domain is normal: no warning for the owner.
		for _, w := range warns {
			if strings.Contains(w, "universalaccess") {
				t.Errorf("readable=%v: warning %q", readable, w)
			}
		}
	}
}

// Off macOS nothing is read: the defaults.
func TestAppearanceOffDarwin(t *testing.T) {
	fr := &fakeRun{resp: func(string, []string) ([]byte, error) { return nil, errors.New("must not run") }}
	s := NewService(Options{Home: t.TempDir(), GOOS: "linux", Run: fr.run})
	if p, _ := s.Prefs(context.Background()); p.Appearance != DefaultAppearance() {
		t.Fatalf("%+v", p.Appearance)
	}
}

// --test mode: the fixture may give the raw domains or the normalized
// "appearance" object; values that are not valid are ignored.
func TestAppearanceTestFixture(t *testing.T) {
	def := DefaultAppearance()
	with := func(f func(*Appearance)) Appearance { a := def; f(&a); return a }
	cases := map[string]Appearance{
		`{}`: def,
		`{"NSGlobalDomain":{"AppleAccentColor":-1,"AppleInterfaceStyle":"Dark"}}`: with(func(a *Appearance) { a.Accent, a.Dark = "graphite", true }),
		`{"com.apple.universalaccess":{"increaseContrast":true}}`:                 with(func(a *Appearance) { a.IncreaseContrast = true }),
		`{"appearance":{"accent":"pink","highlight":"#ffaa00","highlightName":"Other","scrollBars":"always","scrollClick":"spot","wallpaperTinting":false,"reduceTransparency":true,"dark":true}}`: with(func(a *Appearance) {
			a.Accent, a.Highlight, a.HighlightName, a.ScrollBars, a.ScrollClick = "pink", "#FFAA00", "Other", "always", "spot"
			a.WallpaperTinting, a.ReduceTransparency, a.Dark = false, true, true
		}),
		`{"appearance":{"accent":"teal","highlight":"red","scrollBars":"never","scrollClick":"x","dark":"yes"}}`: def,
		`{"NSGlobalDomain":{"AppleAccentColor":5},"appearance":{"accent":"green"}}`:                              with(func(a *Appearance) { a.Accent = "green" }),
	}
	for body, want := range cases {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "finder-prefs.json"), []byte(body), 0o644)
		s := NewService(Options{Home: "/h", TestDir: dir})
		if p, _ := s.Prefs(context.Background()); p.Appearance != want {
			t.Errorf("%s:\n got %+v\nwant %+v", body, p.Appearance, want)
		}
	}
}

// The JSON the page reads (GET /api/finder → prefs.appearance).
func TestAppearanceJSON(t *testing.T) {
	b, _ := json.Marshal(DefaultPrefs("/h"))
	var m map[string]any
	json.Unmarshal(b, &m)
	a, _ := m["appearance"].(map[string]any)
	for _, k := range []string{"dark", "auto", "accent", "scrollBars", "scrollClick", "wallpaperTinting", "reduceTransparency", "increaseContrast", "reduceMotion", "differentiateWithoutColor"} {
		if _, ok := a[k]; !ok {
			t.Errorf("appearance.%s missing in %s", k, b)
		}
	}
	if a["accent"] != "multicolor" || a["scrollBars"] != "automatic" {
		t.Errorf("%v", a)
	}
}
