package mind

import (
	"path/filepath"
	"testing"
)

// An entity or cluster without any file has no folder to vouch for it: it
// is left out of the graph-wide prompts (Ask vocabulary, gardener digest),
// whoever confirmed it (privacy#5).
func TestZeroFileItemsStayOutOfGraphWidePrompts(t *testing.T) {
	f := newFix(t)
	a := f.write("Documents/Other/a.txt", "plain text", 0)
	f.index()
	if _, err := f.m.Link(a, "Project Alpha", "", TypeProject); err != nil {
		t.Fatal(err)
	}
	f.m.mu.Lock()
	e := f.m.g.Nodes[entityID(TypeProject, "Project Alpha")]
	if e == nil {
		f.m.mu.Unlock()
		t.Fatal("setup: no entity")
	}
	e.Confirmed = true
	for _, ed := range f.m.g.edgesOf(e.ID) {
		f.m.g.removeEdgeKey(edgeKey(ed.Kind, ed.From, ed.To))
	}
	f.m.g.put(&Node{ID: "c:901", Kind: KindCluster, Name: "alpha items", Label: "Alpha items", Confirmed: true, Created: 1})
	f.m.mu.Unlock()
	all := func(string) bool { return true }
	ents, _ := f.m.EntitiesFor("", 100, all)
	for _, x := range ents {
		if x.Name == "Project Alpha" {
			t.Errorf("EntitiesFor lists an entity without files: %+v", x)
		}
	}
	d, _ := f.m.DigestFor(50, all)
	for _, x := range d.Entities {
		if x.Name == "Project Alpha" {
			t.Errorf("DigestFor lists an entity without files: %+v", x)
		}
	}
	for _, c := range d.Clusters {
		if c.ID == "c:901" {
			t.Errorf("DigestFor lists a cluster without files: %+v", c)
		}
	}
}

// Off and Forget remove the entities and clusters that only the purged
// files kept, confirmed or not; a name the owner typed himself stays
// (privacy#5, mind#5).
func TestPurgeRemovesConfirmedLeftovers(t *testing.T) {
	for _, forget := range []bool{false, true} {
		name := "off"
		if forget {
			name = "forget"
		}
		t.Run(name, func(t *testing.T) {
			f := newFix(t)
			f.m.Close()
			vault := filepath.Join(f.docs, "Vault")
			tm := &testModels{}
			f.open()
			f.m.SetModels(extractModels{tm})
			f.m.SetOSText(nil)
			a := f.write("Documents/Vault/2026-03 Invoice ZEPH-77.txt", "Solo zephyrine harbour invoice.", 0)
			b := f.write("Documents/Vault/2026-04 Offer ZEPH-77.txt", "Solo zephyrine harbour offer.", 0)
			c := f.write("Documents/Other/c.txt", "Plain text of the other folder.", 0)
			f.index()
			if _, err := f.m.Link(a, "Project Alpha", "", TypeProject); err != nil {
				t.Fatal(err)
			}
			// a name the gardener suggested and the owner accepted came from a
			// model, not from the owner
			for _, x := range []struct{ name, by string }{{"Person B", "gardener"}, {"Person C", "user"}} {
				ps, err := f.m.AddProposals([]Proposal{{Kind: PropEntity, Targets: []string{b},
					Entity: &EntityRef{Name: x.name, Type: TypePerson}, Confidence: 0.9}}, x.by)
				if err != nil || len(ps) != 1 {
					t.Fatalf("setup: propose %s: %v %+v", x.name, err, ps)
				}
				if _, err := f.m.Accept(ps[0].ID); err != nil {
					t.Fatal(err)
				}
			}
			zeph, solo := f.entityByName("ZEPH-77"), f.entityByName("Solo Canaryexample Corp")
			if zeph == nil || solo == nil {
				t.Fatalf("setup: zeph=%v solo=%v", zeph, solo)
			}
			f.m.mu.Lock()
			f.m.g.Nodes[zeph.ID].Confirmed = true
			f.m.g.Nodes[solo.ID].Pinned = true
			now := f.m.nowMs()
			f.m.g.put(&Node{ID: "c:901", Kind: KindCluster, Name: "zephyrine", Label: "Zephyrine harbour", Confirmed: true, Created: 1})
			f.m.g.put(&Node{ID: "c:902", Kind: KindCluster, Name: "mixed", Label: "Mixed", Created: 1})
			f.m.g.setEdge(EdgeBelongs, f.m.idOfPath(a), "c:901", 1, SrcInferred, now)
			f.m.g.setEdge(EdgeBelongs, f.m.idOfPath(b), "c:901", 1, SrcInferred, now)
			f.m.g.setEdge(EdgeBelongs, f.m.idOfPath(a), "c:902", 1, SrcInferred, now)
			f.m.g.setEdge(EdgeBelongs, f.m.idOfPath(c), "c:902", 1, SrcInferred, now)
			f.m.mu.Unlock()

			if forget {
				if _, err := f.m.ForgetFolder(vault); err != nil {
					t.Fatal(err)
				}
			} else {
				tm.off = []string{vault}
				f.m.PurgeDerived(vault)
			}
			if f.entityByName("ZEPH-77") != nil {
				t.Error("a confirmed entity found only in the purged folder remains")
			}
			if f.entityByName("Solo Canaryexample Corp") != nil {
				t.Error("a pinned entity found only in the purged folder remains")
			}
			if f.entityByName("Person B") != nil {
				t.Error("an accepted gardener entity found only in the purged folder remains")
			}
			if f.entityByName("Project Alpha") == nil || f.entityByName("Person C") == nil {
				t.Error("an entity the owner typed himself was removed")
			}
			f.m.mu.RLock()
			c1, c2 := f.m.g.Nodes["c:901"], f.m.g.Nodes["c:902"]
			f.m.mu.RUnlock()
			if c1 != nil {
				t.Error("a cluster whose members were all purged remains")
			}
			if c2 == nil {
				t.Error("a cluster with a member outside the purged folder was removed")
			}
		})
	}
}
