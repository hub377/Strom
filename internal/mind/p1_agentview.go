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
//     recomputed from the visible ones, aliases are never given out, and
//     a renamed entity has the agent id of p1_agentids.go);
//   - edge: both ends shown; evidence and "why" texts are rebuilt so that
//     they never name a file the client cannot see.
//
// A hidden id and an unknown id are the same answer (ErrNotFound).

import (
	"encoding/json"
	"math"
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
	// agent are the member paths that count for a scoped client (no link
	// made from a "where from"); for a person, thread or meeting from local
	// connections conn is set and connFiles are its connection files: it is
	// shown only through one of them (p1_agentconn.go).
	agent     []string
	conn      bool
	connFiles []string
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
	if r.conn {
		for _, p := range r.connFiles {
			if vis(p) {
				return true
			}
		}
		return false
	}
	for _, p := range r.agent {
		if vis(p) {
			return true
		}
	}
	return false
}

// VisibleMembers returns the member paths a client may see.
func (r P1Ref) VisibleMembers(vis Visible) []string {
	out := []string{}
	if vis == nil {
		return append(out, r.Members...)
	}
	if !r.Shown(vis) {
		return out
	}
	for _, p := range r.agent {
		if vis(p) {
			out = append(out, p)
		}
	}
	return out
}

// P1Lookup resolves what an agent sent (agentRefLocked: an agent id, an
// absolute path or the current name of an entity; never an alias) without
// changing anything.
func (m *Mind) P1Lookup(t string) (P1Ref, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	n, byID := m.agentByIDLocked(t)
	if !byID {
		n = m.agentRefLocked(t)
	}
	if n == nil || n.Gone != 0 {
		return P1Ref{}, false
	}
	return m.p1RefLocked(n, byID), true
}

// P1LookupEngine is P1Lookup for a reference the engine made (an engine id,
// an absolute path or a current name), such as the entities a question was
// turned into.
func (m *Mind) P1LookupEngine(t string) (P1Ref, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	n := m.resolveNameLocked(t)
	if n == nil || n.Gone != 0 {
		return P1Ref{}, false
	}
	_, byID := m.g.Nodes[t]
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
		r.conn = isConnEntity(n)
		for _, e := range m.g.edgesOf(n.ID, EdgeAbout, EdgeBelongs) {
			f := m.g.Nodes[e.From]
			if e.To != n.ID || f == nil || f.Kind != KindFile || f.Gone != 0 || whereFromLink(e, f) {
				continue
			}
			r.agent = append(r.agent, f.Path)
			if r.conn && connFileLink(e, f) {
				r.connFiles = append(r.connFiles, f.Path)
			}
		}
		sort.Strings(r.agent)
	default:
		r.Members = []string{n.Path}
		r.agent = r.Members
	}
	return r
}

// resolveNameLocked is resolveTargetLocked without entity aliases: an
// alias may be an earlier name that came from files an agent cannot see.
func (m *Mind) resolveNameLocked(t string) *Node {
	if n := m.g.Nodes[t]; n != nil {
		return n
	}
	if filepath.IsAbs(t) {
		return m.g.byPathNode(filepath.Clean(t))
	}
	return m.g.lookupEntityName(t)
}

// agentResolveLocked resolves what a client sent: for a scoped client (vis
// set) an agent id, a path or a current name (agentRefLocked).
func (m *Mind) agentResolveLocked(t string, vis Visible) *Node {
	if vis == nil {
		return m.resolveTargetLocked(t)
	}
	return m.agentRefLocked(t)
}

// storedRefLocked resolves a reference the engine stored (the targets and
// the destination of a proposal): for a scoped client never by an alias.
func (m *Mind) storedRefLocked(t string, vis Visible) *Node {
	if vis == nil {
		return m.resolveTargetLocked(t)
	}
	return m.resolveNameLocked(t)
}

// entityForLocked is lookupEntity for an entity the engine names (an engine
// id or a name, such as the entities a question was turned into): for a
// scoped client never by an alias. What a client sent goes through
// agentEntityLocked.
func (m *Mind) entityForLocked(nameOrID string, vis Visible) *Node {
	if vis == nil {
		return m.g.lookupEntity(nameOrID)
	}
	return m.g.lookupEntityName(nameOrID)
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
// recomputed from the visible members, unless it is the user's label and
// every member is visible. A machine label is always recomputed: it is
// made from entity names when the clusters are made, and it would keep the
// earlier name of an entity renamed since.
func (m *Mind) agentLabelLocked(n *Node, vis Visible) string {
	if vis == nil || (n.Kind != KindCluster && !isConnEntity(n)) {
		return n.DisplayName()
	}
	if n.Kind != KindCluster {
		return m.agentEntityNameLocked(n, vis) // made from its visible connection files
	}
	seen := m.filesV(n.ID, 0, vis)
	if n.UserLabel && len(seen) == len(m.g.filesOf(n.ID, 0)) {
		return n.DisplayName()
	}
	return m.labelForFilesV(seen, vis)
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
	b := Brief{ID: m.idForLocked(n.ID, vis), Kind: n.Kind, Type: n.Type, Name: n.DisplayName(), Path: n.Path}
	if n.Kind == KindEntity || n.Kind == KindCluster {
		b.Name = m.agentLabelLocked(n, vis)
		b.Count = len(m.filesV(n.ID, 0, vis))
	}
	return b
}

func (m *Mind) agentNodeCopyLocked(n *Node, vis Visible) Node {
	c := cloneNode(n)
	c.Toks = nil
	c.ID = m.idForLocked(n.ID, vis)
	if vis != nil {
		// a file saved from a mail names the sender in its "where from";
		// addresses and message ids of a mail are not given out either
		// (p1_agentconn.go)
		c.WhereFroms = nil
		if c.Conn != nil {
			c.Conn.From, c.Conn.Name, c.Conn.MsgID, c.Conn.Refs = "", "", "", nil
		}
	}
	if n.Kind == KindEntity || n.Kind == KindCluster {
		c.Aliases, c.Frozen = nil, nil
		c.People, c.Place = nil, "" // attendees and place may come from files agents cannot see
		c.Name = m.agentLabelLocked(n, vis)
		if isConnEntity(n) {
			v := m.connAgentLocked(n, vis)
			c.When, c.Until = v.when, v.until
		}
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
		return o, e.From == n.ID && m.agentShownLocked(o, vis) && (vis == nil || !whereFromLink(e, n))
	case aggN: // aggregate → member file
		return o, vis == nil || vis(o.Path) && !whereFromLink(e, o)
	}
	return o, vis == nil || vis(o.Path)
}

// agentWhyEdgeLocked explains e (seen from node id) without naming anything
// that is not shown.
func (m *Mind) agentWhyEdgeLocked(e *Edge, id string, vis Visible) string {
	if f, t := m.g.Nodes[e.From], m.g.Nodes[e.To]; vis != nil && e.Kind == EdgeAbout && isConnEntity(t) {
		return m.agentConnWhyLocked(e, f, t, vis)
	}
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
		if o == nil || o.Hidden || !m.agentShownLocked(o, vis) || vis != nil && whereFromLink(e, n) {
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
	n := m.agentResolveLocked(idOrPath, vis)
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
		nv.Edges = append(nv.Edges, EdgeView{Kind: e.Kind, From: m.idForLocked(e.From, vis), To: m.idForLocked(e.To, vis), Other: m.agentBriefLocked(o, vis), Outgoing: e.From == n.ID,
			Weight: round3(e.Weight), Source: e.Source, Label: e.Label, Count: e.Count, Updated: e.Updated,
			Why: m.agentWhyEdgeLocked(e, persp, vis), Evidence: agentEvidence(e, vis != nil && (isConnEntity(o) || isConnEntity(n)))})
	}
	return nv, nil
}

// AgentExplain is Explain for a scoped client.
func (m *Mind) AgentExplain(idOrPath string, vis Visible) (Explanation, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	n := m.agentResolveLocked(idOrPath, vis)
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
	n := m.agentResolveLocked(idOrPath, vis)
	c := m.agentResolveLocked(context, vis)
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
	n := m.agentResolveLocked(idOrPath, vis)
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
// proposals without any target (unless an agent made them) are not shown,
// nor are a name the gardener, a model or the user wrote (a new file name
// or a new entity: it may come from files the agent cannot see, and it is
// the proposal itself) and a link, topic or place that the rules made from
// files the agent cannot see (agentRulesViewLocked).
func (m *Mind) AgentProposalShown(p Proposal, vis Visible) bool {
	if vis == nil {
		return true
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, ok := m.agentProposalShownLocked(&p, vis, func(n *Node) string { return m.agentLabelLocked(n, vis) })
	return ok
}

// agentProposalShownLocked is AgentProposalShown (vis set); it also returns
// what the rules would say from the visible files alone.
func (m *Mind) agentProposalShownLocked(p *Proposal, vis Visible, label func(*Node) string) (agentRulesView, bool) {
	if p.Kind == PropWatchFolder || p.Folder != "" {
		return agentRulesView{}, false
	}
	if len(p.Targets) == 0 && !strings.HasPrefix(p.CreatedBy, "agent") {
		return agentRulesView{}, false
	}
	for _, t := range p.Targets {
		n := m.storedRefLocked(t, vis)
		if !m.agentShownLocked(n, vis) {
			return agentRulesView{}, false
		}
	}
	if p.To != "" {
		if n := m.storedRefLocked(p.To, vis); n == nil || !m.agentShownLocked(n, vis) {
			return agentRulesView{}, false
		}
	}
	if p.Entity != nil && p.Entity.ID != "" {
		if n := m.g.Nodes[p.Entity.ID]; n == nil || !m.agentShownLocked(n, vis) {
			return agentRulesView{}, false
		}
	}
	for _, x := range append([]string{p.Dest}, p.Paths...) {
		if x != "" && !vis(x) {
			return agentRulesView{}, false
		}
	}
	if !agentOwnWords(p.CreatedBy) && (p.NewName != "" || p.Entity != nil && p.Entity.ID == "") {
		return agentRulesView{}, false
	}
	return m.agentRulesViewLocked(p, vis, label)
}

// agentRulesView is what the rules say about a proposal from the files an
// agent can see (set false: the proposal is not one they recompute).
type agentRulesView struct {
	set        bool
	evidence   []string
	confidence float64
	label      string // a cluster's label, when the rules named one
}

// agentRulesViewLocked works out again, from the files vis shows, the
// evidence and the confidence of a proposal the rules made from related
// files, and false when those files alone would not make it: a link
// (genLinksLocked: at least 2 related files about the entity or cluster),
// a new topic (genEntitiesLocked: its targets) or a place
// (placeCandidateLocked: the files and entities that vote for the folder).
// The stored evidence names related files wherever they are, and the stored
// confidence counts them. The label and the evidence of a new cluster
// (genClustersLocked) are worked out again from its visible files, with
// entities by their current names: the stored ones keep the names entities
// had when the proposal was made.
func (m *Mind) agentRulesViewLocked(p *Proposal, vis Visible, label func(*Node) string) (agentRulesView, bool) {
	var v agentRulesView
	switch {
	case p.CreatedBy == "rules" && p.Kind == PropLink:
		ev, base, n := m.agentLinkSupportLocked(p, vis, label)
		if n < 2 {
			return v, false
		}
		v = agentRulesView{true, ev, m.adjustLocked(p.Kind, p.Features, base), ""}
	case p.CreatedBy == "rules" && p.Kind == PropEntity && p.Entity != nil:
		files := m.agentFilesLocked(p.Targets, vis)
		folders := map[string]bool{}
		for _, id := range files {
			folders[m.parentOf(id)] = true
		}
		ev, nameOnly := m.topicEvidenceLocked(p.Entity.Name, Fold(p.Entity.Name), files, label, vis)
		c := m.adjustLocked(p.Kind, p.Features, math.Min(0.85, 0.45+0.03*float64(len(files))+0.05*float64(len(folders))))
		if nameOnly {
			c = math.Min(c, NameOnlyConfidenceCap)
		}
		v = agentRulesView{true, ev, c, ""}
	case (p.CreatedBy == "rules" || p.CreatedBy == "rule") && p.Kind == PropPlace && len(p.Targets) == 1:
		n := m.g.Nodes[p.Targets[0]]
		minVote := 0.6 // genPlacesLocked; placeFor (a watch folder's rule) asks 0.5
		if p.CreatedBy == "rule" {
			minVote = 0.5
		}
		var pc *Proposal
		if n != nil {
			pc = m.placeCandidateLocked(n, m.GetSettings(), minVote, vis)
		}
		if pc == nil || pc.Dest != p.Dest {
			return v, false
		}
		c := m.adjustLocked(p.Kind, p.Features, pc.Confidence)
		if pc.confCap > 0 {
			c = math.Min(c, pc.confCap)
		}
		v = agentRulesView{true, pc.Evidence, c, ""}
	case p.CreatedBy == "rules" && p.Kind == PropCluster:
		// the label and the evidence name entities as they were called when
		// the proposal was made (genClustersLocked)
		ev, _ := m.clusterEvidenceV(m.agentFilesLocked(p.Targets, vis), vis)
		v = agentRulesView{true, ev, p.Confidence, m.agentClusterLabelLocked(p, vis)}
	}
	if v.set && v.evidence == nil {
		v.evidence = []string{}
	}
	return v, true
}

// AgentProposal is the copy of p an agent may read (false when it may not
// see p, AgentProposalShown). The engine stores proposals as the user sees
// them; for an agent every text is written again from what the agent sees,
// or left out:
//   - the title is the engine's, with clusters named by their agent label
//     (a label made from hidden members, or the user's label of a cluster
//     with hidden members, is never shown);
//   - a result that names a label or an earlier name the agent may not read
//     is written again (accepted link or cluster) or left out, and so is a
//     detail or an evidence line of the rules that names one (the rules
//     write names as they are when the proposal is made); an agent's own
//     detail and evidence are given back as written, never checked against
//     names it may not read (what is left out would tell it which they are);
//   - targets, destination and entity name entities by the ids agents know
//     them by (agentIDLocked);
//   - the evidence and the confidence of a rule-made link, topic or place
//     (they name and count related files wherever these are) are computed
//     again from the files the agent can see (agentRulesViewLocked);
//   - detail and evidence that the gardener, a model or the user wrote are
//     left out, and so is a cluster label they chose: they may come from
//     files the agent cannot see (the gardener reads Local folders). Other
//     texts of the rules name only the targets, the destination folder's
//     files and entity names; an agent's texts are its own;
//   - the undo snapshot (names, labels and aliases before and after an
//     accept), file stamps, signature and features are internal.
func (m *Mind) AgentProposal(p Proposal, vis Visible) (Proposal, bool) {
	if vis == nil {
		return p, true
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	// a cluster's agent label reads every member: work it out once
	labels := map[string]string{}
	label := func(n *Node) string {
		l, ok := labels[n.ID]
		if !ok {
			l = m.agentLabelLocked(n, vis)
			labels[n.ID] = l
		}
		return l
	}
	rv, ok := m.agentProposalShownLocked(&p, vis, label)
	if !ok {
		return Proposal{}, false
	}
	c := cloneProposal(&p)
	c.Features, c.Sig, c.Undo, c.Verify = nil, "", nil, nil
	if c.Evidence == nil {
		c.Evidence = []string{}
	}
	hidden := m.agentHiddenNamesLocked(&p, label)
	if rv.set {
		// the rules name related files and count files the agent cannot see
		c.Evidence, c.Confidence = rv.evidence, rv.confidence
		if rv.label != "" {
			c.Label = rv.label
		}
	}
	if !agentOwnWords(p.CreatedBy) {
		c.Detail, c.Evidence = "", []string{}
		if c.Entity != nil && c.Entity.ID != "" {
			if n := m.g.Nodes[c.Entity.ID]; n != nil {
				c.Entity.Name = label(n)
			}
		}
		if c.Kind == PropCluster && c.Label != "" {
			hidden = append(hidden, c.Label)
			c.Label = m.agentClusterLabelLocked(&c, vis)
		}
	}
	// the rules write names as they are when the proposal is made (a merge's
	// evidence names both entities): a text that names one the agent may not
	// read any more, such as the earlier name of an entity the user renamed,
	// is left out. An agent's own texts are given back as written: it wrote
	// them, and a text left out would tell it that a name it guessed is an
	// earlier name or a label of what the proposal points at.
	if !IsAgentSource(p.CreatedBy) {
		if containsAnyFold(c.Detail, hidden) {
			c.Detail = ""
		}
		ev := []string{}
		for _, e := range c.Evidence {
			if !containsAnyFold(e, hidden) {
				ev = append(ev, e)
			}
		}
		c.Evidence = ev
	}
	c.Title = m.titleLocked(&c, label)
	if containsAnyFold(c.Result, hidden) {
		c.Result = ""
		if p.Status == StatusAccepted && (p.Undo == nil || p.Undo.Undone == 0) {
			if n := m.g.Nodes[c.To]; n != nil && c.Kind == PropLink {
				c.Result = sprintf("Linked %d file(s) to %s", len(c.Targets), label(n))
			} else if c.Kind == PropCluster {
				l := c.Label
				if n := m.g.Nodes[c.To]; l == "" && n != nil {
					l = label(n)
				}
				c.Result = sprintf("Confirmed “%s”", l)
			}
		}
	}
	// entities by the ids agents know them by (an engine id may spell an
	// earlier name); the texts above are left as they were written
	c.Targets, c.To = m.idsForLocked(c.Targets, vis), m.idForLocked(c.To, vis)
	if c.Entity != nil && c.Entity.ID != "" {
		c.Entity.ID = m.idForLocked(c.Entity.ID, vis)
	}
	return c, true
}

// agentOwnWords: the free texts of a proposal by createdBy describe only
// what the proposal is about, or what the agent itself knows.
func agentOwnWords(createdBy string) bool {
	return createdBy == "rules" || createdBy == "rule" || IsAgentSource(createdBy)
}

// agentHiddenNamesLocked are the names of the entities and clusters p refers
// to that an agent may not read (label gives the one it sees): a label it
// sees in another form, earlier names and aliases, and those kept in the
// undo snapshot.
func (m *Mind) agentHiddenNamesLocked(p *Proposal, agentLabel func(*Node) string) []string {
	var out []string
	add := func(shown string, names ...string) {
		for _, s := range names {
			if s != "" && !strings.EqualFold(s, shown) {
				out = append(out, s)
			}
		}
	}
	label := func(id string) string {
		if n := m.g.Nodes[id]; n != nil && (n.Kind == KindEntity || n.Kind == KindCluster) {
			return agentLabel(n)
		}
		return ""
	}
	ids := append([]string{p.To}, p.Targets...)
	if p.Entity != nil {
		ids = append(ids, p.Entity.ID)
	}
	for _, id := range ids {
		if n := m.g.Nodes[id]; n != nil && (n.Kind == KindEntity || n.Kind == KindCluster) {
			l := label(id)
			add(l, n.DisplayName(), n.Name, n.Label)
			add(l, n.Aliases...)
		}
	}
	if u := p.Undo; u != nil {
		l := label(u.Node)
		for _, st := range []*NodeState{u.Before, u.After} {
			if st != nil {
				add(l, st.Name, st.Label)
				add(l, st.Aliases...)
			}
		}
		l = label(u.Keep)
		add(l, u.KeepAliases...)
		for _, me := range u.Merged {
			add(l, me.Node.Name)
			add(l, me.Node.Aliases...)
		}
	}
	return out
}

// agentClusterLabelLocked names the cluster of a cluster proposal for an
// agent: the agent label of the existing cluster, else a label made from
// the visible files.
func (m *Mind) agentClusterLabelLocked(p *Proposal, vis Visible) string {
	if n := m.g.Nodes[p.To]; n != nil && n.Kind == KindCluster {
		return m.agentLabelLocked(n, vis)
	}
	return m.labelForFilesV(m.agentFilesLocked(p.Targets, vis), vis)
}

// agentFilesLocked are the ids of the live files among ids that vis shows.
func (m *Mind) agentFilesLocked(ids []string, vis Visible) []string {
	var out []string
	for _, id := range ids {
		if n := m.g.Nodes[id]; n != nil && n.Kind == KindFile && n.Gone == 0 && vis(n.Path) {
			out = append(out, id)
		}
	}
	return out
}

// agentLinkSupportLocked is what supports a rule-made link
// (genLinksLocked) as an agent may see it: the related files of the target
// (similar, used together, versions, linked) that the agent can see and that
// are about the entity or cluster. It returns the evidence (at most 3
// lines, named with label), the confidence the rules give from these files
// alone (before learning adjusts it) and their number (the rules need 2).
func (m *Mind) agentLinkSupportLocked(p *Proposal, vis Visible, label func(*Node) string) (ev []string, base float64, n int) {
	ev = []string{}
	if len(p.Targets) == 0 {
		return ev, 0, 0
	}
	f, to := m.g.Nodes[p.Targets[0]], m.g.Nodes[p.To]
	if f == nil || to == nil {
		return ev, 0, 0
	}
	nbrs, seen := 0, map[string]bool{}
	for _, e := range m.g.edgesOf(f.ID, EdgeSimilar, EdgeCoUsed, EdgeVersionOf, EdgeLinked) {
		o := m.g.Nodes[e.Other(f.ID)]
		if o == nil || o.Path == "" || !vis(o.Path) {
			continue // a related file the agent cannot see does not count
		}
		nbrs++
		if o.Gone != 0 || o.Kind != KindFile {
			continue
		}
		if a := m.g.edge(EdgeAbout, o.ID, to.ID); a == nil || a.Weight < 0.5 || whereFromLink(a, o) {
			continue
		}
		n++ // counted per relation, as the rules do
		if !seen[o.ID] && len(ev) < 3 {
			seen[o.ID] = true
			ev = append(ev, sprintf("related file “%s” is about %s", o.Name, label(to)))
		}
	}
	if n == 0 {
		return ev, 0, 0
	}
	return ev, math.Min(0.9, 0.4+0.4*float64(n)/float64(nbrs)+0.05*float64(n)), n
}

func containsAnyFold(s string, subs []string) bool {
	ls := strings.ToLower(s)
	for _, x := range subs {
		if x != "" && strings.Contains(ls, strings.ToLower(x)) {
			return true
		}
	}
	return false
}

// ------------------------------------------------------------- packs

// AgentPackNames lists the packs an agent may see: the pack lists files and
// every one of them is visible now.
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
// client can see (a pack that cannot be read is not shown). A pack that
// lists no file is not shown either: its name and purpose come from what
// the user selected (a folder is skipped, not expanded), which may be a
// folder the client cannot see.
func (m *Mind) AgentPackShown(name string, vis Visible) bool {
	files, err := m.PackFiles(name)
	if err != nil {
		return false
	}
	if vis == nil {
		return true
	}
	if len(files) == 0 {
		return false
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
	m.agentPackEntities(pj.Files, vis)
	return renderContextMD(pj, m.now(), m.opts.Home), nil
}

// agentPackEntities writes the entities of each pack file again from the
// graph as vis shows them: the stored ones are what the owner saw when the
// pack was made (people and threads from a file's "where from", names
// from contact cards the agent cannot see, people named by an address).
func (m *Mind) agentPackEntities(files []PackFile, vis Visible) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for i := range files {
		files[i].Entities = []EntityRef{}
		n := m.g.byPathNode(files[i].Path)
		if n == nil || n.Kind != KindFile || vis != nil && !vis(n.Path) {
			continue
		}
		for _, e := range m.g.edgesOf(n.ID, EdgeAbout) {
			if en := m.g.Nodes[e.To]; en != nil && e.From == n.ID && en.Type != TypeDoctype && m.agentLinkShownLocked(e, n, en, vis) {
				files[i].Entities = append(files[i].Entities, EntityRef{Name: m.agentEntityNameLocked(en, vis), Type: en.Type})
			}
		}
	}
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
