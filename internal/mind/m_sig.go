package mind

// Stable proposal signatures (B3-12) and the source of a proposal (G1-08).

import (
	"sort"
	"strings"
)

// AgentConfidenceCap is the highest confidence an agent-made proposal keeps.
const AgentConfidenceCap = 0.5

// NameOnlyConfidenceCap is the confidence of a place or topic suggestion
// that rests on similar names alone. It is below the lowest inbox threshold
// (0.35), so such a suggestion is never shown or filed automatically.
const NameOnlyConfidenceCap = 0.3

// maxAgentTargets bounds the files of one agent proposal.
const maxAgentTargets = 20

// IsAgentSource reports whether createdBy names an agent (an MCP client).
func IsAgentSource(createdBy string) bool {
	return createdBy == "agent" || strings.HasPrefix(createdBy, "agent:")
}

// SourceLabel is the text the UI shows for who made a proposal:
// "strom" (the rules), "gardener", "model: <name>", "agent: <client>".
func SourceLabel(createdBy string) string {
	switch {
	case createdBy == "" || createdBy == "rules" || createdBy == "rule" || createdBy == "learning" || createdBy == "strom":
		return "strom"
	case createdBy == "gardener" || strings.HasPrefix(createdBy, "gardener:"):
		return "gardener"
	case strings.HasPrefix(createdBy, "model:"):
		return "model: " + strings.TrimSpace(strings.TrimPrefix(createdBy, "model:"))
	case createdBy == "agent":
		return "agent"
	case strings.HasPrefix(createdBy, "agent:"):
		return "agent: " + strings.TrimSpace(strings.TrimPrefix(createdBy, "agent:"))
	}
	return createdBy
}

// outProposal is cloneProposal plus the source label for older proposals.
func outProposal(p *Proposal) Proposal {
	c := cloneProposal(p)
	if c.Source == "" {
		c.Source = SourceLabel(c.CreatedBy)
	}
	return c
}

// stableKeyLocked identifies a target independent of its node id: a file by
// its path (a safe save gives the file a new id, not a new path), anything
// else by its id.
func (m *Mind) stableKeyLocked(id string) string {
	if n := m.g.Nodes[id]; n != nil && n.Kind == KindFile && n.Path != "" {
		return "p:" + n.Path
	}
	return id
}

// sigLocked identifies "the same proposal" for dedupe and suppression.
func (m *Mind) sigLocked(p *Proposal) string {
	switch {
	case p.Kind == PropWatchFolder:
		return p.Kind + "|" + p.Folder
	case p.Kind == PropCluster && p.To != "":
		return p.Kind + "|" + p.To
	case p.Kind == PropEntity && p.Entity != nil:
		return p.Kind + "|" + p.Entity.Type + ":" + aliasKey(p.Entity.Name)
	}
	ts := make([]string, len(p.Targets))
	for i, t := range p.Targets {
		ts[i] = m.stableKeyLocked(t)
	}
	sort.Strings(ts) // the same set is the same change, whichever file is kept
	x := p.To
	if p.Entity != nil {
		x += "|" + p.Entity.Type + ":" + aliasKey(p.Entity.Name)
	}
	return p.Kind + "|" + strings.Join(ts, ",") + "|" + x + "|" + p.Dest + "|" + p.NewName
}

// resigLocked recomputes the signature of every kept proposal from its
// current targets, carries rejections over to the new signature and closes
// open proposals that have become duplicates. Call it before dedupe and
// suppression checks.
func (m *Mind) resigLocked() {
	open := map[string]*Proposal{}
	for _, p := range m.props {
		if p.Kind == PropWatchFolder {
			continue
		}
		if ns := m.sigLocked(p); ns != p.Sig {
			if t, ok := m.rejected[p.Sig]; ok {
				if _, have := m.rejected[ns]; !have {
					m.rejected[ns] = t
				}
			}
			p.Sig = ns
			m.dirty = true
		}
		if p.Status == StatusOpen {
			if q := open[p.Sig]; q != nil {
				// never two open proposals for the same change: keep the first
				p.Status, p.Decided = StatusStale, m.nowMs()
				m.dirty = true
				continue
			}
			open[p.Sig] = p
		}
	}
}

// rekeyProposalsLocked follows a file whose node id changed (safe save,
// restore, volume change): proposal targets, stamps ids, signatures and the
// rejected / never-suggest sets. observe.go's rekeyLocked should call it
// after the graph is rekeyed; resigLocked repairs the signatures anyway.
func (m *Mind) rekeyProposalsLocked(old, nu string) {
	for _, p := range m.props {
		for i, t := range p.Targets {
			if t == old {
				p.Targets[i] = nu
			}
		}
		if p.To == old {
			p.To = nu
		}
	}
	for k, v := range m.never {
		if !strings.HasPrefix(k, "block|") {
			continue
		}
		parts := strings.Split(k, "|")
		if len(parts) != 3 || (parts[1] != old && parts[2] != old) {
			continue
		}
		if parts[1] == old {
			parts[1] = nu
		}
		if parts[2] == old {
			parts[2] = nu
		}
		delete(m.never, k)
		m.never[strings.Join(parts, "|")] = v
	}
	m.resigLocked()
}

// entityStop are words that name what a file is (or how it was made), not
// what it is about: they never become a topic.
var entityStop = map[string]bool{
	"screenshot": true, "screenshots": true, "bildschirmfoto": true, "bildschirmaufnahme": true, "snimek": true,
	"obrazovky": true, "image": true, "images": true, "photo": true, "photos": true, "foto": true, "fotka": true,
	"scan": true, "scans": true, "scanned": true, "scannen": true, "sken": true, "export": true, "exported": true,
	"download": true, "downloads": true, "untitled": true, "unbenannt": true, "bez": true, "nazvu": true,
	"dokument": true, "dokumente": true, "document": true, "documents": true, "copy": true, "kopie": true,
	"file": true, "datei": true, "soubor": true, "new": true, "neu": true, "temp": true, "tmp": true, "backup": true,
}
