package mind

// Retry after a model failure (WP G, B-05 rest). A file whose model calls
// failed (the model server did not answer, timed out, or the budget ran out)
// is indexed with what is available (lexical vector, rules) and tried again
// later: per file after retryBase·2^(n-1), at most retryMax, for as long as
// it takes (no permanent give-up). After a failure no model is asked for a
// short, growing pause (modelPauseMax at most), so a backlog of thousands of
// files does not hammer a model server that is down (no hot loop).

import (
	"context"
	"errors"
	"sort"
	"sync"
	"time"
)

// ErrModelFailed marks a model call that failed for a reason that may pass
// (server down, timeout, rate limit, budget). internal/ai returns errors
// that match both ErrModelFailed and ErrNoModel for such failures.
var ErrModelFailed = errors.New("the model did not answer")

// Retry tunables (tests shorten them).
var (
	retryBase     = 2 * time.Minute
	retryMax      = 6 * time.Hour
	modelPauseMax = 30 * time.Minute
	retryBatch    = 200 // files queued again per maintenance step
)

// retryEntry is one file waiting for another model attempt (persisted in
// the snapshot under "retry").
type retryEntry struct {
	At int64 `json:"at"` // unix ms of the next attempt
	N  int   `json:"n"`  // failed attempts so far
}

// robustState holds the WP G state that is not part of the graph.
type robustState struct {
	mu    sync.Mutex
	fails int       // consecutive model failures
	until time.Time // no model call before this

	lastSweep time.Time // last orphaned-passage sweep (g_passages.go)

	retry map[string]retryEntry // file id → next attempt (guarded by Mind.mu)
}

func newRobustState() *robustState { return &robustState{retry: map[string]retryEntry{}} }

// isModelFailure reports whether err is a model failure worth a retry.
func isModelFailure(err error) bool {
	return err != nil && (errors.Is(err, ErrModelFailed) || errors.Is(err, context.DeadlineExceeded))
}

// backoff returns base·2^(n-1), at most max.
func backoff(base, max time.Duration, n int) time.Duration {
	d := base
	for i := 1; i < n && d < max; i++ {
		d *= 2
	}
	return min(d, max)
}

// modelPaused reports whether model calls are paused after failures.
func (m *Mind) modelPaused() bool {
	r := m.rob
	r.mu.Lock()
	defer r.mu.Unlock()
	return m.now().Before(r.until)
}

// modelPauseUntil returns the end of the current pause (zero when none).
func (m *Mind) modelPauseUntil() time.Time {
	r := m.rob
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.until
}

// modelFailed records a failed model call and starts (or lengthens) the pause.
func (m *Mind) modelFailed() {
	r := m.rob
	r.mu.Lock()
	r.fails++
	r.until = m.now().Add(backoff(retryBase, modelPauseMax, r.fails))
	r.mu.Unlock()
}

// modelOK records a model call that answered: the pause ends.
func (m *Mind) modelOK() {
	r := m.rob
	r.mu.Lock()
	r.fails, r.until = 0, time.Time{}
	r.mu.Unlock()
}

// noteRetryLocked schedules another attempt for file id (m.mu held).
// attempted: a model was asked and failed (the file's back-off grows);
// otherwise the call was skipped during a pause (it waits for the pause).
func (m *Mind) noteRetryLocked(id string, attempted bool) {
	e := m.rob.retry[id]
	now := m.now()
	at := now
	if attempted {
		e.N++
		at = now.Add(backoff(retryBase, retryMax, e.N))
	}
	if u := m.modelPauseUntil(); u.After(at) {
		at = u
	}
	if old := time.UnixMilli(e.At); !attempted && old.After(at) {
		at = old
	}
	e.At = at.UnixMilli()
	m.rob.retry[id] = e
	m.dirty = true
}

// clearRetryLocked forgets a pending retry (m.mu held).
func (m *Mind) clearRetryLocked(id string) {
	if _, ok := m.rob.retry[id]; ok {
		delete(m.rob.retry, id)
		m.dirty = true
	}
}

// requeueRetries queues files whose retry is due (none during a pause).
// Returns how many were queued.
func (m *Mind) requeueRetries() int {
	if m.modelPaused() {
		return 0
	}
	now := m.now()
	m.mu.Lock()
	var due []string
	for id, e := range m.rob.retry {
		n := m.g.Nodes[id]
		if n == nil || n.Kind != KindFile || n.Gone != 0 {
			delete(m.rob.retry, id) // vanished, or replaced (a new id is indexed anyway)
			m.dirty = true
			continue
		}
		if e.At <= now.UnixMilli() {
			due = append(due, id)
		}
	}
	sort.Slice(due, func(i, j int) bool { return m.rob.retry[due[i]].At < m.rob.retry[due[j]].At })
	if len(due) > retryBatch {
		due = due[:retryBatch]
	}
	for _, id := range due {
		// not queued again before this attempt has run
		e := m.rob.retry[id]
		e.At = now.Add(retryBase).UnixMilli()
		m.rob.retry[id] = e
	}
	m.mu.Unlock()
	for _, id := range due {
		m.q.push(id, PriorityBacklog)
	}
	return len(due)
}

// RetryStatus reports the files waiting for another model attempt and the
// end of a model pause (unix ms, 0 = none).
func (m *Mind) RetryStatus() (pending int, pausedUntil int64) {
	m.mu.RLock()
	pending = len(m.rob.retry)
	m.mu.RUnlock()
	if u := m.modelPauseUntil(); m.now().Before(u) {
		pausedUntil = u.UnixMilli()
	}
	return pending, pausedUntil
}
