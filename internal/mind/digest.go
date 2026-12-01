package mind

// Gardener digest (§19.9): a compact graph summary for the garden model.

import (
	"sort"
	"time"
)

// GardenDigest is the input of the gardener prompt.
type GardenDigest struct {
	Generated      string            `json:"generated"`
	Counts         map[string]int    `json:"counts"`
	Clusters       []DigestCluster   `json:"clusters"`
	Entities       []EntityInfo      `json:"entities"`
	Accepted       []DigestDecision  `json:"accepted"`
	Rejected       []DigestDecision  `json:"rejected"`
	NamingPatterns []NamingPattern   `json:"namingPatterns"`
	Orphans        []string          `json:"orphans"` // paths of files without entity/cluster
	Folders        []DigestFolder    `json:"folders"`
	Open           []DigestDecision  `json:"open"`
	Stats          map[string]*Stat  `json:"stats"`
	Kinds          map[string]string `json:"kinds"` // proposal kind → JSON shape hint
}

// DigestCluster is one cluster in the digest.
type DigestCluster struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Size     int      `json:"size"`
	Entities []string `json:"entities"`
	Samples  []string `json:"samples"` // file paths
}

// DigestDecision is a proposal summary.
type DigestDecision struct {
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	CreatedBy string `json:"createdBy"`
	Date      string `json:"date"`
}

// DigestFolder is a folder with its file count.
type DigestFolder struct {
	Path  string `json:"path"`
	Files int    `json:"files"`
}

// Digest returns a compact summary; max bounds every list (default 50).
func (m *Mind) Digest(max int) GardenDigest {
	if max <= 0 {
		max = 50
	}
	d := GardenDigest{Generated: m.now().Format(time.RFC3339), Counts: map[string]int{}, Clusters: []DigestCluster{}, Entities: []EntityInfo{},
		Accepted: []DigestDecision{}, Rejected: []DigestDecision{}, Orphans: []string{}, Folders: []DigestFolder{}, Open: []DigestDecision{},
		Stats: map[string]*Stat{}, Kinds: map[string]string{
			PropLink:    `{"kind":"link","targets":[file paths],"to":"entity or cluster id"}`,
			PropEntity:  `{"kind":"entity","entity":{"name":"…","type":"customer|project|person|topic"},"targets":[file paths]}`,
			PropMerge:   `{"kind":"merge","targets":[entity id to keep, entity ids to merge]}`,
			PropName:    `{"kind":"name","targets":[file path],"newName":"…"}`,
			PropPlace:   `{"kind":"place","targets":[file paths],"dest":"folder path"}`,
			PropCluster: `{"kind":"cluster","targets":[file paths],"label":"…"}`,
			PropVersion: `{"kind":"version","targets":[newest file path, older file paths…]}`,
		}}
	for _, c := range m.Clusters(false) {
		if len(d.Clusters) >= max {
			break
		}
		d.Clusters = append(d.Clusters, DigestCluster{ID: c.ID, Label: c.Label, Size: c.Size, Entities: c.Entities})
	}
	ents := m.Entities("", "", max*2)
	for _, e := range ents {
		if e.Type == TypeYear || len(d.Entities) >= max {
			continue
		}
		d.Entities = append(d.Entities, e)
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	folderFiles := map[string]int{}
	for _, n := range m.g.Nodes {
		if n.Gone != 0 {
			continue
		}
		d.Counts[n.Kind]++
		if n.Kind == KindFile {
			if p := m.g.Nodes[m.parentOf(n.ID)]; p != nil {
				folderFiles[p.Path]++
			}
		}
	}
	d.Counts["edge"] = len(m.g.Edges)
	for i := range d.Clusters {
		for j, f := range m.filesByDateLocked(m.g.filesOf(d.Clusters[i].ID, 0)) {
			if j >= 5 {
				break
			}
			d.Clusters[i].Samples = append(d.Clusters[i].Samples, f.Path)
		}
	}
	for i := len(m.props) - 1; i >= 0; i-- {
		p := m.props[i]
		if p.Kind == PropWatchFolder {
			continue // folders outside the watched roots never reach a model
		}
		dd := DigestDecision{Kind: p.Kind, Title: p.Title, CreatedBy: p.CreatedBy, Date: time.UnixMilli(max64(p.Decided, p.Created)).Format("2006-01-02")}
		switch p.Status {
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
	d.NamingPatterns = m.namingPatternsLocked()
	if len(d.NamingPatterns) > max {
		d.NamingPatterns = d.NamingPatterns[:max]
	}
	if d.NamingPatterns == nil {
		d.NamingPatterns = []NamingPattern{}
	}
	for _, n := range m.liveFilesLocked() {
		if len(d.Orphans) >= max {
			break
		}
		meaningful := false
		for _, e := range m.g.edgesOf(n.ID, EdgeAbout, EdgeBelongs) {
			if en := m.g.Nodes[e.To]; en != nil && e.From == n.ID && en.Type != TypeYear && en.Type != TypeDoctype {
				meaningful = true
				break
			}
		}
		if !meaningful {
			d.Orphans = append(d.Orphans, n.Path)
		}
	}
	for p, c := range folderFiles {
		d.Folders = append(d.Folders, DigestFolder{p, c})
	}
	sort.Slice(d.Folders, func(i, j int) bool {
		if d.Folders[i].Files != d.Folders[j].Files {
			return d.Folders[i].Files > d.Folders[j].Files
		}
		return d.Folders[i].Path < d.Folders[j].Path
	})
	if len(d.Folders) > max {
		d.Folders = d.Folders[:max]
	}
	for _, k := range []string{PropLink, PropEntity, PropMerge, PropName, PropPlace, PropCluster, PropVersion} {
		if s := m.stats[k]; s != nil {
			c := *s
			d.Stats[k] = &c
		}
	}
	return d
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
