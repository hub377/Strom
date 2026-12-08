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
	// never trimmed: "Project " and "Project" are different folders (QA2-01)
	p := req.Path
	if p == "~" || strings.HasPrefix(p, "~/") {
		p = filepath.Join(a.diagHome(), strings.TrimPrefix(p[1:], "/"))
	}
	if !filepath.IsAbs(p) || strings.ContainsRune(p, 0) {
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
	a.forgetStromTags(p) // Tidy's tag names written in it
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
	a.treeDrop(func(x string) bool { return x == dir || strings.HasPrefix(x, dir+"/") }, "forget a folder")
}

// treeDrop removes from tree-learned.json what was learned about the paths
// gone selects (treeLearned.drop); what is left stays as it was. gone may be
// slow (the privacy level of a path can take a file-system call each, on a
// share that may hang), so it is asked outside the lock: a save from the tree
// is not held up by it. A save that began before this drop and decided
// before it what counts as gone is made to decide again (treeLearnedGen).
func (a *API) treeDrop(gone func(string) bool, why string) {
	mu := a.treeLearnedMu()
	p := a.treeLearnedPath()
	mu.Lock()
	a.treeLearnedGen().Add(1)
	b, err := os.ReadFile(p)
	mu.Unlock()
	if err != nil {
		return
	}
	var l treeLearned
	if json.Unmarshal(b, &l) != nil {
		return
	}
	drop := map[string]bool{}
	l.drop(func(k string) bool {
		if g := gone(k); g {
			drop[k] = true
			return true
		}
		return false
	})
	if len(drop) == 0 {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	// what a save wrote in the meantime was checked by that save (it
	// started after the generation changed, or decided again)
	if b, err = os.ReadFile(p); err != nil {
		return
	}
	l = treeLearned{}
	if json.Unmarshal(b, &l) != nil {
		return
	}
	if !l.drop(func(k string) bool { return drop[k] }) {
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
		appLog("tree: %s: %v", why, err)
		return
	}
	os.Chmod(p, 0o600)
}
