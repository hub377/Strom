package ai

import (
	"encoding/json"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

type countingSource struct{ digests, adds atomic.Int32 }

func (c *countingSource) Digest(int) (json.RawMessage, map[string]bool, []string) {
	c.digests.Add(1)
	return json.RawMessage(`{}`), map[string]bool{}, nil
}
func (c *countingSource) Add(ps []GardenProposal) (int, error) { c.adds.Add(1); return len(ps), nil }

func gardenService(t *testing.T, clock *atomic.Int64) *Service {
	t.Helper()
	dir := t.TempDir()
	s := New(Options{Dir: dir, Keys: NewFileKeys(filepath.Join(dir, "keys.json")),
		Hardware: StaticProbe{MemBytes: 16 * gib, AppleSilicon: true, OS: "darwin"},
		Power:    staticPower{IdleSeconds: 1000, BatteryPercent: -1}, Timeout: 2 * time.Second,
		Now: func() time.Time { return time.UnixMilli(clock.Load()) }})
	t.Cleanup(s.Close)
	return s
}

// B-05: exponential back-off (cap 6 h) after failures, reset on success, and
// no digest, no model call and no timer when the models are switched off.
func TestGardenerBackoffB05(t *testing.T) {
	var clock atomic.Int64
	clock.Store(time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC).UnixMilli())
	s := gardenService(t, &clock)
	src := &countingSource{}
	// every model step fails at once: only the built-in engine, which has no chat model
	mustSettings(t, s, `{"gardener":{"schedule":"daily"},"routing":{"garden":{"provider":"lexical","fallback":[]}}}`)
	s.Garden.SetSource(src)
	g := s.Garden
	delay := func() time.Duration {
		g.mu.Lock()
		defer g.mu.Unlock()
		return g.nextAtLocked(g.interval()).Sub(g.now())
	}
	want := []time.Duration{30 * time.Minute, time.Hour, 2 * time.Hour, 4 * time.Hour, 6 * time.Hour, 6 * time.Hour, 6 * time.Hour}
	for i, w := range want {
		run, err := g.Start()
		if err != nil {
			t.Fatal(err)
		}
		if done, ok := g.Wait(run.ID, 5*time.Second); !ok || done.State != StateFailed {
			t.Fatalf("run %d: %+v", i, done)
		}
		// the schedule is never earlier than the back-off, and never later than a day
		if d := delay(); d < w || d > 24*time.Hour+time.Hour {
			t.Errorf("after failure %d the next attempt is in %v, want at least %v", i+1, d, w)
		}
		g.mu.Lock()
		if got := g.backoffLocked(); got != w {
			t.Errorf("failure %d: back-off %v, want %v", i+1, got, w)
		}
		g.mu.Unlock()
	}
	// success clears it
	f := ollamaFake(t, `{"proposals":[]}`)
	mustSettings(t, s, `{"providers":{"ollama":{"baseURL":"`+f.URL+`"}},"routing":{"garden":{"provider":"ollama","fallback":[]}}}`)
	run, _ := g.Start()
	if done, ok := g.Wait(run.ID, 5*time.Second); !ok || done.State != StateDone {
		t.Fatalf("success run: %+v", done)
	}
	g.mu.Lock()
	if g.failures != 0 || g.backoffLocked() != 0 {
		t.Errorf("failures not reset: %d", g.failures)
	}
	g.mu.Unlock()
	if d := delay(); d < 23*time.Hour || d > 24*time.Hour {
		t.Errorf("after a success the next run is a day later, got %v", d)
	}

	// models off: no schedule, no digest, no model call
	before := src.digests.Load()
	mustSettings(t, s, `{"useModels":false}`)
	g.reschedule()
	g.mu.Lock()
	armed := g.timer != nil
	g.mu.Unlock()
	if armed || g.Summary().Schedule != "manual" {
		t.Errorf("a schedule is armed with the models off (timer %v, %s)", armed, g.Summary().Schedule)
	}
	g.scheduled() // a timer that fires anyway does nothing
	if run, err := g.Start(); err == nil {
		if done, _ := g.Wait(run.ID, 5*time.Second); done.State != StateFailed {
			t.Errorf("manual run with models off: %+v", done)
		}
	}
	if src.digests.Load() != before {
		t.Error("a digest was built with the models off")
	}
	if n := len(f.modelRequests()); n != 1 {
		t.Errorf("the model server saw %d requests (want only the one successful run)", n)
	}
}
