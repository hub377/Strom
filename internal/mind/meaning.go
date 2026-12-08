package mind

// Search by meaning in the search box (E1), Find Similar (E2) and links
// made by hand that Edit › Undo can take back (PLAN §3, DESIGN §19.19).
//
// Everything here works without a language model: the query is turned into
// entities, document types and dates by the keyword converter
// (keywordQuery), files are matched on their name, folder, summary,
// candidate tokens and entities (Query), the text of documents through the
// passage index (BM25), and similarity comes from the lexical vectors, shared
// tokens, shared entities, the cluster and the graph's own edges. A model can
// only add to it: file vectors made by a model are compared like lexical ones
// (same model only), but the query vector of a search as you type is always
// lexical, so typing never waits for a model.
//
// Privacy: only files in the graph are candidates (Off folders and ignored
// paths are never in it), a file whose own level or whose link target is Off
// is dropped (allowedReal), nothing is read from disk (cloud-only files are
// matched on what the graph already knows), and a scoped client (vis) sees
// only its visible files and no cluster names.

import (
	"math"
	"path/filepath"
	"sort"
	"strings"

	"strom/internal/safego"
)

// Limits of search by meaning and Find Similar.
const (
	MeaningMaxLimit   = 200
	meaningDefLimit   = 50
	meaningMaxQuery   = 500
	similarMinScore   = 0.3
	similarMaxGeneric = 500 // an entity or cluster with more files says little about similarity
	contentDepth      = 300 // passages taken from BM25
)

// contentHit is a file whose text matches the query (BM25 over passages).
type contentHit struct {
	Score float64  // 0..1, relative to the best file
	Terms []string // query terms found in its text
}

// MeaningOptions narrow a search by meaning.
type MeaningOptions struct {
	Folder string `json:"folder,omitempty"` // only files inside (absolute or ~)
	Limit  int    `json:"limit,omitempty"`
}

// MeaningResult is POST /api/mind/search.
type MeaningResult struct {
	Q       string          `json:"q"`
	Query   StructuredQuery `json:"query"`
	Results []Result        `json:"results"`
	Note    string          `json:"note,omitempty"` // the word index is being built (WordIndexNote)
}

// SearchMeaning finds files by meaning for the search box: the keyword
// converter, Query with a lexical query vector, and the passage index for
// the text of documents. Each result says why it matched (matched terms,
// entity, cluster).
func (m *Mind) SearchMeaning(q string, o MeaningOptions, scope ...Visible) (MeaningResult, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return MeaningResult{}, errBad("The search is empty")
	}
	if len(q) > meaningMaxQuery {
		return MeaningResult{}, errBad("The search is too long")
	}
	vis := firstVis(scope)
	limit := o.Limit
	if limit <= 0 {
		limit = meaningDefLimit
	}
	limit = min(limit, MeaningMaxLimit)
	sq, docWords := m.keywordQueryWords(q, vis)
	// A document-type word is a filter only when the search asks nothing
	// else ("smlouvy", "invoices 2024": the files of that type). Next to
	// other words or a person it is a word again ("smlouvy pokuta"): a file
	// matches it by its type or by its text, so notes that mention a
	// contract and a penalty are not dropped for not being a contract.
	var soft map[string][]string
	if len(sq.Doctypes) > 0 && (sq.Text != "" || len(sq.Entities) > 0) {
		soft = docWords
		var words []string
		for _, d := range sq.Doctypes {
			for _, w := range docWords[d] {
				if !containsStr(words, w) {
					words = append(words, w)
				}
			}
		}
		sq.Text = strings.TrimSpace(strings.Join(words, " ") + " " + sq.Text)
		sq.Doctypes = nil
	}
	folder := ""
	if o.Folder != "" {
		x, err := m.expand(o.Folder)
		if err != nil {
			return MeaningResult{}, errBad("folder: %v", err)
		}
		folder = x
		sq.Folders = []string{x}
	}
	sq.Limit = min(limit*2, 500) // the privacy filter below may drop some
	content := m.contentHits(sq.Text, nil, folder, vis)
	rs, err := m.query(sq, queryOpts{lexOnly: true, content: content, clusters: true, softDoctypes: soft}, vis)
	if err != nil {
		return MeaningResult{}, err
	}
	rs = m.keepAllowed(rs, limit)
	if vis != nil {
		sq.Entities = []string{} // engine ids are not for scoped clients
	} else {
		m.mu.RLock()
		for i, e := range sq.Entities { // names for the "understood as" chips
			if n := m.g.Nodes[e]; n != nil {
				sq.Entities[i] = n.DisplayName()
			}
		}
		m.mu.RUnlock()
	}
	return MeaningResult{Q: q, Query: sq, Results: rs, Note: m.WordIndexNote()}, nil
}

// contentHits are the files whose passages match a search (BM25 over the
// word forms of its words, E4, like Ask and chat), best file = 1, with the
// words of the search found in each. exact, when set, are terms matched as
// they are instead (Find Similar: a file's own tokens).
func (m *Mind) contentHits(q string, exact []string, folder string, vis Visible) map[string]contentHit {
	if strings.TrimSpace(q) == "" && len(exact) == 0 {
		return nil
	}
	ps := m.passages()
	aliases := m.pathAliases() // before ps.mu: it takes the passage lock (see realPathWith)
	al := func() [][2]string { return aliases }
	keep := func(p string) bool {
		if folder != "" && !within(p, folder) || vis != nil && !vis(p) {
			return false
		}
		ok, _, _ := m.allowedRealWith(p, al)
		return ok
	}
	ps.mu.RLock()
	defer ps.mu.RUnlock()
	var groups []queryGroup
	if exact != nil {
		seen := map[string]bool{}
		for _, t := range exact {
			if !seen[t] {
				seen[t] = true
				groups = append(groups, queryGroup{{t, 1}})
			}
		}
	} else {
		groups, _ = ps.bm.queryGroups(q)
	}
	hits := ps.bm.SearchGroups(groups, contentDepth, keep)
	if len(hits) == 0 {
		return nil
	}
	best := map[string]float64{}
	docs := map[string]map[int]bool{}
	for _, h := range hits {
		best[h.File] = math.Max(best[h.File], h.Score)
		if docs[h.File] == nil {
			docs[h.File] = map[int]bool{}
		}
		docs[h.File][h.Idx] = true
	}
	top := hits[0].Score
	out := make(map[string]contentHit, len(best))
	for f, s := range best {
		out[f] = contentHit{Score: round3(s / top)}
	}
	// which words of the search each file's matching passages hold, in any
	// of their forms (a group stands for one word; compound parts, weighted
	// below 1, are not words of the search)
	for _, g := range groups {
		if len(g) == 0 || g[0].w < 1 {
			continue
		}
		word := g[0].term
		for _, qt := range g {
			for _, p := range ps.bm.Post[qt.term] {
				d := ps.bm.Docs[p.Doc]
				if !d.Live || !docs[d.File][int(d.Idx)] {
					continue
				}
				h := out[d.File]
				if !containsStr(h.Terms, word) {
					h.Terms = append(h.Terms, word)
					out[d.File] = h
				}
			}
		}
	}
	return out
}

// keepAllowed drops results whose own privacy level or link target is Off
// (asked outside m.mu: allowedReal takes the passage lock) and cuts to limit.
func (m *Mind) keepAllowed(rs []Result, limit int) []Result {
	out := make([]Result, 0, min(len(rs), limit))
	for _, r := range rs {
		if len(out) == limit {
			break
		}
		if ok, _, _ := m.allowedReal(r.Path); ok {
			out = append(out, r)
		}
	}
	return out
}

// clusterOfLocked is the cluster a file belongs to most strongly (nil: none
// or hidden).
func (m *Mind) clusterOfLocked(id string) *Node {
	var best *Node
	bw := -1.0
	for _, e := range m.g.edgesOf(id, EdgeBelongs) {
		if e.From != id {
			continue
		}
		if c := m.g.Nodes[e.To]; c != nil && c.Kind == KindCluster && !c.Hidden && e.Weight > bw {
			best, bw = c, e.Weight
		}
	}
	return best
}

// ------------------------------------------------------------- Find Similar

// SimilarResult is GET /api/mind/similar.
type SimilarResult struct {
	Node    Brief    `json:"node"`
	Results []Result `json:"results"`
	Note    string   `json:"note,omitempty"` // the word index is being built (WordIndexNote)
}

// Similar ranks the files most like one file, with why: similar text
// (lexical vectors, or a model's when both files have one from the same
// model), shared words, shared entities, the same cluster, the graph's
// edges (linked, versions, opened together) and similar passages (BM25 with
// the file's own words).
func (m *Mind) Similar(idOrPath string, limit int, scope ...Visible) (SimilarResult, error) {
	vis := firstVis(scope)
	if limit <= 0 {
		limit = meaningDefLimit
	}
	limit = min(limit, MeaningMaxLimit)
	m.mu.RLock()
	n := m.resolveTargetLocked(idOrPath)
	if n == nil || n.Kind != KindFile || n.Gone != 0 || vis != nil && !vis(n.Path) {
		m.mu.RUnlock()
		return SimilarResult{}, ErrNotFound
	}
	self, selfPath := n.ID, n.Path
	toks := append([]string(nil), n.Toks...)
	m.mu.RUnlock()
	if ok, _, _ := m.allowedReal(selfPath); !ok {
		return SimilarResult{}, ErrNotFound // Off: as unknown as a file Strom never read
	}

	// passages like this file's (outside m.mu: BM25 takes the passage lock)
	terms := toks
	if len(terms) > 16 {
		terms = terms[:16]
	}
	content := m.contentHits("", terms, "", vis)
	delete(content, selfPath)

	m.mu.RLock()
	n = m.g.Nodes[self]
	if n == nil || n.Gone != 0 {
		m.mu.RUnlock()
		return SimilarResult{}, ErrNotFound
	}
	score := map[string]float64{}
	why := map[string][]string{}
	add := func(id string, s float64, reason string) {
		if id == self {
			return
		}
		o := m.g.Nodes[id]
		if o == nil || o.Kind != KindFile || o.Gone != 0 || vis != nil && !vis(o.Path) {
			return
		}
		score[id] += s
		if reason != "" && !containsStr(why[id], reason) {
			why[id] = append(why[id], reason)
		}
	}
	// 1. candidates by shared tokens; similar text and shared words
	cand := map[string]int{}
	for _, t := range n.Toks {
		p := m.postings[t]
		if len(p) > maxPosting {
			continue
		}
		for id := range p {
			if id != self {
				cand[id]++
			}
		}
	}
	v, hasVec := m.vecs[self]
	dirToks := map[string]bool{}
	for _, t := range Tokens(filepath.Base(filepath.Dir(selfPath))) {
		dirToks[t] = true
	}
	mine := map[string]bool{}
	for _, t := range n.Toks {
		mine[t] = true
	}
	for id := range cand {
		o := m.g.Nodes[id]
		if o == nil {
			continue
		}
		var shared []string
		sameDir := filepath.Dir(o.Path) == filepath.Dir(selfPath)
		for _, t := range o.Toks {
			if sameDir && dirToks[t] {
				continue // the folder they share says nothing more than "in the same folder"
			}
			if mine[t] && !containsStr(shared, t) {
				shared = append(shared, t)
			}
		}
		if hasVec {
			if ov, ok := m.vecs[id]; ok && ov.Model == v.Model {
				if c := Cosine(v.V, ov.V); c >= 0.15 {
					add(id, c*1.5, sprintf("similar words (%d %%)", int(c*100+0.5)))
				}
			}
		}
		if len(shared) > 0 {
			sort.Strings(shared)
			add(id, 0.1*float64(min(len(shared), 6)), "shares "+quoteList(shared, 4))
		}
	}
	// 2. shared entities (not years or document types: too broad)
	for _, e := range m.g.edgesOf(self, EdgeAbout) {
		en := m.g.Nodes[e.To]
		if e.From != self || en == nil || en.Type == TypeYear || en.Type == TypeDoctype || !m.agentLinkShownLocked(e, m.g.Nodes[self], en, vis) {
			continue
		}
		fs := m.g.filesOf(en.ID, 0)
		if len(fs) > similarMaxGeneric {
			continue
		}
		if vis != nil {
			fs = m.filesV(en.ID, 0, vis) // the files a scoped client sees it through
		}
		w := 0.5 / math.Log2(2+float64(len(fs))/10)
		for _, f := range fs {
			add(f, w, "also about "+m.agentEntityNameLocked(en, vis))
		}
	}
	// 3. the same cluster (named for the owner only: a machine label may come from hidden files)
	if c := m.clusterOfLocked(self); c != nil {
		fs := m.g.filesOf(c.ID, 0)
		if len(fs) <= similarMaxGeneric {
			reason := "in the same cluster"
			if vis == nil {
				reason = "also in “" + c.DisplayName() + "”"
			}
			for _, f := range fs {
				if m.g.edge(EdgeBelongs, f, c.ID) != nil {
					add(f, 0.35, reason)
				}
			}
		}
	}
	// 4. the graph's own relations
	for _, e := range m.g.edgesOf(self, EdgeLinked, EdgeVersionOf, EdgeCoUsed, EdgeDerived, EdgeSimilar) {
		o := e.Other(self)
		switch e.Kind {
		case EdgeLinked:
			add(o, 1, "you linked them")
		case EdgeVersionOf:
			add(o, 0.8, "another version")
		case EdgeDerived:
			add(o, 0.6, "made from one another")
		case EdgeCoUsed:
			add(o, 0.3*e.Weight, "opened together")
		case EdgeSimilar:
			add(o, 0.2*e.Weight, "")
		}
	}
	// 5. similar passages
	for p, h := range content {
		if id, ok := m.g.byPath[p]; ok {
			add(id, 0.6*h.Score, "similar text")
		}
	}
	out := make([]Result, 0, len(score))
	for id, s := range score {
		if s < similarMinScore {
			continue
		}
		o := m.g.Nodes[id]
		r := Result{ID: id, Path: o.Path, Name: o.Name, Score: round3(s), Why: strings.Join(why[id], " · "), Summary: o.Summary,
			Doctype: o.Doctype, Mtime: o.Mtime, Size: o.Size, Entities: []string{}}
		for _, e := range m.g.edgesOf(id, EdgeAbout) {
			if en := m.g.Nodes[e.To]; en != nil && e.From == id && en.Type != TypeDoctype && len(r.Entities) < 6 && m.agentLinkShownLocked(e, o, en, vis) {
				r.Entities = append(r.Entities, m.agentEntityNameLocked(en, vis))
			}
		}
		out = append(out, r)
	}
	brief := m.briefLocked(n)
	m.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		if out[i].Mtime != out[j].Mtime {
			return out[i].Mtime > out[j].Mtime
		}
		return out[i].ID < out[j].ID
	})
	return SimilarResult{Node: brief, Results: m.keepAllowed(out, limit), Note: m.WordIndexNote()}, nil
}

// ------------------------------------------------------------- links with undo

// LinkUndo is what one Link or Unlink by hand changed, for Edit › Undo
// (fsapi records it in the app's undo journal). It is kept in memory only.
type LinkUndo struct {
	link    *AcceptUndo // Link: the edge it set and its previous state, the entity it created
	removed []Edge      // Unlink: the edges it removed
	blocked []string    // Unlink: the "unlinked by you" marks it added
	from    string      // Unlink: the file, for the message
	to      string      // Unlink: the other end
	toName  string      // Unlink: its name
}

// Other is the name of the other end of an unlink ("" for a link).
func (u *LinkUndo) Other() string {
	if u == nil {
		return ""
	}
	return u.toName
}

// LinkUndoable is Link that also returns what it changed.
func (m *Mind) LinkUndoable(from, to, label, typ string) (EdgeView, *LinkUndo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.linkLocked(from, to, label, typ)
}

// UnlinkUndoable is Unlink that also returns what it changed (nil when
// nothing was removed).
func (m *Mind) UnlinkUndoable(from, to, kind string) (int, *LinkUndo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.unlinkLocked(from, to, kind)
}

// UndoLink takes back a Link or Unlink by hand. A link that you changed
// again since (linked once more, or accepted a proposal that set it) stays;
// an entity the link created goes again unless it was renamed or got other
// links of yours since (then the undo is refused and nothing changes).
func (m *Mind) UndoLink(u *LinkUndo) (string, error) {
	if u == nil {
		return "", errBad("Nothing to undo")
	}
	m.undoMu.Lock()
	defer m.undoMu.Unlock()
	m.mu.Lock()
	var res string
	var err error
	if u.link != nil {
		res, err = m.undoGraphLocked(u.link)
	} else {
		res, err = m.undoUnlinkLocked(u)
	}
	if err != nil {
		m.mu.Unlock()
		return "", err
	}
	m.dirty = true
	m.mu.Unlock()
	m.emit("graph", nil)
	return res, nil
}

func (m *Mind) undoUnlinkLocked(u *LinkUndo) (string, error) {
	g := m.g
	restored := 0
	for _, e := range u.removed {
		if g.Nodes[e.From] == nil || g.Nodes[e.To] == nil {
			continue // the file or entity is gone since
		}
		k := edgeKey(e.Kind, e.From, e.To)
		if g.Edges[k] != nil {
			continue // set again since: what is there now stays
		}
		c := copyEdge(&e)
		g.Edges[k] = &c
		g.link(k, &c)
		restored++
	}
	for _, b := range u.blocked {
		delete(m.never, b)
	}
	other := u.to
	if n := g.Nodes[u.to]; n != nil {
		other = nameOf(n)
	}
	if restored == 0 && len(u.removed) > 0 {
		return "", errBad("“%s” and “%s” can’t be linked again: one of them is gone, or they were linked again since", u.from, other)
	}
	return sprintf("Undone: %d %s to “%s” restored", restored, plural(restored, "link", "links"), other), nil
}

// linkLocked is Link, recording what it changed.
func (m *Mind) linkLocked(from, to, label, typ string) (EdgeView, *LinkUndo, error) {
	f := m.resolveTargetLocked(from)
	if f == nil || f.Kind != KindFile {
		return EdgeView{}, nil, errBad("from must be a known file")
	}
	t := m.resolveTargetLocked(to)
	now := m.nowMs()
	created := false
	if t == nil && typ != "" && !filepath.IsAbs(to) {
		if !validEntityType(typ) {
			return EdgeView{}, nil, errBad("type must be one of %s", strings.Join(EntityTypes, ", "))
		}
		t = m.g.ensureEntity(typ, to, "user", now)
		created = true
	}
	if t == nil {
		return EdgeView{}, nil, errBad("to must be a known file, entity or cluster (or give type to create an entity)")
	}
	if len(label) > 200 {
		label = label[:200]
	}
	kind := EdgeLinked
	switch t.Kind {
	case KindEntity:
		kind = EdgeAbout
	case KindCluster:
		kind = EdgeBelongs
	case KindFile:
	default:
		return EdgeView{}, nil, errBad("cannot link to a folder")
	}
	if t.ID == f.ID {
		return EdgeView{}, nil, errBad("cannot link an item to itself")
	}
	u := &AcceptUndo{Node: t.ID, Created: created, Time: now}
	if !created && t.Kind != KindFile {
		u.Before = nodeState(t)
	}
	if t.Kind == KindEntity {
		t.Confirmed = true
	}
	ch := EdgeChange{Kind: kind, From: f.ID, To: t.ID}
	if symmetric(kind) && ch.To < ch.From {
		ch.From, ch.To = ch.To, ch.From
	}
	if prev := m.g.edge(kind, ch.From, ch.To); prev != nil {
		c := copyEdge(prev)
		ch.Prev = &c
	}
	if bk := "block|" + f.ID + "|" + t.ID; m.never[bk] {
		ch.Unblocked = true
		delete(m.never, bk)
	}
	text := "you linked it on " + m.now().Format("2 Jan")
	e := m.g.setEdge(kind, f.ID, t.ID, 1, SrcUser, now, Evidence{Kind: EvUser, Text: text, Time: now})
	if e == nil {
		return EdgeView{}, nil, errBad("cannot link an item to itself")
	}
	if label != "" {
		e.Label = label
	}
	u.Edges = []EdgeChange{ch}
	if t.Kind != KindFile {
		u.After = nodeState(t)
	} else {
		u.After = &NodeState{Name: t.Name}
	}
	m.recordChangeLocked(Change{Time: now, Op: "linked", Path: f.Path, ID: f.ID})
	m.dirty = true
	safegoEmitGraph(m)
	return EdgeView{Kind: e.Kind, From: e.From, To: e.To, Other: m.briefLocked(t), Outgoing: true, Weight: e.Weight, Source: e.Source,
		Label: e.Label, Updated: e.Updated, Why: m.whyEdgeLocked(e, f.ID), Evidence: cloneEvidence(e.Evidence)}, &LinkUndo{link: u}, nil
}

// unlinkLocked is Unlink, recording what it changed.
func (m *Mind) unlinkLocked(from, to, kind string) (int, *LinkUndo, error) {
	f := m.resolveTargetLocked(from)
	t := m.resolveTargetLocked(to)
	if f == nil || t == nil {
		return 0, nil, ErrNotFound
	}
	u := &LinkUndo{from: nameOf(f), to: t.ID, toName: nameOf(t)}
	n := 0
	for _, e := range m.g.edgesOf(f.ID) {
		if e.Other(f.ID) != t.ID {
			continue
		}
		if kind != "" && e.Kind != kind {
			continue
		}
		if kind == "" && e.Kind != EdgeLinked && e.Kind != EdgeAbout && e.Kind != EdgeBelongs && e.Kind != EdgeSimilar {
			continue
		}
		if e.Kind == EdgeAbout || e.Kind == EdgeBelongs {
			if bk := "block|" + e.From + "|" + e.To; !m.never[bk] {
				m.never[bk] = true
				u.blocked = append(u.blocked, bk)
			}
		}
		u.removed = append(u.removed, copyEdge(e))
		m.g.removeEdgeKey(edgeKey(e.Kind, e.From, e.To))
		n++
	}
	if n == 0 {
		return 0, nil, nil
	}
	m.dirty = true
	safegoEmitGraph(m)
	return n, u, nil
}

// ------------------------------------------------------------- helpers

// quoteList writes up to max terms as “a”, “b”, “c” (+2).
func quoteList(xs []string, max int) string {
	var b strings.Builder
	for i, x := range xs {
		if i == max {
			b.WriteString(sprintf(" (+%d)", len(xs)-max))
			break
		}
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString("“" + x + "”")
	}
	return b.String()
}

// dedupe returns xs without repeats (order kept).
func dedupe(xs []string) []string {
	out := make([]string, 0, len(xs))
	for _, x := range xs {
		if !containsStr(out, x) {
			out = append(out, x)
		}
	}
	return out
}

// without returns the entries of xs that are not in ys.
func without(xs, ys []string) []string {
	var out []string
	for _, x := range xs {
		if !containsStr(ys, x) {
			out = append(out, x)
		}
	}
	return out
}

// joinWhy appends a reason to a "why" (" · " between reasons).
func joinWhy(why, reason string) string {
	if why == "" {
		return reason
	}
	return why + " · " + reason
}

// safegoEmitGraph tells the page that the graph changed (outside m.mu).
func safegoEmitGraph(m *Mind) { safego.Detached("mind.emit", func() { m.emit("graph", nil) }) }
