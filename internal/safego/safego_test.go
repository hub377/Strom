package safego

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

type capture struct {
	mu    sync.Mutex
	lines []string
}

func (c *capture) logf(format string, args ...any) {
	c.mu.Lock()
	c.lines = append(c.lines, fmt.Sprintf(format, args...))
	c.mu.Unlock()
}

func (c *capture) text() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return strings.Join(c.lines, "\n")
}

// A panicking background loop is recovered, logged with its stack and its
// part marked degraded; the process and the other goroutines keep running.
func TestPanickingLoopIsRecoveredAndLogged(t *testing.T) {
	ResetForTest()
	var c capture
	SetLogger(c.logf)
	t.Cleanup(func() { SetLogger(nil); ResetForTest() })

	var g Group
	survivor := make(chan struct{})
	g.Go("test.survivor", func() { <-survivor })
	ticks := 0
	g.Go("test.loop", func() {
		for {
			ticks++
			if ticks == 3 {
				var m map[string]int
				m["boom"]++ // nil map write: a real runtime panic
			}
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	// the loop's goroutine ends by its panic, the survivor still runs
	deadline := time.Now().Add(2 * time.Second)
	for !IsDegraded("test.loop") && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !IsDegraded("test.loop") {
		t.Fatal("the panicking loop was not marked degraded")
	}
	if r := g.Running(); len(r) != 1 || r[0] != "test.survivor" {
		t.Fatalf("running = %v, want only the survivor", r)
	}
	close(survivor)
	if left := g.Wait(ctx); left != nil {
		t.Fatalf("Wait left %v", left)
	}
	log := c.text()
	if !strings.Contains(log, "panic in test.loop") || !strings.Contains(log, "assignment to entry in nil map") ||
		!strings.Contains(log, "goroutine") {
		t.Fatalf("log lacks the panic and its stack:\n%s", log)
	}
	d := Degraded()
	if len(d) != 1 || d[0].Part != "test.loop" || !d[0].IsPanic || d[0].Count != 1 {
		t.Fatalf("degraded = %+v", d)
	}
	if e := Errors(); len(e) == 0 || e[0].Part != "test.loop" {
		t.Fatalf("errors = %+v", e)
	}
}

func TestGroupWaitReportsWhatIsStillRunning(t *testing.T) {
	var g Group
	block := make(chan struct{})
	defer close(block)
	g.Go("stuck", func() { <-block })
	g.Go("stuck", func() { <-block })
	g.Go("quick", func() {})
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	left := g.Wait(ctx)
	if time.Since(start) > time.Second {
		t.Fatal("Wait ignored its deadline")
	}
	if len(left) != 1 || left[0] != "stuck ×2" {
		t.Fatalf("left = %v", left)
	}
}

func TestDetachedRecovers(t *testing.T) {
	ResetForTest()
	SetLogger(func(string, ...any) {})
	t.Cleanup(func() { SetLogger(nil); ResetForTest() })
	done := make(chan struct{})
	OnPanic(func(f Fault) {
		if f.Part == "test.detached" {
			close(done)
		}
	})
	Detached("test.detached", func() { panic("detached boom") })
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("panic not recovered")
	}
}

func TestLogTapAndErrorRing(t *testing.T) {
	ResetForTest()
	t.Cleanup(ResetForTest)
	var tap LogTap
	tap.Write([]byte("2026/12/05 10:00:00 settings: could not read the file\n"))
	tap.Write([]byte("2026/12/05 10:00:01 Strom 1.2.0 starting\n"))
	tap.Write([]byte("2026/12/05 10:00:02 panic in x (this part stops): boom\nstack\n"))
	e := Errors()
	if len(e) != 1 || !strings.Contains(e[0].Error, "could not read") || e[0].Part != "log" {
		t.Fatalf("errors = %+v", e)
	}
	for i := 0; i < maxErrors+5; i++ {
		Note("t", fmt.Sprintf("error %d", i))
	}
	e = Errors()
	if len(e) != maxErrors || e[0].Error != fmt.Sprintf("error %d", maxErrors+4) {
		t.Fatalf("ring: %d entries, newest %q", len(e), e[0].Error)
	}
}
