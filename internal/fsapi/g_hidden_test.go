package fsapi

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"strom/internal/ai"
	"strom/internal/mind"
)

// Agent answers are built without the tallies and notes that count or name
// hidden files (1.2.0 backlog): the keys are absent, not zeroed.
func TestAgentAnswersCarryNoHiddenCounts(t *testing.T) {
	f, _ := newChatFix(t)
	work := filepath.Join(f.root, "Documents", "Work")
	SetMCPPolicyFunc(func(a *API) MCPPolicy {
		return MCPPolicy{Roots: []string{filepath.Join(f.root, "Documents"), filepath.Join(f.root, "Downloads")},
			Level: func(p string) string {
				if pathWithin(p, work) {
					return PrivacyCloud
				}
				return PrivacyOff
			}}
	})
	defer SetMCPPolicyFunc(nil)
	hidden := []string{"skipped", "terms", "note", "explain", "actions", "indexed", "targets", "fallback", "conversationId", "title", "level"}

	var ps map[string]any
	if code := f.mcp("POST", "/api/mind/passages", map[string]any{"question": "examplecorp payroll secret"}, &ps); code != 200 {
		t.Fatalf("agent passages %d", code)
	}
	for _, k := range []string{"skipped", "terms"} {
		if _, ok := ps[k]; ok {
			t.Errorf("agent passages carry %q: %v", k, ps[k])
		}
	}
	// the owner still gets them
	var own map[string]any
	f.do("POST", "/api/mind/passages", map[string]any{"question": "examplecorp payroll secret"}, &own)
	if _, ok := own["skipped"]; !ok {
		t.Errorf("owner passages lost skipped: %v", own)
	}

	f.aiSettings(`{"mcp":{"agentsMayUseModel":true}}`)
	for _, q := range []string{"examplecorp payroll kickoff", "salary of the board secret", "zzqx nothing matches this"} {
		var d map[string]any
		if code := f.mcp("POST", "/api/mind/chat", map[string]any{"question": q}, &d); code != 200 {
			t.Fatalf("agent chat %q: %d", q, code)
		}
		for _, k := range hidden {
			if _, ok := d[k]; ok {
				t.Errorf("agent chat %q carries %q: %v", q, k, d[k])
			}
		}
		if src, _ := d["sources"].([]any); len(src) == 0 && d["answer"] != "I couldn't find this in the files shared with agents." {
			t.Errorf("agent chat %q without sources answers %q", q, d["answer"])
		}
	}
}

func TestAgentChatAnswerShape(t *testing.T) {
	d := mind.ChatDone{ConversationID: "c1", Title: "t", Question: "q", Answer: "Only Downloads/Private/salary.txt matches, but it is off.",
		Skipped: mind.Skipped{Off: 3}, Note: "3 files skipped", Terms: []string{"salary"}, Explain: "off", Targets: []string{"/x"}}
	out := agentChatAnswer(d)
	if out["answer"] != "I couldn't find this in the files shared with agents." {
		t.Errorf("answer %q", out["answer"])
	}
	for _, k := range []string{"skipped", "note", "terms", "explain", "targets", "conversationId", "title"} {
		if _, ok := out[k]; ok {
			t.Errorf("agent answer carries %q", k)
		}
	}
	d.Sources = []mind.Source{{Path: "/w/a.txt"}}
	d.Answer = "See [1]."
	if out := agentChatAnswer(d); out["answer"] != "See [1]." || out["citations"] == nil {
		t.Errorf("answer with sources %+v", out)
	}
}

// A saved Claude model name that Anthropic retired or deprecated is flagged
// in the settings view (1.2.0 backlog), not silently used.
func TestSettingsFlagOutdatedModels(t *testing.T) {
	f := newFixture(t)
	var got struct {
		ModelWarnings []ai.ModelWarning `json:"modelWarnings"`
	}
	if c := f.get("/api/mind/settings", nil, &got); c != 200 || got.ModelWarnings == nil || len(got.ModelWarnings) != 0 {
		t.Fatalf("defaults: %d %+v", c, got.ModelWarnings)
	}
	if _, err := f.api.aiService().UpdateSettings(json.RawMessage(`{"providers":{"anthropic":{"chatModel":"claude-sonnet-4-5-20250929"}}}`)); err != nil {
		t.Fatal(err)
	}
	f.get("/api/mind/settings", nil, &got)
	if len(got.ModelWarnings) != 1 || got.ModelWarnings[0].Field != "providers.anthropic.chatModel" || got.ModelWarnings[0].Status != "retired" {
		t.Errorf("warnings %+v", got.ModelWarnings)
	}
}
