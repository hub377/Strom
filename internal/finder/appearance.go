package finder

// System Settings › Appearance and Accessibility › Display, as far as the
// global defaults domain (and, where macOS lets Strom read it, the
// com.apple.universalaccess domain) tell them. Read with the other Finder
// settings (`defaults export -g -`) and sent to the page in GET /api/finder →
// prefs.appearance; web/static/system.js turns it into the colour tokens and
// attributes of the page (DESIGN 11.3).

import (
	"fmt"
	"strconv"
	"strings"
)

// Appearance is what a native app takes from System Settings › Appearance.
type Appearance struct {
	// Dark: AppleInterfaceStyle is "Dark" (the Mac shows Dark right now).
	Dark bool `json:"dark"`
	// Auto: AppleInterfaceStyleSwitchesAutomatically (Appearance: Auto).
	Auto bool `json:"auto"`
	// Accent is the accent colour (AppleAccentColor): multicolor (the key is
	// missing: each app's own colour, blue for Strom), graphite, red, orange,
	// yellow, green, blue, purple or pink.
	Accent string `json:"accent"`
	// Highlight is the highlight colour for selected text
	// (AppleHighlightColor "r g b Name") as #RRGGBB, "" when it follows the
	// accent colour; HighlightName is its name in the setting ("Purple",
	// "Other", "" when unknown).
	Highlight     string `json:"highlight,omitempty"`
	HighlightName string `json:"highlightName,omitempty"`
	// ScrollBars is "Show scroll bars" (AppleShowScrollBars): automatic
	// (based on mouse or trackpad), scrolling (when scrolling) or always.
	ScrollBars string `json:"scrollBars"`
	// ScrollClick is "Click in the scroll bar to"
	// (AppleScrollerPagingBehavior): page (jump to the next page) or spot
	// (jump to the spot that's clicked).
	ScrollClick string `json:"scrollClick"`
	// WallpaperTinting is "Allow wallpaper tinting in windows"
	// (AppleReduceDesktopTinting, inverted).
	WallpaperTinting bool `json:"wallpaperTinting"`
	// Accessibility › Display (com.apple.universalaccess). macOS protects
	// that domain, so these stay false when Strom may not read it; the
	// window then knows them from AppKit and the page from its media
	// queries.
	ReduceTransparency        bool `json:"reduceTransparency"`
	IncreaseContrast          bool `json:"increaseContrast"`
	ReduceMotion              bool `json:"reduceMotion"`
	DifferentiateWithoutColor bool `json:"differentiateWithoutColor"`
}

// DefaultAppearance is macOS as installed: Light, Multicolour, scroll bars
// shown automatically, a click in the scroll bar pages, wallpaper tinting on.
func DefaultAppearance() Appearance {
	return Appearance{Accent: "multicolor", ScrollBars: "automatic", ScrollClick: "page", WallpaperTinting: true}
}

// Accents are the values of Appearance.Accent; AppleAccentColor -1 … 6 are
// Accents[1:] in order.
var Accents = []string{"multicolor", "graphite", "red", "orange", "yellow", "green", "blue", "purple", "pink"}

// ScrollBarModes are the values of Appearance.ScrollBars.
var ScrollBarModes = []string{"automatic", "scrolling", "always"}

func oneOf(s string, list []string) bool {
	for _, v := range list {
		if s == v {
			return true
		}
	}
	return false
}

// intPref reads an integer default (an integer, a whole real, or a string
// from older exports).
func intPref(v any) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case int:
		return int64(x), true
	case float64:
		if x != float64(int64(x)) {
			return 0, false
		}
		return int64(x), true
	case string:
		i, err := strconv.Atoi(strings.TrimSpace(x))
		if err != nil {
			return 0, false
		}
		return int64(i), true
	}
	return 0, false
}

// accentName maps AppleAccentColor (-1 graphite, 0 red, 1 orange, 2 yellow,
// 3 green, 4 blue, 5 purple, 6 pink) to an Accents value; ok is false for
// anything else, which leaves multicolor.
func accentName(v any) (string, bool) {
	n, ok := intPref(v)
	if !ok || n < -1 || n > 6 {
		return "", false
	}
	return Accents[n+2], true
}

// highlightColor parses AppleHighlightColor: three components 0…1 and,
// usually, a name ("0.968627 0.831373 1.000000 Purple"). ok is false when
// the value is not such a colour.
func highlightColor(v any) (hex, name string, ok bool) {
	s, isStr := v.(string)
	if !isStr {
		return "", "", false
	}
	f := strings.Fields(s)
	if len(f) < 3 {
		return "", "", false
	}
	var c [3]int
	for i := 0; i < 3; i++ {
		x, err := strconv.ParseFloat(f[i], 64)
		if err != nil || x != x || x < 0 || x > 1 {
			return "", "", false
		}
		c[i] = int(x*255 + 0.5)
	}
	if len(f) > 3 {
		name = strings.Join(f[3:], " ")
		if len(name) > 40 {
			name = name[:40]
		}
	}
	return fmt.Sprintf("#%02X%02X%02X", c[0], c[1], c[2]), name, true
}

// scrollBarMode maps AppleShowScrollBars (Automatic, WhenScrolling, Always).
func scrollBarMode(v any) (string, bool) {
	s, _ := v.(string)
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "automatic":
		return "automatic", true
	case "whenscrolling":
		return "scrolling", true
	case "always":
		return "always", true
	}
	return "", false
}

// NormalizeAppearance maps the raw global domain and the accessibility
// domain (either may be nil) to Appearance.
func NormalizeAppearance(global, access map[string]any) Appearance {
	a := DefaultAppearance()
	if s, ok := global["AppleInterfaceStyle"].(string); ok {
		a.Dark = strings.EqualFold(strings.TrimSpace(s), "dark")
	}
	setBool := func(dst *bool, m map[string]any, key string) {
		if v, present := m[key]; present && v != nil {
			if b, ok := boolPref(v); ok {
				*dst = b
			}
		}
	}
	setBool(&a.Auto, global, "AppleInterfaceStyleSwitchesAutomatically")
	if v, ok := accentName(global["AppleAccentColor"]); ok {
		a.Accent = v
	}
	if hex, name, ok := highlightColor(global["AppleHighlightColor"]); ok {
		a.Highlight, a.HighlightName = hex, name
	}
	if v, ok := scrollBarMode(global["AppleShowScrollBars"]); ok {
		a.ScrollBars = v
	}
	spot := false
	setBool(&spot, global, "AppleScrollerPagingBehavior")
	if spot {
		a.ScrollClick = "spot"
	}
	reduceTint := false
	setBool(&reduceTint, global, "AppleReduceDesktopTinting")
	a.WallpaperTinting = !reduceTint
	setBool(&a.ReduceTransparency, access, "reduceTransparency")
	setBool(&a.IncreaseContrast, access, "increaseContrast")
	setBool(&a.ReduceMotion, access, "reduceMotion")
	setBool(&a.DifferentiateWithoutColor, access, "differentiateWithoutColor")
	return a
}

// validHex reports whether s is #RRGGBB.
func validHex(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for _, c := range s[1:] {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

// applyAppearanceOverlay applies normalized keys present in m (the
// "appearance" object of finder-prefs.json in --test mode) on top of a.
// Values that are not valid are ignored.
func applyAppearanceOverlay(a *Appearance, m map[string]any) {
	b := func(dst *bool, key string) {
		if v, ok := m[key].(bool); ok {
			*dst = v
		}
	}
	b(&a.Dark, "dark")
	b(&a.Auto, "auto")
	if v, ok := m["accent"].(string); ok && oneOf(v, Accents) {
		a.Accent = v
	}
	if v, ok := m["highlight"].(string); ok && (v == "" || validHex(v)) {
		a.Highlight = strings.ToUpper(v)
		if v == "" {
			a.HighlightName = ""
		}
	}
	if v, ok := m["highlightName"].(string); ok && len(v) <= 40 {
		a.HighlightName = v
	}
	if v, ok := m["scrollBars"].(string); ok && oneOf(v, ScrollBarModes) {
		a.ScrollBars = v
	}
	if v, ok := m["scrollClick"].(string); ok && (v == "page" || v == "spot") {
		a.ScrollClick = v
	}
	b(&a.WallpaperTinting, "wallpaperTinting")
	b(&a.ReduceTransparency, "reduceTransparency")
	b(&a.IncreaseContrast, "increaseContrast")
	b(&a.ReduceMotion, "reduceMotion")
	b(&a.DifferentiateWithoutColor, "differentiateWithoutColor")
}
