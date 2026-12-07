package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"strom/internal/safego"
	"strom/internal/store"
)

// Options configure a Service (all optional except Dir).
type Options struct {
	Dir      string // ConfigDir/mind
	Keys     KeyStore
	Hardware HardwareProbe
	Power    PowerProbe
	Client   *http.Client
	// Launcher detects/starts Ollama (default DefaultOllamaLauncher()).
	Launcher OllamaLauncher
	// Timeout per model request (default 120 s).
	Timeout time.Duration
	Now     func() time.Time
}

// Service is the AI layer of one Strom instance.
type Service struct {
	dir     string
	keys    KeyStore
	hw      HardwareProbe
	power   PowerProbe
	client  *http.Client
	timeout time.Duration
	now     func() time.Time

	Privacy *Privacy
	Log     *TransLog
	Apple   *AppleBridge
	Pulls   *PullRegistry
	Garden  *Gardener

	mu       sync.RWMutex
	settings Settings
	hwOnce   sync.Once
	hwFacts  Hardware

	health healthCache
	ollama *ollamaManager

	usageMu sync.Mutex
	usage   usage

	// remoteMu guards remote: the Ollama models a listing reported as remote
	// (cloud models under any name), by ollamaKey. Kept for the process;
	// a name is never taken off, so a step is never thought local again.
	// listed holds every model a listing showed (remote or not) and when
	// (s.now) it last did.
	remoteMu sync.Mutex
	remote   map[string]bool
	listed   map[string]time.Time

	// OnEvent receives progress events (pulls, gardener runs) for SSE.
	evMu    sync.RWMutex
	onEvent func(v any)
}

type usage struct {
	Month  string `json:"month"`
	Tokens int64  `json:"tokens"`
}

// New creates a service storing its files in o.Dir.
func New(o Options) *Service {
	if o.Keys == nil {
		if runtime.GOOS == "darwin" && os.Getenv("STROM_AI_FILE_KEYS") != "1" {
			o.Keys = NewKeychain(nil)
		} else {
			o.Keys = NewFileKeys(filepath.Join(o.Dir, "keys.json"))
		}
	}
	if o.Hardware == nil {
		o.Hardware = SystemProbe{}
	}
	if o.Power == nil {
		o.Power = &SystemPower{}
	}
	if o.Client == nil {
		o.Client = &http.Client{Transport: http.DefaultTransport}
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	s := &Service{
		dir: o.Dir, keys: o.Keys, hw: o.Hardware, power: o.Power, client: o.Client,
		timeout: o.Timeout, now: o.Now,
		Privacy: NewPrivacy(filepath.Join(o.Dir, "privacy.json")),
		Log:     NewTransLog(filepath.Join(o.Dir, "ai-log.jsonl")),
		Apple:   NewAppleBridge(),
	}
	s.settings = loadSettings(s.settingsPath())
	_, _ = store.LoadJSON(filepath.Join(o.Dir, "ai-usage.json"), usageSpec, &s.usage)
	if o.Launcher == nil {
		o.Launcher = DefaultOllamaLauncher()
	}
	s.ollama = newOllamaManager(s, o.Launcher)
	s.Pulls = newPullRegistry(s)
	s.Garden = newGardener(s)
	return s
}

var (
	registryMu sync.Mutex
	registry   = map[string]*Service{}
	// NewForDir builds the service ForDir returns (tests replace it).
	NewForDir = func(dir string) *Service { return New(Options{Dir: dir}) }
)

// ForDir returns the shared service for a mind directory (fsapi's routes
// and mind's init hook use the same instance).
func ForDir(dir string) *Service {
	dir = filepath.Clean(dir)
	registryMu.Lock()
	defer registryMu.Unlock()
	if s, ok := registry[dir]; ok {
		return s
	}
	s := NewForDir(dir)
	registry[dir] = s
	return s
}

// Install puts s into the ForDir registry (tests).
func Install(dir string, s *Service) {
	registryMu.Lock()
	registry[filepath.Clean(dir)] = s
	registryMu.Unlock()
}

// Forget removes dir's service from the registry and stops it.
func Forget(dir string) {
	registryMu.Lock()
	s := registry[filepath.Clean(dir)]
	delete(registry, filepath.Clean(dir))
	registryMu.Unlock()
	if s != nil {
		s.Close()
	}
}

// Close stops background work (pulls, gardener schedule).
func (s *Service) Close() {
	s.Pulls.cancelAll()
	s.Garden.stop()
	s.ollama.onQuit()
}

// Dir is the mind directory.
func (s *Service) Dir() string { return s.dir }

// SetEventSink installs the SSE broadcaster.
func (s *Service) SetEventSink(f func(v any)) {
	s.evMu.Lock()
	s.onEvent = f
	s.evMu.Unlock()
}

func (s *Service) emit(v any) {
	s.evMu.RLock()
	f := s.onEvent
	s.evMu.RUnlock()
	if f != nil {
		f(v)
	}
}

func (s *Service) settingsPath() string { return filepath.Join(s.dir, "ai-settings.json") }

// Settings returns a copy of the current settings (without hasKey).
func (s *Service) Settings() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settings.clone()
}

// PublicSettings returns the settings with hasKey filled in.
func (s *Service) PublicSettings() Settings {
	st := s.Settings()
	for p, pc := range st.Providers {
		pc.HasKey = s.hasKey(p)
		st.Providers[p] = pc
	}
	return st
}

func (s *Service) hasKey(p string) bool {
	if p != ProvAnthropic && p != ProvOpenAI && p != ProvOpenAICompat {
		return false
	}
	k, err := s.keys.Get(p)
	return err == nil && k != ""
}

// KeysKind is "keychain" or "file".
func (s *Service) KeysKind() string { return s.keys.Kind() }

// UpdateSettings merges patch (partial JSON) into the settings and saves.
func (s *Service) UpdateSettings(patch json.RawMessage) (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := MergeSettings(s.settings, patch)
	if err != nil {
		return Settings{}, err
	}
	if err := s.saveLocked(next); err != nil {
		return Settings{}, err
	}
	return next.clone(), nil
}

// ResetSettings restores the defaults.
func (s *Service) ResetSettings() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked(DefaultSettings())
}

func (s *Service) saveLocked(next Settings) error {
	if err := store.SaveJSON(s.settingsPath(), aiSettingsSpec, next); err != nil {
		return err
	}
	s.settings = next
	safego.Detached("ai.garden.reschedule", s.Garden.reschedule)
	return nil
}

// SetKey stores (key != "") or deletes (key == "") a provider's API key.
func (s *Service) SetKey(provider, key string) error {
	if provider != ProvAnthropic && provider != ProvOpenAI && provider != ProvOpenAICompat {
		return fmt.Errorf("provider %q takes no API key", provider)
	}
	if key == "" {
		return s.keys.Delete(provider)
	}
	if err := validKey(key); err != nil {
		return err
	}
	return s.keys.Set(provider, key)
}

// ---------------------------------------------------------------- tiers

// TierInfo describes the hardware tier in effect.
type TierInfo struct {
	ID       string     `json:"id"`
	Auto     bool       `json:"auto"`
	Detected string     `json:"detected"`
	Hardware Hardware   `json:"hardware"`
	RAMGB    float64    `json:"ramGB"`
	Models   TierModels `json:"models"` // effective (overrides applied)
}

// Tier returns the effective tier and its model names.
func (s *Service) Tier() TierInfo {
	s.hwOnce.Do(func() { s.hwFacts = s.hw.Probe() })
	set := s.Settings()
	det := TierFor(s.hwFacts)
	id := set.Tier
	if id == "auto" || id == "" {
		id = det
	}
	m := DefaultTierModels[id]
	if set.Models.Fast != "" {
		m.Fast = set.Models.Fast
	}
	if set.Models.Smart != "" {
		m.Smart = set.Models.Smart
	}
	if set.Models.Embed != "" {
		m.Embed = set.Models.Embed
	}
	return TierInfo{ID: id, Auto: set.Tier == "auto", Detected: det, Hardware: s.hwFacts,
		RAMGB: float64(s.hwFacts.MemBytes*10/gib) / 10, Models: m}
}

// ---------------------------------------------------------------- providers

// roleOf maps a task to a model role.
func roleOf(task string) string {
	switch task {
	case TaskEmbed:
		return "embed"
	case TaskGarden, TaskChat:
		return "smart"
	}
	return "fast"
}

// defaultModel returns the model a provider uses for a role.
func (s *Service) defaultModel(set Settings, provider, role string) string {
	if provider == ProvOllama {
		t := s.Tier().Models
		switch role {
		case "embed":
			return t.Embed
		case "smart":
			return t.Smart
		}
		return t.Fast
	}
	pc := set.Providers[provider]
	switch role {
	case "embed":
		return pc.EmbedModel
	case "smart":
		if pc.SmartModel != "" {
			return pc.SmartModel
		}
	}
	if provider == ProvApple && pc.ChatModel == "" {
		return "default"
	}
	return pc.ChatModel
}

// stepProvider is provider for a step the privacy gate has let through:
// the loopback Ollama provider learns whether the gate judged the step as
// running on this Mac, so it can refuse when a listing made since then
// reports the model as remote.
func (s *Service) stepProvider(set Settings, st step) (Provider, error) {
	p, err := s.provider(set, st.Provider)
	if a, ok := p.(*autoOllama); ok {
		a.gate = gateCloud
		if st.Locality == LocThisMac || st.Locality == "" {
			a.gate = gateLocal
		}
	}
	return p, err
}

// provider builds a provider instance from the current settings.
func (s *Service) provider(set Settings, name string) (Provider, error) {
	if !ModelsAllowed() && name != ProvLexical {
		return nil, ErrNotInBuild
	}
	pc := set.Providers[name]
	if !pc.Enabled {
		return nil, fmt.Errorf("%s is turned off", name)
	}
	switch name {
	case ProvOllama:
		o := NewOllama(pc.BaseURL, s.client, s.timeout)
		if isLoopbackURL(pc.BaseURL) {
			return &autoOllama{Ollama: o, m: s.ollama}, nil
		}
		return o, nil
	case ProvApple:
		if ok, _, _ := s.Apple.Status(); !ok {
			return nil, ErrUnavailable
		}
		return Apple{B: s.Apple}, nil
	case ProvLexical:
		return Lexical{}, nil
	case ProvOpenAICompat:
		key, _ := s.keys.Get(name)
		return NewOpenAI(name, pc.BaseURL, key, s.client, s.timeout), nil
	case ProvOpenAI, ProvAnthropic:
		key, err := s.keys.Get(name)
		if err != nil || key == "" {
			return nil, fmt.Errorf("%s has no API key", name)
		}
		if name == ProvOpenAI {
			return NewOpenAI(name, pc.BaseURL, key, s.client, s.timeout), nil
		}
		return NewAnthropic(pc.BaseURL, key, s.client, s.timeout), nil
	}
	return nil, fmt.Errorf("unknown provider %q", name)
}

// isCloudCfg reports whether a configured provider sends data off this
// Mac (needs folder level Cloud).
func isCloudCfg(set Settings, name string) bool {
	return IsCloud(name, set.Providers[name].BaseURL)
}

// localityCfg is the locality of a configured provider.
func localityCfg(set Settings, name string) string {
	return Locality(name, set.Providers[name].BaseURL)
}

// stepLocality is the locality of one model of a configured provider (an
// Ollama cloud model is "cloud" although Ollama runs on this Mac).
func (s *Service) stepLocality(set Settings, provider, model string) string {
	return modelLocality(provider, set.Providers[provider].BaseURL, model, s.isRemoteModel)
}

// ollamaKey normalises an Ollama model name for comparison ("name" is
// "name:latest").
func ollamaKey(model string) string {
	m := ollamaBaseName(model)
	if !strings.Contains(m, ":") {
		m += ":latest"
	}
	return m
}

// noteRemote remembers the models an Ollama listing showed, and which of
// them it reported as remote.
func (s *Service) noteRemote(models []ModelInfo) {
	now := s.now()
	s.remoteMu.Lock()
	defer s.remoteMu.Unlock()
	if s.remote == nil {
		s.remote, s.listed = map[string]bool{}, map[string]time.Time{}
	}
	for _, m := range models {
		k := ollamaKey(m.Name)
		s.listed[k] = now
		if m.Remote {
			s.remote[k] = true
		}
	}
}

func (s *Service) isRemoteModel(model string) bool {
	s.remoteMu.Lock()
	defer s.remoteMu.Unlock()
	return s.remote[ollamaKey(model)]
}

// ollamaRelist: how long a listing that showed a model as local is
// trusted. After that the model is listed again before it gets content
// of a Local folder, so a name re-created as an online model (ollama rm,
// ollama cp) is found.
const ollamaRelist = time.Minute

// listedLocal reports whether a recent listing showed model and not as
// remote, so no new listing is needed before a step that treats it as
// running on this Mac.
func (s *Service) listedLocal(model string) bool {
	k := ollamaKey(model)
	s.remoteMu.Lock()
	at, ok := s.listed[k]
	remote := s.remote[k]
	s.remoteMu.Unlock()
	return ok && !remote && s.now().Sub(at) < ollamaRelist
}

// listOllama lists the Ollama on this Mac for the remote check of a model
// and reports whether it answered. The listing is always a new one: the
// 5 s health cache may predate the model or the start of Ollama. Once a
// model is listed, listedLocal spares further listings for a minute.
func (s *Service) listOllama(ctx context.Context, set Settings) bool {
	h := s.ollamaHealthCached(ctx, set, true)
	return h.Running != nil && *h.Running
}

// learnOllama makes sure Strom has asked the Ollama on this Mac for its
// models before a step of provider/model is checked against the privacy
// level: a model Ollama runs on its online service under a name without a
// cloud tag (ollama cp) is known as remote only from that listing. It
// lists (at most 2 s) when no listing of the last minute has shown the
// model, so a headless run that never opened the overview is covered. The
// listing is made for the Ollama provider only.
func (s *Service) learnOllama(ctx context.Context, set Settings, provider, model string) {
	if provider != ProvOllama || model == "" || isCloudModelName(model) || !ModelsAllowed() || !set.UseModels {
		return
	}
	if pc := set.Providers[ProvOllama]; !pc.Enabled || !isLoopbackURL(pc.BaseURL) {
		return
	}
	if !s.listedLocal(model) && !s.isRemoteModel(model) {
		s.listOllama(ctx, set)
	}
}

// learnOllamaTask is learnOllama for every step of task.
func (s *Service) learnOllamaTask(ctx context.Context, set Settings, task string) {
	for _, st := range s.chain(set, task) {
		s.learnOllama(ctx, set, st.Provider, st.Model)
	}
}

// step is one entry of a resolved routing chain. Cloud means "leaves this
// Mac" (locality network or cloud): the step needs folder level Cloud.
type step struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Cloud    bool   `json:"cloud"`
	Locality string `json:"locality"` // this-mac | network | cloud
}

// metered: the provider counts against the cloud token budget (hosted
// services, remote OpenAI-compatible servers and Ollama's cloud models;
// not a user's own Ollama on another computer).
func (st step) metered() bool {
	return st.Cloud && (st.Provider != ProvOllama || st.Locality == LocCloud)
}

// chain resolves the routing chain of a task.
func (s *Service) chain(set Settings, task string) []step {
	r := set.Routing[task]
	role := roleOf(task)
	out := []step{}
	add := func(p, model string) {
		if model == "" {
			model = s.defaultModel(set, p, role)
		}
		loc := s.stepLocality(set, p, model)
		out = append(out, step{Provider: p, Model: model, Cloud: loc != LocThisMac, Locality: loc})
	}
	add(r.Provider, r.Model)
	for _, f := range r.Fallback {
		add(f, "")
	}
	return out
}

// ---------------------------------------------------------------- requests

// Meta describes which provider answered.
type Meta struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Usage    Usage  `json:"usage"`
}

// ErrNoModel: no provider in the chain could serve the task.
var ErrNoModel = errors.New("no model available")

// ChainError collects the failures of every step.
type ChainError struct {
	Task  string
	Steps []string
	// Failed: a configured model was asked (or held back by the budget) and
	// did not answer; the same request may succeed later (WP G). False when
	// no step had a model to ask (none configured, privacy, models off).
	Failed bool
}

func (e *ChainError) Error() string {
	return fmt.Sprintf("no model available for %s (%s)", e.Task, strings.Join(e.Steps, "; "))
}

func (e *ChainError) Unwrap() error { return ErrNoModel }

// privacyGate checks one step against the level of the request's paths.
func privacyGate(level string, st step) error {
	if level == LevelOff {
		return ErrPrivacy
	}
	if st.Cloud && level != LevelCloud {
		return ErrPrivacy
	}
	return nil
}

func (s *Service) budgetOK(set Settings, st step) error {
	if !st.metered() || set.CloudTokenBudget == 0 {
		return nil
	}
	s.usageMu.Lock()
	defer s.usageMu.Unlock()
	if s.usage.Month == s.now().Format("2006-01") && s.usage.Tokens >= set.CloudTokenBudget {
		return ErrBudget
	}
	return nil
}

func (s *Service) addUsage(st step, u Usage, bytes int) {
	if !st.metered() {
		return
	}
	n := int64(u.In + u.Out)
	if n == 0 {
		n = int64(bytes / 4)
	}
	s.usageMu.Lock()
	defer s.usageMu.Unlock()
	m := s.now().Format("2006-01")
	if s.usage.Month != m {
		s.usage = usage{Month: m}
	}
	s.usage.Tokens += n
	_ = store.SaveJSON(filepath.Join(s.dir, "ai-usage.json"), usageSpec, s.usage)
}

// CloudUsage returns this month's cloud tokens.
func (s *Service) CloudUsage() int64 {
	s.usageMu.Lock()
	defer s.usageMu.Unlock()
	if s.usage.Month != s.now().Format("2006-01") {
		return 0
	}
	return s.usage.Tokens
}

func (s *Service) logReq(task string, st step, paths []string, bytes int, u Usage, start time.Time, err error) {
	e := LogEntry{Time: s.now().UTC(), Provider: st.Provider, Model: st.Model, Task: task, Paths: paths,
		Bytes: bytes, TokensIn: u.In, TokensOut: u.Out, Cloud: st.Cloud, Locality: st.Locality, OK: err == nil,
		DurationMs: time.Since(start).Milliseconds()}
	if err != nil {
		e.Error = err.Error()
	}
	s.Log.Append(e)
}

// ChatRequestSpec is one structured request of a task.
type ChatRequestSpec struct {
	Task       string
	Paths      []string // files whose data is in the prompt (privacy + log)
	System     string
	User       string
	Schema     *Schema
	SchemaName string
	MaxTokens  int
	// Check validates the decoded answer beyond the schema (e.g. only
	// known ids); its error is sent back as a hint for the one retry.
	Check func(json.RawMessage) error
}

// maxPromptBytes caps what is sent per request.
const maxPromptBytes = 256 << 10

// ChatJSON runs a task through its routing chain with privacy checks,
// schema validation (one retry with an error hint per provider) and
// transparency logging.
func (s *Service) ChatJSON(ctx context.Context, rq ChatRequestSpec) (json.RawMessage, Meta, error) {
	set := s.Settings()
	if len(rq.System)+len(rq.User) > maxPromptBytes {
		rq.User = truncateUTF8(rq.User, maxPromptBytes-len(rq.System))
	}
	if !set.UseModels {
		return nil, Meta{}, &ChainError{Task: rq.Task, Steps: []string{ErrModelsOff.Error()}}
	}
	level := s.Privacy.MinLevel(rq.Paths)
	s.learnOllamaTask(ctx, set, rq.Task)
	cerr := &ChainError{Task: rq.Task}
	for _, st := range s.chain(set, rq.Task) {
		if err := ctx.Err(); err != nil {
			return nil, Meta{}, err
		}
		if err := privacyGate(level, st); err != nil {
			cerr.Steps = append(cerr.Steps, st.Provider+": "+err.Error())
			continue
		}
		if st.Provider == ProvLexical {
			cerr.Steps = append(cerr.Steps, "lexical: no chat model")
			continue
		}
		if st.Model == "" {
			cerr.Steps = append(cerr.Steps, st.Provider+": no model configured")
			continue
		}
		if err := s.budgetOK(set, st); err != nil {
			cerr.Steps = append(cerr.Steps, st.Provider+": "+err.Error())
			cerr.Failed = true
			continue
		}
		p, err := s.stepProvider(set, st)
		if err != nil {
			cerr.Steps = append(cerr.Steps, st.Provider+": "+err.Error())
			continue
		}
		out, u, err := s.chatValidated(ctx, p, st, rq)
		if err == nil {
			return out, Meta{Provider: st.Provider, Model: st.Model, Usage: u}, nil
		}
		if ctx.Err() != nil {
			return nil, Meta{}, ctx.Err()
		}
		cerr.Steps = append(cerr.Steps, st.Provider+": "+err.Error())
		cerr.Failed = true
	}
	return nil, Meta{}, cerr
}

func (s *Service) chatValidated(ctx context.Context, p Provider, st step, rq ChatRequestSpec) (json.RawMessage, Usage, error) {
	req := ChatRequest{Model: st.Model, System: rq.System, User: rq.User, Schema: rq.Schema, SchemaName: rq.SchemaName, MaxTokens: rq.MaxTokens}
	var total Usage
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		start := time.Now()
		bytes := len(req.System) + len(req.User)
		resp, err := p.Chat(ctx, req)
		total.In += resp.Usage.In
		total.Out += resp.Usage.Out
		s.addUsage(st, resp.Usage, bytes)
		if err != nil {
			s.logReq(rq.Task, st, rq.Paths, bytes, resp.Usage, start, err)
			return nil, total, err // transport retries happen in doJSON
		}
		out, verr := ValidateJSON(resp.Text, rq.Schema)
		if verr == nil && rq.Check != nil {
			verr = rq.Check(out)
		}
		if verr == nil {
			s.logReq(rq.Task, st, rq.Paths, bytes, resp.Usage, start, nil)
			return out, total, nil
		}
		s.logReq(rq.Task, st, rq.Paths, bytes, resp.Usage, start, fmt.Errorf("invalid answer: %v", verr))
		lastErr = fmt.Errorf("invalid answer: %v", verr)
		req.User = rq.User + "\n\nYour previous answer was rejected: " + verr.Error() +
			"\nAnswer again with JSON that matches the schema exactly."
	}
	return nil, total, lastErr
}

// Embed computes embeddings for texts belonging to path via the embed
// chain. It returns ErrBuiltin when the chain reaches the lexical engine
// (the caller computes lexical vectors itself) and ErrPrivacy for "off".
func (s *Service) Embed(ctx context.Context, paths []string, texts []string) ([][]float32, Meta, error) {
	set := s.Settings()
	level := s.Privacy.MinLevel(paths)
	if level == LevelOff {
		return nil, Meta{}, ErrPrivacy
	}
	if !set.UseModels {
		return nil, Meta{Provider: ProvLexical, Model: "lexical"}, ErrBuiltin
	}
	// truncate a copy: the caller's slice stays as it was (B-10)
	bytes := 0
	sent := make([]string, len(texts))
	for i, t := range texts {
		if len(t) > 32<<10 {
			t = truncateUTF8(t, 32<<10)
		}
		sent[i] = t
		bytes += len(t)
	}
	texts = sent
	s.learnOllamaTask(ctx, set, TaskEmbed)
	cerr := &ChainError{Task: TaskEmbed}
	for _, st := range s.chain(set, TaskEmbed) {
		if err := ctx.Err(); err != nil {
			return nil, Meta{}, err
		}
		if st.Provider == ProvLexical {
			return nil, Meta{Provider: ProvLexical, Model: "lexical"}, ErrBuiltin
		}
		if err := privacyGate(level, st); err != nil {
			cerr.Steps = append(cerr.Steps, st.Provider+": "+err.Error())
			continue
		}
		if st.Model == "" {
			cerr.Steps = append(cerr.Steps, st.Provider+": no embedding model")
			continue
		}
		if err := s.budgetOK(set, st); err != nil {
			cerr.Steps = append(cerr.Steps, st.Provider+": "+err.Error())
			cerr.Failed = true
			continue
		}
		p, err := s.stepProvider(set, st)
		if err != nil {
			cerr.Steps = append(cerr.Steps, st.Provider+": "+err.Error())
			continue
		}
		start := time.Now()
		vecs, u, err := p.Embed(ctx, st.Model, texts)
		if errors.Is(err, ErrUnsupported) {
			cerr.Steps = append(cerr.Steps, st.Provider+": no embeddings")
			continue
		}
		s.addUsage(st, u, bytes)
		s.logReq(TaskEmbed, st, paths, bytes, u, start, err)
		if err == nil {
			return vecs, Meta{Provider: st.Provider, Model: st.Model, Usage: u}, nil
		}
		if ctx.Err() != nil {
			return nil, Meta{}, ctx.Err()
		}
		cerr.Steps = append(cerr.Steps, st.Provider+": "+err.Error())
		cerr.Failed = true
	}
	return nil, Meta{}, cerr
}

func truncateUTF8(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if len(s) <= n {
		return s
	}
	for n > 0 && n < len(s) && (s[n]&0xC0) == 0x80 {
		n--
	}
	return s[:n]
}
