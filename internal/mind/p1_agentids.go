package mind

// Entity ids as agents know them (work package P1, "agent boundary").
//
// An entity's id is made from its first name (entityID) and stays when the
// entity is renamed: links, proposals and undo records keep pointing at it.
// The id of a renamed entity therefore spells an earlier name, and that
// name may come from files agents cannot see. Agents know every entity by
// an id made from its current name instead:
//
//   - an entity whose id matches its name (never renamed) keeps its id;
//   - a renamed entity gets entityID(type, current name), with "~2", "~3" …
//     added when another node already has that id ("~" never occurs in an
//     engine id).
//
// The agent gate (fsapi) writes these ids into every answer an agent gets
// (AgentIDs.Out), and what an agent sends is resolved by agentRefLocked:
// an agent id resolves to its entity, and the engine id of a renamed entity
// resolves to nothing, like an id that does not exist. The gate also masks
// such an engine id in what an agent sends (AgentIDs.Mask), so that an
// answer that repeats the request (a question, a message) does not get the
// agent id written into it: that would tell which entity the id belongs to.

import (
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// agentIDMap holds the ids of the renamed entities only (all others are
// the same for agents and the engine).
type agentIDMap struct {
	out map[string]string // engine id → agent id
	in  map[string]string // agent id → engine id
}

// renamedLocked reports whether entity n's id spells another name than its
// current one.
func renamedLocked(n *Node) bool {
	return n.Kind == KindEntity && entityID(n.Type, n.Name) != n.ID
}

// agentIDsLocked works out the agent ids of the renamed entities.
func (m *Mind) agentIDsLocked() agentIDMap {
	ids := agentIDMap{out: map[string]string{}, in: map[string]string{}}
	type cand struct {
		n    *Node
		base string
	}
	var cs []cand
	for _, n := range m.g.Nodes {
		if renamedLocked(n) {
			cs = append(cs, cand{n, entityID(n.Type, n.Name)})
		}
	}
	if len(cs) == 0 {
		return ids
	}
	// the order only decides who gets "~2" when two renamed entities would
	// get the same id (not the order of their engine ids, which spell names)
	sort.Slice(cs, func(i, j int) bool {
		if cs[i].base != cs[j].base {
			return cs[i].base < cs[j].base
		}
		if cs[i].n.Created != cs[j].n.Created {
			return cs[i].n.Created < cs[j].n.Created
		}
		return cs[i].n.ID < cs[j].n.ID
	})
	for _, c := range cs {
		aid := c.base
		for k := 2; m.g.Nodes[aid] != nil || ids.in[aid] != ""; k++ {
			aid = c.base + "~" + strconv.Itoa(k)
		}
		ids.out[c.n.ID], ids.in[aid] = aid, c.n.ID
	}
	return ids
}

// agentByIDLocked resolves s as an id an agent sent. ok is false when s is
// no id at all (the caller tries a path or a name); n is nil for an id an
// agent may not use: the engine id of a renamed entity.
func (m *Mind) agentByIDLocked(s string) (n *Node, ok bool) {
	if x := m.g.Nodes[s]; x != nil {
		if renamedLocked(x) {
			return nil, true
		}
		return x, true
	}
	if strings.HasPrefix(s, "e:") {
		if id, found := m.agentIDsLocked().in[s]; found {
			return m.g.Nodes[id], true
		}
	}
	return nil, false
}

// agentRefLocked resolves what an agent sent: an agent id, an absolute path
// or the current name of an entity (never an alias, never the engine id of a
// renamed entity).
func (m *Mind) agentRefLocked(t string) *Node {
	if n, ok := m.agentByIDLocked(t); ok {
		return n
	}
	if filepath.IsAbs(t) {
		return m.g.byPathNode(filepath.Clean(t))
	}
	return m.g.lookupEntityByName(t)
}

// agentEntityLocked is entityForLocked for what a client sent: a scoped
// client (vis set) names an entity by its agent id or current name.
func (m *Mind) agentEntityLocked(s string, vis Visible) *Node {
	if vis == nil {
		return m.g.lookupEntity(s)
	}
	if n := m.agentRefLocked(s); n != nil && n.Kind == KindEntity {
		return n
	}
	return nil
}

// AgentIDs are the ids agents know entities by at one moment.
type AgentIDs struct{ ids agentIDMap }

// AgentIDs returns the ids agents know entities by now (see the file
// comment). The agent gate writes them into every answer an agent gets.
func (m *Mind) AgentIDs() AgentIDs {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return AgentIDs{m.agentIDsLocked()}
}

// Empty reports whether every entity id is the same for agents.
func (a AgentIDs) Empty() bool { return len(a.ids.out) == 0 }

// Out writes agent ids into s in place of the engine ids of renamed
// entities: s itself, or such an id inside a longer text ("mind:<id>", a
// message).
func (a AgentIDs) Out(s string) string {
	return a.rewrite(s, func(id string) string { return a.ids.out[id] })
}

// MaskedID is how the agent gate passes on the engine id of a renamed entity
// that an agent sent: the same text with "∶" (U+2236) for ":". It splits
// into the same words and folds to the same name, but it is no id, so it is
// answered like an id that does not exist; the gate gives it back unchanged
// in the answer (an answer that repeats what was asked).
func MaskedID(id string) string { return strings.ReplaceAll(id, ":", "\u2236") }

// Mask writes MaskedID in place of the engine ids of renamed entities in s,
// something an agent sent; masked lists those ids.
func (a AgentIDs) Mask(s string) (out string, masked []string) {
	out = a.rewrite(s, func(id string) string {
		if _, ok := a.ids.out[id]; !ok {
			return ""
		}
		masked = append(masked, id)
		return MaskedID(id)
	})
	return out, masked
}

// rewrite replaces each entity id in s for which f returns a text.
func (a AgentIDs) rewrite(s string, f func(id string) string) string {
	if len(a.ids.out) == 0 || !strings.Contains(s, "e:") {
		return s
	}
	var b strings.Builder
	last := 0
	for i := 0; i < len(s); {
		j := strings.Index(s[i:], "e:")
		if j < 0 {
			break
		}
		j += i
		i = j + 2
		if r, _ := utf8.DecodeLastRuneInString(s[:j]); j > 0 && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			continue // "type:" — not the start of an id
		}
		end := idEnd(s, j)
		for k := end; k > j; {
			if x := f(s[j:k]); x != "" {
				b.WriteString(s[last:j])
				b.WriteString(x)
				last, i = k, k
				break
			}
			if s[k-1] != '-' {
				break
			}
			k-- // an id followed by a dash in a text
		}
	}
	if last == 0 {
		return s
	}
	b.WriteString(s[last:])
	return b.String()
}

// idEnd returns the end of the entity id that may start at s[j] ("e:",
// a type of lower-case letters, ":", then letters, digits, marks and
// dashes); j itself when there is none.
func idEnd(s string, j int) int {
	k := j + 2
	t := k
	for t < len(s) && s[t] >= 'a' && s[t] <= 'z' {
		t++
	}
	if t == k || t >= len(s) || s[t] != ':' {
		return j
	}
	k = t + 1
	for k < len(s) {
		r, w := utf8.DecodeRuneInString(s[k:])
		if r != '-' && !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.Is(unicode.Mn, r) {
			break
		}
		k += w
	}
	return k
}
