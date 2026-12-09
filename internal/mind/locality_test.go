package mind

import (
	"fmt"
	"math/rand"
	"path/filepath"
	"strings"
	"testing"
)

// Groups by location (locality.go): generated groups never mix files on
// this Mac, in a cloud and on a network share.

const (
	testCloudA = "OneDrive – ExampleOrg"
	testCloudB = "Google Drive – alice@example.com"
	testShare  = "Example Share"
)

// testLocality classifies by folder name: …/CloudA/…, …/CloudB/…, …/Share/….
func testLocality(home string) func(dir string) Location {
	return func(dir string) Location {
		for _, x := range []struct{ seg, kind, label string }{
			{"CloudA", LocCloud, testCloudA}, {"CloudB", LocCloud, testCloudB}, {"Share", LocNetwork, testShare}} {
			root := filepath.Join(home, "Documents", x.seg)
			if dir == root || strings.HasPrefix(dir, root+"/") {
				return Location{Kind: x.kind, Label: x.label, Root: root}
			}
		}
		return Location{}
	}
}

func (f *fix) ids(paths []string) []string {
	var out []string
	for _, p := range paths {
		out = append(out, f.node(p).ID)
	}
	return out
}

// apply makes clusters of the given groups of paths (applyClustersLocked).
func (f *fix) apply(groups ...[]string) (created []string) {
	var gs [][]string
	for _, ps := range groups {
		gs = append(gs, f.ids(ps))
	}
	f.locked(func(g *Graph) { created = f.m.applyClustersLocked(gs) })
	return created
}

// clusterLocs returns, per cluster, its Loc and the location keys of its files.
func clusterLocs(f *fix) map[string][]string {
	out := map[string][]string{}
	f.locked(func(g *Graph) {
		for id, n := range g.Nodes {
			if n.Kind != KindCluster {
				continue
			}
			out[id] = []string{n.Loc}
			for _, fid := range g.filesOf(id, 0) {
				out[id] = append(out[id], f.m.locOfFileLocked(fid).Key())
			}
		}
	})
	return out
}

// noMixedClusters fails when a cluster holds a file of another location than
// its own, and returns the locations that have clusters.
func noMixedClusters(t *testing.T, f *fix, what string) map[string]int {
	t.Helper()
	seen := map[string]int{}
	for id, ks := range clusterLocs(f) {
		seen[ks[0]]++
		for _, k := range ks[1:] {
			if k != ks[0] {
				t.Fatalf("%s: cluster %s (%q) holds a file of %q", what, id, ks[0], k)
			}
		}
	}
	return seen
}

// Property: whatever links the files (similar names, shared entities, files
// used together across locations), no generated cluster holds files of two
// locations, and its Loc is the location of its files. Which groups form
// depends on the random links (and on the file ids, which differ from run to
// run), so nothing is asserted about how many there are: that every location
// gets its groups is TestEveryLocationGetsItsGroups.
func TestClustersNeverMixLocations(t *testing.T) {
	for seed := int64(1); seed <= 6; seed++ {
		t.Run(fmt.Sprint("seed", seed), func(t *testing.T) {
			rnd := rand.New(rand.NewSource(seed))
			f := newFix(t)
			f.m.SetLocality(testLocality(f.home))
			places := []string{"Documents", "Documents/CloudA", "Documents/CloudB", "Documents/Share"}
			topics := []string{"Alpha", "Beta", "Gamma", "Delta"}
			var paths []string
			for i := 0; i < 40+rnd.Intn(40); i++ {
				place, topic := places[rnd.Intn(len(places))], topics[rnd.Intn(len(topics))]
				paths = append(paths, f.write(fmt.Sprintf("%s/%s/%s note %d.txt", place, topic, topic, i), "Project "+topic+" notes", 0))
			}
			f.index()
			ids := f.ids(paths)
			f.locked(func(g *Graph) { // links that ignore where a file is
				now := f.m.nowMs()
				for i := 0; i < 3*len(ids); i++ {
					a, b := ids[rnd.Intn(len(ids))], ids[rnd.Intn(len(ids))]
					kind := []string{EdgeCoUsed, EdgeSimilar, EdgeLinked}[rnd.Intn(3)]
					g.setEdge(kind, a, b, 0.5+rnd.Float64()/2, SrcInferred, now)
				}
				e := g.ensureEntity(TypeProject, "Project Everywhere", "rules", now)
				for _, id := range ids {
					if rnd.Intn(3) > 0 {
						g.setEdge(EdgeAbout, id, e.ID, 0.9, SrcInferred, now)
					}
				}
			})
			for round := 0; round < 2; round++ {
				f.m.Recluster()
				noMixedClusters(t, f, fmt.Sprint("round ", round))
			}
		})
	}
}

// Every location gets its own groups: in each of the four locations six
// files that are all linked to each other (and as strongly to the files of
// the other locations, and all about one project) form a cluster there.
func TestEveryLocationGetsItsGroups(t *testing.T) {
	f := newFix(t)
	f.m.SetLocality(testLocality(f.home))
	places := []string{"Documents", "Documents/CloudA", "Documents/CloudB", "Documents/Share"}
	var paths []string
	for _, place := range places {
		for i := 0; i < 6; i++ {
			paths = append(paths, f.write(fmt.Sprintf("%s/Alpha/alpha note %d.txt", place, i), "Project Alpha notes", 0))
		}
	}
	f.index()
	ids := f.ids(paths)
	f.locked(func(g *Graph) {
		now := f.m.nowMs()
		for _, e := range g.Edges { // only the links made here count: the test decides what is linked
			if e.Kind == EdgeSimilar || e.Kind == EdgeCoUsed || e.Kind == EdgeVersionOf || e.Kind == EdgeDerived || e.Kind == EdgeLinked {
				g.removeEdgeKey(edgeKey(e.Kind, e.From, e.To))
			}
		}
		for i := range ids {
			for j := i + 1; j < len(ids); j++ {
				g.setEdge(EdgeLinked, ids[i], ids[j], 1, SrcInferred, now) // within and across locations alike
			}
		}
		e := g.ensureEntity(TypeProject, "Project Alpha", "rules", now)
		for _, id := range ids {
			g.setEdge(EdgeAbout, id, e.ID, 0.9, SrcInferred, now)
		}
	})
	for round := 0; round < 2; round++ {
		f.m.Recluster()
		seen := noMixedClusters(t, f, fmt.Sprint("round ", round))
		for _, k := range []string{"", "cloud:" + testCloudA, "cloud:" + testCloudB, "network:" + testShare} {
			if seen[k] != 1 {
				t.Fatalf("round %d: %d clusters in %q, want 1 (all: %v)", round, seen[k], k, seen)
			}
		}
	}
	for _, c := range f.m.Clusters(false) {
		if c.Size != 6 {
			t.Errorf("cluster %+v, want the six files of its location", c)
		}
	}
}

// Without a hook nothing is told apart (tests, and hosts without storage
// knowledge): the clusters are what they were.
func TestNoLocalityHookMeansOneLocation(t *testing.T) {
	f := newFix(t)
	var paths []string
	for i := 0; i < 4; i++ {
		paths = append(paths, f.write(fmt.Sprintf("Documents/Alpha/alpha %d.txt", i), "alpha", 0))
		paths = append(paths, f.write(fmt.Sprintf("Documents/CloudA/Alpha/alpha c%d.txt", i), "alpha", 0))
	}
	f.index()
	f.apply(paths)
	cs := f.m.Clusters(false)
	if len(cs) != 1 || cs[0].Size != 8 || cs[0].Location.Kind != LocLocal || cs[0].Places != nil {
		t.Fatalf("clusters %+v", cs)
	}
}

// mixedFixture: a cluster made before locations were kept apart, holding
// four files on this Mac and four in a cloud.
func mixedFixture(t *testing.T) (f *fix, local, cloud []string, cid string) {
	f = newFix(t)
	for i := 0; i < 4; i++ {
		local = append(local, f.write(fmt.Sprintf("Documents/Alpha/alpha %d.txt", i), "alpha", 0))
		cloud = append(cloud, f.write(fmt.Sprintf("Documents/CloudA/Alpha/alpha c%d.txt", i), "alpha", 0))
	}
	f.index()
	cid = f.apply(append(append([]string{}, local...), cloud...))[0]
	return
}

func TestMixedClusterWithUserLabelSplits(t *testing.T) {
	f, local, cloud, cid := mixedFixture(t)
	if _, err := f.m.Rename(cid, "Project Alpha"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.SetHidden(cid, true); err != nil {
		t.Fatal(err)
	}
	f.m.SetLocality(testLocality(f.home)) // the upgrade: Strom now knows where files are
	created := f.apply(local, cloud)
	if len(created) != 1 {
		t.Fatalf("created %v, want the cloud part only", created)
	}
	twin := created[0]
	for _, p := range local {
		if c := clusterOf(f, p); c != cid {
			t.Fatalf("local file in %q, want the old cluster %q", c, cid)
		}
	}
	for _, p := range cloud {
		if c := clusterOf(f, p); c != twin {
			t.Fatalf("cloud file in %q, want the new cluster %q", c, twin)
		}
	}
	f.locked(func(g *Graph) {
		o, n := g.Nodes[cid], g.Nodes[twin]
		if o.Loc != "" || o.Label != "Project Alpha" || !o.UserLabel {
			t.Errorf("local part: %+v", o)
		}
		if n.Loc != "cloud:"+testCloudA || n.Label != "Project Alpha" || !n.UserLabel || !n.Hidden || !n.Confirmed {
			t.Errorf("cloud part: %+v", n)
		}
	})
	// the next run keeps both ids
	if again := f.apply(local, cloud); len(again) != 0 {
		t.Errorf("second run created %v", again)
	}
	cs := f.m.Clusters(true)
	if len(cs) != 2 || cs[0].ID != cid || cs[0].Location != (LocInfo{Kind: LocLocal}) ||
		cs[1].ID != twin || cs[1].Location != (LocInfo{Kind: LocCloud, Label: testCloudA}) || cs[1].Label != "Project Alpha" {
		t.Fatalf("clusters %+v", cs)
	}
	// and it survives a restart
	f.reopen()
	f.m.SetLocality(testLocality(f.home))
	f.locked(func(g *Graph) {
		if g.Nodes[twin] == nil || g.Nodes[twin].Loc != "cloud:"+testCloudA || !f.m.locSplit {
			t.Errorf("after reopen: %+v split=%v", g.Nodes[twin], f.m.locSplit)
		}
	})
}

// End to end: the same topic on this Mac and in a cloud, linked across,
// reclusters into two groups; the one on this Mac keeps the id.
func TestReclusterSplitsMixedCluster(t *testing.T) {
	f, local, cloud, cid := mixedFixture(t)
	l, c := f.ids(local), f.ids(cloud)
	f.locked(func(g *Graph) {
		now := f.m.nowMs()
		for i := range l {
			g.setEdge(EdgeSimilar, l[i], c[i], 0.9, SrcInferred, now)
		}
	})
	f.m.SetLocality(testLocality(f.home))
	f.m.Recluster()
	if c := clusterOf(f, local[0]); c != cid {
		t.Fatalf("local part in %q, want %q", c, cid)
	}
	twin := clusterOf(f, cloud[0])
	if twin == "" || twin == cid {
		t.Fatalf("cloud part in %q", twin)
	}
	for id, ks := range clusterLocs(f) {
		for _, k := range ks[1:] {
			if k != ks[0] {
				t.Fatalf("cluster %s mixes %v", id, ks)
			}
		}
	}
}

// A pinned cluster is frozen (every member is the user's): made before
// locations were kept apart it splits once; a link across locations the
// user makes afterwards is his decision and stays.
func TestPinnedMixedClusterSplitsOnce(t *testing.T) {
	f, _, _, cid := mixedFixture(t)
	if _, err := f.m.Rename(cid, "Project Alpha"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.SetPinned(cid, true); err != nil {
		t.Fatal(err)
	}
	f.m.SetLocality(testLocality(f.home))
	f.m.Recluster()
	// (the files are also grouped afresh: a pinned cluster is left out of reclustering)
	twin := ""
	f.locked(func(g *Graph) {
		for id, n := range g.Nodes {
			if n.Kind == KindCluster && n.Pinned && id != cid {
				twin = id
			}
		}
		for _, fid := range g.filesOf(cid, 0) {
			if k := f.m.locOfFileLocked(fid).Key(); k != "" {
				t.Errorf("the pinned cluster on this Mac still holds a file of %q", k)
			}
		}
		if len(g.filesOf(cid, 0)) != 4 {
			t.Errorf("the pinned cluster holds %d files", len(g.filesOf(cid, 0)))
		}
	})
	if twin == "" {
		t.Fatal("no pinned twin for the cloud part")
	}
	f.locked(func(g *Graph) {
		n := g.Nodes[twin]
		if !n.Pinned || n.Label != "Project Alpha" || !n.UserLabel || n.Loc != "cloud:"+testCloudA || len(g.filesOf(twin, 0)) != 4 {
			t.Fatalf("twin %+v with %d files", n, len(g.filesOf(twin, 0)))
		}
		for _, e := range g.edgesOf(twin, EdgeBelongs) {
			if e.Source != SrcUser {
				t.Errorf("moved membership is no longer the user's: %+v", e)
			}
		}
	})
	// later: the user links a cloud file to the group on this Mac
	extra := f.write("Documents/CloudA/Other/extra.txt", "extra", 0)
	f.index()
	if _, err := f.m.Link(extra, cid, "", ""); err != nil {
		t.Fatal(err)
	}
	f.m.Recluster()
	f.locked(func(g *Graph) {
		if e := g.edge(EdgeBelongs, g.byPathNode(extra).ID, cid); e == nil || e.Source != SrcUser {
			t.Fatalf("the user's link is gone: %+v", e)
		}
	})
	for _, c := range f.m.Clusters(false) {
		if c.ID == cid {
			if c.Location.Kind != LocLocal || len(c.Places) != 2 || fmt.Sprint(c.Places) != fmt.Sprint([]LocCount{{Kind: LocLocal, Count: 4}, {Kind: LocCloud, Label: testCloudA, Count: 1}}) {
				t.Errorf("cluster %+v", c)
			}
		}
	}
}

// A group whose folder moved into a cloud keeps its id and name there.
func TestMovedClusterKeepsIdentity(t *testing.T) {
	f := newFix(t)
	var paths []string
	for i := 0; i < 4; i++ {
		paths = append(paths, f.write(fmt.Sprintf("Documents/CloudA/Alpha/alpha %d.txt", i), "alpha", 0))
	}
	f.index()
	cid := f.apply(paths)[0] // before: seen as on this Mac
	f.m.Rename(cid, "Project Alpha")
	f.m.SetLocality(testLocality(f.home))
	if created := f.apply(paths); len(created) != 0 {
		t.Fatalf("created %v", created)
	}
	f.locked(func(g *Graph) {
		if n := g.Nodes[cid]; n == nil || n.Loc != "cloud:"+testCloudA || n.Label != "Project Alpha" {
			t.Fatalf("cluster %+v", n)
		}
	})
}

// Entities are concepts: one entity, with the count of its files elsewhere.
func TestEntityCloudCounts(t *testing.T) {
	f := newFix(t)
	f.m.SetLocality(testLocality(f.home))
	var paths []string
	for i := 0; i < 3; i++ {
		paths = append(paths, f.write(fmt.Sprintf("Documents/Alpha/alpha %d.txt", i), "alpha", 0))
	}
	paths = append(paths, f.write("Documents/CloudA/Alpha/alpha c.txt", "alpha", 0), f.write("Documents/CloudA/Alpha/alpha d.txt", "alpha", 0),
		f.write("Documents/Share/alpha s.txt", "alpha", 0))
	f.index()
	for _, p := range paths {
		if _, err := f.m.Link(p, "Project Alpha", "", TypeProject); err != nil {
			t.Fatal(err)
		}
	}
	want := []LocCount{{Kind: LocLocal, Count: 3}, {Kind: LocCloud, Label: testCloudA, Count: 2}, {Kind: LocNetwork, Label: testShare, Count: 1}}
	check := func(what string, got []LocCount) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s: places %+v", what, got)
		}
		for i := range want {
			if got[i].Kind != want[i].Kind || got[i].Label != want[i].Label || got[i].Count != want[i].Count {
				t.Fatalf("%s: places %+v", what, got)
			}
		}
	}
	ents := f.m.Entities("Project Alpha", TypeProject, 10)
	if len(ents) != 1 || ents[0].Count != 6 {
		t.Fatalf("entities %+v", ents)
	}
	check("entities", ents[0].Places)
	pg, err := f.m.Entity("Project Alpha", "")
	if err != nil {
		t.Fatal(err)
	}
	check("page", pg.List.Places)
	if len(pg.List.Places[1].Paths) != 2 || len(pg.List.Places[0].Paths) != 3 {
		t.Errorf("listing paths %+v", pg.List.Places)
	}
	tree, _ := f.m.Tree("", false)
	found := false
	for _, grp := range tree {
		for _, n := range grp.Children {
			if n.Kind == KindEntity && n.Label == "Project Alpha" {
				found = true
				check("tree", n.Places)
				if n.Location != nil {
					t.Errorf("an entity has no location: %+v", n.Location)
				}
			}
		}
	}
	if !found {
		t.Fatal("entity not in the tree")
	}
	// an entity wholly on this Mac stays clean
	if _, err := f.m.Link(paths[0], "Project Beta", "", TypeProject); err != nil {
		t.Fatal(err)
	}
	if e := f.m.Entities("Project Beta", TypeProject, 10); len(e) != 1 || e[0].Places != nil {
		t.Fatalf("local entity %+v", e)
	}
}

// The sidebar order: groups on this Mac, then per cloud, then shares.
func TestTreeOrdersClustersByLocation(t *testing.T) {
	f := newFix(t)
	f.m.SetLocality(testLocality(f.home))
	mk := func(dir string, n int) []string {
		var ps []string
		for i := 0; i < n; i++ {
			ps = append(ps, f.write(fmt.Sprintf("%s/doc %d.txt", dir, i), "doc", 0))
		}
		return ps
	}
	share, b, a, here := mk("Documents/Share/S", 6), mk("Documents/CloudB/B", 5), mk("Documents/CloudA/A", 4), mk("Documents/Here", 3)
	f.index()
	f.apply(share, b, a, here)
	kids, err := f.m.Tree("group:clusters", false)
	if err != nil || len(kids) != 4 {
		t.Fatalf("tree %v %+v", err, kids)
	}
	var got []string
	for _, k := range kids {
		got = append(got, k.Location.Kind+"/"+k.Location.Label)
	}
	want := []string{"local/", "cloud/" + testCloudB, "cloud/" + testCloudA, "network/" + testShare} // "Google…" < "OneDrive…"
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("order %v, want %v", got, want)
	}
}

// Agents see the same separation, but a provider's label (it can hold an
// account name) only when the provider's folder is in their scope.
func TestAgentSeesLocationKindNotAccountLabel(t *testing.T) {
	f := newFix(t)
	f.m.SetLocality(testLocality(f.home))
	var cloud, here []string
	for i := 0; i < 4; i++ {
		cloud = append(cloud, f.write(fmt.Sprintf("Documents/CloudB/Alpha/Shared/alpha %d.txt", i), "alpha", 0))
		here = append(here, f.write(fmt.Sprintf("Documents/Alpha/alpha %d.txt", i), "alpha", 0))
	}
	f.index()
	f.apply(here, cloud)
	for _, p := range append(append([]string{}, cloud...), here...) {
		if _, err := f.m.Link(p, "Project Alpha", "", TypeProject); err != nil {
			t.Fatal(err)
		}
	}
	root := filepath.Join(f.home, "Documents", "CloudB")
	sub := Visible(func(p string) bool { return strings.HasPrefix(p, filepath.Join(root, "Alpha", "Shared")+"/") }) // a folder inside the provider's
	all := Visible(func(p string) bool { return p == root || strings.HasPrefix(p, root+"/") })                      // the provider's folder itself
	for name, tc := range map[string]struct {
		vis   Visible
		label string
	}{"sub-folder": {sub, ""}, "provider folder": {all, testCloudB}} {
		cs := f.m.Clusters(false, tc.vis)
		if len(cs) != 1 || cs[0].Location != (LocInfo{Kind: LocCloud, Label: tc.label}) {
			t.Errorf("%s: clusters %+v", name, cs)
		}
		kids, _ := f.m.Tree("group:clusters", false, tc.vis)
		if len(kids) != 1 || *kids[0].Location != (LocInfo{Kind: LocCloud, Label: tc.label}) {
			t.Errorf("%s: tree %+v", name, kids)
		}
		ents := f.m.Entities("", TypeProject, 10, tc.vis)
		if len(ents) != 1 || fmt.Sprint(ents[0].Places) != fmt.Sprint([]LocCount{{Kind: LocCloud, Label: tc.label, Count: 4}}) {
			t.Errorf("%s: entities %+v", name, ents)
		}
		vl, err := f.m.List(cs[0].ID, "", tc.vis)
		if err != nil || *vl.Location != (LocInfo{Kind: LocCloud, Label: tc.label}) || len(vl.Places) != 1 || vl.Places[0].Label != tc.label {
			t.Errorf("%s: list %v %+v", name, err, vl)
		}
	}
}
