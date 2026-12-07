package ai

import "testing"

// The real default stays Ollama's standard address; STROM_OLLAMA_URL (set by
// the test mains of other packages) only moves it when present.
func TestDefaultOllamaURL(t *testing.T) {
	t.Setenv(OllamaURLEnv, "")
	if u := DefaultSettings().Providers[ProvOllama].BaseURL; u != DefaultOllamaURL {
		t.Fatalf("default address %q, want %q", u, DefaultOllamaURL)
	}
	t.Setenv(OllamaURLEnv, "http://127.0.0.1:1")
	if u := DefaultSettings().Providers[ProvOllama].BaseURL; u != "http://127.0.0.1:1" {
		t.Fatalf("with %s set: %q", OllamaURLEnv, u)
	}
	if u := NewOllama("", nil, 0).baseURL; u != "http://127.0.0.1:1" {
		t.Fatalf("provider without an address: %q", u)
	}
}
