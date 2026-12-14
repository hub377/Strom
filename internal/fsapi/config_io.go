package fsapi

// Export and import of the owner's configuration (PLAN §4 E6, DESIGN §12.7).
//
//	GET  /api/config/export[?privacy=1]  → the file itself (download, Content-Disposition)
//	POST /api/config/export {"privacy"}  → {"path","counts"}: written into Downloads (test mode: <data>/exports)
//	GET  /api/config/files               → {"exports":[file…],"backups":[file…]}  files to import from
//	POST /api/config/preview {source…}   → ConfigPreview: what an import would change
//	POST /api/config/import  {source…, "sections":[…], "privacy", "allowLess", "skipMissing"}
//	                                     → {"ok","backup","preview"}
//	POST /api/config/undo {"backup"}     → {"ok","backup"}: puts back the configuration saved before an import
//
// source is {"path": file} or {"config": {…the file's JSON…}}.
//
// The file is one JSON document, {"format":"strom-config","version":1,
// "exported":ms,"app":version, "settings":{…}, "pins":[…], "rules":[…],
// "workspaces":[…], "smartFolders":[…], "privacy":{"folders":[…]}?}. A
// section that is missing is left alone on import. Paths in the home folder
// are written as ~/…, so they fit the home folder of another Mac. A file
// with a newer version is refused (written by a newer Strom).
//
// Never in it: API keys (they live in the Keychain and are never read
// here), the launch token, Strom Mind's index or anything it derived, the
// last folder, recent servers and unknown settings keys. Settings are an
// allowlist (configSettingKeys).
//
// Privacy levels are in it only when the owner ticks the box on export
// (the file then holds the paths of the folders set to Off, Local or
// Cloud). On import they are applied only when ticked again, and an import
// never makes a folder less private by itself: a change from Off to Local or
// Cloud, or from Local to Cloud, is listed apart and applied only with
// "allowLess"; stricter levels are applied first, before anything else
// changes. Existing privacy levels are never removed by an import.
//
// Imported rules arrive turned off (the owner turns them on in Rules after
// checking them), so nothing moves a file on this Mac because of a file
// from another one. Before an import changes anything, the configuration as
// it is (privacy levels included) is saved in <data>/config-backups (the
// newest configBackupKeep are kept); Undo restores it exactly, rules on as
// they were. Items whose folder does not exist on this Mac are listed in
// the preview and, with "skipMissing", left out.
//
// Closed to agents: none of these routes is in mcpRoutes, and the handlers
// refuse MCP requests themselves.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"

	"strom/internal/ai"
	"strom/internal/appdirs"
)

const (
	configFormat      = "strom-config"
	configVersion     = 1
	configMaxBytes    = 4 << 20
	configBackupDir   = "config-backups"
	configBackupKeep  = 10
	configBackupStart = "before-import-"
)

// configSettingKeys are the settings an export carries: the choices made
// in Settings. Not: lastPath (where the window was), recentServers (a
// history of addresses), workspaces and smartFolders (own sections),
// tidyInCloud (a permission given on one Mac: an import can't give it), and
// keys this version does not know (configSettingExcluded lists the rest
// on purpose; TestConfigExportCoversEverySetting keeps the two in step).
var configSettingKeys = []string{"newWindow", "newWindowPath", "view", "foldersFirst", "singleClick", "confirmTrash",
	"appearance", "look", "showFinderFavorites", "showVolumes", "showCloud", "showTags", "extensionWarning", "dateStyle",
	"iconSize", "shortcutsInActions", "exampleActions", "globalHotkey"}

// configSettingExcluded are the known settings an export leaves out on
// purpose.
var configSettingExcluded = []string{"lastPath", "recentServers", "workspaces", "smartFolders", "tidyInCloud"}

// configSections in the order of the preview.
var configSections = []string{"settings", "pins", "rules", "workspaces", "smartFolders", "privacy"}

// ConfigFile is the exported document.
type ConfigFile struct {
	Format       string         `json:"format"`
	Version      int            `json:"version"`
	Exported     int64          `json:"exported"`
	App          string         `json:"app"`
	Settings     map[string]any `json:"settings,omitempty"`
	Pins         *[]Pin         `json:"pins,omitempty"`
	Rules        *[]Rule        `json:"rules,omitempty"`
	Workspaces   *[]Workspace   `json:"workspaces,omitempty"`
	SmartFolders *[]SmartFolder `json:"smartFolders,omitempty"`
	Privacy      *ConfigPrivacy `json:"privacy,omitempty"`
}

// ConfigPrivacy is the privacy section.
type ConfigPrivacy struct {
	Folders []ai.FolderLevel `json:"folders"`
}

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		a.mux.HandleFunc("/api/config/export", a.configExportHandler) // GET + POST
		get("/api/config/files", a.configFiles)
		post("/api/config/preview", a.configPreviewHandler)
		post("/api/config/import", a.configImportHandler)
		post("/api/config/undo", a.configUndoHandler)
	})
}

// ---------------------------------------------------------------- paths

// tildePath writes a path in the home folder as ~/….
func (a *API) tildePath(p string) string {
	home := a.opts.Home
	if home == "" || home == "/" || p == "" {
		return p
	}
	if p == home {
		return "~"
	}
	if strings.HasPrefix(p, home+"/") {
		return "~" + p[len(home):]
	}
	return p
}

// hereExists reports whether a path from the file (absolute or ~) exists
// on this Mac.
func (a *API) hereExists(p string) bool {
	q, err := a.cleanPath(p)
	if err != nil {
		return false
	}
	_, err = os.Stat(q)
	return err == nil
}

// ---------------------------------------------------------------- export

// configBuild collects the configuration as it is now.
func (a *API) configBuild(withPrivacy bool) (ConfigFile, error) {
	cf := ConfigFile{Format: configFormat, Version: configVersion, Exported: time.Now().UnixMilli(), App: AppVersion}
	eff, err := a.Settings().Effective()
	if err != nil {
		return cf, err
	}
	cf.Settings = map[string]any{}
	for _, k := range configSettingKeys {
		if v, ok := eff[k]; ok {
			if k == "newWindowPath" {
				if s, _ := v.(string); s != "" {
					v = a.tildePath(s)
				}
			}
			cf.Settings[k] = v
		}
	}
	pins := a.loadPins()
	for i := range pins {
		pins[i].Path = a.tildePath(pins[i].Path)
	}
	cf.Pins = &pins
	rules := a.rulesEngine().snapshot()
	for i := range rules {
		rules[i].EnabledAt = 0
		rules[i].Folder = a.tildePath(rules[i].Folder)
		acts := make([]RuleAction, len(rules[i].Actions))
		copy(acts, rules[i].Actions)
		for k := range acts {
			acts[k].To = a.tildePath(acts[k].To)
		}
		rules[i].Actions = acts
	}
	cf.Rules = &rules
	ws, err := a.workspaces()
	if err != nil {
		return cf, err
	}
	for i := range ws {
		for p := range ws[i].Panes {
			for t := range ws[i].Panes[p].Tabs {
				ws[i].Panes[p].Tabs[t].Path = a.tildePath(ws[i].Panes[p].Tabs[t].Path)
			}
		}
	}
	cf.Workspaces = &ws
	sf, err := a.smartFolders()
	if err != nil {
		return cf, err
	}
	for i := range sf {
		sf[i].Scope = a.tildePath(sf[i].Scope)
	}
	cf.SmartFolders = &sf
	if withPrivacy {
		list := a.aiService().Privacy.List()
		for i := range list {
			list[i].Path = a.tildePath(list[i].Path)
		}
		cf.Privacy = &ConfigPrivacy{Folders: list}
	}
	return cf, nil
}

func configCounts(cf ConfigFile) map[string]int {
	out := map[string]int{"settings": len(cf.Settings)}
	if cf.Pins != nil {
		out["pins"] = len(*cf.Pins)
	}
	if cf.Rules != nil {
		out["rules"] = len(*cf.Rules)
	}
	if cf.Workspaces != nil {
		out["workspaces"] = len(*cf.Workspaces)
	}
	if cf.SmartFolders != nil {
		out["smartFolders"] = len(*cf.SmartFolders)
	}
	if cf.Privacy != nil {
		out["privacy"] = len(cf.Privacy.Folders)
	}
	return out
}

func (a *API) configExportHandler(w http.ResponseWriter, r *http.Request) {
	if denyAgent(w, r) || !allow(w, r, http.MethodGet, http.MethodPost) {
		return
	}
	withPrivacy := r.URL.Query().Get("privacy") == "1"
	if r.Method == http.MethodPost {
		var req struct {
			Privacy bool `json:"privacy"`
		}
		if err := decode(w, r, &req); err != nil {
			fail(w, err)
			return
		}
		withPrivacy = req.Privacy
	}
	cf, err := a.configBuild(withPrivacy)
	if err != nil {
		fail(w, err)
		return
	}
	data, err := json.MarshalIndent(cf, "", "  ")
	if err != nil {
		fail(w, err)
		return
	}
	data = append(data, '\n')
	name := "Strom-config-" + time.Now().Format("2006-01-02-150405")
	if r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.json"`)
		w.Header().Set("Cache-Control", "no-store")
		w.Write(data)
		return
	}
	dir, err := a.exportDir("Exports")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not create the folder for the export: "+errMessage(err))
		return
	}
	// leave guard: the configuration (with privacy levels: the names of the
	// folders the owner keeps private) must not land in a synced folder unasked
	var ok bool
	if dir, ok = a.exportLeaveGuard(w, r, dir, filepath.Join(a.opts.ConfigDir, "exports")); !ok {
		return
	}
	out, err := writeNewFile(dir, name, ".json", data)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not save the configuration: "+errMessage(err))
		return
	}
	appLog("config: exported (privacy levels: %v)", withPrivacy)
	a.NotifyChanged(dir)
	writeJSON(w, http.StatusOK, map[string]any{"path": out, "counts": configCounts(cf)})
}

// ---------------------------------------------------------------- files

// ConfigFileInfo is a file offered for import.
type ConfigFileInfo struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
}

func listConfigFiles(dir, prefix string) []ConfigFileInfo {
	out := []ConfigFileInfo{}
	des, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, de := range des {
		n := de.Name()
		if !strings.HasPrefix(n, prefix) || !strings.HasSuffix(n, ".json") || !de.Type().IsRegular() {
			continue
		}
		fi, err := de.Info()
		if err != nil {
			continue
		}
		out = append(out, ConfigFileInfo{Name: n, Path: filepath.Join(dir, n), Size: fi.Size(), Modified: fi.ModTime().UnixMilli()})
	}
	sort.Slice(out, func(i, k int) bool { return out[i].Modified > out[k].Modified })
	return out
}

func (a *API) configBackupsDir() string { return filepath.Join(a.opts.ConfigDir, configBackupDir) }

func (a *API) configFiles(w http.ResponseWriter, r *http.Request) {
	if denyAgent(w, r) {
		return
	}
	exports := listConfigFiles(filepath.Join(a.diagHome(), "Downloads"), "Strom-config-")
	exports = append(exports, listConfigFiles(filepath.Join(a.opts.ConfigDir, "exports"), "Strom-config-")...)
	sort.Slice(exports, func(i, k int) bool { return exports[i].Modified > exports[k].Modified })
	writeJSON(w, http.StatusOK, map[string]any{"exports": exports, "backups": listConfigFiles(a.configBackupsDir(), configBackupStart)})
}

// ---------------------------------------------------------------- reading

type configSource struct {
	Path   string          `json:"path"`
	Config json.RawMessage `json:"config"`
}

func (a *API) readConfigSource(src configSource) (ConfigFile, error) {
	var data []byte
	switch {
	case len(src.Config) > 0 && string(src.Config) != "null":
		data = src.Config
	case src.Path != "":
		p, err := a.cleanPath(src.Path)
		if err != nil {
			return ConfigFile{}, err
		}
		f, err := os.Open(p)
		if err != nil {
			return ConfigFile{}, badRequest("Could not open the file: %s", errMessage(err))
		}
		defer f.Close()
		if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
			return ConfigFile{}, badRequest("Not a file")
		}
		data, err = io.ReadAll(io.LimitReader(f, configMaxBytes+1))
		if err != nil {
			return ConfigFile{}, badRequest("Could not read the file: %s", errMessage(err))
		}
	default:
		return ConfigFile{}, badRequest("Choose a file to import")
	}
	if len(data) > configMaxBytes {
		return ConfigFile{}, badRequest("The file is too large for a Strom configuration")
	}
	var cf ConfigFile
	if err := json.Unmarshal(data, &cf); err != nil {
		return ConfigFile{}, badRequest("This is not a Strom configuration file (%s)", cleanJSONErr(err))
	}
	if cf.Format != configFormat {
		return ConfigFile{}, badRequest("This is not a Strom configuration file")
	}
	if cf.Version < 1 {
		return ConfigFile{}, badRequest("The file has no format version")
	}
	if cf.Version > configVersion {
		return ConfigFile{}, badRequest("The file was written by a newer Strom (format %d). Update Strom to import it.", cf.Version)
	}
	return cf, nil
}

// ---------------------------------------------------------------- preview

// ConfigItem is one item of a section in the preview.
type ConfigItem struct {
	Name    string `json:"name"`
	Path    string `json:"path,omitempty"`
	Change  string `json:"change"` // "add" | "change" | "remove" | "same"
	Missing bool   `json:"missing,omitempty"`
	From    string `json:"from,omitempty"`
	To      string `json:"to,omitempty"`
}

// ConfigSection is one section of the preview.
type ConfigSection struct {
	Present bool         `json:"present"`
	Add     int          `json:"add"`
	Change  int          `json:"change"`
	Remove  int          `json:"remove"`
	Same    int          `json:"same"`
	Missing int          `json:"missing"`
	Items   []ConfigItem `json:"items"`
}

// ConfigPreview is POST /api/config/preview.
type ConfigPreview struct {
	Version  int                       `json:"version"`
	Exported int64                     `json:"exported"`
	App      string                    `json:"app"`
	Sections map[string]*ConfigSection `json:"sections"`
	// Privacy: Less lists the folders an import would make less private
	// (applied only with allowLess); Stricter the ones it makes more private.
	Privacy struct {
		Present  bool         `json:"present"`
		Stricter []ConfigItem `json:"stricter"`
		Less     []ConfigItem `json:"less"`
		Same     int          `json:"same"`
	} `json:"privacy"`
	Notes []string `json:"notes"`
}

func newSection(present bool) *ConfigSection {
	return &ConfigSection{Present: present, Items: []ConfigItem{}}
}

func (s *ConfigSection) add(it ConfigItem) {
	switch it.Change {
	case "add":
		s.Add++
	case "change":
		s.Change++
	case "remove":
		s.Remove++
	default:
		s.Same++
	}
	if it.Missing {
		s.Missing++
	}
	s.Items = append(s.Items, it)
}

func settingText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// configPreview compares the file with the configuration as it is.
func (a *API) configPreview(cf ConfigFile) (ConfigPreview, error) {
	cur, err := a.configBuild(true)
	if err != nil {
		return ConfigPreview{}, err
	}
	pv := ConfigPreview{Version: cf.Version, Exported: cf.Exported, App: cf.App, Sections: map[string]*ConfigSection{}, Notes: []string{}}
	pv.Privacy.Stricter, pv.Privacy.Less = []ConfigItem{}, []ConfigItem{}

	// settings: by key, only the allowlisted keys; others are ignored
	s := newSection(cf.Settings != nil)
	allowed := map[string]bool{}
	for _, k := range configSettingKeys {
		allowed[k] = true
	}
	ignored := 0
	for _, k := range settingsSortedKeys(cf.Settings) {
		if !allowed[k] {
			ignored++
			continue
		}
		v := cf.Settings[k]
		it := ConfigItem{Name: k, From: settingText(cur.Settings[k]), To: settingText(v), Change: "change"}
		if sameSettingValue(normalizeImported(k, v), cur.Settings[k]) {
			it.Change = "same"
		}
		if k == "newWindowPath" {
			if p, _ := v.(string); p != "" {
				it.Path, it.Missing = p, !a.hereExists(p)
			}
		}
		s.add(it)
	}
	if ignored > 0 {
		pv.Notes = append(pv.Notes, fmt.Sprintf("%d settings this version of Strom does not know are left out.", ignored))
	}
	pv.Sections["settings"] = s

	// pins: by path
	s = newSection(cf.Pins != nil)
	if cf.Pins != nil {
		have := map[string]Pin{}
		for _, p := range *cur.Pins {
			have[p.Path] = p
		}
		seen := map[string]bool{}
		for _, p := range *cf.Pins {
			key := a.tildeOf(p.Path)
			seen[key] = true
			it := ConfigItem{Name: pinName(p), Path: key, Missing: !a.hereExists(p.Path), Change: "add"}
			if o, ok := have[key]; ok {
				it.Change = "same"
				if pinName(o) != pinName(p) {
					it.Change, it.From, it.To = "change", pinName(o), pinName(p)
				}
			}
			s.add(it)
		}
		for _, p := range *cur.Pins {
			if !seen[p.Path] {
				s.add(ConfigItem{Name: pinName(p), Path: p.Path, Change: "remove"})
			}
		}
	}
	pv.Sections["pins"] = s

	// rules: by id
	s = newSection(cf.Rules != nil)
	if cf.Rules != nil {
		have := map[string]Rule{}
		for _, r := range *cur.Rules {
			have[r.ID] = r
		}
		seen := map[string]bool{}
		for _, r := range *cf.Rules {
			seen[r.ID] = true
			it := ConfigItem{Name: r.Name, Path: a.tildeOf(r.Folder), Missing: !a.hereExists(r.Folder), Change: "add"}
			if o, ok := have[r.ID]; ok && r.ID != "" {
				it.Change = "change"
				x, y := o, r
				x.Enabled, y.Enabled = false, false
				y.Folder = a.tildeOf(y.Folder)
				if ruleJSON(x) == ruleJSON(y) {
					it.Change = "same"
				}
			}
			s.add(it)
		}
		for _, r := range *cur.Rules {
			if !seen[r.ID] {
				s.add(ConfigItem{Name: r.Name, Path: r.Folder, Change: "remove"})
			}
		}
		if len(*cf.Rules) > 0 {
			pv.Notes = append(pv.Notes, "Imported rules arrive turned off. Check them in Rules and turn them on there.")
		}
	}
	pv.Sections["rules"] = s

	// workspaces: by id
	s = newSection(cf.Workspaces != nil)
	if cf.Workspaces != nil {
		have := map[string]Workspace{}
		for _, w := range *cur.Workspaces {
			have[w.ID] = w
		}
		seen := map[string]bool{}
		for _, w := range *cf.Workspaces {
			seen[w.ID] = true
			it := ConfigItem{Name: w.Name, Change: "add", Missing: !a.workspaceHere(w)}
			if o, ok := have[w.ID]; ok && w.ID != "" {
				it.Change = "change"
				o.Created, w.Created = 0, 0
				if reflect.DeepEqual(o, a.tildeWorkspace(w)) {
					it.Change = "same"
				}
			}
			s.add(it)
		}
		for _, w := range *cur.Workspaces {
			if !seen[w.ID] {
				s.add(ConfigItem{Name: w.Name, Change: "remove"})
			}
		}
	}
	pv.Sections["workspaces"] = s

	// smart folders: by id
	s = newSection(cf.SmartFolders != nil)
	if cf.SmartFolders != nil {
		have := map[string]SmartFolder{}
		for _, x := range *cur.SmartFolders {
			have[x.ID] = x
		}
		seen := map[string]bool{}
		for _, x := range *cf.SmartFolders {
			seen[x.ID] = true
			scope := x.Scope
			if scope == "" {
				scope = "~"
			}
			it := ConfigItem{Name: x.Name, Path: a.tildeOf(scope), Missing: !a.hereExists(scope), Change: "add"}
			if o, ok := have[x.ID]; ok && x.ID != "" {
				it.Change = "change"
				if b1, _ := json.Marshal(o); string(b1) == smartJSON(x, a) {
					it.Change = "same"
				}
			}
			s.add(it)
		}
		for _, x := range *cur.SmartFolders {
			if !seen[x.ID] {
				s.add(ConfigItem{Name: x.Name, Path: x.Scope, Change: "remove"})
			}
		}
	}
	pv.Sections["smartFolders"] = s

	// privacy: never removes a level; less private only with allowLess
	s = newSection(cf.Privacy != nil)
	if cf.Privacy != nil {
		pv.Privacy.Present = true
		priv := a.aiService().Privacy
		for _, fl := range cf.Privacy.Folders {
			ch, ok := a.privacyChange(priv, fl)
			if !ok {
				continue
			}
			switch {
			case ch.Change == "same":
				pv.Privacy.Same++
			case ch.From != "" && levelRank(ch.To) > levelRank(ch.From):
				pv.Privacy.Less = append(pv.Privacy.Less, ch)
			default:
				pv.Privacy.Stricter = append(pv.Privacy.Stricter, ch)
			}
			s.add(ch)
		}
	}
	pv.Sections["privacy"] = s
	return pv, nil
}

// levelRank orders privacy levels from most to least private.
func levelRank(l string) int {
	switch l {
	case ai.LevelOff:
		return 0
	case ai.LevelCloud:
		return 2
	}
	return 1
}

// privacyChange compares one imported level with the effective level here.
func (a *API) privacyChange(priv *ai.Privacy, fl ai.FolderLevel) (ConfigItem, bool) {
	switch fl.Level {
	case ai.LevelOff, ai.LevelLocal, ai.LevelCloud:
	default:
		return ConfigItem{}, false
	}
	p, err := a.cleanPath(fl.Path)
	if err != nil {
		return ConfigItem{}, false
	}
	from := priv.Level(p)
	it := ConfigItem{Name: filepath.Base(p), Path: a.tildePath(p), From: from, To: fl.Level, Change: "change", Missing: !a.hereExists(p)}
	if from == fl.Level {
		it.Change = "same"
	}
	return it, true
}

func pinName(p Pin) string {
	if n := strings.TrimSpace(p.Name); n != "" {
		return n
	}
	return filepath.Base(p.Path)
}

// tildeOf writes a path from the file the way this Mac's export would.
func (a *API) tildeOf(p string) string {
	q, err := a.cleanPath(p)
	if err != nil {
		return p
	}
	return a.tildePath(q)
}

func ruleJSON(r Rule) string {
	r.EnabledAt = 0
	b, _ := json.Marshal(r)
	return string(b)
}

func smartJSON(x SmartFolder, a *API) string {
	list := []SmartFolder{x}
	if normalizeSmart(list) != nil {
		return ""
	}
	list[0].Scope = a.tildeOf(list[0].Scope)
	b, _ := json.Marshal(list[0])
	return string(b)
}

func (a *API) tildeWorkspace(w Workspace) Workspace {
	out := w
	out.Panes = make([]WorkspacePane, len(w.Panes))
	for i, p := range w.Panes {
		np := WorkspacePane{Active: p.Active, Tabs: make([]WorkspaceTab, len(p.Tabs))}
		for k, t := range p.Tabs {
			np.Tabs[k] = WorkspaceTab{Path: a.tildeOf(t.Path), View: t.View}
		}
		out.Panes[i] = np
	}
	return out
}

// workspaceHere: at least one tab of the workspace exists on this Mac.
func (a *API) workspaceHere(w Workspace) bool {
	for _, p := range w.Panes {
		for _, t := range p.Tabs {
			if a.hereExists(t.Path) {
				return true
			}
		}
	}
	return false
}

// normalizeImported gives an imported setting its stored form (JSON
// numbers become int64) for comparison.
func normalizeImported(k string, v any) any {
	if spec, ok := settingSpecs[k]; ok {
		if nv, err := normalizeSetting(k, spec, v); err == nil {
			return nv
		}
	}
	return v
}

func (a *API) configPreviewHandler(w http.ResponseWriter, r *http.Request) {
	if denyAgent(w, r) {
		return
	}
	var src configSource
	if err := decodeLimit(w, r, &src, configMaxBytes+64<<10); err != nil {
		fail(w, err)
		return
	}
	cf, err := a.readConfigSource(src)
	if err != nil {
		fail(w, err)
		return
	}
	pv, err := a.configPreview(cf)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, pv)
}

// ---------------------------------------------------------------- import

type configImportReq struct {
	configSource
	Sections    []string `json:"sections"`
	Privacy     bool     `json:"privacy"`
	AllowLess   bool     `json:"allowLess"`
	SkipMissing bool     `json:"skipMissing"`
}

// configPlan is a validated import: every value in its stored form.
type configPlan struct {
	settings     map[string]any
	pins         *[]Pin
	rules        *[]Rule
	workspaces   *[]Workspace
	smartFolders *[]SmartFolder
	stricter     []ai.FolderLevel // applied first
	less         []ai.FolderLevel // only with allowLess
	exact        *[]ai.FolderLevel
}

// configPlanFor validates everything before anything is written. restore:
// an undo (rules keep their state; privacy levels become exactly the
// file's).
func (a *API) configPlanFor(cf ConfigFile, req configImportReq, restore bool) (configPlan, error) {
	want := map[string]bool{}
	if len(req.Sections) == 0 || restore {
		for _, s := range configSections {
			want[s] = true
		}
	}
	for _, s := range req.Sections {
		want[s] = true
	}
	var pl configPlan
	if want["settings"] && cf.Settings != nil {
		pl.settings = map[string]any{}
		for _, k := range configSettingKeys {
			v, ok := cf.Settings[k]
			if !ok {
				continue
			}
			if k == "newWindowPath" {
				if s, _ := v.(string); s != "" && req.SkipMissing && !a.hereExists(s) {
					continue
				}
			}
			nv, err := normalizeSetting(k, settingSpecs[k], v)
			if err != nil {
				return pl, badRequest("Settings: %v", err)
			}
			pl.settings[k] = nv
		}
	}
	if want["pins"] && cf.Pins != nil {
		in := []Pin{}
		for _, p := range *cf.Pins {
			if req.SkipMissing && !a.hereExists(p.Path) {
				continue
			}
			in = append(in, p)
		}
		pins, err := a.normalizePins(in)
		if err != nil {
			return pl, badRequest("Pinned items: %s", errMessage(err))
		}
		pl.pins = &pins
	}
	if want["rules"] && cf.Rules != nil {
		in := []Rule{}
		for _, r := range *cf.Rules {
			if req.SkipMissing && !a.hereExists(r.Folder) {
				continue
			}
			if !restore || !a.hereExists(r.Folder) {
				r.Enabled = false // imported rules arrive turned off
			}
			r.EnabledAt = 0
			in = append(in, r)
		}
		rules, err := a.validateRules(in, nil, time.Now())
		if err != nil {
			return pl, err
		}
		pl.rules = &rules
	}
	if want["workspaces"] && cf.Workspaces != nil {
		in := []Workspace{}
		now := time.Now().UnixMilli()
		for _, w := range *cf.Workspaces {
			if req.SkipMissing && !a.workspaceHere(w) {
				continue
			}
			if w.ID == "" {
				w.ID = "w" + newRuleID()
			}
			if w.Created <= 0 {
				w.Created = now
			}
			in = append(in, w)
		}
		if err := normalizeWorkspaces(in); err != nil {
			return pl, badRequest("Workspaces: %v", err)
		}
		pl.workspaces = &in
	}
	if want["smartFolders"] && cf.SmartFolders != nil {
		in := []SmartFolder{}
		for _, x := range *cf.SmartFolders {
			scope := x.Scope
			if scope == "" {
				scope = "~"
			}
			if req.SkipMissing && !a.hereExists(scope) {
				continue
			}
			in = append(in, x)
		}
		if err := normalizeSmart(in); err != nil {
			return pl, badRequest("Smart folders: %v", err)
		}
		pl.smartFolders = &in
	}
	if cf.Privacy != nil && (restore || (want["privacy"] && req.Privacy)) {
		priv := a.aiService().Privacy
		if priv.FailClosed() {
			return pl, badRequest("The privacy settings could not be read; restore them or start over first")
		}
		exact := []ai.FolderLevel{}
		for _, fl := range cf.Privacy.Folders {
			ch, ok := a.privacyChange(priv, fl)
			if !ok {
				return pl, badRequest("Privacy levels: %q is not a level", fl.Level)
			}
			p, _ := a.cleanPath(fl.Path)
			lv := ai.FolderLevel{Path: p, Level: fl.Level}
			exact = append(exact, lv)
			switch {
			case restore || ch.Change == "same":
			case levelRank(ch.To) > levelRank(ch.From):
				if ch.Missing && req.SkipMissing {
					continue
				}
				pl.less = append(pl.less, lv)
			default:
				pl.stricter = append(pl.stricter, lv) // a stricter level is set even for a missing folder
			}
		}
		if restore {
			pl.exact = &exact
		}
	}
	return pl, nil
}

// configApply writes a validated plan. Privacy first when it gets
// stricter, so nothing is less private for a moment.
func (a *API) configApply(pl configPlan, allowLess bool) error {
	priv := a.aiService().Privacy
	var errs []string
	setLevel := func(path, level string) {
		if err := priv.Set(path, level); err != nil {
			errs = append(errs, "privacy: "+err.Error())
			return
		}
		a.eventHub().Broadcast(map[string]any{"type": "mind", "what": "privacy", "path": path})
	}
	for _, fl := range pl.stricter {
		setLevel(fl.Path, fl.Level)
	}
	if pl.exact != nil {
		want := map[string]string{}
		for _, fl := range *pl.exact {
			want[fl.Path] = fl.Level
		}
		// stricter ones first, then the rest, then removals
		for _, fl := range *pl.exact {
			if levelRank(fl.Level) <= levelRank(priv.Level(fl.Path)) {
				setLevel(fl.Path, fl.Level)
			}
		}
		for _, fl := range *pl.exact {
			if priv.Level(fl.Path) != fl.Level {
				setLevel(fl.Path, fl.Level)
			}
		}
		for _, fl := range priv.List() {
			if _, ok := want[fl.Path]; !ok {
				setLevel(fl.Path, "inherit")
			}
		}
	}
	if pl.settings != nil && len(pl.settings) > 0 {
		patch := map[string]any{}
		for k, v := range pl.settings {
			patch[k] = v
		}
		if _, err := a.Settings().Update(patch); err != nil {
			errs = append(errs, "settings: "+errMessage(err))
		}
	}
	if pl.workspaces != nil {
		if err := a.saveSettingList("workspaces", *pl.workspaces); err != nil {
			errs = append(errs, "workspaces: "+errMessage(err))
		}
	}
	if pl.smartFolders != nil {
		if err := a.saveSettingList("smartFolders", *pl.smartFolders); err != nil {
			errs = append(errs, "smart folders: "+errMessage(err))
		}
	}
	if pl.pins != nil {
		a.pinsMu.Lock()
		err := a.savePinsLocked(*pl.pins)
		a.pinsMu.Unlock()
		if err != nil {
			errs = append(errs, "pinned items: "+errMessage(err))
		}
	}
	if pl.rules != nil {
		if _, err := a.rulesEngine().save(*pl.rules); err != nil {
			errs = append(errs, "rules: "+errMessage(err))
		}
	}
	if allowLess {
		for _, fl := range pl.less {
			setLevel(fl.Path, fl.Level)
		}
	}
	if len(pl.stricter) > 0 || len(pl.less) > 0 || pl.exact != nil {
		a.treeDrop(a.treeOff(), "privacy levels imported")
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

// configBackup saves the configuration as it is (privacy levels included)
// and keeps the newest configBackupKeep backups.
func (a *API) configBackup() (string, error) {
	cf, err := a.configBuild(true)
	if err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(cf, "", "  ")
	if err != nil {
		return "", err
	}
	dir := a.configBackupsDir()
	if err := appdirs.EnsurePrivateDir(dir); err != nil {
		return "", err
	}
	p, err := writeNewFile(dir, configBackupStart+time.Now().Format("2006-01-02-150405"), ".json", append(data, '\n'))
	if err != nil {
		return "", err
	}
	list := listConfigFiles(dir, configBackupStart)
	for i := configBackupKeep; i < len(list); i++ {
		os.Remove(list[i].Path) // our own backups: removed, not trashed
	}
	return filepath.Base(p), nil
}

func (a *API) configImportHandler(w http.ResponseWriter, r *http.Request) {
	if denyAgent(w, r) {
		return
	}
	var req configImportReq
	if err := decodeLimit(w, r, &req, configMaxBytes+64<<10); err != nil {
		fail(w, err)
		return
	}
	for _, s := range req.Sections {
		if !contains(configSections, s) {
			fail(w, badRequest("Unknown section %q", s))
			return
		}
	}
	cf, err := a.readConfigSource(req.configSource)
	if err != nil {
		fail(w, err)
		return
	}
	pl, err := a.configPlanFor(cf, req, false)
	if err != nil {
		fail(w, err)
		return
	}
	backup, err := a.configBackup()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not save the current configuration first, so nothing was imported: "+errMessage(err))
		return
	}
	if err := a.configApply(pl, req.AllowLess); err != nil {
		appLog("config: import partly failed: %v", err)
		writeErr(w, http.StatusInternalServerError, "Part of the import failed ("+err.Error()+"). Undo puts back the configuration from before.")
		return
	}
	appLog("config: imported (backup %s)", backup)
	a.eventHub().Broadcast(map[string]any{"type": "config"})
	applied := map[string]int{"stricter": len(pl.stricter), "less": 0, "lessSkipped": len(pl.less)}
	if req.AllowLess {
		applied["less"], applied["lessSkipped"] = len(pl.less), 0
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "backup": backup, "applied": applied})
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func (a *API) configUndoHandler(w http.ResponseWriter, r *http.Request) {
	if denyAgent(w, r) {
		return
	}
	var req struct {
		Backup string `json:"backup"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	name := req.Backup
	if name == "" || name != filepath.Base(name) || !strings.HasPrefix(name, configBackupStart) || !strings.HasSuffix(name, ".json") {
		fail(w, badRequest("Unknown backup"))
		return
	}
	cf, err := a.readConfigSource(configSource{Path: filepath.Join(a.configBackupsDir(), name)})
	if err != nil {
		fail(w, err)
		return
	}
	pl, err := a.configPlanFor(cf, configImportReq{}, true)
	if err != nil {
		fail(w, err)
		return
	}
	// the undo itself can be undone: the configuration before it is saved too
	again, err := a.configBackup()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not save the current configuration first, so nothing was changed: "+errMessage(err))
		return
	}
	if err := a.configApply(pl, true); err != nil {
		writeErr(w, http.StatusInternalServerError, "Part of the undo failed: "+err.Error())
		return
	}
	appLog("config: restored %s", name)
	a.eventHub().Broadcast(map[string]any{"type": "config"})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "backup": again})
}
