package mind

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestM_CodesAndAutoNames(t *testing.T) {
	f := newFix(t)
	names := []string{
		"Q1-2024 Review.txt", "CVE-2024-1234 advisory.txt", "A4-2 layout.txt", "MP3-1 track.txt", "KW-12 plan.txt",
		"V2-1 notes.txt", "H264-1 export.txt", "FY24-3 budget.txt", "PRJ-101 Plan.txt",
	}
	for _, n := range names {
		f.write("Documents/N/"+n, "x", 0)
	}
	f.index()
	for _, n := range names {
		got := f.aboutNames(filepath.Join(f.docs, "N", n))
		hasProject := false
		for _, g := range got {
			if strings.HasPrefix(g, "project:") {
				hasProject = true
			}
		}
		want := n == "PRJ-101 Plan.txt"
		if hasProject != want {
			t.Errorf("%s: project entity = %v (%v)", n, hasProject, got)
		}
	}
}

func TestM_AutoNames(t *testing.T) {
	for n, want := range map[string]bool{
		"Screenshot 2025-01-02 at 10.11.12":      true,
		"Screenshot":                             true,
		"Bildschirmfoto 2025-01-02 um 10.11.12":  true,
		"Snímek obrazovky 2025-01-02 v 10.11.12": true,
		"Screen Shot 2020-01-01 at 1.00.00 PM":   true,
		"Scan 3":                                 true,
		"Scan":                                   true,
		"IMG_1234":                               true,
		"IMG_E1234":                              true,
		"DSC_0001":                               true,
		"PXL_20240101_123456789":                 true,
		"Scan Examplecorp Contract":                    false,
		"Screenshot design review":               false,
		"Image of the harbour":                   false,
		"Invoice 2024-01":                        false,
		"IMG":                                    false,
	} {
		if got := isAutoName(n); got != want {
			t.Errorf("%q: got %v want %v", n, got, want)
		}
	}
}

func TestM_ScreenshotsMakeNoEntitiesOrTopics(t *testing.T) {
	f := newFix(t)
	for i := 0; i < 6; i++ {
		f.write(fmt.Sprintf("Documents/A/Screenshot 2025-01-%02d at 10.00.%02d.png", i+1, i), fmt.Sprintf("s%d", i), 0)
		f.write(fmt.Sprintf("Documents/B/Bildschirmfoto 2025-02-%02d um 10.00.%02d.png", i+1, i), fmt.Sprintf("b%d", i), 0)
		f.write(fmt.Sprintf("Downloads/Snímek obrazovky 2025-03-%02d v 10.00.%02d.png", i+1, i), fmt.Sprintf("c%d", i), 0)
		f.write(fmt.Sprintf("Documents/C/Scan %d.jpg", i+1), fmt.Sprintf("scan%d", i), 0)
	}
	f.index()
	for _, n := range []string{"Documents/A/Screenshot 2025-01-01 at 10.00.00.png", "Documents/B/Bildschirmfoto 2025-02-01 um 10.00.00.png", "Documents/C/Scan 1.jpg"} {
		for _, a := range f.aboutNames(filepath.Join(f.home, n)) {
			if !strings.HasPrefix(a, "doctype:") {
				t.Errorf("%s: entity %s", n, a)
			}
		}
	}
	f.m.Recluster()
	f.m.GenerateProposals()
	for _, p := range f.m.Proposals("open", 0) {
		if p.Kind == PropEntity {
			t.Errorf("topic proposal: %+v", p)
		}
		if p.Kind == PropPlace {
			t.Errorf("place proposal from similar names alone: %+v", p)
		}
	}
	for _, p := range mProps(f, PropEntity) {
		if p.Confidence >= 0.35 || p.Entity.Name == "Screenshot" || p.Entity.Name == "Bildschirmfoto" {
			t.Errorf("entity %+v", p)
		}
	}
}

// A word that repeats in names only gets a low confidence; with other
// evidence it is proposed.
func TestM_TopicNeedsMoreThanNames(t *testing.T) {
	f := newFix(t)
	var paths []string
	for i := 0; i < 6; i++ {
		paths = append(paths, f.write(fmt.Sprintf("Documents/X%c/Zephyr item %c.txt", 'a'+i%2, 'a'+i), "z", 0))
	}
	f.index()
	f.m.GenerateProposals()
	if got := f.m.Proposals("open", 0); len(got) > 0 {
		for _, p := range got {
			if p.Kind == PropEntity {
				t.Fatalf("name-only topic in the inbox: %+v", p)
			}
		}
	}
	var named *Proposal
	for _, p := range mProps(f, PropEntity) {
		c := p
		named = &c
	}
	if named != nil && named.Confidence > NameOnlyConfidenceCap {
		t.Errorf("name-only confidence %v", named.Confidence)
	}
	for _, p := range paths {
		f.m.Link(p, "Initiative Alpha", "", TypeProject)
	}
	f.m.GenerateProposals()
	found := false
	for _, p := range f.m.Proposals("open", 0) {
		if p.Kind == PropEntity && p.Entity.Name == "Zephyr" {
			found = true
		}
	}
	if !found {
		t.Error("topic with shared-entity evidence not proposed")
	}
}

// Place proposals from similar names alone stay below every threshold.
func TestM_PlaceNeedsMoreThanNames(t *testing.T) {
	f := newFix(t)
	for i := 0; i < 4; i++ {
		f.write(fmt.Sprintf("Documents/Work/Quarterly planning sheet %d.txt", i), fmt.Sprintf("n%d", i), 0)
	}
	f.write("Downloads/Quarterly planning sheet 9.txt", "n9", 0)
	f.index()
	f.m.mu.Lock()
	n := f.m.g.byPathNode(filepath.Join(f.dl, "Quarterly planning sheet 9.txt"))
	s := f.m.GetSettings()
	p := f.m.placeCandidateLocked(n, s, 0.0)
	f.m.mu.Unlock()
	if p == nil {
		t.Skip("no candidate from similarity in this fixture")
	}
	if p.confCap == 0 || p.confCap > NameOnlyConfidenceCap {
		t.Errorf("name-only place candidate without cap: %+v", p)
	}
	f.m.GenerateProposals()
	for _, q := range f.m.Proposals("open", 0) {
		if q.Kind == PropPlace {
			t.Errorf("place proposal in the inbox from names alone: %+v", q)
		}
	}
}
