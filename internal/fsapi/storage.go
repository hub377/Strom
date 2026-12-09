package fsapi

// Where an item's data lives (DESIGN §15.7, "Where your files are").
//
// Entry "storage" (omitted = on this Mac's own disk, the normal case):
//
//	"synced"   — inside iCloud Drive (~/Library/Mobile Documents) or a File
//	             Provider folder (~/Library/CloudStorage/<provider>): a copy
//	             is on this Mac and the same item lives online.
//	"online"   — a cloud placeholder whose content is not on this Mac
//	             (SF_DATALESS, platform.IsDataless); opening it downloads it.
//	"network"  — on a network share (SMB/AFP/NFS/WebDAV volume: statfs
//	             without MNT_LOCAL), i.e. not on this Mac at all.
//	"external" — on another local disk in /Volumes (USB/Thunderbolt disk,
//	             SD card, disk image): on this Mac, not online. The list
//	             shows no mark for it (calm default); Get Info and the path
//	             bar name the disk.
//
// /api/list and /api/info also answer "stored": {"kind", "label"} for the
// listed folder / the item ("label": "OneDrive – ExampleOrg", "iCloud
// Drive", the share or disk name).
//
// Cost: the synced roots are a short prefix list rebuilt at most every
// storageIndexTTL (one ReadDir of ~/Library/CloudStorage, under the volume
// probe deadline); "online" comes from the stat the listing already did;
// the locality of a mounted volume is one statfs of its root, cached per
// volume for volumeLocalityTTL. Paths reached through a symbolic link (an
// alias of a cloud folder such as ~/OneDrive) are resolved once per parent
// folder per request, at most storageResolveMax folders. Nothing is ever
// opened or downloaded.

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"strom/internal/platform"
)

const (
	storageSynced   = "synced"
	storageOnline   = "online"
	storageNetwork  = "network"
	storageExternal = "external"
)

var (
	storageIndexTTL   = 10 * time.Second
	volumeLocalityTTL = 60 * time.Second
	storageResolveMax = 64
)

// volumeLocality reports where a mounted volume's root lives: storageNetwork,
// storageExternal or "" (this Mac's internal disk, or not a mount point).
// Platform-specific default; tests replace it.
var volumeLocality = mountLocality

// storedDesc is the "stored" object of /api/list and /api/info.
type storedDesc struct {
	Kind  string `json:"kind"`
	Label string `json:"label,omitempty"`
}

type syncRoot struct{ prefix, label string }

type storageIndex struct {
	roots []syncRoot // longest prefix first
	at    time.Time
}

type storageState struct {
	mu   sync.Mutex
	idx  *storageIndex
	vols map[string]volLoc
	// realRoots: synced roots with links resolved (mind_locality.go)
	realRoots map[string]string
	// probe stalls (Settings › Health): a probe that ran into the volume
	// probe deadline (a stalled cloud provider or network volume)
	stalls    int
	lastStall time.Time
}

// noteStall counts a storage probe that ran into its deadline.
func (st *storageState) noteStall() {
	st.mu.Lock()
	st.stalls++
	st.lastStall = time.Now()
	st.mu.Unlock()
}

// storageStalls reports the probe stalls since the start (Health).
func (a *API) storageStalls() (n int, last time.Time) {
	v, ok := a.lookupState("storage")
	if !ok {
		return 0, time.Time{}
	}
	st := v.(*storageState)
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.stalls, st.lastStall
}

type volLoc struct {
	kind string
	at   time.Time
}

func (a *API) storageState() *storageState {
	return a.State("storage", func() any { return &storageState{vols: map[string]volLoc{}} }).(*storageState)
}

// storageIndexNow returns the synced-root index, rebuilding it when stale.
func (a *API) storageIndexNow() *storageIndex {
	st := a.storageState()
	st.mu.Lock()
	idx := st.idx
	st.mu.Unlock()
	if idx != nil && time.Since(idx.at) < storageIndexTTL {
		return idx
	}
	nidx, err := runBounded(context.Background(), platform.ExecTimeout("volume-probe"), func() (*storageIndex, error) {
		return buildStorageIndex(a.opts.Home), nil
	})
	if err != nil {
		st.noteStall()
	}
	if err != nil || nidx == nil {
		// a stalled provider: keep what we had, or at least iCloud Drive
		if idx != nil {
			return idx
		}
		nidx = &storageIndex{roots: homeSyncRoots(a.opts.Home, nil), at: time.Now()}
	}
	st.mu.Lock()
	st.idx = nidx
	st.mu.Unlock()
	return nidx
}

// homeSyncRoots lists the synced roots for every spelling of home.
func homeSyncRoots(home string, providers []place) []syncRoot {
	homes := []string{filepath.Clean(home)}
	if r, err := filepath.EvalSymlinks(home); err == nil && r != homes[0] {
		homes = append(homes, r)
	}
	var out []syncRoot
	for _, h := range homes {
		out = append(out, syncRoot{filepath.Join(h, "Library", "Mobile Documents"), "iCloud Drive"})
		for _, p := range providers {
			out = append(out, syncRoot{filepath.Join(cloudStorageDir(h), filepath.Base(p.Path)), p.Name})
		}
	}
	return out
}

// buildStorageIndex reads ~/Library/CloudStorage (names only) and checks
// whether iCloud Drive holds Desktop & Documents (macOS keeps links to
// ~/Desktop and ~/Documents in iCloud Drive while that option is on).
func buildStorageIndex(home string) *storageIndex {
	providers := listCloudStorage(cloudStorageDir(home))
	roots := homeSyncRoots(home, providers)
	for _, p := range providers { // a provider folder that is a link: its target too
		if t, err := filepath.EvalSymlinks(p.Path); err == nil && t != p.Path {
			roots = append(roots, syncRoot{t, p.Name})
		}
	}
	icd := iCloudDriveDir(home)
	for _, d := range []string{"Desktop", "Documents"} {
		link := filepath.Join(icd, d)
		li, err := os.Lstat(link)
		if err != nil || li.Mode()&os.ModeSymlink == 0 {
			continue
		}
		t, err := filepath.EvalSymlinks(link)
		if err != nil {
			continue
		}
		local := filepath.Join(home, d)
		if lr, err := filepath.EvalSymlinks(local); err == nil && lr == t {
			roots = append(roots, syncRoot{local, "iCloud Drive"}, syncRoot{t, "iCloud Drive"})
		}
	}
	sort.SliceStable(roots, func(i, j int) bool { return len(roots[i].prefix) > len(roots[j].prefix) })
	return &storageIndex{roots: roots, at: time.Now()}
}

// synced returns the label of the synced root holding p.
func (ix *storageIndex) synced(p string) (string, bool) {
	for _, r := range ix.roots {
		if p == r.prefix || (strings.HasPrefix(p, r.prefix) && p[len(r.prefix)] == '/') {
			return r.label, true
		}
	}
	return "", false
}

// localityOf returns the cached locality of the volume holding p (paths in
// /Volumes only; everything else is this Mac's own disk).
func (a *API) localityOf(p string) (kind, root string) {
	root = volumeRootOf(p)
	if root == "" {
		return "", ""
	}
	st := a.storageState()
	st.mu.Lock()
	v, ok := st.vols[root]
	st.mu.Unlock()
	if ok && time.Since(v.at) < volumeLocalityTTL {
		return v.kind, root
	}
	if a.isStalled(root) {
		return storageNetwork, root // only network volumes stall
	}
	locality := volumeLocality // read here: the probe may outlive its deadline
	k, err := runBounded(context.Background(), platform.ExecTimeout("volume-probe"), func() (string, error) {
		return locality(root), nil
	})
	if err != nil {
		k = storageNetwork
		st.noteStall()
	}
	st.mu.Lock()
	st.vols[root] = volLoc{k, time.Now()}
	st.mu.Unlock()
	return k, root
}

// storageClassifier classifies many paths of one request, resolving each
// linked parent folder at most once.
type storageClassifier struct {
	a        *API
	ix       *storageIndex
	resolved map[string]string
}

// storageClassifiersMade counts classifiers (tests: one per answer, not per row).
var storageClassifiersMade atomic.Int64

func (a *API) newStorageClassifier() *storageClassifier {
	storageClassifiersMade.Add(1)
	return &storageClassifier{a: a, ix: a.storageIndexNow(), resolved: map[string]string{}}
}

// textual classifies p by its spelling alone.
func (c *storageClassifier) textual(p string) (kind, label string) {
	if k, root := c.a.localityOf(p); k != "" {
		return k, filepath.Base(root)
	}
	if l, ok := c.ix.synced(p); ok {
		return storageSynced, l
	}
	return "", ""
}

// realpath resolves p through symbolic links (memoised, bounded).
func (c *storageClassifier) realpath(p string) string {
	if r, ok := c.resolved[p]; ok {
		return r
	}
	if len(c.resolved) >= storageResolveMax {
		return p
	}
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		r = p
	}
	c.resolved[p] = r
	return r
}

// classify returns where p lives. dataless: the item is a cloud placeholder
// (from the stat already done); link: p itself is a symbolic link.
func (c *storageClassifier) classify(p string, dataless, link bool) (kind, label string) {
	kind, label = c.textual(p)
	if kind == "" {
		// an alias spelling (~/OneDrive → ~/Library/CloudStorage/…, a link
		// into /Volumes): classify the real location of the parent folder,
		// or of the item itself when it is a link
		var real string
		if link {
			real = c.realpath(p)
		} else if d := filepath.Dir(p); d != p {
			if rd := c.realpath(d); rd != d {
				real = filepath.Join(rd, filepath.Base(p))
			}
		}
		if real != "" && real != p {
			kind, label = c.textual(real)
		}
	}
	if dataless && kind != storageNetwork {
		return storageOnline, label
	}
	return kind, label
}

// markStorage fills Entry.Storage for es.
func (a *API) markStorage(es []Entry) {
	if len(es) == 0 {
		return
	}
	c := a.newStorageClassifier()
	for i := range es {
		es[i].Storage, _ = c.classify(es[i].Path, es[i].Cloud == cloudNotDownloaded, es[i].IsSymlink)
	}
}

// storedOf describes where the folder or item p lives, resolving p itself
// through links (one EvalSymlinks per request; callers that have the item's
// stat pass dataless).
func (a *API) storedOf(p string, dataless bool) storedDesc {
	k, l := a.newStorageClassifier().classify(p, dataless, true)
	if k == "" {
		return storedDesc{Kind: "local"}
	}
	return storedDesc{Kind: k, Label: l}
}

// storageKind is the Entry.Storage value of d ("" on this Mac's disk).
func storageKind(d storedDesc) string {
	if d.Kind == "local" {
		return ""
	}
	return d.Kind
}

// markPlaceStorage fills place.Storage for the sidebar: every Cloud item is
// synced, a volume gets its cached locality (one that did not answer is
// treated as a network share: local disks don't stall), Quick access items
// and pins are classified by path (~/Desktop synced by iCloud Drive, a pin
// on a share). Missing pins are left alone (nothing to stat).
func (a *API) markPlaceStorage(quick, cloud, vols []place) {
	for i := range cloud {
		cloud[i].Storage = storageSynced
	}
	for i := range vols {
		if vols[i].Unreachable {
			vols[i].Storage = storageNetwork
		} else {
			vols[i].Storage, _ = a.localityOf(vols[i].Path)
		}
	}
	c := a.newStorageClassifier()
	for i := range quick {
		if !quick[i].Missing && !quick[i].Unreachable {
			quick[i].Storage, _ = c.classify(quick[i].Path, false, false)
		} else if quick[i].Unreachable {
			quick[i].Storage = storageNetwork
		}
	}
}
