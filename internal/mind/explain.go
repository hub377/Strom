package mind

// Explanations (§19.4 "Why is this here?").

import (
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Brief identifies a node in API responses.
type Brief struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Type  string `json:"type,omitempty"`
	Name  string `json:"name"`
	Path  string `json:"path,omitempty"`
	Count int    `json:"count,omitempty"`
	// Location: where a cluster's files live (entity pages; locality.go).
	Location *LocInfo `json:"location,omitempty"`
}

func (m *Mind) briefLocked(n *Node) Brief {
	b := Brief{ID: n.ID, Kind: n.Kind, Type: n.Type, Name: n.DisplayName(), Path: n.Path}
	if n.Kind == KindEntity || n.Kind == KindCluster {
		b.Count = len(m.g.filesOf(n.ID, 0))
	}
	return b
}

// EdgeView is an edge as seen from one node.
type EdgeView struct {
	Kind     string     `json:"kind"`
	From     string     `json:"from"`
	To       string     `json:"to"`
	Other    Brief      `json:"other"`
	Outgoing bool       `json:"outgoing"`
	Weight   float64    `json:"weight"`
	Source   string     `json:"source"`
	Label    string     `json:"label,omitempty"`
	Count    int        `json:"count,omitempty"`
	Updated  int64      `json:"updated"`
	Why      string     `json:"why"`
	Evidence []Evidence `json:"evidence,omitempty"`
}

// acceptedOnLocked returns the date ("2 Nov") of the latest accepted
// proposal of kind that pointed to the same target, or "".
func (m *Mind) acceptedOnLocked(kind, to string) string {
	var best int64
	for _, p := range m.props {
		if p.Status != StatusAccepted || p.Kind != kind {
			continue
		}
		hit := p.To == to
		if !hit && p.Entity != nil {
			if e := m.g.lookupEntity(p.Entity.Name); e != nil && e.ID == to {
				hit = true
			}
		}
		if hit && p.Decided > best {
			best = p.Decided
		}
	}
	if best == 0 {
		return ""
	}
	return time.UnixMilli(best).Format("2 Jan")
}

func nameOf(n *Node) string {
	if n == nil {
		return "?"
	}
	return n.DisplayName()
}

// whyEdgeLocked explains e as seen from node id.
func (m *Mind) whyEdgeLocked(e *Edge, id string) string {
	g := m.g
	other := g.Nodes[e.Other(id)]
	out := e.From == id
	var parts []string
	evTexts := func(skip ...string) {
		for _, ev := range e.Evidence {
			skipIt := false
			for _, s := range skip {
				if ev.Kind == s {
					skipIt = true
				}
			}
			if !skipIt && ev.Text != "" && !containsFold(parts, ev.Text) {
				parts = append(parts, ev.Text)
			}
		}
	}
	switch e.Kind {
	case EdgeIn:
		if out {
			parts = append(parts, "in folder “"+nameOf(other)+"”")
		} else {
			parts = append(parts, "contains “"+nameOf(other)+"”")
		}
	case EdgeAbout:
		if e.Source == SrcUser {
			found := false
			for _, ev := range e.Evidence {
				if ev.Kind == EvAccepted || ev.Kind == EvUser {
					parts = append(parts, ev.Text)
					found = true
				}
			}
			if !found {
				parts = append(parts, "you linked it")
			}
		} else {
			evTexts()
		}
		if len(parts) == 0 {
			parts = append(parts, "about "+nameOf(other))
		}
		to := e.To
		if d := m.acceptedOnLocked(PropLink, to); d != "" && e.Source != SrcUser {
			parts = append(parts, "you accepted a similar link on "+d)
		}
	case EdgeBelongs:
		c := g.Nodes[e.To]
		f := g.Nodes[e.From]
		parts = append(parts, "member of “"+nameOf(c)+"”")
		if c != nil && f != nil {
			parts = append(parts, m.belongsReasonsLocked(f, c)...)
		}
		if e.Source == SrcUser {
			parts = append(parts, "you confirmed it")
		}
	case EdgeCoUsed:
		n := e.Count
		if n < 1 {
			n = 1
		}
		parts = append(parts, sprintf("opened together with “%s” %d×", nameOf(other), n))
	case EdgeSimilar:
		parts = append(parts, sprintf("similar to “%s” (%d %%)", nameOf(other), int(e.Weight*100+0.5)))
	case EdgeVersionOf:
		if out {
			parts = append(parts, "older version of “"+nameOf(other)+"”")
		} else {
			parts = append(parts, "newer version of “"+nameOf(other)+"”")
		}
	case EdgeDerived:
		if out {
			evTexts()
			if len(parts) == 0 {
				parts = append(parts, "made from “"+nameOf(other)+"”")
			}
		} else {
			parts = append(parts, "“"+nameOf(other)+"” was made from it")
		}
	case EdgeLinked:
		l := "you linked it"
		if e.Label != "" {
			l += ": " + e.Label
		}
		parts = append(parts, l+" (“"+nameOf(other)+"”)")
	case EdgeMovedLike:
		n := e.Count
		if n < 1 {
			n = 1
		}
		parts = append(parts, sprintf("files moved between “%s” and “%s” %d×", nameOf(g.Nodes[e.From]), nameOf(g.Nodes[e.To]), n))
	default:
		evTexts()
	}
	return strings.Join(parts, " · ")
}

// belongsReasonsLocked: shared entities and direct relations with other
// cluster members.
func (m *Mind) belongsReasonsLocked(f, c *Node) []string {
	g := m.g
	members := g.filesOf(c.ID, 0)
	set := map[string]bool{}
	for _, x := range members {
		set[x] = true
	}
	var out []string
	top := m.topEntitiesLocked(members, 4)
	mine := map[string]bool{}
	for _, e := range g.edgesOf(f.ID, EdgeAbout) {
		if e.From == f.ID {
			mine[e.To] = true
		}
	}
	for _, t := range top {
		en := g.Nodes[t.id]
		if en == nil || !mine[t.id] || en.Type == TypeDoctype || t.n < 2 {
			continue
		}
		label := en.Name
		if en.Type == TypeProject && codeRe.MatchString(" "+en.Name+" ") {
			out = append(out, sprintf("same project code %s as %d other files", en.Name, t.n-1))
		} else {
			out = append(out, sprintf("about %s like %d other files", label, t.n-1))
		}
		if len(out) >= 2 {
			break
		}
	}
	for _, e := range g.edgesOf(f.ID, EdgeCoUsed, EdgeSimilar, EdgeVersionOf, EdgeDerived, EdgeLinked) {
		if !set[e.Other(f.ID)] {
			continue
		}
		out = append(out, m.whyEdgeLocked(e, f.ID))
		break
	}
	return out
}

// Context is one meaning context of a file (entity or cluster) with why.
type Context struct {
	Brief
	Weight float64 `json:"weight"`
	Source string  `json:"source"`
	Why    string  `json:"why"`
}

// Explanation answers "Why is this here?" for a file.
type Explanation struct {
	Node     Brief     `json:"node"`
	Why      string    `json:"why"`
	Contexts []Context `json:"contexts"`
}

func (m *Mind) contextsLocked(n *Node) []Context {
	var out []Context
	for _, e := range m.g.edgesOf(n.ID, EdgeAbout, EdgeBelongs) {
		if e.From != n.ID {
			continue
		}
		o := m.g.Nodes[e.To]
		if o == nil || o.Hidden {
			continue
		}
		out = append(out, Context{Brief: m.briefLocked(o), Weight: round3(e.Weight), Source: e.Source, Why: m.whyEdgeLocked(e, n.ID)})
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

func ctxRank(c Context) int {
	if c.Kind == KindCluster {
		return 0
	}
	return typeRank(c.Type) + 1
}

func typeRank(t string) int {
	switch t {
	case TypeCustomer:
		return 0
	case TypeProject:
		return 1
	case TypePerson:
		return 2
	case TypeTopic:
		return 3
	case TypeYear:
		return 4
	case TypeDoctype:
		return 5
	}
	return 6
}

func round3(x float64) float64 { return float64(int(x*1000+0.5)) / 1000 }

// whySummaryLocked builds the one-line "why" of a file from its strongest
// reasons.
func (m *Mind) whySummaryLocked(n *Node) string {
	var parts []string
	add := func(s string) {
		for _, p := range strings.Split(s, " · ") {
			if p != "" && !containsFold(parts, p) && len(parts) < 4 {
				parts = append(parts, p)
			}
		}
	}
	for _, c := range m.contextsLocked(n) {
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
		add(m.whyEdgeLocked(e, n.ID))
	}
	if len(parts) == 0 {
		if p := m.g.Nodes[m.parentOf(n.ID)]; p != nil {
			return "in folder “" + p.Name + "”"
		}
		return ""
	}
	return strings.Join(parts, " · ")
}

// Explain returns the explanation for a node id or path.
func (m *Mind) Explain(idOrPath string) (Explanation, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	n := m.resolveTargetLocked(idOrPath)
	if n == nil {
		return Explanation{}, ErrNotFound
	}
	return Explanation{Node: m.briefLocked(n), Why: m.whySummaryLocked(n), Contexts: m.contextsLocked(n)}, nil
}

// WhyIn explains why a file belongs to a context (entity/cluster/file).
func (m *Mind) WhyIn(idOrPath, context string) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	n := m.resolveTargetLocked(idOrPath)
	c := m.resolveTargetLocked(context)
	if n == nil || c == nil {
		return "", ErrNotFound
	}
	var parts []string
	for _, e := range m.g.edgesOf(n.ID) {
		if e.Other(n.ID) == c.ID {
			parts = append(parts, m.whyEdgeLocked(e, n.ID))
		}
	}
	if len(parts) == 0 {
		return "", ErrNotFound
	}
	return strings.Join(parts, " · "), nil
}

// NodeView is GET /api/mind/node.
type NodeView struct {
	Node  Node       `json:"node"`
	Why   string     `json:"why"`
	Edges []EdgeView `json:"edges"`
}

// NodeInfo returns a node with its edges (≤ 200, strongest first) and why.
func (m *Mind) NodeInfo(idOrPath string) (NodeView, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	n := m.resolveTargetLocked(idOrPath)
	if n == nil {
		return NodeView{}, ErrNotFound
	}
	nv := NodeView{Node: cloneNode(n), Edges: []EdgeView{}}
	nv.Node.Toks = nil
	if n.Kind == KindFile {
		nv.Why = m.whySummaryLocked(n)
	}
	for i, e := range m.g.edgesOf(n.ID) {
		if i >= 200 {
			break
		}
		o := m.g.Nodes[e.Other(n.ID)]
		if o == nil {
			continue
		}
		nv.Edges = append(nv.Edges, EdgeView{Kind: e.Kind, From: e.From, To: e.To, Other: m.briefLocked(o), Outgoing: e.From == n.ID,
			Weight: round3(e.Weight), Source: e.Source, Label: e.Label, Count: e.Count, Updated: e.Updated,
			Why: m.whyEdgeLocked(e, n.ID), Evidence: cloneEvidence(e.Evidence)})
	}
	return nv, nil
}

// RelItem is a related file.
type RelItem struct {
	ID     string  `json:"id"`
	Path   string  `json:"path"`
	Name   string  `json:"name"`
	Weight float64 `json:"weight"`
	Why    string  `json:"why"`
	Entry  any     `json:"entry,omitempty"` // filled by fsapi (same shape as /api/list entries)
}

// Related is the focus-mode panel for one file.
type Related struct {
	Node     Brief     `json:"node"`
	Summary  string    `json:"summary,omitempty"`
	Why      string    `json:"why"`
	Contexts []Context `json:"contexts"`
	Versions []RelItem `json:"versions"`
	Derived  []RelItem `json:"derived"`
	CoUsed   []RelItem `json:"coUsed"`
	Similar  []RelItem `json:"similar"`
	Linked   []RelItem `json:"linked"`
}

// RelatedTo returns the Related panel data for a path or id.
func (m *Mind) RelatedTo(idOrPath string) (Related, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	n := m.resolveTargetLocked(idOrPath)
	if n == nil {
		return Related{}, ErrNotFound
	}
	r := Related{Node: m.briefLocked(n), Summary: n.Summary, Why: m.whySummaryLocked(n), Contexts: m.contextsLocked(n),
		Versions: []RelItem{}, Derived: []RelItem{}, CoUsed: []RelItem{}, Similar: []RelItem{}, Linked: []RelItem{}}
	seen := map[string]bool{}
	for _, e := range m.g.edgesOf(n.ID, EdgeVersionOf, EdgeDerived, EdgeCoUsed, EdgeSimilar, EdgeLinked) {
		o := m.g.Nodes[e.Other(n.ID)]
		if o == nil || o.Gone != 0 || o.Kind != KindFile {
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
	// versions: the whole group, not just direct edges
	if g := m.versionGroupLocked(n); len(g) > 1 {
		for _, o := range g {
			if o.ID != n.ID && !seen[EdgeVersionOf+o.ID] {
				r.Versions = append(r.Versions, RelItem{ID: o.ID, Path: o.Path, Name: o.Name, Weight: 0.9,
					Why: "same name “" + versionStem(o.Name) + "” in " + filepath.Base(filepath.Dir(o.Path))})
			}
		}
	}
	return r, nil
}

// cloneEvidence copies an evidence list so it can leave the lock.
func cloneEvidence(ev []Evidence) []Evidence {
	if ev == nil {
		return nil
	}
	return append([]Evidence(nil), ev...)
}

// cloneNode copies a node including its slices.
func cloneNode(n *Node) Node {
	c := *n
	c.Aliases = append([]string(nil), n.Aliases...)
	c.WhereFroms = append([]string(nil), n.WhereFroms...)
	c.Toks = append([]string(nil), n.Toks...)
	c.Frozen = append([]string(nil), n.Frozen...)
	c.People = append([]string(nil), n.People...)
	if n.Conn != nil {
		cm := *n.Conn
		cm.Refs = append([]string(nil), n.Conn.Refs...)
		c.Conn = &cm
	}
	return c
}

// cloneProposal copies a proposal including its slices.
func cloneProposal(p *Proposal) Proposal {
	c := *p
	c.Targets = append([]string(nil), p.Targets...)
	c.Paths = append([]string(nil), p.Paths...)
	c.Evidence = append([]string(nil), p.Evidence...)
	c.Features = append([]string(nil), p.Features...)
	if p.Entity != nil {
		e := *p.Entity
		c.Entity = &e
	}
	return c
}
