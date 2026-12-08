package mind

// Word forms in the graph (E4): entity names and aliases are also found in
// another form ("Vzoráka" for the customer "Vzorák", "Rechnungen" for the
// document type "Rechnung", "Example Projects" for "Example Project"), and
// files whose lexical vector was made before word forms are read again.

import (
	"sort"
	"strings"
	"unicode"
)

// formAliasLimit bounds the key phrases kept per name or alias.
const formAliasLimit = 8

// formHit is an entity found by a key phrase.
type formHit struct {
	id   string
	name bool // the phrase is a form of the entity's current name (not only of an alias)
}

// formAliases returns the key-phrase index of the entity names and aliases,
// built again when they changed (g.aliasGen).
func (g *Graph) formAliases() map[string]formHit {
	g.formsMu.Lock()
	defer g.formsMu.Unlock()
	if g.forms != nil && g.formsGen == g.aliasGen {
		return g.forms
	}
	fa := map[string]formHit{}
	keys := make([]string, 0, len(g.alias))
	for k := range g.alias {
		keys = append(keys, k)
	}
	sort.Strings(keys) // the same phrase of two entities: the first name in order keeps it
	for _, k := range keys {
		id := g.alias[k]
		isName := g.isNameKey(k)
		for _, p := range keyPhrases(splitSpace(k), formAliasLimit) {
			if p == k {
				continue
			}
			if cur, ok := fa[p]; ok && (cur.name || !isName) {
				continue
			}
			fa[p] = formHit{id, isName}
		}
	}
	g.forms, g.formsGen = fa, g.aliasGen
	return fa
}

func splitSpace(s string) []string {
	var out []string
	start := 0
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == ' ' {
			if i > start {
				out = append(out, s[start:i])
			}
			start = i + 1
		}
	}
	return out
}

// entityByForm finds the entity a phrase of folded tokens names: as written
// (g.alias) or in another form of each word. nameOnly: the phrase must be
// (a form of) the entity's current name, as for a scoped client. ok is
// false when nothing matches; exact tells whether the phrase was written as
// the entity's name or alias.
func (g *Graph) entityByForm(toks []string, nameOnly bool) (id string, exact, ok bool) {
	phrase := joinSpace(toks)
	if id, ok := g.alias[phrase]; ok && (!nameOnly || g.isNameKey(phrase)) {
		return id, true, true
	}
	for _, t := range toks {
		if len(t) < matchKeyMin && !isDigits(t) {
			// a short word only matches as written: forms join words of four letters or more
			return "", false, false
		}
	}
	fa := g.formAliases()
	for _, p := range keyPhrases(toks, formAliasLimit) {
		if h, ok := fa[p]; ok && (!nameOnly || h.name) {
			return h.id, false, true
		}
		if id, ok := g.alias[p]; ok && p != phrase && (!nameOnly || g.isNameKey(p)) {
			return id, false, true
		}
	}
	return "", false, false
}

func joinSpace(toks []string) string {
	n := 0
	for _, t := range toks {
		n += len(t) + 1
	}
	b := make([]byte, 0, n)
	for i, t := range toks {
		if i > 0 {
			b = append(b, ' ')
		}
		b = append(b, t...)
	}
	return string(b)
}

// requeueOldLexical queues, at backlog priority, the files whose lexical
// vector is of an earlier format (before word forms): they are read again
// in the background like any changed file, so similarity compares like
// with like. Until then such a file keeps its vector and its edges; it is
// only not compared with files of the new format. Returns how many.
func (m *Mind) requeueOldLexical() int {
	m.mu.RLock()
	var ids []string
	for id, v := range m.vecs {
		if !lexicalOldIDs[v.Model] {
			continue
		}
		if n := m.g.Nodes[id]; n != nil && n.Kind == KindFile && n.Gone == 0 {
			ids = append(ids, id)
		}
	}
	m.mu.RUnlock()
	sort.Strings(ids)
	for _, id := range ids {
		m.q.push(id, PriorityBacklog)
	}
	if len(ids) > 0 {
		logf("mind: %d files with lexical vectors of an earlier format queued to be read again", len(ids))
	}
	return len(ids)
}

// formAsWritten returns the words of text that the folded tokens stand
// for, as written ("Vzoráka"); the tokens when they cannot be found.
func formAsWritten(text string, toks []string) string {
	var words []string
	start := -1
	for i, r := range text + " " {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || (unicode.Is(unicode.Mn, r) && start >= 0) {
			if start < 0 {
				start = i
			}
			continue
		}
		if start >= 0 {
			words = append(words, text[start:i])
			start = -1
		}
	}
	for i := 0; i+len(toks) <= len(words); i++ {
		ok := true
		for j, t := range toks {
			if Fold(words[i+j]) != t {
				ok = false
				break
			}
		}
		if ok {
			return strings.Join(words[i:i+len(toks)], " ")
		}
	}
	return joinSpace(toks)
}
