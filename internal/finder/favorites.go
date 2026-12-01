package finder

// Finder sidebar Favorites (DESIGN 11.2, revised by 12).
//
// Source: ~/Library/Application Support/com.apple.sharedfilelist/
// com.apple.LSSharedFileList.FavoriteItems.sfl3 (macOS 14+) or .sfl2.
// The file is an NSKeyedArchiver binary plist whose root dictionary holds
// "items": an array of dictionaries with (as reported by public
// reverse-engineering — validate on a real Mac):
//
//	"Bookmark"             NSData  Apple bookmark data (see bookmark.go)
//	"Name"                 NSString (often missing; then the bookmark's
//	                       display name or the last path component is used)
//	"uuid"                 NSString
//	"visibility"           NSNumber
//	"CustomItemProperties" NSDictionary, e.g.
//	                       com.apple.LSSharedFileList.ItemIsHidden = true
//
// Older SFLListItem objects ("name", "URL", "bookmark") are accepted too.
// The file belongs to sharedfilelistd: Strom only ever reads it.

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Favorite is one Finder sidebar favorite in Finder's order.
type Favorite struct {
	Name string `json:"name"`
	Path string `json:"path"`
	// Kind is "folder", "volume" or "special" (no navigable path, or a
	// location that is not a plain folder, e.g. AirDrop, Recents).
	Kind string `json:"kind"`
	// Special identifies well-known locations: for kind "special" it is
	// airdrop|recents|icloud|network|<scheme>; for folders it is an icon
	// hint: applications|desktop|documents|downloads|home|movies|music|
	// pictures|icloud.
	Special string `json:"special,omitempty"`
}

// sfl file names (relative to the home directory).
const (
	sflDir  = "Library/Application Support/com.apple.sharedfilelist"
	sfl3    = "com.apple.LSSharedFileList.FavoriteItems.sfl3"
	sfl2    = "com.apple.LSSharedFileList.FavoriteItems.sfl2"
	recents = "myDocuments.cannedSearch"
)

// FavoritesFile returns the favorites file to read below home: .sfl3 if it
// exists, else .sfl2 (returned even when missing).
func FavoritesFile(home string) string {
	p3 := filepath.Join(home, sflDir, sfl3)
	if _, err := os.Stat(p3); err == nil {
		return p3
	}
	// a newer format (e.g. .sfl4 on a future macOS) — same NSKeyedArchiver
	// container so far; the newest version present wins
	if m, _ := filepath.Glob(filepath.Join(home, sflDir, "com.apple.LSSharedFileList.FavoriteItems.sfl*")); len(m) > 0 {
		best, bestN := "", -1
		for _, f := range m {
			n := 0
			fmt.Sscanf(strings.TrimPrefix(filepath.Ext(f), ".sfl"), "%d", &n)
			if n > bestN && n != 2 {
				best, bestN = f, n
			}
		}
		if best != "" && bestN > 3 {
			return best
		}
	}
	return filepath.Join(home, sflDir, sfl2)
}

// iCloudDrivePath is the local folder of iCloud Drive.
func iCloudDrivePath(home string) string {
	return filepath.Join(home, "Library", "Mobile Documents", "com~apple~CloudDocs")
}

// rawFavorite is an item as stored, before classification.
type rawFavorite struct {
	Name   string
	Path   string // POSIX path (from bookmark or file URL)
	URL    string // non-file URL, if any
	Hidden bool
}

// ParseFavorites decodes an .sfl2/.sfl3 file. Items that cannot be decoded
// are skipped with a warning; an error is returned only when the file as a
// whole is unreadable.
func ParseFavorites(data []byte, home string) ([]Favorite, []string, error) {
	raws, warns, err := parseRawFavorites(data)
	if err != nil {
		return nil, nil, err
	}
	return classifyAll(raws, home), warns, nil
}

func parseRawFavorites(data []byte) ([]rawFavorite, []string, error) {
	pl, err := ParsePlist(data)
	if err != nil {
		return nil, nil, fmt.Errorf("favorites: %w", err)
	}
	root, err := DecodeKeyedArchive(pl)
	if err != nil {
		return nil, nil, fmt.Errorf("favorites: %w", err)
	}
	items, ok := field(root, "items").([]any)
	if !ok {
		return nil, nil, errors.New("favorites: no item list in the archive")
	}
	var out []rawFavorite
	var warns []string
	for i, it := range items {
		rf, err := rawFromItem(it)
		if err != nil {
			warns = append(warns, fmt.Sprintf("Skipped Finder favorite #%d: %v", i+1, err))
			continue
		}
		out = append(out, rf)
	}
	return out, warns, nil
}

// field reads key from a dictionary or an archived object.
func field(o any, keys ...string) any {
	for _, k := range keys {
		switch x := o.(type) {
		case map[string]any:
			if v, ok := x[k]; ok && v != nil {
				return v
			}
		case *ArchivedObject:
			if v, ok := x.Fields[k]; ok && v != nil {
				return v
			}
		}
	}
	return nil
}

func truthy(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case int64:
		return x != 0
	case float64:
		return x != 0
	case string:
		switch strings.ToLower(x) {
		case "1", "yes", "true":
			return true
		}
	}
	return false
}

func rawFromItem(it any) (rawFavorite, error) {
	var rf rawFavorite
	switch it.(type) {
	case map[string]any, *ArchivedObject:
	default:
		return rf, fmt.Errorf("unexpected item type %T", it)
	}
	rf.Name, _ = field(it, "Name", "name").(string)
	if props := field(it, "CustomItemProperties"); props != nil {
		rf.Hidden = truthy(field(props, "com.apple.LSSharedFileList.ItemIsHidden"))
	}
	itemURL, _ := field(it, "URL", "url").(string)
	var bmErr error
	if data, ok := field(it, "Bookmark", "bookmark").([]byte); ok {
		bm, err := ParseBookmark(data)
		if err == nil {
			rf.Path = bm.Path
			if bm.URL != "" && itemURL == "" {
				itemURL = bm.URL
			}
			if rf.Name == "" {
				rf.Name = bm.DisplayName
			}
			if rf.Path == "/" && rf.Name == "" {
				rf.Name = bm.VolumeName
			}
		} else {
			bmErr = err
		}
	}
	if rf.Path == "" && itemURL != "" {
		if p := fileURLPath(itemURL); p != "" {
			rf.Path = p
		} else if !strings.HasPrefix(itemURL, "file:") {
			rf.URL = itemURL
		}
	}
	if rf.Path == "" && rf.URL == "" {
		if bmErr != nil {
			return rf, fmt.Errorf("undecodable bookmark (%v)", bmErr)
		}
		return rf, errors.New("no bookmark or URL")
	}
	return rf, nil
}

var specialNames = map[string]string{
	"airdrop": "AirDrop",
	"recents": "Recents",
	"icloud":  "iCloud Drive",
	"network": "Network",
}

func classifyAll(raws []rawFavorite, home string) []Favorite {
	out := []Favorite{}
	for _, r := range raws {
		if r.Hidden {
			continue
		}
		out = append(out, classify(r, home))
	}
	return out
}

func classify(r rawFavorite, home string) Favorite {
	f := Favorite{Name: r.Name, Path: r.Path}
	if r.URL != "" {
		f.Kind = "special"
		low := strings.ToLower(r.URL)
		switch {
		case strings.HasPrefix(low, "nwnode://domain-airdrop"):
			f.Special = "airdrop"
		case strings.HasPrefix(low, "x-apple-finder:icloud"):
			f.Special = "icloud"
			if fi, err := os.Stat(iCloudDrivePath(home)); err == nil && fi.IsDir() {
				f.Path = iCloudDrivePath(home)
			}
		case strings.HasPrefix(low, "x-apple-finder:recents"), strings.Contains(low, recents):
			f.Special = "recents"
		case strings.HasPrefix(low, "nwnode:"):
			f.Special = "network"
		case strings.HasPrefix(low, "x-apple-finder:"):
			f.Special = strings.Trim(strings.TrimPrefix(low, "x-apple-finder:"), "/")
		default:
			if i := strings.Index(low, ":"); i > 0 {
				f.Special = low[:i]
			} else {
				f.Special = "unknown"
			}
		}
		if f.Name == "" {
			f.Name = specialNames[f.Special]
		}
		if f.Name == "" {
			f.Name = r.URL
		}
		return f
	}
	p := path.Clean(r.Path)
	f.Path = p
	switch {
	case strings.HasSuffix(strings.TrimRight(p, "/"), recents) || strings.HasSuffix(p, ".cannedSearch"):
		f.Kind, f.Special, f.Path = "special", "recents", ""
		if f.Name == "" || strings.HasSuffix(f.Name, ".cannedSearch") {
			f.Name = specialNames["recents"]
		}
		return f
	case p == "/" || (strings.HasPrefix(p, "/Volumes/") && strings.Count(p, "/") == 2):
		f.Kind = "volume"
	default:
		f.Kind = "folder"
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			f.Kind = "file"
		}
		f.Special = folderHint(p, home)
	}
	if f.Name == "" {
		if p == "/" {
			f.Name = "Macintosh HD"
		} else {
			f.Name = path.Base(p)
		}
	}
	return f
}

// folderHint returns an icon hint for well-known folders.
func folderHint(p, home string) string {
	if p == "/Applications" || p == "/System/Applications" {
		return "applications"
	}
	if p == iCloudDrivePath(home) {
		return "icloud"
	}
	if home != "" && p == path.Clean(home) {
		return "home"
	}
	if home != "" && path.Dir(p) == path.Clean(home) {
		switch path.Base(p) {
		case "Desktop", "Documents", "Downloads", "Movies", "Music", "Pictures":
			return strings.ToLower(path.Base(p))
		case "Applications":
			return "applications"
		}
	}
	return ""
}

// ---------------------------------------------------------------- fixtures

// FixtureItem describes one favorite for BuildFavoritesSFL.
type FixtureItem struct {
	Name    string // stored as "Name" when non-empty
	Path    string // bookmark path ("" for URL-only items)
	URL     string // URL-only bookmark (nwnode://domain-AirDrop, x-apple-finder:icloud, ...)
	Hidden  bool   // CustomItemProperties ItemIsHidden
	RawData []byte // if set, stored as the bookmark verbatim (corrupt-item tests)
}

// BuildFavoritesSFL encodes items as an .sfl3-style NSKeyedArchiver binary
// plist. Used for tests and the --test mode fixtures only.
func BuildFavoritesSFL(items []FixtureItem) ([]byte, error) {
	k := NewKeyedArchiver()
	arr := make([]any, 0, len(items))
	for i, it := range items {
		d := &Dict{}
		var bm []byte
		switch {
		case it.RawData != nil:
			bm = it.RawData
		default:
			spec := BookmarkSpec{Path: it.Path, URL: it.URL}
			if it.Path == "/" {
				spec.VolumeIsRoot, spec.VolumePath, spec.VolumeName = true, "/", "Macintosh HD"
			} else if it.Path != "" {
				spec.VolumePath, spec.VolumeName = "/", "Macintosh HD"
			}
			bm = BuildBookmark(spec)
		}
		d.Set("Bookmark", bm)
		props := &Dict{}
		if it.Hidden {
			props.Set("com.apple.LSSharedFileList.ItemIsHidden", true)
		}
		d.Set("CustomItemProperties", props)
		if it.Name != "" {
			d.Set("Name", it.Name)
		}
		var u UUIDBytes
		u[0], u[15] = byte(i>>8), byte(i)
		u[6] = 0x40
		d.Set("uuid", formatUUID(u[:]))
		d.Set("visibility", int64(0))
		arr = append(arr, d)
	}
	root := &Dict{}
	root.Set("items", arr)
	props := &Dict{}
	props.Set("com.apple.LSSharedFileList.ForceTemplateIcons", false)
	root.Set("properties", props)
	return MarshalBplist(k.Archive(k.Encode(root)))
}
