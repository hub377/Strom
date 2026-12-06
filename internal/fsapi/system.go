package fsapi

// GET /api/system — app version, OS, locale and privacy status for the
// Settings "Privacy & Security" pane (DESIGN §12):
//
//	{"apiVersion":1,"capabilities":{"models":false,"mcp":false,…},
//	 "version":"0.4.0","os":"darwin","locale":"cs_CZ","region":"CZ",
//	 "fullDiskAccess":"granted|denied|unknown","automationFinder":"unknown",
//	 "paths":{"appSupport","caches","logs","preferencesDomain"},
//	 "build":"42","licenses":[{"name","license","text"}]}
//
// POST /api/quit — "Quit Strom" (App Review 2.4.5(iii)): answers
// {"ok":true} and then stops the server via the handler main installs.

import (
	"context"
	_ "embed"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"strom/internal/appdirs"
	"strom/internal/execx"
	"strom/internal/safego"
)

// AppVersion and AppBuild are reported by /api/system (main sets them).
var (
	AppVersion = "dev"
	AppBuild   = "0"
)

// goLicense is the Go standard library's license (copied from
// $(go env GOROOT)/LICENSE); the binary contains only Go stdlib code.
//
//go:embed legal/go-LICENSE.txt
var goLicense string

// License is one entry of the About dialog's licenses list.
type License struct {
	Name    string `json:"name"`
	License string `json:"license"`
	Text    string `json:"text"`
}

// Licenses lists the third-party code bundled in Strom.
func Licenses() []License {
	return []License{{Name: "Go standard library", License: "BSD-3-Clause", Text: goLicense}}
}

// systemGOOS is the OS /api/system reports and probes (tests override).
var systemGOOS = runtime.GOOS

var (
	pkgLogMu sync.Mutex
	pkgLog   = log.New(io.Discard, "", 0)
)

// SetAppLogger sets the logger used by settings, thumbnails, Quick Look and
// system probes. Never log tokens or file contents through it.
func SetAppLogger(l *log.Logger) {
	if l == nil {
		l = log.New(io.Discard, "", 0)
	}
	pkgLogMu.Lock()
	pkgLog = l
	pkgLogMu.Unlock()
}

func appLog(format string, args ...any) {
	pkgLogMu.Lock()
	l := pkgLog
	pkgLogMu.Unlock()
	l.Printf(format, args...)
}

func settingsLog(format string, args ...any) { appLog("settings: "+format, args...) }

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		get("/api/system", a.systemHandler)
		post("/api/quit", a.quitHandler)
	})
}

// SetDirs installs the resolved app locations (caches for thumbnails,
// paths shown in /api/system). Without it everything derives from
// ConfigDir (tests).
func (a *API) SetDirs(d appdirs.Dirs) {
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	if a.state == nil {
		a.state = map[string]any{}
	}
	a.state["dirs"] = d
}

// Dirs returns the app locations.
func (a *API) Dirs() appdirs.Dirs {
	return a.State("dirs", func() any {
		return appdirs.Resolve("", "", nil, a.opts.ConfigDir)
	}).(appdirs.Dirs)
}

// systemLocale returns the locale identifier (e.g. cs_CZ) and region.
func (a *API) systemLocale() (locale, region string) {
	c := a.State("system.locale", func() any { return &sysLocaleCache{} }).(*sysLocaleCache)
	c.once.Do(func() {
		if systemGOOS == "darwin" && !a.actTestMode() {
			if out, err := execx.Output(context.Background(), execx.Spec{Name: settingsDefaultsBin,
				Args: []string{"read", "-g", "AppleLocale"}, Timeout: 3 * time.Second}); err == nil {
				c.locale = strings.TrimSpace(string(out))
			}
		}
		if c.locale == "" {
			c.locale = envLocale(os.Getenv)
		}
		c.region = localeRegion(c.locale)
	})
	return c.locale, c.region
}

type sysLocaleCache struct {
	once           sync.Once
	locale, region string
}

// envLocale derives a locale from LC_ALL / LC_MESSAGES / LANG
// ("cs_CZ.UTF-8" → "cs_CZ"); "C"/"POSIX"/unset → "en_US".
func envLocale(getenv func(string) string) string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		v := getenv(k)
		if i := strings.IndexAny(v, ".@"); i >= 0 {
			v = v[:i]
		}
		if v != "" && v != "C" && v != "POSIX" {
			return v
		}
	}
	return "en_US"
}

// localeRegion extracts the region of a locale ("cs_CZ" → "CZ",
// "de-AT" → "AT", "zh_Hant_TW" → "TW", "es_419" → "419").
func localeRegion(loc string) string {
	if i := strings.IndexAny(loc, "@."); i >= 0 {
		loc = loc[:i]
	}
	parts := strings.FieldsFunc(loc, func(r rune) bool { return r == '_' || r == '-' })
	for i := len(parts) - 1; i >= 1; i-- {
		if p := parts[i]; len(p) == 2 || (len(p) == 3 && p[0] >= '0' && p[0] <= '9') {
			return strings.ToUpper(p)
		}
	}
	return ""
}

// fullDiskAccess probes TCC-protected locations: reading
// ~/Library/Safari/Bookmarks.plist or listing ~/Library/Mail. A permission
// error means Full Disk Access is denied, success means granted, and when
// neither exists the status is unknown.
func fullDiskAccess(goos, home string) string {
	if goos != "darwin" {
		return "unknown"
	}
	denied := func(err error) bool {
		return errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES)
	}
	f, err := os.Open(filepath.Join(home, "Library", "Safari", "Bookmarks.plist"))
	if err == nil {
		f.Close()
		return "granted"
	}
	if denied(err) {
		return "denied"
	}
	if _, err := os.ReadDir(filepath.Join(home, "Library", "Mail")); err == nil {
		return "granted"
	} else if denied(err) {
		return "denied"
	}
	return "unknown"
}

// APIVersion is the version of the /api contract reported by /api/system.
// Bump it (by one) when a change breaks an existing client: a route or a
// response field removed or renamed, a field's type or meaning changed, an
// error code's meaning changed, a request that worked now refused. Adding
// routes, optional request fields, response fields, capabilities or error
// codes does not bump it; clients ignore what they don't know.
const APIVersion = 1

// capabilities says what this build on this platform offers (DESIGN.md
// "/api/system"). Every key is always present (true or false), so a client
// can tell "not here" from "an engine too old to say". It is cheap: no
// probes that can block (Full Disk Access and Finder favorites writing keep
// their own fields and routes).
func (a *API) capabilities() map[string]bool {
	darwin := systemGOOS == "darwin"
	test := a.actTestMode()
	quit := false
	if v, ok := a.lookupState("quit"); ok {
		f, _ := v.(func())
		quit = f != nil
	}
	return map[string]bool{
		// language models (chat, model settings, gardener, context packs); the model routes answer 404 without
		"models": modelsAllowed(),
		// agents (MCP): the MCP routes and the --mcp server; without, agents get 403
		"mcp": modelsAllowed(),
		// the experimental build (STROM_EXPERIMENTAL=1): also the Pilot (camera)
		"experimental": Experimental(),
		"pilot":        Experimental(),
		// Move to Trash records where the item went, so Undo puts it back
		"trashRestore": true,
		// icon thumbnails for almost every type through Quick Look (qlmanage); otherwise only the plain
		// image formats (png, jpg, gif) are decoded by the engine
		"thumbnails":          true,
		"quickLookThumbnails": thumbGOOS == "darwin" && !test,
		// Quick Look preview of an item (/api/quicklook)
		"quickLook": quicklookGOOS == "darwin" && !test,
		// Spotlight: content search and name search through mdfind (/api/search content=1, engine=spotlight)
		"spotlight": a.mdfindPath() != "",
		// Finder tags (/api/tags): read and written as extended attributes
		"tags": darwin || systemGOOS == "linux",
		// Finder favorites and Finder settings (/api/finder); writing favorites is reported there (canWriteFavorites)
		"finderFavorites": darwin || test,
		// POST /api/quit stops the engine (the app and the browser window, not a headless engine)
		"quit": quit,
	}
}

func (a *API) systemHandler(w http.ResponseWriter, r *http.Request) {
	locale, region := a.systemLocale()
	fda := "unknown"
	if !a.actTestMode() {
		fda = fullDiskAccess(systemGOOS, a.opts.Home)
	}
	d := a.Dirs()
	writeJSON(w, http.StatusOK, map[string]any{
		"apiVersion":       APIVersion,
		"capabilities":     a.capabilities(),
		"version":          AppVersion,
		"experimental":     Experimental(),
		"models":           modelsAllowed(),
		"build":            AppBuild,
		"licenses":         Licenses(),
		"os":               systemGOOS,
		"locale":           locale,
		"region":           region,
		"fullDiskAccess":   fda,
		"automationFinder": "unknown",
		"paths": map[string]string{
			"appSupport":        d.AppSupport,
			"caches":            d.Caches,
			"logs":              d.Logs,
			"preferencesDomain": d.PrefsDomain,
		},
	})
}

// SetQuitHandler installs the function POST /api/quit runs (after the
// response has been sent). main uses it for a graceful shutdown that also
// removes instance.json.
func (a *API) SetQuitHandler(f func()) {
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	if a.state == nil {
		a.state = map[string]any{}
	}
	a.state["quit"] = f
}

func (a *API) quitHandler(w http.ResponseWriter, r *http.Request) {
	a.stateMu.Lock()
	f, _ := a.state["quit"].(func())
	a.stateMu.Unlock()
	if f == nil {
		writeErr(w, http.StatusNotImplemented, "quitting is not supported here")
		return
	}
	appLog("quit requested by the UI")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	if fl, ok := w.(http.Flusher); ok {
		fl.Flush()
	}
	safego.Detached("quit", func() { // not joined: f runs the shutdown that joins
		time.Sleep(100 * time.Millisecond) // let the response reach the client
		f()
	})
}

// windowLauncher opens a new UI window (set by main unless --no-browser).
type windowLauncher struct {
	mu   sync.Mutex
	f    func()
	last time.Time
}

// launchDebounce stops repeated CLI calls from opening a window each while
// the first one is still starting.
const launchDebounce = 15 * time.Second

func (a *API) launcher() *windowLauncher {
	return a.State("launcher", func() any { return &windowLauncher{} }).(*windowLauncher)
}

// SetWindowLauncher installs the function that opens a UI window; /api/remote
// calls it when no window is connected.
func (a *API) SetWindowLauncher(f func()) {
	l := a.launcher()
	l.mu.Lock()
	l.f = f
	l.mu.Unlock()
}

// launchWindow opens a window (at most once per launchDebounce) and reports
// whether one is being opened.
func (a *API) launchWindow() bool {
	l := a.launcher()
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return false
	}
	if time.Since(l.last) < launchDebounce {
		return true
	}
	l.last = time.Now()
	safego.Detached("window.launch", l.f)
	return true
}
