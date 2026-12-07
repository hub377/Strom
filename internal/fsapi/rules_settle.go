package fsapi

// Folder stability for folder rules (concurrent-actors#1, DESIGN §16.4).
// A file is left for a later run while its size or modification date still
// changes during rulesStableWait. A folder's own size and date say nothing
// about what another app is still writing into it (a Finder copy, an
// unzip, a sync client filling a subfolder), so a "kind is folder" rule
// moved a folder that was only partly there. Folder candidates are now
// fingerprinted (treeSig: item count, total size, newest modification date)
// before the wait and compared after it; a folder whose tree changed is
// left for the next run, like a growing file.

import (
	"context"
	"os"
	"time"
)

// rulesFolderSigBudget bounds the fingerprinting before the wait of one
// rule run. Folders past it (and trees too large or slow to fingerprint,
// see signature) are compared by their own modification date only.
const rulesFolderSigBudget = 2 * time.Second

// folderSigs fingerprints the folder candidates of a rule run, by path.
func folderSigs(ctx context.Context, cands []*ruleItem) map[string]treeSig {
	sigs := map[string]treeSig{}
	deadline := time.Now().Add(rulesFolderSigBudget)
	for _, it := range cands {
		if !it.fi.IsDir() {
			continue
		}
		if ctx.Err() != nil || time.Now().After(deadline) {
			sigs[it.path] = treeSig{isDir: true} // not ok: own date only
			continue
		}
		s, err := signature(it.path)
		if err != nil {
			s = treeSig{isDir: true}
		}
		sigs[it.path] = s
	}
	return sigs
}

// folderSettled reports whether the folder p, now fi, still matches before
// (its fingerprint from before the wait) and before0 (its listing then).
func folderSettled(p string, before treeSig, before0, fi os.FileInfo) bool {
	if !fi.IsDir() || !fi.ModTime().Equal(before0.ModTime()) {
		return false
	}
	if !before.ok {
		return true // too large or slow to fingerprint: own date only
	}
	now, err := signature(p)
	return err == nil && now == before
}
