package fsapi

// AD-7 native services (PLAN 1.3.0): what the Swift shell does with macOS's own
// APIs for the engine, behind capabilities. The shell announces its services in
// the stdin handshake ("caps", Credentials.ShellCaps); the engine uses a service
// while the shell is there and keeps its command-line way otherwise (headless,
// MCP, Linux). Every route under /api/native is the shell's alone (RouteShell:
// the shellToken only) and closed to agents.
//
//   POST /api/native/power {lowPower, thermal}   → {"ok":true}
//     Low Power Mode and ProcessInfo's thermal state ("nominal" | "fair" |
//     "serious" | "critical"), sent on every change and once a minute; the load
//     policy of Strom Mind's indexing follows it (ai/power_native.go).
//
// Planned on the same channel (docs/DESIGN.md §15.8): trash, eject and thumb as
// jobs the shell long-polls for, like the PDF bridge (native_api.go).

import (
	"net/http"

	"strom/internal/ai"
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		post("/api/native/power", a.nativePowerHandler)
	})
}

func (a *API) nativePowerHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		LowPower bool   `json:"lowPower"`
		Thermal  string `json:"thermal"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	if !ai.ShellPower.Set(req.LowPower, req.Thermal) {
		fail(w, badRequest("Unknown thermal state: %q", req.Thermal))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
