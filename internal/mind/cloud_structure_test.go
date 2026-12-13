package mind

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// By default Strom Mind proposes no rename and no filing for cloud folders
// and network shares; the same folders on this Mac get them, and so do the
// cloud folders once the owner switched it on.
func TestNoStructureProposalsForCloudFolders(t *testing.T) {
	journal := func(f *fix, base string) string {
		for i, n := range []string{"Alpha", "Beta", "Gamma", "Delta"} {
			f.write(base+"/Journal/2026-0"+string(rune('1'+i))+"-01 "+n+".txt", "j", 0)
		}
		return f.write(base+"/Journal/Epsilon.txt", "j", -24*time.Hour)
	}
	touching := func(f *fix, seg string) (names, places int) {
		for _, p := range f.m.Proposals("open", 0) {
			hit := strings.Contains(p.Dest, seg)
			for _, x := range p.Paths {
				hit = hit || strings.Contains(x, seg)
			}
			switch {
			case hit && p.Kind == PropName:
				names++
			case hit && p.Kind == PropPlace:
				places++
			}
		}
		return
	}
	build := func(t *testing.T, on func() bool) *fix {
		f := newFix(t)
		f.m.SetLocality(testLocality(f.home))
		f.m.SetCloudStructure(on)
		journal(f, "Documents/CloudA")
		journal(f, "Documents/Share")
		journal(f, "Documents/Local")
		// a project that lives in the cloud, one of its files in Downloads
		for i, n := range []string{"Kickoff", "Budget", "Plan", "Minutes", "Scope"} {
			f.write("Documents/CloudA/Work/PYCH-12 "+n+".txt", "examplecorp payroll "+n, time.Duration(-i)*time.Hour)
		}
		f.write("Downloads/PYCH-12 Contract.pdf", "x", 0)
		f.index()
		f.m.Recluster()
		f.m.GenerateProposals()
		return f
	}

	f := build(t, nil)
	if n, p := touching(f, "/CloudA/"); n != 0 || p != 0 {
		t.Errorf("cloud folder: %d rename and %d place proposals by default", n, p)
	}
	if n, p := touching(f, "/Share/"); n != 0 || p != 0 {
		t.Errorf("network share: %d rename and %d place proposals by default", n, p)
	}
	if n, _ := touching(f, "/Local/"); n != 1 {
		t.Errorf("the folder on this Mac got %d rename proposals, want 1", n)
	}
	// the gardener is held to the same
	odd := filepath.Join(f.home, "Documents", "CloudA", "Journal", "Epsilon.txt")
	if out, _ := f.m.AddProposals([]Proposal{{Kind: PropName, Targets: []string{odd}, NewName: "2026-05-01 Epsilon.txt", Confidence: 0.9}}, "gardener"); len(out) != 0 {
		t.Errorf("the gardener's rename for a cloud file was taken: %+v", out)
	}
	// what the owner's own rule or an agent proposes is theirs to decide
	if out, err := f.m.AddProposals([]Proposal{{Kind: PropName, Targets: []string{odd}, NewName: "2026-05-02 Epsilon.txt", Confidence: 0.9}}, "agent"); err != nil || len(out) != 1 {
		t.Errorf("an agent's proposal: %v %+v", err, out)
	}

	on := build(t, func() bool { return true })
	if n, _ := touching(on, "/CloudA/Journal"); n != 1 {
		t.Errorf("switched on: %d rename proposals for the cloud folder, want 1", n)
	}
	if _, p := touching(on, "/CloudA/Work"); p != 1 {
		t.Errorf("switched on: %d place proposals into the cloud folder, want 1", p)
	}
}
