package mind

import (
	"math"
	"sort"
	"strings"
	"sync"
	"time"
)

// Node kinds.
const (
	KindFile    = "file"
	KindFolder  = "folder"
	KindEntity  = "entity"
	KindCluster = "cluster"
)

// Entity types.
const (
	TypeCustomer = "customer"
	TypeProject  = "project"
	TypePerson   = "person"
	TypeTopic    = "topic"
	TypeYear     = "year"
	TypeDoctype  = "doctype"
	// Local connections (conn_graph.go): made from mail, calendars and
	// transcripts only, never by a model, a rule or the owner's Link
	TypeThread  = "thread"
	TypeMeeting = "meeting"
)

// EntityTypes lists the valid entity types.
var EntityTypes = []string{TypeCustomer, TypeProject, TypePerson, TypeTopic, TypeYear, TypeDoctype}

func validEntityType(t string) bool {
	for _, x := range EntityTypes {
		if x == t {
			return true
		}
	}
	return false
}

// Edge kinds.
const (
	EdgeIn        = "in"
	EdgeAbout     = "about"
	EdgeCoUsed    = "co_used"
	EdgeMovedLike = "moved_like"
	EdgeSimilar   = "similar"
	EdgeVersionOf = "version_of"
	EdgeDerived   = "derived_from"
	EdgeLinked    = "linked"
	EdgeBelongs   = "belongs"
)

// Edge sources.
const (
	SrcObserved = "observed"
	SrcInferred = "inferred"
	SrcUser     = "user"
	SrcLLM      = "llm"
)

func srcRank(s string) int {
	switch s {
	case SrcUser:
		return 3
	case SrcLLM:
		return 2
	case SrcInferred:
		return 1
	}
	return 0
}

func symmetric(kind string) bool {
	return kind == EdgeCoUsed || kind == EdgeSimilar || kind == EdgeMovedLike
}

// Node is a graph node (file, folder, entity or cluster).
type Node struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Name string `json:"name"`
	Path string `json:"path,omitempty"`

	// files and folders
	Ext        string   `json:"ext,omitempty"`
	FileKind   string   `json:"fileKind,omitempty"`
	Size       int64    `json:"size,omitempty"`
	Mtime      int64    `json:"mtime,omitempty"` // unix ms
	Summary    string   `json:"summary,omitempty"`
	Lang       string   `json:"lang,omitempty"`
	Doctype    string   `json:"doctype,omitempty"`
	LastUsed   int64    `json:"lastUsed,omitempty"` // unix ms (kMDItemLastUsedDate or Strom open)
	UseCount   int      `json:"useCount,omitempty"`
	WhereFroms []string `json:"whereFroms,omitempty"`
	Toks       []string `json:"toks,omitempty"` // candidate tokens (similarity index)
	IdxMtime   int64    `json:"idxMtime,omitempty"`
	IdxSize    int64    `json:"idxSize,omitempty"`
	IdxAt      int64    `json:"idxAt,omitempty"`
	Gone       int64    `json:"gone,omitempty"` // vanished from disk at (unix ms); purged later

	// mail, calendar, contact or transcript (conn_graph.go)
	Conn *ConnMeta `json:"conn,omitempty"`

	// entities
	Type      string   `json:"type,omitempty"`
	Aliases   []string `json:"aliases,omitempty"`
	Confirmed bool     `json:"confirmed,omitempty"`
	Origin    string   `json:"origin,omitempty"` // rules|user|llm|gardener|agent|connection
	// meetings and threads (conn_graph.go): start or latest message (unix
	// ms), end, place and the attendees' addresses
	When   int64    `json:"when,omitempty"`
	Until  int64    `json:"until,omitempty"`
	Place  string   `json:"place,omitempty"`
	People []string `json:"people,omitempty"`

	// clusters
	Label     string `json:"label,omitempty"`
	UserLabel bool   `json:"userLabel,omitempty"`
	// Loc: where the cluster's files live ("" this Mac, "cloud:<label>",
	// "network:<share>"; locality.go)
	Loc string `json:"loc,omitempty"`

	Pinned  bool     `json:"pinned,omitempty"`
	Hidden  bool     `json:"hidden,omitempty"`
	Frozen  []string `json:"frozen,omitempty"` // pinned entity: frozen child entity ids
	Created int64    `json:"created,omitempty"`
}

// DisplayName is the label shown for a node.
func (n *Node) DisplayName() string {
	if n.Kind == KindCluster && n.Label != "" {
		return n.Label
	}
	return n.Name
}

// Evidence is one reason for an edge.
type Evidence struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
	Time int64  `json:"time,omitempty"`
}

// Edge is a weighted relation.
type Edge struct {
	Kind     string     `json:"kind"`
	From     string     `json:"from"`
	To       string     `json:"to"`
	Weight   float64    `json:"weight"`
	Source   string     `json:"source"`
	Evidence []Evidence `json:"evidence,omitempty"`
	Updated  int64      `json:"updated"`
	Label    string     `json:"label,omitempty"`
	Count    int        `json:"count,omitempty"`
}

// Other returns the endpoint of e that is not id.
func (e *Edge) Other(id string) string {
	if e.From == id {
		return e.To
	}
	return e.From
}

func edgeKey(kind, from, to string) string {
	if symmetric(kind) && to < from {
		from, to = to, from
	}
	return kind + "\x00" + from + "\x00" + to
}

// Graph is the in-memory store (not safe for concurrent use; Mind locks).
type Graph struct {
	Nodes  map[string]*Node
	Edges  map[string]*Edge
	adj    map[string]map[string]struct{}
	byPath map[string]string
	alias  map[string]string // folded name/alias → entity id
	// gen counts changes of the nodes' ids, names and presence (indexNode,
	// remove, reindex): the agent ids are worked out again when it moves
	gen uint64
	// aliasGen counts changes of alias; forms (word-form phrases of the
	// names and aliases, E4) is built again when it moved (formAliases)
	aliasGen uint64
	formsMu  sync.Mutex // forms is built under Mind's read lock
	forms    map[string]formHit
	formsGen uint64
}

func newGraph() *Graph {
	return &Graph{Nodes: map[string]*Node{}, Edges: map[string]*Edge{}, adj: map[string]map[string]struct{}{},
		byPath: map[string]string{}, alias: map[string]string{}}
}

func (g *Graph) reindex() {
	g.gen++
	g.aliasGen++
	g.adj = map[string]map[string]struct{}{}
	g.byPath = map[string]string{}
	g.alias = map[string]string{}
	for _, n := range g.Nodes {
		g.indexNode(n)
	}
	for k, e := range g.Edges {
		if g.Nodes[e.From] == nil || g.Nodes[e.To] == nil {
			delete(g.Edges, k)
			continue
		}
		g.link(k, e)
	}
}

func (g *Graph) indexNode(n *Node) {
	g.gen++
	if n.Path != "" && (n.Kind == KindFile || n.Kind == KindFolder) {
		g.byPath[n.Path] = n.ID
	}
	if n.Kind == KindEntity {
		g.aliasGen++
		if n.Origin == OriginConnection {
			// people, threads and meetings from local connections are
			// found by address only: their names (a display name, a
			// subject) never link a file by name (conn_graph.go)
			for _, a := range n.Aliases {
				if normEmail(a) != "" {
					if k := aliasKey(a); k != "" {
						if _, taken := g.alias[k]; !taken {
							g.alias[k] = n.ID
						}
					}
				}
			}
			return
		}
		if k := aliasKey(n.Name); k != "" {
			g.alias[k] = n.ID
		}
		for _, a := range n.Aliases {
			if k := aliasKey(a); k != "" {
				if _, taken := g.alias[k]; !taken {
					g.alias[k] = n.ID
				}
			}
		}
	}
}

func (g *Graph) link(k string, e *Edge) {
	for _, id := range []string{e.From, e.To} {
		m := g.adj[id]
		if m == nil {
			m = map[string]struct{}{}
			g.adj[id] = m
		}
		m[k] = struct{}{}
	}
}

func (g *Graph) put(n *Node) {
	if old := g.Nodes[n.ID]; old != nil && old.Path != "" && old.Path != n.Path && g.byPath[old.Path] == n.ID {
		delete(g.byPath, old.Path)
	}
	g.Nodes[n.ID] = n
	g.indexNode(n)
}

func (g *Graph) setPath(n *Node, p string) {
	if n.Path != "" && g.byPath[n.Path] == n.ID {
		delete(g.byPath, n.Path)
	}
	n.Path = p
	if p != "" {
		g.byPath[p] = n.ID
	}
}

func (g *Graph) byPathNode(p string) *Node {
	if id, ok := g.byPath[p]; ok {
		return g.Nodes[id]
	}
	return nil
}

func (g *Graph) remove(id string) {
	n := g.Nodes[id]
	if n == nil {
		return
	}
	g.gen++
	for k := range g.adj[id] {
		g.removeEdgeKey(k)
	}
	delete(g.adj, id)
	if n.Path != "" && g.byPath[n.Path] == id {
		delete(g.byPath, n.Path)
	}
	if n.Kind == KindEntity {
		g.aliasGen++
		for a, eid := range g.alias {
			if eid == id {
				delete(g.alias, a)
			}
		}
	}
	delete(g.Nodes, id)
}

func (g *Graph) removeEdgeKey(k string) {
	e := g.Edges[k]
	if e == nil {
		return
	}
	delete(g.Edges, k)
	for _, id := range []string{e.From, e.To} {
		if m := g.adj[id]; m != nil {
			delete(m, k)
		}
	}
}

func (g *Graph) edge(kind, from, to string) *Edge { return g.Edges[edgeKey(kind, from, to)] }

// setEdge upserts an edge. An existing edge is reinforced: its weight
// becomes max(old, w) (user edges are never downgraded by machine sources),
// evidence is merged (newest 6 kept) and Updated refreshed.
func (g *Graph) setEdge(kind, from, to string, w float64, src string, now int64, ev ...Evidence) *Edge {
	if from == to || g.Nodes[from] == nil || g.Nodes[to] == nil {
		return nil
	}
	if symmetric(kind) && to < from {
		from, to = to, from
	}
	k := edgeKey(kind, from, to)
	w = math.Max(0, math.Min(1, w))
	e := g.Edges[k]
	if e == nil {
		e = &Edge{Kind: kind, From: from, To: to, Weight: w, Source: src, Updated: now}
		g.Edges[k] = e
		g.link(k, e)
	} else {
		if srcRank(src) >= srcRank(e.Source) {
			if src == SrcUser && e.Source != SrcUser {
				e.Weight = w
			} else {
				e.Weight = math.Max(e.Weight, w)
			}
			e.Source = src
		} else if e.Source != SrcUser {
			e.Weight = math.Max(e.Weight, w)
		}
		e.Updated = now
	}
	for _, x := range ev {
		e.addEvidence(x)
	}
	return e
}

func (e *Edge) addEvidence(x Evidence) {
	for i, y := range e.Evidence {
		if y.Kind == x.Kind && y.Text == x.Text {
			e.Evidence[i].Time = x.Time
			return
		}
	}
	e.Evidence = append(e.Evidence, x)
	if len(e.Evidence) > 6 {
		e.Evidence = e.Evidence[len(e.Evidence)-6:]
	}
}

// edgesOf returns the edges touching id (optionally of the given kinds),
// sorted by weight descending then key.
func (g *Graph) edgesOf(id string, kinds ...string) []*Edge {
	var out []*Edge
	for k := range g.adj[id] {
		e := g.Edges[k]
		if e == nil {
			continue
		}
		if len(kinds) > 0 {
			ok := false
			for _, kd := range kinds {
				if e.Kind == kd {
					ok = true
					break
				}
			}
			if !ok {
				continue
			}
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Weight != out[j].Weight {
			return out[i].Weight > out[j].Weight
		}
		return edgeKey(out[i].Kind, out[i].From, out[i].To) < edgeKey(out[j].Kind, out[j].From, out[j].To)
	})
	return out
}

// rekey moves every edge of old to nu and replaces the node id (a file
// replaced on disk by an atomic save gets a new inode).
func (g *Graph) rekey(old, nu string) {
	n := g.Nodes[old]
	if n == nil || old == nu {
		return
	}
	edges := g.edgesOf(old)
	for _, e := range edges {
		g.removeEdgeKey(edgeKey(e.Kind, e.From, e.To))
	}
	delete(g.adj, old)
	if n.Path != "" && g.byPath[n.Path] == old {
		delete(g.byPath, n.Path)
	}
	delete(g.Nodes, old)
	g.gen++
	if g.Nodes[nu] != nil {
		g.remove(nu)
	}
	n.ID = nu
	g.put(n)
	for _, e := range edges {
		if e.From == old {
			e.From = nu
		}
		if e.To == old {
			e.To = nu
		}
		if e.From == e.To {
			continue
		}
		if symmetric(e.Kind) && e.To < e.From {
			e.From, e.To = e.To, e.From
		}
		k := edgeKey(e.Kind, e.From, e.To)
		g.Edges[k] = e
		g.link(k, e)
	}
}

// decaying reports whether edges of kind fade without reinforcement: only
// habits (opened together, moved alike). What was learned from the files
// themselves (about, similar, version_of, derived_from, linked) is a fact
// while the files are there: it is replaced when a file is indexed again
// and removed with the file, never decayed away (WP G).
func decaying(kind string) bool { return kind == EdgeCoUsed || kind == EdgeMovedLike }

// decay applies the half-life to habit edges (decaying) older than their
// last update and prunes edges below pruneBelow. User edges never decay.
// Returns the number of pruned edges.
func (g *Graph) decay(now time.Time, halfLife time.Duration, lastRun time.Time) int {
	if lastRun.IsZero() || !now.After(lastRun) {
		return 0
	}
	pruned := 0
	for k, e := range g.Edges {
		if e.Source == SrcUser || !decaying(e.Kind) {
			continue
		}
		// decay only the part of the elapsed interval after the last update
		from := lastRun
		if u := time.UnixMilli(e.Updated); u.After(from) {
			from = u
		}
		if !now.After(from) {
			continue
		}
		dt := now.Sub(from)
		e.Weight *= math.Pow(0.5, float64(dt)/float64(halfLife))
		if e.Weight < pruneBelow {
			g.removeEdgeKey(k)
			pruned++
		}
	}
	return pruned
}

const pruneBelow = 0.05

// entityID returns the canonical id for an entity name of type t.
func entityID(t, name string) string {
	return "e:" + t + ":" + strings.Join(Tokens(name), "-")
}

// lookupEntity resolves a name/alias (folded) or id to an entity node.
func (g *Graph) lookupEntity(nameOrID string) *Node {
	if n := g.Nodes[nameOrID]; n != nil && n.Kind == KindEntity {
		return n
	}
	if id, ok := g.alias[aliasKey(nameOrID)]; ok {
		return g.Nodes[id]
	}
	return nil
}

// lookupEntityName is lookupEntity without the aliases: an id or the
// entity's current name (folded). Agents look entities up this way, because
// an alias may be an earlier name that came from files they cannot see.
func (g *Graph) lookupEntityName(nameOrID string) *Node {
	if n := g.Nodes[nameOrID]; n != nil && n.Kind == KindEntity {
		return n
	}
	return g.lookupEntityByName(nameOrID)
}

// lookupEntityByName resolves the current name of an entity (folded): no
// id, no alias.
func (g *Graph) lookupEntityByName(name string) *Node {
	k := aliasKey(name)
	if n := g.Nodes[g.alias[k]]; n != nil && k != "" && aliasKey(n.Name) == k {
		return n
	}
	return nil
}

// isNameKey reports whether the folded phrase k is the current name of the
// entity g.alias maps it to (not one of its aliases).
func (g *Graph) isNameKey(k string) bool {
	n := g.Nodes[g.alias[k]]
	return n != nil && aliasKey(n.Name) == k
}

// ensureEntity returns the entity for (t, name), creating it if needed.
// Known names/aliases of any type resolve to the existing entity of the
// same type, or any type when the existing one is user-confirmed.
func (g *Graph) ensureEntity(t, name, origin string, now int64) *Node {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	if t != TypeYear && isBareYear(name) {
		t = TypeYear // "2024" is the year, whatever type was asked for
	}
	if id, ok := g.alias[aliasKey(name)]; ok {
		if n := g.Nodes[id]; n != nil && (n.Type == t || n.Confirmed) {
			return n
		}
	}
	id := entityID(t, name)
	if n := g.Nodes[id]; n != nil {
		return n
	}
	n := &Node{ID: id, Kind: KindEntity, Name: name, Type: t, Origin: origin, Created: now}
	g.put(n)
	return n
}

// filesOf returns the live file ids linked to an entity/cluster by about/belongs edges.
func (g *Graph) filesOf(id string, minW float64) []string {
	var out []string
	for _, e := range g.edgesOf(id, EdgeAbout, EdgeBelongs) {
		if e.To != id || e.Weight < minW {
			continue
		}
		if f := g.Nodes[e.From]; f != nil && f.Kind == KindFile && f.Gone == 0 {
			out = append(out, f.ID)
		}
	}
	sort.Strings(out)
	return out
}

// aliasKey normalizes an entity name or alias for dictionary lookups.
func aliasKey(s string) string { return strings.Join(Tokens(s), " ") }
