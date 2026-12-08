package ai

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"strom/internal/mind"
)

// purgeProbe reports what Strom Mind still keeps about one file.
type purgeProbe struct {
	known, passages, userLink, packCopy, accepted bool
}

func probeFile(m *mind.Mind, p, copyPath, propID string) purgeProbe {
	var pr purgeProbe
	if nv, err := m.NodeInfo(p); err == nil {
		pr.known = true
		for _, e := range nv.Edges {
			if e.Source == mind.SrcUser {
				pr.userLink = true
			}
		}
	}
	_, err := m.PassageAt(p, 0, "", "")
	pr.passages = err == nil
	if copyPath != "" {
		_, err := os.Stat(copyPath)
		pr.packCopy = err == nil
	}
	for _, x := range m.Proposals("accepted", 100) {
		if x.ID == propID {
			pr.accepted = true
		}
	}
	return pr
}

// Setting a folder to Off purges only what is Off afterwards: a folder
// inside it that keeps its own Local or Cloud level (the nearest explicit
// setting wins) keeps its files, the links the owner made, accepted
// proposals and the copies in context packs (privacy#3).
func TestOffKeepsSubfolderWithItsOwnLevel(t *testing.T) {
	for _, tc := range []struct {
		name string
		kept string // folder with an explicit Cloud level
		off  func(root string) string
	}{
		{"subfolder of the Off folder", "Testco", func(root string) string { return root }},
		{"watched folder inside the Off folder", "", func(root string) string { return filepath.Dir(root) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := ollamaFake(t, `{"summary":"An invoice.","doctype":"invoice","lang":"en","entities":[]}`)
			m, s, root := mindFixture(t, f.URL)
			kept := filepath.Join(root, tc.kept)
			if err := s.Privacy.Set(kept, LevelCloud); err != nil {
				t.Fatal(err)
			}
			packDir := filepath.Join(t.TempDir(), "packs")
			if _, err := m.UpdateSettings(mind.SettingsPatch{PackDir: &packDir}); err != nil {
				t.Fatal(err)
			}
			m.ProcessAll()
			m.IndexPassagesNow(context.Background())
			inv := filepath.Join(root, "Testco", "2026-03 Invoice TESTCO-12.txt")
			con := filepath.Join(root, "Testco", "2026-04 Contract TESTCO-12.txt")
			notes := filepath.Join(root, "Misc", "notes.txt")
			if _, err := m.Link(inv, "Project Alpha", "", mind.TypeProject); err != nil {
				t.Fatal(err)
			}
			ps, err := m.AddProposals([]mind.Proposal{{Kind: mind.PropEntity, Targets: []string{con},
				Entity: &mind.EntityRef{Name: "Person A", Type: mind.TypePerson}}}, "user")
			if err != nil || len(ps) != 1 {
				t.Fatalf("propose: %v %+v", err, ps)
			}
			if _, err := m.Accept(ps[0].ID); err != nil {
				t.Fatal(err)
			}
			pack, err := m.MakePack(mind.PackRequest{Name: "Work", Paths: []string{inv}, Mode: "copies"})
			if err != nil {
				t.Fatal(err)
			}
			copyPath := filepath.Join(pack.Path, "files", filepath.Base(inv))
			before := probeFile(m, inv, copyPath, ps[0].ID)
			if !before.known || !before.passages || !before.userLink || !before.packCopy || !before.accepted {
				t.Fatalf("setup: %+v", before)
			}
			if !probeFile(m, notes, "", "").known {
				t.Fatal("setup: notes.txt unknown")
			}

			off := tc.off(root)
			if err := s.Privacy.Set(off, LevelOff); err != nil {
				t.Fatal(err)
			}
			if l := s.Privacy.Level(inv); l != LevelCloud {
				t.Fatalf("level of the kept file = %s, want cloud", l)
			}
			after := probeFile(m, inv, copyPath, ps[0].ID)
			if after != before {
				t.Errorf("a file that stays Cloud lost data when %s was set to Off: before %+v, after %+v", off, before, after)
			}
			if !probeFile(m, con, "", "").known {
				t.Error("the other file of the Cloud folder was purged")
			}
			if tc.kept != "" && probeFile(m, notes, "", "").known {
				t.Error("a file of the Off folder is still known")
			}
		})
	}
}

// Off set through another spelling of the folder (a link to it, a link to
// a folder above it) purges the same files as Off set on the folder itself
// (privacy#4): the level follows the real folder, so the purge must too.
func TestOffThroughAnotherSpellingPurges(t *testing.T) {
	for _, tc := range []struct {
		name  string
		spell func(home, root string) string
	}{
		{"real path", func(home, root string) string { return filepath.Join(root, "Vault") }},
		{"link to the folder", func(home, root string) string {
			link := filepath.Join(home, "Desktop", "VaultLink")
			os.MkdirAll(filepath.Dir(link), 0o755)
			if err := os.Symlink(filepath.Join(root, "Vault"), link); err != nil {
				t.Fatal(err)
			}
			return link
		}},
		{"link to a folder above it", func(home, root string) string {
			link := filepath.Join(home, "Docs")
			if err := os.Symlink(root, link); err != nil {
				t.Fatal(err)
			}
			return filepath.Join(link, "Vault")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := ollamaFake(t, `{"summary":"quartz summary","doctype":"memo","lang":"en","entities":[]}`)
			m, s, root := mindFixtureFiles(t, f.URL, map[string]string{
				"Vault/QUARTZ-77 plan.txt": "quartz plan for the harbour",
				"Vault/notes.txt":          "quartz notes",
			})
			home := filepath.Dir(root)
			packDir := filepath.Join(t.TempDir(), "packs")
			if _, err := m.UpdateSettings(mind.SettingsPatch{PackDir: &packDir}); err != nil {
				t.Fatal(err)
			}
			m.ProcessAll()
			m.IndexPassagesNow(context.Background())
			vault := filepath.Join(root, "Vault")
			plan := filepath.Join(vault, "QUARTZ-77 plan.txt")
			pack, err := m.MakePack(mind.PackRequest{Name: "Q", Paths: []string{plan}, Mode: "copies"})
			if err != nil {
				t.Fatal(err)
			}
			copyPath := filepath.Join(pack.Path, "files", filepath.Base(plan))
			before := probeFile(m, plan, copyPath, "")
			if !before.known || !before.passages || !before.packCopy {
				t.Fatalf("setup: %+v", before)
			}
			evlog := filepath.Join(m.Dir(), "events.log")
			if b, _ := os.ReadFile(evlog); !strings.Contains(string(b), "Vault") {
				t.Fatal("setup: events.log names no Vault file")
			}

			p := tc.spell(home, root)
			if err := s.Privacy.Set(p, LevelOff); err != nil {
				t.Fatal(err)
			}
			if l := s.Privacy.Level(plan); l != LevelOff {
				t.Fatalf("level of the file = %s, want off", l)
			}
			after := probeFile(m, plan, copyPath, "")
			if after.known || after.passages || after.packCopy {
				t.Errorf("Off set as %s left: %+v", p, after)
			}
			if probeFile(m, vault, "", "").known {
				t.Error("the Off folder is still a node")
			}
			if b, _ := os.ReadFile(evlog); strings.Contains(string(b), "Vault") {
				t.Errorf("events.log still names the Off folder: %s", b)
			}
			if !probeFile(m, filepath.Join(root, "Misc", "notes.txt"), "", "").known {
				t.Error("a file outside the Off folder was purged")
			}
		})
	}
}

// A name found in the files of a folder, confirmed by the owner, does not
// outlive the folder being set to Off: it is not left behind as an entity
// "typed in by the user" and never reaches a cloud model through the Ask
// vocabulary or the gardener digest (privacy#5).
func TestConfirmedEntityOfOffFolderNeverReachesCloud(t *testing.T) {
	local, _ := capturingOllama(t, `{"text":"x"}`)
	m, s, root := mindFixtureFiles(t, local.URL, map[string]string{
		"Health/CLINIC-42 lab results.txt": "lab results",
		"Health/CLINIC-42 referral.txt":    "referral",
		"Health/visit notes.txt":           "visit notes",
	})
	health := filepath.Join(root, "Health")
	cloud := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, _ int) {
		writeJ(w, map[string]any{"content": []map[string]any{{"type": "tool_use", "input": map[string]any{"text": "x"}}}})
	})
	s.SetKey(ProvAnthropic, "k")
	mustSettings(t, s, `{"providers":{"anthropic":{"enabled":true,"baseURL":"`+cloud.URL+`"},"ollama":{"baseURL":"`+local.URL+`"}},
		"routing":{"ask":{"provider":"anthropic","fallback":["ollama"]}}}`)
	if err := s.Privacy.Set(root, LevelCloud); err != nil {
		t.Fatal(err)
	}
	if err := s.Privacy.Set(health, LevelLocal); err != nil {
		t.Fatal(err)
	}
	ents := m.Entities("CLINIC-42", "", 10)
	if len(ents) != 1 {
		t.Fatalf("setup: entity not found: %+v", ents)
	}
	// the owner accepts a gardener suggestion: the entity is now confirmed
	added, err := m.AddProposals([]mind.Proposal{{Kind: mind.PropLink, Targets: []string{filepath.Join(health, "visit notes.txt")},
		To: ents[0].ID, Confidence: 0.9}}, "gardener")
	if err != nil || len(added) != 1 {
		t.Fatalf("setup: proposal: %v %+v", err, added)
	}
	if _, err := m.Accept(added[0].ID); err != nil {
		t.Fatal(err)
	}
	if e := m.Entities("CLINIC-42", "", 10); len(e) != 1 || !e[0].Confirmed {
		t.Fatalf("setup: not confirmed: %+v", e)
	}

	if err := s.Privacy.Set(health, LevelOff); err != nil {
		t.Fatal(err)
	}
	if e := m.Entities("CLINIC-42", "", 10); len(e) != 0 {
		t.Errorf("a name found only in the Off folder is still an entity: %+v", e)
	}
	if _, err := MindAsk(context.Background(), s, m, "lab results", nil); err != nil {
		t.Fatal(err)
	}
	for _, r := range cloud.requests() {
		if strings.Contains(r.Raw, "CLINIC-42") {
			t.Errorf("the cloud Ask request names an entity of the Off folder: %s", r.Raw)
		}
	}
	if raw, _, _ := (&mindGarden{m: m, s: s}).Digest(50); strings.Contains(string(raw), "CLINIC-42") {
		t.Errorf("the gardener digest names an entity of the Off folder: %s", raw)
	}
}

// Strom Mind's start-up sweep learns the folders set to Off from the
// explicit settings (mind.OffLister), so a folder set to Off while Strom
// Mind was not running, or by an older version, is purged at the next start.
func TestMindModelsListsOffFolders(t *testing.T) {
	s := newTestService(t)
	root := t.TempDir()
	off, cloud := filepath.Join(root, "Vault"), filepath.Join(root, "Vault", "Keep")
	if err := s.Privacy.Set(off, LevelOff); err != nil {
		t.Fatal(err)
	}
	if err := s.Privacy.Set(cloud, LevelCloud); err != nil {
		t.Fatal(err)
	}
	var mm mind.Models = &MindModels{S: s}
	ol, ok := mm.(mind.OffLister)
	if !ok {
		t.Fatal("MindModels does not list its Off folders")
	}
	if got := ol.OffFolders(); len(got) != 1 || got[0] != off {
		t.Errorf("OffFolders = %q, want [%s]", got, off)
	}
}
