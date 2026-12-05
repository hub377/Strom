package fsapi

// Ordered lifecycle (DESIGN §12.4, AD-4).
//
// One root context per engine: main links it to its own with
// SetRootContext; jobs, folder rules, Strom Mind and the watchers derive
// from it. Background goroutines of the API run through goSafe (a panic is
// recovered, logged to strom.log and only that part degrades) and are joined
// at shutdown.
//
// Shutdown, after main has stopped accepting requests (http.Server.Shutdown,
// with Drain ending the open event streams):
//
//  1. cancel jobs: every queued, running, paused or waiting job is cancelled
//     and its worker given time to reach its next checkpoint, so a half-copied
//     file is removed and the job ends "cancelled" with results and undo
//     entries matching what was really done;
//  2. save: the close hooks run (Strom Mind writes its snapshot and stops its
//     loops, folder rules and watchers stop, temp folders are removed);
//  3. cancel the root context;
//  4. join the API's background goroutines.
//
// All of it within the budget of ctx (main: 3 s); what does not finish in
// time is named in the returned error and left behind.

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"strom/internal/safego"
)

// jobCancelShare: cancelled jobs get 1/jobCancelShare of the remaining
// shutdown budget before the save starts anyway.
const jobCancelShare = 2

// lifeState is set once per API; its fields never change afterwards.
type lifeState struct {
	root    context.Context
	cancel  context.CancelFunc
	jobs    context.Context // parent of every job's context
	cancelJ context.CancelFunc

	drainOnce sync.Once
	drain     chan struct{}

	group safego.Group
}

func (a *API) life() *lifeState {
	return a.State("lifecycle", func() any {
		l := &lifeState{drain: make(chan struct{})}
		l.root, l.cancel = context.WithCancel(context.Background())
		l.jobs, l.cancelJ = context.WithCancel(l.root)
		return l
	}).(*lifeState)
}

// SetRootContext links the API's root context to ctx: when ctx ends,
// everything the API runs in the background is cancelled with it.
func (a *API) SetRootContext(ctx context.Context) {
	context.AfterFunc(ctx, a.life().cancel)
}

// Context returns the API's root context (cancelled at shutdown).
func (a *API) Context() context.Context { return a.life().root }

// jobContext returns a new context for one job, derived from the root.
func (a *API) jobContext() (context.Context, context.CancelFunc) {
	return context.WithCancel(a.life().jobs)
}

// Drain tells long-lived responses (the /api/events stream) to end, so
// http.Server.Shutdown does not wait for them. Idempotent.
func (a *API) Drain() {
	l := a.life()
	l.drainOnce.Do(func() { close(l.drain) })
}

func (a *API) draining() <-chan struct{} { return a.life().drain }

// goSafe runs f as a background goroutine of this API: protected by
// safego.Recover(part) and joined at Shutdown.
func (a *API) goSafe(part string, f func()) { a.life().group.Go(part, f) }

// BackgroundRunning lists the API's background goroutines still running.
func (a *API) BackgroundRunning() []string { return a.life().group.Running() }

// Shutdown stops the API in order (see the top of this file) within the
// budget of ctx. It returns an error naming what did not finish in time.
// It includes Close; calling it again does nothing more.
func (a *API) Shutdown(ctx context.Context) error {
	a.closing.Store(true)
	a.Drain()
	l := a.life()
	var late []string

	// 1. cancel jobs and wait for their workers
	if left := a.cancelJobs(ctx); left > 0 {
		late = append(late, fmt.Sprintf("%d job(s) still stopping", left))
	}

	// 2. save (close hooks), bounded
	saved := make(chan struct{})
	safego.Detached("shutdown.save", func() {
		defer close(saved)
		a.Close()
	})
	select {
	case <-saved:
	case <-ctx.Done():
		late = append(late, "saving")
	}

	// 3. cancel the root context
	l.cancel()

	// 4. join
	if left := l.group.Wait(ctx); len(left) > 0 {
		late = append(late, "background: "+strings.Join(left, ", "))
	}
	if len(late) > 0 {
		return fmt.Errorf("not finished within the shutdown budget: %s", strings.Join(late, "; "))
	}
	return nil
}

// cancelJobs cancels every unfinished job and waits for the workers until
// 1/jobCancelShare of ctx's remaining budget is used. It returns how many
// are still stopping.
func (a *API) cancelJobs(ctx context.Context) int {
	a.life().cancelJ() // no job context outlives this; new jobs start cancelled
	m := a.jobs()
	m.mu.Lock()
	list := append([]*job(nil), m.jobs...)
	m.mu.Unlock()
	var open []*job
	for _, j := range list {
		j.mu.Lock()
		fin := j.isFinishedLocked()
		j.mu.Unlock()
		if !fin {
			m.cancelJob(j)
			open = append(open, j)
		}
	}
	if len(open) == 0 {
		return 0
	}
	wait := time.Second
	if dl, ok := ctx.Deadline(); ok {
		wait = time.Until(dl) / jobCancelShare
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	left := len(open)
	for _, j := range open {
		select {
		case <-j.doneCh:
			left--
		case <-t.C:
			return left
		case <-ctx.Done():
			return left
		}
	}
	return left
}

// jobCounts counts the jobs by state (diagnostics).
func (a *API) jobCounts() map[string]int {
	m := a.jobs()
	m.mu.Lock()
	list := append([]*job(nil), m.jobs...)
	m.mu.Unlock()
	out := map[string]int{}
	for _, j := range list {
		j.mu.Lock()
		out[j.state]++
		j.mu.Unlock()
	}
	return out
}
