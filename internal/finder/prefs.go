package finder

// Finder preferences, read through `defaults export com.apple.finder -` and
// `defaults export -g -` (cfprefsd-aware; the plist files are never read or
// written directly) and normalized to Strom's JSON shape.

import (
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
)

// Prefs is the normalized subset of Finder settings (DESIGN 11.2).
type Prefs struct {
	ShowAllFiles      bool `json:"showAllFiles"`
	ShowAllExtensions bool `json:"showAllExtensions"`
	// NewWindowTarget: home|desktop|documents|computer|path|recents|icloud
	NewWindowTarget string `json:"newWindowTarget"`
	// NewWindowPath is the folder new Finder windows show ("" for
	// computer/recents, or when unknown).
	NewWindowPath          string `json:"newWindowPath"`
	PreferredView          string `json:"preferredView"` // list|icons|column|gallery
	FoldersFirst           bool   `json:"foldersFirst"`
	ExtensionChangeWarning bool   `json:"extensionChangeWarning"`
	RemoveOldTrashItems    bool   `json:"removeOldTrashItems"`
	WarnOnEmptyTrash       bool   `json:"warnOnEmptyTrash"`
	ShowDevices            bool   `json:"showDevices"`
	// SidebarSize is System Settings › Appearance › Sidebar icon size
	// (NSGlobalDomain NSTableViewDefaultSizeMode 1/2/3): small|medium|large.
	// Finder's sidebar follows it, and so does Strom's (DESIGN 11.2).
	SidebarSize string `json:"sidebarSize"`
	// MacOSMajor is the macOS major version (26 for macOS 26), 0 when
	// unknown or off macOS. macOS 26 changed the sidebar's metrics (larger
	// rows and symbols at the same text size), so the page needs both.
	MacOSMajor int `json:"macOSMajor,omitempty"`
	// Appearance is System Settings › Appearance (accent and highlight
	// colour, Light/Dark, scroll bars) and Accessibility › Display, which
	// the page follows as native apps do (appearance.go, DESIGN 11.3).
	Appearance Appearance `json:"appearance"`
}

// DefaultPrefs are macOS's defaults when a key is absent.
func DefaultPrefs(home string) Prefs {
	return Prefs{
		NewWindowTarget:        "recents",
		PreferredView:          "icons",
		ExtensionChangeWarning: true,
		WarnOnEmptyTrash:       true,
		ShowDevices:            true,
		SidebarSize:            "medium",
		Appearance:             DefaultAppearance(),
	}
}

// SidebarSizes are the values of Prefs.SidebarSize, in the order of
// NSTableViewDefaultSizeMode 1, 2, 3.
var SidebarSizes = []string{"small", "medium", "large"}

// sidebarSize maps NSTableViewDefaultSizeMode (1 small, 2 medium, 3 large;
// an integer, or a string from older exports) to a SidebarSizes value. ok is
// false for anything else, which leaves macOS's default (medium).
func sidebarSize(v any) (string, bool) {
	var n int64
	switch x := v.(type) {
	case int64:
		n = x
	case int:
		n = int64(x)
	case float64:
		if x != float64(int64(x)) {
			return "", false
		}
		n = int64(x)
	case string:
		i, err := strconv.Atoi(strings.TrimSpace(x))
		if err != nil {
			return "", false
		}
		n = int64(i)
	default:
		return "", false
	}
	if n < 1 || n > 3 {
		return "", false
	}
	return SidebarSizes[n-1], true
}

// validSidebarSize reports whether s is one of SidebarSizes.
func validSidebarSize(s string) bool {
	for _, v := range SidebarSizes {
		if s == v {
			return true
		}
	}
	return false
}

// boolPref interprets the many spellings defaults uses for booleans.
func boolPref(v any) (bool, bool) {
	switch x := v.(type) {
	case bool:
		return x, true
	case int64:
		return x != 0, true
	case float64:
		return x != 0, true
	case string:
		switch strings.ToLower(strings.TrimSpace(x)) {
		case "1", "yes", "true", "on":
			return true, true
		case "0", "no", "false", "off", "":
			return false, true
		}
		if n, err := strconv.Atoi(x); err == nil {
			return n != 0, true
		}
	}
	return false, false
}

// NormalizePrefs maps raw domain dictionaries (com.apple.finder and
// NSGlobalDomain, either may be nil) to Prefs. The accessibility domain is
// not known here: Appearance's accessibility switches stay off (see
// NormalizePrefsAccess).
func NormalizePrefs(finder, global map[string]any, home string) Prefs {
	return NormalizePrefsAccess(finder, global, nil, home)
}

// NormalizePrefsAccess is NormalizePrefs with the com.apple.universalaccess
// domain (nil when it cannot be read) for Appearance.
func NormalizePrefsAccess(finder, global, access map[string]any, home string) Prefs {
	p := DefaultPrefs(home)
	p.Appearance = NormalizeAppearance(global, access)
	setBool := func(dst *bool, m map[string]any, key string) {
		if m == nil {
			return
		}
		if b, ok := boolPref(m[key]); ok && m[key] != nil {
			*dst = b
		}
	}
	setBool(&p.ShowAllFiles, finder, "AppleShowAllFiles")
	setBool(&p.ShowAllExtensions, global, "AppleShowAllExtensions")
	setBool(&p.FoldersFirst, finder, "_FXSortFoldersFirst")
	setBool(&p.ExtensionChangeWarning, finder, "FXEnableExtensionChangeWarning")
	setBool(&p.RemoveOldTrashItems, finder, "FXRemoveOldTrashItems")
	setBool(&p.WarnOnEmptyTrash, finder, "WarnOnEmptyTrash")
	setBool(&p.ShowDevices, finder, "SidebarDevicesSectionDisclosedState")
	if v, ok := sidebarSize(global["NSTableViewDefaultSizeMode"]); ok {
		p.SidebarSize = v
	}

	if s, ok := finder["FXPreferredViewStyle"].(string); ok {
		switch s {
		case "Nlsv":
			p.PreferredView = "list"
		case "icnv":
			p.PreferredView = "icons"
		case "clmv":
			p.PreferredView = "column"
		case "glyv", "Flwv":
			p.PreferredView = "gallery"
		}
	}

	target, _ := finder["NewWindowTarget"].(string)
	tpath, _ := finder["NewWindowTargetPath"].(string)
	switch target {
	case "PfHm":
		p.NewWindowTarget, p.NewWindowPath = "home", home
	case "PfDe":
		p.NewWindowTarget, p.NewWindowPath = "desktop", filepath.Join(home, "Desktop")
	case "PfDo":
		p.NewWindowTarget, p.NewWindowPath = "documents", filepath.Join(home, "Documents")
	case "PfCm":
		p.NewWindowTarget = "computer"
	case "PfAF":
		p.NewWindowTarget = "recents"
	case "PfID":
		p.NewWindowTarget, p.NewWindowPath = "icloud", iCloudDrivePath(home)
	case "PfVo":
		p.NewWindowTarget, p.NewWindowPath = "path", "/"
		if tp := targetPath(tpath); tp != "" {
			p.NewWindowPath = tp
		}
	case "PfLo":
		p.NewWindowTarget, p.NewWindowPath = "path", targetPath(tpath)
		if p.NewWindowPath == "" {
			p.NewWindowTarget, p.NewWindowPath = "home", home
		}
	}
	return p
}

// targetPath converts NewWindowTargetPath ("file:///Users/h/x/" or a plain
// path) into a POSIX path.
func targetPath(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "/") {
		return filepath.Clean(s)
	}
	if u, err := url.Parse(s); err == nil && u.Scheme == "file" {
		if u.Path == "" {
			return ""
		}
		return filepath.Clean(u.Path)
	}
	return ""
}

// StartFolder returns the folder Strom should open for a new window
// according to p: NewWindowPath, or home for computer/recents/unknown.
func (p Prefs) StartFolder(home string) string {
	if p.NewWindowPath != "" {
		return p.NewWindowPath
	}
	return home
}

// applyPrefsOverlay applies normalized keys present in m (finder-prefs.json
// in --test mode) on top of p.
func applyPrefsOverlay(p *Prefs, m map[string]any) {
	b := func(dst *bool, key string) {
		if v, ok := m[key].(bool); ok {
			*dst = v
		}
	}
	s := func(dst *string, key string) {
		if v, ok := m[key].(string); ok {
			*dst = v
		}
	}
	b(&p.ShowAllFiles, "showAllFiles")
	b(&p.ShowAllExtensions, "showAllExtensions")
	s(&p.NewWindowTarget, "newWindowTarget")
	s(&p.NewWindowPath, "newWindowPath")
	s(&p.PreferredView, "preferredView")
	b(&p.FoldersFirst, "foldersFirst")
	b(&p.ExtensionChangeWarning, "extensionChangeWarning")
	b(&p.RemoveOldTrashItems, "removeOldTrashItems")
	b(&p.WarnOnEmptyTrash, "warnOnEmptyTrash")
	b(&p.ShowDevices, "showDevices")
	if v, ok := m["sidebarSize"].(string); ok && validSidebarSize(v) {
		p.SidebarSize = v
	}
	if v, ok := m["macOSMajor"].(float64); ok && v >= 0 && v < 1000 && v == float64(int(v)) {
		p.MacOSMajor = int(v)
	}
	if v, ok := m["appearance"].(map[string]any); ok {
		applyAppearanceOverlay(&p.Appearance, v)
	}
}

// systemVersionFile is where macOS keeps its version (a variable for tests).
var systemVersionFile = "/System/Library/CoreServices/SystemVersion.plist"

// MacOSMajor returns the major version from a SystemVersion.plist
// (ProductVersion "26.1" → 26), 0 when it cannot be told.
func MacOSMajor(plist []byte) int {
	pl, err := ParsePlist(plist)
	if err != nil {
		return 0
	}
	m, _ := pl.(map[string]any)
	v, _ := m["ProductVersion"].(string)
	major, _, _ := strings.Cut(strings.TrimSpace(v), ".")
	n, err := strconv.Atoi(major)
	if err != nil || n < 0 || n > 999 {
		return 0
	}
	return n
}
