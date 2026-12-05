package mind

// Undo for accepted proposals that change only the meaning graph or the
// watched folders (PLAN §3: link, entity, merge, cluster, watch folder).
// Proposals that move, rename or trash files are undone through the app's
// file-operation journal (⌘Z) instead.
//
// On accept, Strom records in Proposal.Undo exactly what that accept changed
// (the edges it set and their previous state, the entity or cluster it
// created or confirmed, the folder it added). UndoAccept reverts only that:
// links you made yourself since stay, and when the items changed since in a
// way that would make the undo lose your later work (the entity was renamed,
// merged, removed or got links of yours, the watched folder was removed) the
// undo is refused and nothing changes.
//
// Lifetime: undo data is kept for UndoKeepFor after the accept and for at
// most the newest UndoKeepMax undoable accepts. Older records are pruned on
// load and after each accept: their snapshots are dropped and only a small
// marker (Expired, or Undone) is kept, so the inbox can say why an undo is
// no longer possible.

import (
	"sort"
	"time"
)

// Undo data lifetime (see the package comment above).
var (
	UndoKeepFor = 30 * 24 * time.Hour
	UndoKeepMax = 50
)

// AcceptUndo is what is needed to revert one accepted proposal. It is kept
// in the accepted proposal (Proposal.Undo) and saved with the graph. The
// merge fields have the names of the earlier MergeUndo, so stores written
// before keep loading.
type AcceptUndo struct {
	// merge
	Keep          string         `json:"keep,omitempty"`
	KeepAliases   []string       `json:"keepAliases,omitempty"` // aliases of the kept entity before the merge
	KeepConfirmed bool           `json:"keepConfirmed,omitempty"`
	Merged        []MergedEntity `json:"merged,omitempty"`

	// link, entity, cluster
	Node    string       `json:"node,omitempty"`    // the entity or cluster the accept linked files to
	Created bool         `json:"created,omitempty"` // the accept created Node
	Before  *NodeState   `json:"before,omitempty"`  // Node before the accept (nil when created)
	After   *NodeState   `json:"after,omitempty"`   // Node as the accept left it
	Edges   []EdgeChange `json:"edges,omitempty"`   // edges the accept set, in order

	// watch-folder
	Folder    string           `json:"folder,omitempty"`
	AddedRoot bool             `json:"addedRoot,omitempty"` // the accept added Folder to the watched roots
	Extra     map[string]int64 `json:"extra,omitempty"`     // on-demand roots the accept folded into Folder

	Time    int64 `json:"time"`
	Undone  int64 `json:"undone,omitempty"`  // unix ms, set by UndoAccept
	Expired bool  `json:"expired,omitempty"` // pruned: too old to undo
}

// MergeUndo is the earlier name of AcceptUndo.
type MergeUndo = AcceptUndo

// NodeState is what an accept may change on an entity or cluster.
type NodeState struct {
	Name      string   `json:"name,omitempty"`
	Label     string   `json:"label,omitempty"`
	UserLabel bool     `json:"userLabel,omitempty"`
	Confirmed bool     `json:"confirmed,omitempty"`
	Pinned    bool     `json:"pinned,omitempty"`
	Hidden    bool     `json:"hidden,omitempty"`
	Aliases   []string `json:"aliases,omitempty"`
}

// EdgeChange is one edge an accept set.
type EdgeChange struct {
	Kind      string `json:"kind"`
	From      string `json:"from"`
	To        string `json:"to"`
	Prev      *Edge  `json:"prev,omitempty"`      // state before the accept, nil: did not exist
	Unblocked bool   `json:"unblocked,omitempty"` // the accept lifted an "unlinked by you" mark
}

func nodeState(n *Node) *NodeState {
	return &NodeState{Name: n.Name, Label: n.Label, UserLabel: n.UserLabel, Confirmed: n.Confirmed,
		Pinned: n.Pinned, Hidden: n.Hidden, Aliases: append([]string(nil), n.Aliases...)}
}

func (s *NodeState) display() string {
	if s == nil {
		return "the item"
	}
	if s.Label != "" {
		return s.Label
	}
	return s.Name
}

// changedSince: n was renamed, pinned, hidden or got other aliases (a merge
// into it) after the accept left it as s.
func (s *NodeState) changedSince(n *Node) bool {
	if s == nil {
		return false
	}
	if n.Name != s.Name || n.Label != s.Label || n.Pinned != s.Pinned || n.Hidden != s.Hidden || len(n.Aliases) != len(s.Aliases) {
		return true
	}
	for i := range n.Aliases {
		if n.Aliases[i] != s.Aliases[i] {
			return true
		}
	}
	return false
}

// undoKind reports whether accepted proposals of kind can be undone here.
func undoKind(kind string) bool {
	switch kind {
	case PropLink, PropEntity, PropMerge, PropCluster, PropWatchFolder:
		return true
	}
	return false
}

// userTouchedSince: you linked this edge yourself, or accepted another
// proposal that set it, after t.
func userTouchedSince(e *Edge, t int64) bool {
	for _, x := range e.Evidence {
		if (x.Kind == EvUser || x.Kind == EvAccepted) && x.Time > t {
			return true
		}
	}
	return false
}

// setEdgeRecLocked sets a user edge for an accept and records its previous
// state in u. unblock lifts an "unlinked by you" mark on the pair.
func (m *Mind) setEdgeRecLocked(u *AcceptUndo, kind, from, to string, now int64, ev Evidence, unblock bool) {
	g := m.g
	ch := EdgeChange{Kind: kind, From: from, To: to}
	if prev := g.edge(kind, from, to); prev != nil {
		c := copyEdge(prev)
		ch.Prev = &c
	}
	if unblock {
		bk := "block|" + from + "|" + to
		if m.never[bk] {
			ch.Unblocked = true
			delete(m.never, bk)
		}
	}
	if g.setEdge(kind, from, to, 1, SrcUser, now, ev) != nil || ch.Unblocked {
		u.Edges = append(u.Edges, ch)
	}
}

// pruneUndoLocked applies the lifetime of undo data: records older than
// UndoKeepFor, and undoable records beyond the newest UndoKeepMax, keep
// only a marker. Returns whether anything changed.
func (m *Mind) pruneUndoLocked() bool {
	now := m.nowMs()
	var withUndo []*Proposal
	for _, p := range m.props {
		if p.Undo != nil && !p.Undo.Expired {
			withUndo = append(withUndo, p)
		}
	}
	sort.SliceStable(withUndo, func(i, j int) bool { return withUndo[i].Undo.Time > withUndo[j].Undo.Time })
	changed := false
	live := 0
	for _, p := range withUndo {
		u := p.Undo
		old := now-u.Time > UndoKeepFor.Milliseconds()
		if !old && u.Undone == 0 && p.Status == StatusAccepted {
			live++
			if live <= UndoKeepMax {
				continue
			}
		} else if !old {
			continue // undone: kept with its record until it is old
		}
		p.Undo = &AcceptUndo{Time: u.Time, Undone: u.Undone, Expired: true}
		changed = true
	}
	return changed
}

// UndoAccept reverts an accepted link, entity, merge, cluster or watch-folder
// proposal (see the package comment). Returns the proposal.
func (m *Mind) UndoAccept(id string) (Proposal, error) {
	m.undoMu.Lock()
	defer m.undoMu.Unlock()
	m.mu.Lock()
	p := m.findLocked(id)
	if p == nil {
		m.mu.Unlock()
		return Proposal{}, ErrNotFound
	}
	if err := undoableLocked(p); err != nil {
		m.mu.Unlock()
		return Proposal{}, err
	}
	u := *p.Undo
	if p.Kind == PropWatchFolder {
		m.mu.Unlock()
		res, err := m.undoWatchFolder(&u)
		if err != nil {
			return Proposal{}, err
		}
		m.mu.Lock()
		if p = m.findLocked(id); p == nil {
			m.mu.Unlock()
			return Proposal{}, ErrNotFound
		}
		return m.finishUndoLocked(p, &u, res), nil
	}
	var res string
	var err error
	if p.Kind == PropMerge {
		res, err = m.undoMergeLocked(&u)
	} else {
		res, err = m.undoGraphLocked(&u)
	}
	if err != nil {
		m.mu.Unlock()
		return Proposal{}, err
	}
	return m.finishUndoLocked(p, &u, res), nil
}

// finishUndoLocked marks p as undone, unlocks and notifies.
func (m *Mind) finishUndoLocked(p *Proposal, u *AcceptUndo, res string) Proposal {
	nu := *u
	nu.Undone = m.nowMs()
	p.Undo = &nu
	p.Result = res
	m.dirty = true
	out := outProposal(p)
	open := len(m.openLocked())
	m.mu.Unlock()
	m.emit("graph", nil)
	m.emit("proposals", map[string]any{"open": open})
	return out
}

func undoableLocked(p *Proposal) error {
	if p.Status != StatusAccepted {
		return errBad("Only an accepted proposal can be undone")
	}
	if !undoKind(p.Kind) {
		return errBad("Moves, renames and copies moved to the Trash are undone with Edit › Undo (⌘Z)")
	}
	u := p.Undo
	switch {
	case u == nil:
		return errBad("This was accepted before Strom kept what is needed to undo it")
	case u.Undone != 0:
		return errBad("This was already undone")
	case u.Expired:
		return errBad("This is too old to undo: Strom keeps what is needed for %d days, for the last %d accepts",
			int(UndoKeepFor.Hours()/24), UndoKeepMax)
	}
	return nil
}

// undoGraphLocked reverts a link, entity or cluster accept.
func (m *Mind) undoGraphLocked(u *AcceptUndo) (string, error) {
	g := m.g
	label := u.After.display()
	n := g.Nodes[u.Node]
	if u.Node == "" || n == nil {
		return "", errBad("“%s” no longer exists: it was removed or merged into another entity since you accepted. Undo that first", label)
	}
	set := map[string]bool{}
	for _, ch := range u.Edges {
		set[edgeKey(ch.Kind, ch.From, ch.To)] = true
	}
	if u.Created {
		if u.After.changedSince(n) {
			return "", errBad("“%s” was changed since you accepted (renamed, pinned, hidden or merged with another entity), so it stays", label)
		}
		for _, e := range g.edgesOf(n.ID) {
			k := edgeKey(e.Kind, e.From, e.To)
			if (!set[k] && e.Source == SrcUser) || userTouchedSince(e, u.Time) {
				return "", errBad("“%s” has links you made since you accepted, so it stays. Unlink them first to undo", label)
			}
		}
	} else if u.Before != nil && u.After != nil && (u.Before.Label != u.After.Label || u.Before.Name != u.After.Name) &&
		(n.Label != u.After.Label || n.Name != u.After.Name) {
		return "", errBad("“%s” was renamed since you accepted. Rename it back first to undo", n.DisplayName())
	}
	reverted, kept := 0, 0
	for i := len(u.Edges) - 1; i >= 0; i-- {
		ch := u.Edges[i]
		k := edgeKey(ch.Kind, ch.From, ch.To)
		cur := g.Edges[k]
		switch {
		case cur == nil:
			// removed since: it stays removed
		case userTouchedSince(cur, u.Time):
			kept++
			continue
		case ch.Prev == nil:
			g.removeEdgeKey(k)
			reverted++
		default:
			*cur = copyEdge(ch.Prev)
			reverted++
		}
		if ch.Unblocked && g.Edges[k] == nil {
			m.never["block|"+ch.From+"|"+ch.To] = true
		}
	}
	var res string
	if u.Created {
		g.remove(n.ID)
		res = sprintf("Undone: “%s” removed", label)
	} else {
		if b := u.Before; b != nil {
			if n.Kind == KindCluster && (b.Label != u.After.Label || b.Name != u.After.Name) {
				n.Label, n.Name, n.UserLabel = b.Label, b.Name, b.UserLabel
			}
			if !b.Confirmed && n.Confirmed && !m.hasUserEdgeLocked(n.ID) {
				n.Confirmed = false
			}
		}
		res = sprintf("Undone: %d %s to “%s” taken back", reverted, plural(reverted, "link", "links"), n.DisplayName())
	}
	if kept > 0 {
		res += sprintf(" (%d you linked yourself since kept)", kept)
	}
	return res, nil
}

func (m *Mind) hasUserEdgeLocked(id string) bool {
	for _, e := range m.g.edgesOf(id) {
		if e.Source == SrcUser {
			return true
		}
	}
	return false
}

// undoWatchFolder takes a folder an accept added out of the watched roots
// again and gives back the on-demand roots it replaced. Runs without m.mu.
func (m *Mind) undoWatchFolder(u *AcceptUndo) (string, error) {
	dir := u.Folder
	s := m.GetSettings()
	if u.AddedRoot && !containsStr(s.Roots, dir) {
		return "", errBad("Strom Mind no longer watches %s: the folders were changed since you accepted", m.tilde(dir))
	}
	after := s
	after.Roots = nil
	for _, r := range s.Roots {
		if !u.AddedRoot || r != dir {
			after.Roots = append(after.Roots, r)
		}
	}
	// on-demand roots come back first, so what was found in them stays in scope
	if len(u.Extra) > 0 {
		ps := m.passages()
		ps.mu.Lock()
		for r, t := range u.Extra {
			if m.rootOf(after, r) == "" {
				ps.extra[r] = t
				ps.dirty = true
			}
		}
		ps.mu.Unlock()
	}
	if u.AddedRoot {
		roots := after.Roots
		if roots == nil {
			roots = []string{}
		}
		if _, err := m.UpdateSettings(SettingsPatch{Roots: roots}); err != nil {
			return "", err
		}
	}
	// (removing a learned root keeps the learner from suggesting it again for LearnRejectFor)
	return sprintf("Undone: Strom Mind no longer watches %s", m.tilde(dir)), nil
}
