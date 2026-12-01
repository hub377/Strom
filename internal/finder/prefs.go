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
}

// DefaultPrefs are macOS's defaults when a key is absent.
func DefaultPrefs(home string) Prefs {
	return Prefs{
		NewWindowTarget:        "recents",
		PreferredView:          "icons",
		ExtensionChangeWarning: true,
		WarnOnEmptyTrash:       true,
		ShowDevices:            true,
	}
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
// NSGlobalDomain, either may be nil) to Prefs.
func NormalizePrefs(finder, global map[string]any, home string) Prefs {
	p := DefaultPrefs(home)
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
}
