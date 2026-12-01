package fsapi

// POST /api/connect {"url":"smb://server/share"} → {"ok":true}
// (DESIGN §15.3 "Connect to Server…").
//
// The scheme must be one of smb, afp, nfs, ftp, http, https (WebDAV), vnc
// and a host is required. darwin: `open <url>` — Finder/NetAuth mounts the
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

var connectSchemes = map[string]bool{
	"smb": true, "afp": true, "nfs": true, "ftp": true,
	"http": true, "https": true, "vnc": true,
}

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
		return "", badRequest("Unsupported protocol “%s” (use smb, afp, nfs, ftp, http, https or vnc)", u.Scheme)
	}
	if u.Host == "" || u.Hostname() == "" || u.Opaque != "" {
		return "", badRequest("Server address needs a server name: %s", s)
	}
	return scheme + s[len(u.Scheme):], nil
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
	noop, err := a.runSys(r.Context(), "Connect", connectTimeout, "open", u)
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
