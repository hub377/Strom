package ai

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"strom/internal/safego"
)

// Pull states.
const (
	StateQueued    = "queued"
	StateRunning   = "running"
	StateDone      = "done"
	StateFailed    = "failed"
	StateCancelled = "cancelled"
)

// PullView is the JSON form of a model download.
type PullView struct {
	ID        string  `json:"id"`
	Model     string  `json:"model"`
	State     string  `json:"state"`
	Status    string  `json:"status"` // Ollama's status line ("pulling manifest", "downloading", "verifying sha256 digest", "success")
	Total     int64   `json:"total"`
	Completed int64   `json:"completed"`
	Percent   float64 `json:"percent"` // 0…100, -1 = unknown
	Error     string  `json:"error"`
	Started   int64   `json:"started"`
	Finished  *int64  `json:"finished"`
}

type pull struct {
	mu       sync.Mutex
	v        PullView
	cancel   context.CancelFunc
	done     chan struct{}
	lastEmit time.Time
	layers   map[string][2]int64
}

// PullRegistry runs Ollama model downloads (one per model at a time).
type PullRegistry struct {
	s     *Service
	mu    sync.Mutex
	next  int
	pulls []*pull
}

func newPullRegistry(s *Service) *PullRegistry { return &PullRegistry{s: s} }

// pullEmitInterval throttles progress events.
var pullEmitInterval = 250 * time.Millisecond

// ErrPullRunning: the model is already being downloaded.
var ErrPullRunning = errors.New("this model is already downloading")

// validPullName accepts Ollama model references.
func validPullName(m string) error {
	if m == "" || len(m) > 200 {
		return fmt.Errorf("model name is missing or too long")
	}
	for _, r := range m {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune(":._-/@", r)) {
			return fmt.Errorf("invalid model name %q", m)
		}
	}
	return nil
}

// Start begins downloading model via Ollama.
func (r *PullRegistry) Start(model string) (PullView, error) {
	model = strings.TrimSpace(model)
	if err := validPullName(model); err != nil {
		return PullView{}, err
	}
	set := r.s.Settings()
	pc := set.Providers[ProvOllama]
	if !set.UseModels {
		return PullView{}, ErrModelsOff
	}
	if !pc.Enabled {
		return PullView{}, errors.New("Ollama is turned off in Settings › Intelligence")
	}
	r.mu.Lock()
	r.pruneLocked()
	for _, p := range r.pulls {
		p.mu.Lock()
		busy := p.v.Model == model && (p.v.State == StateRunning || p.v.State == StateQueued)
		p.mu.Unlock()
		if busy {
			r.mu.Unlock()
			return PullView{}, ErrPullRunning
		}
	}
	r.next++
	ctx, cancel := context.WithCancel(context.Background())
	p := &pull{v: PullView{ID: fmt.Sprintf("p%d", r.next), Model: model, State: StateRunning, Status: "starting",
		Percent: -1, Started: time.Now().UnixMilli()}, cancel: cancel, done: make(chan struct{}), layers: map[string][2]int64{}}
	r.pulls = append(r.pulls, p)
	r.mu.Unlock()
	r.emit(p, true)
	ol := NewOllama(pc.BaseURL, r.s.client, 0)
	safego.Go("ai.pull", func() { r.run(ctx, p, ol) })
	return p.view(), nil
}

func (p *pull) view() PullView {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.v
}

func (r *PullRegistry) emit(p *pull, force bool) {
	p.mu.Lock()
	if !force && time.Since(p.lastEmit) < pullEmitInterval {
		p.mu.Unlock()
		return
	}
	p.lastEmit = time.Now()
	v := p.v
	p.mu.Unlock()
	r.s.emit(map[string]any{"type": "mind", "what": "pull", "pull": v})
}

func (r *PullRegistry) run(ctx context.Context, p *pull, o *Ollama) {
	defer close(p.done)
	start := time.Now()
	err := o.Pull(ctx, p.v.Model, func(pp PullProgress) {
		p.mu.Lock()
		p.v.Status = pp.Status
		if pp.Digest != "" && pp.Total > 0 {
			p.layers[pp.Digest] = [2]int64{pp.Total, pp.Completed}
			var t, c int64
			for _, l := range p.layers {
				t += l[0]
				c += l[1]
			}
			p.v.Total, p.v.Completed = t, c
			p.v.Percent = float64(int(float64(c)*1000/float64(t))) / 10
		}
		if pp.Status == "success" {
			p.v.Percent = 100
		}
		p.mu.Unlock()
		r.emit(p, false)
	})
	p.mu.Lock()
	now := time.Now().UnixMilli()
	p.v.Finished = &now
	switch {
	case err == nil:
		p.v.State, p.v.Percent, p.v.Status = StateDone, 100, "success"
	case errors.Is(err, context.Canceled) && ctx.Err() != nil:
		p.v.State, p.v.Error = StateCancelled, "Cancelled"
	default:
		p.v.State, p.v.Error = StateFailed, pullErrMessage(err, o.baseURL)
	}
	p.mu.Unlock()
	r.s.Log.Append(LogEntry{Time: time.Now().UTC(), Provider: ProvOllama, Model: p.v.Model, Task: "pull",
		Paths: []string{}, OK: err == nil, Error: p.view().Error, DurationMs: time.Since(start).Milliseconds()})
	r.s.InvalidateHealth()
	r.emit(p, true)
}

func pullErrMessage(err error, base string) string {
	var he *HTTPError
	if errors.As(err, &he) {
		return he.Error()
	}
	msg := err.Error()
	if strings.Contains(msg, "connection refused") || strings.Contains(msg, "no such host") {
		return "Ollama is not running at " + base + " — install it from ollama.com and start it"
	}
	return msg
}

// Get returns a pull by id.
func (r *PullRegistry) Get(id string) (PullView, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, p := range r.pulls {
		if p.v.ID == id {
			return p.view(), true
		}
	}
	return PullView{}, false
}

// Cancel stops a running pull.
func (r *PullRegistry) Cancel(id string) (PullView, bool) {
	r.mu.Lock()
	var target *pull
	for _, p := range r.pulls {
		if p.v.ID == id {
			target = p
		}
	}
	r.mu.Unlock()
	if target == nil {
		return PullView{}, false
	}
	target.cancel()
	select {
	case <-target.done:
	case <-time.After(3 * time.Second):
	}
	return target.view(), true
}

// Wait blocks until the pull finished (tests).
func (r *PullRegistry) Wait(id string, d time.Duration) (PullView, bool) {
	r.mu.Lock()
	var target *pull
	for _, p := range r.pulls {
		if p.v.ID == id {
			target = p
		}
	}
	r.mu.Unlock()
	if target == nil {
		return PullView{}, false
	}
	select {
	case <-target.done:
		return target.view(), true
	case <-time.After(d):
		return target.view(), false
	}
}

// List returns all pulls, oldest first.
func (r *PullRegistry) List() []PullView {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pruneLocked()
	out := make([]PullView, 0, len(r.pulls))
	for _, p := range r.pulls {
		out = append(out, p.view())
	}
	return out
}

// pruneLocked keeps finished pulls for 10 minutes.
func (r *PullRegistry) pruneLocked() {
	keep := r.pulls[:0]
	for _, p := range r.pulls {
		v := p.view()
		if v.Finished != nil && time.Since(time.UnixMilli(*v.Finished)) > 10*time.Minute {
			continue
		}
		keep = append(keep, p)
	}
	r.pulls = keep
}

func (r *PullRegistry) cancelAll() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, p := range r.pulls {
		p.cancel()
	}
}
