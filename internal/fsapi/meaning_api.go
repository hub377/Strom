package fsapi

// Search by meaning (E1), Find Similar (E2) and links made by hand with
// Edit › Undo (PLAN §3; DESIGN §19.19). The logic is in internal/mind
// (meaning.go); these routes are for the owner's page only: agents have
// strom_ask and strom_related, and are refused here (p1DeniedRoutes).
//
//	POST /api/mind/search  {q, folder?, limit?} → {q, query, results, path:"mind:search", virtual:true}
//	GET  /api/mind/similar ?path=|id= &limit=   → {node, results, path:"mind:similar", virtual:true}
//
// Every result carries its /api/list entry (entry) and why it matched; files
// that no longer exist are left out.

import (
	"net/http"
	"path/filepath"

	"strom/internal/mind"
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		post("/api/mind/search", a.mindSearch)
		get("/api/mind/similar", a.mindSimilar)
	})
}

func (a *API) mindSearch(w http.ResponseWriter, r *http.Request) {
	if denyAgent(w, r) {
		return
	}
	m := a.withMind(w)
	if m == nil {
		return
	}
	var req struct {
		Q      string `json:"q"`
		Folder string `json:"folder"`
		Limit  int    `json:"limit"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	res, err := m.SearchMeaning(req.Q, mind.MeaningOptions{Folder: req.Folder, Limit: req.Limit})
	if err != nil {
		mindFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"q": res.Q, "query": res.Query, "results": a.fillResults(r, res.Results),
		"path": "mind:search", "virtual": true, "note": res.Note})
}

func (a *API) mindSimilar(w http.ResponseWriter, r *http.Request) {
	if denyAgent(w, r) {
		return
	}
	m := a.withMind(w)
	if m == nil {
		return
	}
	t, err := a.mindTarget(r)
	if err != nil {
		fail(w, err)
		return
	}
	res, err := m.Similar(t, queryInt(r, "limit", 0))
	if err != nil {
		mindFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"node": res.Node, "results": a.fillResults(r, res.Results),
		"path": "mind:similar", "virtual": true, "note": res.Note})
}

// recordLinkUndo puts a link or unlink by hand on the undo journal (⌘Z,
// Undo History).
func (a *API) recordLinkUndo(m *mind.Mind, label, path string, u *mind.LinkUndo) {
	if u == nil {
		return
	}
	a.RecordUndoEx(label, UndoSourceUser, []string{path}, func() error {
		if _, err := m.UndoLink(u); err != nil {
			return conflict("%s", err.Error())
		}
		return nil
	})
}

// linkName is the display name of a link end for an undo label.
func linkName(s string) string {
	if filepath.IsAbs(s) {
		return filepath.Base(s)
	}
	return s
}
