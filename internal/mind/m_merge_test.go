package mind

import (
	"errors"
	"testing"
)

func TestM_MergeableNames(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"PRJ-101", "PRJ-102", false},
		{"Alpha 1", "Alpha 2", false},
		{"Q1 2024", "Q2 2024", false},
		{"Note 12", "Note 13", false},
		{"Plan 2024-01", "Plan 2024-02", false},
		{"Release 1.2", "Release 1.3", false},
		{"Sämple GmbH", "Sämple AG", false},
		{"Sämple GmbH", "Sämple Holding", false},
		{"Testco", "Testco Corp", true},
		{"Sämple GmbH", "Saemple", false},
		{"Sämple GmbH", "Sample", true},
		{"Testák s.r.o.", "Testak", true},
		{"TESTCO", "testco", true},
		{"Testco  Corp", "TestcoCorp", true},
		{"Sample & Sons", "Sample and Sons", false},
		{"AB", "AB Ltd", false},
	} {
		if got := mergeableNames(tc.a, tc.b); got != tc.want {
			t.Errorf("%q / %q: got %v want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestM_NoMergeForCodes(t *testing.T) {
	f := newFix(t)
	f.write("Documents/A/PRJ-101 Plan.txt", "x", 0)
	f.write("Documents/A/PRJ-102 Plan.txt", "x", 0)
	f.write("Documents/B/Alpha 1 notes.txt", "y", 0)
	f.write("Documents/B/Alpha 2 notes.txt", "y", 0)
	f.index()
	f.m.Link(f.home+"/Documents/B/Alpha 1 notes.txt", "Alpha 1", "", TypeProject)
	f.m.Link(f.home+"/Documents/B/Alpha 2 notes.txt", "Alpha 2", "", TypeProject)
	f.m.Link(f.home+"/Documents/B/Alpha 2 notes.txt", "Sämple GmbH", "", TypeCustomer)
	f.m.Link(f.home+"/Documents/B/Alpha 1 notes.txt", "Sämple AG", "", TypeCustomer)
	f.m.GenerateProposals()
	if got := mProps(f, PropMerge); len(got) != 0 {
		t.Fatalf("merge proposals: %+v", got)
	}
	// a legacy open merge of two codes cannot be accepted
	f.m.mu.Lock()
	var ids []string
	for _, n := range f.m.g.Nodes {
		if n.Kind == KindEntity && (n.Name == "PRJ-101" || n.Name == "PRJ-102") {
			ids = append(ids, n.ID)
		}
	}
	f.m.props = append(f.m.props, &Proposal{ID: "p-old", Kind: PropMerge, Targets: ids, Status: StatusOpen, CreatedBy: "rules"})
	f.m.mu.Unlock()
	if len(ids) != 2 {
		t.Fatal(ids)
	}
	if _, err := f.m.Accept("p-old"); !errors.Is(err, ErrStale) {
		t.Fatalf("err = %v", err)
	}
	if len(f.m.Entities("PRJ-10", TypeProject, 0)) != 2 {
		t.Error("entities were merged")
	}
}

func TestM_MergeAcceptAndUndo(t *testing.T) {
	f := newFix(t)
	a := f.write("Documents/n/budget a.txt", "one", 0)
	b := f.write("Documents/m/budget b.txt", "two", 0)
	c := f.write("Documents/o/budget c.txt", "three", 0)
	f.index()
	f.m.Link(a, "Testco Corp", "", TypeCustomer)
	f.m.Link(b, "Testco", "", TypeCustomer)
	f.m.Link(c, "Testco", "", TypeCustomer)
	f.m.Link(a, "Testco", "", TypeCustomer) // a has edges to both
	f.m.GenerateProposals()
	mp := mProps(f, PropMerge)
	if len(mp) != 1 {
		t.Fatalf("merge proposals: %+v", mp)
	}
	before := len(f.m.Entities("testco", TypeCustomer, 0))
	if before != 2 {
		t.Fatalf("entities before: %d", before)
	}
	res, err := f.m.Accept(mp[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Proposal.Undo == nil || len(res.Proposal.Undo.Merged) != 1 {
		t.Fatalf("nothing kept to undo: %+v", res.Proposal.Undo)
	}
	es := f.m.Entities("testco", TypeCustomer, 0)
	if len(es) != 1 {
		t.Fatalf("after merge: %+v", es)
	}
	keepName := es[0].Name
	// split again
	p, err := f.m.UndoMerge(mp[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.Undo == nil || p.Undo.Undone == 0 {
		t.Error("undo not recorded")
	}
	es = f.m.Entities("testco", TypeCustomer, 0)
	if len(es) != 2 {
		t.Fatalf("after undo: %+v", es)
	}
	names := map[string]int{}
	for _, e := range es {
		names[e.Name] = e.Count
		if len(e.Aliases) != 0 {
			t.Errorf("alias left on %s: %v", e.Name, e.Aliases)
		}
	}
	if names["Testco"] != 3 || names["Testco Corp"] != 1 {
		t.Errorf("files per entity after undo: %v (kept %s)", names, keepName)
	}
	if _, err := f.m.UndoMerge(mp[0].ID); err == nil {
		t.Error("undone twice")
	}
	// the merge is not proposed again
	f.m.GenerateProposals()
	for _, q := range f.m.Proposals("open", 0) {
		if q.Kind == PropMerge {
			t.Errorf("proposed again: %+v", q)
		}
	}
	// the undo data survives a restart
	f.reopen()
	mp2, _ := f.m.GetProposal(mp[0].ID)
	if mp2.Undo == nil || len(mp2.Undo.Merged) != 1 {
		t.Error("undo data not persisted")
	}
}
