package mind

import (
	"path/filepath"
	"testing"
)

// The rule actions "place" and "propose-place" (dry runs included) ask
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
