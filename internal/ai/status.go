package ai

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"
)

// ProviderHealth is one provider's state in /api/mind/status and
// /api/mind/models.
type ProviderHealth struct {
	Provider   string      `json:"provider"`
	Enabled    bool        `json:"enabled"`
	Cloud      bool        `json:"cloud"`      // data leaves this Mac (locality network or cloud)
	Locality   string      `json:"locality"`   // this-mac | network | cloud
	Configured bool        `json:"configured"` // has what it needs (key / base URL / bridge)
	Running    *bool       `json:"running"`    // null = not checked (cloud providers are not polled)
	Models     []ModelInfo `json:"models"`
	Error      string      `json:"error,omitempty"`
}

// RecommendedModel is one model of the tier.
type RecommendedModel struct {
	Role        string `json:"role"` // fast | smart | embed
	Model       string `json:"model"`
	Installed   bool   `json:"installed"`
	ApproxBytes int64  `json:"approxBytes,omitempty"`
}

// Overview is the provider part of /api/mind/status and /api/mind/models.
type Overview struct {
	Tier        TierInfo           `json:"tier"`
	Providers   []ProviderHealth   `json:"providers"`
	Recommended []RecommendedModel `json:"recommended"`
	Installed   []string           `json:"installed"` // Ollama models
	Missing     []string           `json:"missing"`   // recommended but not installed
	Ollama      OllamaStatus       `json:"ollama"`    // state: running | starting | installed | missing | off
	UseModels   bool               `json:"useModels"` // master switch (false = built-in engine only)
	Routing     map[string][]step  `json:"routing"`   // resolved chains per task
	Power       PowerState         `json:"power"`
	CloudUsage  int64              `json:"cloudTokensThisMonth"`
	CloudBudget int64              `json:"cloudTokenBudget"`
	Pulls       []PullView         `json:"pulls"`
	Garden      GardenSummary      `json:"garden"`
}

type healthCache struct {
	mu  sync.Mutex
	at  time.Time
	key string
	val ProviderHealth
}

func (s *Service) ollamaHealthCached(ctx context.Context, set Settings, fresh bool) ProviderHealth {
	hc := &s.health
	pc := set.Providers[ProvOllama]
	hc.mu.Lock()
	defer hc.mu.Unlock()
	if !fresh && hc.key == pc.BaseURL && time.Since(hc.at) < 5*time.Second {
		return hc.val
	}
	h := ProviderHealth{Provider: ProvOllama, Enabled: pc.Enabled, Cloud: isCloudCfg(set, ProvOllama), Locality: localityCfg(set, ProvOllama), Configured: true, Models: []ModelInfo{}}
	if pc.Enabled && set.UseModels { // models off: not even a health check
		cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		models, err := NewOllama(pc.BaseURL, s.client, 2*time.Second).Models(cctx)
		cancel()
		running := err == nil
		h.Running = &running
		if err != nil {
			h.Error = "Ollama is not running at " + pc.BaseURL
		} else {
			h.Models = models
			s.noteRemote(models)
		}
	}
	hc.key, hc.at, hc.val = pc.BaseURL, time.Now(), h
	return h
}

// InvalidateHealth drops cached health (after a pull or settings change).
func (s *Service) InvalidateHealth() {
	s.health.mu.Lock()
	s.health.at = time.Time{}
	s.health.mu.Unlock()
}

// Overview reports provider health, tier, recommended/missing models.
// listCloud additionally lists the models of the named cloud/compatible
// providers (network calls; only on explicit request).
func (s *Service) Overview(ctx context.Context, listCloud []string, fresh bool) Overview {
	set := s.Settings()
	o := Overview{Tier: s.Tier(), Routing: map[string][]step{}, Power: s.power.State(),
		CloudUsage: s.CloudUsage(), CloudBudget: set.CloudTokenBudget, Installed: []string{}, Missing: []string{},
		Pulls: s.Pulls.List(), Garden: s.Garden.Summary()}
	oh := s.ollamaHealthCached(ctx, set, fresh)
	for _, t := range AllTasks { // after the listing: it tells which models are remote
		o.Routing[t] = s.chain(set, t)
	}
	installed := map[string]bool{}
	for _, m := range oh.Models {
		o.Installed = append(o.Installed, m.Name)
		installed[m.Name] = true
		if strings.HasSuffix(m.Name, ":latest") {
			installed[strings.TrimSuffix(m.Name, ":latest")] = true
		}
	}
	sort.Strings(o.Installed)
	running := oh.Running != nil && *oh.Running
	if !running && oh.Enabled && set.UseModels {
		s.ollama.ensureOnce("mind") // first status = Mind starts (§19.14 1.0.1)
	}
	o.UseModels = set.UseModels
	o.Ollama = s.ollama.Status(set, running)
	seen := map[string]bool{}
	for _, r := range []struct{ role, model string }{{"fast", o.Tier.Models.Fast}, {"smart", o.Tier.Models.Smart}, {"embed", o.Tier.Models.Embed}} {
		rm := RecommendedModel{Role: r.role, Model: r.model, Installed: installed[r.model], ApproxBytes: ApproxModelBytes[r.model]}
		o.Recommended = append(o.Recommended, rm)
		if !rm.Installed && !seen[r.model] && r.model != "" {
			o.Missing = append(o.Missing, r.model)
		}
		seen[r.model] = true
	}
	for _, p := range AllProviders {
		pc := set.Providers[p]
		if !set.UseModels && p != ProvLexical {
			o.Providers = append(o.Providers, ProviderHealth{Provider: p, Enabled: pc.Enabled, Cloud: isCloudCfg(set, p), Locality: localityCfg(set, p), Models: []ModelInfo{}, Error: ErrModelsOff.Error()})
			continue
		}
		if p == ProvOllama {
			o.Providers = append(o.Providers, oh)
			continue
		}
		h := ProviderHealth{Provider: p, Enabled: pc.Enabled, Cloud: isCloudCfg(set, p), Locality: localityCfg(set, p), Models: []ModelInfo{}}
		switch p {
		case ProvLexical:
			h.Configured = true
			t := true
			h.Running = &t
			h.Models = []ModelInfo{{Name: "lexical", Family: "built-in"}}
		case ProvApple:
			ok, models, _ := s.Apple.Status()
			h.Configured = ok
			h.Running = &ok
			for _, m := range models {
				h.Models = append(h.Models, ModelInfo{Name: m, Family: "apple"})
			}
			if !ok {
				h.Error = "The on-device model is not available (needs the Strom app on macOS 26+ with Apple Silicon)"
			}
		default:
			h.Configured = pc.BaseURL != "" && (p == ProvOpenAICompat || s.hasKey(p))
			if !h.Configured {
				h.Error = "Add an API key in Settings › Intelligence"
			}
			if pc.Enabled && h.Configured && contains(listCloud, p) {
				if prov, err := s.provider(set, p); err == nil {
					cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
					models, err := prov.Models(cctx)
					cancel()
					ok := err == nil
					h.Running = &ok
					if err != nil {
						h.Error = err.Error()
					} else {
						h.Models = models
					}
				}
			}
		}
		o.Providers = append(o.Providers, h)
	}
	return o
}
