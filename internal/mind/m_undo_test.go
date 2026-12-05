package mind

import (
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// locked runs fn with the graph locked.
func (f *fix) locked(fn func(g *Graph)) {
	f.m.mu.Lock()
	defer f.m.mu.Unlock()
	fn(f.m.g)
}

func (f *fix) propose(p Proposal) Proposal {
	f.t.Helper()
	out, err := f.m.AddProposals([]Proposal{p}, "user")
	if err != nil || len(out) != 1 {
		f.t.Fatalf("propose %+v: %v %+v", p, err, out)
	}
	return out[0]
}

func (f *fix) accept(id string) AcceptResult {
	f.t.Helper()
	res, err := f.m.Accept(id)
	if err != nil {
		f.t.Fatalf("accept %s: %v", id, err)
	}
	if res.Proposal.Undo == nil || res.Proposal.Undo.Expired {
		f.t.Fatalf("nothing kept to undo: %+v", res.Proposal)
	}
	return res
}

func (f *fix) undoErr(id, want string) {
	f.t.Helper()
	_, err := f.m.UndoAccept(id)
	if err == nil || !IsBadRequest(err) || !strings.Contains(err.Error(), want) {
		f.t.Fatalf("undo %s: err = %v, want %q", id, err, want)
	}
}

func (f *fix) entityByName(name string) *Node {
	var out *Node
	f.locked(func(g *Graph) {
		if n := g.lookupEntity(name); n != nil {
			c := cloneNode(n)
			out = &c
		}
	})
	return out
}

func TestUndoLinkToNewEntity(t *testing.T) {
	f := newFix(t)
	a := f.write("Documents/x/notes a.txt", "one", 0)
	b := f.write("Documents/x/notes b.txt", "two", 0)
	f.index()
	p := f.propose(Proposal{Kind: PropLink, Targets: []string{a, b}, Entity: &EntityRef{Name: "Examplecorp", Type: TypeCustomer}})
	res := f.accept(p.ID)
	if !res.Proposal.Undo.Created || len(res.Proposal.Undo.Edges) != 2 {
		t.Fatalf("undo record %+v", res.Proposal.Undo)
	}
	if e := f.entityByName("Examplecorp"); e == nil || !e.Confirmed {
		t.Fatalf("entity after accept: %+v", e)
	}
	if got := f.aboutNames(a); len(got) != 1 {
		t.Fatalf("links after accept: %v", got)
	}
	out, err := f.m.UndoAccept(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if out.Undo == nil || out.Undo.Undone == 0 || !strings.Contains(out.Result, "Examplecorp") {
		t.Fatalf("after undo: %+v", out)
	}
	if e := f.entityByName("Examplecorp"); e != nil {
		t.Fatalf("entity still there: %+v", e)
	}
	if got := f.aboutNames(a); len(got) != 0 {
		t.Fatalf("links left: %v", got)
	}
	f.undoErr(p.ID, "already undone")
	// the link is not proposed again right away, and the undone state survives a restart
	f.propose2(Proposal{Kind: PropLink, Targets: []string{a, b}, Entity: &EntityRef{Name: "Examplecorp", Type: TypeCustomer}}, 0)
	f.reopen()
	q, _ := f.m.GetProposal(p.ID)
	if q.Undo == nil || q.Undo.Undone == 0 {
		t.Fatalf("after restart: %+v", q.Undo)
	}
	f.undoErr(p.ID, "already undone")
}

// propose2 proposes and expects n stored proposals.
func (f *fix) propose2(p Proposal, n int) {
	f.t.Helper()
	out, _ := f.m.AddProposals([]Proposal{p}, "user")
	if len(out) != n {
		f.t.Fatalf("stored %d proposals, want %d: %+v", len(out), n, out)
	}
}

func TestUndoLinkToExistingEntityRestoresPrevious(t *testing.T) {
	f := newFix(t)
	a := f.write("Documents/x/plan a.txt", "one", 0)
	b := f.write("Documents/x/plan b.txt", "two", 0)
	c := f.write("Documents/x/plan c.txt", "three", 0)
	f.index()
	var eid, ida, idb, idc string
	f.locked(func(g *Graph) {
		e := g.ensureEntity(TypeProject, "Project Testco", "rules", 1)
		eid = e.ID
		ida, idb, idc = g.byPathNode(a).ID, g.byPathNode(b).ID, g.byPathNode(c).ID
		g.setEdge(EdgeAbout, ida, eid, 0.4, SrcInferred, 1, Evidence{Kind: EvDict, Text: "name in the text", Time: 1})
		f.m.never["block|"+idc+"|"+eid] = true // you unlinked c earlier
	})
	p := f.propose(Proposal{Kind: PropLink, Targets: []string{a, b, c}, To: eid})
	res := f.accept(p.ID)
	if res.Proposal.Undo.Created {
		t.Fatal("existing entity recorded as created")
	}
	f.locked(func(g *Graph) {
		if e := g.edge(EdgeAbout, ida, eid); e == nil || e.Source != SrcUser || e.Weight != 1 {
			t.Fatalf("a after accept: %+v", e)
		}
		if f.m.never["block|"+idc+"|"+eid] {
			t.Fatal("block not lifted")
		}
	})
	if _, err := f.m.UndoAccept(p.ID); err != nil {
		t.Fatal(err)
	}
	f.locked(func(g *Graph) {
		e := g.edge(EdgeAbout, ida, eid)
		if e == nil || e.Source != SrcInferred || e.Weight != 0.4 || len(e.Evidence) != 1 {
			t.Fatalf("a's earlier link not restored: %+v", e)
		}
		if g.edge(EdgeAbout, idb, eid) != nil || g.edge(EdgeAbout, idc, eid) != nil {
			t.Fatal("new links left")
		}
		if !f.m.never["block|"+idc+"|"+eid] {
			t.Fatal("block not restored")
		}
		if n := g.Nodes[eid]; n == nil || n.Confirmed {
			t.Fatalf("entity: %+v", n)
		}
	})
}

func TestUndoEntityRefusedAfterLaterUserLink(t *testing.T) {
	f := newFix(t)
	a := f.write("Documents/y/memo a.txt", "one", 0)
	b := f.write("Documents/y/memo b.txt", "two", 0)
	c := f.write("Documents/y/memo c.txt", "three", 0)
	f.index()
	p := f.propose(Proposal{Kind: PropEntity, Targets: []string{a, b}, Entity: &EntityRef{Name: "Testco", Type: TypeCustomer}})
	f.accept(p.ID)
	f.clock.add(time.Minute)
	if _, err := f.m.Link(c, "Testco", "", ""); err != nil {
		t.Fatal(err)
	}
	f.undoErr(p.ID, "links you made since")
	if f.entityByName("Testco") == nil || len(f.aboutNames(a)) != 1 {
		t.Fatal("a refused undo changed something")
	}
	// after unlinking it, the undo works
	if _, err := f.m.Unlink(c, "Testco", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.UndoAccept(p.ID); err != nil {
		t.Fatal(err)
	}
	if f.entityByName("Testco") != nil || len(f.aboutNames(b)) != 0 {
		t.Fatal("entity or links left")
	}
}

func TestUndoEntityRefusedAfterRenameOrMerge(t *testing.T) {
	f := newFix(t)
	a := f.write("Documents/z/doc a.txt", "one", 0)
	f.index()
	p := f.propose(Proposal{Kind: PropEntity, Targets: []string{a}, Entity: &EntityRef{Name: "Person A", Type: TypePerson}})
	f.accept(p.ID)
	e := f.entityByName("Person A")
	if _, err := f.m.Rename(e.ID, "Person B"); err != nil {
		t.Fatal(err)
	}
	f.undoErr(p.ID, "was changed since")
	if f.entityByName("Person B") == nil {
		t.Fatal("renamed entity removed")
	}

	// merged with another entity since: refused, whichever of the two was kept
	b := f.write("Documents/z/doc b.txt", "two", 0)
	c := f.write("Documents/z/doc c.txt", "three", 0)
	f.index()
	q := f.propose(Proposal{Kind: PropEntity, Targets: []string{b}, Entity: &EntityRef{Name: "Testco", Type: TypeCustomer}})
	f.accept(q.ID)
	f.m.Link(c, "Testco Corp", "", TypeCustomer)
	f.m.GenerateProposals()
	mp := mProps(f, PropMerge)
	if len(mp) != 1 {
		t.Fatalf("merge proposals %+v", mp)
	}
	f.accept(mp[0].ID)
	_, err := f.m.UndoAccept(q.ID)
	if err == nil || (!strings.Contains(err.Error(), "no longer exists") && !strings.Contains(err.Error(), "was changed since")) {
		t.Fatalf("undo after merge: %v", err)
	}
	// splitting the merge first makes the entity undoable again
	if _, err := f.m.UndoMerge(mp[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.UndoAccept(q.ID); err != nil {
		t.Fatal(err)
	}
	if f.entityByName("Testco") != nil || f.entityByName("Testco Corp") == nil {
		t.Fatal("wrong entities after both undos")
	}
}

func TestUndoClusterNewAndExisting(t *testing.T) {
	f := newFix(t)
	a := f.write("Documents/c/sheet a.txt", "one", 0)
	b := f.write("Documents/c/sheet b.txt", "two", 0)
	f.index()
	clusters := func() map[string]string {
		out := map[string]string{}
		f.locked(func(g *Graph) {
			for _, n := range g.Nodes {
				if n.Kind == KindCluster {
					out[n.ID] = n.Label
				}
			}
		})
		return out
	}
	before := clusters()
	p := f.propose(Proposal{Kind: PropCluster, Targets: []string{a, b}, Label: "Testco budget"})
	res := f.accept(p.ID)
	cid := res.Proposal.Undo.Node
	if clusters()[cid] != "Testco budget" || !res.Proposal.Undo.Created {
		t.Fatalf("cluster after accept: %v %+v", clusters(), res.Proposal.Undo)
	}
	if _, err := f.m.UndoAccept(p.ID); err != nil {
		t.Fatal(err)
	}
	if got := clusters(); len(got) != len(before) {
		t.Fatalf("clusters after undo: %v (before %v)", got, before)
	}

	// an existing cluster gets its earlier label back; a rename since refuses
	f.locked(func(g *Graph) {
		g.put(&Node{ID: "c:900", Kind: KindCluster, Name: "budget", Label: "budget", Created: 1})
	})
	q := f.propose(Proposal{Kind: PropCluster, Targets: []string{a, b}, To: "c:900", Label: "Examplecorp budget"})
	f.accept(q.ID)
	if clusters()["c:900"] != "Examplecorp budget" {
		t.Fatal(clusters())
	}
	if _, err := f.m.Rename("c:900", "Mine now"); err != nil {
		t.Fatal(err)
	}
	f.undoErr(q.ID, "renamed since")
	if _, err := f.m.Rename("c:900", "Examplecorp budget"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.UndoAccept(q.ID); err != nil {
		t.Fatal(err)
	}
	f.locked(func(g *Graph) {
		n := g.Nodes["c:900"]
		if n == nil || n.Label != "budget" || n.UserLabel || n.Confirmed {
			t.Fatalf("cluster after undo: %+v", n)
		}
		if len(g.filesOf("c:900", 0)) != 0 {
			t.Fatal("members left")
		}
	})
}

func TestUndoWatchFolder(t *testing.T) {
	f := newFix(t)
	dir := f.mkdir("Projects/Demo")
	sub := f.mkdir("Projects/Demo/Sub")
	file := f.write("Projects/Demo/Plan.txt", "a plan", 0)
	f.m.addExtraRoots([]string{sub}) // an on-demand root inside: the accept folds it in
	f.visitDays(dir, 3)
	ps := f.proposeWatch()
	if len(ps) != 1 {
		t.Fatalf("proposals %v", folders(ps))
	}
	res := f.accept(ps[0].ID)
	if u := res.Proposal.Undo; !u.AddedRoot || u.Folder != dir || u.Extra[sub] == 0 {
		t.Fatalf("undo record %+v", u)
	}
	f.index()
	f.node(file)
	if _, err := f.m.UndoAccept(ps[0].ID); err != nil {
		t.Fatal(err)
	}
	s := f.m.GetSettings()
	if has(s.Roots, dir) || has(s.Learned, dir) {
		t.Fatalf("still watched: %v %v", s.Roots, s.Learned)
	}
	if f.m.InScope(file) || f.known(file) {
		t.Fatal("file still in scope")
	}
	f.m.ps.mu.RLock()
	_, back := f.m.ps.extra[sub]
	f.m.ps.mu.RUnlock()
	if !back {
		t.Fatal("on-demand root not given back")
	}
	f.undoErr(ps[0].ID, "already undone")
	// not suggested again right away
	f.visitDays(dir, 3)
	if ps := f.proposeWatch(); len(ps) != 0 {
		t.Fatalf("proposed again: %v", folders(ps))
	}
}

func TestUndoWatchFolderRefusedAfterRemoval(t *testing.T) {
	f := newFix(t)
	dir := f.mkdir("Projects/Demo2")
	f.write("Projects/Demo2/x.txt", "x", 0)
	f.visitDays(dir, 3)
	ps := f.proposeWatch()
	if len(ps) != 1 {
		t.Fatalf("proposals %v", folders(ps))
	}
	f.accept(ps[0].ID)
	var roots []string
	for _, r := range f.m.Roots() {
		if r != dir {
			roots = append(roots, r)
		}
	}
	if _, err := f.m.UpdateSettings(SettingsPatch{Roots: roots}); err != nil {
		t.Fatal(err)
	}
	f.undoErr(ps[0].ID, "no longer watches")
}

func TestUndoRefusedForFileOpsAndOpen(t *testing.T) {
	f := newFix(t)
	a := f.write("Documents/q/a.txt", "one", 0)
	f.index()
	p := f.propose(Proposal{Kind: PropLink, Targets: []string{a}, Entity: &EntityRef{Name: "Examplecorp", Type: TypeCustomer}})
	f.undoErr(p.ID, "Only an accepted proposal")
	if _, err := f.m.UndoAccept("nope"); err != ErrNotFound {
		t.Fatalf("unknown id: %v", err)
	}
	f.m.mu.Lock()
	f.m.props = append(f.m.props, &Proposal{ID: "p-name", Kind: PropName, Status: StatusAccepted, Undo: &AcceptUndo{Time: 1}})
	f.m.mu.Unlock()
	f.undoErr("p-name", "Edit › Undo")
}

func TestUndoPruning(t *testing.T) {
	f := newFix(t)
	defer func(n int) { UndoKeepMax = n }(UndoKeepMax)
	UndoKeepMax = 2
	var ids []string
	for i, name := range []string{"Testco", "Examplecorp", "Sampleco"} {
		x := f.write("Documents/p/"+name+".txt", strings.Repeat("x", i+1), 0)
		f.index()
		p := f.propose(Proposal{Kind: PropLink, Targets: []string{x}, Entity: &EntityRef{Name: name, Type: TypeCustomer}})
		f.accept(p.ID)
		ids = append(ids, p.ID)
		f.clock.add(time.Hour)
	}
	// the oldest beyond the newest two keeps only a marker
	q, _ := f.m.GetProposal(ids[0])
	if q.Undo == nil || !q.Undo.Expired || len(q.Undo.Edges) != 0 {
		t.Fatalf("oldest: %+v", q.Undo)
	}
	f.undoErr(ids[0], "too old")
	if f.entityByName("Testco") == nil {
		t.Fatal("expired undo changed the graph")
	}
	// undone records do not count toward the limit
	if _, err := f.m.UndoAccept(ids[2]); err != nil {
		t.Fatal(err)
	}
	// after 30 days everything is pruned on load
	f.clock.add(UndoKeepFor + time.Hour)
	f.reopen()
	for _, id := range ids[1:] {
		q, _ := f.m.GetProposal(id)
		if q.Undo == nil || !q.Undo.Expired {
			t.Fatalf("%s after 30 days: %+v", id, q.Undo)
		}
	}
	q, _ = f.m.GetProposal(ids[2])
	if q.Undo.Undone == 0 {
		t.Fatal("undone marker lost")
	}
	f.undoErr(ids[1], "too old")
	f.undoErr(ids[2], "already undone")
}

// A store written before undo for every kind: merges carry the earlier
// MergeUndo fields only, other accepts have no undo data.
func TestUndoOldStoreLoads(t *testing.T) {
	f := newFix(t)
	a := f.write("Documents/o/budget a.txt", "one", 0)
	b := f.write("Documents/o/budget b.txt", "two", 0)
	f.index()
	f.m.Link(a, "Testco Corp", "", TypeCustomer)
	f.m.Link(b, "Testco", "", TypeCustomer)
	f.m.GenerateProposals()
	mp := mProps(f, PropMerge)
	if len(mp) != 1 {
		t.Fatalf("merge proposals %+v", mp)
	}
	f.accept(mp[0].ID)
	if err := f.m.Close(); err != nil {
		t.Fatal(err)
	}
	gpath := filepath.Join(f.dir, "graph.json.gz")
	var snap map[string]any
	readGz(t, gpath, &snap)
	props := snap["proposals"].([]any)
	for _, x := range props {
		p := x.(map[string]any)
		if p["kind"] == PropMerge {
			u := p["undo"].(map[string]any)
			old := map[string]any{}
			for _, k := range []string{"keep", "keepAliases", "keepConfirmed", "merged", "time"} {
				if v, ok := u[k]; ok {
					old[k] = v
				}
			}
			p["undo"] = old
		}
	}
	props = append(props, map[string]any{"id": "p-old-link", "kind": "link", "title": "Link", "targets": []string{},
		"status": "accepted", "createdBy": "rules", "created": 1, "decided": t0.UnixMilli(), "confidence": 0.7, "evidence": []string{}})
	snap["proposals"] = props
	writeGz(t, gpath, snap)
	f.open()
	f.undoErr("p-old-link", "before Strom kept")
	if _, err := f.m.UndoMerge(mp[0].ID); err != nil {
		t.Fatal(err)
	}
	if len(f.m.Entities("testco", TypeCustomer, 0)) != 2 {
		t.Fatal("merge from the old store not split")
	}
}

func readGz(t *testing.T, path string, v any) {
	t.Helper()
	fh, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer fh.Close()
	zr, err := gzip.NewReader(fh)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewDecoder(zr).Decode(v); err != nil {
		t.Fatal(err)
	}
}

func writeGz(t *testing.T, path string, v any) {
	t.Helper()
	fh, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := gzip.NewWriter(fh)
	if err := json.NewEncoder(zw).Encode(v); err != nil {
		t.Fatal(err)
	}
	zw.Close()
	fh.Close()
}
