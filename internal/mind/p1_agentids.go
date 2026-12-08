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
//     engine id);
//   - a person, thread or meeting from local connections gets an opaque id,
//     "e:<type>:~" and a keyed hash (p1_agentconn.go), and is never found by
//     a name.
//
// The agent views (every function that takes a Visible and answers an agent)
// write these ids into the id fields they fill from the graph (agentIDLocked):
// an entity's id, a listing's id, the ends of an edge, a proposal's targets,
// destination and entity. What an agent sends is resolved by agentRefLocked:
// an agent id resolves to its entity, and the engine id of a renamed entity
// resolves to nothing, like an id that does not exist. Texts are never
// rewritten: what an agent wrote (a question, a proposal's detail, a pack's
// name) is stored and given back as written, so an engine id in it reads
// back like any other text, whether the entity was renamed before or after.
//
// The map is worked out once per state of the graph (Graph.gen), not for
// every request: it walks every entity.

import (
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// agentIDMap holds the ids of the renamed entities only (all others are
// the same for agents and the engine).
type agentIDMap struct {
	out map[string]string // engine id → agent id
	in  map[string]string // agent id → engine id
}

// agentIDCache is the agentIDMap of one state of one graph.
type agentIDCache struct {
	g   *Graph
	gen uint64
	ids agentIDMap
}

// renamedLocked reports whether entity n's id spells another name than its
// current one.
func renamedLocked(n *Node) bool {
	return n.Kind == KindEntity && entityID(n.Type, n.Name) != n.ID
}

// agentMappedLocked reports whether agents know entity n by another id than
// its engine id: a renamed entity, and every person, thread and meeting
// from local connections (an opaque id, p1_agentconn.go).
func agentMappedLocked(n *Node) bool {
	return renamedLocked(n) || isConnEntity(n)
}

// agentIDsLocked returns the agent ids of the renamed entities (m.mu held,
// for reading or writing). The graph changes only under the write lock, and
// every change of a node's id, name or presence goes through indexNode,
// remove or reindex, which count Graph.gen up.
func (m *Mind) agentIDsLocked() agentIDMap {
	m.agentIDMu.Lock()
	defer m.agentIDMu.Unlock()
	if c := m.agentIDs; c.g == m.g && c.gen == m.g.gen && c.ids.out != nil {
		return c.ids
	}
	ids := m.computeAgentIDsLocked()
	m.agentIDs = agentIDCache{g: m.g, gen: m.g.gen, ids: ids}
	return ids
}

func (m *Mind) computeAgentIDsLocked() agentIDMap {
	ids := agentIDMap{out: map[string]string{}, in: map[string]string{}}
	type cand struct {
		n    *Node
		base string
	}
	var cs []cand
	for _, n := range m.g.Nodes {
		switch {
		case isConnEntity(n):
			aid := m.agentConnID(n)
			ids.out[n.ID], ids.in[aid] = aid, n.ID
		case renamedLocked(n):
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

// agentIDLocked is the id agents know node id by: the agent id of a renamed
// entity, else id itself.
func (m *Mind) agentIDLocked(id string) string {
	if a, ok := m.agentIDsLocked().out[id]; ok {
		return a
	}
	return id
}

// idForLocked is the id a client knows node id by: agentIDLocked for a
// scoped client (vis set), id itself for the user.
func (m *Mind) idForLocked(id string, vis Visible) string {
	if vis == nil {
		return id
	}
	return m.agentIDLocked(id)
}

// idsForLocked is idForLocked for a list (a new slice).
func (m *Mind) idsForLocked(ids []string, vis Visible) []string {
	if ids == nil || vis == nil {
		return ids
	}
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = m.agentIDLocked(id)
	}
	return out
}

// AgentID returns the id agents know node id by (see the file comment), for
// an id the engine made (such as the entities a question was turned into),
// never for one an agent sent.
func (m *Mind) AgentID(id string) string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.agentIDLocked(id)
}

// agentByIDLocked resolves s as an id an agent sent. ok is false when s is
// no id at all (the caller tries a path or a name); n is nil for an id an
// agent may not use: the engine id of a renamed entity.
func (m *Mind) agentByIDLocked(s string) (n *Node, ok bool) {
	if x := m.g.Nodes[s]; x != nil {
		if agentMappedLocked(x) {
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
	if n := m.g.lookupEntityByName(t); n != nil && !isConnEntity(n) {
		return n // people, threads and meetings: by their agent id only
	}
	return nil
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
