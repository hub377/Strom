package mcp

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Process limits of the MCP server (1.2.0 backlog: tests for the limits).

func (f *fakeMind) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// At most maxInflight requests run at once; the rest wait for a slot and
// are all answered once the slow ones finish. ping is never held back.
func TestInflightBound(t *testing.T) {
	answers := map[string]any{"GET /api/mind/clusters": map[string]any{"clusters": []any{}}}
	s := newSession(t, answers)
	s.init(LatestVersion)
	s.mind.block = make(chan struct{})
	n := maxInflight + 4
	for i := 0; i < n; i++ {
		s.sendRaw(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"strom_clusters","arguments":{}}}`, 100+i))
	}
	waitUntil(t, "the first requests to run", func() bool { return s.mind.callCount() == maxInflight })
	time.Sleep(150 * time.Millisecond)
	if c := s.mind.callCount(); c != maxInflight {
		t.Fatalf("%d requests running, want at most %d", c, maxInflight)
	}
	if r := s.call("ping", nil); r.Error != nil {
		t.Fatalf("ping held back: %+v", r.Error)
	}
	close(s.mind.block)
	seen := map[string]bool{}
	for i := 0; i < n; i++ {
		r := s.read()
		if r.Error != nil {
			t.Fatalf("request %s failed: %+v", r.ID, r.Error)
		}
		seen[string(r.ID)] = true
	}
	if len(seen) != n || s.mind.callCount() != n {
		t.Fatalf("answered %d distinct, %d ran; want %d", len(seen), s.mind.callCount(), n)
	}
}

// A request cancelled while it waits for a slot never runs and is not
// answered; its slot-free neighbours are.
func TestQueuedRequestCancelledNeverRuns(t *testing.T) {
	answers := map[string]any{"GET /api/mind/clusters": map[string]any{"clusters": []any{}}}
	s := newSession(t, answers)
	s.init(LatestVersion)
	s.mind.block = make(chan struct{})
	for i := 0; i < maxInflight; i++ {
		s.sendRaw(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"strom_clusters","arguments":{}}}`, 200+i))
	}
	waitUntil(t, "all slots to fill", func() bool { return s.mind.callCount() == maxInflight })
	s.sendRaw(`{"jsonrpc":"2.0","id":"queued","method":"tools/call","params":{"name":"strom_clusters","arguments":{}}}`)
	time.Sleep(50 * time.Millisecond)
	s.notify("notifications/cancelled", map[string]any{"requestId": "queued", "reason": "test"})
	time.Sleep(50 * time.Millisecond)
	close(s.mind.block)
	for i := 0; i < maxInflight; i++ {
		if r := s.read(); string(r.ID) == `"queued"` {
			t.Fatal("the cancelled request was answered")
		}
	}
	if r := s.call("ping", nil); r.Error != nil {
		t.Fatal(r.Error)
	}
	if c := s.mind.callCount(); c != maxInflight {
		t.Fatalf("%d calls ran, want %d (the cancelled one must not run)", c, maxInflight)
	}
}

// A second request with the id of one still running is refused; the first
// is answered normally.
func TestDuplicateInflightIDRefused(t *testing.T) {
	answers := map[string]any{"GET /api/mind/clusters": map[string]any{"clusters": []any{}}}
	s := newSession(t, answers)
	s.init(LatestVersion)
	s.mind.block = make(chan struct{})
	line := `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"strom_clusters","arguments":{}}}`
	s.sendRaw(line)
	waitUntil(t, "the first request to run", func() bool { return s.mind.callCount() == 1 })
	s.sendRaw(line)
	r := s.read()
	if r.Error == nil || !strings.Contains(r.Error.Message, "already in use") {
		t.Fatalf("duplicate id answered %+v", r)
	}
	close(s.mind.block)
	if r := s.read(); string(r.ID) != "7" || r.Error != nil {
		t.Fatalf("first request: %s %+v", r.ID, r.Error)
	}
}

// Responses from Strom are read up to 64 MB: a larger body is cut off and
// fails to decode instead of being buffered without end.
func TestBackendResponseCap(t *testing.T) {
	const capBytes = 64 << 20
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"big":"`)
		chunk := strings.Repeat("x", 1<<20)
		for i := 0; i < capBytes>>20+1; i++ {
			if _, err := io.WriteString(w, chunk); err != nil {
				return
			}
		}
		io.WriteString(w, `"}`)
	}))
	defer ts.Close()
	b := &httpBackend{BaseURL: ts.URL, Token: "t", Client: ts.Client()}
	var out map[string]any
	err := b.Do(context.Background(), "GET", "/api/x", nil, nil, &out)
	if err == nil {
		t.Fatal("a response over the cap must fail")
	}
}

// Over-long input lines are refused without stopping the server.
func TestOverlongLineKeepsServing(t *testing.T) {
	s := newSession(t, nil)
	s.init(LatestVersion)
	s.sendRaw(strings.Repeat("y", maxLine+1))
	r := s.read()
	if r.Error == nil {
		t.Fatalf("over-long line answered %+v", r)
	}
	if r := s.call("ping", nil); r.Error != nil {
		t.Fatalf("server stopped after an over-long line: %+v", r.Error)
	}
}
