package fsapi

// Local connections (DESIGN §19.20): Settings › Intelligence › Connections
// and the meetings view. Owner only: agents reach the people, threads and
// meetings through the regular entity routes, which never include the
// connection part (addresses, attendees, message lists).
//
//   GET  /api/mind/connections           → {kinds, counts, places, people, threads, meetings}
//   POST /api/mind/connections           {kinds:{eml:true,msg:false,…}} → the same
//   POST /api/mind/connections/detect    {folder?} → counts (folder: a folder the owner picked)
//   GET  /api/mind/connections/meetings  ?from=2026-03&to=2026-04-30&limit= → {meetings}

import (
	"net/http"
	"time"

	"strom/internal/mind"
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		a.mux.HandleFunc("/api/mind/connections", a.mindConnections)
		post("/api/mind/connections/detect", a.mindConnDetect)
		get("/api/mind/connections/meetings", a.mindConnMeetings)
	})
}

func (a *API) mindConnections(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, http.MethodGet, http.MethodPost) {
		return
	}
	if denyAgent(w, r) {
		return
	}
	m := a.withMind(w)
	if m == nil {
		return
	}
	if r.Method == http.MethodPost {
		var req struct {
			Kinds map[string]bool `json:"kinds"`
		}
		if err := decode(w, r, &req); err != nil {
			fail(w, err)
			return
		}
		if _, err := m.SetConnKinds(req.Kinds); err != nil {
			mindFail(w, err)
			return
		}
	}
	d, err := m.Detect("")
	if err != nil {
		mindFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (a *API) mindConnDetect(w http.ResponseWriter, r *http.Request) {
	if denyAgent(w, r) {
		return
	}
	m := a.withMind(w)
	if m == nil {
		return
	}
	var req struct {
		Folder string `json:"folder"`
	}
	if r.ContentLength != 0 {
		if err := decode(w, r, &req); err != nil && !isEOFErr(err) {
			fail(w, err)
			return
		}
	}
	folder := ""
	if req.Folder != "" {
		var err error
		if folder, err = a.cleanPath(req.Folder); err != nil {
			fail(w, err)
			return
		}
	}
	d, err := m.Detect(folder)
	if err != nil {
		mindFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (a *API) mindConnMeetings(w http.ResponseWriter, r *http.Request) {
	if denyAgent(w, r) {
		return
	}
	m := a.withMind(w)
	if m == nil {
		return
	}
	q := r.URL.Query()
	var from, to time.Time
	for _, x := range []struct {
		key string
		end bool
		t   *time.Time
	}{{"from", false, &from}, {"to", true, &to}} {
		if v := q.Get(x.key); v != "" {
			t, err := mind.ParseDate(v, x.end)
			if err != nil {
				fail(w, badRequest("%s: %v", x.key, err))
				return
			}
			*x.t = t
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"meetings": m.Meetings(from, to, queryInt(r, "limit", 500))})
}
