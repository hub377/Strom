package mind

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// safeSave replaces path with a new file (new inode) like Word or Excel do.
func safeSave(t *testing.T, f *fix, path, content string, mt time.Time) {
	t.Helper()
	tmp := path + ".~tmp"
	if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	os.Chtimes(tmp, mt, mt)
	if err := os.Rename(tmp, path); err != nil {
		t.Fatal(err)
	}
	f.m.ObserveDirs([]string{filepath.Dir(path)})
}

func openOfKind(f *fix, kind string) []Proposal {
	var out []Proposal
	for _, p := range f.m.Proposals("open", 0) {
		if p.Kind == kind {
			out = append(out, p)
		}
	}
	return out
}

func TestM_SafeSaveKeepsOneProposal(t *testing.T) {
	f := newFix(t)
	body := strings.Repeat("angebot ", 40)
	f.write("Documents/O/Angebot v1.txt", body, -72*time.Hour)
	f.write("Documents/O/Angebot v2.txt", body, -48*time.Hour)
	v3 := f.write("Documents/O/Angebot v3.txt", body, -24*time.Hour)
	f.index()
	f.m.GenerateProposals()
	first := openOfKind(f, PropVersion)
	if len(first) != 1 {
		t.Fatalf("open version proposals: %+v", first)
	}
	oldID := f.node(v3).ID
	safeSave(t, f, v3, body, t0)
	if f.node(v3).ID == oldID {
		t.Skip("file system reused the inode")
	}
	f.m.GenerateProposals()
	got := openOfKind(f, PropVersion)
	if len(got) != 1 {
		t.Fatalf("after a safe save: %d open proposals: %+v", len(got), got)
	}
	if got[0].Sig != first[0].Sig {
		t.Errorf("signature changed: %q → %q", first[0].Sig, got[0].Sig)
	}
	// the surviving proposal works: stamps follow the new file
	if _, err := f.m.Accept(got[0].ID); err != nil {
		t.Fatal(err)
	}
	if len(f.ops.trashed) != 2 {
		t.Errorf("trashed %v", f.ops.trashed)
	}
}

func TestM_RejectionSurvivesSafeSave(t *testing.T) {
	f := newFix(t)
	body := strings.Repeat("angebot ", 40)
	f.write("Documents/O/Angebot v1.txt", body, -72*time.Hour)
	f.write("Documents/O/Angebot v2.txt", body, -48*time.Hour)
	v3 := f.write("Documents/O/Angebot v3.txt", body, -24*time.Hour)
	f.index()
	f.m.GenerateProposals()
	vs := openOfKind(f, PropVersion)
	if len(vs) != 1 {
		t.Fatalf("open: %+v", vs)
	}
	if _, err := f.m.Reject(vs[0].ID, RejectOptions{}); err != nil {
		t.Fatal(err)
	}
	old := f.node(v3).ID
	safeSave(t, f, v3, body, t0)
	if f.node(v3).ID == old {
		t.Skip("file system reused the inode")
	}
	f.m.GenerateProposals()
	if got := openOfKind(f, PropVersion); len(got) != 0 {
		t.Fatalf("rejected proposal came back: %+v", got)
	}
}

// Signatures written before this change used node ids: they are carried over.
func TestM_LegacySignaturesAreMigrated(t *testing.T) {
	f := newFix(t)
	a := f.write("Documents/D/a.txt", "x", 0)
	b := f.write("Documents/D/b.txt", "y", 0)
	f.index()
	ida, idb := f.node(a).ID, f.node(b).ID
	f.m.mu.Lock()
	legacy := PropPlace + "|" + ida + "," + idb + "||" + f.docs + "/Dest|"
	f.m.props = append(f.m.props,
		&Proposal{ID: "p1", Kind: PropPlace, Targets: []string{ida, idb}, Dest: f.docs + "/Dest", Status: StatusRejected, Sig: legacy},
		&Proposal{ID: "p2", Kind: PropPlace, Targets: []string{idb, ida}, Dest: f.docs + "/Dest", Status: StatusOpen, Sig: legacy + "x"},
		&Proposal{ID: "p3", Kind: PropPlace, Targets: []string{ida, idb}, Dest: f.docs + "/Dest", Status: StatusOpen, Sig: legacy + "y"})
	f.m.rejected[legacy] = 5
	f.m.never["block|"+ida+"|e:topic:x"] = true
	f.m.rekeyProposalsLocked(ida, "f:new:1")
	rejectedNew := f.m.rejected[f.m.props[len(f.m.props)-3].Sig]
	open2, open3 := f.m.props[len(f.m.props)-2].Status, f.m.props[len(f.m.props)-1].Status
	hasNever := f.m.never["block|f:new:1|e:topic:x"] && !f.m.never["block|"+ida+"|e:topic:x"]
	f.m.mu.Unlock()
	if rejectedNew != 5 {
		t.Error("rejection not carried to the new signature")
	}
	if open2 == StatusOpen && open3 == StatusOpen {
		t.Error("two open proposals for the same change")
	}
	if !hasNever {
		t.Error("never-set key not rewritten")
	}
}
