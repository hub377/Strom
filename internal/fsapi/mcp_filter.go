package fsapi

// MCP scope enforcement (DESIGN §19.7, §19.15).
//
// `strom-server --mcp` talks to the running server like the CLI does
// (instance.json: port + clientToken) and marks every request with the header
// X-Strom-Client: mcp. The header is a label, not the boundary (AD-1): every
// clientToken request on an agent route is treated as an agent request
// whatever it says (forceAgent in auth.go), and the clientToken reaches no
// other route but the CLI's. For agent requests the API:
//
//   - only serves an allowlist of read endpoints plus /api/remote (reveal),
//     /api/mcp/scope, /api/mcp/recent and /api/mind/* (whose handlers must
//     also apply the helpers in this file);
//   - rejects (403) a request whose "path" query parameter or JSON body
//     path fields name something an agent may not see;
//   - drops every object with an invisible "path" (and invisible path
//     strings in arrays) from the JSON response, as a second line of
//     defence for handlers that forgot to filter.
//
// Visible to agents = inside a watched root, not inside a hidden (dot)
// folder, and privacy level "cloud" — or "local" when the setting "Allow
// MCP clients for local-only folders" is on. "off" is never visible.
// Symlinks are checked on both their own path and their target.
//
// The policy is read from the mind/ai modules' files in ConfigDir/mind
// (roots.json, ai-settings.json — see mcpFallbackPolicy); levels come from
// the engine's ai.Privacy and a read-only view of privacy.json, by file
// identity (AD-5), and the stricter answer wins. Tests may install their own
// source with SetMCPPolicyFunc. Defaults:
// ~/Documents, ~/Desktop, ~/Downloads, level "local", local not allowed —
// so a fresh install shows nothing to agents until the user opts in.

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"strom/internal/ai"
	"strom/internal/mind"
)

// MCPClientHeader / MCPClientValue mark requests made by the MCP server.
const (
	MCPClientHeader = "X-Strom-Client"
	MCPClientValue  = "mcp"
)

// Privacy levels (§19.8).
const (
	PrivacyOff   = "off"
	PrivacyLocal = "local"
	PrivacyCloud = "cloud"
)

// mcpHiddenMsg is the one message for everything an agent may not see
// (it does not tell "does not exist" from "hidden").
const mcpHiddenMsg = "Not visible to agents: this item is not shared with agents. Agents see only Strom's watched folders (Settings › Intelligence) " +
	"whose privacy level is \"cloud\", or \"local\" when \"Allow MCP clients for local-only folders\" is on."

// IsMCPRequest reports whether r comes from the MCP server.
func IsMCPRequest(r *http.Request) bool {
	return r != nil && strings.EqualFold(strings.TrimSpace(r.Header.Get(MCPClientHeader)), MCPClientValue)
}

// MCPPolicy is what MCP clients may see.
type MCPPolicy struct {
	// Roots are the watched roots (absolute paths).
	Roots []string
	// Level returns the effective (inherited) privacy level of an
	// absolute path: "off", "local" or "cloud". nil means "local".
	Level func(path string) string
	// AllowLocal is the setting "Allow MCP clients for local-only folders".
	AllowLocal bool
	// Folders are the folders that have an explicit privacy level of their
	// own (the keys of privacy.json). A visible one nested under a folder
	// that is not visible is a share root (see shareRoots).
	Folders []string
	// PacksDir is the context pack folder. Its content reaches agents only
	// through the pack routes (which check every file listed in a pack),
	// never as plain files. "" = the default folder.
	PacksDir string
}

var (
	mcpPolicyMu   sync.RWMutex
	mcpPolicyFunc func(a *API) MCPPolicy
)

// SetMCPPolicyFunc installs another policy source (tests use it). nil
// restores the file-based default (mcpFallbackPolicy).
func SetMCPPolicyFunc(f func(a *API) MCPPolicy) {
	mcpPolicyMu.Lock()
	mcpPolicyFunc = f
	mcpPolicyMu.Unlock()
}

// MCPPolicy returns the current policy.
func (a *API) MCPPolicy() MCPPolicy {
	mcpPolicyMu.RLock()
	f := mcpPolicyFunc
	mcpPolicyMu.RUnlock()
	var pol MCPPolicy
	if f != nil {
		pol = f(a)
	} else {
		pol = a.mcpFallbackPolicy()
	}
	if pol.PacksDir == "" {
		pol.PacksDir = a.mcpPacksDir()
	}
	return pol
}

// mcpFallbackPolicy reads the files of the mind and ai modules in
// ConfigDir/mind: roots.json {"roots":[…]} (default ~/Documents,
// ~/Desktop, ~/Downloads) and ai-settings.json
// {"mcp":{"allowLocalOnlyForMCP":bool}} (default false); missing files yield
// the defaults. A path's level comes from the evaluator Strom Mind uses
// (ai.Privacy, AD-5), asked twice: the engine's own (live) one and a
// read-only view of privacy.json as it is on disk, which the ai package
// loads itself (default level "local"). The stricter answer wins, so neither
// can open what the other closes. Both decide "inside a folder" by file
// identity, so another spelling of an Off folder on a volume that ignores
// case or Unicode normalisation is still Off. Privacy settings that can't be
// used (privacy.json and privacy.json.bak unusable, or reported as failing
// closed) give agents nothing (AD-3): no roots, every path Off.
func (a *API) mcpFallbackPolicy() MCPPolicy {
	home := a.opts.Home
	dir := filepath.Join(a.opts.ConfigDir, "mind")
	pol := MCPPolicy{Roots: []string{
		filepath.Join(home, "Documents"), filepath.Join(home, "Desktop"), filepath.Join(home, "Downloads"),
	}}
	var roots struct {
		Roots []string `json:"roots"`
	}
	if readJSONFile(filepath.Join(dir, "roots.json"), &roots) && roots.Roots != nil {
		pol.Roots = nil
		for _, r := range roots.Roots {
			if p, err := ExpandPath(r, home); err == nil && looksAbsPath(r) {
				pol.Roots = append(pol.Roots, p)
			}
		}
	}
	live := a.aiService().Privacy // the owner of privacy.json reads it first
	view := ai.LoadPrivacyView(filepath.Join(dir, "privacy.json"))
	if live.FailClosed() || view.FailClosed() {
		pol.Roots, pol.Folders = []string{}, nil
		pol.Level = func(string) string { return PrivacyOff }
		return pol
	}
	pol.Level = func(p string) string { return stricterPrivacy(live.Level(p), view.Level(p)) }
	seen := map[string]bool{}
	for _, f := range append(live.List(), view.List()...) {
		if !seen[f.Path] {
			seen[f.Path] = true
			pol.Folders = append(pol.Folders, f.Path)
		}
	}
	sort.Strings(pol.Folders)
	var aiSettings struct {
		MCP struct {
			AllowLocal bool `json:"allowLocalOnlyForMCP"`
		} `json:"mcp"`
	}
	if readJSONFile(filepath.Join(dir, "ai-settings.json"), &aiSettings) {
		pol.AllowLocal = aiSettings.MCP.AllowLocal
	}
	return pol
}

// stricterPrivacy returns the more restrictive of two privacy levels (anything
// but "local" and "cloud" counts as Off).
func stricterPrivacy(x, y string) string {
	rank := func(l string) int {
		switch l {
		case PrivacyCloud:
			return 2
		case PrivacyLocal:
			return 1
		}
		return 0
	}
	if rank(y) < rank(x) {
		x = y
	}
	if rank(x) == 0 {
		return PrivacyOff
	}
	return x
}

// readJSONFile decodes a small JSON file; false when missing or invalid.
func readJSONFile(path string, v any) bool {
	b, err := os.ReadFile(path)
	return err == nil && len(b) <= 4<<20 && json.Unmarshal(b, v) == nil
}

// mcpPacksDir is where context packs live (§19.6): roots.json "packDir",
// default ~/Documents/Strom Context Packs.
func (a *API) mcpPacksDir() string {
	var f struct {
		PackDir string `json:"packDir"`
	}
	if readJSONFile(filepath.Join(a.opts.ConfigDir, "mind", "roots.json"), &f) && filepath.IsAbs(f.PackDir) {
		return filepath.Clean(f.PackDir)
	}
	return filepath.Join(a.opts.Home, "Documents", "Strom Context Packs")
}

// pathWithin reports whether p is root or inside it (both clean).
func pathWithin(p, root string) bool {
	if root == "/" {
		return strings.HasPrefix(p, "/")
	}
	return p == root || strings.HasPrefix(p, root+"/")
}

// mcpScope is a policy prepared for many checks (roots also resolved
// through symlinks, e.g. /var → /private/var).
type mcpScope struct {
	pol   MCPPolicy
	roots []string
	// aliases maps a root's symlink-resolved form back to the root as the
	// user configured it (macOS: /var/… is /private/var/…), so privacy
	// levels — stored under the configured paths — apply to both forms.
	aliases [][2]string // {resolved, configured}
	// packs are the context pack folder (and its resolved form): plain
	// access to files in it is never visible to agents.
	packs []string
	// packFI is the pack folder's identity (nil: it does not exist).
	// packDirs remembers, per folder, whether it is inside the pack folder.
	packFI   os.FileInfo
	packMu   sync.Mutex
	packDirs map[string]bool
	// stat looks up identities for the pack folder check (os.Stat; tests
	// emulate a volume that ignores case).
	stat func(string) (os.FileInfo, error)
}

func newMCPScope(pol MCPPolicy) *mcpScope { return newMCPScopeStat(pol, os.Stat) }

func newMCPScopeStat(pol MCPPolicy, stat func(string) (os.FileInfo, error)) *mcpScope {
	s := &mcpScope{pol: pol, stat: stat}
	if pd := pol.PacksDir; pd != "" && filepath.IsAbs(pd) {
		pd = filepath.Clean(pd)
		s.packs = []string{pd}
		if r := resolveExisting(pd); r != pd {
			s.packs = append(s.packs, r)
		}
		if fi, err := stat(pd); err == nil {
			s.packFI, s.packDirs = fi, map[string]bool{}
		}
	}
	seen := map[string]bool{}
	for _, r := range pol.Roots {
		if r == "" || !filepath.IsAbs(r) {
			continue
		}
		r = filepath.Clean(r)
		if rr := resolveExisting(r); rr != r {
			s.aliases = append(s.aliases, [2]string{rr, r})
		}
		for _, c := range []string{r, resolveExisting(r)} {
			if !seen[c] {
				seen[c] = true
				s.roots = append(s.roots, c)
			}
		}
	}
	return s
}

func (s *mcpScope) level(p string) string {
	if s.pol.Level == nil {
		return PrivacyLocal
	}
	for _, a := range s.aliases {
		if pathWithin(p, a[0]) && !pathWithin(p, a[1]) {
			p = a[1] + strings.TrimPrefix(p, a[0])
			break
		}
	}
	return s.pol.Level(p)
}

// lexical checks p without following symlinks.
func (s *mcpScope) lexical(p string) bool {
	root := ""
	for _, r := range s.roots {
		if pathWithin(p, r) && len(r) > len(root) {
			root = r
		}
	}
	if root == "" {
		return false
	}
	if rest := strings.TrimPrefix(strings.TrimPrefix(p, root), "/"); rest != "" {
		for _, seg := range strings.Split(rest, "/") {
			if strings.HasPrefix(seg, ".") {
				return false // hidden files and folders are out of scope (§19.1)
			}
		}
	}
	switch s.level(p) {
	case PrivacyCloud:
		return true
	case PrivacyLocal:
		return s.pol.AllowLocal
	}
	return false
}

// visible checks p (absolute; archive paths "a.zip!/x" are judged by the
// archive file) and, when it is or passes through a symlink, its target.
func (s *mcpScope) visible(p string) bool {
	if p == "" || !filepath.IsAbs(p) || strings.ContainsRune(p, 0) {
		return false
	}
	p = filepath.Clean(p)
	if ref, virtual, err := parseArchivePath(p); virtual {
		if err != nil {
			return false
		}
		p = ref.Archive
	}
	if !s.lexical(p) {
		return false
	}
	r := resolveExisting(p)
	if r != p && !s.lexical(r) {
		return false
	}
	if s.inPacks(p) || r != p && s.inPacks(r) {
		return false // pack content: only through the pack routes
	}
	return true
}

// inPacks reports whether p is the context pack folder or inside it. The
// name is not enough: on a volume that ignores case or Unicode normalisation
// another spelling opens the same folder, so p and the folders above it are
// also compared with the pack folder by identity (AD-5).
func (s *mcpScope) inPacks(p string) bool {
	for _, pk := range s.packs {
		if pathWithin(p, pk) {
			return true
		}
	}
	if s.packFI == nil {
		return false // no folder: nothing to reach under another name
	}
	if fi, err := s.stat(p); err == nil && os.SameFile(fi, s.packFI) {
		return true
	}
	return s.dirInPacks(filepath.Dir(p))
}

// dirInPacks is the identity part of inPacks for a folder, remembered per
// folder (the entries of a listing share theirs).
func (s *mcpScope) dirInPacks(d string) bool {
	s.packMu.Lock()
	v, ok := s.packDirs[d]
	s.packMu.Unlock()
	if ok {
		return v
	}
	if fi, err := s.stat(d); err == nil && os.SameFile(fi, s.packFI) {
		v = true
	} else if parent := filepath.Dir(d); parent != d {
		v = s.dirInPacks(parent)
	}
	s.packMu.Lock()
	s.packDirs[d] = v
	s.packMu.Unlock()
	return v
}

// shareRoots are the folders agents start from: the watched roots that are
// visible, plus every folder with a privacy level of its own that is visible
// although the folder around it is not (B2-09: a "cloud" folder inside a
// "local" root is how the user shares it). Sorted, without duplicates.
func (s *mcpScope) shareRoots() []string {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	for _, r := range s.pol.Roots {
		if r != "" && filepath.IsAbs(r) && s.visible(filepath.Clean(r)) {
			add(filepath.Clean(r))
		}
	}
	for _, f := range s.pol.Folders {
		if f = filepath.Clean(f); filepath.IsAbs(f) && s.visible(f) && !s.visible(filepath.Dir(f)) {
			add(f)
		}
	}
	sort.Strings(out)
	return out
}

// resolveExisting resolves symlinks in the longest existing prefix of p.
func resolveExisting(p string) string {
	rest := ""
	cur := p
	for {
		if r, err := filepath.EvalSymlinks(cur); err == nil {
			if rest == "" {
				return r
			}
			return filepath.Join(r, rest)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return p
		}
		if rest == "" {
			rest = filepath.Base(cur)
		} else {
			rest = filepath.Join(filepath.Base(cur), rest)
		}
		cur = parent
	}
}

// MCPVisible reports whether path may be shown to the client of r. It is
// always true for requests that are not from the MCP server.
func (a *API) MCPVisible(r *http.Request, path string) bool {
	if !IsMCPRequest(r) {
		return true
	}
	p, err := a.cleanPath(path)
	if err != nil {
		return false
	}
	return newMCPScope(a.MCPPolicy()).visible(p)
}

// MCPVisibleFunc returns a reusable visibility check for r (one policy
// lookup for many paths); always-true for non-MCP requests.
func (a *API) MCPVisibleFunc(r *http.Request) func(path string) bool {
	if !IsMCPRequest(r) {
		return func(string) bool { return true }
	}
	s := newMCPScope(a.MCPPolicy())
	return func(path string) bool {
		p, err := a.cleanPath(path)
		return err == nil && s.visible(p)
	}
}

// MCPFilter returns the items of a list whose path is visible to the
// client of r (unchanged for non-MCP requests).
func MCPFilter[T any](a *API, r *http.Request, items []T, path func(T) string) []T {
	if !IsMCPRequest(r) {
		return items
	}
	vis := a.MCPVisibleFunc(r)
	out := make([]T, 0, len(items))
	for _, it := range items {
		if vis(path(it)) {
			out = append(out, it)
		}
	}
	return out
}

// MCPAllowsModelText reports whether text derived from a file (summaries,
// extracted entities, excerpts) may be given to the MCP client: same rule
// as visibility. Mind handlers should use it before embedding file-derived
// text in responses that have no "path" field next to it.
func (a *API) MCPAllowsModelText(r *http.Request, path string) bool { return a.MCPVisible(r, path) }

// MCPDeny writes the standard 403 for an invisible path. The message does
// not repeat the path (nothing about a hidden item is echoed).
func MCPDeny(w http.ResponseWriter, path string) {
	writeJSON(w, http.StatusForbidden, map[string]any{"error": mcpHiddenMsg, "code": CodeOutsideScope, "mcpHidden": true})
}

// ---------------------------------------------------------------- gate

// mcpRoute classifies one route an agent may call. Everything that is not
// in mcpRoutes is refused for agents (403): a new route is closed to agents
// until someone adds it here, with the way its visibility is enforced.
type mcpRoute struct {
	// Methods the route accepts from agents.
	Methods []string
	// Kind: "read" (changes nothing), "propose" (queues a proposal in the
	// user's inbox), "create" (writes a reference pack: CONTEXT.md and
	// context.json, bounded) or "signal" (shows something in the window).
	Kind string
	// Enforce says how visibility is applied.
	Enforce string
	// Query lists the query parameters passed on to the handler; all
	// others are dropped (hidden, recursive, visit …).
	Query []string
}

func (r mcpRoute) allows(method string) bool {
	for _, m := range r.Methods {
		if m == method {
			return true
		}
	}
	return false
}

var (
	mGET  = []string{http.MethodGet}
	mPOST = []string{http.MethodPost}
)

// mcpRoutes are the routes agents may call (exact paths; see
// mcpRouteFor for /api/mind/proposals/<id>).
var mcpRoutes = map[string]mcpRoute{
	"/api/ping":   {mGET, "read", "none (no data)", nil},
	"/api/list":   {mGET, "read", "path checked, entries filtered", []string{"path"}},
	"/api/search": {mGET, "read", "path checked, hits filtered, limit applied after the filter", []string{"path", "q", "limit", "content", "engine"}},
	"/api/info":   {mGET, "read", "path checked, folder totals count visible entries only", []string{"path"}},
	"/api/text":   {mGET, "read", "path checked", []string{"path", "max"}},
	"/api/meta":   {mPOST, "read", "body paths checked", nil},
	"/api/remote": {mPOST, "signal", "path checked, cmd reveal|open, rate limited", nil},

	"/api/mcp/scope":  {mGET, "read", "share roots and packs filtered", nil},
	"/api/mcp/recent": {mGET, "read", "walk limited to visible folders, hits filtered", []string{"since", "path", "limit"}},

	"/api/mind/related":  {mGET, "read", "id/path resolved to files, restricted view", []string{"id", "path"}},
	"/api/mind/node":     {mGET, "read", "id/path resolved to files, restricted view", []string{"id", "path"}},
	"/api/mind/why":      {mGET, "read", "id/path resolved to files, restricted view", []string{"id", "path", "context"}},
	"/api/mind/entity":   {mGET, "read", "visible members only", []string{"id", "name", "doctype"}},
	"/api/mind/entities": {mGET, "read", "visible members only, limit after filter", []string{"q", "type", "limit"}},
	"/api/mind/clusters": {mGET, "read", "visible members only", nil},
	"/api/mind/list":     {mGET, "read", "visible members only", []string{"id", "name", "doctype"}},
	"/api/mind/changes":  {mGET, "read", "filter first, then limit", []string{"since", "limit"}},
	"/api/mind/ask":      {mPOST, "read", "visible files only", nil},
	"/api/mind/passages": {mPOST, "read", "scope paths checked, visible files only", nil},
	"/api/mind/chat":     {mPOST, "read", "scope paths checked, visible files only, needs the model setting", nil},

	"/api/mind/proposals": {[]string{http.MethodGet, http.MethodPost}, "propose", "GET: every target visible; POST: targets are visible absolute file paths", []string{"status", "limit"}},
	"/api/mind/pack":      {[]string{http.MethodGet, http.MethodPost}, "create", "GET: every file of the pack visible; POST: visible files only, no copies, capped", []string{"name"}},
}

// mcpProposalsPrefix is the route of one proposal (GET only).
const mcpProposalsPrefix = "/api/mind/proposals/"

// mcpRouteFor returns the classification of an agent route (false: not an
// agent route at all). Internal routes are never agent routes: the test hook
// /api/mind/proposals/run (excluded below) and /api/mind/test/learn; the
// routes with no caller (finder/prefs, mind/recluster, mind/digest,
// mind/packs) are gone (PLAN §3, TestRoutesWithNoCaller).
func mcpRouteFor(path string) (mcpRoute, bool) {
	if rt, ok := mcpRoutes[path]; ok {
		return rt, true
	}
	if id, ok := strings.CutPrefix(path, mcpProposalsPrefix); ok && id != "" && !strings.Contains(id, "/") && id != "run" {
		return mcpRoute{mGET, "read", "every target visible, else not found", nil}, true
	}
	return mcpRoute{}, false
}

// mcpPathKeys are JSON keys whose string value is a path.
var mcpPathKeys = map[string]bool{
	"path": true, "parent": true, "target": true, "from": true, "to": true, "src": true, "dst": true,
	"file": true, "folder": true, "dir": true, "dest": true, "source": true,
}

// mcpPathListKeys are JSON keys whose array of strings holds paths (request side).
var mcpPathListKeys = map[string]bool{"paths": true, "targets": true, "files": true, "roots": true}

func looksAbsPath(s string) bool {
	return strings.HasPrefix(s, "/") || s == "~" || strings.HasPrefix(s, "~/")
}

// mcpNow is the clock of the agent rate limits (tests replace it).
var mcpNow = time.Now

// Limits for what agents cause (B2-21, G1-14).
const (
	mcpRemoteMax    = 6 // /api/remote calls per mcpRemoteWindow
	mcpRemoteWindow = time.Minute
	mcpIdemMax      = 256 // remembered idempotency keys
	mcpIdemTTL      = 10 * time.Minute
)

// mcpGuards is the per-API state of the agent gate.
type mcpGuards struct {
	packMu sync.Mutex // one agent pack at a time (the cap must hold for parallel calls)
	mu     sync.Mutex
	remote []time.Time
	idem   map[string]*mcpIdemEntry
	order  []string
}

type mcpIdemEntry struct {
	done   chan struct{}
	at     time.Time
	status int
	hdr    http.Header
	body   []byte
}

func (a *API) mcpGuards() *mcpGuards {
	return a.State("mcpguards", func() any { return &mcpGuards{idem: map[string]*mcpIdemEntry{}} }).(*mcpGuards)
}

// allowRemote counts a /api/remote call; false when the agent is too fast.
func (g *mcpGuards) allowRemote() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := mcpNow()
	keep := g.remote[:0]
	for _, t := range g.remote {
		if now.Sub(t) < mcpRemoteWindow {
			keep = append(keep, t)
		}
	}
	g.remote = keep
	if len(g.remote) >= mcpRemoteMax {
		return false
	}
	g.remote = append(g.remote, now)
	return true
}

// idemStart registers key. first=true: the caller runs the request and must
// call finish; otherwise wait on entry.done and replay it.
func (g *mcpGuards) idemStart(key string) (e *mcpIdemEntry, first bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := mcpNow()
	if old := g.idem[key]; old != nil {
		select {
		case <-old.done:
			if now.Sub(old.at) < mcpIdemTTL {
				return old, false
			}
			delete(g.idem, key)
		default:
			return old, false
		}
	}
	e = &mcpIdemEntry{done: make(chan struct{}), at: now}
	g.idem[key] = e
	g.order = append(g.order, key)
	for len(g.order) > mcpIdemMax {
		delete(g.idem, g.order[0])
		g.order = g.order[1:]
	}
	return e, true
}

// idemFinish stores the answer (a server error is forgotten so a retry runs again).
func (g *mcpGuards) idemFinish(key string, e *mcpIdemEntry, status int, hdr http.Header, body []byte) {
	g.mu.Lock()
	if status >= 500 {
		if g.idem[key] == e {
			delete(g.idem, key)
		}
	} else {
		e.status, e.hdr, e.body = status, hdr, body
	}
	g.mu.Unlock()
	close(e.done)
}

// serveMCP handles a request from the MCP server (see file comment).
func (a *API) serveMCP(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	rt, ok := mcpRouteFor(p)
	if !ok {
		writeErrCode(w, http.StatusForbidden, CodeScope, "Not available to MCP clients: "+p)
		return
	}
	if !rt.allows(r.Method) {
		w.Header().Set("Allow", strings.Join(rt.Methods, ", "))
		writeErr(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	// Idempotent writes: the same key on the same route replays the first answer.
	if key := strings.TrimSpace(r.Header.Get("Idempotency-Key")); key != "" && r.Method == http.MethodPost && len(key) <= 120 {
		g := a.mcpGuards()
		full := p + "\x00" + key
		e, first := g.idemStart(full)
		if !first {
			select {
			case <-e.done:
			case <-r.Context().Done():
				writeErr(w, http.StatusRequestTimeout, "Cancelled")
				return
			}
			if e.body == nil {
				writeErr(w, http.StatusConflict, "The first request with this key did not finish; try again")
				return
			}
			for k, v := range e.hdr {
				w.Header()[k] = v
			}
			w.Header().Set("Idempotent-Replay", "true")
			w.WriteHeader(e.status)
			w.Write(e.body)
			return
		}
		rec := &mcpRecorder{h: http.Header{}, status: http.StatusOK}
		a.serveMCPOnce(rec, r, p, rt)
		hdr := rec.h.Clone()
		g.idemFinish(full, e, rec.status, hdr, append([]byte{}, rec.buf.Bytes()...))
		for k, v := range rec.h {
			w.Header()[k] = v
		}
		w.WriteHeader(rec.status)
		w.Write(rec.buf.Bytes())
		return
	}
	a.serveMCPOnce(w, r, p, rt)
}

// serveMCPOnce runs one allowed agent request through the privacy scope.
func (a *API) serveMCPOnce(w http.ResponseWriter, r *http.Request, p string, rt mcpRoute) {
	scope := newMCPScope(a.MCPPolicy())
	vis := func(s string) bool {
		c, err := a.cleanPath(s)
		return err == nil && scope.visible(c)
	}
	// Request side: query paths (only the parameters of the route survive).
	q := r.URL.Query()
	for k := range q {
		keep := false
		for _, want := range rt.Query {
			keep = keep || k == want
		}
		if !keep {
			q.Del(k)
		}
	}
	for _, key := range []string{"path", "file", "from", "to"} {
		if v := q.Get(key); v != "" && !vis(v) {
			MCPDeny(w, v)
			return
		}
	}
	// Limits are applied after the visibility filter: ask the handler for
	// the most it will give and cut afterwards.
	reqLimit := 0
	if p == "/api/search" {
		reqLimit = 500
		if s := q.Get("limit"); s != "" {
			if n, err := strconv.Atoi(s); err == nil && n > 0 {
				reqLimit = min(n, 10000)
			}
		}
		q.Set("limit", "10000")
	}
	// Entity ids (mind.AgentIDs): the engine id of a renamed entity spells
	// its earlier name. Agents know it by an id made from the current name;
	// an engine id an agent sends anyway is masked, so it is answered like
	// an id that does not exist, and given back as sent where the answer
	// repeats it (masked).
	var inIDs mind.AgentIDs
	var masked []string
	mindRoute := strings.HasPrefix(p, "/api/mind/")
	if mindRoute {
		if m := a.existingMind(); m != nil {
			inIDs = m.AgentIDs()
		}
	}
	if !inIDs.Empty() {
		for _, vs := range q {
			for i, v := range vs {
				var ms []string
				vs[i], ms = inIDs.Mask(v)
				masked = append(masked, ms...)
			}
		}
	}
	r.URL.RawQuery = q.Encode()
	var body []byte
	if r.Body != nil && r.Method != http.MethodGet && r.Method != http.MethodHead {
		var err error
		body, err = io.ReadAll(io.LimitReader(r.Body, maxBodyBulk+1))
		r.Body.Close()
		if err != nil {
			writeErr(w, http.StatusBadRequest, "Could not read the request")
			return
		}
		if len(bytes.TrimSpace(body)) > 0 {
			var v any
			if json.Unmarshal(body, &v) == nil {
				if bad := mcpFirstHidden(v, "", vis); bad != "" {
					MCPDeny(w, bad)
					return
				}
			}
			if !inIDs.Empty() {
				dec := json.NewDecoder(bytes.NewReader(body))
				dec.UseNumber() // numbers pass unchanged
				var v any
				if dec.Decode(&v) == nil {
					var ms []string
					v, _ = mcpRewriteValues(v, func(s string) string {
						out, m := inIDs.Mask(s)
						ms = append(ms, m...)
						return out
					})
					if len(ms) > 0 {
						if b, err := json.Marshal(v); err == nil {
							body, masked = b, append(masked, ms...)
						}
					}
				}
			}
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		r.ContentLength = int64(len(body))
	}
	switch p {
	case "/api/remote":
		var req struct {
			Cmd  string `json:"cmd"`
			Path string `json:"path"`
		}
		if json.Unmarshal(body, &req) != nil || (req.Cmd != "open" && req.Cmd != "reveal") || req.Path == "" {
			writeErr(w, http.StatusBadRequest, "Give cmd (open or reveal) and path")
			return
		}
		if !vis(req.Path) {
			MCPDeny(w, req.Path)
			return
		}
		if !a.mcpGuards().allowRemote() {
			w.Header().Set("Retry-After", "60")
			writeErr(w, http.StatusTooManyRequests, "Too many requests to show items in Strom; try again in a minute")
			return
		}
	case "/api/info":
		if a.mcpInfo(w, r, scope) {
			return
		}
	}
	rec := &mcpRecorder{h: http.Header{}, status: http.StatusOK}
	a.mux.ServeHTTP(rec, r)
	for k, v := range rec.h {
		w.Header()[k] = v
	}
	out := rec.buf.Bytes()
	// Entity ids: the engine id of a renamed entity spells its earlier name;
	// agents know it by an id made from the current name (mind.AgentIDs),
	// in every answer of the Mind routes, errors included.
	var ids mind.AgentIDs
	if mindRoute {
		if m := a.existingMind(); m != nil {
			ids = m.AgentIDs() // again: a rename may have happened meanwhile
		}
	}
	rewrite := !ids.Empty() || len(masked) > 0
	if strings.HasPrefix(rec.h.Get("Content-Type"), "application/json") && (rec.status == http.StatusOK || rewrite) {
		var v any
		if err := json.Unmarshal(out, &v); err == nil {
			changed := false
			if rec.status == http.StatusOK {
				changed = true
				if m, ok := v.(map[string]any); ok {
					if p, ok := m["path"].(string); ok && looksAbsPath(p) && !vis(p) {
						MCPDeny(w, p)
						return
					}
					mcpScrub(p, m)
				}
				v, _ = mcpFilterValue(v, "", vis)
				if m, ok := v.(map[string]any); ok && reqLimit > 0 {
					if es, ok := m["entries"].([]any); ok && len(es) > reqLimit {
						m["entries"], m["truncated"] = es[:reqLimit], true
					}
				}
			}
			if rewrite {
				var c bool
				v, c = mcpRewriteStrings(v, func(s string) string {
					s = ids.Out(s)
					for _, id := range masked {
						s = strings.ReplaceAll(s, mind.MaskedID(id), id)
					}
					return s
				})
				changed = changed || c
			}
			var b bytes.Buffer
			enc := json.NewEncoder(&b)
			enc.SetEscapeHTML(false)
			if changed && enc.Encode(v) == nil {
				out = b.Bytes()
			}
		}
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(out)))
	w.WriteHeader(rec.status)
	w.Write(out)
}

// mcpScrub removes from an answer what counts hidden content: the
// "skipped" tallies of the chat routes and the explanations that quote them.
func mcpScrub(p string, m map[string]any) {
	switch p {
	case "/api/mind/passages":
		delete(m, "skipped")
		delete(m, "terms")
	case "/api/mind/chat":
		for _, k := range []string{"skipped", "terms", "note", "explain", "actions", "indexed", "targets", "fallback", "conversationId", "title"} {
			delete(m, k)
		}
		if src, _ := m["sources"].([]any); len(src) == 0 {
			m["answer"] = "I couldn't find this in the files shared with agents."
		}
	}
}

// mcpInfo answers /api/info for a folder with the number of entries an
// agent can see (and no size): the totals of the normal answer would count
// hidden and invisible content. It returns false for everything else.
func (a *API) mcpInfo(w http.ResponseWriter, r *http.Request, scope *mcpScope) bool {
	p, err := a.queryPath(r)
	if err != nil {
		return false
	}
	fi, err := os.Stat(p)
	if err != nil || !fi.IsDir() {
		return false
	}
	des, err := os.ReadDir(p)
	if err != nil {
		fail(w, err)
		return true
	}
	var items int64
	for _, de := range des {
		if strings.HasPrefix(de.Name(), ".") {
			continue
		}
		if scope.visible(filepath.Join(p, de.Name())) {
			items++
		}
	}
	e := makeEntry(filepath.Dir(p), filepath.Base(p))
	e.Path = p
	writeJSON(w, http.StatusOK, infoResp{Entry: e, Items: items})
	return true
}

// mcpFirstHidden returns the first invisible path in a request value.
func mcpFirstHidden(v any, key string, vis func(string) bool) string {
	switch x := v.(type) {
	case string:
		if (mcpPathKeys[key] || mcpPathListKeys[key]) && looksAbsPath(x) && !vis(x) {
			return x
		}
	case []any:
		for _, e := range x {
			if bad := mcpFirstHidden(e, key, vis); bad != "" {
				return bad
			}
		}
	case map[string]any:
		for k, e := range x {
			if bad := mcpFirstHidden(e, k, vis); bad != "" {
				return bad
			}
		}
	}
	return ""
}

// mcpFilterValue removes invisible paths from a response value: objects
// whose "path" is invisible are dropped (keep=false), other path fields are
// set to null, invisible path strings in arrays are dropped.
func mcpFilterValue(v any, key string, vis func(string) bool) (any, bool) {
	switch x := v.(type) {
	case string:
		if (mcpPathKeys[key] || mcpPathListKeys[key] || key == "[]") && looksAbsPath(x) && !vis(x) {
			return nil, false // dropped from arrays, null as an object field
		}
		return x, true
	case []any:
		out := make([]any, 0, len(x))
		for _, e := range x {
			k := "[]"
			if _, isStr := e.(string); !isStr {
				k = key
			}
			if f, keep := mcpFilterValue(e, k, vis); keep {
				out = append(out, f)
			}
		}
		return out, true
	case map[string]any:
		if p, ok := x["path"].(string); ok && looksAbsPath(p) && !vis(p) {
			return nil, false
		}
		for k, e := range x {
			f, keep := mcpFilterValue(e, k, vis)
			if !keep {
				f = nil
			}
			x[k] = f
		}
		return x, true
	}
	return v, true
}

// mcpRewriteStrings applies f to every string of a JSON value, object keys
// included; changed reports whether any string changed.
func mcpRewriteStrings(v any, f func(string) string) (out any, changed bool) {
	switch x := v.(type) {
	case string:
		y := f(x)
		return y, y != x
	case []any:
		for i, e := range x {
			var c bool
			x[i], c = mcpRewriteStrings(e, f)
			changed = changed || c
		}
		return x, changed
	case map[string]any:
		y := make(map[string]any, len(x))
		for k, e := range x {
			nk := f(k)
			ne, c := mcpRewriteStrings(e, f)
			y[nk] = ne
			changed = changed || c || nk != k
		}
		return y, changed
	}
	return v, false
}

// mcpRewriteValues applies f to every string value of a JSON value (not to
// object keys); changed reports whether any string changed.
func mcpRewriteValues(v any, f func(string) string) (out any, changed bool) {
	switch x := v.(type) {
	case string:
		y := f(x)
		return y, y != x
	case []any:
		for i, e := range x {
			var c bool
			x[i], c = mcpRewriteValues(e, f)
			changed = changed || c
		}
		return x, changed
	case map[string]any:
		for k, e := range x {
			var c bool
			x[k], c = mcpRewriteValues(e, f)
			changed = changed || c
		}
		return x, changed
	}
	return v, false
}

// mcpRecorder buffers a handler's response.
type mcpRecorder struct {
	h      http.Header
	buf    bytes.Buffer
	status int
	wrote  bool
}

func (r *mcpRecorder) Header() http.Header { return r.h }
func (r *mcpRecorder) WriteHeader(code int) {
	if !r.wrote {
		r.status, r.wrote = code, true
	}
}
func (r *mcpRecorder) Write(b []byte) (int, error) {
	r.wrote = true
	return r.buf.Write(b)
}

// ---------------------------------------------------------------- /api/mcp/recent

// mcpRecentSkip are folder names never walked for recent changes.
var mcpRecentSkip = map[string]bool{"node_modules": true, "build": true, "dist": true, "DerivedData": true, "__pycache__": true}

// GET /api/mcp/recent?since=<RFC3339|unix seconds|duration like 24h, 7d>&path=&limit=
// → {since, folder?, entries:[Entry newest first], truncated}. Walks the visible
// roots (or path) for files modified at or after since (3 s budget).
func (a *API) mcpRecentHandler(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	since, err := ParseSince(q.Get("since"), time.Now())
	if err != nil {
		fail(w, badRequest("%v", err))
		return
	}
	limit := 100
	if s := q.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n <= 0 {
			fail(w, badRequest("Invalid limit"))
			return
		}
		limit = min(n, 1000)
	}
	pol := a.MCPPolicy()
	scope := newMCPScope(pol)
	mcp := IsMCPRequest(r)
	var starts []string
	if q.Get("path") != "" {
		p, err := a.queryPath(r)
		if err != nil {
			fail(w, err)
			return
		}
		if err := requireDir(p); err != nil {
			fail(w, err)
			return
		}
		starts = []string{p}
	} else if mcp {
		starts = scope.shareRoots() // never walk into folders agents cannot see
	} else {
		for _, rt := range pol.Roots {
			if filepath.IsAbs(rt) {
				starts = append(starts, filepath.Clean(rt))
			}
		}
	}
	deadline := time.Now().Add(3 * time.Second)
	sinceNs := since.UnixNano()
	var found []Entry
	truncated := false
	seen := map[string]bool{}
	for _, start := range starts {
		queue := []string{start}
		for len(queue) > 0 && !truncated {
			dir := queue[0]
			queue = queue[1:]
			if seen[dir] {
				continue
			}
			seen[dir] = true
			if time.Now().After(deadline) || r.Context().Err() != nil {
				truncated = true
				break
			}
			des, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, de := range des {
				name := de.Name()
				if strings.HasPrefix(name, ".") {
					continue
				}
				p := filepath.Join(dir, name)
				if de.IsDir() {
					if !mcpRecentSkip[name] && !isPackageName(name) && (!mcp || scope.visible(p)) {
						queue = append(queue, p)
					}
					continue
				}
				if de.Type()&os.ModeSymlink != 0 {
					continue
				}
				fi, err := de.Info()
				if err != nil || fi.ModTime().UnixNano() < sinceNs {
					continue
				}
				if mcp && !scope.visible(p) {
					continue
				}
				found = append(found, makeEntry(dir, name))
				if len(found) >= 20000 {
					truncated = true
					break
				}
			}
		}
	}
	sort.Slice(found, func(i, j int) bool {
		if found[i].Mtime != found[j].Mtime {
			return found[i].Mtime > found[j].Mtime
		}
		return found[i].Path < found[j].Path
	})
	if len(found) > limit {
		found, truncated = found[:limit], true
	}
	if found == nil {
		found = []Entry{}
	}
	resp := map[string]any{"since": since.UTC().Format(time.RFC3339), "entries": found, "truncated": truncated}
	if q.Get("path") != "" {
		resp["folder"] = starts[0]
	}
	writeJSON(w, http.StatusOK, resp)
}

// ParseSince parses "since" for recent changes: RFC3339 time, a date
// (YYYY-MM-DD), unix seconds, or a duration back from now ("90m", "24h",
// "7d", "2w"). Empty = 24 hours.
func ParseSince(s string, now time.Time) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return now.Add(-24 * time.Hour), nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	if t, err := time.ParseInLocation("2006-01-02", s, time.Local); err == nil {
		return t, nil
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 {
		return time.Unix(n, 0), nil
	}
	mult := time.Duration(0)
	switch {
	case strings.HasSuffix(s, "d"):
		mult = 24 * time.Hour
	case strings.HasSuffix(s, "w"):
		mult = 7 * 24 * time.Hour
	}
	if mult > 0 {
		if n, err := strconv.ParseFloat(strings.TrimSpace(s[:len(s)-1]), 64); err == nil && n > 0 && n <= 3650 {
			return now.Add(-time.Duration(n * float64(mult))), nil
		}
	} else if d, err := time.ParseDuration(s); err == nil && d > 0 {
		return now.Add(-d), nil
	}
	return time.Time{}, errInvalidSince
}

var errInvalidSince = badRequest("Invalid since: use an RFC 3339 time, a date (YYYY-MM-DD), unix seconds or a duration like 24h or 7d")
