package mind

// Views (§19.5): meaning tree, entity pages, virtual listings, entity and
// cluster lists, user edits (link/unlink/pin/hide/rename), structured query
// and Ask.

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"strom/internal/safego"
)

// TreeNode is one node of the meaning tree.
type TreeNode struct {
	ID          string     `json:"id"`
	Label       string     `json:"label"`
	Kind        string     `json:"kind"` // group|cluster|entity|file
	Type        string     `json:"type,omitempty"`
	Count       int        `json:"count"`
	Pinned      bool       `json:"pinned,omitempty"`
	Hidden      bool       `json:"hidden,omitempty"`
	Confirmed   bool       `json:"confirmed,omitempty"`
	HasChildren bool       `json:"hasChildren"`
	Path        string     `json:"path,omitempty"`
	Children    []TreeNode `json:"children,omitempty"`
	// Location: where a cluster's files live (clusters only; locality.go).
	Location *LocInfo `json:"location,omitempty"`
	// Places: the files per location, this Mac first; absent when all are
	// on this Mac. For an entity (a concept, not a location) it tells how
	// many of its files are in a cloud; for a cluster, the files the user
	// linked from elsewhere.
	Places []LocCount `json:"places,omitempty"`
}

var treeGroups = []struct{ id, label, typ string }{
	{"group:clusters", "Clusters", ""},
	{"group:customer", "Customers", TypeCustomer},
	{"group:project", "Projects", TypeProject},
	{"group:person", "People", TypePerson},
	{"group:topic", "Topics", TypeTopic},
	{"group:year", "Years", TypeYear},
	{"group:doctype", "Document types", TypeDoctype},
	{"group:thread", "Threads", TypeThread},
	{"group:meeting", "Meetings", TypeMeeting},
}

const treeMaxChildren = 200

// Tree returns the meaning tree. With parent "" the top-level groups with
// their first level (clusters / entities, no files); otherwise the children
// of parent (a group, cluster or entity id): sub-entities then files.
func (m *Mind) Tree(parent string, includeHidden bool, scope ...Visible) ([]TreeNode, error) {
	vis := firstVis(scope)
	m.mu.RLock()
	defer m.mu.RUnlock()
	if parent == "" {
		out := []TreeNode{}
		for _, gr := range treeGroups {
			kids := m.groupChildrenLocked(gr.id, includeHidden, vis)
			if len(kids) == 0 {
				continue
			}
			out = append(out, TreeNode{ID: gr.id, Label: gr.label, Kind: "group", Type: gr.typ, Count: len(kids), HasChildren: true, Children: kids})
		}
		return out, nil
	}
	if strings.HasPrefix(parent, "group:") {
		return m.groupChildrenLocked(parent, includeHidden, vis), nil
	}
	n := m.g.Nodes[parent]
	if vis != nil {
		n, _ = m.agentByIDLocked(parent) // agent ids
	}
	if n == nil || (n.Kind != KindEntity && n.Kind != KindCluster) || len(m.filesV(n.ID, 0, vis)) == 0 {
		return nil, ErrNotFound
	}
	return m.nodeChildrenLocked(n, includeHidden, vis), nil
}

func (m *Mind) treeNodeLocked(n *Node, vis Visible) TreeNode {
	fs := m.filesV(n.ID, 0, vis)
	cnt := len(fs)
	t := TreeNode{ID: m.idForLocked(n.ID, vis), Label: m.labelV(n, fs, vis), Kind: n.Kind, Type: n.Type, Count: cnt, Pinned: n.Pinned, Hidden: n.Hidden,
		Confirmed: n.Confirmed, HasChildren: cnt > 0, Places: m.placesLocked(fs, vis, false)}
	if n.Kind == KindCluster {
		li := m.clusterLocationLocked(n, fs, vis)
		t.Location = &li
		t.Places = m.clusterPlacesLocked(fs, li, vis)
	}
	return t
}

func (m *Mind) groupChildrenLocked(group string, includeHidden bool, vis Visible) []TreeNode {
	out := []TreeNode{}
	when := map[string]int64{} // by the id in out
	want := strings.TrimPrefix(group, "group:")
	for _, n := range m.g.Nodes {
		if n.Hidden && !includeHidden {
			continue
		}
		if want == "clusters" {
			if n.Kind != KindCluster {
				continue
			}
		} else if n.Kind != KindEntity || n.Type != want {
			continue
		}
		t := m.treeNodeLocked(n, vis)
		if t.Count == 0 {
			continue
		}
		when[t.ID] = m.agentWhenLocked(n, vis)
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		if want == TypeYear {
			return out[i].Label > out[j].Label
		}
		if want == "clusters" { // groups on this Mac first, then per cloud, then network shares
			if a, b := *out[i].Location, *out[j].Location; a != b {
				return locLess(a, b)
			}
		}
		if want == TypeThread || want == TypeMeeting { // newest first (connWhenOrder)
			if a, b := when[out[i].ID], when[out[j].ID]; a != b {
				return a > b
			}
		}
		if out[i].Pinned != out[j].Pinned {
			return out[i].Pinned
		}
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		if a, b := strings.ToLower(out[i].Label), strings.ToLower(out[j].Label); a != b || vis == nil {
			return a < b
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > treeMaxChildren {
		out = out[:treeMaxChildren]
	}
	return out
}

// subEntitiesLocked: entities of a lower rank co-occurring on ≥ 30 % (and
// ≥ 2) of n's files. Pinned entities return their frozen children.
func (m *Mind) subEntitiesLocked(n *Node, vis Visible) []string {
	if n.Pinned && n.Frozen != nil && vis == nil {
		return n.Frozen
	}
	fs := m.filesV(n.ID, 0, vis)
	rank := -1
	if n.Kind == KindEntity {
		rank = typeRank(n.Type)
	}
	var out []string
	for _, t := range m.topEntitiesV(fs, 0, vis) {
		e := m.g.Nodes[t.id]
		if e == nil || e.ID == n.ID || t.n < 2 || float64(t.n) < 0.3*float64(len(fs)) || typeRank(e.Type) <= rank {
			continue
		}
		if e.Type == TypeDoctype && n.Kind == KindEntity && n.Type != TypeProject && n.Type != TypeCustomer {
			continue
		}
		if t.n == len(fs) && len(m.filesV(e.ID, 0, vis)) == len(fs) {
			continue // same file set: adds nothing
		}
		out = append(out, e.ID)
		if len(out) >= 50 {
			break
		}
	}
	return out
}

func (m *Mind) nodeChildrenLocked(n *Node, includeHidden bool, vis Visible) []TreeNode {
	out := []TreeNode{}
	for _, id := range m.subEntitiesLocked(n, vis) {
		e := m.g.Nodes[id]
		if e == nil || (e.Hidden && !includeHidden) {
			continue
		}
		t := m.treeNodeLocked(e, vis)
		// count within the parent
		pf := map[string]bool{}
		for _, f := range m.filesV(n.ID, 0, vis) {
			pf[f] = true
		}
		c := 0
		for _, f := range m.filesV(e.ID, 0, vis) {
			if pf[f] {
				c++
			}
		}
		t.Count = c
		t.Places = nil // the count is the part inside the parent; the places would be the whole entity's
		out = append(out, t)
	}
	files := m.filesByDateLocked(m.filesV(n.ID, 0, vis))
	for i, f := range files {
		if i >= treeMaxChildren {
			break
		}
		out = append(out, TreeNode{ID: f.ID, Label: f.Name, Kind: KindFile, Path: f.Path, Count: 0})
	}
	return out
}

func (m *Mind) filesByDateLocked(ids []string) []*Node {
	var out []*Node
	for _, id := range ids {
		if n := m.g.Nodes[id]; n != nil && n.Kind == KindFile && n.Gone == 0 {
			out = append(out, n)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if a, b := fileWhen(out[i]), fileWhen(out[j]); a != b {
			return a > b
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// Group is a labelled list of paths (timeline months etc.).
type Group struct {
	Key   string   `json:"key"`
	Label string   `json:"label"`
	Paths []string `json:"paths"`
}

func monthGroups(files []*Node) []Group {
	var out []Group
	idx := map[string]int{}
	for _, f := range files {
		t := time.UnixMilli(fileWhen(f))
		k := t.Format("2006-01")
		i, ok := idx[k]
		if !ok {
			i = len(out)
			idx[k] = i
			out = append(out, Group{Key: k, Label: t.Format("January 2006")})
		}
		out[i].Paths = append(out[i].Paths, f.Path)
	}
	return out
}

// VirtualList is a read-only listing of real files from many places.
type VirtualList struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Kind     string   `json:"kind"`
	Type     string   `json:"type,omitempty"`
	Paths    []string `json:"paths"`
	Groups   []Group  `json:"groups"`
	Doctypes []Count  `json:"doctypes"`
	// Location: where a cluster's files live. Places: the listed files per
	// location with their paths (the view's "On this Mac" / per-cloud
	// filter); absent when all are on this Mac.
	Location *LocInfo   `json:"location,omitempty"`
	Places   []LocCount `json:"places,omitempty"`
}

// Count is a name with a number.
type Count struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// List returns the virtual folder of an entity or cluster (by id or entity
// name), newest first, grouped by month; doctype filters the files.
func (m *Mind) List(idOrName, doctype string, scope ...Visible) (VirtualList, error) {
	vis := firstVis(scope)
	m.mu.RLock()
	defer m.mu.RUnlock()
	var n *Node
	if vis != nil {
		n = m.agentRefLocked(idOrName) // agent ids, never an alias
	} else if n = m.g.Nodes[idOrName]; n == nil {
		n = m.g.lookupEntity(idOrName)
	}
	if n == nil || (n.Kind != KindEntity && n.Kind != KindCluster) {
		return VirtualList{}, ErrNotFound
	}
	all := m.filesByDateLocked(m.filesV(n.ID, 0, vis))
	if vis != nil && len(all) == 0 {
		return VirtualList{}, ErrNotFound
	}
	dcount := map[string]int{}
	var files []*Node
	for _, f := range all {
		d := f.Doctype
		if d == "" {
			d = "Other"
		}
		dcount[d]++
		if doctype == "" || strings.EqualFold(d, doctype) {
			files = append(files, f)
		}
	}
	vl := VirtualList{ID: m.idForLocked(n.ID, vis), Title: m.labelV(n, m.filesV(n.ID, 0, vis), vis), Kind: n.Kind, Type: n.Type, Paths: []string{}, Groups: monthGroups(files), Doctypes: []Count{}}
	if vl.Groups == nil {
		vl.Groups = []Group{}
	}
	var shown []string
	for _, f := range files {
		vl.Paths = append(vl.Paths, f.Path)
		shown = append(shown, f.ID)
	}
	vl.Places = m.placesLocked(shown, vis, true)
	if n.Kind == KindCluster {
		li := m.clusterLocationLocked(n, m.filesV(n.ID, 0, vis), vis)
		vl.Location = &li
	}
	for _, k := range sortedKeys(dcount) {
		vl.Doctypes = append(vl.Doctypes, Count{k, dcount[k]})
	}
	sort.SliceStable(vl.Doctypes, func(i, j int) bool { return vl.Doctypes[i].Count > vl.Doctypes[j].Count })
	return vl, nil
}

// EntityInfo describes an entity.
type EntityInfo struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Type      string   `json:"type"`
	Aliases   []string `json:"aliases"`
	Count     int      `json:"count"`
	Confirmed bool     `json:"confirmed"`
	Pinned    bool     `json:"pinned"`
	Hidden    bool     `json:"hidden"`
	Origin    string   `json:"origin,omitempty"`
	// Places: the entity's files per location, this Mac first; absent when
	// all are on this Mac (locality.go).
	Places []LocCount `json:"places,omitempty"`
}

func (m *Mind) entityInfoLocked(n *Node, vis Visible) EntityInfo {
	al := append([]string{}, n.Aliases...)
	name := n.Name
	if vis != nil {
		// aliases may come from files agents cannot see; a person, thread
		// or meeting is named from the connection files the agent sees
		al, name = []string{}, m.agentEntityNameLocked(n, vis)
	}
	// for an agent the id made from the current name: the engine id may
	// spell an earlier name (p1_agentids.go)
	fs := m.filesV(n.ID, 0, vis)
	return EntityInfo{ID: m.idForLocked(n.ID, vis), Name: name, Type: n.Type, Aliases: al, Count: len(fs),
		Confirmed: n.Confirmed, Pinned: n.Pinned, Hidden: n.Hidden, Origin: n.Origin, Places: m.placesLocked(fs, vis, false)}
}

// Entities lists entities matching q (name/alias substring, folded) and type.
// A scoped client (an agent) matches names only: the aliases are never
// given out, and a match on them would tell what they hold.
func (m *Mind) Entities(q, typ string, limit int, scope ...Visible) []EntityInfo {
	vis := firstVis(scope)
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	fq := Fold(strings.TrimSpace(q))
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := []EntityInfo{}
	for _, n := range m.g.Nodes {
		if n.Kind != KindEntity || (typ != "" && n.Type != typ) {
			continue
		}
		info := m.entityInfoLocked(n, vis)
		if info.Count == 0 && (!n.Confirmed || vis != nil) {
			continue
		}
		if fq != "" {
			hit := strings.Contains(Fold(info.Name), fq) // an agent's name for a scoped client
			for _, a := range n.Aliases {
				hit = hit || vis == nil && strings.Contains(Fold(a), fq)
			}
			if !hit {
				continue
			}
		}
		out = append(out, info)
	}
	// an agent's order never follows engine ids: the id of a renamed entity
	// spells its earlier name (p1_agentids.go)
	key := func(e EntityInfo) string { return e.ID }
	if vis != nil {
		key = func(e EntityInfo) string { return entityID(e.Type, e.Name) }
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		if ki, kj := key(out[i]), key(out[j]); ki != kj {
			return ki < kj
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// EntityPage is GET /api/mind/entity.
type EntityPage struct {
	Entity   EntityInfo   `json:"entity"`
	List     VirtualList  `json:"list"`
	Related  []EntityInfo `json:"related"`
	Clusters []Brief      `json:"clusters"`
	// Conn: the person, thread or meeting from local connections (the
	// owner only; agents never get it)
	Conn *ConnInfo `json:"conn,omitempty"`
}

// Entity returns the entity page (timeline by month, doctype filter).
func (m *Mind) Entity(nameOrID, doctype string, scope ...Visible) (EntityPage, error) {
	vis := firstVis(scope)
	vl, err := m.List(nameOrID, doctype, scope...)
	if err != nil || vl.Kind != KindEntity {
		return EntityPage{}, ErrNotFound
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	n := m.g.Nodes[vl.ID]
	if vis != nil {
		n, _ = m.agentByIDLocked(vl.ID) // List gives agents their ids
	}
	if n == nil {
		return EntityPage{}, ErrNotFound
	}
	pg := EntityPage{Entity: m.entityInfoLocked(n, vis), List: vl, Related: []EntityInfo{}, Clusters: []Brief{}}
	if vis == nil {
		pg.Conn = m.connInfoLocked(n)
	}
	fs := m.filesV(n.ID, 0, vis)
	for _, t := range m.topEntitiesV(fs, 12, vis) {
		if e := m.g.Nodes[t.id]; e != nil && e.ID != n.ID && e.Type != TypeDoctype {
			info := m.entityInfoLocked(e, vis)
			info.Count = t.n
			pg.Related = append(pg.Related, info)
		}
	}
	cl := map[string]int{}
	for _, f := range fs {
		for _, e := range m.g.edgesOf(f, EdgeBelongs) {
			cl[e.To]++
		}
	}
	for _, id := range sortedKeys(cl) {
		if c := m.g.Nodes[id]; c != nil && !c.Hidden {
			cfs := m.filesV(id, 0, vis)
			b := m.briefLocked(c)
			b.Name, b.Count = m.labelV(c, cfs, vis), len(cfs)
			li := m.clusterLocationLocked(c, cfs, vis)
			b.Location = &li
			pg.Clusters = append(pg.Clusters, b)
		}
	}
	return pg, nil
}

// ClusterInfo describes a cluster.
type ClusterInfo struct {
	ID        string   `json:"id"`
	Label     string   `json:"label"`
	Size      int      `json:"size"`
	Pinned    bool     `json:"pinned"`
	Hidden    bool     `json:"hidden"`
	Confirmed bool     `json:"confirmed"`
	Entities  []string `json:"entities"`
	// Location: where the cluster's files live: {"kind": "local"} on this
	// Mac, "cloud" with the provider's label, or "network" with the share's
	// (locality.go). A cluster is never of two locations.
	Location LocInfo `json:"location"`
	// Places: files per location, when the user linked files from elsewhere.
	Places []LocCount `json:"places,omitempty"`
}

// Clusters lists clusters: those on this Mac first, then per cloud and
// network share; in each the largest first.
func (m *Mind) Clusters(includeHidden bool, scope ...Visible) []ClusterInfo {
	vis := firstVis(scope)
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := []ClusterInfo{}
	for _, n := range m.g.Nodes {
		if n.Kind != KindCluster || (n.Hidden && !includeHidden) {
			continue
		}
		fs := m.filesV(n.ID, 0, vis)
		if len(fs) == 0 && vis != nil {
			continue
		}
		ci := ClusterInfo{ID: n.ID, Label: m.labelV(n, fs, vis), Size: len(fs), Pinned: n.Pinned, Hidden: n.Hidden, Confirmed: n.Confirmed, Entities: []string{},
			Location: m.clusterLocationLocked(n, fs, vis)}
		ci.Places = m.clusterPlacesLocked(fs, ci.Location, vis)
		for _, t := range m.topEntitiesV(fs, 4, vis) {
			if e := m.g.Nodes[t.id]; e != nil && e.Type != TypeDoctype {
				ci.Entities = append(ci.Entities, m.agentEntityNameLocked(e, vis))
			}
		}
		out = append(out, ci)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Location != out[j].Location { // this Mac first, then per cloud
			return locLess(out[i].Location, out[j].Location)
		}
		if out[i].Size != out[j].Size {
			return out[i].Size > out[j].Size
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// ------------------------------------------------------------- user edits

// Link creates a user edge: file→file "linked" (with label), file→entity
// "about" (to = id or name; an unknown name with typ creates the entity) or
// file→cluster "belongs".
func (m *Mind) Link(from, to, label, typ string) (EdgeView, error) {
	ev, _, err := m.LinkUndoable(from, to, label, typ)
	return ev, err
}

// Unlink removes edges between from and to (of kind, or the user-facing
// kinds linked/about/belongs). Machine-made about/belongs edges are blocked
// so rules and clustering don't recreate them. Returns the number removed.
func (m *Mind) Unlink(from, to, kind string) (int, error) {
	n, _, err := m.UnlinkUndoable(from, to, kind)
	return n, err
}

// SetPinned pins (freezes) or unpins a cluster or entity.
func (m *Mind) SetPinned(id string, pinned bool) (TreeNode, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := m.resolveTargetLocked(id)
	if n == nil || (n.Kind != KindCluster && n.Kind != KindEntity) {
		return TreeNode{}, ErrNotFound
	}
	if pinned && n.Kind == KindEntity {
		n.Pinned = false
		n.Frozen = append([]string{}, m.subEntitiesLocked(n, nil)...)
	}
	if !pinned {
		n.Frozen = nil
	}
	n.Pinned = pinned
	if pinned && n.Kind == KindCluster {
		// freeze membership: make the current members user edges
		now := m.nowMs()
		for _, f := range m.g.filesOf(n.ID, 0) {
			if e := m.g.edge(EdgeBelongs, f, n.ID); e != nil && e.Source != SrcUser {
				e.Source, e.Updated = SrcUser, now
			}
		}
	}
	m.dirty = true
	safego.Detached("mind.emit", func() { m.emit("graph", nil) })
	return m.treeNodeLocked(n, nil), nil
}

// SetHidden hides or shows a cluster or entity in the meaning tree.
func (m *Mind) SetHidden(id string, hidden bool) (TreeNode, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := m.resolveTargetLocked(id)
	if n == nil || (n.Kind != KindCluster && n.Kind != KindEntity) {
		return TreeNode{}, ErrNotFound
	}
	n.Hidden = hidden
	m.dirty = true
	safego.Detached("mind.emit", func() { m.emit("graph", nil) })
	return m.treeNodeLocked(n, nil), nil
}

// Rename renames a cluster (label) or entity (the old name becomes an alias).
func (m *Mind) Rename(id, name string) (TreeNode, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 120 {
		return TreeNode{}, errBad("Name must be 1–120 characters")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	n := m.resolveTargetLocked(id)
	if n == nil || (n.Kind != KindCluster && n.Kind != KindEntity) {
		return TreeNode{}, ErrNotFound
	}
	if n.Kind == KindCluster {
		n.Label, n.Name, n.UserLabel = name, name, true
		n.Confirmed = true
	} else {
		if other, ok := m.g.alias[aliasKey(name)]; ok && other != n.ID {
			return TreeNode{}, errBad("Another entity is already called “%s” — merge them instead", name)
		}
		if !strings.EqualFold(n.Name, name) && !containsFold(n.Aliases, n.Name) {
			n.Aliases = append(n.Aliases, n.Name)
		}
		n.Name = name
		n.Confirmed = true
		m.g.indexNode(n)
	}
	m.dirty = true
	safego.Detached("mind.emit", func() { m.emit("graph", nil) })
	return m.treeNodeLocked(n, nil), nil
}

// ------------------------------------------------------------- query / ask

// StructuredQuery is the graph query behind Ask, search and MCP.
// All given filters must match (AND); Entities are names, aliases or ids.
// From/To accept "2026", "2026-11" or "2026-11-24" (inclusive, on mtime).
type StructuredQuery struct {
	Text     string   `json:"text,omitempty"`
	Entities []string `json:"entities,omitempty"`
	Doctypes []string `json:"doctypes,omitempty"`
	From     string   `json:"from,omitempty"`
	To       string   `json:"to,omitempty"`
	Folders  []string `json:"folders,omitempty"`
	Limit    int      `json:"limit,omitempty"`
}

// Result is one query hit.
type Result struct {
	ID       string   `json:"id"`
	Path     string   `json:"path"`
	Name     string   `json:"name"`
	Score    float64  `json:"score"`
	Why      string   `json:"why"`
	Summary  string   `json:"summary,omitempty"`
	Doctype  string   `json:"doctype,omitempty"`
	Mtime    int64    `json:"mtime"`
	Size     int64    `json:"size"`
	Entities []string `json:"entities"`
	Entry    any      `json:"entry,omitempty"` // filled by fsapi
}

func parseDate(s string, end bool) (time.Time, error) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{"2006-01-02", "2006-01", "2006"} {
		t, err := time.ParseInLocation(layout, s, time.Local)
		if err != nil {
			continue
		}
		if end {
			switch layout {
			case "2006-01-02":
				t = t.AddDate(0, 0, 1)
			case "2006-01":
				t = t.AddDate(0, 1, 0)
			default:
				t = t.AddDate(1, 0, 0)
			}
			t = t.Add(-time.Millisecond)
		}
		return t, nil
	}
	return time.Time{}, errBad("Invalid date %q (use YYYY, YYYY-MM or YYYY-MM-DD)", s)
}

// Query runs a structured query over live files.
func (m *Mind) Query(q StructuredQuery, scope ...Visible) ([]Result, error) {
	return m.query(q, queryOpts{}, firstVis(scope))
}

// queryOpts are the options of search by meaning (meaning.go) on top of
// Query: lexOnly never asks a model for the query vector (search as you
// type, and a build without models), content adds the files whose text
// matches (BM25 over the passages) as candidates, and clusters names the
// cluster of each hit in its "why". softDoctypes are document types named
// by words of a search that asks more than the type: such a word is not a
// filter but a word of the text that a file of that type also matches
// (doctype → the folded words; meaning.go).
type queryOpts struct {
	lexOnly      bool
	content      map[string]contentHit // by path
	clusters     bool
	softDoctypes map[string][]string
}

func (m *Mind) query(q StructuredQuery, o queryOpts, vis Visible) ([]Result, error) {
	limit := q.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	var from, to time.Time
	var err error
	if q.From != "" {
		if from, err = parseDate(q.From, false); err != nil {
			return nil, err
		}
	}
	if q.To != "" {
		if to, err = parseDate(q.To, true); err != nil {
			return nil, err
		}
	}
	textToks := ContentTokens(q.Text)
	// query vector (semantic part): computed before taking the lock
	var qv *Vec
	if len(textToks) > 0 {
		var vs [][]float32
		var model string
		err := ErrNoModel
		if !o.lexOnly {
			vs, model, err = m.getModels().Embed(bg(), "", []string{q.Text})
		}
		if err != nil || len(vs) != 1 {
			vs, model, _ = Lexical{}.Embed(bg(), "", []string{q.Text})
		}
		qv = &Vec{Model: model, V: vs[0]}
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	var cand map[string]bool
	why := map[string][]string{}
	for _, en := range q.Entities {
		e := m.entityForLocked(en, vis)
		if e == nil {
			return []Result{}, nil // unknown entity: nothing matches
		}
		set := map[string]bool{}
		for _, f := range m.filesV(e.ID, 0, vis) {
			if cand == nil || cand[f] {
				set[f] = true
				why[f] = append(why[f], "about "+m.agentEntityNameLocked(e, vis))
			}
		}
		cand = set
	}
	if cand == nil {
		cand = map[string]bool{}
		for _, n := range m.g.Nodes {
			if n.Kind == KindFile && n.Gone == 0 {
				cand[n.ID] = true
			}
		}
	}
	var folders []string
	for _, f := range q.Folders {
		if x, err := m.expand(f); err == nil {
			folders = append(folders, x)
		}
	}
	var out []Result
	for id := range cand {
		n := m.g.Nodes[id]
		if n == nil || n.Gone != 0 || n.Kind != KindFile || vis != nil && !vis(n.Path) {
			continue
		}
		mt := time.UnixMilli(n.Mtime)
		if !from.IsZero() && mt.Before(from) || !to.IsZero() && mt.After(to) {
			continue
		}
		if len(folders) > 0 {
			ok := false
			for _, f := range folders {
				ok = ok || within(n.Path, f)
			}
			if !ok {
				continue
			}
		}
		isType := func(d string) bool {
			if strings.EqualFold(n.Doctype, d) {
				return true
			}
			e := m.g.lookupEntity(d)
			return e != nil && e.Type == TypeDoctype && m.g.edge(EdgeAbout, id, e.ID) != nil
		}
		if len(q.Doctypes) > 0 {
			ok := false
			for _, d := range q.Doctypes {
				ok = ok || isType(d)
			}
			if !ok {
				continue
			}
		}
		score := 1.0
		if len(textToks) > 0 {
			hay := map[string]bool{}
			for _, t := range Tokens(n.Name + " " + n.Summary + " " + strings.TrimPrefix(filepath.Dir(n.Path), m.opts.Home)) {
				hay[t] = true
			}
			for _, t := range n.Toks {
				hay[t] = true
			}
			for _, e := range m.g.edgesOf(id, EdgeAbout) {
				if en := m.g.Nodes[e.To]; en != nil && e.From == id && m.agentLinkShownLocked(e, n, en, vis) {
					for _, t := range Tokens(m.agentEntityNameLocked(en, vis)) {
						hay[t] = true
					}
				}
			}
			var matched []string
			for _, t := range textToks {
				if hay[t] {
					if !containsStr(matched, t) {
						matched = append(matched, t)
					}
					continue
				}
				// another form of the word (E4); keys start like the word, so
				// only words with the same first letters are compared
				if len(t) < matchKeyMin {
					continue
				}
				for h := range hay {
					if len(h) >= matchKeyMin && h[:3] == t[:3] && sameWordForm(t, h) {
						if !containsStr(matched, t) {
							matched = append(matched, t)
						}
						break
					}
				}
			}
			// a word that names a document type is matched by a file of
			// that type, whatever its text says
			for d, words := range o.softDoctypes {
				if !isType(d) {
					continue
				}
				for _, w := range words {
					if containsStr(textToks, w) && !containsStr(matched, w) {
						matched = append(matched, w)
					}
				}
			}
			if len(o.softDoctypes) > 0 { // in the order of the search
				sort.SliceStable(matched, func(i, j int) bool {
					return slices.Index(textToks, matched[i]) < slices.Index(textToks, matched[j])
				})
			}
			hits := len(matched)
			sem := 0.0
			if v, ok := m.vecs[id]; ok && qv != nil && v.Model == qv.Model {
				sem = Cosine(v.V, qv.V)
			}
			ch, inText := o.content[n.Path]
			frac := float64(hits) / float64(len(dedupe(textToks)))
			if frac < 0.5 && sem < 0.35 && !inText {
				continue
			}
			score = frac*2 + sem
			if hits > 0 {
				why[id] = append(why[id], "matches "+quoteList(matched, 4))
			}
			if inText {
				score += ch.Score
				if t := without(ch.Terms, matched); len(t) > 0 {
					why[id] = append(why[id], "its text mentions "+quoteList(t, 4))
				} else if hits == 0 {
					why[id] = append(why[id], "its text matches")
				}
			}
			if sem >= 0.35 {
				why[id] = append(why[id], sprintf("similar meaning (%d %%)", int(sem*100+0.5)))
			}
		}
		// recency and use bonus
		age := m.now().Sub(mt).Hours() / 24
		score += 0.2 / (1 + age/90)
		if n.UseCount > 0 {
			score += 0.05
		}
		r := Result{ID: id, Path: n.Path, Name: n.Name, Score: round3(score), Why: strings.Join(why[id], " · "), Summary: n.Summary,
			Doctype: n.Doctype, Mtime: n.Mtime, Size: n.Size, Entities: []string{}}
		for _, e := range m.g.edgesOf(id, EdgeAbout) {
			if en := m.g.Nodes[e.To]; en != nil && e.From == id && en.Type != TypeDoctype && len(r.Entities) < 6 && m.agentLinkShownLocked(e, n, en, vis) {
				r.Entities = append(r.Entities, m.agentEntityNameLocked(en, vis))
			}
		}
		if o.clusters && vis == nil {
			if c := m.clusterOfLocked(id); c != nil {
				r.Why = joinWhy(r.Why, "in “"+c.DisplayName()+"”")
			}
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		if out[i].Mtime != out[j].Mtime {
			return out[i].Mtime > out[j].Mtime
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > limit {
		out = out[:limit]
	}
	if out == nil {
		out = []Result{}
	}
	return out, nil
}

// AskResult is POST /api/mind/ask.
type AskResult struct {
	Q         string          `json:"q"`
	Query     StructuredQuery `json:"query"`
	Converter string          `json:"converter"` // "model" | "keyword"
	Results   []Result        `json:"results"`
}

var askFiller = map[string]bool{"find": true, "show": true, "files": true, "file": true, "all": true, "about": true, "documents": true,
	"document": true, "where": true, "what": true, "which": true, "related": true, "list": true, "give": true, "please": true,
	"zeig": true, "finde": true, "alle": true, "dateien": true, "najdi": true, "ukaz": true, "soubory": true, "vsechny": true,
	"last": true, "this": true, "year": true, "month": true, "week": true, "today": true, "yesterday": true}

// KeywordQuery converts q without a model: entity names/aliases (n-grams),
// doctype words, years and relative dates, the rest becomes text.
func (m *Mind) KeywordQuery(q string) StructuredQuery { return m.keywordQuery(q, nil) }

// keywordQuery is KeywordQuery for a client: for a scoped client (vis set)
// entity names only, never aliases.
func (m *Mind) keywordQuery(q string, vis Visible) StructuredQuery {
	sq, _ := m.keywordQueryWords(q, vis)
	return sq
}

// keywordQueryWords is keywordQuery that also returns the words of q it
// took as each document type (doctype → folded tokens), so that search by
// meaning can treat them as words again (softDoctypes).
func (m *Mind) keywordQueryWords(q string, vis Visible) (StructuredQuery, map[string][]string) {
	var sq StructuredQuery
	docWords := map[string][]string{}
	toks := Tokens(q)
	used := make([]bool, len(toks))
	now := m.now()
	lower := Fold(q)
	switch {
	case strings.Contains(lower, "last year"):
		y := now.Year() - 1
		sq.From, sq.To = sprintf("%d", y), sprintf("%d", y)
	case strings.Contains(lower, "this year"):
		sq.From = sprintf("%d", now.Year())
	case strings.Contains(lower, "last month"):
		t := now.AddDate(0, -1, 0)
		sq.From, sq.To = t.Format("2006-01"), t.Format("2006-01")
	case strings.Contains(lower, "this month"):
		sq.From = now.Format("2006-01")
	case strings.Contains(lower, "last week"):
		sq.From = now.AddDate(0, 0, -7).Format("2006-01-02")
	case strings.Contains(lower, "yesterday"):
		d := now.AddDate(0, 0, -1).Format("2006-01-02")
		sq.From, sq.To = d, d
	case strings.Contains(lower, "today"):
		sq.From = now.Format("2006-01-02")
	}
	m.mu.RLock()
	for i := 0; i < len(toks); i++ {
		if used[i] {
			continue
		}
		for j := min(len(toks), i+4); j > i; j-- {
			phrase := strings.Join(toks[i:j], " ")
			if len(phrase) < 2 {
				continue
			}
			// as written or in another form of each word (E4)
			if id, _, ok := m.g.entityByForm(toks[i:j], vis != nil); ok {
				e := m.g.Nodes[id]
				if e == nil || vis != nil && isConnEntity(e) {
					continue // agents name people, threads and meetings by their ids only
				}
				if e.Type == TypeDoctype {
					if !containsFold(sq.Doctypes, e.Name) {
						sq.Doctypes = append(sq.Doctypes, e.Name)
					}
					docWords[e.Name] = append(docWords[e.Name], toks[i:j]...)
				} else if e.Type == TypeYear {
					sq.From, sq.To = e.Name, e.Name
				} else {
					sq.Entities = append(sq.Entities, e.ID)
				}
				for k := i; k < j; k++ {
					used[k] = true
				}
				break
			}
		}
	}
	m.mu.RUnlock()
	var rest []string
	for i, t := range toks {
		if used[i] {
			continue
		}
		if len(t) == 4 && isDigits(t) && (strings.HasPrefix(t, "19") || strings.HasPrefix(t, "20")) {
			sq.From, sq.To = t, t
			continue
		}
		if d, ok := doctypeWord(t); ok {
			if !containsFold(sq.Doctypes, d) {
				sq.Doctypes = append(sq.Doctypes, d)
			}
			docWords[d] = append(docWords[d], t)
			continue
		}
		if askFiller[t] || stopWords[t] || len(t) < 2 {
			continue
		}
		rest = append(rest, t)
	}
	sq.Text = strings.Join(rest, " ")
	return sq, docWords
}

// Ask converts q (model converter if installed, else keywords) and runs it.
// If the model's query finds nothing, the keyword query is tried.
func (m *Mind) Ask(ctx context.Context, q string, limit int, scope ...Visible) (AskResult, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return AskResult{}, errBad("Question is empty")
	}
	if len(q) > 1000 {
		return AskResult{}, errBad("Question is too long")
	}
	m.cfgMu.RLock()
	conv := m.askConv
	m.cfgMu.RUnlock()
	res := AskResult{Q: q, Converter: "keyword"}
	if conv != nil {
		if sq, err := conv(ctx, q, firstVis(scope)); err == nil && m.agentQueryEntities(&sq, firstVis(scope)) {
			m.agentAskQuery(&sq, q, firstVis(scope))
			sq.Limit = limit
			if rs, err := m.Query(sq, scope...); err == nil && len(rs) > 0 {
				res.Query, res.Converter, res.Results = sq, "model", rs
				return res, nil
			}
		}
	}
	sq := m.keywordQuery(q, firstVis(scope))
	sq.Limit = limit
	rs, err := m.Query(sq, scope...)
	if err != nil {
		return res, err
	}
	res.Query, res.Results = sq, rs
	return res, nil
}

// agentQueryEntities resolves the entities a model turned a scoped client's
// question into like what the client sent itself (agentEntityLocked: an
// agent id or a current name, never an alias or the engine id of a renamed
// entity), as engine ids. It returns false when one is unknown: the query
// would find nothing, like for an unknown entity. The user's (vis nil) are
// left as they are.
func (m *Mind) agentQueryEntities(sq *StructuredQuery, vis Visible) bool {
	if vis == nil || len(sq.Entities) == 0 {
		return true
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	ids := make([]string, 0, len(sq.Entities))
	for _, e := range sq.Entities {
		n := m.agentEntityLocked(e, vis)
		if n == nil {
			return false
		}
		ids = append(ids, n.ID)
	}
	sq.Entities = ids
	return true
}

// statOK reports whether p exists (used by packs).
func statOK(p string) (os.FileInfo, bool) {
	fi, err := os.Stat(p)
	return fi, err == nil
}

// Visible reports whether a path may be shown to the current client (MCP
// scoping, §19.7). nil = everything.
type Visible func(path string) bool

func firstVis(scope []Visible) Visible {
	for _, v := range scope {
		if v != nil {
			return v
		}
	}
	return nil
}

// filesV is filesOf restricted to the files a scoped client sees through
// (agentMembersLocked: visible files, no link made from a "where from", and
// none for a connection entity whose connection files are all hidden).
func (m *Mind) filesV(id string, minW float64, vis Visible) []string {
	if vis == nil {
		return m.g.filesOf(id, minW)
	}
	n := m.g.Nodes[id]
	if n == nil {
		return nil
	}
	return m.agentMembersLocked(n, minW, vis)
}

// labelV is the display name of an entity/cluster for a scoped client: a
// machine cluster label is recomputed from the visible files (it may come
// from hidden files, or name an entity by a name it had when the clusters
// were made); user labels and entity names are kept.
func (m *Mind) labelV(n *Node, visibleFiles []string, vis Visible) string {
	if vis != nil && isConnEntity(n) {
		return m.agentEntityNameLocked(n, vis)
	}
	if vis == nil || n.Kind != KindCluster || n.UserLabel {
		return n.DisplayName()
	}
	return m.labelForFilesV(visibleFiles, vis)
}
