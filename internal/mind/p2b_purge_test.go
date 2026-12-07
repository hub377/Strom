package mind

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// extractModels extracts a summary and entities from the text: "solo" gives
// an entity only this file has, "shared" one that two files have.
type extractModels struct{ *testModels }

func (x extractModels) ExtractJSON(_ context.Context, _ string, _ string, _ string, user string, _ map[string]any, out any) error {
	ex, ok := out.(*extraction)
	if !ok {
		return ErrNoModel
	}
	ex.Summary = "Summary: confidential harbour matters"
	ex.Lang = "en"
	ex.Doctype = "agreement"
	lower := strings.ToLower(user)
	add := func(name string) {
		ex.Entities = append(ex.Entities, struct {
			Name string `json:"name"`
			Type string `json:"type"`
		}{name, TypeCustomer})
	}
	if strings.Contains(lower, "solo") {
		add("Solo Canaryexample Corp")
	}
	if strings.Contains(lower, "shared") {
		add("Shared Canaryexample Corp")
	}
	return nil
}

func (f *fix) hasEntity(name string) bool {
	f.m.mu.RLock()
	defer f.m.mu.RUnlock()
	for _, n := range f.m.g.Nodes {
		if n.Kind == KindEntity && n.Name == name {
			return true
		}
	}
	return false
}

func (f *fix) vecCount(prefix string) int {
	f.m.mu.RLock()
	defer f.m.mu.RUnlock()
	n := 0
	for id := range f.m.vecs {
		if node := f.m.g.Nodes[id]; node != nil && within(node.Path, prefix) {
			n++
		}
	}
	return n
}

func TestPurgeDerivedOnOff(t *testing.T) {
	f := newFix(t)
	f.m.Close()
	vault := filepath.Join(f.docs, "Vault")
	tm := &testModels{vectors: true}
	f.open()
	f.m.SetModels(extractModels{tm})
	f.m.SetOSText(nil)
	a := f.write("Documents/Vault/a.txt", "Solo and shared zephyrine harbour agreement, payroll volume 4711.", 0)
	b := f.write("Documents/Vault/b.txt", "Another zephyrine memo about harbour tides.", 0)
	c := f.write("Documents/Other/c.txt", "Shared harbour agreement of the other folder.", 0)
	f.index()
	f.m.IndexPassagesNow(context.Background())
	// before: everything is there
	if f.node(a).Summary == "" || !f.hasEntity("Solo Canaryexample Corp") || !f.hasEntity("Shared Canaryexample Corp") || f.vecCount(vault) != 2 {
		t.Fatalf("setup: summary=%q solo=%v shared=%v vecs=%d", f.node(a).Summary, f.hasEntity("Solo Canaryexample Corp"), f.hasEntity("Shared Canaryexample Corp"), f.vecCount(vault))
	}
	st := f.m.IndexStatus()
	if st.Files != 3 {
		t.Fatalf("passages: %+v", st)
	}
	res, err := f.m.MakePack(PackRequest{Paths: []string{a, c}, Name: "P", Mode: "copies"})
	if err != nil || res.Copied != 2 {
		t.Fatalf("pack: %+v %v", res, err)
	}
	evBefore, _ := os.ReadFile(filepath.Join(f.dir, "events.log"))
	if !strings.Contains(string(evBefore), "Vault") {
		t.Fatalf("setup: events.log has no Vault entry: %s", evBefore)
	}
	docsBefore, _ := os.ReadDir(filepath.Join(f.dir, "passages", "files"))
	if len(docsBefore) != 3 {
		t.Fatalf("stored passage texts: %d", len(docsBefore))
	}

	// the folder becomes Off
	tm.off = []string{vault}
	start := time.Now()
	n := f.m.PurgeDerived(vault)
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("purge took %v", d)
	}
	if n != 2 {
		t.Errorf("purged files = %d, want 2", n)
	}
	checkGone := func(when string) {
		t.Helper()
		for _, p := range []string{a, b} {
			if f.known(p) {
				t.Errorf("%s: %s is still known to Strom Mind (Off forgets names too)", when, p)
			}
			if _, err := f.m.PassageAt(p, 0, "", ""); err == nil {
				t.Errorf("%s: passages of %s", when, p)
			}
		}
		if f.known(vault) {
			t.Errorf("%s: the Off folder itself is still a node", when)
		}
		if f.vecCount(vault) != 0 {
			t.Errorf("%s: vectors of Vault files remain", when)
		}
		if f.hasEntity("Solo Canaryexample Corp") {
			t.Errorf("%s: entity learned only from Vault remains", when)
		}
		if !f.hasEntity("Shared Canaryexample Corp") {
			t.Errorf("%s: entity with another source disappeared", when)
		}
		if got := f.aboutNames(c); len(got) == 0 {
			t.Errorf("%s: c lost its entity edge", when)
		}
		ps := f.m.passages()
		ps.mu.RLock()
		for p := range ps.files {
			if within(p, vault) {
				t.Errorf("%s: passage index has %s", when, p)
			}
		}
		for p := range ps.bm.ByFile {
			if within(p, vault) {
				t.Errorf("%s: BM25 index has %s", when, p)
			}
		}
		for p := range ps.vecs {
			if within(p, vault) {
				t.Errorf("%s: passage vectors of %s", when, p)
			}
		}
		ps.mu.RUnlock()
		docs, _ := os.ReadDir(filepath.Join(f.dir, "passages", "files"))
		if len(docs) != 1 {
			t.Errorf("%s: %d stored passage texts, want 1", when, len(docs))
		}
		res, _ := f.m.Retrieve(context.Background(), "zephyrine harbour agreement", ChatScope{Kind: "all"}, 8, nil)
		for _, s := range res.Sources {
			if within(s.Path, vault) {
				t.Errorf("%s: retrieval returns %s", when, s.Path)
			}
		}
	}
	checkGone("after purge")
	// the pack copy of the Vault file and its facts are gone, the other file stays
	if _, err := os.Stat(filepath.Join(res.Path, "files", "a.txt")); err == nil {
		t.Error("pack copy of a Vault file remains")
	}
	if _, err := os.Stat(filepath.Join(res.Path, "files", "c.txt")); err != nil {
		t.Errorf("pack copy of the other file removed: %v", err)
	}
	pj, _ := os.ReadFile(filepath.Join(res.Path, "context.json"))
	md, _ := os.ReadFile(filepath.Join(res.Path, "CONTEXT.md"))
	if strings.Contains(string(pj), "confidential harbour") && strings.Count(string(pj), "confidential harbour") > 1 {
		t.Errorf("pack facts of the Vault file remain: %s", pj)
	}
	if strings.Contains(string(md), "Solo Canaryexample") {
		t.Errorf("CONTEXT.md keeps the entity: %s", md)
	}
	// events.log: the folder's paths are removed and nothing new is written
	ev, _ := os.ReadFile(filepath.Join(f.dir, "events.log"))
	if strings.Contains(string(ev), "Vault") {
		t.Errorf("events.log still names the folder: %s", ev)
	}
	f.write("Documents/Vault/a.txt", "Changed content of a zephyrine agreement.", time.Hour)
	f.write("Documents/Vault/new.txt", "A brand new file in the folder.", 2*time.Hour)
	f.clock.add(time.Hour)
	f.index()
	f.m.IndexPassagesNow(context.Background())
	f.m.ReconcilePassages()
	f.m.Close()
	ev, _ = os.ReadFile(filepath.Join(f.dir, "events.log"))
	if strings.Contains(string(ev), "Vault") {
		t.Errorf("events.log got a Vault entry after Off: %s", ev)
	}
	// nothing came back through the later scan/inference, and a restart does not bring it back
	f.open()
	f.m.SetModels(extractModels{tm})
	f.m.SetOSText(nil)
	checkGone("after restart")
	if f.known(filepath.Join(vault, "new.txt")) {
		t.Error("a new file in the Off folder became known to Strom Mind")
	}
	// idempotent
	if n := f.m.PurgeDerived(vault); n != 0 && n != 3 { // nodes without derived data may still be counted
		t.Logf("second purge touched %d", n)
	}
	checkGone("after second purge")
}

// a folder that is Off but still has derived data (crash, older version) is
// cleaned at start-up
func TestStartSweepPurgesOffFolders(t *testing.T) {
	f := newFix(t)
	f.m.Close()
	vault := filepath.Join(f.docs, "Vault")
	tm := &testModels{vectors: true}
	f.open()
	f.m.SetModels(extractModels{tm})
	f.m.SetOSText(nil)
	a := f.write("Documents/Vault/a.txt", "Solo zephyrine harbour agreement.", 0)
	f.write("Documents/Other/c.txt", "Plain text of the other folder.", 0)
	f.index()
	f.m.IndexPassagesNow(context.Background())
	if f.node(a).Summary == "" || f.vecCount(vault) == 0 {
		t.Fatal("setup")
	}
	f.m.Close()
	f.open()
	f.m.SetModels(extractModels{&testModels{off: []string{vault}}})
	f.m.SetOSText(nil)
	f.m.Start() // NoWatch: only the start-up sweep runs
	if f.known(a) || f.vecCount(vault) != 0 || f.hasEntity("Solo Canaryexample Corp") {
		t.Errorf("sweep: known=%v vecs=%d entity=%v", f.known(a), f.vecCount(vault), f.hasEntity("Solo Canaryexample Corp"))
	}
	if _, err := f.m.PassageAt(a, 0, "", ""); err == nil {
		t.Error("sweep: passages remain")
	}
	// persisted
	f.m.Close()
	f.open()
	if f.known(a) || f.vecCount(vault) != 0 || f.hasEntity("Solo Canaryexample Corp") {
		t.Error("sweep result not persisted")
	}
	if _, err := f.m.PassageAt(a, 0, "", ""); err == nil {
		t.Error("sweep: passages came back after restart")
	}
}
