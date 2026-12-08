package mind

import (
	"strings"
	"testing"
)

// SameName joins word forms of the same words, and nothing else.
func TestSameName(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"Invoice", "invoices", true},
		{"Rechnung", "Rechnungen", true},
		{"Project Alpha", "project-alpha", true},
		{"Report", "Reports", true},
		{"Images", "Image", true},
		{"Project Alpha", "Project Beta", false},
		{"Alpha", "Project Alpha", false},
		{"Plan", "Planet", false},
		{"2021", "2022", false},
		{"", "", true},
		{"", "x", false},
	} {
		if got := SameName(c.a, c.b); got != c.want {
			t.Errorf("SameName(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

// TagTopics never offers what local mail connections made as a tag
// (threads, meetings, address-only people, connection entities the owner
// did not confirm, links from a file's "where from"); a connection entity
// the owner renamed is the owner's name and may be offered.
func TestTagTopicsSkipConnectionNames(t *testing.T) {
	f := newConnCanaryFix(t)
	var paths []string
	f.m.mu.RLock()
	for _, n := range f.m.g.Nodes {
		if n.Kind == KindFile && n.Gone == 0 {
			paths = append(paths, n.Path)
		}
	}
	f.m.mu.RUnlock()
	check := func() map[string][]TopicRef {
		got := f.m.TagTopics(paths)
		for p, refs := range got {
			for _, r := range refs {
				f.m.mu.RLock()
				n := f.m.g.Nodes[r.ID]
				f.m.mu.RUnlock()
				if r.Type == TypeThread || r.Type == TypeMeeting || strings.Contains(r.Name, "@") ||
					(n != nil && n.Origin == OriginConnection && !n.Confirmed) {
					t.Errorf("%s: tag topic %+v", p, r)
				}
			}
		}
		for _, r := range got[f.budget] {
			if r.Type == TypePerson {
				t.Errorf("a link from the where-from became a tag topic: %+v", r)
			}
		}
		return got
	}
	// FileTopics (the folders) still knows them: the filter is for tags only
	all := f.m.FileTopics(paths)
	conn := false
	for _, refs := range all {
		for _, r := range refs {
			conn = conn || r.Type == TypeThread || r.Type == TypePerson
		}
	}
	if !conn {
		t.Fatal("fixture: no connection topics at all")
	}
	check()
	// the owner renames the sender: now the owner's name, offered for the mail file
	var alice string
	f.m.mu.RLock()
	for _, n := range f.m.g.Nodes {
		if n.Kind == KindEntity && n.Type == TypePerson && n.Name == "Alice Qzhidname" {
			alice = n.ID
		}
	}
	f.m.mu.RUnlock()
	if alice == "" {
		t.Fatal("fixture: no sender entity")
	}
	if _, err := f.m.Rename(alice, "Alice Example"); err != nil {
		t.Fatal(err)
	}
	got := check()
	found := false
	for _, r := range got[f.hiddenMail] {
		found = found || r.Name == "Alice Example"
	}
	if !found {
		t.Errorf("the renamed sender is not offered for the mail: %+v", got[f.hiddenMail])
	}
}
