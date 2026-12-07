package mind

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// copyBack saves the current content of the files and returns a function
// that writes it back: what an older version, or a purge cut short by a
// crash, left on disk.
func copyBack(t *testing.T, paths ...string) func() {
	t.Helper()
	saved := map[string][]byte{}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("setup: %v", err)
		}
		saved[p] = b
	}
	return func() {
		for p, b := range saved {
			os.MkdirAll(filepath.Dir(p), 0o755)
			os.Chmod(p, 0o600) // pack copies are read-only; only root writes them as they are
			if err := os.WriteFile(p, b, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// After a restart, Strom Mind completes what Off should have removed but a
// purge left on disk (an older version, or a crash or quit between the
// saves): the conversations that drew on the folder, its lines in events.log
// and its copies in context packs, even when none of its files carries
// derived data any more (privacy#6).
func TestStartCompletesPurgeOfOffFolder(t *testing.T) {
	f := newFix(t)
	f.m.Close()
	alpha := filepath.Join(f.docs, "Project Alpha")
	shared := filepath.Join(f.docs, "Shared")
	tm := &testModels{cloud: []string{alpha, shared}}
	f.open()
	hm := &histModels{testModels: tm, msgs: map[string][]ChatMessage{}}
	f.m.SetModels(hm)
	f.m.SetOSText(nil)
	a := f.write("Documents/Project Alpha/contract.txt", "ALPHASECRET merger price 9999 EUR.", 0)
	f.write("Documents/Shared/news.txt", "Public harbour news.", 0)
	f.index()
	f.m.IndexPassagesNow(context.Background())
	hm.steps = []ChatStep{{Provider: "openai", Model: "m", Cloud: true}}
	d, err := f.m.Chat(context.Background(), ChatRequest{Question: "What is the merger price?", Scope: ChatScope{Kind: "folder", Value: alpha}}, ChatEvents{})
	if err != nil {
		t.Fatal(err)
	}
	if !f.chatFileHas(d.ConversationID, "ALPHASECRET") {
		t.Fatal("setup: the conversation does not hold the snippet")
	}
	res, err := f.m.MakePack(PackRequest{Paths: []string{a}, Name: "P", Mode: "copies"})
	if err != nil || res.Copied != 1 {
		t.Fatalf("pack: %+v %v", res, err)
	}
	ev := filepath.Join(f.dir, "events.log")
	restore := copyBack(t, filepath.Join(f.dir, "chats", d.ConversationID+".json"), ev,
		filepath.Join(res.Path, "files", "contract.txt"), filepath.Join(res.Path, "context.json"))
	tm.off = []string{alpha}
	f.m.PurgeDerived(alpha)
	f.m.Close()
	restore()

	f.open()
	f.m.SetModels(&testModels{off: []string{alpha}})
	f.m.SetOSText(nil)
	f.m.Start()
	if f.chatFileHas(d.ConversationID, "ALPHASECRET") {
		t.Errorf("after restart the conversation still holds the Off folder's snippet")
	}
	if b, _ := os.ReadFile(ev); strings.Contains(string(b), "Project Alpha") {
		t.Errorf("after restart events.log still names the Off folder")
	}
	if _, err := os.Stat(filepath.Join(res.Path, "files", "contract.txt")); err == nil {
		t.Errorf("after restart the pack copy of the Off file remains")
	}
}

// The first start of this version compacts the passage index: an older
// version's Forget or Off kept the removed passages as tombstones holding
// their path and every word.
func TestStartCompactsTombstonesOfOlderPurge(t *testing.T) {
	f := newFix(t)
	f.m.Close()
	f.open()
	f.m.SetModels(&testModels{})
	f.m.SetOSText(nil)
	x := f.write("Documents/Gone/x.txt", "The xenoquartzite report of user A.", 0)
	f.write("Documents/Other/y.txt", "Plain text of the other folder.", 0)
	f.index()
	f.m.IndexPassagesNow(context.Background())
	ps := f.m.passages()
	ps.mu.Lock()
	ps.dropLocked(x) // the old purge: BM25 only marks the passages dead
	ps.dirty = true
	ps.mu.Unlock()
	if err := ps.save(true); err != nil {
		t.Fatal(err)
	}
	if !f.savedIndexHas("xenoquartzite") {
		t.Fatal("setup: no tombstone in the saved index")
	}
	f.m.Close()
	f.open()
	f.m.SetModels(&testModels{})
	f.m.SetOSText(nil)
	f.m.Start()
	if f.savedIndexHas("xenoquartzite") {
		t.Errorf("after the first start the saved index still holds the words of a removed file")
	}
}

// The start-up sweep removes the topmost Off folder above an Off file with
// derived data, not only its direct parent: the folder's own node, its lines
// in events.log and the names of its other files (privacy#4).
func TestStartSweepRemovesTopmostOffFolder(t *testing.T) {
	f := newFix(t)
	f.m.Close()
	vault := filepath.Join(f.docs, "Vault")
	tm := &testModels{vectors: true}
	f.open()
	f.m.SetModels(extractModels{tm})
	f.m.SetOSText(nil)
	f.write("Documents/Vault/Sub/a.txt", "Solo zephyrine harbour agreement.", 0)
	f.write("Documents/Other/c.txt", "Plain text of the other folder.", 0)
	f.index()
	f.m.IndexPassagesNow(context.Background())
	f.m.Close()
	f.open()
	// a Models that cannot list its Off folders: only the derived-data
	// sweep runs
	f.m.SetModels(nolist{extractModels{&testModels{off: []string{vault}}}})
	f.m.SetOSText(nil)
	f.m.Start()
	if f.known(vault) {
		t.Errorf("sweep: the Off folder %s is still a node", vault)
	}
	if ev, _ := os.ReadFile(filepath.Join(f.dir, "events.log")); strings.Contains(string(ev), "\"path\":\""+vault+"\"") {
		t.Errorf("sweep: events.log still names the Off folder")
	}
}

// nolist hides OffFolders.
type nolist struct{ m Models }

func (x nolist) Embed(ctx context.Context, p string, t []string) ([][]float32, string, error) {
	return x.m.Embed(ctx, p, t)
}
func (x nolist) ExtractJSON(ctx context.Context, p, task, sys, user string, schema map[string]any, out any) error {
	return x.m.ExtractJSON(ctx, p, task, sys, user, schema, out)
}
func (x nolist) Allowed(p string) (bool, bool) { return x.m.Allowed(p) }

// An entity an older version created by accepting a gardener suggestion was
// recorded as typed by the owner (Origin "user"); the first start of this
// version relabels it from the accept's undo record, so Off removes it with
// the files it came from (privacy#5).
func TestStartRelabelsAcceptedEntitiesOfOlderVersion(t *testing.T) {
	f := newFix(t)
	f.m.Close()
	vault := filepath.Join(f.docs, "Vault")
	f.open()
	f.m.SetModels(&testModels{})
	f.m.SetOSText(nil)
	a := f.write("Documents/Vault/a.txt", "A letter.", 0)
	f.write("Documents/Other/y.txt", "Plain text.", 0)
	f.index()
	ps, err := f.m.AddProposals([]Proposal{{Kind: PropEntity, Targets: []string{a},
		Entity: &EntityRef{Name: "Zorbulon Quaxley", Type: TypePerson}, Confidence: 0.9}}, "gardener")
	if err != nil || len(ps) != 1 {
		t.Fatalf("setup: %v %+v", err, ps)
	}
	if _, err := f.m.Accept(ps[0].ID); err != nil {
		t.Fatal(err)
	}
	f.m.mu.Lock()
	e := f.m.g.lookupEntity("Zorbulon Quaxley")
	if e == nil {
		f.m.mu.Unlock()
		t.Fatal("setup: no entity")
	}
	e.Origin = "user" // what an older version recorded
	f.m.dirty = true
	f.m.mu.Unlock()
	f.m.Close()
	f.open()
	f.m.SetModels(&testModels{off: []string{vault}})
	f.m.SetOSText(nil)
	f.m.Start()
	if f.entityByName("Zorbulon Quaxley") != nil {
		t.Errorf("the accepted gardener name outlived Off")
	}
}

// Off and Forget remove the copies the stores set aside, which still hold
// the purged files: quarantined and previous generations of the graph and
// learn.json, and the copies of the graph and the passage index kept for a
// format change or an unreadable file.
func TestPurgeDropsSetAsideCopies(t *testing.T) {
	for _, forget := range []bool{false, true} {
		t.Run(map[bool]string{false: "off", true: "forget"}[forget], func(t *testing.T) {
			f := newFix(t)
			f.m.Close()
			vault := filepath.Join(f.docs, "Vault")
			tm := &testModels{}
			f.open()
			f.m.SetModels(tm)
			f.m.SetOSText(nil)
			f.write("Documents/Vault/a.txt", "The xenoquartzite letter.", 0)
			f.write("Documents/Other/y.txt", "Plain text.", 0)
			f.index()
			f.m.IndexPassagesNow(context.Background())
			idx := f.m.passages().indexPath()
			copies := []string{
				filepath.Join(f.dir, "graph.json.gz.corrupt-20261201-101010"),
				filepath.Join(f.dir, "graph.json.gz.v1"),
				filepath.Join(f.dir, "learn.json.corrupt-20261201-101010"),
				idx + ".unreadable-1796000000",
				idx + ".v99",
			}
			for _, c := range copies {
				if err := os.WriteFile(c, []byte("Vault/a.txt xenoquartzite"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if forget {
				if _, err := f.m.ForgetFolder(vault); err != nil {
					t.Fatal(err)
				}
			} else {
				tm.off = []string{vault}
				f.m.PurgeDerived(vault)
			}
			for _, c := range copies {
				if _, err := os.Stat(c); err == nil {
					t.Errorf("%s remains", filepath.Base(c))
				}
			}
		})
	}
}
