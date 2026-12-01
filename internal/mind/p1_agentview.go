package mind

// Agent view of the graph (work package P1, "agent boundary").
//
// Everything in this file is read-only and takes the visibility function of
// the client (fsapi.MCPVisibleFunc) as an argument; no decision about a path
// is made here. One rule for derived objects: a graph object is shown to an
// agent only through the files it derives from.
//
//   - file / folder node: shown iff its path is visible;
//   - aggregate (entity, cluster): shown only with at least one visible
//     member; its counts, edges, evidence and label are restricted to the
//     visible members (a cluster label that may come from hidden files is
//     recomputed from the visible ones, aliases are never given out);
//   - edge: both ends shown; evidence and "why" texts are rebuilt so that
//     they never name a file the client cannot see.
//
// A hidden id and an unknown id are the same answer (ErrNotFound).

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// P1Ref is what an id, path or entity name resolves to.
type P1Ref struct {
	ID   string
	Kind string // file | folder | entity | cluster
	Path string // files and folders
	// Members are the paths of the live member files of an entity or
	// cluster; for a file its own path.
	Members []string
	// ByID is true when the text was a node id (not a path or a name).
	ByID bool
}

// Shown reports whether the object may be shown to a client with vis.
func (r P1Ref) Shown(vis Visible) bool {
	if vis == nil {
		return true
	}
	switch r.Kind {
	case KindFile, KindFolder:
		return vis(r.Path)
	}
	for _, p := range r.Members {
		if vis(p) {
			return true
		}
	}
	return false
}

// VisibleMembers returns the member paths a client may see.
func (r P1Ref) VisibleMembers(vis Visible) []string {
	out := []string{}
	for _, p := range r.Members {
		if vis == nil || vis(p) {
			out = append(out, p)
		}
	}
	return out
}

// P1Lookup resolves t like the proposal targets do (node id, absolute
// path, entity name or alias) without changing anything.
func (m *Mind) P1Lookup(t string) (P1Ref, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	n := m.resolveTargetLocked(t)
	byID := false
	if n != nil {
		_, byID = m.g.Nodes[t]
	}
	if n == nil || n.Gone != 0 {
		return P1Ref{}, false
	}
	return m.p1RefLocked(n, byID), true
}

func (m *Mind) p1RefLocked(n *Node, byID bool) P1Ref {
	r := P1Ref{ID: n.ID, Kind: n.Kind, Path: n.Path, ByID: byID}
	switch n.Kind {
	case KindEntity, KindCluster:
		for _, f := range m.g.filesOf(n.ID, 0) {
			if fn := m.g.Nodes[f]; fn != nil {
				r.Members = append(r.Members, fn.Path)
			}
		}
	default:
		r.Members = []string{n.Path}
	}
	return r
}

// shownLocked is Shown for a node.
func (m *Mind) agentShownLocked(n *Node, vis Visible) bool {
	if n == nil || n.Gone != 0 {
		return false
	}
	return m.p1RefLocked(n, false).Shown(vis)
}

// agentLabelLocked is the name of an aggregate for a scoped client. Entity
// names are kept (the entity has a visible member); a cluster label is
// recomputed from the visible members unless every member is visible.
func (m *Mind) agentLabelLocked(n *Node, vis Visible) string {
	if vis == nil || n.Kind != KindCluster {
		return n.DisplayName()
	}
	all := m.g.filesOf(n.ID, 0)
	seen := m.filesV(n.ID, 0, vis)
	if len(seen) == len(all) {
		return n.DisplayName()
	}
	return m.labelForFilesLocked(seen)
}

// AgentLabel returns the label of an entity or cluster id for a scoped
// client (false when it is not shown).
func (m *Mind) AgentLabel(id string, vis Visible) (string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	n := m.g.Nodes[id]
	if n == nil || (n.Kind != KindEntity && n.Kind != KindCluster) || !m.agentShownLocked(n, vis) {
		return "", false
	}
	return m.agentLabelLocked(n, vis), true
}

func (m *Mind) agentBriefLocked(n *Node, vis Visible) Brief {
	b := Brief{ID: n.ID, Kind: n.Kind, Type: n.Type, Name: n.DisplayName(), Path: n.Path}
	if n.Kind == KindEntity || n.Kind == KindCluster {
		b.Name = m.agentLabelLocked(n, vis)
		b.Count = len(m.filesV(n.ID, 0, vis))
	}
	return b
}

func (m *Mind) agentNodeCopyLocked(n *Node, vis Visible) Node {
	c := cloneNode(n)
	c.Toks = nil
	if n.Kind == KindEntity || n.Kind == KindCluster {
		c.Aliases, c.Frozen = nil, nil
		c.Name = m.agentLabelLocked(n, vis)
		if n.Kind == KindCluster {
			c.Label = c.Name
		}
	}
	return c
}

// agentEdgeOKLocked: both ends of e are shown to the client. n is the node
// the edge is seen from (already shown).
func (m *Mind) agentEdgeOKLocked(e *Edge, n *Node, vis Visible) (*Node, bool) {
	o := m.g.Nodes[e.Other(n.ID)]
	if o == nil || o.Gone != 0 {
		return nil, false
	}
	aggN := n.Kind == KindEntity || n.Kind == KindCluster
	aggO := o.Kind == KindEntity || o.Kind == KindCluster
	switch {
	case aggN && aggO:
		return nil, false
	case aggO: // file → aggregate: n is a visible member itself
		return o, e.From == n.ID && m.agentShownLocked(o, vis)
	case aggN: // aggregate → member file
		return o, vis == nil || vis(o.Path)
	}
	return o, vis == nil || vis(o.Path)
}

// agentWhyEdgeLocked explains e (seen from node id) without naming anything
// that is not shown.
func (m *Mind) agentWhyEdgeLocked(e *Edge, id string, vis Visible) string {
	if e.Kind == EdgeBelongs {
		c := m.g.Nodes[e.To]
		parts := []string{"member of “" + m.agentLabelLocked(c, vis) + "”"}
		if e.Source == SrcUser {
			parts = append(parts, "you confirmed it")
		}
		return strings.Join(parts, " · ")
	}
	return m.whyEdgeLocked(e, id)
}

// agentContextsLocked are the entities and clusters of a visible file.
func (m *Mind) agentContextsLocked(n *Node, vis Visible) []Context {
	var out []Context
	for _, e := range m.g.edgesOf(n.ID, EdgeAbout, EdgeBelongs) {
		if e.From != n.ID {
			continue
		}
		o := m.g.Nodes[e.To]
		if o == nil || o.Hidden || !m.agentShownLocked(o, vis) {
			continue
		}
		out = append(out, Context{Brief: m.agentBriefLocked(o, vis), Weight: round3(e.Weight), Source: e.Source, Why: m.agentWhyEdgeLocked(e, n.ID, vis)})
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := ctxRank(out[i]), ctxRank(out[j])
		if ri != rj {
			return ri < rj
		}
		return out[i].Weight > out[j].Weight
	})
	return out
}

// agentWhyLocked is whySummaryLocked for a scoped client.
func (m *Mind) agentWhyLocked(n *Node, vis Visible) string {
	var parts []string
	add := func(s string) {
		for _, p := range strings.Split(s, " · ") {
			if p != "" && !containsFold(parts, p) && len(parts) < 4 {
				parts = append(parts, p)
			}
		}
	}
	for _, c := range m.agentContextsLocked(n, vis) {
		if c.Type == TypeDoctype || c.Type == TypeYear {
			continue
		}
		if c.Kind == KindCluster {
			add(strings.TrimPrefix(c.Why, "member of “"+c.Name+"” · "))
			continue
		}
		add(c.Why)
	}
	for _, e := range m.g.edgesOf(n.ID, EdgeCoUsed, EdgeVersionOf, EdgeDerived, EdgeLinked) {
		if _, ok := m.agentEdgeOKLocked(e, n, vis); ok {
			add(m.whyEdgeLocked(e, n.ID))
		}
	}
	if len(parts) == 0 {
		if p := m.g.Nodes[m.parentOf(n.ID)]; p != nil && (vis == nil || vis(p.Path)) {
			return "in folder “" + p.Name + "”"
		}
		return ""
	}
	return strings.Join(parts, " · ")
}

// AgentNode is NodeInfo for a scoped client. A hidden and an unknown id
// give the same ErrNotFound.
func (m *Mind) AgentNode(idOrPath string, vis Visible) (NodeView, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	n := m.resolveTargetLocked(idOrPath)
	if !m.agentShownLocked(n, vis) {
		return NodeView{}, ErrNotFound
	}
	nv := NodeView{Node: m.agentNodeCopyLocked(n, vis), Edges: []EdgeView{}}
	if n.Kind == KindFile {
		nv.Why = m.agentWhyLocked(n, vis)
	}
	for _, e := range m.g.edgesOf(n.ID) {
		if len(nv.Edges) >= 200 {
			break
		}
		o, ok := m.agentEdgeOKLocked(e, n, vis)
		if !ok {
			continue
		}
		persp := n.ID
		if n.Kind == KindEntity || n.Kind == KindCluster {
			persp = e.From // the member file's point of view
		}
		nv.Edges = append(nv.Edges, EdgeView{Kind: e.Kind, From: e.From, To: e.To, Other: m.agentBriefLocked(o, vis), Outgoing: e.From == n.ID,
			Weight: round3(e.Weight), Source: e.Source, Label: e.Label, Count: e.Count, Updated: e.Updated,
			Why: m.agentWhyEdgeLocked(e, persp, vis), Evidence: cloneEvidence(e.Evidence)})
	}
	return nv, nil
}

// AgentExplain is Explain for a scoped client.
func (m *Mind) AgentExplain(idOrPath string, vis Visible) (Explanation, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	n := m.resolveTargetLocked(idOrPath)
	if !m.agentShownLocked(n, vis) {
		return Explanation{}, ErrNotFound
	}
	ex := Explanation{Node: m.agentBriefLocked(n, vis), Contexts: []Context{}}
	if n.Kind == KindFile {
		ex.Why = m.agentWhyLocked(n, vis)
		if cs := m.agentContextsLocked(n, vis); cs != nil {
			ex.Contexts = cs
		}
	}
	return ex, nil
}

// AgentWhyIn is WhyIn for a scoped client: only edges whose both ends are
// shown.
func (m *Mind) AgentWhyIn(idOrPath, context string, vis Visible) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	n := m.resolveTargetLocked(idOrPath)
	c := m.resolveTargetLocked(context)
	if !m.agentShownLocked(n, vis) || !m.agentShownLocked(c, vis) {
		return "", ErrNotFound
	}
	var parts []string
	for _, e := range m.g.edgesOf(n.ID) {
		if e.Other(n.ID) != c.ID {
			continue
		}
		if _, ok := m.agentEdgeOKLocked(e, n, vis); !ok {
			continue
		}
		persp := n.ID
		if n.Kind == KindEntity || n.Kind == KindCluster {
			persp = e.From
		}
		parts = append(parts, m.agentWhyEdgeLocked(e, persp, vis))
	}
	if len(parts) == 0 {
		return "", ErrNotFound
	}
	return strings.Join(parts, " · "), nil
}

// AgentRelated is RelatedTo for a scoped client.
func (m *Mind) AgentRelated(idOrPath string, vis Visible) (Related, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	n := m.resolveTargetLocked(idOrPath)
	if n == nil || n.Kind != KindFile || !m.agentShownLocked(n, vis) {
		return Related{}, ErrNotFound
	}
	r := Related{Node: m.agentBriefLocked(n, vis), Summary: n.Summary, Why: m.agentWhyLocked(n, vis), Contexts: m.agentContextsLocked(n, vis),
		Versions: []RelItem{}, Derived: []RelItem{}, CoUsed: []RelItem{}, Similar: []RelItem{}, Linked: []RelItem{}}
	if r.Contexts == nil {
		r.Contexts = []Context{}
	}
	seen := map[string]bool{}
	for _, e := range m.g.edgesOf(n.ID, EdgeVersionOf, EdgeDerived, EdgeCoUsed, EdgeSimilar, EdgeLinked) {
		o := m.g.Nodes[e.Other(n.ID)]
		if o == nil || o.Gone != 0 || o.Kind != KindFile || (vis != nil && !vis(o.Path)) {
			continue
		}
		it := RelItem{ID: o.ID, Path: o.Path, Name: o.Name, Weight: round3(e.Weight), Why: m.whyEdgeLocked(e, n.ID)}
		key := e.Kind + o.ID
		if seen[key] {
			continue
		}
		seen[key] = true
		switch e.Kind {
		case EdgeVersionOf:
			r.Versions = append(r.Versions, it)
		case EdgeDerived:
			r.Derived = append(r.Derived, it)
		case EdgeCoUsed:
			r.CoUsed = append(r.CoUsed, it)
		case EdgeSimilar:
			r.Similar = append(r.Similar, it)
		case EdgeLinked:
			r.Linked = append(r.Linked, it)
		}
	}
	if g := m.versionGroupLocked(n); len(g) > 1 {
		for _, o := range g {
			if o.ID != n.ID && !seen[EdgeVersionOf+o.ID] && (vis == nil || vis(o.Path)) {
				r.Versions = append(r.Versions, RelItem{ID: o.ID, Path: o.Path, Name: o.Name, Weight: 0.9,
					Why: "same name “" + versionStem(o.Name) + "” in " + filepath.Base(filepath.Dir(o.Path))})
			}
		}
	}
	return r, nil
}

// AgentChanges is Changes for a scoped client: the visibility filter comes
// first, the limit after it, and the previous location of a move is dropped
// when the client cannot see it.
func (m *Mind) AgentChanges(sinceMs int64, limit int, vis Visible) []Change {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := []Change{}
	for _, c := range m.changes {
		if c.Time <= sinceMs || (vis != nil && !vis(c.Path)) {
			continue
		}
		if c.From != "" && vis != nil && !vis(c.From) {
			c.From = ""
		}
		c.ID = ""
		out = append(out, c)
	}
	if len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out
}

// AgentProposalShown reports whether an agent may see proposal p: every
// target (file, or entity/cluster with a visible member), the destination
// and every path must be shown. Proposals made by the folder learner and
// proposals without any target (unless an agent made them) are not shown.
func (m *Mind) AgentProposalShown(p Proposal, vis Visible) bool {
	if vis == nil {
		return true
	}
	if p.Kind == PropWatchFolder || p.Folder != "" {
		return false
	}
	if len(p.Targets) == 0 && !strings.HasPrefix(p.CreatedBy, "agent") {
		return false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, t := range p.Targets {
		n := m.resolveTargetLocked(t)
		if !m.agentShownLocked(n, vis) {
			return false
		}
	}
	if p.To != "" {
		if n := m.resolveTargetLocked(p.To); n == nil || !m.agentShownLocked(n, vis) {
			return false
		}
	}
	if p.Entity != nil && p.Entity.ID != "" {
		if n := m.g.Nodes[p.Entity.ID]; n == nil || !m.agentShownLocked(n, vis) {
			return false
		}
	}
	for _, x := range append([]string{p.Dest}, p.Paths...) {
		if x != "" && !vis(x) {
			return false
		}
	}
	return true
}

// ------------------------------------------------------------- packs

// AgentPackNames lists the packs an agent may see: every file listed in the
// pack is visible now.
func (m *Mind) AgentPackNames(vis Visible) []string {
	out := []string{}
	for _, p := range m.Packs() {
		if m.AgentPackShown(p.Name, vis) {
			out = append(out, p.Name)
		}
	}
	return out
}

// AgentPackShown reports whether the pack called name lists only files the
// client can see (a pack that cannot be read is not shown).
func (m *Mind) AgentPackShown(name string, vis Visible) bool {
	files, err := m.PackFiles(name)
	if err != nil {
		return false
	}
	if vis == nil {
		return true
	}
	for _, f := range files {
		if !vis(f) {
			return false
		}
	}
	return true
}

// AgentPackMarkdown renders the pack for an agent from its context.json,
// without the "why" lines (they may mention files outside the pack).
func (m *Mind) AgentPackMarkdown(name string, vis Visible) (string, error) {
	if !m.AgentPackShown(name, vis) {
		return "", ErrNotFound
	}
	b, err := os.ReadFile(filepath.Join(m.GetSettings().PackDir, name, "context.json"))
	if err != nil {
		return "", ErrNotFound
	}
	var pj PackJSON
	if json.Unmarshal(b, &pj) != nil {
		return "", ErrNotFound
	}
	for i := range pj.Files {
		pj.Files[i].Why = ""
		pj.Files[i].PackPath = ""
	}
	return renderContextMD(pj, m.now(), m.opts.Home), nil
}

// AgentMakePack makes a reference pack for an agent: CONTEXT.md and
// context.json only (never copies or links), restricted to visible files,
// with the "why" lines removed and a name that does not come from hidden
// files. The folder it writes is returned in PackResult.Path.
func (m *Mind) AgentMakePack(req PackRequest, vis Visible) (PackResult, error) {
	req.Mode, req.DryRun = "none", false
	if strings.TrimSpace(req.Name) == "" && (req.Entity != "" || req.Cluster != "") {
		id := req.Entity
		if req.Cluster != "" {
			id = req.Cluster
		}
		if ref, ok := m.P1Lookup(id); ok && ref.Shown(vis) {
			if l, ok := m.AgentLabel(ref.ID, vis); ok {
				req.Name = l
			}
		}
	}
	res, err := m.MakePack(req, vis)
	if err != nil || res.Path == "" {
		return res, err
	}
	jp := filepath.Join(res.Path, "context.json")
	b, rerr := os.ReadFile(jp)
	var pj PackJSON
	if rerr != nil || json.Unmarshal(b, &pj) != nil {
		return res, err
	}
	for i := range pj.Files {
		pj.Files[i].Why = ""
	}
	if req.Entity != "" || req.Cluster != "" {
		pj.Name = res.Name
	}
	md := renderContextMD(pj, m.now(), m.opts.Home)
	nb, _ := json.MarshalIndent(pj, "", "  ")
	for _, f := range []struct {
		name string
		data []byte
	}{{"context.json", append(nb, '\n')}, {"CONTEXT.md", []byte(md)}} {
		p := filepath.Join(res.Path, f.name)
		os.Remove(p)
		if werr := os.WriteFile(p, f.data, 0o444); werr != nil {
			return res, werr
		}
	}
	res.Markdown = md
	return res, nil
}
