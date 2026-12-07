package ai

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"strom/internal/store"
)

// Tasks routed to models (§19.8).
const (
	TaskEmbed   = "embed"
	TaskExtract = "extract"
	TaskLabel   = "label"
	TaskAsk     = "ask"
	TaskGarden  = "garden"
	// TaskChat answers questions about file contents (§20.3).
	TaskChat = "chat"
)

// AllTasks in display order.
var AllTasks = []string{TaskEmbed, TaskExtract, TaskLabel, TaskAsk, TaskGarden, TaskChat}

// ProviderConfig configures one provider. Model fields are used for
// providers other than ollama (whose models come from the tier / models
// override); empty = provider default.
type ProviderConfig struct {
	Enabled    bool   `json:"enabled"`
	BaseURL    string `json:"baseURL,omitempty"`
	ChatModel  string `json:"chatModel,omitempty"`
	SmartModel string `json:"smartModel,omitempty"`
	EmbedModel string `json:"embedModel,omitempty"`
	// HasKey is output only (GET); keys are never returned.
	HasKey bool `json:"hasKey"`
}

// Route maps a task to a provider (+ model, "" = default for the role)
// and a fallback chain of providers (their default models).
type Route struct {
	Provider string   `json:"provider"`
	Model    string   `json:"model"`
	Fallback []string `json:"fallback"`
}

// LoadPolicySettings (§19.3, §19.8).
type LoadPolicySettings struct {
	Mode             string `json:"mode"` // power-idle | always | paused
	BatteryThreshold int    `json:"batteryThreshold"`
	IdleSeconds      int    `json:"idleSeconds"`
}

// MCPSettings (§19.7).
type MCPSettings struct {
	AllowLocalOnlyForMCP bool `json:"allowLocalOnlyForMCP"`
	// AgentsMayUseModel lets MCP clients use Strom's own chat answer
	// (strom_chat, POST /api/mind/chat); default off (§20.4).
	AgentsMayUseModel bool `json:"agentsMayUseModel"`
}

// ChatSettings (§20).
type ChatSettings struct {
	KeepHistory bool `json:"keepHistory"` // store conversations in mind/chats
	K           int  `json:"k"`           // passages per answer (1…20)
}

// GardenerSettings (§19.9).
type GardenerSettings struct {
	Schedule     string `json:"schedule"` // weekly | daily | manual
	MaxProposals int    `json:"maxProposals"`
}

// ModelOverrides replace the tier's default model names ("" = tier default).
type ModelOverrides struct {
	Fast  string `json:"fast"`
	Smart string `json:"smart"`
	Embed string `json:"embed"`
}

// Settings is the whole AI configuration (ConfigDir/mind/ai-settings.json).
type Settings struct {
	Providers        map[string]ProviderConfig `json:"providers"`
	Tier             string                    `json:"tier"` // auto | 8gb | 16gb | 32gb | intel
	Models           ModelOverrides            `json:"models"`
	Routing          map[string]Route          `json:"routing"`
	LoadPolicy       LoadPolicySettings        `json:"loadPolicy"`
	MaxWorkers       int                       `json:"maxWorkers"`
	CloudTokenBudget int64                     `json:"cloudTokenBudget"` // per calendar month; 0 = unlimited
	MCP              MCPSettings               `json:"mcp"`
	Gardener         GardenerSettings          `json:"gardener"`
	Chat             ChatSettings              `json:"chat"`
	// UseModels is the master switch: false → no model request of any
	// kind (every task uses the built-in lexical engine / rules) and no
	// Ollama start.
	UseModels bool `json:"useModels"`
	// AutoStartOllama: start an installed Ollama when Mind needs it
	// (loopback address only).
	AutoStartOllama bool `json:"autoStartOllama"`
	// StopOllamaOnQuit: stop an Ollama that this Strom started when Strom
	// quits (never one started elsewhere).
	StopOllamaOnQuit bool `json:"stopOllamaOnQuit"`
}

// DefaultSettings returns the defaults.
func DefaultSettings() Settings {
	fb := []string{ProvApple, ProvLexical}
	return Settings{
		Providers: map[string]ProviderConfig{
			ProvOllama:       {Enabled: true, BaseURL: defaultOllamaURL()},
			ProvApple:        {Enabled: true},
			ProvOpenAICompat: {Enabled: false, BaseURL: DefaultOpenAICompatURL},
			ProvAnthropic:    {Enabled: false, BaseURL: DefaultAnthropicURL, ChatModel: "claude-haiku-5-5", SmartModel: "claude-sonnet-5-5"},
			ProvOpenAI:       {Enabled: false, BaseURL: DefaultOpenAIURL, ChatModel: "gpt-5-mini", SmartModel: "gpt-5", EmbedModel: "text-embedding-3-small"},
			ProvLexical:      {Enabled: true},
		},
		Tier: "auto",
		Routing: map[string]Route{
			TaskEmbed:   {Provider: ProvOllama, Fallback: append([]string(nil), fb...)},
			TaskExtract: {Provider: ProvOllama, Fallback: append([]string(nil), fb...)},
			TaskLabel:   {Provider: ProvOllama, Fallback: append([]string(nil), fb...)},
			TaskAsk:     {Provider: ProvOllama, Fallback: append([]string(nil), fb...)},
			TaskGarden:  {Provider: ProvOllama, Fallback: append([]string(nil), fb...)},
			TaskChat:    {Provider: ProvOllama, Fallback: append([]string(nil), fb...)},
		},
		LoadPolicy:       LoadPolicySettings{Mode: "power-idle", BatteryThreshold: 20, IdleSeconds: 60},
		MaxWorkers:       1,
		CloudTokenBudget: 1_000_000,
		Gardener:         GardenerSettings{Schedule: "weekly", MaxProposals: 20},
		Chat:             ChatSettings{KeepHistory: true, K: 8},
		UseModels:        true,
		AutoStartOllama:  true,
	}
}

// Validate checks and normalizes s (fills missing providers/routes with
// defaults).
func (s *Settings) Validate() error {
	def := DefaultSettings()
	if s.Providers == nil {
		s.Providers = map[string]ProviderConfig{}
	}
	for k := range s.Providers {
		if !contains(AllProviders, k) {
			return fmt.Errorf("unknown provider %q", k)
		}
	}
	for _, p := range AllProviders {
		pc, ok := s.Providers[p]
		if !ok {
			pc = def.Providers[p]
		}
		pc.HasKey = false
		pc.BaseURL = strings.TrimSpace(pc.BaseURL)
		if pc.BaseURL == "" {
			pc.BaseURL = def.Providers[p].BaseURL
		}
		if pc.BaseURL != "" {
			u, err := url.Parse(pc.BaseURL)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return fmt.Errorf("providers.%s.baseURL must be an http(s) URL", p)
			}
		}
		for _, m := range []string{pc.ChatModel, pc.SmartModel, pc.EmbedModel} {
			if err := validModelName(m); err != nil {
				return fmt.Errorf("providers.%s: %v", p, err)
			}
		}
		if p == ProvLexical {
			pc.Enabled = true // always available
		}
		s.Providers[p] = pc
	}
	if s.Tier == "" {
		s.Tier = "auto"
	}
	if s.Tier != "auto" {
		if _, ok := DefaultTierModels[s.Tier]; !ok {
			return fmt.Errorf("tier must be auto, 8gb, 16gb, 32gb or intel")
		}
	}
	for _, m := range []string{s.Models.Fast, s.Models.Smart, s.Models.Embed} {
		if err := validModelName(m); err != nil {
			return fmt.Errorf("models: %v", err)
		}
	}
	if s.Routing == nil {
		s.Routing = map[string]Route{}
	}
	for k := range s.Routing {
		if !contains(AllTasks, k) {
			return fmt.Errorf("unknown task %q in routing", k)
		}
	}
	for _, t := range AllTasks {
		r, ok := s.Routing[t]
		if !ok {
			r = def.Routing[t]
		}
		if r.Provider == "" {
			r.Provider = def.Routing[t].Provider
		}
		if !contains(AllProviders, r.Provider) {
			return fmt.Errorf("routing.%s.provider: unknown provider %q", t, r.Provider)
		}
		if err := validModelName(r.Model); err != nil {
			return fmt.Errorf("routing.%s: %v", t, err)
		}
		if len(r.Fallback) > len(AllProviders) {
			return fmt.Errorf("routing.%s.fallback is too long", t)
		}
		seen := map[string]bool{r.Provider: true}
		fb := []string{}
		for _, f := range r.Fallback {
			if !contains(AllProviders, f) {
				return fmt.Errorf("routing.%s.fallback: unknown provider %q", t, f)
			}
			if !seen[f] {
				seen[f] = true
				fb = append(fb, f)
			}
		}
		r.Fallback = fb
		s.Routing[t] = r
	}
	switch s.LoadPolicy.Mode {
	case "":
		s.LoadPolicy.Mode = def.LoadPolicy.Mode
	case "power-idle", "always", "paused":
	default:
		return fmt.Errorf("loadPolicy.mode must be power-idle, always or paused")
	}
	if s.LoadPolicy.BatteryThreshold < 0 || s.LoadPolicy.BatteryThreshold > 100 {
		return fmt.Errorf("loadPolicy.batteryThreshold must be 0…100")
	}
	if s.LoadPolicy.IdleSeconds < 0 || s.LoadPolicy.IdleSeconds > 3600 {
		return fmt.Errorf("loadPolicy.idleSeconds must be 0…3600")
	}
	if s.MaxWorkers == 0 {
		s.MaxWorkers = def.MaxWorkers
	}
	if s.MaxWorkers < 1 || s.MaxWorkers > 8 {
		return fmt.Errorf("maxWorkers must be 1…8")
	}
	if s.CloudTokenBudget < 0 {
		return fmt.Errorf("cloudTokenBudget must be ≥ 0")
	}
	switch s.Gardener.Schedule {
	case "":
		s.Gardener.Schedule = def.Gardener.Schedule
	case "weekly", "daily", "manual":
	default:
		return fmt.Errorf("gardener.schedule must be weekly, daily or manual")
	}
	if s.Gardener.MaxProposals == 0 {
		s.Gardener.MaxProposals = def.Gardener.MaxProposals
	}
	if s.Gardener.MaxProposals < 1 || s.Gardener.MaxProposals > 20 {
		return fmt.Errorf("gardener.maxProposals must be 1…20")
	}
	if s.Chat.K == 0 {
		s.Chat.K = def.Chat.K
	}
	if s.Chat.K < 1 || s.Chat.K > 20 {
		return fmt.Errorf("chat.k must be 1…20")
	}
	return nil
}

func validModelName(m string) error {
	if len(m) > 200 {
		return fmt.Errorf("model name is too long")
	}
	for _, r := range m {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("model name contains control characters")
		}
	}
	return nil
}

// clone deep-copies s.
func (s Settings) clone() Settings {
	b, _ := json.Marshal(s)
	var c Settings
	json.Unmarshal(b, &c)
	return c
}

// MergeSettings applies a partial JSON patch to cur: objects merge
// recursively, arrays and scalars replace, null resets the value at that
// path to its default.
func MergeSettings(cur Settings, patch json.RawMessage) (Settings, error) {
	var p any
	if err := json.Unmarshal(patch, &p); err != nil {
		return cur, fmt.Errorf("invalid settings: %v", err)
	}
	pm, ok := p.(map[string]any)
	if !ok {
		return cur, fmt.Errorf("settings must be an object")
	}
	toMap := func(s Settings) map[string]any {
		b, _ := json.Marshal(s)
		var m map[string]any
		json.Unmarshal(b, &m)
		return m
	}
	merged := mergeValue(toMap(cur), pm, toMap(DefaultSettings()))
	b, _ := json.Marshal(merged)
	var out Settings
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		return cur, fmt.Errorf("invalid settings: %v", err)
	}
	if err := out.Validate(); err != nil {
		return cur, err
	}
	return out, nil
}

func mergeValue(cur, patch, def any) any {
	pm, pok := patch.(map[string]any)
	cm, cok := cur.(map[string]any)
	if !pok || !cok {
		return patch
	}
	dm, _ := def.(map[string]any)
	out := map[string]any{}
	for k, v := range cm {
		out[k] = v
	}
	for k, v := range pm {
		if v == nil {
			if dv, ok := dm[k]; ok {
				out[k] = dv
			} else {
				delete(out, k)
			}
			continue
		}
		var dv any
		if dm != nil {
			dv = dm[k]
		}
		if c, ok := out[k]; ok {
			out[k] = mergeValue(c, v, dv)
		} else {
			out[k] = mergeValue(dv, v, dv)
		}
	}
	return out
}

// loadSettings reads path (missing/corrupt → defaults). The file is merged
// onto the defaults, so a partial file (hand-written, tests) works.
//
// AD-3: a damaged file is moved aside and its previous copy
// (ai-settings.json.bak) is used; a file from a newer Strom is used
// read-only.
func loadSettings(path string) Settings {
	s := DefaultSettings()
	_, _ = store.Load(path, aiSettingsSpec, func(body []byte) error {
		m, err := MergeSettings(DefaultSettings(), body)
		if err == nil {
			s = m
		}
		return err
	})
	return s
}

// Versioned stores of this package (AD-3). Version 1 is the first
// versioned format; older files have no version field and load unchanged.
var (
	aiSettingsSpec = store.Spec{Name: "Model settings", Version: 1, Indent: true}
	gardenSpec     = store.Spec{Name: "Gardener state", Version: 1}
	usageSpec      = store.Spec{Name: "Cloud usage", Version: 1}
)

// writeFileAtomic writes data durably (store.WriteAtomic, mode 0600).
func writeFileAtomic(path string, data []byte) error {
	return store.WriteAtomic(path, data, 0o600)
}
