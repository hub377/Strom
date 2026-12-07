package mind

import (
	"path/filepath"
	"testing"
)

// The rule action propose-place (its dry run included) asks
// placeFor. A file in a folder set to Off gets no suggestion and leaves no
// trace: no node for it or its folder, no proposal (PRIVACY.md: Strom Mind
// knows nothing about the files of an Off folder, not even their names).
func TestPlaceNeverIndexesOffFolders(t *testing.T) {
	f := newFix(t)
	makeProjects(f)
	f.index()
	private := filepath.Join(f.docs, "Private")
	phone := filepath.Join(f.home, "Phone Inbox") // outside the watched roots
	f.m.SetModels(&testModels{off: []string{private, phone}})
	inRoot := f.write("Documents/Private/PYCH-12 Salary review.pdf", "x", 0)
	outside := f.write("Phone Inbox/PYCH-12 passport scan 2026.pdf", "x", 0)
	before := len(f.m.Proposals("all", 0))
	for _, p := range []string{inRoot, outside} {
		if c, ok, err := f.m.PlaceCandidate(p); ok || err != nil {
			t.Errorf("dry run for %s: ok=%v err=%v %+v", p, ok, err, c)
		}
		if c, ok, err := f.m.ProposePlace(p); ok || err != nil {
			t.Errorf("run for %s: ok=%v err=%v %+v", p, ok, err, c)
		}
		if f.known(p) || f.known(filepath.Dir(p)) {
			t.Errorf("Strom Mind keeps a node for %s or its Off folder", p)
		}
	}
	if after := len(f.m.Proposals("all", 0)); after != before {
		t.Errorf("proposals %d -> %d", before, after)
	}
	f.m.mu.RLock()
	for _, ch := range f.m.changes {
		if within(ch.Path, private) || within(ch.Path, phone) {
			t.Errorf("change log names a file of an Off folder: %+v", ch)
		}
	}
	f.m.mu.RUnlock()

	// an allowed folder outside the roots is still read on demand (§19.11)
	other := f.write("Phone Drop/PYCH-12 Contract copy.pdf", "x", 0)
	if c, ok, err := f.m.PlaceCandidate(other); !ok || err != nil || c.Dest != filepath.Join(f.docs, "Work") {
		t.Errorf("allowed folder: ok=%v err=%v %+v", ok, err, c)
	}
}

// longestPrefixModels: the nearest configured folder decides, like the
// privacy settings (an allowed folder may sit inside an Off one).
type longestPrefixModels struct {
	Lexical
	levels map[string]string // folder -> "off", "local" or "cloud"
}

func (x longestPrefixModels) Allowed(p string) (bool, bool) {
	best := ""
	for k := range x.levels {
		if within(p, k) && len(k) > len(best) {
			best = k
		}
	}
	switch x.levels[best] {
	case "off":
		return false, false
	case "cloud":
		return true, true
	}
	return true, false
}

// Inside a root the scan never walks into an Off folder, so a file of an
// allowed folder below it is unknown too. A placement must not make nodes
// for it, its folder or the Off folder above (upsertLocked adds parent
// folder nodes up to the root).
func TestPlaceSkipsAllowedFolderInsideOff(t *testing.T) {
	f := newFix(t)
	makeProjects(f)
	f.index()
	private := filepath.Join(f.docs, "Private")
	shared := filepath.Join(private, "Shared")
	f.m.SetModels(longestPrefixModels{levels: map[string]string{private: "off", shared: "local"}})
	p := f.write("Documents/Private/Shared/PYCH-12 Contract copy.pdf", "x", 0)
	before := len(f.m.Proposals("all", 0))
	if c, ok, err := f.m.PlaceCandidate(p); ok || err != nil {
		t.Errorf("dry run: ok=%v err=%v %+v", ok, err, c)
	}
	if c, ok, err := f.m.ProposePlace(p); ok || err != nil {
		t.Errorf("run: ok=%v err=%v %+v", ok, err, c)
	}
	for _, q := range []string{p, shared, private} {
		if f.known(q) {
			t.Errorf("Strom Mind keeps a node for %s", q)
		}
	}
	if after := len(f.m.Proposals("all", 0)); after != before {
		t.Errorf("proposals %d -> %d", before, after)
	}
}
