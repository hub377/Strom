package mcp

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
)

func TestPassagesAndChatTools(t *testing.T) {
	src := map[string]any{"n": 1.0, "path": "/a/Contract.pdf", "name": "Contract.pdf", "loc": "page:4", "locLabel": "p. 4",
		"snippet": "go-live on 1 March", "text": "full text not for agents", "score": 0.03, "entry": map[string]any{"x": 1}}
	answers := map[string]any{
		"POST /api/mind/passages": map[string]any{"question": "q", "passages": []any{src}, "skipped": map[string]any{"local": 0.0, "off": 2.0}},
		"POST /api/mind/chat":     &APIError{Status: 403, Msg: "Agents may not use Strom's model — turn on …"},
	}
	s := newSession(t, answers)
	s.init(LatestVersion)
	p := s.okTool("strom_passages", map[string]any{"question": "When is the go-live?", "k": 5, "path": "~/Documents"})
	ps := p["passages"].([]any)
	if len(ps) != 1 || ps[0].(map[string]any)["locLabel"] != "p. 4" || ps[0].(map[string]any)["text"] != nil || ps[0].(map[string]any)["entry"] != nil {
		t.Fatalf("passages = %v", p)
	}
	// the skipped tallies count files the agent may not see: never relayed (P1)
	if p["note"] != nil || strings.Contains(fmt.Sprint(p), "skipped") {
		t.Errorf("note = %v", p["note"])
	}
	body := s.mind.lastCall("/api/mind/passages").Body.(map[string]any)
	if fmt.Sprint(body["k"]) != "5" || body["scope"].(map[string]any)["kind"] != "folder" || body["scope"].(map[string]any)["value"] != "~/Documents" {
		t.Errorf("passages body = %v", body)
	}
	if msg := s.errTool("strom_chat", map[string]any{"question": "x"}); !strings.Contains(msg, "Agents may use Strom's model") {
		t.Errorf("chat without permission: %q", msg)
	}
	s.mind.answers["POST /api/mind/chat"] = func(_ url.Values, body any) any {
		if body.(map[string]any)["stream"] != false {
			t.Error("strom_chat must not stream")
		}
		return map[string]any{"answer": "March [1].", "sources": []any{src}, "citations": []any{1.0}, "model": "gemma4:12b",
			"provider": "ollama", "extractive": false, "note": "", "conversationId": "c-1"}
	}
	c := s.okTool("strom_chat", map[string]any{"question": "When?"})
	if c["answer"] != "March [1]." || len(c["sources"].([]any)) != 1 || c["provider"] != "ollama" || c["conversationId"] != nil {
		t.Errorf("chat = %v", c)
	}
	// missing route (older Strom) → clear message
	delete(s.mind.answers, "POST /api/mind/passages")
	if msg := s.errTool("strom_passages", map[string]any{"question": "x"}); !strings.Contains(msg, "Strom Mind") {
		t.Errorf("missing route: %q", msg)
	}
}
