package mind

// Merge proposals (B3-10): only between names that differ in case,
// diacritics, whitespace, punctuation or a known legal-form suffix, and a
// merge that was accepted can be split again (UndoMerge).

import (
	"sort"
	"strings"
	"unicode"
)

// legalForms are company-form suffixes (as folded token sequences).
var legalForms = [][]string{
	{"gmbh", "co", "kg"}, {"spol", "s", "r", "o"}, {"sp", "z", "o", "o"},
	{"s", "r", "o"}, {"z", "o", "o"}, {"a", "s"}, {"e", "v"},
	{"gmbh"}, {"ag"}, {"kg"}, {"ohg"}, {"ug"}, {"gbr"}, {"se"}, {"sa"}, {"bv"}, {"nv"}, {"oy"}, {"ab"}, {"as"},
	{"sro"}, {"zoo"}, {"inc"}, {"incorporated"}, {"ltd"}, {"limited"}, {"llc"}, {"llp"}, {"plc"},
	{"corp"}, {"corporation"}, {"co"}, {"company"}, {"ev"}, {"kft"}, {"srl"}, {"spa"}, {"sas"}, {"sarl"},
}

// splitLegal separates a trailing legal form from the name tokens.
func splitLegal(toks []string) (base []string, suffix string) {
	for _, lf := range legalForms {
		if len(toks) <= len(lf) {
			continue
		}
		tail := toks[len(toks)-len(lf):]
		match := true
		for i := range lf {
			if tail[i] != lf[i] {
				match = false
				break
			}
		}
		if match {
			return toks[:len(toks)-len(lf)], strings.Join(lf, " ")
		}
	}
	return toks, ""
}

// mergeKey returns the comparable form of an entity name: folded, without
// punctuation, whitespace and a legal-form suffix; and that suffix.
func mergeKey(name string) (key, suffix string) {
	base, suf := splitLegal(mergeTokens(name))
	return strings.Join(base, ""), suf
}

// mergeTokens folds name and splits it at everything that is not a letter or
// digit (no camelCase splitting: "GmbH" stays one word).
func mergeTokens(name string) []string {
	return strings.FieldsFunc(Fold(name), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// mergeableNames reports whether two entity names are the same name written
// differently. Names that differ in any letter or digit (codes, numbers,
// dates, quarters, versions) never merge, and neither do two different legal
// forms ("Sämple GmbH" / "Sämple AG").
func mergeableNames(a, b string) bool {
	ka, sa := mergeKey(a)
	kb, sb := mergeKey(b)
	if len(ka)+len(sa) >= 3 && ka+strings.ReplaceAll(sa, " ", "") == kb+strings.ReplaceAll(sb, " ", "") {
		return true // only case, accents, spaces or punctuation differ
	}
	if len(ka) < 3 || ka != kb {
		return false
	}
	return sa == "" || sb == "" || sa == sb
}

// genMergesLocked proposes merges of same-type entities whose names are the
// same name written differently.
func (m *Mind) genMergesLocked() []*Proposal {
	type bucketKey struct{ typ, key string }
	buckets := map[bucketKey][]*Node{}
	for _, n := range m.g.Nodes {
		if n.Kind != KindEntity || n.Type == TypeYear || n.Type == TypeDoctype {
			continue
		}
		k, _ := mergeKey(n.Name)
		if len(k) < 3 {
			continue
		}
		bk := bucketKey{n.Type, k}
		buckets[bk] = append(buckets[bk], n)
	}
	var bks []bucketKey
	for bk, es := range buckets {
		if len(es) >= 2 {
			bks = append(bks, bk)
		}
	}
	sort.Slice(bks, func(i, j int) bool {
		if bks[i].typ != bks[j].typ {
			return bks[i].typ < bks[j].typ
		}
		return bks[i].key < bks[j].key
	})
	var out []*Proposal
	for _, bk := range bks {
		es := buckets[bk]
		sort.Slice(es, func(i, j int) bool { return es[i].ID < es[j].ID })
		for i := 0; i < len(es); i++ {
			for j := i + 1; j < len(es); j++ {
				a, b := es[i], es[j]
				if !mergeableNames(a.Name, b.Name) {
					continue
				}
				fa, fb := m.g.filesOf(a.ID, 0), m.g.filesOf(b.ID, 0)
				set := map[string]bool{}
				for _, f := range fb {
					set[f] = true
				}
				keep, other := a, b
				if len(fb) > len(fa) || (len(fb) == len(fa) && b.Confirmed && !a.Confirmed) {
					keep, other = b, a
				}
				out = append(out, &Proposal{Kind: PropMerge, Targets: []string{keep.ID, other.ID},
					Confidence: 0.55 + 0.25*jaccard(fa, set),
					Evidence:   []string{sprintf("“%s” and “%s” are the same name written differently", a.Name, b.Name)}})
			}
		}
	}
	return out
}

// MergeUndo is what is needed to split an accepted merge again. It is kept
// in the accepted proposal (Proposal.Undo) and saved with the graph.
type MergeUndo struct {
	Keep          string         `json:"keep"`
	KeepAliases   []string       `json:"keepAliases,omitempty"` // aliases of the kept entity before the merge
	KeepConfirmed bool           `json:"keepConfirmed,omitempty"`
	Merged        []MergedEntity `json:"merged"`
	Time          int64          `json:"time"`
	Undone        int64          `json:"undone,omitempty"` // unix ms, set by UndoMerge
}

// MergedEntity snapshots one entity that was folded into the kept one.
type MergedEntity struct {
	Node  Node        `json:"node"`
	Edges []Edge      `json:"edges"` // every edge it had
	Moved []MovedEdge `json:"moved"` // about-edges that were added to the kept entity
}

// MovedEdge is a file → kept-entity edge that the merge created or changed.
type MovedEdge struct {
	File string `json:"file"`
	Prev *Edge  `json:"prev,omitempty"` // state before the merge, nil: did not exist
}

func copyEdge(e *Edge) Edge {
	c := *e
	c.Evidence = append([]Evidence(nil), e.Evidence...)
	return c
}

// mergeEntityRecordLocked folds entity id into keep (edges, aliases) and
// records what is needed to undo it in u.
func (m *Mind) mergeEntityRecordLocked(keep *Node, id string, u *MergeUndo) error {
	g := m.g
	o := g.Nodes[id]
	if o == nil || o.Kind != KindEntity || o.ID == keep.ID {
		return ErrNotFound
	}
	now := m.nowMs()
	rec := MergedEntity{Node: cloneNode(o)}
	for _, e := range g.edgesOf(id) {
		rec.Edges = append(rec.Edges, copyEdge(e))
	}
	for _, e := range g.edgesOf(id) {
		if e.Kind == EdgeAbout && e.To == id {
			other := e.From
			mv := MovedEdge{File: other}
			if prev := g.edge(EdgeAbout, other, keep.ID); prev != nil {
				c := copyEdge(prev)
				mv.Prev = &c
			}
			if g.setEdge(EdgeAbout, other, keep.ID, e.Weight, e.Source, now, e.Evidence...) != nil {
				rec.Moved = append(rec.Moved, mv)
			}
		}
	}
	aliases := append([]string{o.Name}, o.Aliases...)
	g.remove(id)
	for _, a := range aliases {
		if !containsFold(keep.Aliases, a) && !strings.EqualFold(a, keep.Name) {
			keep.Aliases = append(keep.Aliases, a)
		}
	}
	g.indexNode(keep)
	u.Merged = append(u.Merged, rec)
	return nil
}

// UndoMerge splits an accepted merge again: the merged entities come back
// with their edges and aliases, and links the merge added to the kept entity
// are removed (links you made yourself since stay). Returns the proposal.
func (m *Mind) UndoMerge(id string) (Proposal, error) {
	m.mu.Lock()
	p := m.findLocked(id)
	if p == nil {
		m.mu.Unlock()
		return Proposal{}, ErrNotFound
	}
	if p.Kind != PropMerge || p.Status != StatusAccepted {
		m.mu.Unlock()
		return Proposal{}, errBad("Only an accepted merge can be split again")
	}
	u := p.Undo
	if u == nil {
		m.mu.Unlock()
		return Proposal{}, errBad("This merge was made before Strom kept what is needed to split it")
	}
	if u.Undone != 0 {
		m.mu.Unlock()
		return Proposal{}, errBad("This merge was already split")
	}
	g := m.g
	keep := g.Nodes[u.Keep]
	if keep == nil {
		m.mu.Unlock()
		return Proposal{}, errBad("The entity that was kept no longer exists")
	}
	now := m.nowMs()
	for i := len(u.Merged) - 1; i >= 0; i-- {
		rec := u.Merged[i]
		for _, mv := range rec.Moved {
			k := edgeKey(EdgeAbout, mv.File, keep.ID)
			cur := g.Edges[k]
			switch {
			case cur == nil:
			case mv.Prev == nil:
				if cur.Source != SrcUser {
					g.removeEdgeKey(k)
				}
			default:
				prev := copyEdge(mv.Prev)
				*cur = prev
			}
		}
	}
	// the kept entity gets its own aliases back
	keep.Aliases = append([]string(nil), u.KeepAliases...)
	keep.Confirmed = u.KeepConfirmed
	for a, eid := range g.alias {
		if eid == keep.ID {
			delete(g.alias, a)
		}
	}
	g.indexNode(keep)
	restored := 0
	for i := len(u.Merged) - 1; i >= 0; i-- {
		rec := u.Merged[i]
		if g.Nodes[rec.Node.ID] == nil {
			n := cloneNode(&rec.Node)
			g.put(&n)
			restored++
		}
		for _, e := range rec.Edges {
			if g.Nodes[e.From] == nil || g.Nodes[e.To] == nil {
				continue
			}
			k := edgeKey(e.Kind, e.From, e.To)
			if g.Edges[k] != nil {
				continue
			}
			c := copyEdge(&e)
			g.Edges[k] = &c
			g.link(k, &c)
		}
	}
	nu := *u
	nu.Undone = now
	p.Undo = &nu
	p.Result = sprintf("Split again: %d entities restored", restored)
	m.dirty = true
	out := outProposal(p)
	open := len(m.openLocked())
	m.mu.Unlock()
	m.emit("graph", nil)
	m.emit("proposals", map[string]any{"open": open})
	return out, nil
}

// checkMerge re-checks a merge at accept time: the entities still exist and
// their names are still the same name written differently.
func (m *Mind) checkMerge(p *Proposal, ts []checkTarget) *StaleError {
	var files []FileResult
	bad := ""
	for i, t := range ts {
		label := t.name
		if label == "" {
			label = t.id
		}
		switch {
		case t.missing || t.gone || t.kind != KindEntity:
			files = append(files, FileResult{Path: label, Reason: "no longer exists"})
			if bad == "" {
				bad = "“" + label + "” no longer exists"
			}
		case i > 0 && !mergeableNames(ts[0].name, t.name):
			files = append(files, FileResult{Path: label, Reason: "is not the same name as “" + ts[0].name + "”"})
			if bad == "" {
				bad = "“" + label + "” and “" + ts[0].name + "” are different names"
			}
		default:
			files = append(files, FileResult{Path: label, OK: true})
		}
	}
	if bad != "" {
		return &StaleError{Reason: bad, Files: files}
	}
	return nil
}
