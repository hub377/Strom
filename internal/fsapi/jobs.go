package fsapi

// Jobs API (DESIGN 10.2): long copy / move / trash / extract / compress
// operations run in the background with progress, pause, cancel and
// per-conflict decisions.
//
//	POST /api/jobs                    {"kind",...}  → 202 {"id":"j1","job":Job}
//	GET  /api/jobs                    → {"jobs":[Job...]}   (oldest first)
//	GET  /api/jobs/{id}               → Job
//	POST /api/jobs/{id}/pause|resume|cancel  → Job
//	POST /api/jobs/{id}/resolve       {"action":"replace"|"skip"|"keepboth","applyAll":bool} → Job
//
// SSE: {"type":"job","job":Job} on every state change and at most every
// 250 ms while progressing, and for every unfinished job when a page
// connects to /api/events. At most two jobs run at once; the others wait
// in state "queued" (FIFO). Finished jobs are kept for 10 minutes (max 50).

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"strom/internal/platform"
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		a.mux.HandleFunc("/api/jobs", a.jobsHandler)
		a.mux.HandleFunc("/api/jobs/", a.jobHandler)
	})
}

// Job states.
const (
	jobQueued    = "queued"
	jobRunning   = "running"
	jobPaused    = "paused"
	jobWaiting   = "waiting"
	jobDone      = "done"
	jobFailed    = "failed"
	jobCancelled = "cancelled"
)

// Conflict policies / resolve actions.
const (
	policyAsk      = "ask"
	policyReplace  = "replace"
	policySkip     = "skip"
	policyKeepBoth = "keepboth"
)

const (
	jobMaxRunning    = 2
	jobKeepFinished  = 10 * time.Minute
	jobMaxFinished   = 50
	jobEmitInterval  = 250 * time.Millisecond
	jobSpeedInterval = 500 * time.Millisecond
)

// jobTestDelay slows every pause/cancel checkpoint down (tests only).
var jobTestDelay time.Duration

// jobStopGrace is how long a cancelled job's worker may take to reach its
// next checkpoint before the job is shown as cancelled and its slot goes
// to the next job (adverse-storage#4). A system call on a volume that
// stopped answering (a NAS gone offline) blocks without a checkpoint until
// the mount times out; two such jobs held both slots and every later copy,
// move, trash, extract and compress stayed queued.
var jobStopGrace = 3 * time.Second

// errJobCancelled is returned by checkpoints once a job was cancelled.
var errJobCancelled = errors.New("Cancelled")

// JobCounts is a bytes + items pair.
type JobCounts struct {
	Bytes int64 `json:"bytes"`
	Items int64 `json:"items"`
}

// JobResult is the outcome for one source item.
type JobResult struct {
	Source  string `json:"source"`
	Target  string `json:"target"`
	Error   string `json:"error,omitempty"`
	Warning string `json:"warning,omitempty"`
	Skipped bool   `json:"skipped,omitempty"`
	// Tags are the Finder tags the item got (Tidy Folder with tags).
	Tags []string `json:"tags,omitempty"`
}

// JobConflict describes the name conflict a job is waiting on.
type JobConflict struct {
	Source Entry `json:"source"`
	Target Entry `json:"target"`
	// Remaining is the number of further conflicts known so far (not
	// counting this one): top-level conflicts found by the pre-scan plus
	// those discovered while merging folders.
	Remaining int `json:"remaining"`
	// CanReplace is false when one item is a folder and the other is not
	// (only skip / keepboth are allowed then).
	CanReplace bool `json:"canReplace"`
}

// JobView is the JSON representation of a job.
type JobView struct {
	ID       string       `json:"id"`
	Kind     string       `json:"kind"`
	Label    string       `json:"label"`
	State    string       `json:"state"`
	Total    JobCounts    `json:"total"`
	Done     JobCounts    `json:"done"`
	Current  string       `json:"current"`
	Speed    int64        `json:"speed"`    // bytes per second, 0 = unknown
	ETA      *int64       `json:"eta"`      // seconds, null = unknown
	Started  *int64       `json:"started"`  // Unix ms, null while queued
	Finished *int64       `json:"finished"` // Unix ms, null until finished
	Results  []JobResult  `json:"results"`
	Conflict *JobConflict `json:"conflict"`
	Error    string       `json:"error"`
	// Additions: destination folder and, for compress / extract, the
	// created archive or extraction folder.
	Dest   string `json:"dest,omitempty"`
	Path   string `json:"path,omitempty"`
	Paused bool   `json:"paused"`
}

type jobDecision struct {
	action   string
	applyAll bool
}

type jobReq struct {
	Kind     string   `json:"kind"`
	Sources  []string `json:"sources"`
	Paths    []string `json:"paths"` // alias of sources for kind=trash
	Dest     string   `json:"dest"`
	Archive  string   `json:"archive"`
	Mode     string   `json:"mode"`
	Name     string   `json:"name"`
	Conflict string   `json:"conflict"`
}

type job struct {
	a   *API
	id  string
	req jobReq // validated and cleaned

	ctx    context.Context
	cancel context.CancelFunc
	doneCh chan struct{}
	decide chan jobDecision

	mu        sync.Mutex
	kind      string
	label     string
	state     string
	started   bool
	paused    bool
	resume    chan struct{}
	total     JobCounts
	done      JobCounts
	current   string
	speed     float64
	sampleT   time.Time
	sampleB   int64
	startedAt time.Time
	endedAt   time.Time
	results   []JobResult
	conflict  *JobConflict
	err       string
	path      string
	lastEmit  time.Time

	// sync carries the validated plan of a "sync" job (§17.6).
	sync *syncSpec
	// org carries the validated plan of an "organize" job (Collect, Tidy
	// Folder; organize.go).
	org *orgSpec

	policy        string
	policyFromAll bool // policy came from "apply to all" (ask again when replace is impossible)
	conflictsKnow int
	conflictsSeen int

	slotFreed bool // guarded by jobManager.mu: the running slot was given back
}

type jobManager struct {
	mu      sync.Mutex
	next    int
	jobs    []*job
	queue   []*job
	running int
}

func (a *API) jobs() *jobManager {
	return a.State("jobs", func() any { return &jobManager{} }).(*jobManager)
}

// ---------------------------------------------------------------- HTTP

func (a *API) jobsHandler(w http.ResponseWriter, r *http.Request) {
	m := a.jobs()
	switch r.Method {
	case http.MethodGet:
		m.mu.Lock()
		m.pruneLocked()
		list := append([]*job(nil), m.jobs...)
		m.mu.Unlock()
		out := make([]JobView, 0, len(list))
		for _, j := range list {
			out = append(out, j.view())
		}
		writeJSON(w, http.StatusOK, map[string]any{"jobs": out})
	case http.MethodPost:
		var req jobReq
		if err := decodeBulk(w, r, &req); err != nil {
			fail(w, err)
			return
		}
		j, err := a.newJob(req)
		if err != nil {
			fail(w, err)
			return
		}
		// leave guard (preflight): asked before the job exists, so nothing
		// is written, staged or queued until the owner agreed
		if err := a.jobLeaveGuard(r, j.req); err != nil {
			j.cancel()
			fail(w, err)
			return
		}
		m.add(j)
		writeJSON(w, http.StatusAccepted, map[string]any{"id": j.id, "job": j.view()})
	default:
		w.Header().Set("Allow", "GET, POST")
		writeErr(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

func (a *API) jobHandler(w http.ResponseWriter, r *http.Request) {
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/jobs/"), "/")
	id, action, _ := strings.Cut(rest, "/")
	j := a.jobs().get(id)
	if j == nil || strings.Contains(action, "/") {
		writeErr(w, http.StatusNotFound, "Job not found")
		return
	}
	if action == "" {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			writeErr(w, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}
		writeJSON(w, http.StatusOK, j.view())
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeErr(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	var err error
	switch action {
	case "pause":
		err = a.jobs().pause(j)
	case "resume":
		err = a.jobs().resumeJob(j)
	case "cancel":
		a.jobs().cancelJob(j)
		// Give the worker a moment so the response usually shows the
		// final state; the SSE event follows in any case.
		select {
		case <-j.doneCh:
		case <-time.After(time.Second):
		}
	case "resolve":
		var req struct {
			Action   string `json:"action"`
			ApplyAll bool   `json:"applyAll"`
		}
		if err = decode(w, r, &req); err == nil {
			err = j.resolve(req.Action, req.ApplyAll)
		}
	default:
		writeErr(w, http.StatusNotFound, "Unknown job action: "+action)
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, j.view())
}

// ---------------------------------------------------------------- manager

func (m *jobManager) get(id string) *job {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, j := range m.jobs {
		if j.id == id {
			return j
		}
	}
	return nil
}

// unfinished returns the jobs that have not finished, oldest first.
func (m *jobManager) unfinished() []JobView {
	m.mu.Lock()
	list := append([]*job(nil), m.jobs...)
	m.mu.Unlock()
	var out []JobView
	for _, j := range list {
		if v := j.view(); v.State != jobDone && v.State != jobFailed && v.State != jobCancelled {
			out = append(out, v)
		}
	}
	return out
}

func (m *jobManager) add(j *job) {
	m.mu.Lock()
	m.pruneLocked()
	m.next++
	j.id = "j" + strconv.Itoa(m.next)
	m.jobs = append(m.jobs, j)
	m.queue = append(m.queue, j)
	m.mu.Unlock()
	j.emit(true)
	m.schedule()
}

// pruneLocked drops finished jobs older than jobKeepFinished and keeps at
// most jobMaxFinished finished jobs.
func (m *jobManager) pruneLocked() {
	now := time.Now()
	var finished []*job
	keep := m.jobs[:0]
	for _, j := range m.jobs {
		j.mu.Lock()
		fin, ended := j.isFinishedLocked(), j.endedAt
		j.mu.Unlock()
		if fin && now.Sub(ended) > jobKeepFinished {
			continue
		}
		if fin {
			finished = append(finished, j)
		}
		keep = append(keep, j)
	}
	m.jobs = keep
	if extra := len(finished) - jobMaxFinished; extra > 0 {
		sort.Slice(finished, func(i, k int) bool { return finished[i].endedAt.Before(finished[k].endedAt) })
		drop := map[*job]bool{}
		for _, j := range finished[:extra] {
			drop[j] = true
		}
		keep := m.jobs[:0]
		for _, j := range m.jobs {
			if !drop[j] {
				keep = append(keep, j)
			}
		}
		m.jobs = keep
	}
}

// schedule starts queued (not paused) jobs while fewer than
// jobMaxRunning run.
func (m *jobManager) schedule() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for m.running < jobMaxRunning {
		idx := -1
		for i, j := range m.queue {
			j.mu.Lock()
			ok := !j.paused
			j.mu.Unlock()
			if ok {
				idx = i
				break
			}
		}
		if idx < 0 {
			return
		}
		j := m.queue[idx]
		m.queue = append(m.queue[:idx], m.queue[idx+1:]...)
		m.running++
		j.a.goSafe("jobs.worker", func() { m.runJob(j) })
	}
}

func (m *jobManager) runJob(j *job) {
	defer m.freeSlot(j) // also after a panic (goSafe logs it)
	j.execute()
}

// freeSlot gives j's running slot back, once: either when its worker ends
// or earlier, when a cancelled worker is stuck (abandon).
func (m *jobManager) freeSlot(j *job) {
	m.mu.Lock()
	first := !j.slotFreed
	if first {
		j.slotFreed = true
		m.running--
	}
	m.mu.Unlock()
	if first {
		m.schedule()
	}
}

// abandon runs jobStopGrace after a running job was cancelled. If its
// worker has not ended by then it is blocked in a call that doesn't return
// (a volume that stopped answering): the job is shown as cancelled and its
// slot is freed. The worker ends in the background once the call returns;
// it stops at its next checkpoint, removes a partially written file and
// records undo for what it completed, as after any cancel.
func (m *jobManager) abandon(j *job) {
	select {
	case <-j.doneCh:
		return
	default:
	}
	if j.a.closing.Load() {
		return // shutting down: Shutdown waits for the workers itself
	}
	j.mu.Lock()
	if j.isFinishedLocked() {
		j.mu.Unlock()
		return
	}
	j.state = jobCancelled
	j.endedAt = time.Now()
	j.current = ""
	j.conflict = nil
	j.speed = 0
	j.mu.Unlock()
	j.emit(true)
	m.freeSlot(j)
}

func (m *jobManager) dequeue(j *job) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, q := range m.queue {
		if q == j {
			m.queue = append(m.queue[:i], m.queue[i+1:]...)
			return true
		}
	}
	return false
}

func (m *jobManager) pause(j *job) error {
	j.mu.Lock()
	switch j.state {
	case jobQueued, jobRunning:
	case jobPaused:
		j.mu.Unlock()
		return nil
	default:
		st := j.state
		j.mu.Unlock()
		return conflict("The job can't be paused while it is %s", st)
	}
	j.paused = true
	j.resume = make(chan struct{})
	j.state = jobPaused
	j.speed = 0
	j.mu.Unlock()
	j.emit(true)
	return nil
}

func (m *jobManager) resumeJob(j *job) error {
	j.mu.Lock()
	if j.state != jobPaused {
		st := j.state
		j.mu.Unlock()
		if st == jobQueued || st == jobRunning {
			return nil
		}
		return conflict("The job can't be resumed while it is %s", st)
	}
	j.paused = false
	close(j.resume)
	if j.started {
		j.state = jobRunning
	} else {
		j.state = jobQueued
	}
	j.sampleT, j.sampleB = time.Now(), j.done.Bytes
	j.mu.Unlock()
	j.emit(true)
	m.schedule()
	return nil
}

func (m *jobManager) cancelJob(j *job) {
	j.cancel()
	if m.dequeue(j) { // never started: finish right here
		j.mu.Lock()
		j.state = jobCancelled
		j.endedAt = time.Now()
		j.mu.Unlock()
		close(j.doneCh)
		j.emit(true)
		return
	}
	time.AfterFunc(jobStopGrace, func() { m.abandon(j) })
}

// ---------------------------------------------------------------- job state

func (j *job) isFinishedLocked() bool {
	return j.state == jobDone || j.state == jobFailed || j.state == jobCancelled
}

func msPtr(t time.Time) *int64 {
	if t.IsZero() {
		return nil
	}
	v := t.UnixMilli()
	return &v
}

func (j *job) view() JobView {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.viewLocked()
}

func (j *job) viewLocked() JobView {
	v := JobView{ID: j.id, Kind: j.kind, Label: j.label, State: j.state, Total: j.total, Done: j.done,
		Current: j.current, Started: msPtr(j.startedAt), Finished: msPtr(j.endedAt),
		Results: append([]JobResult{}, j.results...), Error: j.err, Dest: j.req.Dest, Path: j.path, Paused: j.paused}
	if j.conflict != nil {
		c := *j.conflict
		v.Conflict = &c
	}
	if j.state == jobRunning && j.speed > 0 {
		v.Speed = int64(j.speed)
		if rem := j.total.Bytes - j.done.Bytes; j.total.Bytes > 0 && rem >= 0 {
			eta := int64(float64(rem)/j.speed + 0.5)
			v.ETA = &eta
		}
	}
	return v
}

// emit broadcasts the job (forced, or throttled to jobEmitInterval).
func (j *job) emit(force bool) {
	j.mu.Lock()
	now := time.Now()
	if !force && now.Sub(j.lastEmit) < jobEmitInterval {
		j.mu.Unlock()
		return
	}
	j.lastEmit = now
	v := j.viewLocked()
	j.mu.Unlock()
	j.a.eventHub().Broadcast(map[string]any{"type": "job", "job": v})
}

func (j *job) setState(s string) {
	j.mu.Lock()
	j.state = s
	j.mu.Unlock()
	j.emit(true)
}

// wait is the pause / cancel checkpoint (before every file and chunk).
func (j *job) wait() error {
	if jobTestDelay > 0 {
		time.Sleep(jobTestDelay)
	}
	for {
		j.mu.Lock()
		if j.ctx.Err() != nil {
			j.mu.Unlock()
			return errJobCancelled
		}
		if !j.paused {
			j.mu.Unlock()
			return nil
		}
		ch := j.resume
		j.mu.Unlock()
		select {
		case <-ch:
		case <-j.ctx.Done():
		}
	}
}

func (j *job) addBytes(n int64) {
	j.mu.Lock()
	j.done.Bytes += n
	j.sampleSpeedLocked()
	j.mu.Unlock()
	j.emit(false)
}

func (j *job) sampleSpeedLocked() {
	now := time.Now()
	if j.sampleT.IsZero() {
		j.sampleT, j.sampleB = now, j.done.Bytes
		return
	}
	dt := now.Sub(j.sampleT)
	if dt < jobSpeedInterval {
		return
	}
	rate := float64(j.done.Bytes-j.sampleB) / dt.Seconds()
	if j.speed == 0 {
		j.speed = rate
	} else {
		j.speed = 0.6*j.speed + 0.4*rate
	}
	j.sampleT, j.sampleB = now, j.done.Bytes
}

func (j *job) addItem(string) {
	j.mu.Lock()
	j.done.Items++
	j.mu.Unlock()
	j.emit(false)
}

func (j *job) setCurrent(p string) {
	j.mu.Lock()
	j.current = p
	j.mu.Unlock()
	j.emit(false)
}

// syncDone sets the done counters to the pre-scanned totals of the items
// finished so far (renames, skips and folders count at once). The jump is
// not counted as speed.
func (j *job) syncDone(c JobCounts) {
	j.mu.Lock()
	j.sampleB += c.Bytes - j.done.Bytes
	j.done = c
	j.mu.Unlock()
	j.emit(false)
}

func (j *job) addResult(r JobResult) {
	j.mu.Lock()
	j.results = append(j.results, r)
	j.mu.Unlock()
	j.emit(false)
}

func (j *job) ctl() *platform.CopyControl {
	return &platform.CopyControl{Ctx: j.ctx, Wait: j.wait, Progress: j.addBytes, Item: j.addItem, Current: j.setCurrent}
}

// ---------------------------------------------------------------- conflicts

// decideConflict returns the action for a conflict between src (shown as
// srcEntry) and the existing target: replace, skip or keepboth.
func (j *job) decideConflict(srcEntry Entry, target string, canReplace bool) (string, error) {
	j.mu.Lock()
	j.conflictsSeen++
	if j.conflictsSeen > j.conflictsKnow {
		j.conflictsKnow = j.conflictsSeen
	}
	policy, fromAll := j.policy, j.policyFromAll
	remaining := j.conflictsKnow - j.conflictsSeen
	j.mu.Unlock()
	if policy != policyAsk {
		if policy != policyReplace || canReplace {
			return policy, nil
		}
		if !fromAll { // conflict:"replace" given up front: keep both instead
			return policyKeepBoth, nil
		}
		// "replace all" chosen by the user but impossible here: ask.
	}
	if err := j.wait(); err != nil {
		return "", err
	}
	j.mu.Lock()
	j.conflict = &JobConflict{Source: srcEntry, Target: makeEntryAt(target), Remaining: remaining, CanReplace: canReplace}
	j.state = jobWaiting
	j.speed = 0
	j.mu.Unlock()
	j.emit(true)
	var d jobDecision
	select {
	case d = <-j.decide:
	case <-j.ctx.Done():
		j.mu.Lock()
		j.conflict = nil
		j.mu.Unlock()
		return "", errJobCancelled
	}
	j.mu.Lock()
	j.state = jobRunning
	j.sampleT, j.sampleB = time.Now(), j.done.Bytes
	if d.applyAll {
		j.policy, j.policyFromAll = d.action, true
	}
	j.mu.Unlock()
	j.emit(true)
	return d.action, nil
}

func (j *job) resolve(action string, applyAll bool) error {
	switch action {
	case policyReplace, policySkip, policyKeepBoth:
	default:
		return badRequest("Invalid action: %s (replace, skip, keepboth)", action)
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.state != jobWaiting || j.conflict == nil {
		return conflict("The job is not waiting for a decision")
	}
	if action == policyReplace && !j.conflict.CanReplace {
		return badRequest("A folder and a file can't replace each other; choose Skip or Keep both")
	}
	j.conflict = nil
	j.state = jobRunning
	j.decide <- jobDecision{action, applyAll} // buffered (1)
	return nil
}

// makeEntryAt builds the Entry for an existing real path.
func makeEntryAt(p string) Entry {
	dir, name := splitPath(p)
	return makeEntry(dir, name)
}

func splitPath(p string) (string, string) {
	i := strings.LastIndexByte(p, '/')
	if i <= 0 {
		return "/", p[i+1:]
	}
	return p[:i], p[i+1:]
}

// ---------------------------------------------------------------- run

func (j *job) execute() {
	defer close(j.doneCh)
	j.mu.Lock()
	if j.ctx.Err() != nil {
		j.state = jobCancelled
		j.endedAt = time.Now()
		j.mu.Unlock()
		j.emit(true)
		return
	}
	j.started = true
	j.startedAt = time.Now()
	if j.paused {
		j.state = jobPaused
	} else {
		j.state = jobRunning
	}
	j.mu.Unlock()
	j.emit(true)

	var err error
	func() {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("Internal error: %v", r)
			}
		}()
		err = j.run()
	}()

	j.mu.Lock()
	j.endedAt = time.Now()
	j.current = ""
	j.conflict = nil
	j.speed = 0
	switch {
	case j.ctx.Err() != nil || errors.Is(err, errJobCancelled):
		j.state = jobCancelled
	case err != nil:
		j.state = jobFailed
		j.err = errMessage(err)
	default:
		j.state = jobDone
		if n := len(j.results); n > 0 {
			failed := 0
			for _, r := range j.results {
				if r.Error != "" {
					failed++
				}
			}
			if failed == n {
				j.state = jobFailed
				j.err = j.results[0].Error
			}
		}
	}
	j.mu.Unlock()
	j.emit(true)
}

// isCancel reports whether err stems from cancelling the job.
func isCancel(err error) bool {
	return errors.Is(err, errJobCancelled) || errors.Is(err, context.Canceled)
}
