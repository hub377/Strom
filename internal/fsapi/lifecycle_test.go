package fsapi

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"strom/internal/safego"
)

// Shutdown with a running copy job: within the budget, the job ends
// "cancelled", the half-copied file is removed, the completed one stays and
// its undo entry is recorded; afterwards new jobs start cancelled.
func TestShutdownCancelsRunningJobWithinBudget(t *testing.T) {
	f := newFixture(t)
	withJobDelay(t, 15*time.Millisecond)
	small := f.write("small.txt", "s")
	src := f.write("big.bin", strings.Repeat("z", 8<<20)) // 8 chunks × 15 ms
	dest := f.mkdir("dest")
	id := f.startJob(map[string]any{"kind": "copy", "sources": []string{small, src}, "dest": dest})
	f.waitJob(id, func(v JobView) bool { return v.State == jobRunning && v.Done.Bytes > 1 })

	const budget = 3 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	start := time.Now()
	err := f.api.Shutdown(ctx)
	took := time.Since(start)
	if err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	if took > budget {
		t.Fatalf("shutdown took %v (budget %v)", took, budget)
	}
	v := f.job(id)
	if v.State != jobCancelled || len(v.Results) != 2 || v.Results[1].Error != "Cancelled" {
		t.Fatalf("job after shutdown: %+v", v)
	}
	if exists(filepath.Join(dest, "big.bin")) || !exists(filepath.Join(dest, "small.txt")) {
		t.Fatal("partial file kept or completed file removed")
	}
	des, _ := os.ReadDir(dest)
	for _, de := range des {
		if strings.HasPrefix(de.Name(), ".strom") {
			t.Fatalf("temp file left behind: %s", de.Name())
		}
	}
	if l := f.undoLabels(); len(l) == 0 || l[0] != "Copy “small.txt”" {
		t.Fatalf("undo journal after shutdown: %v", l)
	}
	if f.api.Context().Err() == nil {
		t.Fatal("root context not cancelled")
	}
	if r := f.api.BackgroundRunning(); len(r) != 0 {
		t.Fatalf("background still running: %v", r)
	}
	// a job created after the shutdown never runs
	id2 := f.startJob(map[string]any{"kind": "copy", "sources": []string{small}, "dest": f.mkdir("late")})
	if v := f.waitJob(id2, finished); v.State != jobCancelled {
		t.Fatalf("job after shutdown ran: %+v", v)
	}
}

// The root context set by main reaches the jobs.
func TestRootContextCancelsJobs(t *testing.T) {
	f := newFixture(t)
	withJobDelay(t, 15*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	f.api.SetRootContext(ctx)
	src := f.write("big.bin", strings.Repeat("z", 8<<20))
	id := f.startJob(map[string]any{"kind": "copy", "sources": []string{src}, "dest": f.mkdir("dest")})
	f.waitJob(id, func(v JobView) bool { return v.State == jobRunning })
	cancel()
	if v := f.waitJob(id, finished); v.State != jobCancelled {
		t.Fatalf("job: %+v", v)
	}
}

// Drain ends an open /api/events stream, so http.Server.Shutdown does not
// wait for it; until then it streams.
func TestEventsStreamEndsOnDrain(t *testing.T) {
	f := newFixture(t)
	srv := httptest.NewServer(f.api)
	defer srv.Close()
	resp, err := http.Get(srv.URL + EventsPath)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	br := bufio.NewReader(resp.Body)
	if line, _ := br.ReadString('\n'); !strings.HasPrefix(line, "retry:") {
		t.Fatalf("first line %q", line)
	}
	f.api.NotifyChanged(f.root)
	got := make(chan string, 16)
	go func() {
		for {
			line, err := br.ReadString('\n')
			if err != nil {
				close(got)
				return
			}
			got <- line
		}
	}()
	deadline := time.After(3 * time.Second)
	for seen := false; !seen; {
		select {
		case line := <-got:
			seen = strings.Contains(line, `"changed"`)
		case <-deadline:
			t.Fatal("no event before the drain")
		}
	}
	f.api.Drain()
	for {
		select {
		case _, ok := <-got:
			if !ok {
				return // the stream ended
			}
		case <-time.After(3 * time.Second):
			t.Fatal("stream still open after Drain")
		}
	}
}

// A panic in a background goroutine of the API is recovered and logged;
// the API keeps serving.
func TestPanickingBackgroundLoopIsRecovered(t *testing.T) {
	safego.ResetForTest()
	t.Cleanup(safego.ResetForTest)
	var logged strings.Builder
	logDone := make(chan struct{})
	safego.SetLogger(func(format string, args ...any) {
		logged.WriteString(format)
		close(logDone)
	})
	t.Cleanup(func() { safego.SetLogger(nil) })
	f := newFixture(t)
	f.api.goSafe("test.loop", func() {
		for i := 0; ; i++ {
			if i == 2 {
				panic("loop broke")
			}
		}
	})
	select {
	case <-logDone:
	case <-time.After(2 * time.Second):
		t.Fatal("panic not logged")
	}
	if !strings.Contains(logged.String(), "panic in %s") || !safego.IsDegraded("test.loop") {
		t.Fatalf("log %q, degraded %v", logged.String(), safego.Degraded())
	}
	if c := f.get("/api/ping", nil, nil); c != 200 {
		t.Fatalf("ping after panic: %d", c)
	}
	var d map[string]any
	f.get("/api/diagnostics", nil, &d)
	deg, _ := d["degraded"].([]any)
	if len(deg) != 1 || deg[0].(map[string]any)["part"] != "test.loop" {
		t.Fatalf("diagnostics degraded: %v", d["degraded"])
	}
}

// GET /api/diagnostics: stores, lock owner, jobs, last errors — no token,
// no file contents, no settings values; redact=1 removes paths and names.
func TestDiagnosticsStatus(t *testing.T) {
	safego.ResetForTest()
	t.Cleanup(safego.ResetForTest)
	f := newFixture(t)
	cfg := f.api.opts.ConfigDir
	token := strings.Repeat("cd34", 16)
	secret := "sk-examplecorp-SECRET-0001"
	content := "Quarterly plan of Examplecorp, written by Person A"
	os.WriteFile(filepath.Join(cfg, "instance.json"), []byte(`{"port":47321,"token":"`+token+`","pid":`+itoa(os.Getpid())+`}`), 0o600)
	os.WriteFile(filepath.Join(cfg, "strom.lock"), nil, 0o600)
	os.WriteFile(filepath.Join(cfg, "rules.json"), []byte(`{"version":3,"rules":[{"folder":"`+f.root+`/Inbox"}]}`), 0o600)
	os.MkdirAll(filepath.Join(cfg, "mind", "passages"), 0o700)
	os.WriteFile(filepath.Join(cfg, "mind", "keys.json"), []byte(`{"version":1,"anthropic":"`+secret+`"}`), 0o600)
	os.WriteFile(filepath.Join(cfg, "mind", "passages", "p1"), []byte(content), 0o600)
	doc := f.write("Docs/plan.txt", content)
	safego.Note("log", "thumb failed for "+doc+" t="+token)
	safego.Note("log", "could not rename “plan.txt”")

	withJobDelay(t, 15*time.Millisecond)
	id := f.startJob(map[string]any{"kind": "copy", "sources": []string{f.write("big.bin", strings.Repeat("z", 4<<20))}, "dest": f.mkdir("dest")})
	f.waitJob(id, func(v JobView) bool { return v.State == jobRunning })
	defer f.api.Shutdown(context.Background()) // the job must end before withJobDelay's cleanup

	raw := func(q string) string {
		req := httptest.NewRequest(http.MethodGet, "/api/diagnostics"+q, nil)
		rec := httptest.NewRecorder()
		f.api.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("diagnostics%s: %d %s", q, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	plain := raw("")
	for _, bad := range []string{token, secret, content, "Copying"} {
		if strings.Contains(plain, bad) {
			t.Fatalf("diagnostics leaked %q:\n%s", bad, plain)
		}
	}
	var d struct {
		Version string `json:"version"`
		Stores  []DiagStore
		Lock    struct {
			InstanceFile map[string]any `json:"instanceFile"`
			LockFile     map[string]any `json:"lockFile"`
		}
		Jobs struct {
			Counts map[string]int
			Items  []map[string]any
		}
		LastErrors []map[string]any `json:"lastErrors"`
		Paths      map[string]string
		Redacted   bool
	}
	if err := json.Unmarshal([]byte(plain), &d); err != nil {
		t.Fatal(err)
	}
	byName := map[string]DiagStore{}
	for _, s := range d.Stores {
		byName[s.Name] = s
	}
	if s := byName["rules.json"]; s.Version == nil || *s.Version != 3 || s.Size == 0 {
		t.Errorf("rules.json store: %+v", s)
	}
	if s := byName["mind/keys.json"]; s.Version != nil || s.Size == 0 {
		t.Errorf("keys.json must be listed by size only: %+v", s)
	}
	if s := byName["mind/passages/"]; s.Files != 1 || s.Size != int64(len(content)) {
		t.Errorf("passages folder: %+v", s)
	}
	if d.Lock.InstanceFile["port"] != float64(47321) || d.Lock.InstanceFile["self"] != true || d.Lock.InstanceFile["token"] != nil || d.Lock.LockFile == nil {
		t.Errorf("lock: %+v", d.Lock)
	}
	if d.Jobs.Counts[jobRunning] != 1 || len(d.Jobs.Items) != 1 || d.Jobs.Items[0]["kind"] != "copy" {
		t.Errorf("jobs: %+v", d.Jobs)
	}
	if len(d.LastErrors) != 2 || !strings.Contains(plain, "[redacted]") || d.Redacted {
		t.Errorf("last errors: %+v", d.LastErrors)
	}

	red := raw("?redact=1")
	for _, bad := range []string{token, secret, content, f.root, "plan.txt", "~/", cfg} {
		if strings.Contains(red, bad) {
			t.Fatalf("redacted diagnostics contain %q:\n%s", bad, red)
		}
	}
	if !strings.Contains(red, "[path]") || !strings.Contains(red, "“[name]”") || !strings.Contains(red, `"redacted":true`) {
		t.Fatalf("redaction markers missing:\n%s", red)
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

// Agents (MCP) never reach the diagnostics, in either build.
func TestMCPCannotReachDiagnostics(t *testing.T) {
	f := newFixture(t)
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/api/diagnostics"},
		{http.MethodGet, "/api/diagnostics?redact=1"},
		{http.MethodPost, "/api/diagnostics/export"},
	} {
		req := httptest.NewRequest(c.method, c.path, strings.NewReader("{}"))
		req.Header.Set(MCPClientHeader, MCPClientValue)
		rec := httptest.NewRecorder()
		f.api.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "stores") {
			t.Errorf("%s %s as MCP: %d %s", c.method, c.path, rec.Code, rec.Body.String())
		}
	}
	if _, ok := mcpRoutes["/api/diagnostics"]; ok {
		t.Fatal("/api/diagnostics must not be on the MCP allowlist")
	}
}
