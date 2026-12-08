package fsapi

// "Chat with your files" routes (DESIGN §20.4, contracts in §20.8):
//
//   POST   /api/mind/chat               answer (JSON or text/event-stream)
//   POST   /api/mind/passages           retrieval only (MCP strom_passages)
//   GET    /api/mind/chats              conversation list          (user)
//   GET    /api/mind/chats/{id}         one conversation           (user)
//   DELETE /api/mind/chats/{id}         delete one                 (user)
//   DELETE /api/mind/chats, POST /api/mind/chats/clear  clear all  (user)
//   GET    /api/mind/index/status       passage index status       (user)
//   POST   /api/mind/index/rebuild      re-extract                 (user)
//   GET    /api/mind/passage            one passage (preview highlight)
//   GET    /api/mind/chat/suggestions   empty-chat suggestions     (user, 1.1.1)
//   POST   /api/mind/index/folder       "Index this folder"        (user, 1.1.1)
//   GET    /api/mind/chat/attachment    attachment chip info       (user, 1.1.1)

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"strom/internal/mind"
	"strom/internal/safego"
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		post("/api/mind/chat", a.mindChat)
		post("/api/mind/passages", a.mindPassages)
		a.mux.HandleFunc("/api/mind/chats", a.aiOnly(a.mindChats))
		a.mux.HandleFunc("/api/mind/chats/", a.aiOnly(a.mindChatOne))
		get("/api/mind/index/status", a.aiOnly(a.mindIndexStatus))
		post("/api/mind/index/rebuild", a.aiOnly(a.mindIndexRebuild))
		get("/api/mind/passage", a.mindPassage)
		get("/api/mind/chat/suggestions", a.aiOnly(a.mindChatSuggestions))
		post("/api/mind/index/folder", a.aiOnly(a.mindIndexFolder))
		get("/api/mind/chat/attachment", a.aiOnly(a.mindChatAttachment))
	})
}

type chatBody struct {
	Question       string          `json:"question"`
	ConversationID string          `json:"conversationId"`
	Scope          *mind.ChatScope `json:"scope"`
	K              int             `json:"k"`
	Stream         *bool           `json:"stream"`
	Extractive     bool            `json:"extractive"`
	Folder         string          `json:"folder"` // 1.1.1: the folder in view (names in the question are matched there)
}

// chatScope validates and cleans the request scope (paths expanded; agents:
// every path must be visible).
func (a *API) chatScope(w http.ResponseWriter, r *http.Request, sc *mind.ChatScope) (mind.ChatScope, bool) {
	if sc == nil {
		return mind.ChatScope{Kind: "all"}, true
	}
	out := mind.ChatScope{Kind: sc.Kind, Value: sc.Value}
	vis := a.MCPVisibleFunc(r)
	check := func(p string) (string, bool) {
		c, err := a.cleanPath(p)
		if err != nil {
			fail(w, err)
			return "", false
		}
		if !vis(c) {
			MCPDeny(w, p)
			return "", false
		}
		return c, true
	}
	switch sc.Kind {
	case "folder":
		c, ok := check(sc.Value)
		if !ok {
			return out, false
		}
		out.Value = c
	case "selection":
		if sc.Value != "" {
			sc.Paths = append(sc.Paths, sc.Value)
			out.Value = ""
		}
		if len(sc.Paths) > 10000 {
			writeErr(w, http.StatusBadRequest, "Too many paths in the scope (max. 10000)")
			return out, false
		}
		for _, p := range sc.Paths {
			c, ok := check(p)
			if !ok {
				return out, false
			}
			out.Paths = append(out.Paths, c)
		}
	}
	return out, true
}

func (a *API) fillSources(r *http.Request, srcs []mind.Source) []mind.Source {
	vis := a.MCPVisibleFunc(r)
	out := make([]mind.Source, 0, len(srcs))
	paths := make([]string, 0, len(srcs))
	for _, s := range srcs {
		if vis(s.Path) {
			out = append(out, s)
			paths = append(paths, s.Path)
		}
	}
	for i, e := range a.entriesAt(paths) { // a source whose file is gone keeps no entry
		if e != nil {
			out[i].Entry = e
		}
	}
	return out
}

func (a *API) mindChat(w http.ResponseWriter, r *http.Request) {
	agent := IsMCPRequest(r)
	if agent && !a.aiService().Settings().MCP.AgentsMayUseModel {
		writeErrCode(w, http.StatusForbidden, CodeScope, "Agents may not use Strom's model — turn on “Agents may use Strom's model” in Settings › Intelligence › Agents")
		return
	}
	m := a.withMind(w)
	if m == nil {
		return
	}
	var req chatBody
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	if strings.TrimSpace(req.Question) == "" {
		writeErr(w, http.StatusBadRequest, "Question is empty")
		return
	}
	if req.K < 0 || req.K > mind.MaxChatK {
		writeErr(w, http.StatusBadRequest, "k must be 1…20")
		return
	}
	if req.K == 0 {
		req.K = a.aiService().Settings().Chat.K
	}
	sc, ok := a.chatScope(w, r, req.Scope)
	if !ok {
		return
	}
	stream := strings.Contains(r.Header.Get("Accept"), "text/event-stream")
	if req.Stream != nil {
		stream = *req.Stream
	}
	if agent {
		stream = false // the MCP response filter needs the whole answer
	}
	creq := mind.ChatRequest{Question: req.Question, ConversationID: req.ConversationID, Scope: sc, K: req.K,
		Extractive: req.Extractive, Vis: a.mindScope(r), Ephemeral: agent, OnDemand: !agent}
	if req.Folder != "" && !agent {
		c, err := a.cleanPath(req.Folder)
		if err != nil {
			fail(w, err)
			return
		}
		creq.Folder = c
	}
	if !stream {
		done, err := m.Chat(r.Context(), creq, mind.ChatEvents{})
		if err != nil {
			mindFail(w, err)
			return
		}
		done.Sources = a.fillSources(r, done.Sources)
		if agent {
			writeJSON(w, http.StatusOK, agentChatAnswer(done))
			return
		}
		writeJSON(w, http.StatusOK, done)
		return
	}
	// Validation errors must be answered before the stream starts: the
	// stream is opened lazily on the first event.
	sw := &sseWriter{w: w, rc: http.NewResponseController(w)}
	defer sw.close() // nothing may write to w once the handler returned
	ctx, cancel := context.WithCancel(r.Context())
	pinged := make(chan struct{})
	safego.Detached("chat.pinger", func() {
		defer close(pinged)
		sw.pinger(ctx, chatPingEvery)
	})
	// The pinger is stopped and waited for before anything else is written:
	// net/http reuses the connection's buffer once the handler returns, and a
	// ping that was due when the answer ended would go into another response.
	stopPinger := func() {
		cancel()
		<-pinged
	}
	defer stopPinger()
	done, err := m.Chat(ctx, creq, mind.ChatEvents{
		Sources: func(ev mind.SourcesEvent) {
			ev.Sources = a.fillSources(r, ev.Sources)
			sw.event("sources", ev)
		},
		Token:    func(t string) { sw.event("token", map[string]string{"text": t}) },
		Indexing: func(p mind.IndexProgress) { sw.event("indexing", p) },
	})
	stopPinger()
	if err != nil {
		if !sw.opened() {
			mindFail(w, err)
			return
		}
		status := http.StatusInternalServerError
		if mind.IsBadRequest(err) {
			status = http.StatusBadRequest
		}
		sw.event("error", map[string]any{"error": err.Error(), "status": status})
		return
	}
	done.Sources = a.fillSources(r, done.Sources)
	sw.event("done", done)
}

// chatPingEvery is how often a streamed chat answer sends a keep-alive
// comment (a variable so that tests can shorten it).
var chatPingEvery = 15 * time.Second

// sseWriter writes text/event-stream frames; the headers go out with the
// first frame.
type sseWriter struct {
	mu   sync.Mutex
	w    http.ResponseWriter
	rc   *http.ResponseController
	open bool
	dead bool
}

func (s *sseWriter) opened() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.open
}

func (s *sseWriter) startLocked() {
	if s.open {
		return
	}
	s.open = true
	h := s.w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	s.w.WriteHeader(http.StatusOK)
}

// close makes every later write a no-op (the handler is returning).
func (s *sseWriter) close() {
	s.mu.Lock()
	s.dead = true
	s.mu.Unlock()
}

func (s *sseWriter) event(name string, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dead {
		return
	}
	s.startLocked()
	if _, err := fmt.Fprintf(s.w, "event: %s\ndata: %s\n\n", name, b); err != nil {
		s.dead = true
		return
	}
	s.rc.Flush()
}

func (s *sseWriter) pinger(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.mu.Lock()
			if !s.dead {
				s.startLocked()
				if _, err := fmt.Fprint(s.w, ": ping\n\n"); err != nil {
					s.dead = true
				} else {
					s.rc.Flush()
				}
			}
			s.mu.Unlock()
		}
	}
}

func (a *API) mindPassages(w http.ResponseWriter, r *http.Request) {
	m := a.withMind(w)
	if m == nil {
		return
	}
	var req chatBody
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	if req.K < 0 || req.K > mind.MaxChatK {
		writeErr(w, http.StatusBadRequest, "k must be 1…20")
		return
	}
	sc, ok := a.chatScope(w, r, req.Scope)
	if !ok {
		return
	}
	res, err := m.Retrieve(r.Context(), req.Question, sc, req.K, a.mindScope(r))
	if err != nil {
		mindFail(w, err)
		return
	}
	out := map[string]any{"question": strings.TrimSpace(req.Question), "passages": a.fillSources(r, res.Sources)}
	if !IsMCPRequest(r) {
		// the tallies count files an agent may not see (Local/Off folders):
		// only the owner gets them; they are never built for an agent
		out["skipped"], out["terms"] = res.Skipped, res.Terms
	}
	writeJSON(w, http.StatusOK, out)
}

// agentChatAnswer is the answer an agent gets: what was found in the files
// shared with agents, without anything that counts or names hidden content
// (skipped tallies, notes and explanations quoting them, search terms,
// targets, on-demand indexing, the conversation). Built at the source, so
// nothing depends on the MCP response filter removing it afterwards.
func agentChatAnswer(d mind.ChatDone) map[string]any {
	answer := d.Answer
	if len(d.Sources) == 0 {
		answer = "I couldn't find this in the files shared with agents."
	}
	cit := d.Citations
	if cit == nil {
		cit = []int{}
	}
	return map[string]any{"question": d.Question, "answer": answer, "sources": d.Sources, "citations": cit,
		"model": d.Model, "provider": d.Provider, "extractive": d.Extractive, "turn": d.Turn, "elapsedMs": d.ElapsedMs}
}

func (a *API) mindChats(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, http.MethodGet, http.MethodDelete) {
		return
	}
	m := a.withMind(w)
	if m == nil {
		return
	}
	if r.Method == http.MethodDelete {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "removed": m.ChatClear()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"chats": m.ChatList(), "keepHistory": a.aiService().Settings().Chat.KeepHistory})
}

func (a *API) mindChatOne(w http.ResponseWriter, r *http.Request) {
	m := a.withMind(w)
	if m == nil {
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/mind/chats/")
	if id == "clear" {
		if !allow(w, r, http.MethodPost) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "removed": m.ChatClear()})
		return
	}
	if id == "" || strings.Contains(id, "/") {
		writeErr(w, http.StatusNotFound, "Unknown conversation")
		return
	}
	switch r.Method {
	case http.MethodGet:
		cv, err := m.ChatGet(id)
		if err != nil {
			writeErr(w, http.StatusNotFound, "Unknown conversation")
			return
		}
		writeJSON(w, http.StatusOK, cv)
	case http.MethodDelete:
		if err := m.ChatDelete(id); err != nil {
			writeErr(w, http.StatusNotFound, "Unknown conversation")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		allow(w, r, http.MethodGet, http.MethodDelete)
	}
}

func (a *API) mindIndexStatus(w http.ResponseWriter, r *http.Request) {
	m := a.withMind(w)
	if m == nil {
		return
	}
	st := m.IndexStatus()
	b, _ := json.Marshal(st)
	var out map[string]any
	json.Unmarshal(b, &out)
	nb := a.nativeBridge()
	out["native"] = map[string]any{"pdf": nb.Available(), "available": nb.Available()}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) mindIndexRebuild(w http.ResponseWriter, r *http.Request) {
	m := a.withMind(w)
	if m == nil {
		return
	}
	var req struct {
		Path string `json:"path"`
	}
	if r.ContentLength != 0 {
		if err := decode(w, r, &req); err != nil {
			fail(w, err)
			return
		}
	}
	p := ""
	if req.Path != "" {
		c, err := a.cleanPath(req.Path)
		if err != nil {
			fail(w, err)
			return
		}
		p = c
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "queued": m.RebuildPassages(p)})
}

func (a *API) mindPassage(w http.ResponseWriter, r *http.Request) {
	m := a.withMind(w)
	if m == nil {
		return
	}
	p, err := a.queryPath(r)
	if err != nil {
		fail(w, err)
		return
	}
	q := r.URL.Query()
	idx := -1
	if v := q.Get("index"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			writeErr(w, http.StatusBadRequest, "index must be a number ≥ 0")
			return
		}
		idx = n
	} else if !q.Has("loc") {
		idx = 0
	}
	pv, err := m.PassageAt(filepath.Clean(p), idx, q.Get("loc"), q.Get("q"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "No such passage")
		return
	}
	writeJSON(w, http.StatusOK, pv)
}

// GET /api/mind/chat/suggestions?folder=&paths=…(repeated) → {suggestions:[{text, scope, kind, fill?, label?}]}
func (a *API) mindChatSuggestions(w http.ResponseWriter, r *http.Request) {
	m := a.withMind(w)
	if m == nil {
		return
	}
	q := r.URL.Query()
	folder := ""
	if v := q.Get("folder"); v != "" {
		c, err := a.cleanPath(v)
		if err != nil {
			fail(w, err)
			return
		}
		folder = c
	}
	var paths []string
	for _, v := range q["paths"] {
		if v == "" {
			continue
		}
		c, err := a.cleanPath(v)
		if err != nil {
			fail(w, err)
			return
		}
		paths = append(paths, c)
		if len(paths) >= 500 {
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"suggestions": m.ChatSuggestions(folder, paths, nil)})
}

// POST /api/mind/index/folder {path} → {ok, queued} — "Index this folder" (also outside the watched folders).
func (a *API) mindIndexFolder(w http.ResponseWriter, r *http.Request) {
	m := a.withMind(w)
	if m == nil {
		return
	}
	var req struct {
		Path string `json:"path"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	c, err := a.cleanPath(req.Path)
	if err != nil {
		fail(w, err)
		return
	}
	n, err := m.IndexFolder(c)
	switch {
	case errors.Is(err, mind.ErrOff):
		writeErrCode(w, http.StatusForbidden, CodeOutsideScope, "This folder is set to Off in Strom's privacy settings")
		return
	case err != nil:
		writeErr(w, http.StatusNotFound, "No such folder")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "queued": n})
}

// GET /api/mind/chat/attachment?path= → AttachmentInfo (chip: "folder · N files").
func (a *API) mindChatAttachment(w http.ResponseWriter, r *http.Request) {
	m := a.withMind(w)
	if m == nil {
		return
	}
	p, err := a.queryPath(r)
	if err != nil {
		fail(w, err)
		return
	}
	info, err := m.AttachmentInfo(p)
	if err != nil {
		writeErr(w, http.StatusNotFound, "No such file or folder")
		return
	}
	writeJSON(w, http.StatusOK, info)
}
