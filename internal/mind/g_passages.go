package mind

// Passage store upkeep (WP G): privacy decided on the real file for many
// paths at once, and passage files that no index entry points to.

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// realAllower answers allowedReal for many paths: the real location of a
// folder is resolved once, a file itself only when it is a link. The aliases
// are computed up front, so it can be used while the passage lock is held.
type realAllower struct {
	m       *Mind
	models  Models
	aliases [][2]string
	dirs    map[string]string
}

func (m *Mind) newRealAllower() *realAllower {
	return &realAllower{m: m, models: m.getModels(), aliases: m.pathAliases(), dirs: map[string]string{}}
}

func (a *realAllower) al() [][2]string { return a.aliases }

// allowed is the "ai" answer of allowedReal for p.
func (a *realAllower) allowed(p string) bool {
	if ai, _ := a.models.Allowed(p); !ai {
		return false
	}
	p = filepath.Clean(p)
	var r string
	if isSymlink(p) {
		r = a.m.realPathWith(p, a.al)
	} else {
		dir := filepath.Dir(p)
		rd, ok := a.dirs[dir]
		if !ok {
			rd = a.m.realPathWith(dir, a.al)
			a.dirs[dir] = rd
		}
		r = filepath.Join(rd, filepath.Base(p))
	}
	if r == p {
		return true
	}
	ai, _ := a.models.Allowed(r)
	return ai
}

// Orphan sweep tunables.
var (
	orphanGrace      = time.Hour     // younger files may belong to a file being indexed
	orphanSweepEvery = 6 * time.Hour // at most this often (the sweep lists the folder)
)

// sweepOrphanPassages removes passage files (and temp files of interrupted
// writes) that no index entry points to: left by a crash between writing a
// file's passages and saving the index, or by an index that could not be
// read. force sweeps even when the last sweep is recent. Returns the number
// of files removed.
func (m *Mind) sweepOrphanPassages(force bool) int {
	r := m.rob
	r.mu.Lock()
	if !force && time.Since(r.lastSweep) < orphanSweepEvery {
		r.mu.Unlock()
		return 0
	}
	r.lastSweep = time.Now()
	r.mu.Unlock()
	ps := m.passages()
	dir := filepath.Join(ps.dir, "files")
	ents, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	ps.mu.RLock()
	if !ps.loaded || ps.readOnly { // a newer Strom's passage files are not orphans
		ps.mu.RUnlock()
		return 0
	}
	known := make(map[string]bool, len(ps.files))
	for _, meta := range ps.files {
		known[meta.Key] = true
	}
	ps.mu.RUnlock()
	ps.flightMu.Lock()
	for p := range ps.inflight {
		known[passageKey(p)] = true
	}
	ps.flightMu.Unlock()
	cut := time.Now().Add(-orphanGrace)
	type cand struct{ name, key string }
	var cands []cand
	for _, e := range ents {
		name := e.Name()
		key := ""
		switch {
		case strings.HasPrefix(name, ".") && strings.Contains(name, ".gob.gz.tmp"):
			// temp file of an interrupted write
		case strings.HasSuffix(name, ".gob.gz") && !strings.HasPrefix(name, "."):
			key = strings.TrimSuffix(name, ".gob.gz")
			if known[key] {
				continue
			}
		default:
			continue
		}
		fi, err := e.Info()
		if err != nil || !fi.Mode().IsRegular() || fi.ModTime().After(cut) {
			continue
		}
		cands = append(cands, cand{name, key})
	}
	if len(cands) == 0 {
		return 0
	}
	ps.mu.RLock() // indexed meanwhile?
	for _, meta := range ps.files {
		known[meta.Key] = true
	}
	ps.mu.RUnlock()
	removed := 0
	for _, c := range cands {
		if c.key != "" && known[c.key] {
			continue
		}
		if os.Remove(filepath.Join(dir, c.name)) == nil {
			removed++
		}
	}
	if removed > 0 {
		logf("mind: passages: removed %d orphaned passage file(s)", removed)
	}
	return removed
}
