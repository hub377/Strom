package fsapi

// Strom Mind data controls (WP O, PLAN E7), in every build:
//
//	POST /api/mind/forget     {"path": "/abs/folder"} → {"ok", "files", "unwatched", "excluded", "chats", "settings"}
//	POST /api/mind/delete-all {"confirm": true}       → {"ok", "settings"}
//
// "Forget this folder" makes Strom Mind forget everything about the files
// inside a folder and stop reading it (mind.ForgetFolder), and removes them
// from what the tree learned (tree-learned.json) and from the model request
// log. "Delete Strom Mind data" stops Strom Mind, deletes what it keeps
// (mind.ResetStore) and what the tree learned, and starts it again, empty,
// with the folder choice reset: it reads nothing until the owner chooses.
// Privacy levels and model settings stay. Neither touches the user's files.
// Both are user only: agents get 403.

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"strom/internal/ai"
	"strom/internal/appdirs"
	"strom/internal/mind"
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		post("/api/mind/forget", a.mindForget)
		post("/api/mind/delete-all", a.mindDeleteAll)
	})
}

// errMindResetting is the state of Mind while "Delete Strom Mind data" runs.
var errMindResetting = errors.New("Strom Mind is deleting its data")

func (a *API) mindForget(w http.ResponseWriter, r *http.Request) {
	if denyAgent(w, r) {
		return
	}
	var req struct {
		Path string `json:"path"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	p := strings.TrimSpace(req.Path)
	if p == "~" || strings.HasPrefix(p, "~/") {
		p = filepath.Join(a.diagHome(), strings.TrimPrefix(p[1:], "/"))
	}
	if p == "" || !filepath.IsAbs(p) {
		writeErr(w, http.StatusBadRequest, "Choose a folder (an absolute path)")
		return
	}
	p = filepath.Clean(p)
	m := a.withMind(w)
	if m == nil {
		return
	}
	res, err := m.ForgetFolder(p)
	if err != nil {
		mindFail(w, err)
		return
	}
	a.treeForget(p)
	// the model request log is the service Strom Mind uses (registered when Mind started)
	ai.ForDir(a.aiDir()).Log.ForgetUnder(p)
	appLog("mind: forgot %d files in a folder", res.Files)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "files": res.Files, "unwatched": res.Unwatched,
		"excluded": res.Excluded, "chats": res.Chats, "settings": m.GetSettings()})
}

func (a *API) mindDeleteAll(w http.ResponseWriter, r *http.Request) {
	if denyAgent(w, r) {
		return
	}
	var req struct {
		Confirm bool `json:"confirm"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	if !req.Confirm {
		writeErr(w, http.StatusBadRequest, `Deleting Strom Mind data needs {"confirm": true}`)
		return
	}
	err := a.resetMind()
	m := a.Mind()
	if m == nil {
		writeErr(w, http.StatusServiceUnavailable, "Strom Mind data was deleted, but Strom Mind could not start again")
		return
	}
	if err != nil {
		appLog("mind: delete all: %v", err)
		writeErr(w, http.StatusInternalServerError, "Some of Strom Mind's data could not be deleted: "+errMessage(err))
		return
	}
	appLog("mind: all Strom Mind data deleted")
	for _, what := range []string{"graph", "proposals", "index"} {
		a.eventHub().Broadcast(map[string]any{"type": "mind", "what": what})
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "settings": m.GetSettings()})
}

// resetMind stops this API's Mind, deletes its store and what the tree
// learned, and leaves the next a.Mind() to start an empty one. While it
// runs, a.Mind() answers nil (routes say Strom Mind is not available).
func (a *API) resetMind() error {
	mu := a.State("mind-reset", func() any { return &sync.Mutex{} }).(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()
	a.stateMu.Lock()
	if a.state == nil {
		a.state = map[string]any{}
	}
	old, _ := a.state["mind"].(*mindState)
	a.state["mind"] = &mindState{err: errMindResetting}
	a.stateMu.Unlock()
	defer func() {
		a.stateMu.Lock()
		delete(a.state, "mind")
		a.stateMu.Unlock()
	}()
	if old != nil && old.m != nil {
		old.m.Close() // waits for its loops and writes a last snapshot, which is deleted next
	}
	err := mind.ResetStore(a.mindDir(), a.opts.PickFolders)
	if e := os.Remove(a.treeLearnedPath()); e != nil && !os.IsNotExist(e) && err == nil {
		err = e
	}
	return err
}

// treeForget removes what the tree learned about files inside dir (opens,
// favorites, files opened together, corrections). The places of branches
// stay: they name no file.
func (a *API) treeForget(dir string) {
	p := a.treeLearnedPath()
	b, err := os.ReadFile(p)
	if err != nil {
		return
	}
	var l treeLearned
	if json.Unmarshal(b, &l) != nil {
		return
	}
	in := func(x string) bool { return x == dir || strings.HasPrefix(x, dir+"/") }
	pair := func(k string) bool {
		a, b, _ := strings.Cut(k, "\n")
		return in(a) || in(b)
	}
	changed := false
	for k := range l.Uses {
		if in(k) {
			delete(l.Uses, k)
			changed = true
		}
	}
	for k := range l.Fav {
		if in(k) {
			delete(l.Fav, k)
			changed = true
		}
	}
	for k := range l.Wiped {
		if in(k) {
			delete(l.Wiped, k)
			changed = true
		}
	}
	for k := range l.Times {
		if in(k) {
			delete(l.Times, k)
			changed = true
		}
	}
	for k := range l.Links {
		if pair(k) {
			delete(l.Links, k)
			changed = true
		}
	}
	for k := range l.Unlink {
		if pair(k) {
			delete(l.Unlink, k)
			changed = true
		}
	}
	if !changed {
		return
	}
	if l.empty() {
		os.Remove(p)
		return
	}
	data, err := json.Marshal(l)
	if err == nil {
		err = appdirs.WriteFileAtomic(p, data)
	}
	if err != nil {
		appLog("tree: forget a folder: %v", err)
		return
	}
	os.Chmod(p, 0o600)
}
