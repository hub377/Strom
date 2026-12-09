package fsapi

// Strom health (PLAN §4 E5, DESIGN §12.6): one view of the engine's state
// for Settings › Health, and a redacted report the owner can copy or save.
//
//	GET  /api/health              → Health (for the window; not redacted, but holds no file names either)
//	GET  /api/health/report       → {"text": report, "contains": [what it holds…]}
//	POST /api/health/report/save  → {"path": file}  the same text, written into Downloads (in the
//	                                 test mode: the logs folder), 0600, never replacing a file
//
// The report holds no file or folder names and no paths (a path that turns
// up in an error message is written as path#<hash>, hashed with a salt made
// for that one report, so two mentions of one folder can be matched within
// the report and nowhere else), no tokens or keys, no rule, pin, workspace
// or smart folder names and no settings values: only counts, states, sizes,
// versions and the names of Strom's own parts and stores. healthContains
// lists exactly what is in it; the panel shows that list next to the
// buttons.
//
// Every route here is closed to agents (not in mcpRoutes; the handlers
// refuse MCP requests themselves as well).

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"strom/internal/appdirs"
	"strom/internal/mind"
	"strom/internal/safego"
	"strom/internal/store"
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		get("/api/health", a.healthHandler)
		get("/api/health/report", a.healthReportHandler)
		post("/api/health/report/save", a.healthReportSave)
	})
}

// healthContains is what the redacted report holds, in the order of its
// sections. The panel shows it; the report repeats it at its top.
var healthContains = []string{
	"Strom version, build, experimental or normal build, test mode, uptime",
	"macOS version, processor type and count, memory used by the engine",
	"size and number of files of the data folder (no names)",
	"Strom Mind: running, paused or scanning; number of watched folders, files, passages, folders, entities, topics; files not read and why (for example \"in the cloud - not downloaded\"); number of files that failed; time of the last scan",
	"Strom Mind connections: which kinds (eml, msg, ics, vcf, vtt) are on, and how many people, threads and meetings there are (no names or addresses)",
	"stores: the name of each Strom store with a problem, the kind of problem and its format version",
	"parts of the engine that failed or restarted (their names, how often, the error with paths replaced)",
	"file watcher: the kind (FSEvents, kqueue, inotify, polling) and how many folders it watches",
	"number of volumes that stopped answering",
	"folder rules: how many, how many on, how many folders watched, how many runs and errors are in the log",
	"jobs: how many are running, done or failed, by kind",
	healthUpgradeContains[0],
	healthUpgradeContains[1],
	"how many pins, workspaces, smart folders and folders with a privacy level there are",
}

// Health is GET /api/health.
type Health struct {
	Version      string         `json:"version"`
	Build        string         `json:"build"`
	Experimental bool           `json:"experimental"`
	TestMode     bool           `json:"testMode"`
	UptimeSec    int64          `json:"uptimeSec"`
	System       map[string]any `json:"system"`
	Data         HealthData     `json:"data"`
	Mind         HealthMind     `json:"mind"`
	Stores       []store.Issue  `json:"stores"`
	Degraded     []HealthPart   `json:"degraded"`
	Watcher      HealthWatcher  `json:"watcher"`
	Stalled      []string       `json:"stalled"` // volume names (window only; the report counts them)
	Rules        HealthRules    `json:"rules"`
	Jobs         map[string]any `json:"jobs"`
	Config       map[string]int `json:"config"`
	Contains     []string       `json:"contains"`
	Upgrade      HealthUpgrade  `json:"upgrade"` // health_upgrade.go
	Storage      HealthStorage  `json:"storage"` // health_upgrade.go
}

// HealthData is the data folder.
type HealthData struct {
	Bytes     int64 `json:"bytes"`
	Files     int   `json:"files"`
	Truncated bool  `json:"truncated,omitempty"` // counted up to diagDirMaxEntries entries
}

// HealthMind is Strom Mind's index.
type HealthMind struct {
	State      string         `json:"state"` // "not started" | "running" | "paused" | "scanning" | "stopped" | "unavailable"
	Roots      int            `json:"roots"`
	Offline    int            `json:"offlineRoots"`
	Files      int            `json:"files"`
	Folders    int            `json:"folders"`
	Entities   int            `json:"entities"`
	Topics     int            `json:"topics"`
	Indexed    int            `json:"indexed"`    // files with content in the passage index
	Passages   int            `json:"passages"`   // passages in the index
	Pending    int            `json:"pending"`    // files waiting to be read
	Unreadable map[string]int `json:"unreadable"` // files not read, by reason (cloud-only, not a regular file…)
	Failed     int            `json:"failed"`
	LastScan   int64          `json:"lastScan"` // Unix ms, 0 = never
	LastIndex  int64          `json:"lastIndex"`
	// Connections: kinds on and counts of people, threads and meetings
	// (§19.20); nil while Strom Mind is not running
	Connections *mind.ConnSummary `json:"connections,omitempty"`
}

// HealthPart is a part of the engine that failed (safego).
type HealthPart struct {
	Part  string `json:"part"`
	Error string `json:"error"`
	Count int    `json:"count"`
	Panic bool   `json:"panic"`
	Time  int64  `json:"time"`
}

// HealthWatcher is the live-refresh watcher.
type HealthWatcher struct {
	Backend  string `json:"backend"` // "" = not started yet
	Folders  int    `json:"folders"` // folders open windows watch
	Internal int    `json:"internal"`
}

// HealthRules is the folder rules engine.
type HealthRules struct {
	Total    int   `json:"total"`
	Enabled  int   `json:"enabled"`
	Watching bool  `json:"watching"`
	Folders  int   `json:"folders"`
	Ticking  bool  `json:"ticking"` // the periodic scan for age conditions runs
	LogRuns  int   `json:"logEntries"`
	LogErrs  int   `json:"logErrors"`
	LastRun  int64 `json:"lastRun"`
	Armed    bool  `json:"armed"` // the first arming after the start has finished
	Disabled bool  `json:"stopped,omitempty"`
}

func (a *API) healthHandler(w http.ResponseWriter, r *http.Request) {
	if denyAgent(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, a.health())
}

func (a *API) health() Health {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	h := Health{
		Version: AppVersion, Build: AppBuild, Experimental: Experimental(), TestMode: a.actTestMode(),
		UptimeSec: int64(time.Since(engineStarted).Seconds()),
		System: map[string]any{"os": runtime.GOOS, "arch": runtime.GOARCH, "cpus": runtime.NumCPU(),
			"macOS": macOSVersion(), "heapBytes": ms.HeapAlloc, "sysBytes": ms.Sys, "goroutines": runtime.NumGoroutine()},
		Stores:   store.Issues(),
		Degraded: []HealthPart{},
		Stalled:  a.stalledVolumes(),
		Contains: healthContains,
	}
	size, files, _ := diagDirSize(a.opts.ConfigDir)
	h.Data = HealthData{Bytes: size, Files: files, Truncated: files >= diagDirMaxEntries}
	home := a.diagHome()
	for _, f := range safego.Degraded() {
		h.Degraded = append(h.Degraded, HealthPart{Part: f.Part, Error: diagRedact(home, f.Error, true), Count: f.Count, Panic: f.IsPanic, Time: f.Time})
	}
	h.Mind = a.healthMind()
	h.Watcher = a.healthWatcher()
	h.Rules = a.healthRules()
	h.Jobs = map[string]any{"counts": a.jobCounts(), "kinds": a.healthJobKinds()}
	h.Config = a.healthConfigCounts()
	h.Upgrade, h.Storage = a.healthUpgrade(), a.healthStorage()
	return h
}

func macOSVersion() string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	v, err := os.ReadFile("/System/Library/CoreServices/SystemVersion.plist")
	if err != nil {
		return ""
	}
	s := string(v)
	if i := strings.Index(s, "<key>ProductVersion</key>"); i >= 0 {
		rest := s[i:]
		if b, e := strings.Index(rest, "<string>"), strings.Index(rest, "</string>"); b >= 0 && e > b {
			return rest[b+8 : e]
		}
	}
	return ""
}

// stalledVolumes lists the volumes that stopped answering recently.
func (a *API) stalledVolumes() []string {
	out := []string{}
	v, ok := a.lookupState("volumeStalls")
	if !ok {
		return out
	}
	s := v.(*stallMap)
	s.mu.Lock()
	for root, t := range s.at {
		if time.Since(t) < volumeStallMemory {
			out = append(out, filepath.Base(root))
		}
	}
	s.mu.Unlock()
	sort.Strings(out)
	return out
}

// healthMind describes Strom Mind without starting it.
func (a *API) healthMind() HealthMind {
	hm := HealthMind{State: "not started", Unreadable: map[string]int{}}
	v, ok := a.lookupState("mind")
	if !ok {
		return hm
	}
	ms, _ := v.(*mindState)
	if ms == nil || ms.m == nil {
		hm.State = "unavailable"
		return hm
	}
	st := ms.m.Status()
	switch {
	case st.Scanning:
		hm.State = "scanning"
	case st.Paused:
		hm.State = "paused"
	case st.Running:
		hm.State = "running"
	default:
		hm.State = "stopped"
	}
	hm.Roots, hm.Offline = len(st.Roots), len(st.OfflineRoots)
	hm.Files, hm.Folders, hm.Entities, hm.Topics = st.Files, st.Folders, st.Entities, st.Clusters
	hm.LastScan = st.LastScan
	ix := ms.m.IndexStatus()
	hm.Indexed, hm.Passages, hm.Pending, hm.Failed, hm.LastIndex = ix.Files, ix.Passages, ix.Pending, ix.FailedCount, ix.LastRun
	for k, n := range ix.Unreadable {
		hm.Unreadable[k] = n
	}
	cs := ms.m.ConnSummary()
	hm.Connections = &cs
	return hm
}

// watchKind is implemented by the watcher backends.
type watchKind interface{ kind() string }

func (a *API) healthWatcher() HealthWatcher {
	v, ok := a.lookupState("watch")
	if !ok {
		return HealthWatcher{}
	}
	hub := v.(*watchHub)
	hw := HealthWatcher{Backend: "unknown"}
	if k, ok := hub.backend.(watchKind); ok {
		hw.Backend = k.kind()
	}
	hub.mu.Lock()
	hw.Folders, hw.Internal = len(hub.union), len(hub.intDirs)
	hub.mu.Unlock()
	return hw
}

func (a *API) healthRules() HealthRules {
	v, ok := a.lookupState("rules")
	if !ok {
		return HealthRules{}
	}
	e := v.(*rulesEngine)
	hr := HealthRules{}
	select {
	case <-e.armed:
		hr.Armed = true
	default:
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	hr.Total = len(e.rules)
	for _, r := range e.rules {
		if r.Enabled {
			hr.Enabled++
		}
	}
	hr.Watching, hr.Ticking, hr.Disabled = e.watching, e.ticking, e.closed
	hr.Folders = len(e.base)
	hr.LogRuns = len(e.log)
	for _, l := range e.log {
		if l.Error != "" {
			hr.LogErrs++
		}
		if l.Time > hr.LastRun {
			hr.LastRun = l.Time
		}
	}
	return hr
}

// healthJobKinds counts the jobs by kind and state ("copy/running": 1).
func (a *API) healthJobKinds() map[string]int {
	m := a.jobs()
	m.mu.Lock()
	list := append([]*job(nil), m.jobs...)
	m.mu.Unlock()
	out := map[string]int{}
	for _, j := range list {
		j.mu.Lock()
		out[j.kind+"/"+string(j.state)]++
		j.mu.Unlock()
	}
	return out
}

func (a *API) healthConfigCounts() map[string]int {
	out := map[string]int{"pins": len(a.loadPins())}
	if ws, err := a.workspaces(); err == nil {
		out["workspaces"] = len(ws)
	}
	if sf, err := a.smartFolders(); err == nil {
		out["smartFolders"] = len(sf)
	}
	out["privacyFolders"] = len(a.aiService().Privacy.List())
	return out
}

// ---------------------------------------------------------------- report

func (a *API) healthReportHandler(w http.ResponseWriter, r *http.Request) {
	if denyAgent(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"text": a.healthReport(time.Now()), "contains": healthContains})
}

func (a *API) healthReportSave(w http.ResponseWriter, r *http.Request) {
	if denyAgent(w, r) {
		return
	}
	now := time.Now()
	dir, err := a.exportDir("Logs")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not create the folder for the report: "+errMessage(err))
		return
	}
	var ok bool
	if dir, ok = a.exportLeaveGuard(w, r, dir, a.Dirs().Logs); !ok { // leave guard
		return
	}
	out, err := writeNewFile(dir, "Strom-health-"+now.Format("2006-01-02-150405"), ".txt", []byte(a.healthReport(now)))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not save the report: "+errMessage(err))
		return
	}
	appLog("health: report saved")
	a.NotifyChanged(dir)
	writeJSON(w, http.StatusOK, map[string]any{"path": out})
}

// exportToDownloads: exports go to ~/Downloads, except in test mode (tests
// of the leave guard replace it).
var exportToDownloads = func(a *API) bool { return !a.actTestMode() }

// exportDir is ~/Downloads, or (test mode, no Downloads) the logs folder
// ("Logs") or the data folder's exports folder ("Exports").
func (a *API) exportDir(fallback string) (string, error) {
	dir := filepath.Join(a.diagHome(), "Downloads")
	if fi, err := os.Stat(dir); err == nil && fi.IsDir() && exportToDownloads(a) {
		return dir, nil
	}
	if fallback == "Logs" {
		dir = a.Dirs().Logs
	} else {
		dir = filepath.Join(a.opts.ConfigDir, "exports")
	}
	return dir, appdirs.EnsurePrivateDir(dir)
}

// writeNewFile writes data to dir/base+ext, or base-2+ext… when that name
// is taken: an existing file is never replaced (O_EXCL), mode 0600.
func writeNewFile(dir, base, ext string, data []byte) (string, error) {
	for i := 1; i < 100; i++ {
		name := base + ext
		if i > 1 {
			name = fmt.Sprintf("%s-%d%s", base, i, ext)
		}
		p := filepath.Join(dir, name)
		f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(data)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(p)
			return "", err
		}
		return p, nil
	}
	return "", fmt.Errorf("too many files named %s", base+ext)
}

var (
	// a file name with an extension, outside a path (paths are replaced first)
	healthNameRe = regexp.MustCompile(`[\p{L}\p{N}_\-. ]{0,80}\.[A-Za-z0-9]{0,7}[A-Za-z][A-Za-z0-9]{0,7}\b`)
	// a long run of letters and digits: a token or key of some kind
	healthSecretRe = regexp.MustCompile(`[A-Za-z0-9_\-+/=]{24,}`)
)

// reportRedactor replaces paths by path#<salted hash> and names by [name].
type reportRedactor struct {
	home string
	salt []byte
}

func newReportRedactor(home string) *reportRedactor {
	salt := make([]byte, 16)
	rand.Read(salt)
	return &reportRedactor{home: home, salt: salt}
}

func (rr *reportRedactor) hash(s string) string {
	h := sha256.New()
	h.Write(rr.salt)
	h.Write([]byte(s))
	return hex.EncodeToString(h.Sum(nil))[:8]
}

// clean makes one free-text value (an error message) safe for the report.
func (rr *reportRedactor) clean(s string) string {
	s = appdirs.Redact(oneLine(s))
	s = diagQuoteRe.ReplaceAllString(s, "“[name]”")
	s = rr.paths(s)
	s = healthSecretRe.ReplaceAllStringFunc(s, func(m string) string {
		if strings.HasPrefix(m, "path#") {
			return m
		}
		return "[secret]"
	})
	s = healthNameRe.ReplaceAllStringFunc(s, func(m string) string {
		if strings.Contains(m, "path#") {
			return m
		}
		// keep version numbers and plain numbers ("1.3.0", "0.5")
		if strings.Trim(m, "0123456789. ") == "" {
			return m
		}
		return "[name]"
	})
	return clip(s, 300)
}

// paths replaces every path by path#<hash>. A path starts with / or ~/ at
// the start, after a space, a quote, "=" or "(", and ends where Go error
// messages end it: at ": ", at a quote or at the end, so a path with spaces
// in its names is replaced whole.
func (rr *reportRedactor) paths(s string) string {
	var b strings.Builder
	i := 0
	for i < len(s) {
		c := s[i]
		start := (c == '/' || (c == '~' && (i+1 == len(s) || s[i+1] == '/'))) &&
			(i == 0 || strings.ContainsRune(" \t\"'=(:[", rune(s[i-1])))
		if !start {
			b.WriteByte(c)
			i++
			continue
		}
		end := len(s)
		if k := strings.Index(s[i:], ": "); k >= 0 {
			end = i + k
		}
		for _, q := range []string{"\"", "'", "“", "”", ")", ","} {
			if k := strings.Index(s[i:end], q); k >= 0 {
				end = i + k
			}
		}
		p := strings.TrimRight(s[i:end], ":.;")
		end = i + len(p)
		switch {
		case p == "/" || p == "~":
			b.WriteString(p)
		default:
			if rr.home != "" && (p == rr.home || strings.HasPrefix(p, rr.home+"/")) {
				p = "~" + strings.TrimPrefix(p, rr.home)
			}
			b.WriteString("path#" + rr.hash(p))
		}
		i = end
	}
	return b.String()
}

// healthReport renders the redacted report. Nothing in it comes from a
// file name, a path, a setting value or a name the owner gave.
func (a *API) healthReport(now time.Time) string {
	h := a.health()
	rr := newReportRedactor(a.diagHome())
	var b strings.Builder
	p := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	p("Strom health report, %s", now.UTC().Format(time.RFC3339))
	p("")
	p("This report holds no file or folder names, no paths, no keys and no settings values.")
	p("A path inside an error message is written as path#<code>; the code is made for this report only.")
	p("What it holds:")
	for _, c := range healthContains {
		p("  - %s", c)
	}
	p("")
	build := "normal"
	if h.Experimental {
		build = "experimental"
	}
	p("[Strom]")
	p("version     %s (build %s, %s build)", h.Version, h.Build, build)
	p("test mode   %v", h.TestMode)
	p("uptime      %s", time.Duration(h.UptimeSec)*time.Second)
	p("")
	p("[System]")
	if v, _ := h.System["macOS"].(string); v != "" {
		p("macOS       %s", v)
	}
	p("system      %s/%s, %d processors", runtime.GOOS, runtime.GOARCH, runtime.NumCPU())
	p("memory      %d MB in use, %d MB from the system", h.System["heapBytes"].(uint64)>>20, h.System["sysBytes"].(uint64)>>20)
	p("")
	p("[Data folder]")
	more := ""
	if h.Data.Truncated {
		more = " (counted up to this many)"
	}
	p("size        %d bytes in %d files%s", h.Data.Bytes, h.Data.Files, more)
	p("")
	p("[Strom Mind]")
	m := h.Mind
	p("state       %s", m.State)
	if m.State != "not started" && m.State != "unavailable" {
		p("folders     %d watched (%d not connected now)", m.Roots, m.Offline)
		p("graph       %d files, %d folders, %d entities, %d topics", m.Files, m.Folders, m.Entities, m.Topics)
		p("index       %d files with %d passages, %d waiting, %d failed", m.Indexed, m.Passages, m.Pending, m.Failed)
		keys := make([]string, 0, len(m.Unreadable))
		for k := range m.Unreadable {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			p("not read    %d (%s)", m.Unreadable[k], rr.clean(k))
		}
		p("last scan   %s", healthTime(m.LastScan))
		p("last read   %s", healthTime(m.LastIndex))
		if c := m.Connections; c != nil {
			p("connections %s on; %d people, %d threads, %d meetings", healthConnKinds(c.Kinds), c.People, c.Threads, c.Meetings)
		}
	}
	p("")
	p("[Stores]")
	if len(h.Stores) == 0 {
		p("no problems")
	}
	for _, s := range h.Stores {
		ro := ""
		if s.ReadOnly {
			ro = ", changes not saved"
		}
		p("%-11s %s, format %d%s", filepath.Base(s.File), s.Kind, s.Version, ro)
	}
	p("")
	p("[Parts]")
	if len(h.Degraded) == 0 {
		p("all parts running")
	}
	for _, d := range safego.Degraded() { // the raw error: rr replaces paths whole
		kind := "error"
		if d.IsPanic {
			kind = "crash"
		}
		p("%s: %s ×%d, %s: %s", d.Part, kind, d.Count, healthTime(d.Time), rr.clean(d.Error))
	}
	running := append(nonNil(a.BackgroundRunning()), safego.Default.Running()...)
	sort.Strings(running)
	p("background  %s", strings.Join(running, ", "))
	p("")
	p("[File watcher]")
	if h.Watcher.Backend == "" {
		p("not started (no window has watched a folder yet)")
	} else {
		p("kind        %s", h.Watcher.Backend)
		p("folders     %d for windows, %d for rules and Strom Mind", h.Watcher.Folders, h.Watcher.Internal)
	}
	p("stalled     %d volumes", len(h.Stalled))
	p("")
	p("[Folder rules]")
	r := h.Rules
	p("rules       %d, %d on", r.Total, r.Enabled)
	p("watching    %v (%d folders), scheduled scan %v, ready %v", r.Watching, r.Folders, r.Ticking, r.Armed)
	p("log         %d entries, %d errors, last %s", r.LogRuns, r.LogErrs, healthTime(r.LastRun))
	p("")
	p("[Jobs]")
	kinds, _ := h.Jobs["kinds"].(map[string]int)
	if len(kinds) == 0 {
		p("none")
	}
	keys := make([]string, 0, len(kinds))
	for k := range kinds {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		p("%-22s %d", k, kinds[k])
	}
	p("")
	b.WriteString(healthUpgradeReport(h))
	p("")
	p("[Configuration]")
	p("pins %d, workspaces %d, smart folders %d, folders with a privacy level %d",
		h.Config["pins"], h.Config["workspaces"], h.Config["smartFolders"], h.Config["privacyFolders"])
	return b.String()
}

// healthConnKinds lists the connection kinds that are on ("none").
func healthConnKinds(kinds map[string]bool) string {
	var on []string
	for _, k := range mind.ConnKinds {
		if kinds[k] {
			on = append(on, k)
		}
	}
	if len(on) == 0 {
		return "none"
	}
	return strings.Join(on, ", ")
}

func healthTime(ms int64) string {
	if ms <= 0 {
		return "never"
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}
