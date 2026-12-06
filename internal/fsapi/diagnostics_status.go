package fsapi

// GET /api/diagnostics[?redact=1] (DESIGN §12.4, AD-4): the engine's state
// for finding out why something does not work, as JSON.
//
//	{"version","build","go","os","arch","pid","uptimeSec","testMode",
//	 "shuttingDown","goroutines","memory":{"heapBytes","sysBytes"},
//	 "paths":{"data","logs","caches"},
//	 "stores":[{"name","size","modified","version"?,"files"?}],
//	 "lock":{"instanceFile":{"pid","port","v"?,"headless"?,"self"},"lockFile"?}|null,
//	 "jobs":{"counts":{state:n},"items":[{"id","kind","state","doneBytes","totalBytes","doneItems","totalItems"}]},
//	 "lastErrors":[{"part","error","time","panic"?}],
//	 "degraded":[{"part","error","time","count","panic"}],
//	 "background":{"api":[part…],"process":[part…]},
//	 "redacted":bool}
//
// Never in it: file contents, settings values, API keys or the launch
// token (log lines are passed through appdirs.Redact), job labels or
// paths. Only the version number of a store is read from it. With
// redact=1 every path and every quoted name in the answer is replaced, so
// it can be shared. The route is not on the MCP allowlist (mcp_filter.go):
// agents get 403.

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"strom/internal/appdirs"
	"strom/internal/safego"
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		get("/api/diagnostics", a.diagnosticsStatus)
	})
	engineStarted = time.Now()
}

var engineStarted time.Time

const (
	diagVersionMaxSize = 8 << 20 // larger JSON stores are not opened for their version
	diagDirMaxEntries  = 20000   // a store folder's size is counted up to this many entries
)

// DiagStore is one store in the diagnostics.
type DiagStore struct {
	Name     string `json:"name"` // relative to the data folder
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"` // Unix ms
	Version  *int   `json:"version,omitempty"`
	Files    int    `json:"files,omitempty"` // folders: number of files counted
}

// DiagStoresFunc, when set, lists the stores instead of the folder scan
// below. Hook for WP S (internal/store, AD-3): its registry knows every
// store's schema version and state (read-only, quarantined, backup).
var DiagStoresFunc func(a *API) []DiagStore

// DiagLockFunc, when set, describes the owner of the data folder instead of
// reading instance.json. Hook for WP S (strom.lock, AD-2).
var DiagLockFunc func(a *API) map[string]any

func (a *API) diagnosticsStatus(w http.ResponseWriter, r *http.Request) {
	redact := r.URL.Query().Get("redact") == "1"
	writeJSON(w, http.StatusOK, a.diagnostics(redact))
}

func (a *API) diagnostics(redact bool) map[string]any {
	home := a.diagHome()
	d := a.Dirs()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	clean := func(s string) string { return diagRedact(home, s, redact) }

	paths := map[string]string{"data": clean(d.AppSupport), "logs": clean(d.Logs), "caches": clean(d.Caches)}

	var stores []DiagStore
	if DiagStoresFunc != nil {
		stores = DiagStoresFunc(a)
	} else {
		stores = diagScanStores(a.opts.ConfigDir)
	}
	if stores == nil {
		stores = []DiagStore{}
	}

	var lock map[string]any
	if DiagLockFunc != nil {
		lock = DiagLockFunc(a)
	} else {
		lock = diagLockInfo(a.opts.ConfigDir)
	}

	errs := safego.Errors()
	lastErrors := make([]map[string]any, 0, len(errs))
	for _, f := range errs {
		e := map[string]any{"part": f.Part, "error": clean(f.Error), "time": f.Time}
		if f.IsPanic {
			e["panic"] = true
		}
		lastErrors = append(lastErrors, e)
	}
	deg := safego.Degraded()
	degraded := make([]map[string]any, 0, len(deg))
	for _, f := range deg {
		degraded = append(degraded, map[string]any{"part": f.Part, "error": clean(f.Error), "time": f.Time, "count": f.Count, "panic": f.IsPanic})
	}

	return map[string]any{
		"version":      AppVersion,
		"build":        AppBuild,
		"go":           runtime.Version(),
		"os":           runtime.GOOS,
		"arch":         runtime.GOARCH,
		"pid":          os.Getpid(),
		"uptimeSec":    int64(time.Since(engineStarted).Seconds()),
		"testMode":     a.actTestMode(),
		"shuttingDown": a.closing.Load(),
		"goroutines":   runtime.NumGoroutine(),
		"memory":       map[string]uint64{"heapBytes": ms.HeapAlloc, "sysBytes": ms.Sys},
		"paths":        paths,
		"stores":       stores,
		"lock":         lock,
		"jobs":         a.diagJobs(),
		"lastErrors":   lastErrors,
		"degraded":     degraded,
		"background":   map[string]any{"api": nonNil(a.BackgroundRunning()), "process": nonNil(safego.Default.Running())},
		"redacted":     redact,
	}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// diagJobs lists the jobs without labels or paths.
func (a *API) diagJobs() map[string]any {
	m := a.jobs()
	m.mu.Lock()
	list := append([]*job(nil), m.jobs...)
	m.mu.Unlock()
	items := make([]map[string]any, 0, len(list))
	for _, j := range list {
		j.mu.Lock()
		items = append(items, map[string]any{"id": j.id, "kind": j.kind, "state": j.state,
			"doneBytes": j.done.Bytes, "totalBytes": j.total.Bytes, "doneItems": j.done.Items, "totalItems": j.total.Items})
		j.mu.Unlock()
	}
	return map[string]any{"counts": a.jobCounts(), "items": items}
}

// diagScanStores lists the files of the data folder and of its mind folder
// one level deep, and the size of their sub-folders.
func diagScanStores(dir string) []DiagStore {
	var out []DiagStore
	for _, sub := range []string{"", "mind"} {
		base := filepath.Join(dir, sub)
		des, err := os.ReadDir(base)
		if err != nil {
			continue
		}
		for _, de := range des {
			name := de.Name()
			if sub == "" && name == "mind" {
				continue // listed on its own
			}
			rel := filepath.ToSlash(filepath.Join(sub, name))
			p := filepath.Join(base, name)
			fi, err := os.Lstat(p)
			if err != nil {
				continue
			}
			switch {
			case fi.Mode().IsRegular():
				s := DiagStore{Name: rel, Size: fi.Size(), Modified: fi.ModTime().UnixMilli()}
				if v, ok := diagStoreVersion(p, name, fi.Size()); ok {
					s.Version = &v
				}
				out = append(out, s)
			case fi.IsDir():
				size, files, newest := diagDirSize(p)
				out = append(out, DiagStore{Name: rel + "/", Size: size, Files: files, Modified: newest})
			}
		}
	}
	sort.Slice(out, func(i, k int) bool { return out[i].Name < out[k].Name })
	return out
}

// diagStoreVersion reads the top-level "version" (or "v") number of a JSON
// store and nothing else. Files that may hold secrets are not opened.
func diagStoreVersion(p, name string, size int64) (int, bool) {
	low := strings.ToLower(name)
	if !strings.HasSuffix(low, ".json") || size > diagVersionMaxSize ||
		strings.Contains(low, "key") || strings.Contains(low, "token") || strings.Contains(low, "secret") || low == "instance.json" {
		return 0, false
	}
	f, err := os.Open(p)
	if err != nil {
		return 0, false
	}
	defer f.Close()
	var top map[string]json.RawMessage
	if json.NewDecoder(io.LimitReader(f, diagVersionMaxSize)).Decode(&top) != nil {
		return 0, false
	}
	for _, k := range []string{"version", "v"} {
		var v int
		if raw, ok := top[k]; ok && json.Unmarshal(raw, &v) == nil {
			return v, true
		}
	}
	return 0, false
}

func diagDirSize(dir string) (size int64, files int, newest int64) {
	n := 0
	filepath.WalkDir(dir, func(p string, de os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if n++; n > diagDirMaxEntries {
			return filepath.SkipAll
		}
		if de.Type().IsRegular() {
			if fi, err := de.Info(); err == nil {
				size += fi.Size()
				files++
				if t := fi.ModTime().UnixMilli(); t > newest {
					newest = t
				}
			}
		}
		return nil
	})
	return
}

// diagLockInfo describes who owns the data folder: instance.json (pid and
// port only, never the token) and whether strom.lock exists.
func diagLockInfo(dir string) map[string]any {
	out := map[string]any{}
	if b, err := os.ReadFile(filepath.Join(dir, "instance.json")); err == nil {
		var inst map[string]any
		if json.Unmarshal(b, &inst) == nil {
			owner := map[string]any{}
			for _, k := range []string{"pid", "port", "v", "headless"} { // allowlist: no "token"
				if v, ok := inst[k]; ok {
					owner[k] = v
				}
			}
			if pid, ok := inst["pid"].(float64); ok {
				owner["self"] = int(pid) == os.Getpid()
			}
			out["instanceFile"] = owner
		}
	}
	if fi, err := os.Stat(filepath.Join(dir, "strom.lock")); err == nil {
		out["lockFile"] = map[string]any{"size": fi.Size(), "modified": fi.ModTime().UnixMilli()}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

var (
	diagPathRe  = regexp.MustCompile(`(^|[\s"'(=\[<])((?:~|/)[^\s"'“”‘’,;()\[\]<>]*)`)
	diagQuoteRe = regexp.MustCompile(`“[^”]*”|‘[^’]*’`)
)

// diagRedact removes tokens (always), writes the home folder as ~ and, with
// redact, replaces every path with [path] and every quoted name with [name].
func diagRedact(home, s string, redact bool) string {
	s = diagClean(home, s)
	if !redact {
		return s
	}
	s = diagQuoteRe.ReplaceAllString(s, "“[name]”")
	return diagPathRe.ReplaceAllString(s, "${1}[path]")
}

// diagStatusJSON is the redacted status for the diagnostics export.
func (a *API) diagStatusJSON() string {
	b, err := json.MarshalIndent(a.diagnostics(true), "", "  ")
	if err != nil {
		return "{}"
	}
	return appdirs.Redact(string(b)) + "\n"
}
