package mind

// ============================================================================
// Integration contract for internal/ai (DESIGN §19.13) — keep stable.
//
// Mind is the meaning-layer core. It never talks to model servers itself;
// everything model-related goes through the Models interface below, which
// internal/ai implements (Ollama / Apple / OpenAI-compatible / Anthropic /
// OpenAI, task routing, privacy, transparency log).
//
//   type Models interface {
//       // Embed returns one vector per text (any dims, same dims for one
//       // model) and the model id ("ollama:qwen3-embedding:0.6b"). path is
//       // the file the texts belong to (privacy + transparency log).
//       Embed(ctx, path string, texts []string) ([][]float32, string, error)
//       // ExtractJSON runs a chat model with a strict JSON schema and
//       // decodes the answer into out. task is "extract" (summary/doctype/
//       // entities of one file) or "label" (cluster name). Return
//       // ErrNoModel when no model is configured/available for the task.
//       ExtractJSON(ctx, path, task, system, user string, schema map[string]any, out any) error
//       // Allowed reports the privacy level of path: ai=false → "off"
//       // (rules only, no content, no embeddings); cloud=true → cloud
//       // providers allowed.
//       Allowed(path string) (ai bool, cloud bool)
//   }
//
// Default (no SetModels call, or SetModels(nil)): Lexical{} — hashed TF-IDF
// 512-dim embeddings (deterministic, model id "lexical:v2"), ExtractJSON →
// ErrNoModel, Allowed → (true, false).
//
//   type LoadPolicy interface{ MayRun(priority int) bool }
//
// MayRun is called before every background work item (PriorityNew for new/
// changed files, PriorityBacklog for the initial/backlog indexing,
// PriorityMaintenance for scans, clustering, decay and proposal runs). It may
// sleep/rate-limit itself (e.g. on battery ≤ 1 item / 5 s); returning false
// makes the worker retry later (≈ 5 s). Default: always true.
//
// Wiring: internal/ai registers in its init()
//
//   mind.RegisterInitHook(func(m *mind.Mind) { m.SetModels(x); m.SetLoadPolicy(p); m.SetAskConverter(f); m.SetStatusExtra(g) })
//
// The hook runs once for every Mind created (fsapi creates one per API, lazily,
// on the first /api/mind/* request). Other entry points for internal/ai:
//   m.Digest(max int) GardenDigest                    — compact graph summary for the gardener
//   m.AddProposals(ps []Proposal, createdBy string)   — validated, suppressed, ≤ 20 per call
//   m.Query(q StructuredQuery) ([]Result, error)      — structured graph query (Ask)
//   m.SetAskConverter(func(ctx, q string, vis Visible) (StructuredQuery, error)) — NL→query for /api/mind/ask (vis: a scoped client's)
//   m.SetStatusExtra(func() map[string]any)           — merged into GET /api/mind/status under "ai"
//   m.Dir() string                                     — ConfigDir/mind (ai-log.jsonl lives here too)
//   m.Roots() []string                                 — watched roots (MCP / privacy scoping)
// ============================================================================

import (
	"context"
	"errors"
	"sync"
)

// ErrNoModel is returned by Models.ExtractJSON when no model is available.
var ErrNoModel = errors.New("no model available")

// Models is the model access layer implemented by internal/ai.
type Models interface {
	Embed(ctx context.Context, path string, texts []string) ([][]float32, string, error)
	ExtractJSON(ctx context.Context, path string, task string, system, user string, schema map[string]any, out any) error
	Allowed(path string) (ai bool, cloud bool)
}

// LoadPolicy gates background work (power/idle detection lives in internal/ai).
type LoadPolicy interface {
	MayRun(priority int) bool
}

// Work priorities passed to LoadPolicy.MayRun.
const (
	PriorityMaintenance = 0
	PriorityBacklog     = 1
	PriorityNew         = 2
)

// AskConverter turns a natural-language question into a StructuredQuery.
type AskConverter func(ctx context.Context, q string, vis Visible) (StructuredQuery, error)

// alwaysPolicy is the default LoadPolicy.
type alwaysPolicy struct{}

func (alwaysPolicy) MayRun(int) bool { return true }

// LoadPolicyFunc adapts a function to LoadPolicy.
type LoadPolicyFunc func(priority int) bool

// MayRun implements LoadPolicy.
func (f LoadPolicyFunc) MayRun(p int) bool { return f(p) }

// Lexical is the built-in model-free implementation of Models.
type Lexical struct{}

// LexicalModelID identifies vectors of the built-in lexical engine. v2
// (1.3.0, E4) counts words by their key; files with v1 vectors are read
// again in the background (requeueOldLexical).
const LexicalModelID = "lexical:v2"

// lexicalOldIDs are the ids of earlier lexical vectors.
var lexicalOldIDs = map[string]bool{"lexical:v1": true}

// Embed implements Models with the hashed TF-IDF engine.
func (Lexical) Embed(_ context.Context, _ string, texts []string) ([][]float32, string, error) {
	out := make([][]float32, len(texts))
	for i, t := range texts {
		out[i] = LexicalVector(t)
	}
	return out, LexicalModelID, nil
}

// ExtractJSON implements Models: the lexical engine has no chat model.
func (Lexical) ExtractJSON(context.Context, string, string, string, string, map[string]any, any) error {
	return ErrNoModel
}

// Allowed implements Models: default privacy level "local".
func (Lexical) Allowed(string) (bool, bool) { return true, false }

var (
	initHooksMu sync.Mutex
	initHooks   []func(*Mind)
)

// RegisterInitHook registers fn to run for every Mind created by New (call
// from init()). Hooks run synchronously inside New, before Start.
func RegisterInitHook(fn func(*Mind)) {
	initHooksMu.Lock()
	initHooks = append(initHooks, fn)
	initHooksMu.Unlock()
}

func runInitHooks(m *Mind) {
	initHooksMu.Lock()
	hs := append([]func(*Mind){}, initHooks...)
	initHooksMu.Unlock()
	for _, h := range hs {
		h(m)
	}
}

// SetModels installs the model layer (nil → Lexical).
func (m *Mind) SetModels(x Models) {
	if x == nil {
		x = Lexical{}
	}
	m.cfgMu.Lock()
	m.models = x
	m.cfgMu.Unlock()
}

// SetLoadPolicy installs the load policy (nil → always run).
func (m *Mind) SetLoadPolicy(p LoadPolicy) {
	if p == nil {
		p = alwaysPolicy{}
	}
	m.cfgMu.Lock()
	m.policy = p
	m.cfgMu.Unlock()
}

// SetAskConverter installs the NL→StructuredQuery converter (nil → keyword fallback).
func (m *Mind) SetAskConverter(f AskConverter) {
	m.cfgMu.Lock()
	m.askConv = f
	m.cfgMu.Unlock()
}

// SetStatusExtra installs a provider of extra status (merged under "ai").
func (m *Mind) SetStatusExtra(f func() map[string]any) {
	m.cfgMu.Lock()
	m.statusExtra = f
	m.cfgMu.Unlock()
}

func (m *Mind) getModels() Models {
	m.cfgMu.RLock()
	defer m.cfgMu.RUnlock()
	return m.models
}

func (m *Mind) getPolicy() LoadPolicy {
	m.cfgMu.RLock()
	defer m.cfgMu.RUnlock()
	return m.policy
}
