package mind

// Clustering (§19.3 step 5): weighted label propagation over files with
// entity and folder hubs; stable cluster ids across runs (Jaccard ≥ 0.6);
// pinned clusters are frozen; labels from top entities (model may rename).
// Locations are never mixed (locality.go): the propagation runs apart for
// this Mac, each cloud and each network share.

import (
	"context"
	"math"
	"sort"
	"strconv"
	"strings"
)

var (
	minClusterSize   = 3
	clusterJaccard   = 0.6
	maxClusterShare  = 0.6
	lpRounds         = 25
	hubMaxFolderSize = 200
)

type lpEdge struct {
	to string
	w  float64
}

// Recluster recomputes clusters and returns the ids of newly created ones.
func (m *Mind) Recluster() []string {
	m.warmLocality() // the hook's answers, asked outside the lock
	m.mu.Lock()
	created := m.reclusterLocked()
	m.lastCluster = m.nowMs()
	m.dirty = true
	labels := map[string]string{}
	for _, id := range created {
		if c := m.g.Nodes[id]; c != nil {
			labels[id] = c.Label
		}
	}
	m.mu.Unlock()
	m.relabelWithModel(created)
	m.emit("graph", map[string]any{"clusters": len(created)})
	return created
}

func (m *Mind) reclusterLocked() []string {
	g := m.g
	// --- build the weighted graph
	files := map[string]bool{}
	for id, n := range g.Nodes {
		if n.Kind == KindFile && n.Gone == 0 {
			files[id] = true
		}
	}
	// where each file lives: only files of one location are ever connected,
	// through hubs of that location (the hub of "Project Alpha" on this Mac
	// is not the hub of "Project Alpha" in a cloud)
	loc := make(map[string]string, len(files))
	nIn := map[string]int{}
	for id := range files {
		k := m.locOfFileLocked(id).Key()
		loc[id] = k
		nIn[k]++
	}
	hub := func(id, k string) string {
		if k == "" {
			return id
		}
		return id + "\x00" + k
	}
	adj := map[string][]lpEdge{}
	addE := func(a, b string, w float64) {
		if w <= 0 || a == b {
			return
		}
		adj[a] = append(adj[a], lpEdge{b, w})
		adj[b] = append(adj[b], lpEdge{a, w})
	}
	for _, e := range g.Edges {
		switch e.Kind {
		case EdgeCoUsed, EdgeSimilar, EdgeVersionOf, EdgeDerived, EdgeLinked:
			if files[e.From] && files[e.To] && loc[e.From] == loc[e.To] {
				addE(e.From, e.To, e.Weight)
			}
		}
	}
	// entity hubs (not years/doctypes, not ubiquitous)
	for id, n := range g.Nodes {
		if n.Kind != KindEntity || n.Type == TypeYear || n.Type == TypeDoctype {
			continue
		}
		byLoc := map[string][]string{}
		for _, f := range g.filesOf(id, 0.3) {
			byLoc[loc[f]] = append(byLoc[loc[f]], f)
		}
		for k, fs := range byLoc {
			nFiles := nIn[k]
			if len(fs) < 2 || float64(len(fs)) > maxClusterShare*float64(nFiles) && nFiles > 10 {
				continue
			}
			w := 1 / math.Log2(2+float64(len(fs))/4)
			for _, f := range fs {
				if e := g.edge(EdgeAbout, f, id); e != nil {
					addE(f, hub(id, k), w*e.Weight)
				}
			}
		}
	}
	// folder hubs (weak), except watched roots (inboxes) and huge folders
	roots := map[string]bool{}
	for _, r := range m.GetSettings().Roots {
		if n := g.byPathNode(r); n != nil {
			roots[n.ID] = true
		}
	}
	members := map[string][]string{}
	for id := range files {
		if p := m.parentOf(id); p != "" && !roots[p] {
			members[hub("F"+p, loc[id])] = append(members[hub("F"+p, loc[id])], id)
		}
	}
	for p, fs := range members {
		if len(fs) < 2 || len(fs) > hubMaxFolderSize {
			continue
		}
		for _, f := range fs {
			addE(f, p, 0.3)
		}
	}
	// --- label propagation (deterministic order, ties → smallest label)
	nodes := make([]string, 0, len(adj))
	for id := range adj {
		nodes = append(nodes, id)
	}
	sort.Strings(nodes)
	label := make(map[string]string, len(nodes))
	for _, id := range nodes {
		label[id] = id
	}
	for round := 0; round < lpRounds; round++ {
		changed := 0
		for _, id := range nodes {
			score := map[string]float64{label[id]: 0.01}
			for _, e := range adj[id] {
				score[label[e.to]] += e.w
			}
			best, bw := label[id], -1.0
			for l, w := range score {
				if w > bw+1e-12 || (math.Abs(w-bw) <= 1e-12 && l < best) {
					best, bw = l, w
				}
			}
			if best != label[id] {
				label[id] = best
				changed++
			}
		}
		if changed == 0 {
			break
		}
	}
	comm := map[string][]string{}
	for _, id := range nodes {
		if files[id] { // the location is part of the key: a group is of one location, whatever the graph says
			comm[label[id]+"\x01"+loc[id]] = append(comm[label[id]+"\x01"+loc[id]], id)
		}
	}
	var groups [][]string
	for _, fs := range comm {
		nFiles := nIn[loc[fs[0]]]
		if len(fs) < minClusterSize || (nFiles > 10 && float64(len(fs)) > maxClusterShare*float64(nFiles)) {
			continue
		}
		sort.Strings(fs)
		groups = append(groups, fs)
	}
	// order by size, then by the smallest member *path*: file ids are
	// dev+inode, which differ between two copies of the same files, so new
	// cluster numbers would otherwise depend on the disk layout
	firstPath := func(fs []string) string {
		best := ""
		for _, f := range fs {
			p := f
			if n := m.g.Nodes[f]; n != nil && n.Path != "" {
				p = n.Path
			}
			if best == "" || p < best {
				best = p
			}
		}
		return best
	}
	keys := make(map[int]string, len(groups))
	for i, grp := range groups {
		keys[i] = firstPath(grp)
	}
	idx := make([]int, len(groups))
	for i := range idx {
		idx[i] = i
	}
	sort.Slice(idx, func(a, b int) bool {
		ga, gb := groups[idx[a]], groups[idx[b]]
		if len(ga) != len(gb) {
			return len(ga) > len(gb)
		}
		if keys[idx[a]] != keys[idx[b]] {
			return keys[idx[a]] < keys[idx[b]]
		}
		return ga[0] < gb[0]
	})
	sorted := make([][]string, len(groups))
	for i, k := range idx {
		sorted[i] = groups[k]
	}
	groups = sorted
	return m.applyClustersLocked(groups)
}

// applyClustersLocked matches groups to existing clusters (stable ids) and
// rewrites belongs edges. Every group is of one location (the location of
// its first file); a cluster is compared with a group by its members in the
// group's location only:
//
//   - a cluster whose files all moved (a folder moved into a cloud) keeps
//     its id, label, pin and place in the sidebar, in the new location;
//   - a cluster made before locations were kept apart, with files here and
//     in a cloud, splits: the part in its own location (this Mac for an
//     older cluster) keeps the id; each other part becomes a new cluster
//     that takes over the user's label, "hidden" and "confirmed".
func (m *Mind) applyClustersLocked(groups [][]string) []string {
	g := m.g
	now := m.nowMs()
	glocs := make([]string, len(groups))
	for gi, grp := range groups {
		if len(grp) > 0 {
			glocs[gi] = m.locOfFileLocked(grp[0]).Key()
		}
	}
	old := map[string]map[string]map[string]bool{} // cluster → location → members
	var oldIDs []string
	for id, n := range g.Nodes {
		if n.Kind != KindCluster || n.Pinned {
			continue
		}
		parts := map[string]map[string]bool{}
		for _, f := range g.filesOf(id, 0) {
			k := m.locOfFileLocked(f).Key()
			if parts[k] == nil {
				parts[k] = map[string]bool{}
			}
			parts[k][f] = true
		}
		old[id] = parts
		oldIDs = append(oldIDs, id)
	}
	sort.Strings(oldIDs)
	type pair struct {
		gi   int
		id   string
		j    float64
		home bool // the group is in the cluster's own location
	}
	var pairs []pair
	for gi, grp := range groups {
		for _, id := range oldIDs {
			part := old[id][glocs[gi]]
			if len(part) == 0 {
				continue
			}
			if j := jaccard(grp, part); j >= clusterJaccard {
				pairs = append(pairs, pair{gi, id, j, g.Nodes[id].Loc == glocs[gi]})
			}
		}
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].home != pairs[j].home {
			return pairs[i].home
		}
		if pairs[i].j != pairs[j].j {
			return pairs[i].j > pairs[j].j
		}
		if pairs[i].gi != pairs[j].gi {
			return pairs[i].gi < pairs[j].gi
		}
		return pairs[i].id < pairs[j].id
	})
	matchG := map[int]string{}
	usedOld := map[string]bool{}
	for _, p := range pairs {
		if _, ok := matchG[p.gi]; ok || usedOld[p.id] {
			continue
		}
		matchG[p.gi] = p.id
		usedOld[p.id] = true
	}
	// a group that is the other part of a split cluster takes over from it
	inherit := map[int]string{}
	for _, p := range pairs {
		if _, ok := matchG[p.gi]; ok {
			continue
		}
		if _, ok := inherit[p.gi]; !ok && usedOld[p.id] {
			inherit[p.gi] = p.id
		}
	}
	// old clusters without a match disappear. Confirmed ones stay as they
	// are, and so do clusters the user linked files to: removing one would
	// take the user's links with it, and those never fade (§19.10).
	for _, id := range oldIDs {
		if !usedOld[id] && !g.Nodes[id].Confirmed && !m.hasUserMemberLocked(id) {
			g.remove(id)
		}
	}
	type heir struct{ c, from *Node }
	var heirs []heir
	var created []string
	for gi, grp := range groups {
		id, ok := matchG[gi]
		var c *Node
		if ok {
			c = g.Nodes[id]
			for _, e := range g.edgesOf(id, EdgeBelongs) {
				if e.Source != SrcUser {
					g.removeEdgeKey(edgeKey(e.Kind, e.From, e.To))
				}
			}
		} else {
			m.nextClus++
			id = "c:" + strconv.Itoa(m.nextClus)
			c = &Node{ID: id, Kind: KindCluster, Created: now}
			g.put(c)
			created = append(created, id)
			if from := g.Nodes[inherit[gi]]; from != nil {
				heirs = append(heirs, heir{c, from})
			}
		}
		c.Loc = glocs[gi]
		for _, f := range grp {
			if m.never["block|"+f+"|"+id] {
				continue
			}
			g.setEdge(EdgeBelongs, f, id, 1, SrcInferred, now)
		}
		if !c.UserLabel {
			c.Label = m.clusterLabelLocked(id)
		}
		c.Name = c.Label
	}
	for _, h := range heirs { // after the labels: the user's label wins
		if h.from.UserLabel {
			h.c.Label, h.c.Name, h.c.UserLabel = h.from.Label, h.from.Label, true
		}
		h.c.Hidden, h.c.Confirmed = h.from.Hidden, h.from.Confirmed
	}
	heirOf := map[string]*Node{} // split cluster + location → its heir
	for _, h := range heirs {
		heirOf[h.from.ID+"\x00"+h.c.Loc] = h.c
	}
	m.settleLocationsLocked(now, heirOf)
	return created
}

// settleLocationsLocked keeps Node.Loc of the clusters reclustering did not
// rebuild (pinned ones, and those kept for the user's links) true to their
// files, and, once, splits the clusters made before locations were kept
// apart: the user-made memberships of files elsewhere (a pin freezes every
// member as the user's) move to a twin cluster in that location, with the
// same label, pin, "hidden" and "confirmed". Later links the user makes
// across locations are his decision and stay (the views show them as
// "n of m files are in …").
func (m *Mind) settleLocationsLocked(now int64, heirOf map[string]*Node) {
	if !m.hasLocality() {
		return
	}
	g := m.g
	var ids []string
	for id, n := range g.Nodes {
		if n.Kind == KindCluster {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { // by number: twins are made in a stable order
		a, _ := strconv.Atoi(strings.TrimPrefix(ids[i], "c:"))
		b, _ := strconv.Atoi(strings.TrimPrefix(ids[j], "c:"))
		if a != b {
			return a < b
		}
		return ids[i] < ids[j]
	})
	for _, id := range ids {
		c := g.Nodes[id]
		fs := g.filesOf(id, 0)
		if len(fs) == 0 {
			continue
		}
		here := false
		for _, f := range fs {
			if m.locOfFileLocked(f).Key() == c.Loc {
				here = true
				break
			}
		}
		if !here { // its files moved: the cluster is where they are now
			c.Loc = m.majorityLocLocked(fs)
		}
		if m.locSplit {
			continue
		}
		twins := map[string]*Node{}
		for _, e := range g.edgesOf(id, EdgeBelongs) {
			if e.To != id || e.Source != SrcUser {
				continue
			}
			k := m.locOfFileLocked(e.From).Key()
			if k == c.Loc {
				continue
			}
			t := twins[k]
			if t == nil {
				t = heirOf[id+"\x00"+k]
			}
			if t == nil {
				t = m.twinClusterLocked(c, k, now)
				twins[k] = t
			}
			moved := *e
			moved.To = t.ID
			moved.Evidence = append([]Evidence(nil), e.Evidence...)
			g.removeEdgeKey(edgeKey(e.Kind, e.From, e.To))
			nk := edgeKey(moved.Kind, moved.From, moved.To)
			if g.Edges[nk] == nil {
				g.Edges[nk] = &moved
				g.link(nk, &moved)
			}
		}
		for _, t := range twins {
			if !t.UserLabel {
				t.Label = m.clusterLabelLocked(t.ID)
				t.Name = t.Label
			}
		}
	}
	m.locSplit = true
}

// twinClusterLocked makes the cluster that holds, in location k, what
// cluster c holds in its own.
func (m *Mind) twinClusterLocked(c *Node, k string, now int64) *Node {
	m.nextClus++
	t := &Node{ID: "c:" + strconv.Itoa(m.nextClus), Kind: KindCluster, Created: now, Loc: k,
		Label: c.Label, Name: c.Label, UserLabel: c.UserLabel, Pinned: c.Pinned, Hidden: c.Hidden, Confirmed: c.Confirmed}
	m.g.put(t)
	return t
}

// hasUserMemberLocked reports whether the user linked a file to cluster id
// (a "belongs" edge of source user, from Link or an accepted proposal).
func (m *Mind) hasUserMemberLocked(id string) bool {
	for _, e := range m.g.edgesOf(id, EdgeBelongs) {
		if e.To == id && e.Source == SrcUser {
			return true
		}
	}
	return false
}

func jaccard(a []string, b map[string]bool) float64 {
	if len(a) == 0 && len(b) == 0 {
		return 0
	}
	inter := 0
	for _, x := range a {
		if b[x] {
			inter++
		}
	}
	return float64(inter) / float64(len(a)+len(b)-inter)
}

// clusterLabelLocked names a cluster after its dominant entities.
func (m *Mind) clusterLabelLocked(id string) string {
	return m.labelForFilesLocked(m.g.filesOf(id, 0))
}

// labelForFilesLocked names a group of files after its dominant entities.
func (m *Mind) labelForFilesLocked(fs []string) string { return m.labelForFilesV(fs, nil) }

// labelForFilesV is labelForFilesLocked for a client: for a scoped client
// (vis set) only from the links it may see, with entities by the names it
// knows them by (p1_agentconn.go).
func (m *Mind) labelForFilesV(fs []string, vis Visible) string {
	g := m.g
	if len(fs) == 0 {
		return "Group"
	}
	top := m.topEntitiesV(fs, 6, vis)
	var parts []string
	var year string
	for _, te := range top {
		e := g.Nodes[te.id]
		if float64(te.n) < 0.4*float64(len(fs)) {
			continue
		}
		switch e.Type {
		case TypeYear:
			if year == "" && float64(te.n) >= 0.6*float64(len(fs)) {
				year = e.Name
			}
		case TypeDoctype:
		default:
			if name := m.agentEntityNameLocked(e, vis); len(parts) < 2 && !containsFold(parts, name) {
				parts = append(parts, name)
			}
		}
	}
	if len(parts) == 0 {
		// most common name token
		tf := map[string]int{}
		for _, f := range fs {
			seen := map[string]bool{}
			for _, t := range ContentTokens(strings.TrimSuffix(g.Nodes[f].Name, "."+g.Nodes[f].Ext)) {
				if !seen[t] && !isDigits(t) && len(t) >= 3 {
					seen[t] = true
					tf[t]++
				}
			}
		}
		best, bn := "", 0
		for t, n := range tf {
			if n > bn || (n == bn && t < best) {
				best, bn = t, n
			}
		}
		if best != "" && float64(bn) >= 0.5*float64(len(fs)) {
			parts = append(parts, strings.ToUpper(best[:1])+best[1:])
		} else if p := m.parentOf(fs[0]); p != "" && g.Nodes[p] != nil {
			parts = append(parts, g.Nodes[p].Name)
		}
	}
	if year != "" {
		parts = append(parts, year)
	}
	if len(parts) == 0 {
		return sprintf("Group of %d files", len(fs))
	}
	return strings.Join(parts, " ")
}

func containsFold(list []string, s string) bool {
	for _, x := range list {
		if strings.EqualFold(x, s) {
			return true
		}
	}
	return false
}

type entCount struct {
	id string
	n  int
}

// topEntitiesLocked counts entities over files (weight ≥ 0.3).
func (m *Mind) topEntitiesLocked(files []string, k int) []entCount {
	cnt := map[string]int{}
	for _, f := range files {
		for _, e := range m.g.edgesOf(f, EdgeAbout) {
			if e.From == f && e.Weight >= 0.3 {
				cnt[e.To]++
			}
		}
	}
	out := make([]entCount, 0, len(cnt))
	for id, n := range cnt {
		out = append(out, entCount{id, n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].n != out[j].n {
			return out[i].n > out[j].n
		}
		return out[i].id < out[j].id
	})
	if k > 0 && len(out) > k {
		out = out[:k]
	}
	return out
}

// LabelSchema is the JSON schema of task "label".
var LabelSchema = map[string]any{
	"type":       "object",
	"properties": map[string]any{"label": map[string]any{"type": "string", "description": "2-5 words"}},
	"required":   []string{"label"},
}

// relabelWithModel asks the label model for better names of new clusters.
// multiPathExtractor is implemented by models that can gate one request on
// the most restrictive privacy level of several files (internal/ai).
type multiPathExtractor interface {
	ExtractJSONPaths(ctx context.Context, paths []string, task, system, user string, schema map[string]any, out any) error
}

func (m *Mind) relabelWithModel(ids []string) {
	models := m.getModels()
	for _, id := range ids {
		m.mu.RLock()
		c := m.g.Nodes[id]
		if c == nil || c.UserLabel {
			m.mu.RUnlock()
			continue
		}
		fs := m.g.filesOf(id, 0)
		var names, sent []string
		path := ""
		allowed := true
		for i, f := range fs {
			n := m.g.Nodes[f]
			if ai, _ := models.Allowed(n.Path); !ai {
				allowed = false
			}
			if i < 25 {
				names = append(names, n.Name)
				sent = append(sent, n.Path) // B-04: the level of every name sent decides, not the first
			}
			if path == "" {
				path = n.Path
			}
		}
		cur := c.Label
		m.mu.RUnlock()
		if !allowed || len(names) == 0 {
			continue
		}
		var out struct {
			Label string `json:"label"`
		}
		user := "Current label: " + cur + "\nFiles:\n- " + strings.Join(names, "\n- ")
		const system = "Name this group of files in 2-5 words (a project, customer or topic). Answer with JSON."
		var err error
		if mp, ok := models.(multiPathExtractor); ok {
			err = mp.ExtractJSONPaths(bg(), sent, "label", system, user, LabelSchema, &out)
		} else {
			err = models.ExtractJSON(bg(), path, "label", system, user, LabelSchema, &out)
		}
		if err != nil {
			continue
		}
		l := strings.TrimSpace(out.Label)
		if l == "" || len(l) > 60 {
			continue
		}
		m.mu.Lock()
		if c := m.g.Nodes[id]; c != nil && !c.UserLabel {
			c.Label, c.Name = l, l
			m.dirty = true
		}
		m.mu.Unlock()
	}
}
