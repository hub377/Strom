package fsapi

// Credentials (docs/PLAN.md AD-1, DESIGN §12.3).
//
// Three secrets, chosen by job, all random per engine start and kept in memory:
//
//   - uiToken (the page). GET / embeds it only when the request carries a valid
//     launch key (?k=…). The launch key reaches the window privately: on the
//     engine's stdout (a pipe to the Swift shell, the MCP server or a test, or
//     the terminal the user started Strom from), or, for the browser windows the
//     engine opens itself, as a single-use key that dies after its first page
//     load or two minutes. A page fetched without a key carries no token.
//   - clientToken (CLI and MCP). The only credential in instance.json. It reaches
//     /api/ping, /api/remote, /api/handover and the agent routes (mcpRoutes);
//     on an agent route the agent filter is forced by the credential, whatever
//     the X-Strom-Client header says. Everything else: 403 {"code":"scope"}.
//   - shellToken (the Swift shell). Sent by the shell as the first line of the
//     engine's stdin ({"v":1,"shellToken":"…","launchKey":"…"}). It reaches
//     everything, and it alone reaches the native-bridge routes (shellRoute).
//     A shell that sends no handshake (the shell of Strom 1.2.0 and older) gets
//     the native-bridge routes with the uiToken it reads from the page, and
//     only when the engine runs with --shell: a compatibility path that closes
//     itself the moment a handshake arrives.
//
// The "t" query parameter is accepted for /api/raw, /api/thumb and /api/events
// (img/video/iframe src and EventSource cannot set headers), for the uiToken
// and the shellToken only.

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

// Credential is the kind of secret a request authenticated with.
type Credential int

const (
	// CredNone: no valid secret.
	CredNone Credential = iota
	// CredUI: the page's uiToken.
	CredUI
	// CredClient: the clientToken of instance.json (CLI, MCP).
	CredClient
	// CredShell: the Swift shell's shellToken.
	CredShell
)

func (c Credential) String() string {
	switch c {
	case CredUI:
		return "ui"
	case CredClient:
		return "client"
	case CredShell:
		return "shell"
	}
	return "none"
}

// Route classes: who may call a route (see RouteClass).
const (
	// RouteUI: the window (uiToken) and the shell; never the clientToken.
	RouteUI = "ui"
	// RouteClient: every credential (the CLI's routes).
	RouteClient = "client"
	// RouteAgent: the agent routes; the clientToken reaches them only through
	// the agent filter.
	RouteAgent = "agent"
	// RouteShell: the native bridge; the shellToken only.
	RouteShell = "shell"
)

// clientRoutes are what the CLI needs: is Strom running, open or reveal a
// path in its window, and hand a headless engine's data folder over to the app
// (AD-2). Served without the agent filter unless the request asks for it.
var clientRoutes = map[string]bool{"/api/ping": true, "/api/remote": true, "/api/handover": true}

// shellRoutes are the native bridge: the shell answers model and text
// extraction jobs for the engine, so whoever holds them can feed Strom Mind.
var shellRoutes = []string{"/api/mind/apple", "/api/mind/native", "/api/native"}

// RouteClass returns the class of an /api path. A path nobody classified is
// RouteUI: closed to the clientToken by default.
func RouteClass(path string) string {
	for _, p := range shellRoutes {
		if path == p || strings.HasPrefix(path, p+"/") {
			return RouteShell
		}
	}
	if clientRoutes[path] {
		return RouteClient
	}
	if _, ok := mcpRouteFor(path); ok {
		return RouteAgent
	}
	return RouteUI
}

// launchKeyTTL is how long a single-use launch key (browser windows the engine
// opens itself, whose URL is visible in the process list) stays valid.
const launchKeyTTL = 2 * time.Minute

// Credentials holds the secrets of one engine run.
type Credentials struct {
	// UI is the page's token; Client the token written to instance.json.
	UI, Client string
	// ShellMode: the engine runs as the server of the Swift shell (--shell).
	ShellMode bool

	mu      sync.Mutex
	primary string               // the reusable launch key printed on stdout
	keys    map[string]bool      // further reusable launch keys (handshake)
	once    map[string]time.Time // single-use launch keys and their expiry
	shell   string               // set by the stdin handshake
	acked   bool                 // a handshake was accepted
	caps    map[string]bool      // native services the shell announced (AD-7)
}

// NewSecret returns 32 random bytes as 64 hex digits (the log redacts this form).
func NewSecret() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("strom: no randomness: " + err.Error())
	}
	return hex.EncodeToString(b)
}

// NewCredentials creates the secrets of an engine run and its reusable launch key.
func NewCredentials(shellMode bool) *Credentials {
	return &Credentials{UI: NewSecret(), Client: NewSecret(), ShellMode: shellMode, primary: NewSecret()}
}

// LaunchKey returns the reusable launch key (the one printed on stdout).
func (c *Credentials) LaunchKey() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.primary == "" {
		c.primary = NewSecret()
	}
	return c.primary
}

// MintLaunchKey returns a new single-use launch key (valid for one page load
// within launchKeyTTL), for a URL handed to a browser on its command line.
func (c *Credentials) MintLaunchKey() string {
	k := NewSecret()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.once == nil {
		c.once = map[string]time.Time{}
	}
	now := time.Now()
	for o, exp := range c.once {
		if now.After(exp) {
			delete(c.once, o)
		}
	}
	c.once[k] = now.Add(launchKeyTTL)
	return k
}

// CheckLaunchKey reports whether k is a valid launch key. With consume a
// single-use key is spent.
func (c *Credentials) CheckLaunchKey(k string, consume bool) bool {
	if c == nil || len(k) < 32 || len(k) > 256 {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	ok := c.primary != "" && subtle.ConstantTimeCompare([]byte(c.primary), []byte(k)) == 1
	for key := range c.keys {
		if subtle.ConstantTimeCompare([]byte(key), []byte(k)) == 1 {
			ok = true
		}
	}
	if ok {
		return true
	}
	now := time.Now()
	for key, exp := range c.once {
		if subtle.ConstantTimeCompare([]byte(key), []byte(k)) == 1 {
			if now.After(exp) {
				delete(c.once, key)
				return false
			}
			if consume {
				delete(c.once, key)
			}
			return true
		}
	}
	return false
}

// Handshake is the first stdin line a Swift shell sends (AD-1). Caps are the
// native services it offers (AD-7: "power", …); an older shell sends none.
type Handshake struct {
	V          int      `json:"v"`
	ShellToken string   `json:"shellToken"`
	LaunchKey  string   `json:"launchKey"`
	Caps       []string `json:"caps,omitempty"`
}

// validCap: a service name, [a-z][a-z0-9-]{0,31}.
func validCap(s string) bool {
	if s == "" || len(s) > 32 || s[0] < 'a' || s[0] > 'z' {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}

// ErrHandshake: the line is not a valid handshake.
var ErrHandshake = errors.New("not a valid shell handshake")

// validSecret: 32–256 characters of [A-Za-z0-9_-] (hex, base64url).
func validSecret(s string) bool {
	if len(s) < 32 || len(s) > 256 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

// ApplyHandshake accepts a shell handshake line once (only with ShellMode).
// From then on the native bridge needs the shellToken, and the shell's
// launch key opens the page too.
func (c *Credentials) ApplyHandshake(line []byte) error {
	var h Handshake
	if !c.ShellMode || json.Unmarshal(line, &h) != nil || h.V != 1 || !validSecret(h.ShellToken) ||
		(h.LaunchKey != "" && !validSecret(h.LaunchKey)) || h.ShellToken == c.UI || h.ShellToken == c.Client {
		return ErrHandshake
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.acked {
		return ErrHandshake
	}
	c.acked = true
	c.shell = h.ShellToken
	c.caps = map[string]bool{}
	for _, name := range h.Caps {
		if validCap(name) && len(c.caps) < 16 { // a name it cannot be is ignored, never the handshake
			c.caps[name] = true
		}
	}
	if h.LaunchKey != "" {
		if c.keys == nil {
			c.keys = map[string]bool{}
		}
		c.keys[h.LaunchKey] = true
	}
	return nil
}

// ShellCaps returns the native services the shell announced, sorted.
func (c *Credentials) ShellCaps() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]string, 0, len(c.caps))
	for name := range c.caps {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// HasShellToken reports whether a shell handshake was accepted.
func (c *Credentials) HasShellToken() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.shell != ""
}

// identify returns the credential tok belongs to.
func (c *Credentials) identify(tok string, ui, client, shell bool) Credential {
	if c == nil || tok == "" {
		return CredNone
	}
	b := []byte(tok)
	eq := func(s string) bool { return s != "" && subtle.ConstantTimeCompare([]byte(s), b) == 1 }
	c.mu.Lock()
	sh := c.shell
	c.mu.Unlock()
	switch {
	case ui && eq(c.UI):
		return CredUI
	case shell && eq(sh):
		return CredShell
	case client && eq(c.Client):
		return CredClient
	}
	return CredNone
}

// Allows reports whether cred may call a route of class.
func (c *Credentials) Allows(cred Credential, class string) bool {
	switch cred {
	case CredShell:
		return true
	case CredUI:
		if class == RouteShell {
			// compatibility with a shell that sends no handshake (see file comment)
			return c != nil && c.ShellMode && !c.HasShellToken()
		}
		return true
	case CredClient:
		return class == RouteClient || class == RouteAgent
	}
	return false
}

type credKey struct{}

type credInfo struct {
	cred  Credential
	creds *Credentials
}

// CredentialOf returns the credential Guard found on r, and false when r did
// not pass through Guard (tests that call the API directly).
func CredentialOf(r *http.Request) (Credential, bool) {
	ci, ok := r.Context().Value(credKey{}).(credInfo)
	return ci.cred, ok
}

func credentialsOf(r *http.Request) *Credentials {
	ci, _ := r.Context().Value(credKey{}).(credInfo)
	return ci.creds
}

// writeScope answers a request whose credential may not call the route.
func writeScope(w http.ResponseWriter, class string) {
	msg := "This credential may not call this endpoint"
	if class == RouteShell {
		msg = "Only the Strom app may call this endpoint"
	}
	writeErrCode(w, http.StatusForbidden, CodeScope, msg)
}

// authorize applies the route × credential table to an /api request that
// passed Guard. It returns false after answering 403. A clientToken request
// on an agent route is marked as an agent request, so the agent filter runs.
func authorize(w http.ResponseWriter, r *http.Request) bool {
	cred, guarded := CredentialOf(r)
	if !guarded {
		return true // not behind Guard: only tests build the API this way
	}
	class := RouteClass(r.URL.Path)
	if !credentialsOf(r).Allows(cred, class) {
		writeScope(w, class)
		return false
	}
	return true
}

// forceAgent marks a clientToken request on an agent route as an agent
// request: the credential, not the X-Strom-Client header, is the boundary.
func forceAgent(r *http.Request) {
	if cred, ok := CredentialOf(r); ok && cred == CredClient && RouteClass(r.URL.Path) == RouteAgent {
		r.Header.Set(MCPClientHeader, MCPClientValue)
	}
}

func withCredential(r *http.Request, creds *Credentials, cred Credential) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), credKey{}, credInfo{cred: cred, creds: creds}))
}
