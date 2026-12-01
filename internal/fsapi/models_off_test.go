package fsapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"strom/internal/ai"
)

// A normal build has no language models and no agents: every route of such a
// feature answers 404, agents are refused, and the rest of Strom works.
func TestNormalBuildHasNoModelsAndNoAgents(t *testing.T) {
	f := bxNew(t)
	f.write("Documents/a.txt", "a")
	ai.ModelsAllowed = func() bool { return false }
	t.Cleanup(func() {
		// the tree request below starts Strom Mind's workers, which read this switch: stop them before it
		// is put back, or the race detector (rightly) reports the test for writing while they read
		if m := f.api.Mind(); m != nil {
			m.Close()
		}
		ai.ModelsAllowed = func() bool { return true }
	})

	for _, p := range []string{"/api/mind/chat", "/api/mind/chats", "/api/mind/chat/suggestions", "/api/mind/models", "/api/mind/log",
		"/api/mind/apple", "/api/mind/apple/next", "/api/mind/ollama/start", "/api/mind/pull", "/api/mind/pull/x", "/api/mind/garden",
		"/api/mind/pack", "/api/mind/packs", "/api/mcp/scope", "/api/mcp/claude-desktop"} {
		for _, m := range []string{"GET", "POST"} {
			if code := f.do(m, p, map[string]any{}, nil); code != 404 {
				t.Errorf("%s %s: %d, want 404", m, p, code)
			}
		}
	}
	for _, p := range []string{"/api/mind/chatter", "/api/mind/packing", "/api/mind/status", "/api/tree/data", "/api/list?path=" + f.root} {
		if ModelRoute(p) && p != "/api/list?path="+f.root {
			t.Errorf("%s counted as a model route", p)
		}
	}
	var sys map[string]any
	if code := f.do("GET", "/api/system", nil, &sys); code != 200 || sys["models"] != false {
		t.Fatalf("system: %d %v", code, sys["models"])
	}
	if code := f.do("GET", "/api/tree/data", nil, nil); code != 200 {
		t.Fatalf("the tree is part of every build: %d", code)
	}

	// an agent's request is refused before anything else
	req := httptest.NewRequest("GET", "/api/list?path="+f.root, nil)
	req.Header.Set(MCPClientHeader, MCPClientValue)
	w := httptest.NewRecorder()
	f.api.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("agent: %d", w.Code)
	}
}

func TestNoProviderButTheLexicalOneWithoutModels(t *testing.T) {
	ai.ModelsAllowed = func() bool { return false }
	t.Cleanup(func() { ai.ModelsAllowed = func() bool { return true } })
	s := ai.New(ai.Options{Dir: t.TempDir(), Keys: ai.NewFileKeys(t.TempDir() + "/k.json")})
	defer s.Close()
	for _, p := range []string{ai.ProvOllama, ai.ProvApple, ai.ProvOpenAI, ai.ProvAnthropic, ai.ProvOpenAICompat} {
		if err := s.CheckProvider(p); err != ai.ErrNotInBuild {
			t.Errorf("%s: %v", p, err)
		}
	}
}
