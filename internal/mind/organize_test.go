package mind

import "testing"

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
