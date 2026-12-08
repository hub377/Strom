package mind

// What the organize features (Collect, Tidy Folder, topics as Finder tags;
// DESIGN §22) ask of the graph: the files of a source, and what each file
// is about. Both read only what the graph already holds: no file is opened,
// so a cloud-only file is never downloaded, and a file set to Off is not in
// the graph at all.

import (
	"sort"
	"strings"
)

// TopicRef is an entity or a cluster a file belongs to.
type TopicRef struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Kind   string  `json:"kind"` // entity|cluster
	Type   string  `json:"type,omitempty"`
	Weight float64 `json:"weight"`
}

// FileTopics returns, for each path the graph knows, the entities (no years
// or document types, nothing hidden) and clusters it belongs to, strongest
// first. Paths the graph does not know are left out.
func (m *Mind) FileTopics(paths []string) map[string][]TopicRef { return m.fileTopics(paths, false) }

// TagTopics is FileTopics for names that are written into the files as
// Finder tags (Tidy Folder with tags, DESIGN §22.5), where every program
// and agent that lists the files can read them. It leaves out what local
// mail connections made: threads and meetings, people known only by an
// address, any connection entity the owner has not renamed or confirmed,
// and every link made from a file's "where from".
func (m *Mind) TagTopics(paths []string) map[string][]TopicRef { return m.fileTopics(paths, true) }

// tagSafe reports whether entity or cluster t, linked to file f by e, may
// become a Finder tag.
func tagSafe(t *Node, e *Edge, f *Node) bool {
	if whereFromLink(e, f) {
		return false
	}
	if t.Kind != KindEntity {
		return true
	}
	switch {
	case t.Type == TypeThread || t.Type == TypeMeeting:
		return false
	case t.Type == TypePerson && (emailRe.MatchString(t.Name) || strings.ContainsAny(t.Name, "<>@")):
		return false
	case t.Origin == OriginConnection && !t.Confirmed:
		return false
	}
	return true
}

func (m *Mind) fileTopics(paths []string, forTags bool) map[string][]TopicRef {
	out := map[string][]TopicRef{}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, p := range paths {
		n := m.g.byPathNode(p)
		if n == nil || n.Kind != KindFile || n.Gone != 0 {
			continue
		}
		var refs []TopicRef
		for _, e := range m.g.edgesOf(n.ID, EdgeAbout, EdgeBelongs) {
			if e.From != n.ID {
				continue
			}
			t := m.g.Nodes[e.To]
			if t == nil || t.Hidden || (forTags && !tagSafe(t, e, n)) {
				continue
			}
			switch {
			case t.Kind == KindEntity && t.Type != TypeYear && t.Type != TypeDoctype:
				refs = append(refs, TopicRef{ID: t.ID, Name: t.Name, Kind: KindEntity, Type: t.Type, Weight: e.Weight})
			case t.Kind == KindCluster:
				refs = append(refs, TopicRef{ID: t.ID, Name: t.DisplayName(), Kind: KindCluster, Weight: e.Weight})
			}
		}
		sort.SliceStable(refs, func(i, j int) bool {
			if refs[i].Weight != refs[j].Weight {
				return refs[i].Weight > refs[j].Weight
			}
			return refs[i].ID < refs[j].ID
		})
		if len(refs) > 0 {
			out[p] = refs
		}
	}
	return out
}

// SourcePaths resolves a source like a context pack does (exactly one of
// paths, entity, cluster, q or query) to the paths of its files, with the
// kind of source and a name for it (an entity's name, a cluster's label,
// the question).
func (m *Mind) SourcePaths(req PackRequest, scope ...Visible) (paths []string, kind, name string, err error) {
	paths, kind, _, name, err = m.packSources(req, scope)
	return paths, kind, name, err
}

// SameName reports whether two names are the same words in any word form
// ("Invoice" and "invoices", "Rechnung" and "Rechnungen", "Project Alpha"
// and "project-alpha"): as many word tokens, each pair forms of one word
// (the word-form keys of the passage index, at least matchKeyMin letters
// long). Tidy Folder uses it to merge proposed tags and to reuse a tag the
// user already has instead of making a variant of it.
func SameName(a, b string) bool {
	ta, tb := Tokens(a), Tokens(b)
	if len(ta) == 0 || len(tb) == 0 {
		return len(ta) == len(tb) && Fold(a) == Fold(b)
	}
	if len(ta) != len(tb) {
		return false
	}
	for i := range ta {
		if !sameWordForm(ta[i], tb[i]) {
			return false
		}
	}
	return true
}
