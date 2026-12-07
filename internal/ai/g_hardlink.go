package ai

import "os"

// Hard links in the privacy evaluator (1.2.0 backlog, AD-5). A regular file
// with more than one hard link is one file under several names: the same
// content may also be reachable inside a folder that is Off or Local, and
// nothing in this path shows which. Such a file therefore gets no more than
// the most restrictive level configured for any folder on the same volume
// (hard links never cross volumes), so a link placed in a Cloud folder can
// never send a file of an Off folder anywhere.

// hardLinkCap returns the cap for fi (ok=false: one link only, or nothing
// configured on its volume).
func hardLinkCap(sn *privSnap, fi os.FileInfo) (match, bool) {
	if fi == nil || !fi.Mode().IsRegular() {
		return match{}, false
	}
	n, dev, ok := linkInfo(fi)
	if !ok || n <= 1 {
		return match{}, false
	}
	var best match
	found := false
	for _, f := range sn.ids {
		if f.fi == nil {
			continue
		}
		if _, fdev, ok := linkInfo(f.fi); !ok || fdev != dev {
			continue
		}
		m := match{level: f.level, source: f.path}
		if !found {
			best, found = m, true
		} else {
			best = moreRestrictive(best, m)
		}
	}
	// configured folders renamed or moved away on this volume count too
	for k, m := range sn.moved {
		if k.Dev != dev {
			continue
		}
		m.explicit = false
		if !found {
			best, found = m, true
		} else {
			best = moreRestrictive(best, m)
		}
	}
	return best, found
}
