package mcp

import (
	"strings"
	"testing"
)

func TestP1ProcessRules(t *testing.T) {
	s := newSession(t, nil)
	s.init(LatestVersion)
	// a second initialize is refused
	r := s.call("initialize", map[string]any{"protocolVersion": "2024-11-05", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "x"}})
	if r.Error == nil || r.Error.Code != codeInvalidRequest {
		t.Fatalf("second initialize: %+v", r)
	}
	if got := cleanClientName("  evil\nname\x00" + strings.Repeat("z", 80)); strings.ContainsAny(got, "\n\x00") || len(got) > 40 {
		t.Errorf("client name %q", got)
	}
	if cleanClientName("") != "mcp" {
		t.Error("default client name")
	}
}

func TestP1DuplicateRequestID(t *testing.T) {
	s := newSession(t, map[string]any{"GET /api/mind/clusters": map[string]any{"clusters": []any{}}})
	s.init(LatestVersion)
	s.mind.block = make(chan struct{})
	s.sendRaw(`{"jsonrpc":"2.0","id":70,"method":"tools/call","params":{"name":"strom_clusters","arguments":{}}}`)
	s.sendRaw(`{"jsonrpc":"2.0","id":70,"method":"tools/call","params":{"name":"strom_clusters","arguments":{}}}`)
	r := s.read()
	if r.Error == nil || r.Error.Code != codeInvalidRequest {
		t.Fatalf("duplicate id: %+v", r)
	}
	close(s.mind.block)
	if r := s.read(); string(r.ID) != "70" || r.Error != nil {
		t.Fatalf("first request: %+v", r)
	}
}
