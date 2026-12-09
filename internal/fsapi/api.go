// Package fsapi implements Strom's JSON file-system API (/api/*).
package fsapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"strom/internal/ai"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"strom/internal/platform"
)

// Options configures the API.
type Options struct {
	Platform platform.Platform
	// OnPing is called on every /api/ping (idle-timer reset). Optional.
	OnPing func()
	// Home overrides the home directory (tests). Optional.
	Home string
	// SearchBudget overrides the 5 s search time budget (tests). Optional.
	SearchBudget time.Duration
	// InfoBudget overrides the 3 s /api/info time budget (tests). Optional.
	InfoBudget time.Duration
	// ConfigDir is the directory holding pins.json. Default:
	// os.UserConfigDir()/Strom (falls back to <tmp>/strom-config).
	ConfigDir string
	// PickFolders: Strom reads no folder for Strom Mind, Tree and Net until
	// the owner has chosen the folders himself; there are no default folders.
	// The app runs this way. Off (tests, the test mode of the smoke scripts):
	// Documents, Desktop and Downloads are read from the start.
	PickFolders bool
}

// API serves the /api/* endpoints. It performs no authentication itself;
// wrap it (or the whole server) with Guard.
type API struct {
	// closing is set when Close starts, so background work (Strom Mind's
	// maintenance loop) doesn't create new state such as a watcher hub while
	// the API shuts down.
	closing atomic.Bool

	opts   Options
	mux    *routeMux
	pinsMu sync.Mutex

	stateMu sync.Mutex
	state   map[string]any
}

// Extension registers additional routes. Feature modules append to
// extensions from an init() in their own file, so modules never edit New.
type Extension func(a *API, get, post func(path string, h http.HandlerFunc))

var extensions []Extension

// RegisterExtension adds a feature module (call from init()).
func RegisterExtension(e Extension) { extensions = append(extensions, e) }

// State returns per-API module state stored under key, creating it with
// mk on first use. Lets feature modules keep state without editing API.
func (a *API) State(key string, mk func() any) any {
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	if a.state == nil {
		a.state = map[string]any{}
	}
	v, ok := a.state[key]
	if !ok {
		v = mk()
		a.state[key] = v
	}
	return v
}

// lookupState returns the module state stored under key without creating
// it (used by close hooks so Close doesn't start anything).
func (a *API) lookupState(key string) (any, bool) {
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	v, ok := a.state[key]
	return v, ok
}

// CloseHook releases a feature module's resources in API.Close.
type CloseHook func(a *API)

var closeHooks []CloseHook

// RegisterCloseHook subscribes to API.Close (call from init()).
func RegisterCloseHook(h CloseHook) { closeHooks = append(closeHooks, h) }

// routeMux is a ServeMux that remembers its patterns, so the route ×
// credential table test can see every registered route.
type routeMux struct {
	*http.ServeMux
	patterns []string
}

func (m *routeMux) HandleFunc(pattern string, h func(http.ResponseWriter, *http.Request)) {
	m.patterns = append(m.patterns, pattern)
	m.ServeMux.HandleFunc(pattern, h)
}

func (m *routeMux) Handle(pattern string, h http.Handler) {
	m.patterns = append(m.patterns, pattern)
	m.ServeMux.Handle(pattern, h)
}

// Routes returns the registered route patterns.
func (a *API) Routes() []string { return append([]string(nil), a.mux.patterns...) }

// Opts exposes the configuration to feature modules.
func (a *API) Opts() Options { return a.opts }

// New creates the API handler.
func New(opts Options) *API {
	if opts.Platform == nil {
		opts.Platform = platform.NewTest(nil)
	}
	if opts.Home == "" {
		opts.Home, _ = os.UserHomeDir()
	}
	if opts.SearchBudget <= 0 {
		opts.SearchBudget = 5 * time.Second
	}
	if opts.InfoBudget <= 0 {
		opts.InfoBudget = 3 * time.Second
	}
	if opts.ConfigDir == "" {
		opts.ConfigDir = DefaultConfigDir()
	}
	a := &API{opts: opts, mux: &routeMux{ServeMux: http.NewServeMux()}}
	a.goSafe("temps.sweep", func() { SweepOpenTemps("", openTempMaxAge) }) // leftovers of earlier runs (QA2-19)
	get := func(p string, h http.HandlerFunc) { a.mux.HandleFunc(p, method(http.MethodGet, h)) }
	post := func(p string, h http.HandlerFunc) { a.mux.HandleFunc(p, method(http.MethodPost, h)) }
	get("/api/ping", a.ping)
	get("/api/places", a.places)
	get("/api/list", a.list)
	get("/api/tree", a.tree)
	get("/api/search", a.search)
	a.mux.HandleFunc("/api/raw", a.raw) // GET + HEAD
	get("/api/text", a.text)
	get("/api/info", a.info)
	a.mux.HandleFunc("/api/pins", a.pins) // GET + POST
	post("/api/mkdir", a.mkdir)
	post("/api/newfile", a.newfile)
	post("/api/rename", a.rename)
	post("/api/copy", a.copy)
	post("/api/move", a.move)
	post("/api/trash", a.trash)
	post("/api/open", a.open)
	post("/api/reveal", a.reveal)
	post("/api/terminal", a.terminal)
	for _, ext := range extensions {
		ext(a, get, post)
	}
	a.mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusNotFound, "Unknown endpoint")
	})
	return a
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	forceAgent(r) // the clientToken reaches agent routes only through the agent filter (AD-1)
	if !ai.ModelsAllowed() {
		if IsMCPRequest(r) {
			writeErrCode(w, http.StatusForbidden, CodeNotInBuild, "Agents (MCP) are not part of this build of Strom.")
			return
		}
		if ModelRoute(r.URL.Path) {
			writeErrCode(w, http.StatusNotFound, CodeNotInBuild, "Language models are not part of this build of Strom.")
			return
		}
	}
	if !authorize(w, r) { // route × credential table (auth.go)
		return
	}
	if IsMCPRequest(r) { // agents: allowlist + privacy scope (mcp_filter.go)
		a.serveMCP(w, r)
		return
	}
	a.mux.ServeHTTP(w, r)
}

// UICSPHardening are the Content-Security-Policy directives that
// default-src does not cover (G1-10). The UI page's own policy (indexCSP in
// main.go) must contain them too.
const UICSPHardening = "base-uri 'none'; form-action 'none'; object-src 'none'"

// RawPath is the only endpoint that also accepts the token as the "t" query
// parameter (needed for <img>/<video>/<iframe> src attributes).
const RawPath = "/api/raw"

// EventsPath (Server-Sent Events) also accepts the "t" query parameter,
// because EventSource cannot set request headers.
const EventsPath = "/api/events"

// Guard is GuardWith for a single page token (no clientToken, no shell).
func Guard(token string, port int, next http.Handler) http.Handler {
	return GuardWith(&Credentials{UI: token}, port, next)
}

// GuardWith rejects requests whose Host header is not 127.0.0.1:port or
// localhost:port, and /api/* requests without a valid credential in the
// X-Strom-Token header (or, for /api/raw, /api/thumb and /api/events only,
// the uiToken or shellToken as the "t" query parameter). Both failures
// yield 403. A request other than GET or HEAD that carries an Origin header
// must name Strom's own page as its origin (403 otherwise). It also sets
// security headers common to all responses. The credential found is passed
// on in the request context; the API applies the route × credential table
// (auth.go).
func GuardWith(creds *Credentials, port int, next http.Handler) http.Handler {
	allowed := map[string]bool{
		"127.0.0.1:" + strconv.Itoa(port): true,
		"localhost:" + strconv.Itoa(port): true,
	}
	origins := map[string]bool{
		"http://127.0.0.1:" + strconv.Itoa(port): true,
		"http://localhost:" + strconv.Itoa(port): true,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		// G1-10: nothing of ours is meant to be read or opened across origins
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		// Clickjacking protection: nothing may be framed cross-origin. Only
		// /api/raw stays frameable by our own page (PDF preview iframe).
		// Handlers that set their own CSP must keep a frame-ancestors
		// directive; X-Frame-Options covers them regardless.
		if r.URL.Path == RawPath {
			h.Set("X-Frame-Options", "SAMEORIGIN")
			h.Set("Content-Security-Policy", "frame-ancestors 'self'")
		} else {
			h.Set("X-Frame-Options", "DENY")
			h.Set("Content-Security-Policy", "frame-ancestors 'none'; "+UICSPHardening)
		}
		if !allowed[strings.ToLower(r.Host)] {
			writeErrCode(w, http.StatusForbidden, CodeAuth, "Host not allowed")
			return
		}
		// A request that changes something and says it comes from a web page must come from Strom's own
		// page. The token already keeps foreign pages out (they cannot read it); this is a second lock.
		if o := r.Header.Get("Origin"); o != "" && r.Method != http.MethodGet && r.Method != http.MethodHead && !origins[strings.ToLower(o)] {
			writeErrCode(w, http.StatusForbidden, CodeAuth, "Origin not allowed")
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api" {
			cred := creds.identify(r.Header.Get("X-Strom-Token"), true, true, true)
			if cred == CredNone && (r.URL.Path == RawPath || r.URL.Path == ThumbPath || r.URL.Path == EventsPath) {
				cred = creds.identify(r.URL.Query().Get("t"), true, false, true)
			}
			if cred == CredNone {
				writeErrCode(w, http.StatusForbidden, CodeAuth, "invalid token")
				return
			}
			r = withCredential(r, creds, cred)
		}
		next.ServeHTTP(w, r)
	})
}

// ---------------------------------------------------------------- helpers

type httpError struct {
	status int
	msg    string
}

func (e *httpError) Error() string { return e.msg }

func badRequest(format string, args ...any) error {
	return &httpError{http.StatusBadRequest, fmt.Sprintf(format, args...)}
}

func conflict(format string, args ...any) error {
	return &httpError{http.StatusConflict, fmt.Sprintf(format, args...)}
}

// errExists is conflict with the error code "exists" (a name is taken).
func errExists(format string, args ...any) error {
	return withCode(CodeExists, conflict(format, args...))
}

func method(m string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != m {
			w.Header().Set("Allow", m)
			writeErr(w, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}
		h(w, r)
	}
}

// Error codes: every JSON error carries {"error": message, "code": code}.
// The message is for people and may change; the code is the contract for
// programs (UI, CLI, MCP, Shortcuts). The HTTP status stays as before; a
// status names its default code (codeForStatus) and the cases below refine
// it. New codes may be added; an existing code keeps its meaning
// (DESIGN.md "Error codes").
const (
	CodeInvalid      = "invalid"            // 400: the request is malformed or a value is not allowed
	CodeAuth         = "auth"               // 403: wrong or missing token, foreign Host or Origin
	CodeForbidden    = "forbidden"          // 403: refused for another reason (e.g. a blocked action)
	CodePermission   = "permission"         // 403: macOS refused the access (permissions, Full Disk Access)
	CodeReadOnly     = "read_only"          // read-only volume (403) or inside an archive (400)
	CodeScope        = "scope"              // 403: the route is not open to this client (agents, the CLI/MCP token, the shell-only bridge)
	CodeOutsideScope = "outside_scope"      // 403: the path is outside what this client may see (privacy)
	CodeNotFound     = "not_found"          // 404: the item, endpoint or record does not exist
	CodeNotInBuild   = "not_in_build"       // 404 (403 for agents): the feature is not part of this build
	CodeMethod       = "method_not_allowed" // 405
	CodeConflict     = "conflict"           // 409: the state does not allow it now (not empty, in use, stale)
	CodeNotHeadless  = "not_headless"       // 409: POST /api/handover to an engine with a window (it keeps its data folder)
	CodeExists       = "exists"             // 409: an item with that name already exists
	CodeNotLocal     = "not_downloaded"     // 409: the file is in the cloud and not downloaded
	CodeTooLarge     = "too_large"          // 413
	CodeUnsupported  = "unsupported"        // 415/501: not possible on this system or for this format
	CodeCancelled    = "cancelled"          // 408
	CodeRateLimited  = "rate_limited"       // 429
	CodeUnavailable  = "unavailable"        // 503: the service is not available right now
	CodeTimeout      = "timeout"            // 504: a volume or helper did not answer in time
	CodeNoSpace      = "no_space"           // 507
	CodeInternal     = "internal"           // 500/502: anything else
	// CodeLeavesMac ("leaves_mac", leaveguard.go): 409, the write would put
	// local data into a synced folder or onto a share; the window asks.
)

// codeForStatus is the default error code of an HTTP status.
func codeForStatus(status int) string {
	switch status {
	case http.StatusBadRequest:
		return CodeInvalid
	case http.StatusUnauthorized, http.StatusForbidden:
		return CodeForbidden
	case http.StatusNotFound:
		return CodeNotFound
	case http.StatusMethodNotAllowed:
		return CodeMethod
	case http.StatusRequestTimeout:
		return CodeCancelled
	case http.StatusConflict:
		return CodeConflict
	case http.StatusRequestEntityTooLarge:
		return CodeTooLarge
	case http.StatusUnsupportedMediaType, http.StatusNotImplemented:
		return CodeUnsupported
	case http.StatusTooManyRequests:
		return CodeRateLimited
	case http.StatusServiceUnavailable:
		return CodeUnavailable
	case http.StatusGatewayTimeout:
		return CodeTimeout
	case http.StatusInsufficientStorage:
		return CodeNoSpace
	}
	return CodeInternal
}

// codedError gives err an explicit error code (errCode); status and message
// stay those of err.
type codedError struct {
	error
	code string
}

func (e *codedError) Unwrap() error { return e.error }

func withCode(code string, err error) error { return &codedError{err, code} }

// errCode returns the error code for err (see the Code constants).
func errCode(err error) string {
	var ce *codedError
	var lv *leaveError
	switch {
	case errors.As(err, &lv):
		return CodeLeavesMac
	case errors.As(err, &ce):
		return ce.code
	case errors.Is(err, errCloudOnly):
		return CodeNotLocal
	case errors.Is(err, fs.ErrNotExist):
		return CodeNotFound
	case errors.Is(err, fs.ErrExist):
		return CodeExists
	case errors.Is(err, fs.ErrPermission):
		return CodePermission
	case errors.Is(err, syscall.EROFS):
		return CodeReadOnly
	}
	return codeForStatus(statusOf(err))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	if status >= 400 {
		v = withErrCode(v, codeForStatus(status))
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.Encode(v)
}

// withErrCode adds code to an error body ({"error": …} map) that has none.
func withErrCode(v any, code string) any {
	switch m := v.(type) {
	case map[string]string:
		if _, ok := m["error"]; ok {
			if _, has := m["code"]; !has {
				m["code"] = code
			}
		}
	case map[string]any:
		if _, ok := m["error"]; ok {
			if _, has := m["code"]; !has {
				m["code"] = code
			}
		}
	}
	return v
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// writeErrCode is writeErr with an explicit error code.
func writeErrCode(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"error": msg, "code": code})
}

// fail writes err with an appropriate status code and error code.
func fail(w http.ResponseWriter, err error) {
	var le *leaveError
	if errors.As(err, &le) {
		leaveFail(w, le) // the leave guard: 409 "leaves_mac" with what would leave
		return
	}
	if errors.Is(err, fs.ErrPermission) {
		// Actionable: the UI offers a button that opens this pane.
		writeJSON(w, http.StatusForbidden, map[string]string{"error": errMessage(err), "code": errCode(err), "settingsUrl": FullDiskAccessURL})
		return
	}
	writeErrCode(w, statusOf(err), errCode(err), errMessage(err))
}

// errBody is an error body for handlers that add fields of their own
// ({"error","code"} plus extra).
func errBody(err error, extra map[string]any) map[string]any {
	m := map[string]any{"error": errMessage(err), "code": errCode(err)}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

// FullDiskAccessURL opens System Settings › Privacy & Security › Full Disk Access.
const FullDiskAccessURL = "x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles"

func statusOf(err error) int {
	var he *httpError
	var lv *leaveError
	switch {
	case errors.As(err, &lv):
		return lv.status()
	case errors.As(err, &he):
		return he.status
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ENOTDIR):
		// ENOTDIR: a path through a file ("report.txt/x") names nothing either
		return http.StatusNotFound
	case errors.Is(err, fs.ErrExist):
		return http.StatusConflict
	case errors.Is(err, fs.ErrPermission):
		return http.StatusForbidden // body says "Permission denied…", never "invalid token"
	case errors.Is(err, syscall.ENAMETOOLONG), errors.Is(err, syscall.EINVAL), errors.Is(err, syscall.ELOOP):
		return http.StatusBadRequest // ELOOP: a path through a symbolic link loop can't be resolved
	case errors.Is(err, syscall.EROFS):
		return http.StatusForbidden
	case errors.Is(err, syscall.EBUSY), errors.Is(err, syscall.ENOTEMPTY):
		return http.StatusConflict
	case errors.Is(err, syscall.ENOSPC):
		return http.StatusInsufficientStorage
	default:
		return http.StatusInternalServerError
	}
}

// errMessage returns a short English message for common errors.
func errMessage(err error) string {
	var he *httpError
	if errors.As(err, &he) {
		return he.msg
	}
	var pe *fs.PathError
	var le *os.LinkError
	path := ""
	if errors.As(err, &pe) {
		path = pe.Path
	} else if errors.As(err, &le) {
		path = le.Old // the item being moved/renamed, not its destination
	}
	suffix := ""
	if path != "" {
		suffix = ": " + path
	}
	switch {
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ENOTDIR):
		return "Item does not exist" + suffix
	case errors.Is(err, fs.ErrExist):
		return "An item with that name already exists" + suffix
	case errors.Is(err, fs.ErrPermission):
		return "Permission denied" + suffix + " — check the item's permissions, or grant Strom Full Disk Access in System Settings › Privacy & Security"
	case errors.Is(err, syscall.ENOTEMPTY):
		return "Folder is not empty" + suffix
	case errors.Is(err, syscall.ENOSPC):
		return "Not enough disk space" + suffix + " — free up space and try again"
	case errors.Is(err, syscall.ENAMETOOLONG):
		return "Name is too long" + suffix + " — use a shorter name"
	case errors.Is(err, syscall.EROFS):
		return "The volume is read-only" + suffix
	case errors.Is(err, syscall.EBUSY):
		return "The item is in use" + suffix + " — close the app using it and try again"
	case errors.Is(err, syscall.ELOOP):
		return "Too many levels of symbolic links" + suffix
	case errors.Is(err, syscall.EXDEV):
		return "The item can't be moved to another volume this way" + suffix
	}
	return err.Error()
}

// cleanPath expands ~, requires an absolute path and cleans it.
//
// Paths are never trimmed: "report " and "report" are different files
// (QA2-01).
func (a *API) cleanPath(p string) (string, error) {
	if p == "" {
		return "", badRequest("Path is missing")
	}
	if strings.ContainsRune(p, 0) {
		return "", badRequest("Path must not contain a NUL character")
	}
	if p == "~" {
		p = a.opts.Home
	} else if strings.HasPrefix(p, "~/") {
		p = filepath.Join(a.opts.Home, p[2:])
	}
	if !filepath.IsAbs(p) {
		return "", badRequest("Path must be absolute: %s", p)
	}
	return filepath.Clean(p), nil
}

// ExpandPath expands ~ relative to home and makes p absolute and clean.
func ExpandPath(p, home string) (string, error) {
	if p == "~" {
		p = home
	} else if strings.HasPrefix(p, "~/") {
		p = filepath.Join(home, p[2:])
	}
	return filepath.Abs(p)
}

func (a *API) queryPath(r *http.Request) (string, error) {
	return a.cleanPath(r.URL.Query().Get("path"))
}

func queryBool(r *http.Request, key string) bool {
	switch strings.ToLower(r.URL.Query().Get(key)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// maxBody limits JSON request bodies.
const maxBody = 1 << 20

// maxBodyBulk limits bodies of endpoints that take whole selections
// (copy, move, trash, compress, batch rename, jobs): 10k+ paths.
const maxBodyBulk = 32 << 20

func decode(w http.ResponseWriter, r *http.Request, v any) error {
	return decodeLimit(w, r, v, maxBody)
}

// decodeBulk is decode with the larger maxBodyBulk limit.
func decodeBulk(w http.ResponseWriter, r *http.Request, v any) error {
	return decodeLimit(w, r, v, maxBodyBulk)
}

func decodeLimit(w http.ResponseWriter, r *http.Request, v any, limit int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return &httpError{http.StatusRequestEntityTooLarge, "Request is too large"}
		}
		return badRequest("Invalid JSON: %v", err)
	}
	return nil
}

// validName checks a single path component.
func validName(name string) error {
	if strings.TrimSpace(name) == "" {
		return badRequest("Name must not be empty")
	}
	if strings.ContainsRune(name, 0) {
		return badRequest("Name must not contain a NUL character")
	}
	if strings.ContainsRune(name, '/') {
		return badRequest("Name must not contain “/”")
	}
	if len(name) > 255 {
		return badRequest("Name is too long (max. 255 bytes)")
	}
	if name == "." || name == ".." {
		return badRequest("Invalid name: %s", name)
	}
	return nil
}

// requireDir returns an error unless p is an existing directory.
func requireDir(p string) error {
	fi, err := os.Stat(p)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return badRequest("Not a folder: %s", p)
	}
	return nil
}

// modelRoutes are the routes of features that need a language model or serve
// agents: chat, model settings and downloads, Ollama, Apple's model bridge,
// the gardener, the transparency log of model calls, context packs and the
// agents' own routes. A build without models (ai.ModelsAllowed false)
// answers 404 for all of them.
var modelRoutes = []string{"/api/mind/chat", "/api/mind/models", "/api/mind/log", "/api/mind/apple", "/api/mind/ollama",
	"/api/mind/pull", "/api/mind/garden", "/api/mind/pack", "/api/mcp"}

// ModelRoute reports whether path belongs to a feature that needs a model.
func ModelRoute(path string) bool {
	for _, p := range modelRoutes {
		if path == p || strings.HasPrefix(path, p+"/") || strings.HasPrefix(path, p+"s") && (len(path) == len(p)+1 || path[len(p)+1] == '/') {
			return true
		}
	}
	return false
}
