package mind

// sweepOffOutsideRoots is a start-up step for nodes outside the watched
// roots (the files read on demand, e.g. by the rule action propose-place, and
// their folders) whose folder is set to Off. Versions before the Off check in
// placeFor made such nodes, and nothing else removes them: the scan marks
// gone only what is inside the roots, and sweepOffDerived looks only at files
// that carry derived data. Off means Strom Mind keeps not even the names, so
// these nodes go with everything purgeMatching removes for them (links,
// entities only they kept alive, proposals, recent changes, passages), with
// or without derived data. Inside the roots the next full scan already
// handles them. Only the few on-demand nodes are looked at, so it is cheap.
func (m *Mind) sweepOffOutsideRoots() {
	s := m.GetSettings()
	m.mu.RLock()
	var cands []string
	for _, n := range m.g.Nodes {
		if (n.Kind == KindFile || n.Kind == KindFolder) && n.Path != "" && m.rootOf(s, n.Path) == "" {
			cands = append(cands, n.Path)
		}
	}
	m.mu.RUnlock()
	off := map[string]bool{}
	for _, p := range cands { // no lock held: the link check reads the passage store too
		if ai, _, _ := m.allowedReal(p); !ai {
			off[p] = true
		}
	}
	if len(off) == 0 {
		return
	}
	match := func(p string) bool { return off[p] }
	m.purgeMatching(match, match)
	m.purgeEventsLog(match)
	m.purgePacks(match)
	logf("mind: forgot %d items outside the watched roots in folders set to Off", len(off))
	if err := m.passages().save(true); err != nil {
		logf("mind: sweep: passages: %v", err)
	}
	if err := m.Save(); err != nil {
		logf("mind: sweep: save: %v", err)
	}
}
