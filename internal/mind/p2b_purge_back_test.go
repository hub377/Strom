package mind

import (
	"path/filepath"
	"testing"
)

// A folder that was Off and is allowed again is analysed again: the purge
// marks its files as not analysed and Reindex queues them.
func TestOffThenAllowedAgainIsReadAgain(t *testing.T) {
	f := newFix(t)
	f.m.Close()
	vault := filepath.Join(f.docs, "Vault")
	tm := &testModels{vectors: true}
	f.open()
	f.m.SetModels(extractModels{tm})
	f.m.SetOSText(nil)
	a := f.write("Documents/Vault/a.txt", "Zephyrine harbour agreement, payroll volume 4711.", 0)
	f.write("Documents/Vault/b.txt", "Another zephyrine memo about harbour tides.", 0)
	f.index()
	if f.node(a).Summary == "" || f.vecCount(vault) != 2 {
		t.Fatalf("setup: summary=%q vecs=%d", f.node(a).Summary, f.vecCount(vault))
	}
	tm.off = []string{vault}
	if n := f.m.PurgeDerived(vault); n != 2 {
		t.Fatalf("purged %d files, want 2", n)
	}
	if f.known(a) || f.vecCount(vault) != 0 {
		t.Fatalf("after purge: known=%v vecs=%d (Off forgets names too)", f.known(a), f.vecCount(vault))
	}
	tm.off = nil
	f.index() // allowed again: the next scan finds the files and reads them
	if nd := f.node(a); nd.Summary == "" || nd.IdxAt == 0 || f.vecCount(vault) != 2 {
		t.Fatalf("allowed again: summary=%q idxAt=%d vecs=%d", nd.Summary, nd.IdxAt, f.vecCount(vault))
	}
}
