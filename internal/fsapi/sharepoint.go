package fsapi

// SharePoint through OneDrive (AD-10 first part, E8; DESIGN §15.3). No
// sign-in, no network: Strom learns which SharePoint library sits in which
// local folder from what OneDrive already keeps on this Mac.
//
//   * Roots: the OneDrive File Provider folders in ~/Library/CloudStorage
//     (OneDrive-<Tenant>, OneDrive-SharedLibraries-<Tenant>). Only that
//     folder is listed (like the Cloud section).
//   * OneDrive's sync settings, read only and bounded (size and count caps,
//     a deadline), and only the plain text files:
//       ~/Library/Application Support/OneDrive/settings/Business<N>/
//         global.ini            cid = <cid>
//         <cid>.ini             libraryScope / libraryFolder / AddedScope lines
//         ClientPolicy*.ini     DavUrlNamespace (the library's address), SiteTitle, SiteID, WebID, IrmLibraryId
//     The Mac App Store build keeps the same files under
//     ~/Library/Containers/com.microsoft.OneDrive-mac/Data/Library/Application Support/OneDrive/settings/;
//     macOS may ask before one app reads another app's container, so that
//     copy is read only after the person opened "Open SharePoint link…".
//     The files are UTF-16LE (with or without a byte order mark) or UTF-8.
//   * When the settings do not say: the "<Site> - <Library>" names of the
//     folders in the SharedLibraries root (listed only on request: scan).
//     Such a match is never certain and is shown as uncertain; Strom then
//     offers no SharePoint address for it.
//
// Cloud-only files are never read (AD-6): only folder listings of the
// provider roots (on request) and lstat calls on the path a pasted link
// names. Agents never see any of this: the routes are closed to them.
//
// GET  /api/sharepoint[?scan=1]   → spState
// POST /api/sharepoint/resolve {"url": "<link>"} → spResolveResp

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf16"
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		get("/api/sharepoint", a.sharePointHandler)
		post("/api/sharepoint/resolve", a.sharePointResolveHandler)
	})
}

// Bounds: OneDrive's own files are small; anything bigger is not theirs.
const (
	spMaxIniBytes     = 2 << 20 // <cid>.ini
	spMaxPolicyBytes  = 256 << 10
	spMaxPolicies     = 400 // ClientPolicy*.ini per account
	spMaxAccounts     = 12  // Business1…
	spMaxRootEntries  = 1000
	spMaxLibraries    = 2000
	spMaxPathSegments = 64
)

// spDeadline bounds every pass over the disk (a variable for tests).
var spDeadline = 3 * time.Second

// spScanTTL is how long the result of a scan is reused.
var spScanTTL = 10 * time.Minute

// spLibrary is one SharePoint place that is a folder on this Mac.
type spLibrary struct {
	Path string `json:"path"`          // the local folder
	URL  string `json:"url,omitempty"` // its web address (escaped); "" when not known
	// Site and Library are display names ("Project Alpha", "Documents").
	Site    string `json:"site,omitempty"`
	Library string `json:"library,omitempty"`
	Tenant  string `json:"tenant,omitempty"`
	// Kind: onedrive (the account's own OneDrive), library (a synced
	// library), shortcut (Add shortcut to My files), folder (one folder of a
	// library synced on its own).
	Kind string `json:"kind"`
	// Source: settings (OneDrive's sync settings) or name (folder name only).
	Source string `json:"source"`
	// Certain is set when both the folder and the address come from
	// OneDrive's settings (and the folder was found where they say).
	Certain bool `json:"certain"`
	// Note says why a library is not certain.
	Note string `json:"note,omitempty"`

	lnk *spLink // URL parsed, for matching
}

// spRoot is a OneDrive File Provider root in ~/Library/CloudStorage.
type spRoot struct {
	Path   string `json:"path"`
	Name   string `json:"name"`
	Kind   string `json:"kind"` // onedrive | shared | personal
	Tenant string `json:"tenant,omitempty"`
}

// spState is what GET /api/sharepoint answers.
type spState struct {
	Roots     []spRoot    `json:"roots"`
	Libraries []spLibrary `json:"libraries"`
	// Settings: read (OneDrive's settings were found and read), none.
	Settings string `json:"settings"`
	// Scanned: the provider roots were listed and shortcuts checked.
	Scanned bool `json:"scanned"`
}

// ---------------------------------------------------------------- settings files

// decodeIniText decodes an OneDrive ini file: UTF-16LE/BE with a byte order
// mark, UTF-16LE without one (detected by its zero bytes), or UTF-8.
func decodeIniText(b []byte) string {
	switch {
	case len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE:
		return decodeUTF16(b[2:], false)
	case len(b) >= 2 && b[0] == 0xFE && b[1] == 0xFF:
		return decodeUTF16(b[2:], true)
	case len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF:
		return string(b[3:])
	case len(b) >= 4 && b[0] != 0 && b[1] == 0 && b[3] == 0:
		return decodeUTF16(b, false)
	}
	return string(b)
}

func decodeUTF16(b []byte, be bool) string {
	u := make([]uint16, len(b)/2)
	for i := range u {
		if be {
			u[i] = uint16(b[2*i])<<8 | uint16(b[2*i+1])
		} else {
			u[i] = uint16(b[2*i+1])<<8 | uint16(b[2*i])
		}
	}
	return string(utf16.Decode(u))
}

// readCapped reads at most limit bytes of a regular file (nil for anything
// else, or a bigger file).
func readCapped(p string, limit int64) []byte {
	fi, err := os.Lstat(p)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > limit {
		return nil
	}
	f, err := os.Open(p)
	if err != nil {
		return nil
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil
	}
	return b
}

// iniLines returns the lines of a decoded ini text.
func iniLines(text string) []string {
	var out []string
	sc := bufio.NewScanner(strings.NewReader(text))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		if l := strings.TrimRight(sc.Text(), "\r\x00"); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// iniKV reads "key = value" lines (keys lower-cased, the first one wins).
func iniKV(text string) map[string]string {
	kv := map[string]string{}
	for _, l := range iniLines(text) {
		k, v, ok := strings.Cut(l, "=")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		if _, dup := kv[k]; !dup && k != "" {
			kv[k] = strings.TrimSpace(v)
		}
	}
	return kv
}

// splitIniLine splits a <cid>.ini line the way OneDrive writes it: the tag,
// "=", then space-separated fields where a quoted field may hold spaces.
// parts[0] is the tag, parts[1] "=", parts[2] the first value.
func splitIniLine(l string) []string {
	tag, rest, ok := strings.Cut(l, " ")
	if !ok {
		return []string{l}
	}
	parts := []string{tag}
	for i := 0; i < len(rest); {
		if rest[i] == ' ' {
			i++
			continue
		}
		if rest[i] == '"' {
			j := strings.IndexByte(rest[i+1:], '"')
			if j < 0 {
				parts = append(parts, rest[i+1:])
				break
			}
			parts = append(parts, rest[i+1:i+1+j])
			i += j + 2
			continue
		}
		j := strings.IndexByte(rest[i:], ' ')
		if j < 0 {
			parts = append(parts, rest[i:])
			break
		}
		parts = append(parts, rest[i:i+j])
		i += j
	}
	return parts
}

func field(p []string, i int) string {
	if i < len(p) {
		return strings.TrimSpace(p[i])
	}
	return ""
}

// normID makes "{5A1B-…}" and "5a1b…" compare equal.
func normID(s string) string {
	return strings.ToLower(strings.NewReplacer("{", "", "}", "", "-", "", " ", "").Replace(s))
}

// odPolicies are the ClientPolicy*.ini files of one account.
type odPolicies struct {
	bySuffix map[string]map[string]string // "" for ClientPolicy.ini, "_<ids>" (lower case) for the others
	byKey    map[string]map[string]string // normID(IrmLibraryId)+normID(SiteID)+normID(WebID)
}

func readPolicies(dir string) odPolicies {
	pol := odPolicies{bySuffix: map[string]map[string]string{}, byKey: map[string]map[string]string{}}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return pol
	}
	n := 0
	for _, e := range entries {
		name := e.Name()
		low := strings.ToLower(name)
		if !strings.HasPrefix(low, "clientpolicy") || !strings.HasSuffix(low, ".ini") || !e.Type().IsRegular() {
			continue
		}
		if n++; n > spMaxPolicies {
			break
		}
		b := readCapped(filepath.Join(dir, name), spMaxPolicyBytes)
		if b == nil {
			continue
		}
		kv := iniKV(decodeIniText(b))
		pol.bySuffix[strings.TrimSuffix(strings.TrimPrefix(low, "clientpolicy"), ".ini")] = kv
		if k := normID(kv["irmlibraryid"]) + normID(kv["siteid"]) + normID(kv["webid"]); k != "" {
			pol.byKey[k] = kv
		}
	}
	return pol
}

// find returns the policy for a library: by file name first (the forms
// OneDrive has used), then by its ids.
func (p odPolicies) find(key []string, suffixes ...string) map[string]string {
	for _, s := range suffixes {
		if kv, ok := p.bySuffix[strings.ToLower(s)]; ok {
			return kv
		}
	}
	k := ""
	for _, id := range key {
		k += normID(id)
	}
	if k != "" {
		return p.byKey[k]
	}
	return nil
}

// libAliases are the default library's address names and their display
// names ("Shared Documents" shows as "Documents").
var libAliases = map[string]string{
	"shareddocuments":       "documents",
	"freigegebenedokumente": "dokumente",
	"documentspartages":     "documents",
	"documentoscompartidos": "documentos",
	"sdilenedokumenty":      "dokumenty",
	"zdieladokumenty":       "dokumenty",
	"gedeeldedocumenten":    "documenten",
	"documenticondivisi":    "documenti",
}

// squash lower-cases s and keeps only letters and digits, so that
// "ProjectAlpha", "Project Alpha" and "project-alpha" compare equal.
func squash(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func libDisplayFromURLName(seg string) string {
	if a, ok := libAliases[squash(seg)]; ok && a != "" {
		return strings.ToUpper(a[:1]) + a[1:]
	}
	return seg
}

// libraryNamesMatch reports whether a library's address name ("Shared
// Documents") and a display name ("Documents") name the same library.
func libraryNamesMatch(urlName, display string) bool {
	u, d := squash(urlName), squash(display)
	return u != "" && (u == d || libAliases[u] == d)
}

// newLibrary fills the parsed address of a library.
func newLibrary(l spLibrary) spLibrary {
	if l.URL != "" {
		if lk, err := parseSharePointLink(l.URL); err == nil && !lk.NoLocation && lk.Host != "" {
			l.URL = spLinkURL(lk.Host, lk.Web, lk.Segs)
			l.lnk = &lk
		} else {
			l.URL = ""
		}
	}
	return l
}

// readOneDriveAccount reads one Business<N> folder of OneDrive's settings.
// ok is false when the folder holds no usable settings.
func readOneDriveAccount(dir string) (libs []spLibrary, ok bool) {
	g := readCapped(filepath.Join(dir, "global.ini"), spMaxPolicyBytes)
	cid := ""
	if g != nil {
		cid = iniKV(decodeIniText(g))["cid"]
	}
	if cid == "" || strings.ContainsAny(cid, "/\\") || strings.HasPrefix(cid, ".") {
		return nil, false
	}
	b := readCapped(filepath.Join(dir, cid+".ini"), spMaxIniBytes)
	if b == nil {
		return nil, false
	}
	pol := readPolicies(dir)
	type scope struct {
		url, mount, site string
	}
	scopes := map[string]scope{}
	var mainMount, tenant string
	lines := iniLines(decodeIniText(b))
	mountOf := func(p []string, i int) string {
		if m := field(p, i); filepath.IsAbs(m) {
			return filepath.Clean(m)
		}
		return ""
	}
	// pass 1: libraries (libraryScope)
	for _, l := range lines {
		p := splitIniLine(l)
		if p[0] != "libraryScope" || len(p) < 3 {
			continue
		}
		idx := field(p, 2)
		mount := mountOf(p, 14)
		var kv map[string]string
		if idx == "0" {
			kv = pol.bySuffix[""]
		} else {
			kv = pol.find([]string{field(p, 12), field(p, 10), field(p, 11)},
				"_"+field(p, 12)+field(p, 10), "_"+field(p, 12)+"_"+field(p, 10))
		}
		sc := scope{mount: mount}
		if kv != nil {
			sc.url, sc.site = kv["davurlnamespace"], kv["sitetitle"]
		}
		scopes[idx] = sc
		if idx == "0" {
			mainMount = mount
			if mount != "" {
				tenant = tenantFromFolder(filepath.Base(mount))
			}
			if mount != "" && sc.url != "" {
				libs = append(libs, newLibrary(spLibrary{Path: mount, URL: sc.url, Site: "OneDrive", Tenant: tenant,
					Kind: "onedrive", Source: "settings", Certain: true}))
			}
			continue
		}
		if mount == "" {
			continue // only folders of it are synced (libraryFolder lines)
		}
		lib := newLibrary(spLibrary{Path: mount, URL: sc.url, Site: sc.site, Kind: "library", Source: "settings", Tenant: tenant})
		lib.Library = libraryLabel(filepath.Base(mount), lib)
		lib.Certain = lib.URL != ""
		if !lib.Certain {
			lib.Note = "OneDrive’s settings name this folder but not its SharePoint address."
		}
		libs = append(libs, lib)
	}
	// pass 2: folders of a library (libraryFolder) and shortcuts (AddedScope)
	for _, l := range lines {
		p := splitIniLine(l)
		switch p[0] {
		case "libraryFolder":
			mount := mountOf(p, 6)
			if mount == "" {
				continue
			}
			sc := scopes[field(p, 3)]
			lib := newLibrary(spLibrary{Path: mount, Site: sc.site, Kind: "folder", Source: "settings", Tenant: tenant})
			lib.Library = filepath.Base(mount)
			lib.Note = "Only one folder of this library is synced, and OneDrive keeps its place in the library in a file Strom doesn’t read, so its address isn’t known."
			libs = append(libs, lib)
		case "AddedScope":
			kv := pol.find([]string{field(p, 9), field(p, 7), field(p, 8)},
				"_"+field(p, 9)+field(p, 7)+field(p, 10), "_"+field(p, 9)+"_"+field(p, 7)+"_"+field(p, 10), "_"+field(p, 9)+"_"+field(p, 7))
			if kv == nil || kv["davurlnamespace"] == "" || mainMount == "" {
				continue
			}
			rel := strings.Trim(field(p, 11), " /")
			u := strings.TrimRight(kv["davurlnamespace"], "/")
			if rel != "" {
				u += "/" + rel
			}
			lib := newLibrary(spLibrary{URL: u, Site: kv["sitetitle"], Kind: "shortcut", Source: "settings", Tenant: tenant})
			if lib.lnk == nil {
				continue
			}
			// The shortcut's folder in OneDrive: named after the folder it
			// points to, or "<Site> - <Library>" for a whole library. Where
			// it really is lives in <cid>.dat, which Strom does not read, so
			// the place stays unchecked until a scan finds the folder there.
			name := ""
			if rel != "" {
				name = rel[strings.LastIndex(rel, "/")+1:]
			} else if len(lib.lnk.Segs) > 0 {
				lib.Library = libDisplayFromURLName(lib.lnk.Segs[len(lib.lnk.Segs)-1])
				name = lib.Site + " - " + lib.Library
				if lib.Site == "" {
					name = lib.Library
				}
			}
			if !safeSegment(name) {
				continue
			}
			if lib.Library == "" {
				lib.Library = name
			}
			lib.Path = filepath.Join(mainMount, name)
			lib.Note = "Not checked yet: Strom looks for this shortcut’s folder when you use it."
			libs = append(libs, lib)
		}
		if len(libs) >= spMaxLibraries {
			break
		}
	}
	return libs, true
}

// libraryLabel is a library's display name: its folder name without the
// "<Site> - " in front, else its address name.
func libraryLabel(folder string, lib spLibrary) string {
	if lib.Site != "" {
		if rest, ok := strings.CutPrefix(folder, lib.Site+" - "); ok && rest != "" {
			return rest
		}
	}
	if lib.lnk != nil && len(lib.lnk.Segs) > 0 {
		return libDisplayFromURLName(lib.lnk.Segs[len(lib.lnk.Segs)-1])
	}
	return folder
}

// tenantFromFolder: "OneDrive-ExampleOrg" → "ExampleOrg", "OneDrive - Example Ltd" → "Example Ltd".
func tenantFromFolder(name string) string {
	for _, pre := range []string{"OneDrive-SharedLibraries-", "OneDrive - ", "OneDrive-"} {
		if t, ok := strings.CutPrefix(name, pre); ok {
			return t
		}
	}
	return ""
}

// oneDriveSettingsDirs are the settings folders read; the App Store
// build's container only when apps is set.
func oneDriveSettingsDirs(home string, apps bool) []string {
	const rel = "Library/Application Support/OneDrive/settings"
	dirs := []string{filepath.Join(home, rel)}
	if apps {
		dirs = append(dirs, filepath.Join(home, "Library/Containers/com.microsoft.OneDrive-mac/Data", rel))
	}
	return dirs
}

// readOneDriveSettings reads every Business<N> account in dirs.
func readOneDriveSettings(dirs []string) (libs []spLibrary, read bool) {
	for _, d := range dirs {
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		n := 0
		for _, e := range entries {
			name := e.Name()
			if !e.IsDir() || !strings.HasPrefix(name, "Business") || strings.Trim(name[len("Business"):], "0123456789") != "" {
				continue
			}
			if n++; n > spMaxAccounts {
				break
			}
			l, ok := readOneDriveAccount(filepath.Join(d, name))
			if ok {
				read = true
				libs = append(libs, l...)
			}
		}
	}
	return dedupeLibraries(libs), read
}

// dedupeLibraries keeps one entry per folder (a certain one over others).
func dedupeLibraries(libs []spLibrary) []spLibrary {
	best := map[string]int{}
	var out []spLibrary
	for _, l := range libs {
		if i, ok := best[l.Path]; ok {
			if !out[i].Certain && l.Certain {
				out[i] = l
			}
			continue
		}
		best[l.Path] = len(out)
		out = append(out, l)
	}
	return out
}

// ---------------------------------------------------------------- roots and state

// listOneDriveRoots lists the OneDrive folders in ~/Library/CloudStorage.
func listOneDriveRoots(home string) []spRoot {
	dir := cloudStorageDir(home)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []spRoot
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "OneDrive-") || !(e.IsDir() || e.Type()&os.ModeSymlink != 0) {
			continue
		}
		r := spRoot{Path: filepath.Join(dir, name), Name: cloudDisplayName(name), Kind: "onedrive", Tenant: tenantFromFolder(name)}
		switch {
		case strings.HasPrefix(name, "OneDrive-SharedLibraries-"):
			r.Kind = "shared"
		case name == "OneDrive-Personal":
			r.Kind = "personal"
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// splitSiteLibrary returns every way to read "A - B - C" as site and
// library: ("A", "B - C") and ("A - B", "C").
func splitSiteLibrary(name string) [][2]string {
	var out [][2]string
	for i := 0; ; {
		j := strings.Index(name[i:], " - ")
		if j < 0 {
			return out
		}
		at := i + j
		if s, l := strings.TrimSpace(name[:at]), strings.TrimSpace(name[at+3:]); s != "" && l != "" {
			out = append(out, [2]string{s, l})
		}
		i = at + 3
	}
}

// scanRoots adds what the folder names say: the libraries in a
// SharedLibraries root, and "<Site> - <Library>" folders in a OneDrive root
// whose settings were not readable (shortcuts). It also checks the
// shortcut folders the settings name. One level only; nothing is read.
func scanRoots(roots []spRoot, libs []spLibrary, settingsRead bool) []spLibrary {
	known := map[string]bool{}
	for _, l := range libs {
		known[l.Path] = true
	}
	for i := range libs {
		if libs[i].Kind == "shortcut" && !libs[i].Certain && libs[i].Path != "" {
			if fi, err := os.Stat(libs[i].Path); err == nil && fi.IsDir() {
				libs[i].Certain = libs[i].URL != ""
				libs[i].Note = ""
			} else {
				libs[i].Note = "OneDrive’s settings list this shortcut, but its folder isn’t where Strom expected it (it may have been renamed)."
			}
		}
	}
	for _, r := range roots {
		if r.Kind == "personal" || (r.Kind == "onedrive" && settingsRead) {
			continue
		}
		entries, err := os.ReadDir(r.Path)
		if err != nil {
			continue
		}
		for n, e := range entries {
			if n >= spMaxRootEntries || len(libs) >= spMaxLibraries {
				break
			}
			name := e.Name()
			p := filepath.Join(r.Path, name)
			if strings.HasPrefix(name, ".") || !e.IsDir() || known[p] {
				continue
			}
			splits := splitSiteLibrary(name)
			if r.Kind == "onedrive" && len(splits) == 0 {
				continue
			}
			lib := spLibrary{Path: p, Tenant: r.Tenant, Kind: "library", Source: "name", Library: name,
				Note: "Found by its folder name only: OneDrive’s settings don’t confirm which SharePoint library this is."}
			if r.Kind == "onedrive" {
				lib.Kind = "shortcut"
				lib.Note = "Its name looks like “Site - Library”, so it may be a shortcut to a SharePoint library; OneDrive’s settings don’t confirm it."
			}
			if len(splits) > 0 {
				lib.Site, lib.Library = splits[len(splits)-1][0], splits[len(splits)-1][1]
			}
			libs = append(libs, lib)
		}
	}
	return libs
}

// spCache keeps the last scan of one API instance.
type spCache struct {
	mu   sync.Mutex
	at   time.Time
	st   *spState
	apps bool // the App Store container may be read (the person asked)
}

var spCaches sync.Map // *API → *spCache

func (a *API) spCache() *spCache {
	c, _ := spCaches.LoadOrStore(a, &spCache{})
	return c.(*spCache)
}

// sharePointState builds the state. scan lists the provider roots and checks
// shortcuts; apps also reads the App Store build's settings (and is
// remembered for this run).
func (a *API) sharePointState(ctx context.Context, scan, apps bool) spState {
	c := a.spCache()
	c.mu.Lock()
	if apps {
		c.apps = true
	}
	apps = c.apps
	if !scan && c.st != nil && time.Since(c.at) < spScanTTL {
		st := *c.st
		c.mu.Unlock()
		return st
	}
	c.mu.Unlock()
	home := a.opts.Home
	st, err := runBounded(ctx, spDeadline, func() (spState, error) {
		st := spState{Roots: listOneDriveRoots(home), Settings: "none"}
		libs, read := readOneDriveSettings(oneDriveSettingsDirs(home, apps))
		if read {
			st.Settings = "read"
		}
		if scan {
			libs = scanRoots(st.Roots, libs, read)
			st.Scanned = true
		}
		st.Libraries = libs
		return st, nil
	})
	if err != nil {
		return spState{Roots: []spRoot{}, Libraries: []spLibrary{}, Settings: "none"}
	}
	if st.Roots == nil {
		st.Roots = []spRoot{}
	}
	if st.Libraries == nil {
		st.Libraries = []spLibrary{}
	}
	sort.SliceStable(st.Libraries, func(i, j int) bool {
		x, y := st.Libraries[i], st.Libraries[j]
		if x.Site != y.Site {
			return strings.ToLower(x.Site) < strings.ToLower(y.Site)
		}
		return x.Path < y.Path
	})
	if scan {
		c.mu.Lock()
		c.st, c.at = &st, time.Now()
		c.mu.Unlock()
	}
	return st
}

func (a *API) sharePointHandler(w http.ResponseWriter, r *http.Request) {
	scan := r.URL.Query().Get("scan") == "1"
	writeJSON(w, http.StatusOK, a.sharePointState(r.Context(), scan, false))
}

// ---------------------------------------------------------------- resolving a link

// spResolveResp answers POST /api/sharepoint/resolve.
type spResolveResp struct {
	Link spLink `json:"link"`
	// Status: found (the place is there), partial (the library is there, a
	// part of the path is not), ambiguous (several folders could be it),
	// no-location (the link names no place), not-synced (no folder on this
	// Mac holds that library), no-onedrive (OneDrive isn't set up).
	Status string `json:"status"`
	// Certain: the library was matched through OneDrive's settings; a match
	// by folder name only is not certain.
	Certain    bool        `json:"certain"`
	Library    *spLibrary  `json:"library,omitempty"`
	Open       string      `json:"open,omitempty"`   // the folder to show
	Select     string      `json:"select,omitempty"` // the item to select in it
	IsDir      bool        `json:"isDir,omitempty"`  // the link's target is a folder
	Missing    []string    `json:"missing,omitempty"`
	Candidates []spLibrary `json:"candidates,omitempty"`
	WebURL     string      `json:"webUrl"` // the link to open in the browser
	Settings   string      `json:"settings"`
}

// matchCertain finds the library whose address is the longest prefix of
// the link (only libraries with a known address and folder).
func matchCertain(libs []spLibrary, l spLink) (*spLibrary, []string) {
	var best *spLibrary
	var rest []string
	for i := range libs {
		lib := &libs[i]
		k := lib.lnk
		if k == nil || lib.Path == "" || !lib.Certain {
			continue
		}
		if (l.Host != "" && l.Host != k.Host) || !strings.EqualFold(l.Web, k.Web) || len(k.Segs) > len(l.Segs) {
			continue
		}
		ok := true
		for j, s := range k.Segs {
			if !strings.EqualFold(s, l.Segs[j]) {
				ok = false
				break
			}
		}
		if ok && (best == nil || len(k.Segs) > len(best.lnk.Segs)) {
			best, rest = lib, l.Segs[len(k.Segs):]
		}
	}
	return best, rest
}

// matchByName finds folders whose "<Site> - <Library>" name fits the link.
func matchByName(st spState, l spLink) []spLibrary {
	var out []spLibrary
	site := squash(l.Site())
	if strings.HasPrefix(l.Web, "/personal/") {
		for _, r := range st.Roots {
			if r.Kind == "onedrive" {
				out = append(out, spLibrary{Path: r.Path, Tenant: r.Tenant, Kind: "onedrive", Source: "name", Site: "OneDrive", Library: r.Name,
					Note: "Taken to be your OneDrive because the link is a OneDrive address; OneDrive’s settings don’t confirm it."})
			}
		}
		return out
	}
	if len(l.Segs) == 0 {
		return nil
	}
	for _, lib := range st.Libraries {
		if lib.Path == "" || (lib.Source != "name" && lib.Certain) {
			continue
		}
		name := filepath.Base(lib.Path)
		for _, sp := range splitSiteLibrary(name) {
			siteOK := site != "" && squash(sp[0]) == site
			if l.Web == "" { // root site: its title is anything
				siteOK = true
			}
			if siteOK && libraryNamesMatch(l.Segs[0], sp[1]) {
				out = append(out, lib)
				break
			}
		}
	}
	return out
}

// walkLibrary follows rest below base with lstat calls only (a link never
// leaves the library: the parser refuses "..", "." and slashes). It returns
// the deepest existing path and what was not found.
func walkLibrary(base string, rest []string) (found string, isDir bool, missing []string) {
	found = base
	fi, err := os.Stat(base)
	if err != nil || !fi.IsDir() {
		return "", false, rest
	}
	isDir = true
	for i, s := range rest {
		if i >= spMaxPathSegments || !safeSegment(s) {
			return found, isDir, rest[i:]
		}
		p := filepath.Join(found, s)
		fi, err := os.Lstat(p)
		if err != nil {
			return found, isDir, rest[i:]
		}
		if !fi.IsDir() && i < len(rest)-1 {
			return found, isDir, rest[i:] // a file in the middle of the path
		}
		found, isDir = p, fi.IsDir()
	}
	return found, isDir, nil
}

// webLinkFor is the cleaned link the browser button opens (http and https only).
func webLinkFor(raw string) string {
	s := cleanLinkText(raw)
	low := strings.ToLower(s)
	if !strings.HasPrefix(low, "https://") && !strings.HasPrefix(low, "http://") {
		s = "https://" + s
	}
	return s
}

func (a *API) resolveSharePoint(ctx context.Context, raw string) (spResolveResp, error) {
	l, err := parseSharePointLink(raw)
	if err != nil {
		return spResolveResp{}, badRequest("%s", err.Error())
	}
	st := a.sharePointState(ctx, true, true)
	resp := spResolveResp{Link: l, WebURL: webLinkFor(raw), Settings: st.Settings}
	if l.NoLocation || (len(l.Segs) == 0 && !strings.HasPrefix(l.Web, "/personal/")) {
		resp.Status = "no-location"
		// the site's synced libraries, so that the person can look there
		for _, lib := range st.Libraries {
			if lib.Path != "" && ((lib.lnk != nil && strings.EqualFold(lib.lnk.Web, l.Web) && (l.Host == "" || lib.lnk.Host == l.Host)) ||
				(lib.lnk == nil && l.Web != "" && squash(lib.Site) == squash(l.Site()))) {
				resp.Candidates = append(resp.Candidates, lib)
			}
		}
		return resp, nil
	}
	lib, rest := matchCertain(st.Libraries, l)
	if lib != nil {
		resp.Certain = true
	} else {
		cands := matchByName(st, l)
		switch len(cands) {
		case 0:
			resp.Status = "not-synced"
			if len(st.Roots) == 0 && st.Settings == "none" {
				resp.Status = "no-onedrive"
			}
			return resp, nil
		case 1:
			lib = &cands[0]
			rest = l.Segs
			if len(rest) > 0 && (lib.Kind != "onedrive" || strings.EqualFold(rest[0], "Documents")) {
				rest = rest[1:]
			}
		default:
			resp.Status = "ambiguous"
			resp.Candidates = cands
			return resp, nil
		}
	}
	type walk struct {
		found   string
		isDir   bool
		missing []string
	}
	base := lib.Path
	wr, err := runBounded(ctx, spDeadline, func() (walk, error) {
		f, d, m := walkLibrary(base, rest)
		return walk{f, d, m}, nil
	})
	if err != nil {
		if errors.Is(err, errVolumeStalled) {
			return spResolveResp{}, errors.New("OneDrive didn’t answer in time; try again in a moment")
		}
		return spResolveResp{}, err
	}
	resp.Library = lib
	if wr.found == "" {
		resp.Status = "not-synced"
		resp.Library = nil
		return resp, nil
	}
	resp.Missing = wr.missing
	resp.Status = "found"
	if len(wr.missing) > 0 {
		resp.Status = "partial"
	}
	if wr.isDir {
		resp.Open = wr.found
		resp.IsDir = len(wr.missing) == 0
	} else {
		resp.Open, resp.Select = filepath.Dir(wr.found), wr.found
	}
	return resp, nil
}

func (a *API) sharePointResolveHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL string `json:"url"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	if len(req.URL) > 8192 || strings.TrimSpace(req.URL) == "" {
		fail(w, badRequest("paste a SharePoint or Teams link"))
		return
	}
	resp, err := a.resolveSharePoint(r.Context(), req.URL)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}
