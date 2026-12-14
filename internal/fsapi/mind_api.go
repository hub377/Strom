package fsapi

// Strom Mind core routes (DESIGN §19.10, contracts in §19.13). The logic
// lives in internal/mind; this file adapts it to HTTP, provides the file
// operations for accepted proposals (undoable, through the regular ops) and
// feeds Mind with Strom's own operations and change notifications.
//
// Mind is created lazily on the first /api/mind/* request of this file's
// routes and then runs in the background (scan, watcher, inference,
// clustering, proposals). SSE: {"type":"mind","what":"progress|proposals|graph",…}.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"strom/internal/mind"
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		get("/api/mind/status", a.mindStatus)
		a.mux.HandleFunc("/api/mind/roots", a.mindRoots)
		get("/api/mind/tree", a.mindTree)
		get("/api/mind/node", a.mindNode)
		get("/api/mind/related", a.mindRelated)
		get("/api/mind/why", a.mindWhy)
		get("/api/mind/entity", a.mindEntity)
		get("/api/mind/entities", a.mindEntities)
		get("/api/mind/clusters", a.mindClusters)
		get("/api/mind/list", a.mindList)
		a.mux.HandleFunc("/api/mind/link", a.mindLink)
		post("/api/mind/unlink", a.mindUnlink)
		post("/api/mind/pin", a.mindPin)
		post("/api/mind/hide", a.mindHide)
		post("/api/mind/rename", a.mindRename)
		a.mux.HandleFunc("/api/mind/proposals", a.mindProposals)
		a.mux.HandleFunc("/api/mind/proposals/", a.mindProposal)
		post("/api/mind/ask", a.mindAsk)
		post("/api/mind/query", a.mindQuery)
		a.mux.HandleFunc("/api/mind/pack", a.mindPackRoute) // GET ?name= | POST create
		post("/api/mind/reindex", a.mindReindex)
		get("/api/mind/changes", a.mindChanges)
		post("/api/mind/test/learn", a.mindTestLearn) // --test mode only (§19.18)
	})
	RegisterChangeHook(func(a *API, dirs []string) {
		if m := a.existingMind(); m != nil {
			m.ObserveDirs(dirs)
		}
	})
	RegisterOpObserver(func(a *API, op string, paths []string) {
		if m := a.existingMind(); m != nil {
			m.ObserveOp(op, paths)
		}
	})
	RegisterCloseHook(func(a *API) {
		if v, ok := a.lookupState("mind"); ok {
			if ms, ok := v.(*mindState); ok && ms.m != nil {
				ms.m.Close()
			}
		}
	})
}

// ---------------------------------------------------------------- op observers

// OpObserver is told about Strom's own operations (op "open", "reveal").
type OpObserver func(a *API, op string, paths []string)

var opObservers []OpObserver

// RegisterOpObserver subscribes to observeOp (call from init()).
func RegisterOpObserver(o OpObserver) { opObservers = append(opObservers, o) }

func (a *API) observeOp(op string, paths []string) {
	for _, o := range opObservers {
		o(a, op, paths)
	}
}

// ---------------------------------------------------------------- instance

type mindState struct {
	m   *mind.Mind
	err error
}

func (a *API) mindDir() string { return filepath.Join(a.opts.ConfigDir, "mind") }

// Mind returns this API's Mind (created and started on first use), or nil
// when its store can't be created.
func (a *API) Mind() *mind.Mind {
	nb := a.nativeBridge() // outside State's lock (State is not reentrant)
	// AD-3: privacy settings that could not be read keep Strom Mind paused
	// (nothing is scanned, nothing derived is purged) until the owner
	// restores them or starts over (POST /api/stores/reset).
	privacyClosed := a.aiService().Privacy.FailClosed()
	root := a.Context()
	ms := a.State("mind", func() any {
		m, err := mind.New(mind.Options{
			Dir:        a.mindDir(),
			Home:       a.opts.Home,
			PickedOnly: a.opts.PickFolders,
			Ops:        mindOps{a},
			Locality:   a.mindLocality, // groups never mix this Mac, clouds and shares
			Emit: func(what string, data map[string]any) {
				ev := map[string]any{"type": "mind", "what": what}
				for k, v := range data {
					if k != "type" && k != "what" {
						ev[k] = v
					}
				}
				a.eventHub().Broadcast(ev)
			},
			Watch: func(dirs []string, fn func(string)) {
				if len(dirs) == 0 {
					if v, ok := a.lookupState("watch"); ok {
						v.(*watchHub).setInternal("mind", nil, nil)
					}
					return
				}
				if a.closing.Load() {
					return // shutting down: don't start a new watcher hub
				}
				a.watchHub().setInternal("mind", dirs, fn)
			},
		})
		if err != nil {
			appLog("mind: %v", err)
			return &mindState{err: err}
		}
		m.SetNativePDF(nb) // §20.6 PDFKit bridge (used only while the shell polls)
		// §22.6: no rename or filing proposals for cloud folders and shares
		// unless the owner allowed Tidy there
		m.SetCloudStructure(func() bool { return a.settingBool("tidyInCloud") })
		if privacyClosed {
			appLog("mind: paused, the privacy settings could not be read")
		} else {
			m.Start()
		}
		context.AfterFunc(root, func() { m.Close() }) // Strom Mind derives from the root context (§12.4)
		return &mindState{m: m}
	}).(*mindState)
	return ms.m
}

func (a *API) existingMind() *mind.Mind {
	if v, ok := a.lookupState("mind"); ok {
		if ms, ok := v.(*mindState); ok {
			return ms.m
		}
	}
	return nil
}

// mindScope returns the visibility filter for MCP clients (nil for the UI:
// everything is visible).
func (a *API) mindScope(r *http.Request) mind.Visible {
	if !IsMCPRequest(r) {
		return nil
	}
	return mind.Visible(a.MCPVisibleFunc(r))
}

// withMind writes 503 when Mind is unavailable.
func (a *API) withMind(w http.ResponseWriter) *mind.Mind {
	m := a.Mind()
	if m == nil {
		writeErr(w, http.StatusServiceUnavailable, "Strom Mind is not available (its store can't be created)")
	}
	return m
}

// denyAgent answers 403 and returns true for requests from agents (routes
// that are for the user only; the gate in mcp_filter.go refuses them too).
func denyAgent(w http.ResponseWriter, r *http.Request) bool {
	if IsMCPRequest(r) {
		writeErrCode(w, http.StatusForbidden, CodeScope, "Not available to agents")
		return true
	}
	return false
}

// agentVis is the visibility function of an agent request as a mind scope.
func (a *API) agentVis(r *http.Request) mind.Visible { return mind.Visible(a.MCPVisibleFunc(r)) }

func mindFail(w http.ResponseWriter, err error) {
	switch {
	case mind.IsBadRequest(err):
		writeErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, mind.ErrNotFound):
		writeErr(w, http.StatusNotFound, "Not found in Strom Mind")
	default:
		fail(w, err)
	}
}

// entriesFor builds /api/list entries for real paths (missing ones skipped).
func (a *API) entriesFor(r *http.Request, paths []string) []Entry {
	vis := a.MCPVisibleFunc(r)
	out := make([]Entry, 0, len(paths))
	for _, p := range paths {
		if !vis(p) {
			continue
		}
		if _, err := os.Lstat(p); err != nil {
			continue
		}
		out = append(out, makeEntry(filepath.Dir(p), filepath.Base(p)))
	}
	a.markCloud(out)
	return out
}

func (a *API) entryFor(p string) any {
	return a.entriesAt([]string{p})[0]
}

// entriesAt builds the /api/list entry of each path (nil where it no longer
// exists) in one batch: one markCloud, so one storage classifier resolves
// each linked parent folder once for all rows (a meaning search answers up
// to 200 rows on every key).
func (a *API) entriesAt(paths []string) []any {
	out := make([]any, len(paths))
	es := make([]Entry, 0, len(paths))
	at := make([]int, 0, len(paths))
	for i, p := range paths {
		if _, err := os.Lstat(p); err != nil {
			continue
		}
		es = append(es, makeEntry(filepath.Dir(p), filepath.Base(p)))
		at = append(at, i)
	}
	a.markCloud(es)
	for k, i := range at {
		out[i] = es[k]
	}
	return out
}

// mindTarget reads id= or path= (path cleaned/expanded).
func (a *API) mindTarget(r *http.Request) (string, error) {
	q := r.URL.Query()
	if id := q.Get("id"); id != "" {
		return id, nil
	}
	if p := q.Get("path"); p != "" {
		return a.cleanPath(p)
	}
	return "", badRequest("id or path is missing")
}

func queryInt(r *http.Request, key string, def int) int {
	if v, err := strconv.Atoi(r.URL.Query().Get(key)); err == nil {
		return v
	}
	return def
}

// ---------------------------------------------------------------- handlers

func (a *API) mindStatus(w http.ResponseWriter, r *http.Request) {
	if denyAgent(w, r) { // totals and the AI setup would count hidden content
		return
	}
	m := a.withMind(w)
	if m == nil {
		return
	}
	writeJSON(w, http.StatusOK, m.Status())
}

func (a *API) mindRoots(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, http.MethodGet, http.MethodPost) {
		return
	}
	if denyAgent(w, r) { // root paths and settings: user only
		return
	}
	m := a.withMind(w)
	if m == nil {
		return
	}
	if r.Method == http.MethodPost {
		var p mind.SettingsPatch
		if err := decode(w, r, &p); err != nil {
			fail(w, err)
			return
		}
		if _, err := m.UpdateSettings(p); err != nil {
			mindFail(w, err)
			return
		}
	}
	st := m.GetSettings()
	sources := m.RootSources()
	// pick: this build reads nothing until the owner chooses (settings.chosen says whether he has)
	writeJSON(w, http.StatusOK, map[string]any{"settings": st, "defaults": m.DefaultSettings(), "sources": sources, "pick": a.opts.PickFolders, "home": a.diagHome()})
}

// mindTestLearn (POST /api/mind/test/learn, --test mode only, user only)
// moves the folder learner's clock: {"advance": "24h"} (Go duration; a
// negative value resets it) → {"offsetMs": n}. Smoke tests simulate visits
// on several days with it.
func (a *API) mindTestLearn(w http.ResponseWriter, r *http.Request) {
	if !a.actTestMode() || IsMCPRequest(r) {
		writeErr(w, http.StatusNotFound, "Unknown endpoint")
		return
	}
	m := a.withMind(w)
	if m == nil {
		return
	}
	var req struct {
		Advance string `json:"advance"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	d, err := time.ParseDuration(req.Advance)
	if err != nil {
		fail(w, badRequest("advance must be a duration such as 24h"))
		return
	}
	off := m.AdvanceLearnClock(d)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "offsetMs": off.Milliseconds()})
}

func (a *API) mindTree(w http.ResponseWriter, r *http.Request) {
	if denyAgent(w, r) {
		return
	}
	m := a.withMind(w)
	if m == nil {
		return
	}
	id := r.URL.Query().Get("id")
	nodes, err := m.Tree(id, queryBool(r, "hidden"), a.mindScope(r))
	if err != nil {
		mindFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "nodes": nodes})
}

func (a *API) mindNode(w http.ResponseWriter, r *http.Request) {
	m := a.withMind(w)
	if m == nil {
		return
	}
	t, err := a.mindTarget(r)
	if err != nil {
		fail(w, err)
		return
	}
	var nv mind.NodeView
	if IsMCPRequest(r) {
		// one rule: shown only through the files it derives from; a hidden
		// id answers like an unknown one
		nv, err = m.AgentNode(t, a.agentVis(r))
	} else {
		nv, err = m.NodeInfo(t)
	}
	if err != nil {
		mindFail(w, err)
		return
	}
	resp := map[string]any{"node": nv.Node, "why": nv.Why, "edges": nv.Edges}
	if nv.Node.Path != "" && (nv.Node.Kind == mind.KindFile || nv.Node.Kind == mind.KindFolder) {
		resp["entry"] = a.entryFor(nv.Node.Path)
	}
	writeJSON(w, http.StatusOK, resp)
}

func (a *API) mindRelated(w http.ResponseWriter, r *http.Request) {
	m := a.withMind(w)
	if m == nil {
		return
	}
	t, err := a.mindTarget(r)
	if err != nil {
		fail(w, err)
		return
	}
	var rel mind.Related
	if IsMCPRequest(r) {
		rel, err = m.AgentRelated(t, a.agentVis(r))
	} else {
		rel, err = m.RelatedTo(t)
	}
	if err != nil {
		mindFail(w, err)
		return
	}
	vis := a.MCPVisibleFunc(r)
	fill := func(items []mind.RelItem) []mind.RelItem {
		shown := make([]mind.RelItem, 0, len(items))
		paths := make([]string, 0, len(items))
		for _, it := range items {
			if vis(it.Path) {
				shown = append(shown, it)
				paths = append(paths, it.Path)
			}
		}
		out := make([]mind.RelItem, 0, len(shown))
		for i, e := range a.entriesAt(paths) {
			if e != nil {
				shown[i].Entry = e
				out = append(out, shown[i])
			}
		}
		return out
	}
	rel.Versions, rel.Derived, rel.CoUsed = fill(rel.Versions), fill(rel.Derived), fill(rel.CoUsed)
	rel.Similar, rel.Linked = fill(rel.Similar), fill(rel.Linked)
	writeJSON(w, http.StatusOK, rel)
}

func (a *API) mindWhy(w http.ResponseWriter, r *http.Request) {
	m := a.withMind(w)
	if m == nil {
		return
	}
	t, err := a.mindTarget(r)
	if err != nil {
		fail(w, err)
		return
	}
	agent := IsMCPRequest(r)
	if c := r.URL.Query().Get("context"); c != "" {
		var why string
		var err error
		if agent {
			why, err = m.AgentWhyIn(t, c, a.agentVis(r))
		} else {
			why, err = m.WhyIn(t, c)
		}
		if err != nil {
			mindFail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"why": why})
		return
	}
	var ex mind.Explanation
	if agent {
		ex, err = m.AgentExplain(t, a.agentVis(r))
	} else {
		ex, err = m.Explain(t)
	}
	if err != nil {
		mindFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ex)
}

func (a *API) mindEntity(w http.ResponseWriter, r *http.Request) {
	m := a.withMind(w)
	if m == nil {
		return
	}
	q := r.URL.Query()
	name := q.Get("id")
	if name == "" {
		name = q.Get("name")
	}
	if name == "" {
		fail(w, badRequest("name or id is missing"))
		return
	}
	pg, err := m.Entity(name, q.Get("doctype"), a.mindScope(r))
	if err != nil {
		mindFail(w, err)
		return
	}
	if IsMCPRequest(r) {
		vis := a.agentVis(r)
		pg.Entity.Aliases = []string{} // may come from files agents cannot see
		for i := range pg.Related {
			pg.Related[i].Aliases = []string{}
		}
		for i := range pg.Clusters {
			if l, ok := m.AgentLabel(pg.Clusters[i].ID, vis); ok {
				pg.Clusters[i].Name = l
			}
		}
	}
	out := map[string]any{"entity": pg.Entity, "related": pg.Related, "clusters": pg.Clusters,
		"listing": a.virtualListing(r, pg.List)}
	if pg.Conn != nil && !IsMCPRequest(r) { // person, thread or meeting (§19.20): the owner only
		out["conn"] = pg.Conn
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) virtualListing(r *http.Request, vl mind.VirtualList) map[string]any {
	entries := a.entriesFor(r, vl.Paths)
	have := map[string]bool{}
	for _, e := range entries {
		have[e.Path] = true
	}
	groups := make([]mind.Group, 0, len(vl.Groups))
	for _, g := range vl.Groups {
		ps := []string{}
		for _, p := range g.Paths {
			if have[p] {
				ps = append(ps, p)
			}
		}
		if len(ps) > 0 {
			g.Paths = ps
			groups = append(groups, g)
		}
	}
	out := map[string]any{"path": "mind:" + vl.ID, "parent": nil, "virtual": true, "id": vl.ID, "title": vl.Title,
		"kind": vl.Kind, "type": vl.Type, "entries": entries, "groups": groups, "doctypes": vl.Doctypes}
	// where the files are (DESIGN §19.21): a cluster's location, and the
	// listed files per location for the view's filter
	if vl.Location != nil {
		out["location"] = vl.Location
	}
	places := make([]mind.LocCount, 0, len(vl.Places))
	for _, pl := range vl.Places {
		ps := []string{}
		for _, p := range pl.Paths {
			if have[p] {
				ps = append(ps, p)
			}
		}
		if len(ps) > 0 {
			pl.Paths, pl.Count = ps, len(ps)
			places = append(places, pl)
		}
	}
	if len(places) > 0 {
		out["places"] = places
	}
	return out
}

func (a *API) mindEntities(w http.ResponseWriter, r *http.Request) {
	m := a.withMind(w)
	if m == nil {
		return
	}
	q := r.URL.Query()
	ents := m.Entities(q.Get("q"), q.Get("type"), queryInt(r, "limit", 200), a.mindScope(r))
	if IsMCPRequest(r) {
		for i := range ents {
			ents[i].Aliases = []string{}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"entities": ents})
}

func (a *API) mindClusters(w http.ResponseWriter, r *http.Request) {
	m := a.withMind(w)
	if m == nil {
		return
	}
	cs := m.Clusters(queryBool(r, "hidden"), a.mindScope(r))
	if IsMCPRequest(r) {
		vis := a.agentVis(r)
		for i := range cs {
			if l, ok := m.AgentLabel(cs[i].ID, vis); ok {
				cs[i].Label = l
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"clusters": cs})
}

func (a *API) mindList(w http.ResponseWriter, r *http.Request) {
	m := a.withMind(w)
	if m == nil {
		return
	}
	q := r.URL.Query()
	id := q.Get("id")
	if id == "" {
		id = q.Get("name")
	}
	if id == "" {
		fail(w, badRequest("id or name is missing"))
		return
	}
	vl, err := m.List(id, q.Get("doctype"), a.mindScope(r))
	if err != nil {
		mindFail(w, err)
		return
	}
	if IsMCPRequest(r) && vl.Kind == mind.KindCluster {
		if l, ok := m.AgentLabel(vl.ID, a.agentVis(r)); ok {
			vl.Title = l
		}
	}
	writeJSON(w, http.StatusOK, a.virtualListing(r, vl))
}

type linkReq struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Label string `json:"label"`
	Type  string `json:"type"`
	Kind  string `json:"kind"`
}

func (a *API) mindLink(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, http.MethodPost, http.MethodDelete) {
		return
	}
	if r.Method == http.MethodDelete {
		a.mindUnlink(w, r)
		return
	}
	m := a.withMind(w)
	if m == nil {
		return
	}
	if IsMCPRequest(r) {
		writeErrCode(w, http.StatusForbidden, CodeScope, "Agents can only propose links (strom_propose)")
		return
	}
	var req linkReq
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	if req.From == "" || req.To == "" {
		fail(w, badRequest("from and to are required"))
		return
	}
	ev, u, err := m.LinkUndoable(req.From, req.To, req.Label, req.Type)
	if err != nil {
		mindFail(w, err)
		return
	}
	other := ev.Other.Name
	if other == "" {
		other = linkName(req.To)
	}
	a.recordLinkUndo(m, "Link “"+linkName(req.From)+"” to “"+other+"”", req.From, u)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "edge": ev})
}

func (a *API) mindUnlink(w http.ResponseWriter, r *http.Request) {
	m := a.withMind(w)
	if m == nil {
		return
	}
	if IsMCPRequest(r) {
		writeErrCode(w, http.StatusForbidden, CodeScope, "Not available to agents")
		return
	}
	var req linkReq
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	n, u, err := m.UnlinkUndoable(req.From, req.To, req.Kind)
	if err != nil {
		mindFail(w, err)
		return
	}
	a.recordLinkUndo(m, "Unlink “"+linkName(req.From)+"” from “"+u.Other()+"”", req.From, u)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "removed": n})
}

func (a *API) mindPin(w http.ResponseWriter, r *http.Request) {
	m := a.withMind(w)
	if m == nil {
		return
	}
	if IsMCPRequest(r) {
		writeErrCode(w, http.StatusForbidden, CodeScope, "Not available to agents")
		return
	}
	var req struct {
		ID      string `json:"id"`
		Cluster string `json:"cluster"`
		Entity  string `json:"entity"`
		Pinned  *bool  `json:"pinned"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	id := req.ID + req.Cluster + req.Entity
	if id == "" || req.Pinned == nil {
		fail(w, badRequest("cluster, entity or id and pinned are required"))
		return
	}
	n, err := m.SetPinned(id, *req.Pinned)
	if err != nil {
		mindFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "node": n})
}

func (a *API) mindHide(w http.ResponseWriter, r *http.Request) {
	m := a.withMind(w)
	if m == nil {
		return
	}
	if IsMCPRequest(r) {
		writeErrCode(w, http.StatusForbidden, CodeScope, "Not available to agents")
		return
	}
	var req struct {
		ID     string `json:"id"`
		Hidden *bool  `json:"hidden"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	if req.ID == "" || req.Hidden == nil {
		fail(w, badRequest("id and hidden are required"))
		return
	}
	n, err := m.SetHidden(req.ID, *req.Hidden)
	if err != nil {
		mindFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "node": n})
}

func (a *API) mindRename(w http.ResponseWriter, r *http.Request) {
	m := a.withMind(w)
	if m == nil {
		return
	}
	if IsMCPRequest(r) {
		writeErrCode(w, http.StatusForbidden, CodeScope, "Not available to agents")
		return
	}
	var req struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	n, err := m.Rename(req.ID, req.Name)
	if err != nil {
		mindFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "node": n})
}

func (a *API) mindProposals(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, http.MethodGet, http.MethodPost) {
		return
	}
	m := a.withMind(w)
	if m == nil {
		return
	}
	if r.Method == http.MethodGet {
		status := r.URL.Query().Get("status")
		limit := queryInt(r, "limit", 0)
		if IsMCPRequest(r) {
			a.agentProposalList(w, r, m, status, limit)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"proposals": m.Proposals(status, limit), "open": len(m.Proposals("open", 0))})
		return
	}
	var req struct {
		Proposals []mind.Proposal `json:"proposals"`
		CreatedBy string          `json:"createdBy"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	if len(req.Proposals) == 0 {
		fail(w, badRequest("proposals is empty"))
		return
	}
	by := strings.TrimSpace(req.CreatedBy)
	if len(by) > 60 {
		by = by[:60]
	}
	if IsMCPRequest(r) {
		a.agentPropose(w, r, m, req.Proposals, by)
		return
	} else if by == "" {
		by = "user"
	}
	added, err := m.AddProposals(req.Proposals, by)
	if err != nil {
		mindFail(w, err)
		return
	}
	if added == nil {
		added = []mind.Proposal{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"added": added})
}

// /api/mind/proposals/{id}/accept|reject|undo, /api/mind/proposals/run
func (a *API) mindProposal(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, http.MethodPost, http.MethodGet) {
		return
	}
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/mind/proposals/"), "/")
	// "run" is internal: it runs the generators now (they run every 15 min
	// anyway). No UI calls it, only the smoke scripts and tests (--test
	// mode), so it is unknown everywhere else and never open to agents
	// (PLAN §3; the agent gate refuses it before this handler, too).
	if rest == "run" && (!a.actTestMode() || IsMCPRequest(r)) {
		writeErr(w, http.StatusNotFound, "Unknown endpoint")
		return
	}
	m := a.withMind(w)
	if m == nil {
		return
	}
	if rest == "run" && r.Method == http.MethodPost {
		n := m.GenerateProposals()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "added": n})
		return
	}
	id, action, _ := strings.Cut(rest, "/")
	if r.Method == http.MethodGet && action == "" {
		p, err := m.GetProposal(id)
		if err == nil && IsMCPRequest(r) {
			var ok bool
			if p, ok = m.AgentProposal(p, a.agentVis(r)); !ok {
				err = mind.ErrNotFound // hidden = unknown
			}
		}
		if err != nil {
			mindFail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, p)
		return
	}
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if IsMCPRequest(r) {
		writeErrCode(w, http.StatusForbidden, CodeScope, "Only the user can accept or reject proposals")
		return
	}
	switch action {
	case "accept":
		var opt mind.AcceptOptions
		if r.ContentLength > 0 {
			if err := decode(w, r, &opt); err != nil {
				fail(w, err)
				return
			}
		}
		// leave guard: filing into a synced folder or onto a share asks first
		if p, perr := m.GetProposal(id); perr == nil && p.Kind == mind.PropPlace && p.Dest != "" && p.Status == mind.StatusOpen {
			if err := a.leaveGuard(r, p.Paths, p.Dest, leaveFiles); err != nil {
				fail(w, err)
				return
			}
		}
		// leave guard: a name Strom proposed for a file in a synced folder
		// goes with that folder
		if p, perr := m.GetProposal(id); perr == nil && p.Kind == mind.PropName && len(p.Paths) == 1 && p.Status == mind.StatusOpen {
			if err := a.leaveGuardContent(r, 1, filepath.Dir(p.Paths[0]), leaveNames); err != nil {
				fail(w, err)
				return
			}
		}
		res, err := m.AcceptWith(id, opt)
		if err != nil {
			if errors.Is(err, mind.ErrNeedsConfirm) {
				writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "needsConfirm": true, "proposal": res.Proposal})
				return
			}
			if errors.Is(err, mind.ErrStale) {
				// a file changed since the proposal was made: nothing was done; say which file and why
				files := res.Files
				var se *mind.StaleError
				if errors.As(err, &se) && len(files) == 0 {
					files = se.Files
				}
				writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "stale": true, "files": files, "proposal": res.Proposal})
				return
			}
			if errors.Is(err, mind.ErrNotFound) || mind.IsBadRequest(err) {
				mindFail(w, err)
				return
			}
			writeJSON(w, statusOf(err), errBody(err, map[string]any{"files": res.Files, "proposal": res.Proposal}))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "proposal": res.Proposal, "result": res.Result, "paths": res.Paths, "files": res.Files})
	case "undo":
		// accepted link, entity, merge, cluster and watch-folder proposals
		// keep what is needed to revert them (B3-10, PLAN §3); agents never
		// get here (POST from an agent is refused above)
		p, err := m.UndoAccept(id)
		if err != nil {
			mindFail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "proposal": p})
	case "reject":
		var opt mind.RejectOptions
		if r.ContentLength > 0 {
			if err := decode(w, r, &opt); err != nil {
				fail(w, err)
				return
			}
		}
		p, err := m.Reject(id, opt)
		if err != nil {
			mindFail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "proposal": p})
	default:
		writeErr(w, http.StatusNotFound, "Unknown endpoint")
	}
}

func (a *API) fillResults(r *http.Request, rs []mind.Result) []mind.Result {
	vis := a.MCPVisibleFunc(r)
	shown := make([]mind.Result, 0, len(rs))
	paths := make([]string, 0, len(rs))
	for _, x := range rs {
		if vis(x.Path) {
			shown = append(shown, x)
			paths = append(paths, x.Path)
		}
	}
	out := make([]mind.Result, 0, len(shown))
	for i, e := range a.entriesAt(paths) {
		if e != nil {
			shown[i].Entry = e
			out = append(out, shown[i])
		}
	}
	return out
}

func (a *API) mindAsk(w http.ResponseWriter, r *http.Request) {
	m := a.withMind(w)
	if m == nil {
		return
	}
	var req struct {
		Q     string `json:"q"`
		Limit int    `json:"limit"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	res, err := m.Ask(r.Context(), req.Q, req.Limit, a.mindScope(r))
	if err != nil {
		mindFail(w, err)
		return
	}
	res.Results = a.fillResults(r, res.Results)
	if IsMCPRequest(r) {
		// the question may name an entity that only hidden files made: do
		// not echo what it resolved to; the others by the ids agents know
		// them by (mind.AgentID)
		vis := a.agentVis(r)
		ents := []string{}
		for _, e := range res.Query.Entities {
			if ref, ok := m.P1LookupEngine(e); ok && ref.Shown(vis) {
				ents = append(ents, m.AgentID(e))
			}
		}
		res.Query.Entities = ents
		// mind.Ask keeps only the agent's own words and folders it can see
		// (agentAskQuery); a folder is checked here again
		fs := []string{}
		for _, f := range res.Query.Folders {
			if x, err := a.cleanPath(f); err == nil && vis(x) {
				fs = append(fs, f)
			}
		}
		res.Query.Folders = fs
	}
	writeJSON(w, http.StatusOK, map[string]any{"q": res.Q, "query": res.Query, "converter": res.Converter,
		"results": res.Results, "path": "mind:ask", "virtual": true})
}

func (a *API) mindQuery(w http.ResponseWriter, r *http.Request) {
	if denyAgent(w, r) {
		return
	}
	m := a.withMind(w)
	if m == nil {
		return
	}
	var q mind.StructuredQuery
	if err := decode(w, r, &q); err != nil {
		fail(w, err)
		return
	}
	rs, err := m.Query(q, a.mindScope(r))
	if err != nil {
		mindFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"query": q, "results": a.fillResults(r, rs)})
}

func (a *API) mindPackRoute(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, http.MethodGet, http.MethodPost) {
		return
	}
	if r.Method == http.MethodGet {
		a.mindPackGet(w, r)
		return
	}
	a.mindPack(w, r)
}

func (a *API) mindPack(w http.ResponseWriter, r *http.Request) {
	m := a.withMind(w)
	if m == nil {
		return
	}
	var req mind.PackRequest
	if err := decodeBulk(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	if IsMCPRequest(r) {
		a.agentPack(w, r, m, req)
		return
	}
	if !req.DryRun {
		// "Keep packs on this Mac": the owner chose Strom's own folder
		if leaveWantsLocal(r) && a.leaveInfoContent(1, m.PackDirNow(), leavePack) != nil {
			dir := a.LocalPacksDir()
			if _, err := m.UpdateSettings(mind.SettingsPatch{PackDir: &dir}); err != nil {
				mindFail(w, err)
				return
			}
		}
		if err := a.packLeaveGuard(r, m); err != nil {
			a.packLeaveFail(w, err)
			return
		}
	}
	res, err := m.MakePack(req, a.mindScope(r))
	if err != nil {
		mindFail(w, err)
		return
	}
	if res.Path != "" {
		a.NotifyChanged(filepath.Dir(res.Path))
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *API) mindPackGet(w http.ResponseWriter, r *http.Request) {
	m := a.withMind(w)
	if m == nil {
		return
	}
	name := r.URL.Query().Get("name")
	var md string
	var err error
	if IsMCPRequest(r) {
		// every file of the pack must be visible now; a hidden pack answers
		// like a missing one
		md, err = m.AgentPackMarkdown(name, a.agentVis(r))
	} else {
		md, err = m.PackMarkdown(name)
	}
	if err != nil {
		mindFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": name, "markdown": md})
}

func (a *API) mindReindex(w http.ResponseWriter, r *http.Request) {
	if denyAgent(w, r) { // expensive: user only
		return
	}
	m := a.withMind(w)
	if m == nil {
		return
	}
	var req struct {
		Path string `json:"path"`
	}
	if r.ContentLength != 0 {
		if err := decode(w, r, &req); err != nil && !isEOFErr(err) {
			fail(w, err)
			return
		}
	}
	p := ""
	if req.Path != "" {
		var err error
		if p, err = a.cleanPath(req.Path); err != nil {
			fail(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "queued": m.Reindex(p)})
}

func (a *API) mindChanges(w http.ResponseWriter, r *http.Request) {
	m := a.withMind(w)
	if m == nil {
		return
	}
	since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	var cs []mind.Change
	if IsMCPRequest(r) {
		cs = m.AgentChanges(since, queryInt(r, "limit", 200), a.agentVis(r)) // filter first, then limit
	} else {
		cs = m.Changes(since, queryInt(r, "limit", 200))
	}
	writeJSON(w, http.StatusOK, map[string]any{"changes": cs})
}

// ---------------------------------------------------------------- file ops

// mindOps performs accepted proposals' file changes like the UI would:
// undoable (journal source "user"), with change notifications.
type mindOps struct{ a *API }

func (o mindOps) Move(paths []string, dest string) ([]string, error) {
	a := o.a
	if err := guardWritable(dest); err != nil {
		return nil, err
	}
	if err := requireDir(dest); err != nil {
		return nil, err
	}
	var moves []movePair
	var out []string
	changed := []string{dest}
	var firstErr error
	for _, src := range paths {
		if err := guardWritable(src); err != nil {
			firstErr = err
			break
		}
		t, _, err := moveItem(src, dest)
		if err != nil {
			firstErr = err
			break
		}
		if t != src {
			moves = append(moves, movePair{src, t})
			changed = append(changed, filepath.Dir(src))
		}
		out = append(out, t)
	}
	if len(moves) > 0 {
		a.recordMoveUndo(moves)
		a.NotifyChanged(changed...)
	}
	return out, firstErr
}

func (o mindOps) Rename(p, newName string) (string, error) {
	a := o.a
	if err := validName(newName); err != nil {
		return "", err
	}
	if err := guardWritable(p); err != nil {
		return "", err
	}
	np, err := renameItem(p, newName)
	if err != nil {
		return "", err
	}
	if np != p {
		a.NotifyChanged(filepath.Dir(p))
		a.recordRenameUndo(p, np)
	}
	return np, nil
}

func (o mindOps) Trash(paths []string) error {
	a := o.a
	var restorable []movePair
	var changed []string
	var firstErr error
	for _, p := range paths {
		if p == "/" || p == a.opts.Home {
			firstErr = badRequest("This folder can't be moved to the Trash")
			break
		}
		if err := guardWritable(p); err != nil {
			firstErr = err
			break
		}
		tr, _, err := a.trashItem(p)
		if err != nil {
			firstErr = err
			break
		}
		changed = append(changed, filepath.Dir(p))
		if tr.Restorable && tr.Target != "" {
			restorable = append(restorable, movePair{p, tr.Target})
		}
	}
	a.NotifyChanged(changed...)
	a.recordTrashUndo(restorable)
	return firstErr
}

// ---------------------------------------------------------------- agents

// agentSource turns the client name an agent gave into the createdBy of
// its proposals: "agent:<client>", printable characters only, short.
func agentSource(by string) string {
	by = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(by, "agent"), ":"))
	var b strings.Builder
	for _, r := range by {
		if r >= ' ' && r != 0x7f && r != '“' && r != '”' {
			b.WriteRune(r)
		}
	}
	by = strings.TrimSpace(b.String())
	if len(by) > 40 {
		by = strings.TrimSpace(by[:40])
	}
	if by == "" {
		by = "mcp"
	}
	return "agent:" + by
}

// agentProposalList is GET /api/mind/proposals for agents: only proposals
// whose every target is visible, in the agent's wording (AgentProposal),
// counted and limited after the filter.
func (a *API) agentProposalList(w http.ResponseWriter, r *http.Request, m *mind.Mind, status string, limit int) {
	vis := a.agentVis(r)
	out := []mind.Proposal{}
	for _, p := range m.Proposals(status, 0) {
		if limit > 0 && len(out) == limit {
			break
		}
		if ap, ok := m.AgentProposal(p, vis); ok {
			out = append(out, ap)
		}
	}
	open := 0
	for _, p := range m.Proposals("open", 0) {
		if m.AgentProposalShown(p, vis) {
			open++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"proposals": out, "open": open})
}

// errAgentTarget is the one answer for every target an agent may not use
// (hidden, unknown, a node id, not a file): no existence oracle.
const errAgentTarget = "Each target must be the absolute path of a file that is shared with agents and known to Strom Mind (for merge: the name of an entity)"

// agentPropose is POST /api/mind/proposals for agents: targets are visible
// absolute file paths (node ids are refused), a destination must be visible,
// and nothing about a hidden object is echoed.
func (a *API) agentPropose(w http.ResponseWriter, r *http.Request, m *mind.Mind, in []mind.Proposal, by string) {
	vis := a.agentVis(r)
	ps := make([]mind.Proposal, 0, len(in))
	for _, p := range in {
		p.Paths, p.Features, p.Sig, p.Folder = nil, nil, "", ""
		if p.Kind == mind.PropWatchFolder {
			writeErr(w, http.StatusBadRequest, "unknown kind “"+p.Kind+"”")
			return
		}
		targets := make([]string, 0, len(p.Targets))
		for _, t := range p.Targets {
			if p.Kind == mind.PropMerge {
				ref, ok := m.P1Lookup(t)
				if !ok || ref.ByID || ref.Kind != mind.KindEntity || !ref.Shown(vis) {
					writeErr(w, http.StatusBadRequest, errAgentTarget)
					return
				}
				targets = append(targets, t)
				continue
			}
			c, err := a.cleanPath(t)
			if err != nil || !vis(c) {
				writeErr(w, http.StatusBadRequest, errAgentTarget)
				return
			}
			if ref, ok := m.P1Lookup(c); !ok || ref.Kind != mind.KindFile {
				writeErr(w, http.StatusBadRequest, errAgentTarget)
				return
			}
			targets = append(targets, c)
		}
		p.Targets = targets
		if p.Dest != "" {
			c, err := a.cleanPath(p.Dest)
			if err != nil || !vis(c) {
				writeErr(w, http.StatusBadRequest, "dest must be an existing folder that is shared with agents")
				return
			}
			p.Dest = c
			// leave guard: an agent can't even propose to move local files
			// into a synced folder or onto a share the owner has not allowed
			if p.Kind == mind.PropPlace {
				if err := a.leaveUnattended(targets, c, leaveFiles); err != nil {
					fail(w, err)
					return
				}
			}
		}
		// an agent names entities by its own ids (mind.AgentID): the
		// proposal keeps the engine's
		if p.To != "" {
			ref, ok := m.P1Lookup(p.To)
			if !ok || (ref.Kind != mind.KindEntity && ref.Kind != mind.KindCluster) || !ref.Shown(vis) {
				writeErr(w, http.StatusBadRequest, "unknown entity or cluster")
				return
			}
			p.To = ref.ID
		}
		if p.Entity != nil && p.Entity.ID != "" {
			ref, ok := m.P1Lookup(p.Entity.ID)
			if !ok || ref.Kind != mind.KindEntity || !ref.Shown(vis) {
				writeErr(w, http.StatusBadRequest, "unknown entity or cluster")
				return
			}
			e := *p.Entity
			e.ID = ref.ID
			p.Entity = &e
		}
		ps = append(ps, p)
	}
	added, err := m.AddProposals(ps, agentSource(by))
	if err != nil {
		mindFail(w, err)
		return
	}
	out := make([]map[string]any, 0, len(added))
	for _, p := range added {
		// the stored title names clusters as the user sees them
		title := ""
		if ap, ok := m.AgentProposal(p, vis); ok {
			title = ap.Title
		}
		out = append(out, map[string]any{"id": p.ID, "kind": p.Kind, "title": title, "status": p.Status, "createdBy": p.CreatedBy})
	}
	writeJSON(w, http.StatusOK, map[string]any{"added": out})
}

// Context packs made by agents are reference lists (CONTEXT.md and
// context.json, never copies): at most agentPackMax at a time, each kept
// agentPackTTL.
const (
	agentPackMax = 10
	agentPackTTL = 7 * 24 * time.Hour
)

type agentPackEntry struct {
	Path    string `json:"path"`
	Created int64  `json:"created"`
}

func (a *API) agentPackFile() string { return filepath.Join(a.mindDir(), "agent-packs.json") }

// agentPackLoad returns the packs agents made, minus expired ones (their
// two files and the then empty folder are removed) and vanished ones.
func (a *API) agentPackLoad(packDir string) []agentPackEntry {
	var list []agentPackEntry
	readJSONFile(a.agentPackFile(), &list)
	now := mcpNow()
	keep := list[:0]
	for _, e := range list {
		if fi, err := os.Lstat(e.Path); err != nil || !fi.IsDir() || filepath.Dir(e.Path) != filepath.Clean(packDir) {
			continue // deleted by the user, or not a pack folder
		}
		if now.Sub(time.UnixMilli(e.Created)) > agentPackTTL {
			os.Remove(filepath.Join(e.Path, "CONTEXT.md"))
			os.Remove(filepath.Join(e.Path, "context.json"))
			os.Remove(e.Path) // fails (and stays) when the user added something
			continue
		}
		keep = append(keep, e)
	}
	return keep
}

func (a *API) agentPackSave(list []agentPackEntry) {
	if b, err := json.Marshal(list); err == nil {
		os.MkdirAll(a.mindDir(), 0o700)
		_ = writeFileAtomicMode(a.agentPackFile(), b, 0o600)
	}
}

// agentPack is POST /api/mind/pack for agents.
func (a *API) agentPack(w http.ResponseWriter, r *http.Request, m *mind.Mind, req mind.PackRequest) {
	vis := a.agentVis(r)
	req.Query, req.DryRun, req.Mode = nil, false, "none" // no copies, no links, no free query
	for _, p := range req.Paths {
		if c, err := a.cleanPath(p); err != nil || !vis(c) {
			MCPDeny(w, p)
			return
		}
	}
	for _, id := range []string{req.Entity, req.Cluster} {
		if id == "" {
			continue
		}
		if ref, ok := m.P1Lookup(id); !ok || !ref.Shown(vis) {
			mindFail(w, mind.ErrNotFound)
			return
		}
	}
	// leave guard: an agent can't confirm, so a pack folder that is synced
	// or on a share takes agent packs only once the owner allowed it
	if err := a.packLeaveGuard(r, m); err != nil {
		a.packLeaveFail(w, err)
		return
	}
	g := a.mcpGuards()
	g.packMu.Lock()
	defer g.packMu.Unlock()
	packDir := m.GetSettings().PackDir
	list := a.agentPackLoad(packDir)
	if len(list) >= agentPackMax {
		a.agentPackSave(list)
		writeErr(w, http.StatusTooManyRequests, fmt.Sprintf("Agents have already made %d context packs. They expire after 7 days; ask the user to delete old ones in the Strom Context Packs folder.", agentPackMax))
		return
	}
	res, err := m.AgentMakePack(req, vis)
	if err != nil {
		mindFail(w, err)
		return
	}
	packName := ""
	if res.Path != "" {
		packName = filepath.Base(res.Path)
		list = append(list, agentPackEntry{Path: res.Path, Created: mcpNow().UnixMilli()})
		a.NotifyChanged(filepath.Dir(res.Path))
	}
	a.agentPackSave(list)
	// the folder is outside what agents can read directly: hand over the
	// text and the name to read it again, not the location
	res.Path = ""
	res.Warnings = append(res.Warnings, "Saved as a reference list (no copies of files) in Strom's pack folder; it expires after 7 days")
	writeJSON(w, http.StatusOK, map[string]any{"name": res.Name, "packName": packName, "markdown": res.Markdown, "files": res.Files,
		"mode": res.Mode, "copied": res.Copied, "warnings": res.Warnings})
}
