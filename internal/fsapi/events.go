package fsapi

// Server-Sent Events (GET /api/events) and remote control (POST /api/remote),
// DESIGN 9.3 / feature P.
//
// Events (one JSON object per `data:` line):
//   {"type":"job","job":Job}              see jobs.go; on connect, one per unfinished job
//   {"type":"changed","dir":P}            after every NotifyChanged
//   {"type":"open","path":P,"newTab":true}  from /api/remote cmd=open
//   {"type":"reveal","path":P}            from /api/remote cmd=reveal

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sync"
	"time"
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		get(EventsPath, a.events)
		post("/api/remote", a.remote)
	})
	RegisterChangeHook(func(a *API, dirs []string) {
		h := a.eventHub()
		for _, d := range dirs {
			h.Broadcast(map[string]any{"type": "changed", "dir": d})
		}
	})
}

// evKeepalive is the interval of SSE keep-alive comments.
var evKeepalive = 15 * time.Second

const evClientBuffer = 64

type evHub struct {
	mu      sync.Mutex
	clients map[chan []byte]struct{}
	pending [][]byte  // delivered to the next subscriber (see QueueEvent)
	pendAt  time.Time // when pending was queued
}

// evPendingTTL bounds how long queued start-up events wait for a client;
// evPendingMax bounds how many wait (the oldest is dropped first), so an
// engine no window ever connects to does not keep every request.
const (
	evPendingTTL = 2 * time.Minute
	evPendingMax = 32
)

func (a *API) eventHub() *evHub {
	return a.State("events", func() any { return &evHub{clients: map[chan []byte]struct{}{}} }).(*evHub)
}

func (h *evHub) subscribe() chan []byte {
	ch := make(chan []byte, evClientBuffer)
	h.mu.Lock()
	h.clients[ch] = struct{}{}
	if len(h.pending) > 0 && time.Since(h.pendAt) < evPendingTTL {
		for _, d := range h.pending {
			select {
			case ch <- d:
			default:
			}
		}
	}
	h.pending = nil
	h.mu.Unlock()
	return ch
}

func (h *evHub) unsubscribe(ch chan []byte) {
	h.mu.Lock()
	delete(h.clients, ch)
	h.mu.Unlock()
}

// Clients returns the number of connected event streams.
func (h *evHub) Clients() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients)
}

// Broadcast sends v (JSON-encoded) to every client. Slow clients whose
// buffer is full miss the event rather than blocking the sender.
func (h *evHub) Broadcast(v any) int {
	data, err := json.Marshal(v)
	if err != nil {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for ch := range h.clients {
		select {
		case ch <- data:
			n++
		default:
		}
	}
	return n
}

// EventClients returns the number of connected /api/events streams. main
// treats ≥1 open stream as liveness for the idle timer (heartbeat timers of
// minimized Chrome windows are throttled to once a minute).
func (a *API) EventClients() int { return a.eventHub().Clients() }

// QueueEvent sends v to the connected clients, or — if none is connected
// yet — keeps it for the first client that connects (used when the CLI
// starts a new instance with --reveal).
func (a *API) QueueEvent(v any) {
	h := a.eventHub()
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	h.mu.Lock()
	n := len(h.clients)
	if n == 0 {
		if time.Since(h.pendAt) >= evPendingTTL {
			h.pending = nil // expired: no client would get them
		}
		if len(h.pending) >= evPendingMax {
			h.pending = append(h.pending[:0], h.pending[len(h.pending)-evPendingMax+1:]...)
		}
		h.pending = append(h.pending, data)
		h.pendAt = time.Now()
	}
	h.mu.Unlock()
	if n > 0 {
		h.Broadcast(v)
	}
}

func (a *API) events(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	hdr := w.Header()
	hdr.Set("Content-Type", "text/event-stream; charset=utf-8")
	hdr.Set("Cache-Control", "no-store")
	hdr.Set("X-Accel-Buffering", "no")
	hub := a.eventHub()
	ch := hub.subscribe()
	defer hub.unsubscribe(ch)
	w.WriteHeader(http.StatusOK)
	if _, err := fmt.Fprint(w, "retry: 2000\n: connected\n\n"); err != nil {
		return
	}
	// A page that loads again (reload, restarted web content process) or
	// reconnects learns about the jobs that are still open. One waiting for
	// a conflict decision or paused emits nothing until someone acts on it,
	// so without this its dialog and buttons would be gone for good while it
	// keeps its worker slot. A live event queued meanwhile follows and is at
	// least as new.
	for _, v := range a.jobs().unfinished() {
		data, err := json.Marshal(map[string]any{"type": "job", "job": v})
		if err != nil {
			continue
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
			return
		}
	}
	if err := rc.Flush(); err != nil {
		return
	}
	tick := time.NewTicker(evKeepalive)
	defer tick.Stop()
	drain := a.draining()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-drain: // shutting down (§12.4): end the stream so the server can stop
			return
		case data := <-ch:
			if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
				return
			}
		case <-tick.C:
			if _, err := fmt.Fprint(w, ": keepalive\n\n"); err != nil {
				return
			}
		}
		if err := rc.Flush(); err != nil {
			return
		}
	}
}

func (a *API) remote(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Cmd  string `json:"cmd"`
		Path string `json:"path"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	if req.Cmd != "open" && req.Cmd != "reveal" {
		writeErr(w, http.StatusBadRequest, "Unknown command: "+req.Cmd+" (open, reveal)")
		return
	}
	p, err := a.cleanPath(req.Path)
	if err != nil {
		fail(w, err)
		return
	}
	var ev map[string]any
	fi, err := os.Stat(p)
	switch {
	case err != nil && !toolsInArchive(p):
		fail(w, err)
		return
	case req.Cmd == "open" && (fi == nil || fi.IsDir()):
		ev = map[string]any{"type": "open", "path": p, "newTab": true}
	default:
		// reveal, or "open" of a file: show it selected in its folder
		ev = map[string]any{"type": "reveal", "path": p}
	}
	n := a.eventHub().Broadcast(ev)
	resp := map[string]any{"ok": true, "event": ev["type"], "clients": n}
	if n == 0 {
		// No window connected (QA2-09): keep the event for the next window
		// and open one if main installed a launcher.
		a.QueueEvent(ev)
		resp["queued"] = true
		resp["launched"] = a.launchWindow()
	}
	writeJSON(w, http.StatusOK, resp)
}
