package mind

import (
	"os"
	"path/filepath"
	"testing"
)

// Versions before the Off check in placeFor read files of Off folders
// outside the watched roots on demand and kept their nodes. After an upgrade
// the start-up sweep forgets them (name, path, rule entities, proposals),
// with or without derived data; an allowed on-demand file stays.
func TestStartForgetsOffNodesOutsideRoots(t *testing.T) {
	f := newFix(t)
	makeProjects(f)
	f.index()
	phone := filepath.Join(f.home, "Phone Inbox") // outside the roots, Off
	off := &testModels{off: []string{phone}}
	f.m.SetModels(off)
	leaked := f.write("Phone Inbox/PYCH-12 Salary review.pdf", "x", 0)
	kept := f.write("Phone Drop/PYCH-12 Contract copy.pdf", "x", 0)
	// what the old placeFor did: upsert and process, no Off check
	for _, p := range []string{leaked, kept} {
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		s := f.m.GetSettings()
		f.m.mu.Lock()
		id := f.m.upsertLocked(p, fi, &scanCtx{s: s, seen: map[string]bool{}}).ID
		f.m.mu.Unlock()
		f.m.processFile(bg(), id)
	}
	if n := f.node(leaked); n.Doctype != "" || n.Summary != "" || n.Lang != "" {
		t.Fatalf("setup: the leaked node carries derived data %+v", n)
	}
	if len(f.aboutNames(leaked)) == 0 {
		t.Fatal("setup: no rule entity for the leaked node")
	}
	if err := f.m.Save(); err != nil {
		t.Fatal(err)
	}
	f.reopen()
	f.m.SetModels(off)
	if !f.known(leaked) {
		t.Fatal("setup: the leaked node did not survive the reopen")
	}
	f.m.Start()
	if f.known(leaked) || f.known(phone) {
		t.Errorf("a node of the Off folder outside the roots survived the start")
	}
	if _, err := f.m.NodeInfo(leaked); err == nil {
		t.Errorf("NodeInfo still answers for %s", leaked)
	}
	if !f.known(kept) {
		t.Errorf("the allowed on-demand file %s was forgotten", kept)
	}
	// and the sweep's result is what was saved
	f.reopen()
	f.m.SetModels(off)
	if f.known(leaked) {
		t.Errorf("the leaked node came back after a restart")
	}
}
