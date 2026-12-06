// Package safego runs Strom's background goroutines so that a panic in one
// part is caught, written to the log (strom.log) and recorded, and only that
// part stops ("degrades") instead of the whole engine dying silently
// (DESIGN §12.4, AD-4).
//
// Go starts a goroutine that is tracked by a Group: Group.Wait lets the
// shutdown join the background work within a time budget and name what is
// still running. Detached starts one that is only protected (helpers that
// may block on I/O, such as a stat on a dead network share, and end with the
// process). Faults and the last errors are kept in memory for
// GET /api/diagnostics.
package safego

import (
	"context"
	"fmt"
	"log"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"
)

// Fault is one recorded failure: a recovered panic or an error line.
type Fault struct {
	Part    string `json:"part"`
	Error   string `json:"error"`
	Time    int64  `json:"time"` // Unix ms
	Count   int    `json:"count,omitempty"`
	IsPanic bool   `json:"panic,omitempty"`
}

const (
	maxErrors = 20
	maxErrLen = 500
	maxStack  = 64 << 10
)

var (
	mu       sync.Mutex
	logf     = log.Printf
	errs     []Fault // ring of the last maxErrors, oldest first
	degraded = map[string]*Fault{}
	onPanic  []func(Fault)
)

// SetLogger sets where recovered panics are written (main: the strom.log
// logger). nil restores the standard logger.
func SetLogger(f func(format string, args ...any)) {
	mu.Lock()
	defer mu.Unlock()
	if f == nil {
		f = log.Printf
	}
	logf = f
}

// OnPanic registers a function called after a panic was recovered and
// recorded (outside any lock).
func OnPanic(f func(Fault)) {
	mu.Lock()
	onPanic = append(onPanic, f)
	mu.Unlock()
}

// Recover must be deferred directly (defer safego.Recover("part")): it
// stops a panic, logs it with its stack and marks the part degraded.
func Recover(part string) {
	if r := recover(); r != nil {
		handle(part, r, debug.Stack())
	}
}

func handle(part string, r any, stack []byte) {
	if len(stack) > maxStack {
		stack = stack[:maxStack]
	}
	msg := clip(fmt.Sprint(r))
	now := time.Now().UnixMilli()
	mu.Lock()
	lf := logf
	d := degraded[part]
	if d == nil {
		d = &Fault{Part: part, IsPanic: true}
		degraded[part] = d
	}
	d.Error, d.Time = msg, now
	d.Count++
	f := *d
	addLocked(Fault{Part: part, Error: msg, Time: now, IsPanic: true})
	hooks := append([]func(Fault){}, onPanic...)
	mu.Unlock()
	lf("panic in %s (this part stops, the rest of Strom keeps running): %s\n%s", part, msg, stack)
	for _, h := range hooks {
		h(f)
	}
}

func addLocked(f Fault) {
	errs = append(errs, f)
	if n := len(errs); n > maxErrors {
		errs = append(errs[:0:0], errs[n-maxErrors:]...)
	}
}

func clip(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > maxErrLen {
		s = strings.ToValidUTF8(s[:maxErrLen], "") + "…"
	}
	return s
}

// Note records an error message from source in the list of last errors.
func Note(source, msg string) {
	msg = clip(msg)
	if msg == "" {
		return
	}
	mu.Lock()
	addLocked(Fault{Part: source, Error: msg, Time: time.Now().UnixMilli()})
	mu.Unlock()
}

// Errors returns the last recorded errors, newest first.
func Errors() []Fault {
	mu.Lock()
	defer mu.Unlock()
	out := make([]Fault, len(errs))
	for i, f := range errs {
		out[len(errs)-1-i] = f
	}
	return out
}

// Degraded returns the parts stopped by a panic, sorted by name.
func Degraded() []Fault {
	mu.Lock()
	defer mu.Unlock()
	out := make([]Fault, 0, len(degraded))
	for _, f := range degraded {
		out = append(out, *f)
	}
	sort.Slice(out, func(i, k int) bool { return out[i].Part < out[k].Part })
	return out
}

// IsDegraded reports whether part was stopped by a panic.
func IsDegraded(part string) bool {
	mu.Lock()
	defer mu.Unlock()
	return degraded[part] != nil
}

// ResetForTest forgets all recorded faults (tests only).
func ResetForTest() {
	mu.Lock()
	errs = nil
	degraded = map[string]*Fault{}
	mu.Unlock()
}

// Group tracks running goroutines so the shutdown can join them.
// The zero value is ready to use.
type Group struct {
	mu      sync.Mutex
	running map[string]int
	n       int
	idle    chan struct{} // closed when n drops to 0
}

// Go runs f in a new goroutine tracked by g, protected by Recover(part).
func (g *Group) Go(part string, f func()) {
	g.mu.Lock()
	if g.running == nil {
		g.running = map[string]int{}
	}
	if g.n == 0 {
		g.idle = make(chan struct{})
	}
	g.n++
	g.running[part]++
	g.mu.Unlock()
	go func() {
		defer g.done(part)
		defer Recover(part)
		f()
	}()
}

func (g *Group) done(part string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.n--
	if g.running[part]--; g.running[part] <= 0 {
		delete(g.running, part)
	}
	if g.n == 0 && g.idle != nil {
		close(g.idle)
	}
}

// Wait blocks until every goroutine of g has returned or ctx ends; it
// returns the parts still running (sorted; nil when all ended).
func (g *Group) Wait(ctx context.Context) []string {
	for {
		g.mu.Lock()
		if g.n == 0 {
			g.mu.Unlock()
			return nil
		}
		idle := g.idle
		g.mu.Unlock()
		select {
		case <-idle:
		case <-ctx.Done():
			return g.Running()
		}
	}
}

// Running returns the parts with a running goroutine, sorted (a part with
// several goroutines is listed as "part ×n").
func (g *Group) Running() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.n == 0 {
		return nil
	}
	out := make([]string, 0, len(g.running))
	for p, n := range g.running {
		if n > 1 {
			p = fmt.Sprintf("%s ×%d", p, n)
		}
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// Default is the process-wide group (Strom Mind, models, main's loops).
var Default Group

// Go runs f tracked by Default, protected by Recover(part).
func Go(part string, f func()) { Default.Go(part, f) }

// Detached runs f protected by Recover(part) but not tracked: for helpers
// that may block on I/O and simply end with the process.
func Detached(part string, f func()) {
	go func() {
		defer Recover(part)
		f()
	}()
}

// LogTap is an io.Writer for a log.Logger's output that records the lines
// reporting a failure in the list of last errors (source "log"). It never
// fails, so it can sit in an io.MultiWriter next to the log file.
type LogTap struct{}

var failWords = []string{"error", "fail", "panic", "fatal", "could not", "couldn't", "can't", "cannot", "refused", "timed out", "timeout"}

func (LogTap) Write(p []byte) (int, error) {
	line := string(p)
	if nl := strings.IndexByte(line, '\n'); nl >= 0 && nl < len(line)-1 {
		line = line[:nl] // a multi-line record (a panic's stack): its first line
	}
	low := strings.ToLower(line)
	if strings.Contains(low, "panic in ") {
		return len(p), nil // already recorded by Recover
	}
	for _, w := range failWords {
		if strings.Contains(low, w) {
			Note("log", line)
			break
		}
	}
	return len(p), nil
}
