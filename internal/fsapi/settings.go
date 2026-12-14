package fsapi

// App settings (DESIGN §12.1, endpoint shape from §10.4):
//
//   GET  /api/settings  → {"settings":{...effective...},"defaults":{...},"store":"defaults"|"file","domain":"cz.strom.app"}
//   POST /api/settings  {"settings":{key:value|null,...}} → same as GET
//                       {"reset":true}                    → removes every stored key
//
// POST merges: only the given keys change, null removes a key (back to its
// default). Unknown keys are stored and returned unchanged. Known keys are
// validated (400 on a bad value).

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		a.mux.HandleFunc("/api/settings", a.settingsHandler)
	})
}

// settingsGOOS decides OS-dependent defaults (tests may override).
var settingsGOOS = runtime.GOOS

// settingsUseDefaultsStore lets tests keep the real user-defaults domain
// (cz.strom.app) untouched: the package's TestMain turns it off.
var settingsUseDefaultsStore = true

const (
	settingsMaxBytes  = 512 << 10 // whole store (workspaces / smart folders are large)
	settingsMaxValue  = 64 << 10  // one value of an unknown key
	settingsMaxPath   = 4096
	settingsCacheTTL  = 2 * time.Second
	settingsLegacy    = "settings.json"
	settingsMigrated  = "settings.json.migrated"
	settingsMinIcon   = 64
	settingsMaxIcon   = 256
	settingsIconDef   = 96
	settingsMaxKeyLen = 100
)

var settingsKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.\-]*$`)

type settingKind int

const (
	kindBool settingKind = iota
	kindEnum
	kindInt
	kindPath
	kindJSON // structured value (array/object) checked by settingSpec.validate
)

type settingSpec struct {
	kind     settingKind
	enum     []string
	min, max int64
	def      func() any
	// validate normalizes a kindJSON value (from JSON or a plist) into
	// its stored form ([]any / map[string]any without nulls).
	validate func(v any) (any, error)
}

func constDef(v any) func() any { return func() any { return v } }

// settingSpecs are the known keys (Settings panes General / Sidebar /
// Advanced). Everything else is preserved as-is.
var settingSpecs = map[string]settingSpec{
	// General
	"newWindow": {kind: kindEnum, enum: []string{"finder", "home", "last", "custom"}, def: func() any {
		if settingsGOOS == "darwin" {
			return "finder"
		}
		return "home"
	}},
	"newWindowPath": {kind: kindPath, def: constDef("")},
	"lastPath":      {kind: kindPath, def: constDef("")},
	"view":          {kind: kindEnum, enum: []string{"details", "list", "icons"}, def: constDef("details")},
	"foldersFirst":  {kind: kindBool, def: constDef(true)},
	"singleClick":   {kind: kindBool, def: constDef(false)},
	"confirmTrash":  {kind: kindBool, def: constDef(false)},
	// System follows the Mac's Light/Dark; the native window reads this key at launch too
	"appearance": {kind: kindEnum, enum: []string{"system", "light", "dark"}, def: constDef("system")},
	// Mac = the native macOS look (DESIGN §22), Classic = the Windows-style look of 1.1.x; read at launch by the window too
	"look": {kind: kindEnum, enum: []string{"mac", "classic"}, def: constDef("mac")},
	// Sidebar
	"showFinderFavorites": {kind: kindBool, def: constDef(true)},
	"showVolumes":         {kind: kindBool, def: constDef(true)},
	"showCloud":           {kind: kindBool, def: constDef(true)},
	"showTags":            {kind: kindBool, def: constDef(true)},
	// Advanced
	"extensionWarning":   {kind: kindBool, def: constDef(true)},
	"dateStyle":          {kind: kindEnum, enum: []string{"absolute", "relative"}, def: constDef("absolute")},
	"iconSize":           {kind: kindInt, min: settingsMinIcon, max: settingsMaxIcon, def: constDef(int64(settingsIconDef))},
	"shortcutsInActions": {kind: kindBool, def: constDef(true)},
	// Privacy (DESIGN §22.6): Tidy Folder is off for folders that are synced
	// or on a network share unless the owner switches it on. Never part of a
	// configuration export, so an import can't switch it on.
	"tidyInCloud": {kind: kindBool, def: constDef(false)},
	// Open in VS Code and Git status in the Actions menu (examples, off by default)
	"exampleActions": {kind: kindBool, def: constDef(false)},
	// native app (§16.5): system-wide shortcut that brings Strom forward
	"globalHotkey": {kind: kindEnum, enum: []string{"off", "ctrl-opt-cmd-s", "ctrl-opt-cmd-f", "ctrl-opt-cmd-o"}, def: constDef("off")},
	// v0.8 (§17.4 / §17.5): json arrays, validated by their modules
	"workspaces":   {kind: kindJSON, def: emptyArrayDef, validate: validateWorkspacesSetting},
	"smartFolders": {kind: kindJSON, def: emptyArrayDef, validate: validateSmartSetting},
	// Connect to Server (§15.3): addresses without passwords
	"recentServers": {kind: kindJSON, def: emptyArrayDef, validate: validateRecentServersSetting},
}

func emptyArrayDef() any { return []any{} }

// SettingsDefaults returns the default value of every known key.
func SettingsDefaults() map[string]any {
	out := make(map[string]any, len(settingSpecs))
	for k, s := range settingSpecs {
		out[k] = s.def()
	}
	return out
}

// normalizeSetting validates a known key's value (from JSON or a plist)
// and returns its canonical form (bool, string or int64).
func normalizeSetting(key string, spec settingSpec, v any) (any, error) {
	switch spec.kind {
	case kindBool:
		if b, ok := v.(bool); ok {
			return b, nil
		}
		return nil, fmt.Errorf("%s must be true or false", key)
	case kindEnum:
		if s, ok := v.(string); ok {
			for _, e := range spec.enum {
				if s == e {
					return s, nil
				}
			}
		}
		return nil, fmt.Errorf("%s must be one of %s", key, strings.Join(spec.enum, ", "))
	case kindInt:
		var n int64
		ok := false
		switch x := v.(type) {
		case json.Number:
			if i, err := x.Int64(); err == nil {
				n, ok = i, true
			}
		case int64:
			n, ok = x, true
		case int:
			n, ok = int64(x), true
		case float64:
			if x == float64(int64(x)) {
				n, ok = int64(x), true
			}
		}
		if !ok || n < spec.min || n > spec.max {
			return nil, fmt.Errorf("%s must be an integer from %d to %d", key, spec.min, spec.max)
		}
		return n, nil
	case kindPath:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("%s must be a string", key)
		}
		// a folder name may end with a space ("Project " is not "Project",
		// QA2-01): the path is kept as it is, and spaces alone mean none
		if strings.TrimSpace(s) == "" {
			return "", nil
		}
		if len(s) > settingsMaxPath || strings.ContainsRune(s, 0) {
			return nil, fmt.Errorf("%s is not a valid path", key)
		}
		// The defaults domain can't give such a name back: a control
		// character makes every setting unreadable, a carriage return
		// comes back as a newline (another folder).
		if !plistTextOK(s) || strings.ContainsRune(s, '\r') {
			return nil, fmt.Errorf("%s can't be stored: the folder name contains a control character", key)
		}
		if !filepath.IsAbs(s) && s != "~" && !strings.HasPrefix(s, "~/") {
			return nil, fmt.Errorf("%s must be an absolute path", key)
		}
		return s, nil
	case kindJSON:
		if spec.validate == nil {
			return v, nil
		}
		nv, err := spec.validate(v)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", key, err)
		}
		return nv, nil
	}
	return v, nil
}

// checkUnknownValue makes sure an unknown key's value can be stored (as a
// plist value: no nulls inside, no non-finite numbers, no text that the
// defaults domain can't give back, see plistTextOK).
func checkUnknownValue(v any, depth int) error {
	if depth > plistMaxDepth {
		return fmt.Errorf("value nested too deeply")
	}
	switch x := v.(type) {
	case string:
		if !plistTextOK(x) {
			return errPlistText
		}
		return nil
	case bool, json.Number, int64, float64:
		return nil
	case []any:
		for _, e := range x {
			if err := checkUnknownValue(e, depth+1); err != nil {
				return err
			}
		}
		return nil
	case map[string]any:
		for k, e := range x {
			if !plistTextOK(k) {
				return errPlistText
			}
			if err := checkUnknownValue(e, depth+1); err != nil {
				return err
			}
		}
		return nil
	case nil:
		return fmt.Errorf("null is only allowed as a top-level value (it removes the key)")
	}
	return fmt.Errorf("unsupported value type %T", v)
}

var errPlistText = errors.New("text with control characters can't be stored")

// effectiveSettings applies defaults and drops invalid stored values of
// known keys (e.g. after a manual `defaults write` of the wrong type).
func effectiveSettings(stored map[string]any) map[string]any {
	out := make(map[string]any, len(stored)+len(settingSpecs))
	for k, v := range stored {
		out[k] = v
	}
	for k, spec := range settingSpecs {
		v, ok := stored[k]
		if ok {
			if nv, err := normalizeSetting(k, spec, v); err == nil {
				out[k] = nv
				continue
			}
		}
		out[k] = spec.def()
	}
	return out
}

func settingsSortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// ---------------------------------------------------------------- Settings

// Settings wraps a store with validation, a short read cache and the
// one-time migration of the legacy <config>/settings.json.
type Settings struct {
	store     SettingsStore
	configDir string

	mu       sync.Mutex
	migrated bool
	scrubbed bool
	cache    map[string]any // stored values
	cachedAt time.Time
}

// NewSettings creates the settings service. configDir is where a legacy
// settings.json is looked for.
func NewSettings(store SettingsStore, configDir string) *Settings {
	return &Settings{store: store, configDir: configDir}
}

// Store returns the backend.
func (s *Settings) Store() SettingsStore { return s.store }

func (s *Settings) storedLocked() (map[string]any, error) {
	if !s.migrated {
		s.migrated = true
		s.migrateLocked()
	}
	if s.cache != nil && time.Since(s.cachedAt) < settingsCacheTTL {
		return s.cache, nil
	}
	m, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	if !s.scrubbed {
		s.scrubbed = true
		m = s.scrubLocked(m)
	}
	s.cache, s.cachedAt = m, time.Now()
	return m, nil
}

// scrubLocked rewrites, once per run, recent servers that an earlier
// version stored with the password typed into the address, so the
// password does not stay in the preferences file and its backups. A
// stored value that is not a list of addresses is removed: nothing can use
// it, and it may hold such a password too.
func (s *Settings) scrubLocked(m map[string]any) map[string]any {
	const key = "recentServers"
	v, ok := m[key]
	if !ok {
		return m
	}
	nv, err := validateRecentServersSetting(v)
	if err == nil && sameSettingValue(v, nv) {
		return m
	}
	next := make(map[string]any, len(m))
	for k, x := range m {
		next[k] = x
	}
	if err != nil {
		err = s.store.Apply(nil, []string{key})
		delete(next, key)
	} else {
		err = s.store.Apply(map[string]any{key: nv}, nil)
		next[key] = nv
	}
	if err != nil {
		settingsLog("could not clean the stored recent servers: %v", err)
		return m
	}
	return next
}

// Effective returns all settings with defaults applied.
func (s *Settings) Effective() (map[string]any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.storedLocked()
	if err != nil {
		return nil, err
	}
	return effectiveSettings(m), nil
}

// Update validates patch (null = remove key) and writes the keys whose
// value actually changed. It returns the new effective settings.
func (s *Settings) Update(patch map[string]any) (map[string]any, error) {
	set := map[string]any{}
	var del []string
	for _, k := range settingsSortedKeys(patch) {
		v := patch[k]
		if len(k) > settingsMaxKeyLen || !settingsKeyRe.MatchString(k) {
			return nil, badRequest("invalid settings key: %q", k)
		}
		if v == nil {
			del = append(del, k)
			continue
		}
		if spec, ok := settingSpecs[k]; ok {
			nv, err := normalizeSetting(k, spec, v)
			if err != nil {
				return nil, badRequest("%v", err)
			}
			set[k] = nv
			continue
		}
		if err := checkUnknownValue(v, 0); err != nil {
			return nil, badRequest("%s: %v", k, err)
		}
		if data, err := json.Marshal(v); err == nil && len(data) > settingsMaxValue {
			return nil, &httpError{http.StatusRequestEntityTooLarge, fmt.Sprintf("%s is too large (max. 64 KiB)", k)}
		}
		set[k] = v
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	cur, err := s.storedLocked()
	if err != nil {
		return nil, err
	}
	next := make(map[string]any, len(cur)+len(set))
	for k, v := range cur {
		next[k] = v
	}
	changed := map[string]any{}
	for k, v := range set {
		if old, ok := cur[k]; !ok || !sameSettingValue(old, v) {
			changed[k] = v
		}
		next[k] = v
	}
	var removed []string
	for _, k := range del {
		if _, ok := cur[k]; ok {
			removed = append(removed, k)
		}
		delete(next, k)
	}
	if data, err := json.Marshal(next); err != nil {
		return nil, badRequest("settings cannot be encoded: %v", err)
	} else if len(data) > settingsMaxBytes {
		return nil, &httpError{http.StatusRequestEntityTooLarge, "settings are too large (max. 512 KiB)"}
	}
	if len(changed) > 0 || len(removed) > 0 {
		s.cache = nil
		if err := s.store.Apply(changed, removed); err != nil {
			return nil, err
		}
	}
	s.cache, s.cachedAt = next, time.Now()
	return effectiveSettings(next), nil
}

// Reset removes every stored key.
func (s *Settings) Reset() (map[string]any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.migrated = true // a reset must not resurrect legacy values
	s.cache = nil
	if err := s.store.Reset(); err != nil {
		return nil, err
	}
	s.cache, s.cachedAt = map[string]any{}, time.Now()
	return effectiveSettings(map[string]any{}), nil
}

// sameSettingValue compares two stored values (canonical JSON form, so
// int64(5), json.Number("5") and float64(5) are equal).
func sameSettingValue(a, b any) bool {
	ja, err1 := json.Marshal(a)
	jb, err2 := json.Marshal(b)
	return err1 == nil && err2 == nil && string(ja) == string(jb)
}

// migrateLocked imports the legacy <config>/settings.json (v0.4 draft,
// §10.4 keys) once: keys not yet stored are written, the file is renamed to
// settings.json.migrated. theme and showHidden are dropped (§12.1: no
// copies of global options).
func (s *Settings) migrateLocked() {
	if s.configDir == "" {
		return
	}
	legacy := filepath.Join(s.configDir, settingsLegacy)
	data, err := os.ReadFile(legacy)
	if err != nil {
		return
	}
	defer func() {
		if err := os.Rename(legacy, filepath.Join(s.configDir, settingsMigrated)); err != nil {
			settingsLog("could not rename legacy settings file: %v", err)
		}
	}()
	old, err := decodeJSONObject(data)
	if err != nil {
		settingsLog("legacy settings file is not valid JSON; skipped")
		return
	}
	if inner, ok := old["settings"].(map[string]any); ok {
		old = inner
	}
	rename := map[string]string{"startFolder": "newWindow", "startPath": "newWindowPath", "dateFormat": "dateStyle"}
	drop := map[string]bool{"theme": true, "showHidden": true}
	cur, err := s.store.Load()
	if err != nil {
		settingsLog("settings migration: %v", err)
		return
	}
	set := map[string]any{}
	for k, v := range old {
		if drop[k] || v == nil {
			continue
		}
		if nk, ok := rename[k]; ok {
			k = nk
		}
		if _, exists := cur[k]; exists {
			continue
		}
		if len(k) > settingsMaxKeyLen || !settingsKeyRe.MatchString(k) {
			continue
		}
		if spec, ok := settingSpecs[k]; ok {
			nv, err := normalizeSetting(k, spec, v)
			if err != nil {
				continue
			}
			v = nv
		} else if checkUnknownValue(v, 0) != nil {
			continue
		}
		set[k] = v
	}
	if len(set) == 0 {
		return
	}
	if err := s.store.Apply(set, nil); err != nil {
		settingsLog("settings migration: %v", err)
		return
	}
	settingsLog("migrated %d legacy settings into %s store", len(set), s.store.Kind())
}

// ---------------------------------------------------------------- API wiring

// SetSettings installs the settings service (main shares one instance with
// the start-folder logic). Without it a default one is created lazily.
func (a *API) SetSettings(s *Settings) {
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	if a.state == nil {
		a.state = map[string]any{}
	}
	a.state["settings"] = s
}

// Settings returns the settings service.
func (a *API) Settings() *Settings {
	return a.State("settings", func() any {
		useDefaults := settingsUseDefaultsStore && settingsGOOS == "darwin" && !a.actTestMode()
		return NewSettings(NewSettingsStore(a.opts.ConfigDir, useDefaults), a.opts.ConfigDir)
	}).(*Settings)
}

// settingBool returns a boolean setting (default on error).
func (a *API) settingBool(key string) bool {
	def, _ := settingSpecs[key].def().(bool)
	eff, err := a.Settings().Effective()
	if err != nil {
		return def
	}
	if b, ok := eff[key].(bool); ok {
		return b
	}
	return def
}

func (a *API) settingsResponse(w http.ResponseWriter, eff map[string]any) {
	s := a.Settings()
	resp := map[string]any{
		"settings": eff,
		"defaults": SettingsDefaults(),
		"store":    s.store.Kind(),
		"domain":   "cz.strom.app",
	}
	if fs, ok := s.store.(*fileStore); ok {
		resp["file"] = fs.path
	}
	writeJSON(w, http.StatusOK, resp)
}

func (a *API) settingsHandler(w http.ResponseWriter, r *http.Request) {
	s := a.Settings()
	switch r.Method {
	case http.MethodGet:
		eff, err := s.Effective()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "cannot read settings: "+err.Error())
			return
		}
		a.settingsResponse(w, eff)
	case http.MethodPost:
		var raw struct {
			Settings json.RawMessage `json:"settings"`
			Reset    bool            `json:"reset"`
		}
		if err := decode(w, r, &raw); err != nil {
			fail(w, err)
			return
		}
		if raw.Reset {
			eff, err := s.Reset()
			if err != nil {
				writeErr(w, http.StatusInternalServerError, "cannot reset settings: "+err.Error())
				return
			}
			a.settingsResponse(w, eff)
			return
		}
		if len(raw.Settings) == 0 || string(raw.Settings) == "null" {
			fail(w, badRequest("missing settings object"))
			return
		}
		patch, err := decodeJSONObject(raw.Settings)
		if err != nil {
			fail(w, badRequest("settings must be a JSON object"))
			return
		}
		eff, err := s.Update(patch)
		if err != nil {
			if _, ok := err.(*httpError); ok {
				fail(w, err)
			} else {
				writeErr(w, http.StatusInternalServerError, "cannot save settings: "+err.Error())
			}
			return
		}
		a.settingsResponse(w, eff)
	default:
		w.Header().Set("Allow", "GET, POST")
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// ---------------------------------------------------------------- start folder

// FinderNewWindowFunc resolves Finder's "New Finder windows show" target
// (NewWindowTarget / NewWindowTargetPath) to a folder. ok is false when
// unknown. The Finder module registers one with RegisterFinderNewWindow.
type FinderNewWindowFunc func(home string) (path string, ok bool)

var finderNewWindow FinderNewWindowFunc

// RegisterFinderNewWindow installs the Finder resolver (call from init()).
func RegisterFinderNewWindow(f FinderNewWindowFunc) { finderNewWindow = f }

// StartFolder picks the folder for a new window from the effective
// settings (newWindow = finder | home | last | custom). Anything missing or
// not a directory falls back to home.
func StartFolder(eff map[string]any, home string) string {
	str := func(k string) string { s, _ := eff[k].(string); return s }
	pick := func(p string) string {
		if p == "" {
			return home
		}
		if x, err := ExpandPath(p, home); err == nil {
			if fi, err := os.Stat(x); err == nil && fi.IsDir() {
				return x
			}
		}
		return home
	}
	switch str("newWindow") {
	case "last":
		return pick(str("lastPath"))
	case "custom":
		return pick(str("newWindowPath"))
	case "finder":
		if finderNewWindow != nil {
			if p, ok := finderNewWindow(home); ok {
				return pick(p)
			}
		}
	}
	return home
}
