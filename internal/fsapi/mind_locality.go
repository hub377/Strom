package fsapi

// Where a folder's files live, for Strom Mind's groups (DESIGN §19.21):
// mind.Options.Locality, fed by the storage classifier (storage.go).
//
//	synced / online-only (iCloud Drive, a ~/Library/CloudStorage folder,
//	a SharePoint library)                          → cloud, the provider's label
//	a network share                                → network, the share's name
//	this Mac's disk, another local disk            → this Mac
//
// A folder is classified by its spelling; one that is not in a known place
// is resolved through symbolic links once (an alias such as ~/OneDrive),
// under the volume probe deadline. Nothing is opened or downloaded. Strom
// Mind caches the answers per folder.
//
// Location.Root of a cloud is the provider's folder with symbolic links
// resolved, whichever spelling the folder asked about had (a home behind a
// link, as /var → /private/var; the ~/OneDrive alias): one cloud, one Root.
// It decides whether an agent is told the provider's label, through the
// agent's scope check, which accepts both spellings of a folder
// (mcpScope.visible), so the decision does not depend on how the home or
// the scope is spelled.

import (
	"context"
	"path/filepath"
	"strings"

	"strom/internal/mind"
	"strom/internal/platform"
)

// syncedRoot returns the label and the folder of the synced root holding p.
func (ix *storageIndex) syncedRoot(p string) (label, root string, ok bool) {
	for _, r := range ix.roots {
		if p == r.prefix || (strings.HasPrefix(p, r.prefix) && p[len(r.prefix)] == '/') {
			return r.label, r.prefix, true
		}
	}
	return "", "", false
}

// mindLocalityText classifies dir by its spelling alone.
func (a *API) mindLocalityText(ix *storageIndex, dir string) (mind.Location, bool) {
	if k, root := a.localityOf(dir); root != "" {
		if k == storageNetwork {
			return mind.Location{Kind: mind.LocNetwork, Label: filepath.Base(root), Root: root}, true
		}
		return mind.Location{}, true // another disk of this Mac
	}
	if l, root, ok := ix.syncedRoot(dir); ok {
		return mind.Location{Kind: mind.LocCloud, Label: l, Root: a.realSyncedRoot(root)}, true
	}
	return mind.Location{}, false
}

// mindLocality is mind.Options.Locality.
func (a *API) mindLocality(dir string) mind.Location {
	dir = filepath.Clean(dir)
	ix := a.storageIndexNow()
	if l, ok := a.mindLocalityText(ix, dir); ok {
		return l
	}
	real, err := runBounded(context.Background(), platform.ExecTimeout("volume-probe"), func() (string, error) {
		return filepath.EvalSymlinks(dir)
	})
	if err == errVolumeStalled {
		// only something that is not on this Mac takes that long
		a.storageState().noteStall()
		return mind.Location{Kind: mind.LocNetwork}
	}
	if err != nil || real == dir {
		return mind.Location{}
	}
	l, _ := a.mindLocalityText(ix, real)
	return l
}

// realSyncedRoot is a synced root with symbolic links resolved (remembered
// per root; the root as given when it cannot be resolved in time).
func (a *API) realSyncedRoot(root string) string {
	st := a.storageState()
	st.mu.Lock()
	r, ok := st.realRoots[root]
	st.mu.Unlock()
	if ok {
		return r
	}
	r, err := runBounded(context.Background(), platform.ExecTimeout("volume-probe"), func() (string, error) {
		return filepath.EvalSymlinks(root)
	})
	if err != nil {
		if err == errVolumeStalled {
			st.noteStall()
		}
		return root // not remembered: asked again next time
	}
	st.mu.Lock()
	if st.realRoots == nil || len(st.realRoots) > 256 {
		st.realRoots = map[string]string{}
	}
	st.realRoots[root] = r
	st.mu.Unlock()
	return r
}
