package fsapi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"strom/internal/safego"
)

func TestHealthStatus(t *testing.T) {
	f := newCfgFix(t)
	f.write("Docs/plan.txt", "Project Alpha")
	f.do("POST", "/api/watch", map[string]any{"id": "page", "dirs": []string{filepath.Join(f.root, "Docs")}}, nil)
	f.api.markStalled("/Volumes/Example Share/x")
	var h Health
	if code := f.do("GET", "/api/health", nil, &h); code != 200 {
		t.Fatal(code)
	}
	if h.Version != AppVersion || h.Data.Files == 0 && h.Data.Bytes != 0 {
		t.Fatalf("%+v", h)
	}
	if h.Watcher.Backend == "" || h.Watcher.Folders < 1 {
		t.Fatalf("watcher %+v", h.Watcher)
	}
	if h.Mind.State != "not started" {
		t.Fatalf("health must not start Strom Mind: %+v", h.Mind)
	}
	if len(h.Stalled) != 1 || h.Stalled[0] != "Example Share" {
		t.Fatalf("stalled %v", h.Stalled)
	}
	if len(h.Contains) != len(healthContains) {
		t.Fatal("contains")
	}
	if f.api.existingMind() != nil {
		t.Fatal("GET /api/health started Strom Mind")
	}
}

// The report holds no names, paths, tokens or settings values.
func TestHealthReportRedacted(t *testing.T) {
	f := newCfgFix(t)
	f.seed() // pins, a rule, a workspace, a smart folder and settings with personal names
	secretDir := filepath.Join(f.root, "Clients", "Example Ltd")
	os.MkdirAll(secretDir, 0o755)
	token := strings.Repeat("c0ffee", 8)
	safego.ResetForTest()
	t.Cleanup(safego.ResetForTest)
	safego.Default.Go("health.test", func() {
		panic("open " + secretDir + "/Budget 2026.xlsx: permission denied token=" + token + " “Quarterly plan.docx”")
	})
	deadline := time.Now().Add(2 * time.Second)
	for {
		found := false
		for _, d := range safego.Degraded() {
			found = found || d.Part == "health.test"
		}
		if found || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	f.api.markStalled("/Volumes/Alice Backup/x")
	var r struct {
		Text     string
		Contains []string
	}
	if code := f.do("GET", "/api/health/report", nil, &r); code != 200 {
		t.Fatal(code)
	}
	for _, bad := range []string{f.root, "Example Ltd", "Budget", "Quarterly", "xlsx", "docx", token, "Alpha", "Tidy downloads",
		"Recent PDFs", "Alice", "icons", "Private", "Clients"} {
		if strings.Contains(r.Text, bad) {
			t.Errorf("report contains %q:\n%s", bad, r.Text)
		}
	}
	for _, want := range []string{"[Strom]", "[Strom Mind]", "[File watcher]", "[Folder rules]", "rules       1, 1 on", "pins 1, workspaces 1, smart folders 1",
		"health.test: crash", "path#", "stalled     1 volumes", AppVersion} {
		if !strings.Contains(r.Text, want) {
			t.Errorf("report lacks %q:\n%s", want, r.Text)
		}
	}
	var s struct{ Path string }
	if code := f.do("POST", "/api/health/report/save", nil, &s); code != 200 || !strings.HasPrefix(filepath.Base(s.Path), "Strom-health-") {
		t.Fatal(code, s.Path)
	}
	if fi, err := os.Stat(s.Path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatal(fi, err)
	}
	// saving twice in the same second never replaces the first file
	var s2 struct{ Path string }
	f.do("POST", "/api/health/report/save", nil, &s2)
	if s2.Path == s.Path {
		t.Fatal("the second report replaced the first")
	}
}

func TestReportRedactorHashesConsistently(t *testing.T) {
	rr := newReportRedactor("/Users/alice")
	a := rr.clean("cannot read /Users/alice/Projects/Alpha: busy")
	b := rr.clean("again /Users/alice/Projects/Alpha")
	ha := a[strings.Index(a, "path#"):][:13]
	if !strings.Contains(b, ha) || strings.Contains(a, "alice") || strings.Contains(a, "Alpha") {
		t.Fatalf("%q %q", a, b)
	}
	if other := newReportRedactor("/Users/alice").clean("/Users/alice/Projects/Alpha"); strings.Contains(other, ha) {
		t.Fatal("hash must differ between reports (salted per report)")
	}
	if got := rr.clean("version 1.3.0 failed"); !strings.Contains(got, "1.3.0") {
		t.Fatal(got)
	}
}

func TestHealthMindStarted(t *testing.T) {
	f := newCfgFix(t)
	if f.api.Mind() == nil {
		t.Skip("Strom Mind unavailable")
	}
	var h Health
	f.do("GET", "/api/health", nil, &h)
	if h.Mind.State == "not started" || h.Mind.State == "unavailable" || h.Mind.Unreadable == nil {
		t.Fatalf("%+v", h.Mind)
	}
	var r struct{ Text string }
	f.do("GET", "/api/health/report", nil, &r)
	if !strings.Contains(r.Text, "index       ") {
		t.Fatal(r.Text)
	}
}
