package mind

// "Do not tidy cloud folders by default" (DESIGN §22.6).
//
// A folder in a cloud (iCloud Drive, a provider folder of
// ~/Library/CloudStorage, a SharePoint library) or on a network share is
// usually shared: its names and its order belong to everyone who uses it,
// and whatever Strom writes there leaves this Mac. Strom Mind therefore
// does not propose to rename a file there or to file a file there (or away
// from there) by itself. The owner can switch this on together with Tidy
// Folder for such folders (the host's setting, Options.CloudStructure).
//
// It covers the proposals Strom makes by itself: the rules generator
// (GenerateProposals) and the gardener. A proposal one of the owner's own
// folder rules asks for ("rule"), and what an agent proposes, stay: the
// owner decides each of those, and the host asks before anything is
// written into a synced folder.

// SetCloudStructure sets the hook that says whether rename and place
// proposals may concern cloud and network locations (nil: never).
func (m *Mind) SetCloudStructure(on func() bool) {
	m.loc.mu.Lock()
	m.loc.structure = on
	m.loc.mu.Unlock()
}

func (m *Mind) cloudStructureOn() bool {
	m.loc.mu.Lock()
	on := m.loc.structure
	m.loc.mu.Unlock()
	return on != nil && on()
}

// cloudStructureLocked reports whether p would rename or file inside a
// cloud or network location: a "name" or "place" proposal with a target
// there, or a "place" whose destination is there.
func (m *Mind) cloudStructureLocked(p *Proposal) bool {
	if p.Kind != PropName && p.Kind != PropPlace {
		return false
	}
	for _, t := range p.Targets {
		if m.locOfFileLocked(t).Key() != "" {
			return true
		}
	}
	return p.Kind == PropPlace && p.Dest != "" && m.locOfDir(p.Dest).Key() != ""
}

// dropCloudStructureLocked removes the proposals Strom must not make by
// itself for cloud and network locations (unless the owner allowed it).
func (m *Mind) dropCloudStructureLocked(cands []*Proposal) []*Proposal {
	if !m.hasLocality() || m.cloudStructureOn() {
		return cands
	}
	keep := cands[:0]
	for _, c := range cands {
		if !m.cloudStructureLocked(c) {
			keep = append(keep, c)
		}
	}
	return keep
}
