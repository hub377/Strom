package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"strom/internal/safego"
	"strom/internal/store"
)

// GardenProposal is one proposal returned by the garden model (§19.4
// shape; createdBy is always "gardener").
type GardenProposal struct {
	Kind       string        `json:"kind"`
	Title      string        `json:"title"`
	Detail     string        `json:"detail,omitempty"`
	Targets    []string      `json:"targets"`
	To         string        `json:"to,omitempty"`
	Entity     *GardenEntity `json:"entity,omitempty"`
	Dest       string        `json:"dest,omitempty"`
	NewName    string        `json:"newName,omitempty"`
	Label      string        `json:"label,omitempty"`
	Confidence float64       `json:"confidence"`
	Evidence   []string      `json:"evidence"`
}

// GardenEntity names a (new) entity.
type GardenEntity struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// GardenSource is the graph side (implemented by the Mind adapter).
type GardenSource interface {
	// Digest returns a compact JSON digest, the set of ids/paths proposals
	// may target, and the file paths it mentions (privacy + log).
	Digest(max int) (digest json.RawMessage, known map[string]bool, paths []string)
	// Add hands validated proposals to the inbox; returns how many were
	// accepted (after suppression).
	Add(ps []GardenProposal) (int, error)
}

// GardenProposalKinds are the kinds the gardener may propose.
var GardenProposalKinds = []string{"link", "entity", "merge", "name", "place", "cluster", "version"}

// GardenSchema is the answer schema of the garden task.
func GardenSchema(max int) *Schema {
	f := false
	return &Schema{Type: "object", Required: []string{"proposals"}, AdditionalProperties: &f,
		Properties: map[string]*Schema{
			"proposals": {Type: "array", MaxItems: max, Items: &Schema{
				Type: "object", Required: []string{"kind", "title", "targets", "confidence"},
				Properties: map[string]*Schema{
					"kind":    {Type: "string", Enum: GardenProposalKinds},
					"title":   {Type: "string", MaxLength: 120},
					"detail":  {Type: "string", MaxLength: 500},
					"targets": {Type: "array", MaxItems: 50, Items: &Schema{Type: "string", MaxLength: 4096}},
					"to":      {Type: "string", MaxLength: 200},
					"entity": {Type: "object", Required: []string{"name", "type"}, Properties: map[string]*Schema{
						"name": {Type: "string", MaxLength: 100},
						"type": {Type: "string", Enum: []string{"customer", "project", "person", "topic"}},
					}},
					"dest":       {Type: "string", MaxLength: 4096},
					"newName":    {Type: "string", MaxLength: 255},
					"label":      {Type: "string", MaxLength: 100},
					"confidence": {Type: "number", Minimum: F(0), Maximum: F(1)},
					"evidence":   {Type: "array", MaxItems: 5, Items: &Schema{Type: "string", MaxLength: 200}},
				}}},
		}}
}

const gardenSystem = `You are the Gardener of Strom, a file manager that keeps a meaning graph over the user's files.
Review the graph digest and propose at most %d small, high-value improvements: links of files to entities or clusters, new entities, merges of duplicate entities, renames that follow the folder's naming pattern, better places for misplaced files, new clusters (projects), version groups.
Rules: only use ids and paths that appear in the digest, exactly as written; never invent files; prefer fewer, confident proposals; do not repeat proposals the user rejected; title is a short imperative sentence; evidence lists the concrete reasons.
Answer only with JSON matching the schema.`

// GardenRun is one gardener run.
type GardenRun struct {
	ID        string `json:"id"`
	State     string `json:"state"`
	Started   int64  `json:"started"`
	Finished  *int64 `json:"finished"`
	Provider  string `json:"provider"`
	Model     string `json:"model"`
	Proposals int    `json:"proposals"`
	Rejected  int    `json:"rejected"`
	Error     string `json:"error"`
}

// GardenSummary is GET /api/mind/garden.
type GardenSummary struct {
	Schedule string      `json:"schedule"`
	LastRun  int64       `json:"lastRun"`
	NextRun  int64       `json:"nextRun"`
	Running  bool        `json:"running"`
	Runs     []GardenRun `json:"runs"`
}

// Gardener runs §19.9 reviews.
type Gardener struct {
	s       *Service
	mu      sync.Mutex
	src     GardenSource
	runs    []*GardenRun
	next    int
	running bool
	lastRun int64
	timer   *time.Timer
	stopped bool
	wg      sync.WaitGroup

	// failure back-off (B-05): after a failed run the next scheduled
	// attempt waits gardenBackoffBase·2^(n-1), at most gardenBackoffMax.
	failures    int
	lastAttempt int64     // ms of the last finished attempt (failed or not)
	sourceAt    time.Time // when the graph source first appeared
	now         func() time.Time
}

// Back-off of scheduled runs after failures.
const (
	gardenBackoffBase = 30 * time.Minute
	gardenBackoffMax  = 6 * time.Hour
)

func newGardener(s *Service) *Gardener {
	g := &Gardener{s: s, now: s.now}
	var st struct {
		LastRun int64 `json:"lastRun"`
	}
	if _, err := store.LoadJSON(g.statePath(), gardenSpec, &st); err == nil {
		g.lastRun = st.LastRun
	}
	return g
}

func (g *Gardener) statePath() string { return filepath.Join(g.s.dir, "garden.json") }

// SetSource connects the graph and (re)arms the schedule.
func (g *Gardener) SetSource(src GardenSource) {
	g.mu.Lock()
	g.src = src
	if g.sourceAt.IsZero() {
		g.sourceAt = g.now()
	}
	g.mu.Unlock()
	g.reschedule()
}

// ErrGardenRunning: a run is already active.
var ErrGardenRunning = errors.New("the Gardener is already running")

// gardenInterval returns the schedule interval (0 = manual only).
func (g *Gardener) interval() time.Duration {
	set := g.s.Settings()
	if !set.UseModels || g.s.Tier().Models.GardenOnDemand {
		return 0 // models off: no schedule, no model call
	}
	switch set.Gardener.Schedule {
	case "daily":
		return 24 * time.Hour
	case "weekly":
		return 7 * 24 * time.Hour
	}
	return 0
}

// Summary reports the schedule and recent runs.
func (g *Gardener) Summary() GardenSummary {
	iv := g.interval()
	g.mu.Lock()
	defer g.mu.Unlock()
	sum := GardenSummary{Schedule: g.s.Settings().Gardener.Schedule, LastRun: g.lastRun, Running: g.running, Runs: []GardenRun{}}
	if iv == 0 {
		sum.Schedule = "manual"
	} else if g.src != nil {
		sum.NextRun = g.nextAtLocked(iv).UnixMilli()
	}
	for i := len(g.runs) - 1; i >= 0; i-- {
		sum.Runs = append(sum.Runs, *g.runs[i])
	}
	return sum
}

// backoffLocked is the pause after the failures so far (0 = none).
func (g *Gardener) backoffLocked() time.Duration {
	if g.failures == 0 {
		return 0
	}
	d := gardenBackoffBase
	for i := 1; i < g.failures && d < gardenBackoffMax; i++ {
		d *= 2
	}
	if d > gardenBackoffMax {
		d = gardenBackoffMax
	}
	return d
}

func (g *Gardener) nextAtLocked(iv time.Duration) time.Time {
	var t time.Time
	if g.lastRun == 0 {
		// first scheduled run one hour after the source appears (the
		// graph needs time to fill)
		anchor := g.sourceAt
		if anchor.IsZero() {
			anchor = g.now()
		}
		t = anchor.Add(time.Hour).Truncate(time.Minute)
	} else {
		t = time.UnixMilli(g.lastRun).Add(iv)
	}
	if b := g.backoffLocked(); b > 0 && g.lastAttempt > 0 {
		if after := time.UnixMilli(g.lastAttempt).Add(b); after.After(t) {
			t = after
		}
	}
	return t
}

// reschedule arms the timer for the next scheduled run.
func (g *Gardener) reschedule() {
	if !ModelsAllowed() {
		return // the gardener asks a model; none in this build
	}
	iv := g.interval()
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.timer != nil {
		g.timer.Stop()
		g.timer = nil
	}
	if iv == 0 || g.src == nil || g.stopped {
		return
	}
	d := g.nextAtLocked(iv).Sub(g.now())
	if d < time.Minute {
		d = time.Minute
	}
	g.timer = time.AfterFunc(d, g.scheduled)
}

func (g *Gardener) scheduled() {
	if !ModelsAllowed() {
		return
	}
	if !g.s.Settings().UseModels {
		return // switched off meanwhile; saving the settings re-arms the schedule
	}
	lp := &LoadPolicy{S: g.s}
	if !lp.MayRun(PriorityMaintenance) {
		g.mu.Lock()
		if !g.stopped {
			g.timer = time.AfterFunc(30*time.Minute, g.scheduled)
		}
		g.mu.Unlock()
		return
	}
	if run, err := g.Start(); err == nil {
		g.Wait(run.ID, time.Hour)
	}
	g.reschedule()
}

func (g *Gardener) stop() {
	g.mu.Lock()
	g.stopped = true
	if g.timer != nil {
		g.timer.Stop()
	}
	g.mu.Unlock()
}

// Start begins a run (POST /api/mind/garden).
func (g *Gardener) Start() (GardenRun, error) {
	g.mu.Lock()
	if g.src == nil {
		g.mu.Unlock()
		return GardenRun{}, errors.New("Strom Mind is not running")
	}
	if g.running {
		g.mu.Unlock()
		return GardenRun{}, ErrGardenRunning
	}
	g.running = true
	g.next++
	r := &GardenRun{ID: fmt.Sprintf("g%d", g.next), State: StateRunning, Started: g.now().UnixMilli()}
	g.runs = append(g.runs, r)
	if len(g.runs) > 10 {
		g.runs = g.runs[len(g.runs)-10:]
	}
	src := g.src
	view := *r
	g.wg.Add(1)
	g.mu.Unlock()
	g.s.emit(map[string]any{"type": "mind", "what": "garden", "run": view})
	safego.Go("ai.gardener", func() {
		defer g.wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		res := g.run(ctx, src)
		g.mu.Lock()
		now := g.now().UnixMilli()
		r.State, r.Finished, r.Provider, r.Model = res.State, &now, res.Provider, res.Model
		r.Proposals, r.Rejected, r.Error = res.Proposals, res.Rejected, res.Error
		g.running = false
		g.lastAttempt = now
		if res.State == StateDone {
			g.lastRun, g.failures = now, 0
			_ = store.SaveJSON(g.statePath(), gardenSpec, map[string]int64{"lastRun": now})
		} else {
			g.failures++
		}
		view := *r
		g.mu.Unlock()
		g.s.emit(map[string]any{"type": "mind", "what": "garden", "run": view})
	})
	return view, nil
}

// Wait blocks until run id finished or d elapsed.
func (g *Gardener) Wait(id string, d time.Duration) (GardenRun, bool) {
	end := time.Now().Add(d)
	for {
		g.mu.Lock()
		for _, r := range g.runs {
			if r.ID == id && r.Finished != nil {
				v := *r
				g.mu.Unlock()
				return v, true
			}
		}
		g.mu.Unlock()
		if time.Now().After(end) {
			return GardenRun{}, false
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// RunOnce runs the gardener synchronously (tests, scheduled runs).
func (g *Gardener) run(ctx context.Context, src GardenSource) GardenRun {
	set := g.s.Settings()
	max := set.Gardener.MaxProposals
	res := GardenRun{State: StateFailed}
	if !set.UseModels { // no model, so no reason to build a digest either
		res.Error = ErrModelsOff.Error()
		return res
	}
	digest, known, paths := src.Digest(200)
	var rejected int
	check := func(raw json.RawMessage) error {
		_, n, err := ValidateGardenProposals(raw, known, max)
		rejected = n
		return err
	}
	raw, meta, err := g.s.ChatJSON(ctx, ChatRequestSpec{
		Task: TaskGarden, Paths: paths,
		System:     fmt.Sprintf(gardenSystem, max),
		User:       "Graph digest:\n" + string(digest),
		Schema:     GardenSchema(max),
		SchemaName: "garden_proposals",
		MaxTokens:  4096,
		Check:      check,
	})
	res.Provider, res.Model = meta.Provider, meta.Model
	if err != nil {
		res.Error = err.Error()
		return res
	}
	ps, n, _ := ValidateGardenProposals(raw, known, max)
	rejected = n
	added, err := src.Add(ps)
	res.Proposals, res.Rejected = added, rejected
	if err != nil {
		// Mind refused them (its own validation); not a failed run
		res.Rejected += len(ps)
		res.Error = err.Error()
	}
	res.State = StateDone
	return res
}

// ValidateGardenProposals decodes the model's answer and keeps only
// proposals whose targets all exist in known (ids or paths). It returns
// an error (used as the retry hint) when nothing valid remains although
// proposals were returned.
func ValidateGardenProposals(raw json.RawMessage, known map[string]bool, max int) ([]GardenProposal, int, error) {
	var ans struct {
		Proposals []GardenProposal `json:"proposals"`
	}
	if err := json.Unmarshal(raw, &ans); err != nil {
		return nil, 0, err
	}
	out := []GardenProposal{}
	rejected := 0
	var bad []string
	for _, p := range ans.Proposals {
		why := gardenProblem(p, known)
		if why != "" || len(out) >= max {
			rejected++
			if why != "" && len(bad) < 5 {
				bad = append(bad, why)
			}
			continue
		}
		if p.Confidence < 0 || p.Confidence > 1 {
			p.Confidence = 0.5
		}
		if p.Evidence == nil {
			p.Evidence = []string{}
		}
		out = append(out, p)
	}
	if len(out) == 0 && rejected > 0 {
		return out, rejected, fmt.Errorf("%s — use only ids and paths that appear in the digest, exactly as written", strings.Join(bad, "; "))
	}
	return out, rejected, nil
}

// gardenProblem explains why a proposal is invalid ("" = valid).
func gardenProblem(p GardenProposal, known map[string]bool) string {
	if !contains(GardenProposalKinds, p.Kind) {
		return fmt.Sprintf("unknown kind %q", p.Kind)
	}
	if strings.TrimSpace(p.Title) == "" {
		return "a proposal has no title"
	}
	if len(p.Targets) == 0 && p.Kind != "entity" {
		return fmt.Sprintf("%s proposal %q has no targets", p.Kind, p.Title)
	}
	for _, t := range p.Targets {
		if !known[t] {
			return fmt.Sprintf("target %q does not exist", t)
		}
	}
	if p.To != "" && !known[p.To] {
		return fmt.Sprintf("\"to\" %q does not exist", p.To)
	}
	if p.Dest != "" && !known[p.Dest] {
		return fmt.Sprintf("dest %q is not a known folder", p.Dest)
	}
	switch p.Kind {
	case "link":
		if p.To == "" && (p.Entity == nil || p.Entity.Name == "") {
			return "a link proposal needs \"to\" or \"entity\""
		}
	case "entity":
		if p.Entity == nil || strings.TrimSpace(p.Entity.Name) == "" {
			return "an entity proposal needs \"entity\""
		}
	case "merge", "version", "cluster":
		if len(p.Targets) < 2 {
			return fmt.Sprintf("a %s proposal needs at least two targets", p.Kind)
		}
	case "name":
		if strings.TrimSpace(p.NewName) == "" || strings.ContainsRune(p.NewName, '/') {
			return "a name proposal needs a valid \"newName\""
		}
	case "place":
		if p.Dest == "" {
			return "a place proposal needs \"dest\""
		}
	}
	return ""
}
