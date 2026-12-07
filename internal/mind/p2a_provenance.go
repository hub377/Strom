package mind

// Read-only accessors for internal/ai (WP P2a, B-03/B-04/B-09): what the
// graph-wide prompts (Ask vocabulary, gardener digest) may contain depends
// on the files each item was derived from. These functions never change
// Mind state.

import (
	"sort"
	"strings"
	"time"
)

// provenance answers "may every file this item came from be sent?".
type provenance struct {
	m     *Mind
	allow func(path string) bool
	memo  map[string]bool
	src   map[string]struct{}
}

func newProvenance(m *Mind, allow func(string) bool) *provenance {
	return &provenance{m: m, allow: allow, memo: map[string]bool{}, src: map[string]struct{}{}}
}

// node reports whether every file behind node id is allowed; the caller
// holds m.mu. Unknown ids carry nothing derived and are allowed.
func (p *provenance) node(id string) bool {
	if ok, seen := p.memo[id]; seen {
		return ok
	}
	n := p.m.g.Nodes[id]
	ok := true
	switch {
	case n == nil:
	case n.Kind == KindFile || n.Kind == KindFolder:
		ok = p.path(n.Path)
	default:
		fs := p.m.g.filesOf(id, 0)
		// an entity or cluster without files has no folder to vouch for its
		// name or label (it may have come from files that are gone or Off)
		ok = len(fs) > 0
		paths := make([]string, 0, len(fs))
		for _, f := range fs {
			if fn := p.m.g.Nodes[f]; fn != nil {
				if !p.allow(fn.Path) {
					ok = false
					break
				}
				paths = append(paths, fn.Path)
			}
		}
		if ok {
			for _, x := range paths {
				p.src[x] = struct{}{}
			}
		}
	}
	p.memo[id] = ok
	return ok
}

// entity reports how an entity may be used in a prompt. Its name is known
// from every file it was found in, so one allowed file is enough to keep it
// (ok); allowed is the number of such files and all says whether every file
// passed. Only allowed files are recorded as sources. An entity without any
// file is left out: nothing says where its name came from (files that were
// deleted or set to Off; a confirmed entity outlives its files), and it
// matches no file anyway. The caller holds m.mu.
func (p *provenance) entity(id string) (ok bool, allowed int, all bool) {
	all = true
	for _, f := range p.m.g.filesOf(id, 0) {
		fn := p.m.g.Nodes[f]
		if fn == nil {
			continue
		}
		if p.allow(fn.Path) {
			allowed++
			p.src[fn.Path] = struct{}{}
		} else {
			all = false
		}
	}
	return allowed > 0, allowed, all
}

// entityOrigin is the Origin of an entity created by accepting a proposal
// of createdBy: "user" only for a name the owner typed himself. A name the
// gardener, a model, an agent or the rules suggested came from what they
// read, and goes with the files it came from (purgeMatching).
func entityOrigin(createdBy string) string {
	switch {
	case createdBy == "user":
		return "user"
	case IsAgentSource(createdBy):
		return "agent"
	case strings.HasPrefix(createdBy, "model:"):
		return "llm"
	case createdBy == "gardener" || strings.HasPrefix(createdBy, "gardener:"):
		return "gardener"
	}
	return "rules"
}

// trimEntity cuts an entity summary to what its allowed files carry: the
// count covers allowed files only, and aliases (whose source file is not
// recorded) are sent only when every file is allowed.
func trimEntity(e *EntityInfo, allowed int, all bool) {
	e.Count = allowed
	if !all {
		e.Aliases = nil
	}
}

// path checks and records one file or folder path.
func (p *provenance) path(path string) bool {
	if path == "" {
		return true
	}
	if !p.allow(path) {
		return false
	}
	p.src[path] = struct{}{}
	return true
}

func (p *provenance) sources() []string {
	out := make([]string, 0, len(p.src))
	for k := range p.src {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// EntitiesFor lists entities of typ (all types when "") that are not
// hidden and occur in at least one file that passes allow, largest first, at
// most limit; counts and aliases are cut to the allowed files (trimEntity).
// sources are the allowed files behind the returned entities.
func (m *Mind) EntitiesFor(typ string, limit int, allow func(path string) bool) (ents []EntityInfo, sources []string) {
	if limit <= 0 {
		limit = 200
	}
	all := m.Entities("", typ, 1000)
	m.mu.RLock()
	defer m.mu.RUnlock()
	pv := newProvenance(m, allow)
	ents = []EntityInfo{}
	for _, e := range all {
		ok, n, every := pv.entity(e.ID)
		if e.Hidden || !ok {
			continue
		}
		trimEntity(&e, n, every)
		ents = append(ents, e)
		if len(ents) >= limit {
			break
		}
	}
	return ents, pv.sources()
}

// DigestFor is Digest restricted to what allow permits: an entity is kept
// through its allowed files (see entity); a cluster (label, entities,
// samples) or decision (title) only when every file it was derived from
// passes allow, because a label or title may quote any member; orphans,
// folders and naming
// patterns only when their own path does; file counts cover allowed files
// only. Every list is cut to max after filtering. sources are the files
// (and folders) behind everything that remains.
func (m *Mind) DigestFor(max int, allow func(path string) bool) (d GardenDigest, sources []string) {
	if max <= 0 {
		max = 50
	}
	d = m.Digest(max * 4) // the filter removes items; start wider, cut afterwards
	m.mu.RLock()
	defer m.mu.RUnlock()
	pv := newProvenance(m, allow)

	clusters := d.Clusters[:0]
	for _, c := range d.Clusters {
		if len(clusters) >= max {
			break
		}
		if !pv.node(c.ID) {
			continue
		}
		clusters = append(clusters, c)
	}
	d.Clusters = clusters

	ents := d.Entities[:0]
	for _, e := range d.Entities {
		if len(ents) >= max {
			break
		}
		ok, n, every := pv.entity(e.ID)
		if e.Hidden || !ok {
			continue
		}
		trimEntity(&e, n, every)
		ents = append(ents, e)
	}
	d.Entities = ents

	orphans := []string{}
	for _, o := range d.Orphans {
		if len(orphans) >= max {
			break
		}
		if pv.path(o) {
			orphans = append(orphans, o)
		}
	}
	d.Orphans = orphans

	folders := d.Folders[:0]
	for _, f := range d.Folders {
		if len(folders) >= max {
			break
		}
		if pv.path(f.Path) {
			folders = append(folders, f)
		}
	}
	d.Folders = folders

	pats := []NamingPattern{}
	for _, np := range d.NamingPatterns {
		if len(pats) >= max {
			break
		}
		if pv.path(np.Folder) {
			pats = append(pats, np)
		}
	}
	d.NamingPatterns = pats

	// decisions: rebuilt from the proposals so their targets can be checked
	d.Accepted, d.Rejected, d.Open = []DigestDecision{}, []DigestDecision{}, []DigestDecision{}
	for i := len(m.props) - 1; i >= 0; i-- {
		pr := m.props[i]
		if pr.Kind == PropWatchFolder {
			continue
		}
		ok := true
		for _, t := range pr.Targets {
			ok = ok && pv.node(t)
		}
		if pr.To != "" {
			ok = ok && pv.node(pr.To)
		}
		if pr.Dest != "" {
			ok = ok && pv.path(pr.Dest)
		}
		if !ok {
			continue
		}
		dd := DigestDecision{Kind: pr.Kind, Title: pr.Title, CreatedBy: pr.CreatedBy, Date: dateOf(max64(pr.Decided, pr.Created))}
		switch pr.Status {
		case StatusAccepted:
			if len(d.Accepted) < 20 {
				d.Accepted = append(d.Accepted, dd)
			}
		case StatusRejected:
			if len(d.Rejected) < 20 {
				d.Rejected = append(d.Rejected, dd)
			}
		case StatusOpen:
			if len(d.Open) < max {
				d.Open = append(d.Open, dd)
			}
		}
	}

	// counts: files behind a hidden path are not counted
	files := 0
	for _, n := range m.g.Nodes {
		if n.Kind != KindFile || n.Gone != 0 {
			continue
		}
		if allow(n.Path) {
			files++
		}
	}
	d.Counts[KindFile] = files
	return d, pv.sources()
}

func dateOf(ms int64) string { return time.UnixMilli(ms).Format("2006-01-02") }
