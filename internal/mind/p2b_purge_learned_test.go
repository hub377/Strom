package mind

import (
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// savedGraph returns the saved graph.json.gz, decompressed.
func (f *fix) savedGraph() string {
	f.t.Helper()
	if err := f.m.Save(); err != nil {
		f.t.Fatal(err)
	}
	fh, err := os.Open(filepath.Join(f.dir, "graph.json.gz"))
	if err != nil {
		f.t.Fatal(err)
	}
	defer fh.Close()
	zr, err := gzip.NewReader(fh)
	if err != nil {
		f.t.Fatal(err)
	}
	b, _ := io.ReadAll(zr)
	return string(b)
}

// Off and Forget leave no path or name of the purged files in what Strom
// Mind learned from decisions (rejections, statistics, "never for this
// folder"), in proposals that only point into the folder (a place
// suggestion), in undo records of a merge, or in learn.json (mind#5).
func TestPurgeLeavesNoPathsInLearnedData(t *testing.T) {
	for _, forget := range []bool{false, true} {
		name := "off"
		if forget {
			name = "forget"
		}
		t.Run(name, func(t *testing.T) {
			f := newFix(t)
			f.m.Close()
			vault := filepath.Join(f.docs, "Vault")
			sub := filepath.Join(vault, "Sub")
			tm := &testModels{}
			f.open()
			f.m.SetModels(tm)
			f.m.SetOSText(nil)
			letter := f.write("Documents/Vault/lawyer-letter-person-a.txt", "A letter.", 0)
			f.write("Documents/Vault/Sub/memo.txt", "A memo.", 0)
			y := f.write("Documents/Other/y.txt", "Plain text.", 0)
			z := f.write("Documents/Other/z.txt", "More plain text.", 0)
			if _, err := f.m.UpdateSettings(SettingsPatch{Roots: []string{f.docs, sub}}); err != nil {
				t.Fatal(err)
			}
			f.index()
			// a rename suggestion rejected "never for this folder"
			ps, err := f.m.AddProposals([]Proposal{{Kind: PropName, Targets: []string{letter}, NewName: "2026-01-01 lawyer-letter-person-a.txt", Confidence: 0.9}}, "gardener")
			if err != nil || len(ps) != 1 {
				t.Fatalf("setup: %v %+v", err, ps)
			}
			if _, err := f.m.Reject(ps[0].ID, RejectOptions{Never: "folder"}); err != nil {
				t.Fatal(err)
			}
			// place suggestions into the folder: one rejected, one open
			ps, err = f.m.AddProposals([]Proposal{{Kind: PropPlace, Targets: []string{y}, Dest: vault, Confidence: 0.9},
				{Kind: PropPlace, Targets: []string{z}, Dest: vault, Confidence: 0.9}}, "gardener")
			if err != nil || len(ps) != 2 {
				t.Fatalf("setup: %v %+v", err, ps)
			}
			if _, err := f.m.Reject(ps[0].ID, RejectOptions{}); err != nil {
				t.Fatal(err)
			}
			// a merge whose undo record holds a link to the letter
			if _, err := f.m.Link(letter, "Example Partner Ltd", "", TypeCustomer); err != nil {
				t.Fatal(err)
			}
			if _, err := f.m.Link(y, "Example Partner", "", TypeCustomer); err != nil {
				t.Fatal(err)
			}
			ps, err = f.m.AddProposals([]Proposal{{Kind: PropMerge, Targets: []string{entityID(TypeCustomer, "Example Partner"), entityID(TypeCustomer, "Example Partner Ltd")}, Confidence: 0.9}}, "user")
			if err != nil || len(ps) != 1 {
				t.Fatalf("setup: %v %+v", err, ps)
			}
			if _, err := f.m.Accept(ps[0].ID); err != nil {
				t.Fatal(err)
			}
			// what the folder learner noticed inside the folder
			now := f.m.learnNow().UnixMilli()
			f.m.learnMu.Lock()
			f.m.learn.Folders[sub] = &learnFolder{Events: []learnEvent{{T: now, Op: "open"}}}
			f.m.learnDirty = true
			f.m.learnMu.Unlock()
			if g := f.savedGraph(); !strings.Contains(g, "lawyer-letter") || !strings.Contains(g, "Vault") {
				t.Fatal("setup: the graph does not name the folder")
			}

			if forget {
				if _, err := f.m.ForgetFolder(vault); err != nil {
					t.Fatal(err)
				}
			} else {
				f.m.learnMu.Lock()
				f.m.learn.Removed[sub] = now // a watched folder inside it was removed earlier
				f.m.learnDirty = true
				f.m.learnMu.Unlock()
				tm.off = []string{vault}
				f.m.PurgeDerived(vault)
			}
			g := f.savedGraph()
			for _, s := range []string{"lawyer-letter", "Vault"} {
				if n := strings.Count(g, s); n > 0 {
					t.Errorf("graph.json.gz names %q %d times", s, n)
					if i := strings.Index(g, s); i >= 0 {
						t.Logf("...%s...", g[max(0, i-200):min(len(g), i+100)])
					}
				}
			}
			if b, err := os.ReadFile(filepath.Join(f.dir, "learn.json")); err == nil && strings.Contains(string(b), "Vault") {
				t.Errorf("learn.json names the folder: %s", b)
			}
			// what lies outside the folder stays
			if f.entityByName("Example Partner") == nil || !f.known(y) {
				t.Error("data outside the folder was removed")
			}
		})
	}
}

func TestNamedPaths(t *testing.T) {
	forms := []string{"/h/Docs/Vault"}
	for _, tc := range []struct {
		key  string
		want []string
	}{
		{"name|p:/h/Docs/Vault/a, b.txt|||2026 a, b.txt", []string{"/h/Docs/Vault/a, b.txt"}},
		{"place|p:/h/Docs/Other/y.txt,p:/h/Docs/Vault/x.txt||/h/Docs/Vault|", []string{"/h/Docs/Vault/x.txt", "/h/Docs/Vault"}},
		{"link|p:/h/Docs/Vault/x.txt,f:1e68:o8eg|e:person:person-a||", []string{"/h/Docs/Vault/x.txt"}},
		{"name|folder:/h/Docs/Vault", []string{"/h/Docs/Vault"}},
		{"place|dest:/h/Docs/Vault/Sub", []string{"/h/Docs/Vault/Sub"}},
		{"*|/h/Docs/Vault", []string{"/h/Docs/Vault"}},
		{"name|folder:/h/Docs/Vaulted", nil},
		{"name|folder:/x/h/Docs/Vault", nil},
		{"name|p:/h/Docs/Other/y.txt|||y.txt", nil},
	} {
		if got := namedPaths(tc.key, forms); strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
			t.Errorf("namedPaths(%q) = %q, want %q", tc.key, got, tc.want)
		}
	}
}

// A name the gardener suggested for a file of the purged folder (a person's
// name has several words) leaves no trace in learned data: neither when it
// was rejected (the signature and the statistics feature spell the name, and
// no entity ever existed) nor when it was accepted and its entity went with
// the file.
func TestPurgeLeavesNoEntityNamesInLearnedData(t *testing.T) {
	for _, accept := range []bool{false, true} {
		for _, forget := range []bool{false, true} {
			name := map[bool]string{false: "rejected", true: "accepted"}[accept] + "-" + map[bool]string{false: "off", true: "forget"}[forget]
			t.Run(name, func(t *testing.T) {
				f := newFix(t)
				f.m.Close()
				vault := filepath.Join(f.docs, "Vault")
				tm := &testModels{}
				f.open()
				f.m.SetModels(tm)
				f.m.SetOSText(nil)
				a := f.write("Documents/Vault/a.txt", "A letter.", 0)
				y := f.write("Documents/Other/y.txt", "Plain text.", 0)
				f.index()
				ps, err := f.m.AddProposals([]Proposal{
					{Kind: PropEntity, Targets: []string{a}, Entity: &EntityRef{Name: "Zorbulon Quaxley", Type: TypePerson}, Confidence: 0.9},
					{Kind: PropEntity, Targets: []string{y}, Entity: &EntityRef{Name: "Person Keptname", Type: TypePerson}, Confidence: 0.9},
				}, "gardener")
				if err != nil || len(ps) != 2 {
					t.Fatalf("setup: %v %+v", err, ps)
				}
				for _, p := range ps {
					if accept {
						_, err = f.m.Accept(p.ID)
					} else {
						_, err = f.m.Reject(p.ID, RejectOptions{})
					}
					if err != nil {
						t.Fatal(err)
					}
				}
				if g := strings.ToLower(f.savedGraph()); !strings.Contains(g, "zorbulon") {
					t.Fatal("setup: name not in graph")
				}
				if forget {
					if _, err := f.m.ForgetFolder(vault); err != nil {
						t.Fatal(err)
					}
				} else {
					tm.off = []string{vault}
					f.m.PurgeDerived(vault)
				}
				g := strings.ToLower(f.savedGraph())
				if i := strings.Index(g, "zorbulon"); i >= 0 {
					t.Errorf("graph.json.gz still names the suggestion: ...%s...", g[max(0, i-120):min(len(g), i+60)])
				}
				// what was learned about the other folder stays
				if !strings.Contains(g, "keptname") {
					t.Errorf("the decision about the other folder's name was removed too")
				}
			})
		}
	}
}

// Forget keeps what was learned about a sibling folder whose name starts
// with the forgotten folder's name and a comma ("Vault,old").
func TestForgetKeepsLearnedDataOfCommaSibling(t *testing.T) {
	f := newFix(t)
	vault := filepath.Join(f.docs, "Vault")
	f.write("Documents/Vault/a.txt", "A letter.", 0)
	b := f.write("Documents/Vault,old/b.txt", "An old letter.", 0)
	f.index()
	ps, err := f.m.AddProposals([]Proposal{{Kind: PropName, Targets: []string{b}, NewName: "2026-01-01 b.txt", Confidence: 0.9}}, "gardener")
	if err != nil || len(ps) != 1 {
		t.Fatalf("setup: %v %+v", err, ps)
	}
	if _, err := f.m.Reject(ps[0].ID, RejectOptions{Never: "folder"}); err != nil {
		t.Fatal(err)
	}
	key := PropName + "|" + filepath.Dir(b)
	never := func() bool {
		f.m.mu.RLock()
		defer f.m.mu.RUnlock()
		return f.m.never[key]
	}
	if !never() {
		t.Fatal("setup: no \"never\" decision about the sibling folder")
	}
	if _, err := f.m.ForgetFolder(vault); err != nil {
		t.Fatal(err)
	}
	if !never() {
		t.Errorf("Forget removed the \"never\" decision about the sibling folder Vault,old")
	}
}
