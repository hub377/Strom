package fsapi

// Strom Mind's AI layer routes (DESIGN §19.14). The logic lives in
// internal/ai; this file only adapts it to HTTP. None of these routes is
// available to MCP clients (they configure models, keys and privacy).
//
//   GET/POST /api/mind/settings           AI settings (+ keys, write-only)
//   GET      /api/mind/models             provider health, tier, recommended/missing models
//   GET/POST /api/mind/pull               model downloads (Ollama /api/pull) with progress
//   GET      /api/mind/pull/{id}          one download
//   POST     /api/mind/pull/{id}/cancel
//   GET/POST /api/mind/garden             Gardener runs (POST = run now)
//   GET      /api/mind/log                transparency log
//   GET/POST /api/mind/privacy            per-folder privacy levels
//   GET/POST /api/mind/apple              Apple on-device bridge registration
//   GET      /api/mind/apple/next         long poll for the native shell
//   POST     /api/mind/apple/result
//   POST     /api/mind/ollama/start       start an installed Ollama (1.0.1)
//   POST     /api/mind/ollama/stop        stop Ollama ({"confirm":true} for one Strom didn't start)

import (
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"strom/internal/ai"
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		a.aiService() // create it now so Mind's init hook shares this instance
		a.mux.HandleFunc("/api/mind/settings", a.aiOnly(a.aiSettings))
		get("/api/mind/models", a.aiOnly(a.aiModels))
		a.mux.HandleFunc("/api/mind/pull", a.aiOnly(a.aiPulls))
		a.mux.HandleFunc("/api/mind/pull/", a.aiOnly(a.aiPull))
		a.mux.HandleFunc("/api/mind/garden", a.aiOnly(a.aiGarden))
		get("/api/mind/log", a.aiOnly(a.aiLog))
		a.mux.HandleFunc("/api/mind/privacy", a.aiOnly(a.aiPrivacy))
		a.mux.HandleFunc("/api/mind/apple", a.aiOnly(a.aiApple))
		get("/api/mind/apple/next", a.aiOnly(a.aiAppleNext))
		post("/api/mind/apple/result", a.aiOnly(a.aiAppleResult))
		post("/api/mind/ollama/start", a.aiOnly(a.aiOllamaStart))
		post("/api/mind/ollama/stop", a.aiOnly(a.aiOllamaStop))
	})
	RegisterCloseHook(func(a *API) {
		if _, ok := a.lookupState("ai"); ok {
			ai.Forget(a.aiDir())
		}
	})
}

func (a *API) aiDir() string { return filepath.Join(a.opts.ConfigDir, "mind") }

// aiService returns the AI service of this API (shared with Mind via
// ai.ForDir).
func (a *API) aiService() *ai.Service {
	return a.State("ai", func() any {
		opts := ai.Options{Dir: a.aiDir()}
		if a.actTestMode() {
			// --test / tests: never touch the Keychain.
			opts.Keys = ai.NewFileKeys(filepath.Join(a.aiDir(), "keys.json"))
		}
		s := ai.New(opts)
		ai.Install(a.aiDir(), s)
		s.SetEventSink(func(v any) { a.eventHub().Broadcast(v) })
		return s
	}).(*ai.Service)
}

// aiOnly rejects MCP clients (agents may not configure models or read the
// transparency log).
func (a *API) aiOnly(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if IsMCPRequest(r) {
			writeErrCode(w, http.StatusForbidden, CodeScope, "Not available to agents")
			return
		}
		h(w, r)
	}
}

func allow(w http.ResponseWriter, r *http.Request, methods ...string) bool {
	for _, m := range methods {
		if r.Method == m {
			return true
		}
	}
	w.Header().Set("Allow", strings.Join(methods, ", "))
	writeErr(w, http.StatusMethodNotAllowed, "Method not allowed")
	return false
}

// ---------------------------------------------------------------- settings

func (a *API) aiSettingsView() map[string]any {
	s := a.aiService()
	def := ai.DefaultSettings()
	return map[string]any{
		"settings":  s.PublicSettings(),
		"defaults":  def,
		"keysStore": s.KeysKind(),
		"tier":      s.Tier(),
		// saved Claude model names that Anthropic retired or deprecated:
		// shown as warnings, never used silently (1.2.0, ai/g_models.go)
		"modelWarnings": ai.ModelWarnings(s.Settings()),
	}
}

func (a *API) aiSettings(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, http.MethodGet, http.MethodPost) {
		return
	}
	s := a.aiService()
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, a.aiSettingsView())
		return
	}
	var req struct {
		Settings json.RawMessage   `json:"settings"`
		Keys     map[string]string `json:"keys"`
		Reset    bool              `json:"reset"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	if req.Reset {
		if err := s.ResetSettings(); err != nil {
			fail(w, err)
			return
		}
	}
	if len(req.Settings) > 0 && string(req.Settings) != "null" {
		if _, err := s.UpdateSettings(req.Settings); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	for p, k := range req.Keys {
		if err := s.SetKey(p, strings.TrimSpace(k)); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	s.InvalidateHealth()
	writeJSON(w, http.StatusOK, a.aiSettingsView())
}

// ---------------------------------------------------------------- models

func (a *API) aiModels(w http.ResponseWriter, r *http.Request) {
	var list []string
	if l := r.URL.Query().Get("list"); l != "" {
		list = strings.Split(l, ",")
	}
	writeJSON(w, http.StatusOK, a.aiService().Overview(r.Context(), list, queryBool(r, "fresh")))
}

// AIStatus is the provider part of GET /api/mind/status (merged by Mind
// under "ai" through SetStatusExtra; exported for other modules).
func (a *API) AIStatus(r *http.Request) ai.Overview {
	return a.aiService().Overview(r.Context(), nil, false)
}

// ---------------------------------------------------------------- pulls

func (a *API) aiPulls(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, http.MethodGet, http.MethodPost) {
		return
	}
	s := a.aiService()
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]any{"pulls": s.Pulls.List()})
		return
	}
	var req struct {
		Model string `json:"model"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	v, err := s.Pulls.Start(req.Model)
	if errors.Is(err, ai.ErrPullRunning) {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"id": v.ID, "pull": v})
}

func (a *API) aiPull(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/mind/pull/")
	id, action, _ := strings.Cut(rest, "/")
	s := a.aiService()
	switch {
	case action == "" && r.Method == http.MethodGet:
		if v, ok := s.Pulls.Get(id); ok {
			writeJSON(w, http.StatusOK, v)
			return
		}
	case action == "cancel":
		if !allow(w, r, http.MethodPost) {
			return
		}
		if v, ok := s.Pulls.Cancel(id); ok {
			writeJSON(w, http.StatusOK, v)
			return
		}
	case action == "":
		allow(w, r, http.MethodGet)
		return
	}
	writeErr(w, http.StatusNotFound, "Unknown download")
}

// ---------------------------------------------------------------- gardener

func (a *API) aiGarden(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, http.MethodGet, http.MethodPost) {
		return
	}
	s := a.aiService()
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, s.Garden.Summary())
		return
	}
	a.Mind() // make sure Mind (the gardener's source) exists
	run, err := s.Garden.Start()
	if errors.Is(err, ai.ErrGardenRunning) {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"id": run.ID, "run": run})
}

// ---------------------------------------------------------------- log

func (a *API) aiLog(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := ai.LogFilter{Task: q.Get("task"), Provider: q.Get("provider")}
	if n, err := strconv.Atoi(q.Get("limit")); err == nil {
		f.Limit = n
	}
	if p := q.Get("path"); p != "" {
		cp, err := a.cleanPath(p)
		if err != nil {
			fail(w, err)
			return
		}
		f.Path = cp
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"entries": a.aiService().Log.Read(f),
		"file":    filepath.Join(a.aiDir(), "ai-log.jsonl"),
	})
}

// ---------------------------------------------------------------- privacy

func (a *API) aiPrivacy(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, http.MethodGet, http.MethodPost) {
		return
	}
	pv := a.aiService().Privacy
	if r.Method == http.MethodGet {
		if r.URL.Query().Get("path") == "" {
			writeJSON(w, http.StatusOK, map[string]any{"default": ai.DefaultLevel, "folders": pv.List()})
			return
		}
		p, err := a.queryPath(r)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, pv.Effective(p))
		return
	}
	var req struct {
		Path  string `json:"path"`
		Level string `json:"level"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	p, err := a.cleanPath(req.Path)
	if err != nil {
		fail(w, err)
		return
	}
	if req.Level == "" {
		writeErr(w, http.StatusBadRequest, "level must be off, local, cloud or inherit")
		return
	}
	if err := pv.Set(p, req.Level); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if pv.Level(p) == ai.LevelOff {
		// AD-5: what the tree learned about files that are Off now goes
		// at once too, like everything Strom Mind derived from them. Asking
		// the level of each learned path can hang on a share that does not
		// answer: the answer waits at most treeDropWait (the level is saved
		// already), the rest goes on in the background.
		runBounded(r.Context(), treeDropWait, func() (struct{}, error) {
			a.treeDrop(a.treeOff(), "a folder set to Off")
			a.purgeStromTags(a.treeOff()) // Tidy's tag names written in it
			return struct{}{}, nil
		})
	}
	a.eventHub().Broadcast(map[string]any{"type": "mind", "what": "privacy", "path": p})
	writeJSON(w, http.StatusOK, pv.Effective(p))
}

// ---------------------------------------------------------------- Apple bridge

func (a *API) aiApple(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, http.MethodGet, http.MethodPost) {
		return
	}
	b := a.aiService().Apple
	if r.Method == http.MethodPost {
		var req struct {
			Available bool     `json:"available"`
			Models    []string `json:"models"`
			Embed     bool     `json:"embed"`
		}
		if err := decode(w, r, &req); err != nil {
			fail(w, err)
			return
		}
		if len(req.Models) > 20 {
			req.Models = req.Models[:20]
		}
		b.Register(req.Available, req.Models, req.Embed)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	ok, models, embed := b.Status()
	if models == nil {
		models = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"available": ok, "models": models, "embed": embed})
}

func (a *API) aiAppleNext(w http.ResponseWriter, r *http.Request) {
	wait := 25
	if n, err := strconv.Atoi(r.URL.Query().Get("wait")); err == nil && n >= 0 {
		wait = min(n, 30)
	}
	req := a.aiService().Apple.Next(r.Context(), time.Duration(wait)*time.Second)
	if req == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, req)
}

func (a *API) aiAppleResult(w http.ResponseWriter, r *http.Request) {
	var res ai.AppleResult
	if err := decodeLimit(w, r, &res, 16<<20); err != nil {
		fail(w, err)
		return
	}
	if err := a.aiService().Apple.Result(res); err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---------------------------------------------------------------- Ollama start/stop (1.0.1)

// aiOllamaStart: POST /api/mind/ollama/start → Overview (ollama.state is
// "starting" until Ollama answers; SSE {"type":"mind","what":"ollama"}
// reports the outcome). 409 {"error","ollama"} when Strom can't start it.
func (a *API) aiOllamaStart(w http.ResponseWriter, r *http.Request) {
	s := a.aiService()
	if err := s.StartOllama(); err != nil {
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "ollama": s.OllamaState()})
		return
	}
	writeJSON(w, http.StatusOK, s.Overview(r.Context(), nil, true))
}

// aiOllamaStop: POST /api/mind/ollama/stop {"confirm"?: bool} → Overview.
// 409 {"error","needsConfirm":true,"ollama"} for an Ollama this Strom
// didn't start unless confirm is set.
func (a *API) aiOllamaStop(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Confirm bool `json:"confirm"`
	}
	if r.ContentLength != 0 {
		if err := decode(w, r, &req); err != nil {
			fail(w, err)
			return
		}
	}
	s := a.aiService()
	if err := s.StopOllama(req.Confirm); err != nil {
		body := map[string]any{"error": err.Error(), "ollama": s.OllamaState()}
		code := http.StatusConflict
		if errors.Is(err, ai.ErrOllamaNeedsConfirm) {
			body["needsConfirm"] = true
		} else if !errors.Is(err, ai.ErrOllamaBusy) {
			code = http.StatusBadGateway
		}
		writeJSON(w, code, body)
		return
	}
	writeJSON(w, http.StatusOK, s.Overview(r.Context(), nil, true))
}
