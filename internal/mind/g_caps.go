package mind

// Caps and expiry for Strom Mind's growing stores (WP G). Applied when the
// stores are loaded (so a store written by an earlier version shrinks to the
// limits at the next start) and as they grow.

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Store limits (tests change them).
var (
	closedPropTTL   = 365 * 24 * time.Hour // decided proposals are kept this long…
	maxRejectedSigs = 5000                 // remembered rejections (newest kept)
	rejectedTTL     = 2 * 365 * 24 * time.Hour
	maxStatKeys     = 5000 // learning statistics per kind/feature
	maxChats        = 500  // stored conversations (newest kept)
	maxChatTurns    = 400  // messages per conversation (oldest pairs dropped)
	maxMemChats     = 100  // conversations held in memory when history is off
)

// pruneStoresLocked applies the caps to the proposal store (m.mu held).
func (m *Mind) pruneStoresLocked() {
	now := m.now()
	// decided proposals: at most keepClosedProps, none older than
	// closedPropTTL (an accepted merge that can still be split is kept)
	cut := now.Add(-closedPropTTL).UnixMilli()
	kept := m.props[:0]
	for _, p := range m.props {
		if p.Status != StatusOpen && p.Undo == nil {
			when := p.Decided
			if when == 0 {
				when = p.Created
			}
			if when > 0 && when < cut {
				m.dirty = true
				continue
			}
		}
		kept = append(kept, p)
	}
	for i := len(kept); i < len(m.props); i++ {
		m.props[i] = nil
	}
	m.props = kept
	if before := len(m.props); before > 0 {
		m.trimClosedLocked()
		if len(m.props) != before {
			m.dirty = true
		}
	}
	// rejected signatures: expire, then keep the newest
	rcut := now.Add(-rejectedTTL).UnixMilli()
	for k, t := range m.rejected {
		if t < rcut {
			delete(m.rejected, k)
			m.dirty = true
		}
	}
	if len(m.rejected) > maxRejectedSigs {
		keys := sortedKeys(m.rejected)
		sort.SliceStable(keys, func(i, j int) bool { return m.rejected[keys[i]] > m.rejected[keys[j]] })
		for _, k := range keys[maxRejectedSigs:] {
			delete(m.rejected, k)
		}
		m.dirty = true
	}
	// learning statistics: the kind totals always stay; of the feature
	// statistics those with the most decisions are kept
	if len(m.stats) > maxStatKeys {
		var feats []string
		for k := range m.stats {
			if strings.Contains(k, "|") {
				feats = append(feats, k)
			}
		}
		sort.Strings(feats)
		sort.SliceStable(feats, func(i, j int) bool {
			a, b := m.stats[feats[i]], m.stats[feats[j]]
			return a.Acc+a.Rej > b.Acc+b.Rej
		})
		keep := maxStatKeys - (len(m.stats) - len(feats))
		if keep < 0 {
			keep = 0
		}
		if keep < len(feats) {
			for _, k := range feats[keep:] {
				delete(m.stats, k)
			}
			m.dirty = true
		}
	}
	// "never link this file to this entity": only while both exist
	for k := range m.never {
		if !strings.HasPrefix(k, "block|") {
			continue
		}
		rest := strings.TrimPrefix(k, "block|")
		i := strings.LastIndex(rest, "|") // entity ids never hold "|"; a path-based file id may
		if i < 0 || m.g.Nodes[rest[:i]] == nil || m.g.Nodes[rest[i+1:]] == nil {
			delete(m.never, k)
			m.dirty = true
		}
	}
}

// prune applies the conversation caps: at most maxChats stored (oldest by
// last update removed), at most maxMemChats in memory.
func (c *chatStore) prune() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	removed := 0
	if len(c.mem) > maxMemChats {
		ids := make([]string, 0, len(c.mem))
		for id := range c.mem {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return c.mem[ids[i]].Updated > c.mem[ids[j]].Updated })
		for _, id := range ids[maxMemChats:] {
			delete(c.mem, id)
		}
	}
	ents, err := os.ReadDir(c.dir)
	if err != nil {
		return 0
	}
	type stored struct {
		id string
		t  time.Time
	}
	var all []stored
	for _, e := range ents {
		id := strings.TrimSuffix(e.Name(), ".json")
		if !strings.HasSuffix(e.Name(), ".json") || !chatIDRe.MatchString(id) {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		all = append(all, stored{id, fi.ModTime()})
	}
	if len(all) <= maxChats {
		return 0
	}
	sort.Slice(all, func(i, j int) bool {
		if !all[i].t.Equal(all[j].t) {
			return all[i].t.After(all[j].t)
		}
		return all[i].id > all[j].id
	})
	for _, s := range all[maxChats:] {
		if _, live := c.mem[s.id]; live {
			continue
		}
		if os.Remove(filepath.Join(c.dir, s.id+".json")) == nil {
			removed++
		}
	}
	return removed
}

// capTurns drops the oldest question/answer pairs beyond maxChatTurns
// (c.mu held).
func capTurns(cv *Conversation) {
	if len(cv.Turns) <= maxChatTurns {
		return
	}
	drop := len(cv.Turns) - maxChatTurns
	if drop%2 == 1 {
		drop++ // keep question and answer together
	}
	cv.Turns = append([]Turn(nil), cv.Turns[min(drop, len(cv.Turns)):]...)
}
