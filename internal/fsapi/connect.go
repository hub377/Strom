package fsapi

// POST /api/connect {"url":"smb://server/share"} → {"ok":true}
// (DESIGN §15.3 "Connect to Server…").
//
// The scheme must be one of smb, afp, nfs (the file shares Finder mounts,
// the same list as the dialog) and a host is required. Anything else
// (http, ftp, vnc, file, app URL schemes) is refused here too, so no caller
// of the API can make `open` start a browser or another app. darwin: `open <url>` — Finder/NetAuth mounts the
// share and asks for credentials; the new volume appears via SSE "places".
// --test: validated, then a logged no-op {"ok":true,"noop":true}; other OS:
// 501. Recent servers are kept by the frontend in the settings key
// "recentServers" (an unknown key, stored as-is).

import (
	"net/http"
	"net/url"
	"strings"
	"unicode"

	"strom/internal/platform"
)

var connectSchemes = map[string]bool{"smb": true, "afp": true, "nfs": true}

const connectMaxURL = 2048

var connectTimeout = platform.ExecTimeout("connect")

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		post("/api/connect", a.connectHandler)
	})
}

// validateServerURL checks a "Connect to Server" address and returns it
// normalised (scheme lower-cased).
func validateServerURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", badRequest("Server address is missing")
	}
	if len(s) > connectMaxURL {
		return "", badRequest("Server address is too long")
	}
	for _, r := range s {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return "", badRequest("Server address must not contain spaces or control characters")
		}
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme == "" {
		return "", badRequest("Invalid server address: %s (use e.g. smb://server/share)", s)
	}
	scheme := strings.ToLower(u.Scheme)
	if !connectSchemes[scheme] {
		return "", badRequest("Unsupported protocol “%s” (use smb, afp or nfs)", u.Scheme)
	}
	if u.Host == "" || u.Hostname() == "" || u.Opaque != "" {
		return "", badRequest("Server address needs a server name: %s", s)
	}
	return scheme + s[len(u.Scheme):], nil
}

// appleScriptString quotes s as an AppleScript string literal.
func appleScriptString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

func (a *API) connectHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL string `json:"url"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	u, err := validateServerURL(req.URL)
	if err != nil {
		fail(w, err)
		return
	}
	name, args, stdin := "open", []string{u}, []byte(nil)
	if pu, err := url.Parse(u); err == nil && pu.User != nil {
		if _, has := pu.User.Password(); has {
			// A password in the address never goes into argv, where other
			// processes can read it (AD-9): osascript reads `open location`
			// (what `open` does with a URL) from stdin.
			name, args = "/usr/bin/osascript", []string{"-"}
			stdin = []byte("open location " + appleScriptString(u) + "\n")
		}
	}
	noop, err := a.runSysInput(r.Context(), "Connect", connectTimeout, stdin, name, args...)
	if err != nil {
		fail(w, err)
		return
	}
	resp := map[string]any{"ok": true}
	if noop {
		resp["noop"] = true
	}
	writeJSON(w, http.StatusOK, resp)
}
