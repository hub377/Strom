package fsapi

// Shared v0.3 core used by all feature modules: the undo journal and
// change notifications. Feature modules call RecordUndo after a successful
// mutation and NotifyChanged with every directory whose listing changed.

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

// Undo sources (DESIGN §17.3).
const (
	UndoSourceUser   = "user"
	UndoSourceRule   = "rule"
	UndoSourceAction = "action"
)

// undoMaxPaths caps the display-only paths of an undo entry.
const undoMaxPaths = 5

const maxUndo = 50

// UndoEntry is one undoable operation.
type UndoEntry struct {
	ID     int64     `json:"id"`
	Label  string    `json:"label"`
	Time   time.Time `json:"time"`
	Source string    `json:"source"`
	Paths  []string  `json:"paths"`
	undo   func() error
}

type undoJournal struct {
	mu     sync.Mutex
	nextID int64
	items  []UndoEntry // oldest first
}

func (a *API) journal() *undoJournal {
	return a.State("undo", func() any { return &undoJournal{} }).(*undoJournal)
}

// RecordUndo registers an inverse operation. label is English UI text such
// as `Rename “a.txt”`. undo must check that the state still matches and
// return an error (shown to the user) if it can no longer be undone.
func (a *API) RecordUndo(label string, undo func() error) {
	a.RecordUndoEx(label, UndoSourceUser, nil, undo)
}

// RecordUndoEx is RecordUndo with the entry's source ("user", "rule" or
// "action"; empty = "user") and up to five affected paths (display only).
func (a *API) RecordUndoEx(label, source string, paths []string, undo func() error) {
	switch source {
	case UndoSourceUser, UndoSourceRule, UndoSourceAction:
	default:
		source = UndoSourceUser
	}
	ps := make([]string, 0, min(len(paths), undoMaxPaths))
	for _, p := range paths {
		if len(ps) == undoMaxPaths {
			break
		}
		if p != "" {
			ps = append(ps, p)
		}
	}
	j := a.journal()
	j.mu.Lock()
	defer j.mu.Unlock()
	j.nextID++
	j.items = append(j.items, UndoEntry{ID: j.nextID, Label: label, Time: time.Now(), Source: source, Paths: ps, undo: undo})
	if len(j.items) > maxUndo {
		j.items = j.items[len(j.items)-maxUndo:]
	}
}

// ChangeHook is called after mutations with the affected directories.
type ChangeHook func(a *API, dirs []string)

var changeHooks []ChangeHook

// RegisterChangeHook subscribes to NotifyChanged (call from init()).
func RegisterChangeHook(h ChangeHook) { changeHooks = append(changeHooks, h) }

// NotifyChanged reports directories whose contents changed (deduplicated).
func (a *API) NotifyChanged(dirs ...string) {
	seen := map[string]bool{}
	var out []string
	for _, d := range dirs {
		if d != "" && !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	if len(out) == 0 {
		return
	}
	for _, h := range changeHooks {
		h(a, out)
	}
}

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		a.mux.HandleFunc("/api/undo", a.undoHandler)
	})
}

func (a *API) undoHandler(w http.ResponseWriter, r *http.Request) {
	j := a.journal()
	switch r.Method {
	case http.MethodGet:
		j.mu.Lock()
		items := make([]UndoEntry, 0, len(j.items))
		for i := len(j.items) - 1; i >= 0; i-- {
			items = append(items, j.items[i])
		}
		j.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	case http.MethodPost:
		var req struct {
			ID *int64 `json:"id"`
			// Top is the newest entry the caller showed the user: when the
			// journal has a newer one (a job finished or a rule fired since),
			// nothing is undone (409), so only what the user saw is undone.
			Top *int64 `json:"top"`
		}
		if r.ContentLength != 0 {
			if err := decode(w, r, &req); err != nil {
				// an empty body (EOF) means "undo the last entry"
				if r.ContentLength > 0 || !isEOFErr(err) {
					fail(w, err)
					return
				}
			}
		}
		if req.ID != nil {
			a.undoTo(w, *req.ID, req.Top)
			return
		}
		j.mu.Lock()
		if len(j.items) == 0 {
			j.mu.Unlock()
			writeErr(w, http.StatusConflict, "Nothing to undo")
			return
		}
		if req.Top != nil && j.items[len(j.items)-1].ID != *req.Top {
			j.mu.Unlock()
			writeErr(w, http.StatusConflict, errUndoChanged)
			return
		}
		e := j.items[len(j.items)-1]
		j.items = j.items[:len(j.items)-1]
		j.mu.Unlock()
		if err := e.undo(); err != nil {
			writeErr(w, http.StatusConflict, "Can't undo "+e.Label+": "+err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "label": e.Label})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

func isEOFErr(err error) bool {
	he, ok := err.(*httpError)
	return ok && he.status == http.StatusBadRequest && strings.HasSuffix(he.msg, "EOF")
}

// errUndoChanged: the journal got a newer entry than the caller showed.
const errUndoChanged = "The undo history has changed (an operation finished or a rule ran). Check the list and try again."

// undoTo undoes every entry with an id >= id, newest first, stopping at
// the first error (DESIGN §17.3). Each entry is taken off the journal
// right before it runs (as with the plain undo); entries recorded by a
// failing undo (the part that stays undoable) remain. Only the entries
// that were there when the request came (up to top, when given) are undone:
// one a job or a rule records meanwhile is newer than what the user
// confirmed, and undo order means nothing older can go before it, so the
// run stops with 409.
func (a *API) undoTo(w http.ResponseWriter, id int64, top *int64) {
	j := a.journal()
	j.mu.Lock()
	found := false
	for _, e := range j.items {
		if e.ID == id {
			found = true
			break
		}
	}
	var newest int64
	if n := len(j.items); n > 0 {
		newest = j.items[n-1].ID
	}
	j.mu.Unlock()
	if !found {
		writeErr(w, http.StatusNotFound, "That step is no longer in the undo history")
		return
	}
	undone := []string{}
	if top != nil && *top != newest {
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "undone": undone, "error": errUndoChanged})
		return
	}
	for {
		j.mu.Lock()
		n := len(j.items)
		if n == 0 || j.items[n-1].ID < id {
			j.mu.Unlock()
			break
		}
		if j.items[n-1].ID > newest {
			j.mu.Unlock()
			writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "undone": undone, "error": errUndoChanged})
			return
		}
		e := j.items[n-1]
		j.items = j.items[:n-1]
		j.mu.Unlock()
		if err := e.undo(); err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "undone": undone,
				"error": "Can't undo " + e.Label + ": " + err.Error()})
			return
		}
		undone = append(undone, e.Label)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "undone": undone})
}
