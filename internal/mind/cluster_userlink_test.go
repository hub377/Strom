package mind

import (
	"testing"
)

// Files the user linked to a cluster (POST /api/mind/link or an accepted
// link proposal) stay linked when reclustering no longer finds the group:
// user links never decay (§19.10), so the cluster is kept for them.
func TestReclusterKeepsUserLinkedCluster(t *testing.T) {
	f := newFix(t)
	var grp1, grp2 []string
	for _, n := range []string{"a", "b", "c"} {
		grp1 = append(grp1, f.write("Documents/Offers/offer "+n+".txt", "offer "+n, 0))
		grp2 = append(grp2, f.write("Documents/Notes/note "+n+".txt", "note "+n, 0))
	}
	mine := f.write("Documents/Misc/my offer.txt", "mine", 0)
	accepted := f.write("Documents/Misc/other offer.txt", "other", 0)
	f.index()
	ids := func(paths []string) []string {
		var out []string
		for _, p := range paths {
			out = append(out, f.node(p).ID)
		}
		return out
	}
	ids1, ids2 := ids(grp1), ids(grp2)
	var cid string
	f.locked(func(g *Graph) {
		created := f.m.applyClustersLocked([][]string{ids1})
		if len(created) != 1 {
			t.Fatalf("created %v", created)
		}
		cid = created[0]
	})
	if _, err := f.m.Link(mine, cid, "", ""); err != nil {
		t.Fatal(err)
	}
	p := f.propose(Proposal{Kind: PropLink, Targets: []string{accepted}, To: cid})
	f.accept(p.ID)

	// the next run finds only another group: the old one has no match
	f.locked(func(g *Graph) {
		f.m.applyClustersLocked([][]string{ids2})
	})
	if clusterOf(f, mine) != cid || clusterOf(f, accepted) != cid {
		t.Fatalf("user links lost: %q %q (cluster %s)", clusterOf(f, mine), clusterOf(f, accepted), cid)
	}
	f.locked(func(g *Graph) {
		if g.Nodes[cid] == nil {
			t.Fatal("cluster removed")
		}
	})
	if _, err := f.m.UndoAccept(p.ID); err != nil {
		t.Fatalf("undo of the accepted link: %v", err)
	}
	if clusterOf(f, accepted) != "" || clusterOf(f, mine) != cid {
		t.Errorf("after undo: %q %q", clusterOf(f, accepted), clusterOf(f, mine))
	}

	// without any user link left, an unmatched cluster goes as before
	if _, err := f.m.Unlink(mine, cid, ""); err != nil {
		t.Fatal(err)
	}
	f.locked(func(g *Graph) {
		f.m.applyClustersLocked([][]string{ids2})
		if g.Nodes[cid] != nil {
			t.Errorf("cluster without user links kept: %+v", g.Nodes[cid])
		}
	})
}
