package fsapi

// Smart folders = saved searches (DESIGN §17.5).
//
//   GET  /api/smart            → {"smart":[SmartFolder…],"finder":[{"name","path"}…]}
//   POST /api/smart {smart}    → {"ok":true,"smart":[normalized…]}
//   GET  /api/smart/run?id=ID[&hidden=1][&limit=500]
//   GET  /api/smart/run?file=/…/X.savedSearch[&hidden=1][&limit=500]
//        → {"path","q","name","entries":[Entry…],"truncated":bool,"engine":"spotlight"|"walk"}
//
// SmartFolder: {"id","name","scope","query","contents":bool,"kinds":[…],"tags":[…],
//               "modifiedWithinDays":int|null,"sizeMin":int|null}
//
// Stored under the settings key "smartFolders" (kindJSON). "finder" lists
// ~/Library/Saved Searches/*.savedSearch (read-only).
//
// Running a smart folder: with Spotlight an mdfind query is built
// (kMDItemFSName / kMDItemTextContent, kMDItemContentTypeTree or file name
// extensions for kinds, kMDItemUserTags, kMDItemFSContentChangeDate,
// kMDItemFSSize; criteria joined with &&, kinds and tags each OR-ed) and run
// with -onlyin scope. Like /api/search: mdfind missing, failing or returning
// nothing → breadth-first walk (name contains query, kind, tag, date, size),
// except "contents":true, which needs Spotlight (501; mdfind failure → 502).
// A .savedSearch runs its RawQuery in SearchCriteria.FXScopeArrayOfPaths
// (kMDQueryScopeHome → home, kMDQueryScopeComputer… → /); without Spotlight
// → 501.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"strom/internal/finder"
)

const (
	smartMax          = 100
	smartMaxQuery     = 1000
	smartMaxTags      = 20
	smartMaxFileBytes = 1 << 20
)

// SmartFolder is a saved search.
type SmartFolder struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	Scope              string   `json:"scope"`
	Query              string   `json:"query"`
	Contents           bool     `json:"contents"`
	Kinds              []string `json:"kinds"`
	Tags               []string `json:"tags"`
	ModifiedWithinDays *int64   `json:"modifiedWithinDays"`
	SizeMin            *int64   `json:"sizeMin"`
	// Meaning and Tree make a smart folder from Strom Mind (a meaning
	// search, an entity, a cluster) or from a narrowed Tree/Net view
	// instead of a file search (smart_meaning.go). At most one of them;
	// the file-search fields are then unused.
	Meaning *SmartMeaning `json:"meaning,omitempty"`
	Tree    *SmartTree    `json:"tree,omitempty"`
}

// FinderSavedSearch is a Finder saved search file.
type FinderSavedSearch struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		a.mux.HandleFunc("/api/smart", a.smartHandler)
		get("/api/smart/run", a.smartRun)
	})
}

// smartKindUTI maps kind categories to a content type for mdfind; kinds
// without one are matched by file name extension (ruleKinds).
var smartKindUTI = map[string]string{
	"image":       "public.image",
	"video":       "public.movie",
	"audio":       "public.audio",
	"pdf":         "com.adobe.pdf",
	"archive":     "public.archive",
	"folder":      "public.folder",
	"application": "com.apple.application",
	"text":        "public.text",
	"code":        "public.source-code",
	"diskimage":   "public.disk-image",
	"installer":   "com.apple.installer-package-archive",
}

func smartKindKnown(k string) bool {
	if k == "folder" {
		return true
	}
	_, ok := ruleKinds[k]
	return ok
}

// ---------------------------------------------------------------- validation

func normalizeSmart(list []SmartFolder) error {
	if len(list) > smartMax {
		return fmt.Errorf("too many smart folders (max. %d)", smartMax)
	}
	ids := map[string]bool{}
	for i := range list {
		s := &list[i]
		s.Name = strings.TrimSpace(s.Name)
		who := s.Name
		if who == "" {
			return fmt.Errorf("smart folder #%d: the name must not be empty", i+1)
		}
		if utf8.RuneCountInString(s.Name) > wsMaxNameRunes || strings.ContainsRune(s.Name, 0) {
			return fmt.Errorf("smart folder “%s”: the name is too long (max. %d characters)", who, wsMaxNameRunes)
		}
		if s.ID == "" {
			s.ID = stableID("s", i, s.Name)
		}
		if !validID(s.ID) {
			return fmt.Errorf("smart folder “%s”: invalid id", who)
		}
		if ids[s.ID] {
			return fmt.Errorf("smart folder “%s”: duplicate id %s", who, s.ID)
		}
		ids[s.ID] = true
		if s.Scope == "" {
			s.Scope = "~"
		}
		p, ok := settingPathOK(s.Scope)
		if !ok {
			return fmt.Errorf("smart folder “%s”: the scope must be an absolute path", who)
		}
		s.Scope = p
		if strings.Contains(p, toolsArchiveSeparator) {
			return fmt.Errorf("smart folder “%s”: folders inside archives can't be searched", who)
		}
		if len(s.Query) > smartMaxQuery || strings.ContainsRune(s.Query, 0) {
			return fmt.Errorf("smart folder “%s”: the search text is too long", who)
		}
		if strings.TrimSpace(s.Query) == "" {
			s.Query = ""
		}
		if s.Contents && s.Query == "" {
			return fmt.Errorf("smart folder “%s”: a contents search needs search text", who)
		}
		kinds := []string{}
		seen := map[string]bool{}
		for _, k := range s.Kinds {
			k = strings.ToLower(strings.TrimSpace(k))
			if k == "" || seen[k] {
				continue
			}
			if !smartKindKnown(k) {
				return fmt.Errorf("smart folder “%s”: unknown kind %q", who, k)
			}
			seen[k] = true
			kinds = append(kinds, k)
		}
		sort.Strings(kinds)
		s.Kinds = kinds
		tags := []string{}
		for _, t := range s.Tags {
			t = strings.TrimSpace(t)
			if t == "" {
				continue
			}
			if len(t) > 255 || strings.ContainsRune(t, 0) {
				return fmt.Errorf("smart folder “%s”: invalid tag", who)
			}
			tags = append(tags, t)
		}
		if len(tags) > smartMaxTags {
			return fmt.Errorf("smart folder “%s”: too many tags (max. %d)", who, smartMaxTags)
		}
		s.Tags = tags
		if d := s.ModifiedWithinDays; d != nil && (*d < 1 || *d > 36500) {
			if *d == 0 {
				s.ModifiedWithinDays = nil
			} else {
				return fmt.Errorf("smart folder “%s”: modifiedWithinDays must be 1–36500", who)
			}
		}
		if m := s.SizeMin; m != nil && *m < 0 {
			return fmt.Errorf("smart folder “%s”: sizeMin must not be negative", who)
		}
		if s.Meaning != nil || s.Tree != nil {
			if err := normalizeSmartSource(s); err != nil {
				return fmt.Errorf("smart folder “%s”: %v", who, err)
			}
			continue
		}
		if s.Query == "" && len(s.Kinds) == 0 && len(s.Tags) == 0 && s.ModifiedWithinDays == nil && s.SizeMin == nil {
			return fmt.Errorf("smart folder “%s”: add search text or at least one condition", who)
		}
	}
	return nil
}

// validateSmartSetting is the settingSpec validator of "smartFolders".
func validateSmartSetting(v any) (any, error) {
	var list []SmartFolder
	if err := jsonConvert(v, &list); err != nil {
		return nil, fmt.Errorf("must be a list of smart folders: %v", err)
	}
	if list == nil {
		list = []SmartFolder{}
	}
	if err := normalizeSmart(list); err != nil {
		return nil, err
	}
	return jsonGeneric(list)
}

func (a *API) smartFolders() ([]SmartFolder, error) {
	eff, err := a.Settings().Effective()
	if err != nil {
		return nil, err
	}
	var list []SmartFolder
	if err := jsonConvert(eff["smartFolders"], &list); err != nil || list == nil {
		list = []SmartFolder{}
	}
	for i := range list {
		if list[i].Kinds == nil {
			list[i].Kinds = []string{}
		}
		if list[i].Tags == nil {
			list[i].Tags = []string{}
		}
	}
	return list, nil
}

// finderSavedSearches lists ~/Library/Saved Searches/*.savedSearch.
func (a *API) finderSavedSearches() []FinderSavedSearch {
	dir := filepath.Join(a.opts.Home, "Library", "Saved Searches")
	out := []FinderSavedSearch{}
	des, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, de := range des {
		n := de.Name()
		if strings.HasPrefix(n, ".") || !strings.EqualFold(filepath.Ext(n), ".savedSearch") || de.IsDir() {
			continue
		}
		out = append(out, FinderSavedSearch{Name: strings.TrimSuffix(n, filepath.Ext(n)), Path: filepath.Join(dir, n)})
	}
	sort.Slice(out, func(i, j int) bool { return foldName(out[i].Name) < foldName(out[j].Name) })
	return out
}

func (a *API) smartHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		list, err := a.smartFolders()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "cannot read settings: "+err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"smart": list, "finder": a.finderSavedSearches()})
	case http.MethodPost:
		var req struct {
			Smart *[]SmartFolder `json:"smart"`
		}
		if err := decode(w, r, &req); err != nil {
			fail(w, err)
			return
		}
		if req.Smart == nil {
			fail(w, badRequest("Missing smart"))
			return
		}
		list := *req.Smart
		if list == nil {
			list = []SmartFolder{}
		}
		for i := range list {
			if list[i].ID == "" {
				list[i].ID = "s" + newRuleID()
			}
		}
		if err := normalizeSmart(list); err != nil {
			fail(w, badRequest("%v", err))
			return
		}
		if err := a.saveSettingList("smartFolders", list); err != nil {
			fail(w, err)
			return
		}
		out, err := a.smartFolders()
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "smart": out})
	default:
		w.Header().Set("Allow", "GET, POST")
		writeErr(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

// ---------------------------------------------------------------- query building

// mdQuote quotes s for an mdfind query string value; wildcards in s are
// escaped (literal match).
func mdQuote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, `*`, `\*`, `?`, `\?`).Replace(s) + `"`
}

// smartMdQuery builds the Spotlight query of a smart folder.
func smartMdQuery(s SmartFolder) string {
	var parts []string
	if s.Query != "" {
		v := mdQuote(s.Query)
		inner := `"*` + v[1:len(v)-1] + `*"cd`
		if s.Contents {
			parts = append(parts, "(kMDItemFSName == "+inner+" || kMDItemTextContent == "+inner+")")
		} else {
			parts = append(parts, "kMDItemFSName == "+inner)
		}
	}
	if len(s.Kinds) > 0 {
		var or []string
		for _, k := range s.Kinds {
			if uti, ok := smartKindUTI[k]; ok {
				or = append(or, "kMDItemContentTypeTree == "+mdQuote(uti))
				continue
			}
			for _, e := range ruleKinds[k] {
				or = append(or, `kMDItemFSName == "*.`+e+`"c`)
			}
		}
		parts = append(parts, "("+strings.Join(or, " || ")+")")
	}
	if len(s.Tags) > 0 {
		var or []string
		for _, t := range s.Tags {
			or = append(or, "kMDItemUserTags == "+mdQuote(t)+"cd")
		}
		parts = append(parts, "("+strings.Join(or, " || ")+")")
	}
	if s.ModifiedWithinDays != nil {
		parts = append(parts, "kMDItemFSContentChangeDate >= $time.today(-"+strconv.FormatInt(*s.ModifiedWithinDays, 10)+")")
	}
	if s.SizeMin != nil {
		parts = append(parts, "kMDItemFSSize >= "+strconv.FormatInt(*s.SizeMin, 10))
	}
	return strings.Join(parts, " && ")
}

// ---------------------------------------------------------------- walk fallback

type smartMatcher struct {
	s     SmartFolder
	q     string // folded
	since time.Time
}

func newSmartMatcher(s SmartFolder, now time.Time) *smartMatcher {
	m := &smartMatcher{s: s, q: foldName(s.Query)}
	if s.ModifiedWithinDays != nil {
		m.since = startOfDay(now).AddDate(0, 0, -int(*s.ModifiedWithinDays))
	}
	return m
}

func (m *smartMatcher) match(dir, name string, fi os.FileInfo) bool {
	if m.q != "" && !strings.Contains(foldName(name), m.q) {
		return false
	}
	p := filepath.Join(dir, name)
	isDir := fi.IsDir() && !isPackageName(name)
	if m.s.SizeMin != nil && (fi.IsDir() || fi.Size() < *m.s.SizeMin) { // folders and packages have no cheap size
		return false
	}
	if !m.since.IsZero() && fi.ModTime().Before(m.since) {
		return false
	}
	if len(m.s.Kinds) > 0 {
		it := &ruleItem{path: p, name: name, isDir: isDir, fi: fi}
		ok := false
		for _, k := range m.s.Kinds {
			if it.kindIs(k) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	if len(m.s.Tags) > 0 {
		tags, _ := finder.ReadTags(p)
		ok := false
		for _, t := range tags {
			for _, want := range m.s.Tags {
				if foldName(t.Name) == foldName(want) {
					ok = true
				}
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

// smartWalk searches root breadth-first (no symlinked folders, no
// package contents).
func smartWalk(ctx context.Context, root string, m *smartMatcher, showHidden bool, limit int, budget time.Duration) ([]Entry, bool) {
	deadline := time.Now().Add(budget)
	out := []Entry{}
	queue := []string{root}
	for len(queue) > 0 {
		dir := queue[0]
		queue = queue[1:]
		if time.Now().After(deadline) || ctx.Err() != nil {
			return out, true
		}
		f, err := os.Open(dir)
		if err != nil {
			continue
		}
		for {
			batch, err := f.ReadDir(512)
			for _, de := range batch {
				name := de.Name()
				if !showHidden && strings.HasPrefix(name, ".") {
					continue
				}
				fi, ierr := de.Info()
				if ierr != nil {
					continue
				}
				if m.match(dir, name, fi) {
					out = append(out, makeEntry(dir, name))
					if len(out) >= limit {
						f.Close()
						return out, true
					}
				}
				if de.IsDir() && !isPackageName(name) {
					queue = append(queue, filepath.Join(dir, name))
				}
			}
			if err != nil || len(batch) == 0 {
				break
			}
			if time.Now().After(deadline) || ctx.Err() != nil {
				f.Close()
				return out, true
			}
		}
		f.Close()
	}
	return out, false
}

// ---------------------------------------------------------------- saved searches

// savedSearch is the part of a Finder .savedSearch file we use.
type savedSearch struct {
	rawQuery string
	scopes   []string
}

func parseSavedSearch(data []byte, home string) (savedSearch, error) {
	var ss savedSearch
	v, err := finder.ParsePlist(data)
	if err != nil {
		return ss, err
	}
	root, ok := v.(map[string]any)
	if !ok {
		return ss, errors.New("not a dictionary")
	}
	ss.rawQuery, _ = root["RawQuery"].(string)
	dict, _ := root["RawQueryDict"].(map[string]any)
	if ss.rawQuery == "" && dict != nil {
		ss.rawQuery, _ = dict["RawQuery"].(string)
	}
	var scopes []any
	if crit, ok := root["SearchCriteria"].(map[string]any); ok {
		scopes, _ = crit["FXScopeArrayOfPaths"].([]any)
	}
	if len(scopes) == 0 && dict != nil {
		scopes, _ = dict["SearchScopes"].([]any)
	}
	seen := map[string]bool{}
	declared := false
	for _, sc := range scopes {
		s, ok := sc.(string)
		if !ok {
			continue
		}
		declared = true
		if strings.ContainsRune(s, 0) {
			continue // A-08: never pass NUL-bearing values on
		}
		switch s {
		case "kMDQueryScopeHome":
			s = home
		case "kMDQueryScopeComputer", "kMDQueryScopeComputerIndexed", "kMDQueryScopeAllIndexed":
			s = "/"
		default:
			if strings.HasPrefix(s, "file://") {
				s = fileURLToPath(s)
			}
			if !filepath.IsAbs(s) {
				continue // network scopes and unknown constants
			}
			s = filepath.Clean(s)
		}
		if !filepath.IsAbs(s) {
			continue
		}
		if !seen[s] {
			seen[s] = true
			ss.scopes = append(ss.scopes, s)
		}
	}
	if len(ss.scopes) == 0 {
		if declared {
			return ss, errors.New("none of the search folders can be used")
		}
		ss.scopes = []string{home}
	}
	if strings.TrimSpace(ss.rawQuery) == "" {
		return ss, errors.New("the saved search has no query")
	}
	// A-08: values from the file must never be read as mdfind options
	if strings.ContainsRune(ss.rawQuery, 0) || strings.HasPrefix(strings.TrimSpace(ss.rawQuery), "-") {
		return ss, errors.New("the saved search query is not valid")
	}
	return ss, nil
}

// existingScopes keeps only scopes that are absolute, existing folders
// (A-08); it is applied right before a saved search runs.
func existingScopes(scopes []string) ([]string, error) {
	var out []string
	for _, s := range scopes {
		if fi, err := os.Stat(s); filepath.IsAbs(s) && !strings.ContainsRune(s, 0) && err == nil && fi.IsDir() {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("none of the search folders exist")
	}
	return out, nil
}

func fileURLToPath(u string) string {
	p := strings.TrimPrefix(u, "file://")
	p = strings.TrimPrefix(p, "localhost")
	if dec, err := url.PathUnescape(p); err == nil {
		p = dec
	}
	return strings.TrimSuffix(p, "/")
}

// ---------------------------------------------------------------- run

func (a *API) smartRun(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 500
	if s := q.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n <= 0 {
			fail(w, badRequest("Invalid limit"))
			return
		}
		limit = min(n, 10000)
	}
	showHidden := queryBool(r, "hidden")
	if file := q.Get("file"); file != "" {
		a.smartRunFile(w, r, file, showHidden, limit)
		return
	}
	id := q.Get("id")
	if id == "" {
		fail(w, badRequest("Missing id or file"))
		return
	}
	list, err := a.smartFolders()
	if err != nil {
		fail(w, err)
		return
	}
	var sf *SmartFolder
	for i := range list {
		if list[i].ID == id {
			sf = &list[i]
			break
		}
	}
	if sf == nil {
		writeErr(w, http.StatusNotFound, "Smart folder not found")
		return
	}
	if sf.Meaning != nil || sf.Tree != nil {
		a.smartRunSource(w, r, sf, showHidden, limit)
		return
	}
	root, err := a.cleanPath(sf.Scope)
	if err != nil {
		fail(w, err)
		return
	}
	if toolsInArchive(root) {
		fail(w, badRequest(toolsMsgArchiveUnsupp))
		return
	}
	if err := requireDir(root); err != nil {
		fail(w, err)
		return
	}
	resp := func(entries []Entry, truncated bool, engine string) {
		a.markCloud(entries)
		writeJSON(w, http.StatusOK, map[string]any{"path": root, "q": sf.Query, "name": sf.Name,
			"entries": entries, "truncated": truncated, "engine": engine})
	}
	if bin := a.mdfindPath(); bin != "" {
		lines, partial, err := runMdfindArgs(r.Context(), bin, []string{"-onlyin", root, smartMdQuery(*sf)})
		switch {
		case err != nil && r.Context().Err() != nil:
			fail(w, &httpError{http.StatusServiceUnavailable, "Search cancelled"})
			return
		case err != nil && sf.Contents:
			fail(w, &httpError{http.StatusBadGateway, "Spotlight search failed: " + err.Error()})
			return
		case err != nil:
			appLog("smart: mdfind failed, walking instead: %v", err)
		default:
			entries, truncated := spotlightEntries(lines, []string{root}, showHidden, limit)
			if len(entries) > 0 || sf.Contents {
				resp(entries, truncated || partial, engineSpotlight)
				return
			}
		}
	} else if sf.Contents {
		fail(w, errContentSpotlight)
		return
	}
	entries, truncated := smartWalk(r.Context(), root, newSmartMatcher(*sf, time.Now()), showHidden, limit, a.opts.SearchBudget)
	if r.Context().Err() != nil {
		return
	}
	resp(entries, truncated, engineWalk)
}

func (a *API) smartRunFile(w http.ResponseWriter, r *http.Request, file string, showHidden bool, limit int) {
	p, err := a.cleanPath(file)
	if err != nil {
		fail(w, err)
		return
	}
	if !strings.EqualFold(filepath.Ext(p), ".savedSearch") {
		fail(w, badRequest("Not a saved search: %s", p))
		return
	}
	fi, err := os.Stat(p)
	if err != nil {
		fail(w, err)
		return
	}
	if !fi.Mode().IsRegular() || fi.Size() > smartMaxFileBytes {
		fail(w, badRequest("Not a saved search: %s", p))
		return
	}
	data, err := os.ReadFile(p)
	if err != nil {
		fail(w, err)
		return
	}
	ss, err := parseSavedSearch(data, a.opts.Home)
	if err != nil {
		fail(w, badRequest("Can't read the saved search: %v", err))
		return
	}
	if ss.scopes, err = existingScopes(ss.scopes); err != nil {
		fail(w, badRequest("Can't use the saved search: %v", err))
		return
	}
	name := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
	bin := a.mdfindPath()
	if bin == "" {
		fail(w, &httpError{http.StatusNotImplemented, "Finder saved searches need Spotlight"})
		return
	}
	args := []string{}
	for _, s := range ss.scopes {
		args = append(args, "-onlyin", s)
	}
	// the query goes last, after every option (parseSavedSearch rejected
	// anything that could be read as an option)
	args = append(args, ss.rawQuery)
	lines, partial, err := runMdfindArgs(r.Context(), bin, args)
	if err != nil {
		if r.Context().Err() != nil {
			fail(w, &httpError{http.StatusServiceUnavailable, "Search cancelled"})
			return
		}
		fail(w, &httpError{http.StatusBadGateway, "Spotlight search failed: " + err.Error()})
		return
	}
	entries, truncated := spotlightEntries(lines, ss.scopes, showHidden, limit)
	a.markCloud(entries)
	path := ss.scopes[0]
	writeJSON(w, http.StatusOK, map[string]any{"path": path, "q": ss.rawQuery, "name": name,
		"entries": entries, "truncated": truncated || partial, "engine": engineSpotlight})
}

// spotlightEntries filters mdfind output for every root (see
// spotlightFilter) and stats the survivors into Entries.
func spotlightEntries(lines []string, roots []string, showHidden bool, limit int) ([]Entry, bool) {
	out := []Entry{}
	seen := map[string]bool{}
	for _, root := range roots {
		for _, p := range spotlightFilter(lines, root, showHidden) {
			if seen[p] {
				continue
			}
			seen[p] = true
			if _, err := os.Lstat(p); err != nil {
				continue
			}
			if len(out) >= limit {
				return out, true
			}
			out = append(out, makeEntry(filepath.Dir(p), filepath.Base(p)))
		}
	}
	return out, false
}
