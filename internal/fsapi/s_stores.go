package fsapi

// WP S (PLAN AD-2, AD-3): the versioned stores of this package, the store
// banner (GET /api/stores, POST /api/stores/reset) and the engine handover
// (POST /api/handover).

import (
	"net/http"
	"strom/internal/safego"
	"sync"
	"time"

	"strom/internal/store"
)

// Specs of the stores fsapi owns. Version 1 is the first versioned format;
// files written before it have no version field (version 0) and load
// unchanged.
var (
	pinsSpec         = store.Spec{Name: "Pinned items", Version: 1, Indent: true}
	rulesSpec        = store.Spec{Name: "Rules", Version: 1, Indent: true}
	settingsFileSpec = store.Spec{Name: "Settings", Version: 1, Indent: true}
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		get("/api/stores", a.storesHandler)
		post("/api/stores/reset", a.storesResetHandler)
		post("/api/handover", a.handoverHandler)
		// a store problem found later (a store read on first use): open
		// windows show the banner at once
		store.SetOnIssue(func() {
			if !a.closing.Load() {
				a.eventHub().Broadcast(map[string]any{"type": "stores"})
			}
		})
	})
}

// storesHandler lists the store problems for the banner: a file written by
// a newer Strom (read-only), a damaged file restored from its previous copy
// or reset, and privacy settings that could not be read (Strom Mind paused,
// agents see nothing). Agents get no details.
func (a *API) storesHandler(w http.ResponseWriter, r *http.Request) {
	if IsMCPRequest(r) {
		writeErr(w, http.StatusForbidden, "Not available to agents")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"issues": store.Issues()})
}

// storesResetHandler starts a store over after the owner chose so in the
// banner. Only the privacy settings need it (every other damaged store
// already runs on its defaults or its previous copy): {"file":
// "mind/privacy.json"} writes empty privacy settings, so every folder is at
// the default level again, and resumes Strom Mind.
func (a *API) storesResetHandler(w http.ResponseWriter, r *http.Request) {
	if IsMCPRequest(r) {
		writeErr(w, http.StatusForbidden, "Not available to agents")
		return
	}
	var req struct {
		File string `json:"file"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	if req.File != "mind/privacy.json" {
		writeErr(w, http.StatusBadRequest, "Only the privacy settings can be started over")
		return
	}
	pv := a.aiService().Privacy
	if err := pv.ResetFailClosed(); err != nil {
		fail(w, err)
		return
	}
	appLog("privacy settings started over by the owner; Strom Mind resumes")
	if m := a.Mind(); m != nil {
		m.Start()
	}
	writeJSON(w, http.StatusOK, map[string]any{"issues": store.Issues()})
}

type handoverState struct {
	mu sync.Mutex
	f  func()
}

// SetHandoverHandler makes this engine give up the data folder on POST
// /api/handover (PLAN AD-2): only a headless engine (started for an agent)
// sets it. f saves, removes instance.json, releases the lock and exits.
func (a *API) SetHandoverHandler(f func()) {
	a.State("handover", func() any { return &handoverState{} }).(*handoverState).set(f)
}

func (h *handoverState) set(f func()) {
	h.mu.Lock()
	h.f = f
	h.mu.Unlock()
}

// handoverHandler: the Strom app starts while a headless engine owns the
// data folder. The headless engine answers, then saves and exits; the app's
// engine takes the lock. An engine with a window refuses (409, code
// "not_headless").
func (a *API) handoverHandler(w http.ResponseWriter, r *http.Request) {
	if IsMCPRequest(r) {
		writeErrCode(w, http.StatusForbidden, CodeScope, "Not available to agents")
		return
	}
	h := a.State("handover", func() any { return &handoverState{} }).(*handoverState)
	h.mu.Lock()
	f := h.f
	h.f = nil // once
	h.mu.Unlock()
	if f == nil {
		writeErrCode(w, http.StatusConflict, CodeNotHeadless, "This Strom engine has a window and keeps its data folder")
		return
	}
	appLog("handover requested: saving and leaving the data folder to the Strom app")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	if fl, ok := w.(http.Flusher); ok {
		fl.Flush()
	}
	safego.Detached("handover", func() {
		time.Sleep(50 * time.Millisecond) // let the response reach the client
		f()
	})
}
