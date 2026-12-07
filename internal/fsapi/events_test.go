package fsapi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// bxSSE connects to /api/events of srv and returns a channel of decoded
// events plus the raw comment lines.
type bxSSE struct {
	events   chan map[string]any
	comments chan string
	cancel   func()
}

func bxConnect(t *testing.T, rawURL string, hdr map[string]string) *bxSSE {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", rawURL, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		cancel()
		t.Fatalf("events: %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	s := &bxSSE{events: make(chan map[string]any, 16), comments: make(chan string, 16), cancel: func() { cancel(); resp.Body.Close() }}
	connected := make(chan struct{})
	go func() {
		sc := bufio.NewScanner(resp.Body)
		first := true
		for sc.Scan() {
			line := sc.Text()
			switch {
			case strings.HasPrefix(line, "data: "):
				var ev map[string]any
				if json.Unmarshal([]byte(line[6:]), &ev) == nil {
					s.events <- ev
				}
			case strings.HasPrefix(line, ":"):
				if first {
					first = false
					close(connected)
				}
				select {
				case s.comments <- line:
				default:
				}
			}
		}
	}()
	select {
	case <-connected:
	case <-time.After(3 * time.Second):
		t.Fatal("no connect comment")
	}
	t.Cleanup(s.cancel)
	return s
}

func (s *bxSSE) next(t *testing.T) map[string]any {
	t.Helper()
	select {
	case ev := <-s.events:
		return ev
	case <-time.After(3 * time.Second):
		t.Fatal("no event")
		return nil
	}
}

func bxPost(t *testing.T, url string, hdr map[string]string, body any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", url, bytes.NewReader(b))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func TestEventsChangedAndRemote(t *testing.T) {
	f := bxNew(t)
	srv := httptest.NewServer(f.api)
	t.Cleanup(srv.Close) // runs after the stream cleanups (LIFO)
	s1 := bxConnect(t, srv.URL+"/api/events", nil)
	s2 := bxConnect(t, srv.URL+"/api/events", nil)
	if n := f.api.eventHub().Clients(); n != 2 {
		t.Fatalf("clients %d", n)
	}

	// a mutation through the API broadcasts "changed"
	a := f.write("a.txt", "A")
	code, _ := bxPost(t, srv.URL+"/api/batchrename", nil, map[string]any{"items": []map[string]string{{"path": a, "newName": "b.txt"}}})
	if code != 200 {
		t.Fatalf("rename %d", code)
	}
	for _, s := range []*bxSSE{s1, s2} {
		ev := s.next(t)
		if ev["type"] != "changed" || ev["dir"] != f.root {
			t.Fatalf("changed event %v", ev)
		}
	}
	// NotifyChanged from any module
	f.api.NotifyChanged("/x", "/x", "/y")
	if ev := s1.next(t); ev["dir"] != "/x" {
		t.Fatalf("%v", ev)
	}
	if ev := s1.next(t); ev["dir"] != "/y" {
		t.Fatalf("dedupe: %v", ev)
	}
	s2.next(t)
	s2.next(t)

	// remote open (folder) / open (file → reveal) / reveal
	code, out := bxPost(t, srv.URL+"/api/remote", nil, map[string]string{"cmd": "open", "path": f.root})
	if code != 200 || out["clients"].(float64) != 2 || out["event"] != "open" {
		t.Fatalf("remote %d %v", code, out)
	}
	if ev := s1.next(t); ev["type"] != "open" || ev["path"] != f.root || ev["newTab"] != true {
		t.Fatalf("open event %v", ev)
	}
	bxPost(t, srv.URL+"/api/remote", nil, map[string]string{"cmd": "open", "path": filepath.Join(f.root, "b.txt")})
	if ev := s1.next(t); ev["type"] != "reveal" || ev["path"] != filepath.Join(f.root, "b.txt") {
		t.Fatalf("open file → reveal %v", ev)
	}
	bxPost(t, srv.URL+"/api/remote", nil, map[string]string{"cmd": "reveal", "path": "~/b.txt"})
	if ev := s1.next(t); ev["type"] != "reveal" || ev["path"] != filepath.Join(f.root, "b.txt") {
		t.Fatalf("reveal event %v", ev)
	}
	if code, _ := bxPost(t, srv.URL+"/api/remote", nil, map[string]string{"cmd": "delete", "path": f.root}); code != 400 {
		t.Errorf("bad cmd %d", code)
	}
	if code, _ := bxPost(t, srv.URL+"/api/remote", nil, map[string]string{"cmd": "open", "path": filepath.Join(f.root, "nope")}); code != 404 {
		t.Errorf("missing path %d", code)
	}

	// disconnect cleans up
	s1.cancel()
	s2.cancel()
	deadline := time.Now().Add(3 * time.Second)
	for f.api.eventHub().Clients() != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("clients not cleaned up: %d", f.api.eventHub().Clients())
		}
		f.api.NotifyChanged("/poke") // write fails → handler exits
		time.Sleep(20 * time.Millisecond)
	}
}

func TestEventsKeepaliveAndQueue(t *testing.T) {
	old := evKeepalive
	evKeepalive = 50 * time.Millisecond
	defer func() { evKeepalive = old }()
	f := bxNew(t)
	f.api.QueueEvent(map[string]any{"type": "reveal", "path": "/queued"})
	srv := httptest.NewServer(f.api)
	t.Cleanup(srv.Close) // runs after the stream cleanups (LIFO)
	s := bxConnect(t, srv.URL+"/api/events", nil)
	if ev := s.next(t); ev["path"] != "/queued" {
		t.Fatalf("queued event %v", ev)
	}
	got := false
	deadline := time.After(2 * time.Second)
	for !got {
		select {
		case c := <-s.comments:
			got = strings.Contains(c, "keepalive")
		case <-deadline:
			t.Fatal("no keepalive")
		}
	}
	// a second client does not get the queued event again
	s2 := bxConnect(t, srv.URL+"/api/events", nil)
	f.api.QueueEvent(map[string]any{"type": "open", "path": "/live"})
	if ev := s2.next(t); ev["path"] != "/live" {
		t.Fatalf("live event %v", ev)
	}
}

// Events queued while no window is connected are bounded: at most
// evPendingMax wait (the oldest go first), and expired ones are dropped when
// the next arrives, so an engine no window connects to does not grow.
func TestQueuedEventsBounded(t *testing.T) {
	f := bxNew(t)
	h := f.api.eventHub()
	for i := 0; i < evPendingMax+8; i++ {
		f.api.QueueEvent(map[string]any{"type": "open", "path": fmt.Sprintf("/q%d", i)})
	}
	h.mu.Lock()
	n, first, last := len(h.pending), string(h.pending[0]), string(h.pending[len(h.pending)-1])
	h.mu.Unlock()
	if n != evPendingMax || !strings.Contains(first, "/q8\"") || !strings.Contains(last, fmt.Sprintf("/q%d\"", evPendingMax+7)) {
		t.Fatalf("pending %d, first %s, last %s", n, first, last)
	}
	h.mu.Lock()
	h.pendAt = time.Now().Add(-evPendingTTL - time.Second)
	h.mu.Unlock()
	f.api.QueueEvent(map[string]any{"type": "open", "path": "/fresh"})
	h.mu.Lock()
	n = len(h.pending)
	h.mu.Unlock()
	if n != 1 {
		t.Fatalf("expired events kept: %d pending", n)
	}
}

// TestEventsThroughGuard: EventSource can't set headers → t query param.
func TestEventsThroughGuard(t *testing.T) {
	f := bxNew(t)
	srv := httptest.NewUnstartedServer(nil)
	srv.Start()
	t.Cleanup(srv.Close)
	port, _ := strconv.Atoi(srv.URL[strings.LastIndex(srv.URL, ":")+1:])
	srv.Config.Handler = Guard("secret", port, f.api)

	s := bxConnect(t, srv.URL+"/api/events?t=secret", nil)
	f.api.NotifyChanged("/z")
	if ev := s.next(t); ev["dir"] != "/z" {
		t.Fatalf("%v", ev)
	}
	for _, c := range []struct {
		q    string
		hdr  string
		want int
	}{
		{"t=wrong", "", 403},
		{"", "", 403},
		{"t=", "", 403},
	} {
		req, _ := http.NewRequest("GET", srv.URL+"/api/events?"+c.q, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != c.want {
			t.Errorf("%q: %d", c.q, resp.StatusCode)
		}
	}
	// header token works too
	bxConnect(t, srv.URL+"/api/events", map[string]string{"X-Strom-Token": "secret"})
}

func TestGuardEventsTokenParam(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	h := Guard("secret", 4321, ok)
	for target, want := range map[string]int{
		"/api/events?t=secret":       200,
		"/api/events?t=wrong":        403,
		"/api/events":                403,
		"/api/events/?t=secret":      403,
		"/api/eventsx?t=secret":      403,
		"/api/remote?t=secret":       403,
		"/api/actions?t=secret":      403,
		"/api/raw?path=/x&t=secret":  200,
		"/api/list?path=/x&t=secret": 403,
	} {
		req := httptest.NewRequest("GET", target, nil)
		req.Host = "127.0.0.1:4321"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("%s: %d want %d", target, rec.Code, want)
		}
	}
	req := httptest.NewRequest("GET", "/api/events?t=secret", nil)
	req.Host = "evil.com:4321"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Errorf("host check: %d", rec.Code)
	}
}
