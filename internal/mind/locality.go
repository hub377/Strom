package mind

// Where a group lives (DESIGN §19.21, "Groups by location").
//
// Strom Mind never mixes locations in a generated group: files stored in a
// cloud (iCloud Drive, each provider folder of ~/Library/CloudStorage,
// SharePoint libraries included) and files on a network share form groups of
// their own, apart from the groups of files on this Mac. A topic that lives
// in both places becomes two clusters with the same label, one of them
// marked with its cloud.
//
// The location of a file is the location of its folder, told by
// Options.Locality (the host's storage classifier; mind does not import it).
// The hook must be cheap: no file is read and nothing is downloaded. Its
// answers are cached per folder for locTTL. Without a hook every file is on
// this Mac and nothing changes.
//
// A cluster keeps its location as Node.Loc, a key:
//
//	""                         this Mac (internal and external disks)
//	"cloud:<provider label>"   "cloud:OneDrive – ExampleOrg", "cloud:iCloud Drive"
//	"network:<share name>"     "network:Example Share"
//
// Entities (projects, customers, people, document types, years) are
// concepts, not locations: they stay single and only report how many of
// their files are elsewhere (TreeNode.Places, EntityInfo.Places).

import (
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Location kinds of the API ("location": {"kind", "label"}).
const (
	LocLocal   = "local"
	LocCloud   = "cloud"
	LocNetwork = "network"
)

// Location is where a folder's files live.
type Location struct {
	// Kind is "" or LocLocal (this Mac), LocCloud or LocNetwork.
	Kind string
	// Label names the cloud or share ("OneDrive – ExampleOrg").
	Label string
	// Root is the folder that makes it so (the provider's folder with links
	// resolved, the volume's root). A scoped client is told Label only when
	// it may see Root; its Visible must accept either spelling of a folder
	// reached through a link (the host's scope check does).
	Root string
}

// Key is the location key kept on clusters ("" on this Mac).
func (l Location) Key() string {
	if l.Kind != LocCloud && l.Kind != LocNetwork {
		return ""
	}
	return l.Kind + ":" + l.Label
}

// LocInfo is the "location" of the API.
type LocInfo struct {
	Kind  string `json:"kind"`
	Label string `json:"label,omitempty"`
}

// locInfoOfKey reads a location key back.
func locInfoOfKey(key string) LocInfo {
	if kind, label, ok := strings.Cut(key, ":"); ok && (kind == LocCloud || kind == LocNetwork) {
		return LocInfo{Kind: kind, Label: label}
	}
	return LocInfo{Kind: LocLocal}
}

// LocCount says how many files of a group or entity live in one location.
type LocCount struct {
	Kind  string `json:"kind"`
	Label string `json:"label,omitempty"`
	Count int    `json:"count"`
	// Paths: the files (virtual listings only, for the view's filter).
	Paths []string `json:"paths,omitempty"`
}

// locRank orders locations: this Mac, clouds, network shares.
func locRank(kind string) int {
	switch kind {
	case LocCloud:
		return 1
	case LocNetwork:
		return 2
	}
	return 0
}

// locLess orders two locations (this Mac first, then per provider).
func locLess(a, b LocInfo) bool {
	if ra, rb := locRank(a.Kind), locRank(b.Kind); ra != rb {
		return ra < rb
	}
	return strings.ToLower(a.Label) < strings.ToLower(b.Label)
}

var locTTL = 10 * time.Minute

type locEntry struct {
	loc Location
	at  time.Time
}

type locCache struct {
	mu   sync.Mutex
	fn   func(dir string) Location
	dirs map[string]locEntry
	// structure: rename and place proposals for cloud and network
	// locations are allowed (cloud_structure.go)
	structure func() bool
}

// SetLocality sets (or replaces) the locality hook; see Options.Locality.
func (m *Mind) SetLocality(fn func(dir string) Location) {
	m.loc.mu.Lock()
	m.loc.fn = fn
	m.loc.dirs = map[string]locEntry{}
	m.loc.mu.Unlock()
}

// hasLocality reports whether a hook is set.
func (m *Mind) hasLocality() bool {
	m.loc.mu.Lock()
	defer m.loc.mu.Unlock()
	return m.loc.fn != nil
}

// locOfDir is the location of folder dir (cached). It takes no Mind lock.
func (m *Mind) locOfDir(dir string) Location {
	m.loc.mu.Lock()
	fn := m.loc.fn
	e, ok := m.loc.dirs[dir]
	m.loc.mu.Unlock()
	if fn == nil {
		return Location{}
	}
	if ok && time.Since(e.at) < locTTL {
		return e.loc
	}
	l := fn(dir) // outside the cache lock: the hook may take a moment
	if l.Kind != LocCloud && l.Kind != LocNetwork {
		l = Location{}
	}
	m.loc.mu.Lock()
	if m.loc.dirs == nil || len(m.loc.dirs) > 200000 {
		m.loc.dirs = map[string]locEntry{}
	}
	m.loc.dirs[dir] = locEntry{l, time.Now()}
	m.loc.mu.Unlock()
	return l
}

// locOfPath is the location of the file at path.
func (m *Mind) locOfPath(path string) Location {
	if path == "" {
		return Location{}
	}
	return m.locOfDir(filepath.Dir(path))
}

// locOfFileLocked is the location of file node id.
func (m *Mind) locOfFileLocked(id string) Location {
	if n := m.g.Nodes[id]; n != nil && n.Kind == KindFile {
		return m.locOfPath(n.Path)
	}
	return Location{}
}

// warmLocality asks the hook for every folder with files, outside the Mind
// lock, so that reclustering (which holds it) finds the answers cached.
func (m *Mind) warmLocality() {
	if !m.hasLocality() {
		return
	}
	dirs := map[string]bool{}
	m.mu.RLock()
	for _, n := range m.g.Nodes {
		if n.Kind == KindFile && n.Gone == 0 && n.Path != "" {
			dirs[filepath.Dir(n.Path)] = true
		}
	}
	m.mu.RUnlock()
	for d := range dirs {
		m.locOfDir(d)
	}
}

// locInfoV is what a client is told about loc: the kind always, the label
// only to the owner or to a scoped client that may see the folder that makes
// it so (a label can hold an account name, "Google Drive – alice@example.com").
func locInfoV(loc Location, vis Visible) LocInfo {
	if loc.Key() == "" {
		return LocInfo{Kind: LocLocal}
	}
	if vis != nil && (loc.Root == "" || !vis(loc.Root)) {
		return LocInfo{Kind: loc.Kind}
	}
	return LocInfo{Kind: loc.Kind, Label: loc.Label}
}

// clusterLocationLocked is the location of cluster n for a client. fs are
// the member files the client sees.
func (m *Mind) clusterLocationLocked(n *Node, fs []string, vis Visible) LocInfo {
	li := locInfoOfKey(n.Loc)
	if vis == nil || li.Kind == LocLocal {
		return li
	}
	for _, f := range fs {
		if l := m.locOfFileLocked(f); l.Key() == n.Loc {
			return locInfoV(l, vis)
		}
	}
	return LocInfo{Kind: li.Kind}
}

// placesLocked counts files per location, this Mac first. Nil when every
// file is on this Mac (the normal case stays clean). withPaths adds the
// paths (virtual listings).
func (m *Mind) placesLocked(fs []string, vis Visible, withPaths bool) []LocCount {
	if !m.hasLocality() {
		return nil
	}
	idx := map[LocInfo]int{}
	var out []LocCount
	elsewhere := false
	for _, f := range fs {
		n := m.g.Nodes[f]
		if n == nil || n.Kind != KindFile {
			continue
		}
		li := locInfoV(m.locOfPath(n.Path), vis)
		i, ok := idx[li]
		if !ok {
			i = len(out)
			idx[li] = i
			out = append(out, LocCount{Kind: li.Kind, Label: li.Label})
		}
		out[i].Count++
		if withPaths {
			out[i].Paths = append(out[i].Paths, n.Path)
		}
		elsewhere = elsewhere || li.Kind != LocLocal
	}
	if !elsewhere {
		return nil
	}
	sort.SliceStable(out, func(i, j int) bool {
		return locLess(LocInfo{out[i].Kind, out[i].Label}, LocInfo{out[j].Kind, out[j].Label})
	})
	return out
}

// majorityLocLocked is the location key most of fs live in; this Mac wins
// when it holds any of them (a group with files here is a group here).
func (m *Mind) majorityLocLocked(fs []string) string {
	cnt := map[string]int{}
	for _, f := range fs {
		cnt[m.locOfFileLocked(f).Key()]++
	}
	if cnt[""] > 0 || len(cnt) == 0 {
		return ""
	}
	best, bn := "", 0
	for _, k := range sortedKeys(cnt) {
		if cnt[k] > bn {
			best, bn = k, cnt[k]
		}
	}
	return best
}

// clusterPlacesLocked is placesLocked for a cluster in location li: nil
// unless the user linked files from elsewhere (every generated member is
// in the cluster's own location).
func (m *Mind) clusterPlacesLocked(fs []string, li LocInfo, vis Visible) []LocCount {
	ps := m.placesLocked(fs, vis, false)
	if len(ps) == 1 && ps[0].Kind == li.Kind && ps[0].Label == li.Label {
		return nil
	}
	return ps
}
