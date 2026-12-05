package ai

import (
	"sort"
	"strings"
)

// Saved Anthropic model names that are no longer current (1.2.0 backlog,
// P2a): settings written by an earlier Strom, or typed by the owner, may
// name a Claude model that Anthropic has retired (requests fail) or
// deprecated (requests stop working on a known date). Such a name is
// flagged in the settings view and shown as a warning in Settings ›
// Intelligence, instead of being used silently.
//
// The list is by model-name prefix (dated snapshot ids included) and
// reflects Anthropic's published model deprecations as of 2026-11.

// ModelWarning flags one saved model name.
type ModelWarning struct {
	Provider string `json:"provider"`
	Field    string `json:"field"` // providers.anthropic.chatModel | …smartModel | routing.<task>.model
	Model    string `json:"model"`
	Status   string `json:"status"` // retired | deprecated
	Suggest  string `json:"suggest"`
	Message  string `json:"message"`
}

type anthropicLifecycle struct {
	match, status, retires, suggest string
	// raw: match is a plain prefix (dated snapshot families such as
	// "claude-opus-4-2025…"); otherwise match is a model id, matched
	// exactly or followed by a "-<date>" or "@<date>" suffix
	raw bool
}

// anthropicOutdated: retired (no longer served) and deprecated (served
// until a date) Claude models.
var anthropicOutdated = []anthropicLifecycle{
	{match: "claude-opus-4-5", status: "deprecated", retires: "2027-01-22", suggest: "claude-opus-5-5"},
	{match: "claude-mythos-preview", status: "deprecated", suggest: "claude-fable-5-2"},
	{match: "claude-sonnet-4-5", status: "retired", suggest: "claude-sonnet-5-5"},
	{match: "claude-opus-4-1", status: "retired", suggest: "claude-opus-5-5"},
	{match: "claude-opus-4-0", status: "retired", suggest: "claude-opus-5-5"},
	{match: "claude-opus-4", status: "retired", suggest: "claude-opus-5-5"}, // exactly "claude-opus-4"
	{match: "claude-opus-4-2025", status: "retired", suggest: "claude-opus-5-5", raw: true},
	{match: "claude-sonnet-4-0", status: "retired", suggest: "claude-sonnet-5-5"},
	{match: "claude-sonnet-4", status: "retired", suggest: "claude-sonnet-5-5"},
	{match: "claude-sonnet-4-2025", status: "retired", suggest: "claude-sonnet-5-5", raw: true},
	{match: "claude-3-", status: "retired", suggest: "claude-sonnet-5-5", raw: true},
	{match: "claude-2", status: "retired", suggest: "claude-sonnet-5-5"},
	{match: "claude-2.", status: "retired", suggest: "claude-sonnet-5-5", raw: true},
	{match: "claude-instant", status: "retired", suggest: "claude-haiku-5-5", raw: true},
}

// dateSuffix: "-20250514" or "@20250514".
func dateSuffix(s string) bool {
	if len(s) != 9 || (s[0] != '-' && s[0] != '@') {
		return false
	}
	for _, c := range s[1:] {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// anthropicStatus returns the lifecycle entry of model (ok=false: current
// or unknown).
func anthropicStatus(model string) (anthropicLifecycle, bool) {
	m := strings.ToLower(strings.TrimSpace(model))
	if m == "" {
		return anthropicLifecycle{}, false
	}
	for _, l := range anthropicOutdated {
		hit := false
		if l.raw {
			hit = strings.HasPrefix(m, l.match)
		} else {
			hit = m == l.match || m == l.match+"-latest" || (strings.HasPrefix(m, l.match) && dateSuffix(m[len(l.match):]))
		}
		if hit {
			if strings.HasPrefix(m, "claude-3-") { // name the right successor per family
				switch {
				case strings.Contains(m, "haiku"):
					l.suggest = "claude-haiku-5-5"
				case strings.Contains(m, "opus"):
					l.suggest = "claude-opus-5-5"
				}
			}
			return l, true
		}
	}
	return anthropicLifecycle{}, false
}

// ModelWarnings lists the saved Anthropic model names in set that are
// retired or deprecated (sorted by field).
func ModelWarnings(set Settings) []ModelWarning {
	out := []ModelWarning{}
	check := func(field, model string) {
		l, ok := anthropicStatus(model)
		if !ok {
			return
		}
		w := ModelWarning{Provider: ProvAnthropic, Field: field, Model: model, Status: l.status, Suggest: l.suggest}
		if l.status == "retired" {
			w.Message = "The saved Claude model “" + model + "” has been retired by Anthropic: requests to it fail. Use " + l.suggest + " instead."
		} else {
			when := "soon"
			if l.retires != "" {
				when = "on " + l.retires
			}
			w.Message = "The saved Claude model “" + model + "” is deprecated by Anthropic and stops working " + when + ". Use " + l.suggest + " instead."
		}
		out = append(out, w)
	}
	if pc, ok := set.Providers[ProvAnthropic]; ok {
		check("providers.anthropic.chatModel", pc.ChatModel)
		check("providers.anthropic.smartModel", pc.SmartModel)
		check("providers.anthropic.embedModel", pc.EmbedModel)
	}
	for task, r := range set.Routing {
		if r.Provider == ProvAnthropic {
			check("routing."+task+".model", r.Model)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Field < out[j].Field })
	return out
}
