package mcp

import (
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"

	"strom/internal/cli"
)

// fakeEngine answers /api/ping and POST /api/mind/passages with its name;
// onPost (may be nil) runs instead of the answer for a POST.
type fakeEngine struct {
	*httptest.Server
	name   string
	posts  atomic.Int32
	mu     sync.Mutex
	onPost func(w http.ResponseWriter)
}

func (e *fakeEngine) setOnPost(f func(w http.ResponseWriter)) {
	e.mu.Lock()
	e.onPost = f
	e.mu.Unlock()
}

func newFakeEngine(t *testing.T, name string) *fakeEngine {
	t.Helper()
	e := &fakeEngine{name: name}
	e.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/ping":
			w.Write([]byte(`{}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/mind/passages":
			e.posts.Add(1)
			e.mu.Lock()
			f := e.onPost
			e.mu.Unlock()
			if f != nil {
				f(w)
				return
			}
			w.Write([]byte(`{"engine":"` + e.name + `"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(e.Close)
	return e
}

// writeInstance points instance.json in cfg at e.
func (e *fakeEngine) writeInstance(t *testing.T, cfg string) {
	t.Helper()
	u, _ := url.Parse(e.URL)
	port, _ := strconv.Atoi(u.Port())
	if _, err := cli.Write(cfg, cli.Instance{Port: port, Token: "token-" + e.name, PID: os.Getpid()}); err != nil {
		t.Error(err) // not Fatal: a handler goroutine calls this too
	}
}

func passages(ib *instanceBackend) (string, error) {
	var out struct{ Engine string }
	err := ib.Do(context.Background(), http.MethodPost, "/api/mind/passages", nil, map[string]any{"q": "x"}, &out)
	return out.Engine, err
}

// When the engine goes away (the Strom app took over, or Strom restarted), a
// POST without an idempotency key (ask, passages, chat) must not keep
// talking to the dead port: a request refused at connect never arrived, so
// it goes to the engine instance.json names now.
func TestBackendPOSTAfterEngineMoved(t *testing.T) {
	cfg := t.TempDir()
	a := newFakeEngine(t, "A")
	a.writeInstance(t, cfg)
	ib := &instanceBackend{configDir: cfg, logger: log.New(io.Discard, "", 0)}
	defer ib.Close()
	if got, err := passages(ib); err != nil || got != "A" {
		t.Fatalf("before the move: %q %v", got, err)
	}
	a.Close()
	b := newFakeEngine(t, "B")
	b.writeInstance(t, cfg)
	for i := 0; i < 3; i++ {
		if got, err := passages(ib); err != nil || got != "B" {
			t.Fatalf("POST %d after the move: %q %v", i+1, got, err)
		}
	}
	if n := b.posts.Load(); n != 3 {
		t.Fatalf("engine B got %d POSTs, want 3", n)
	}
}

// A POST whose connection broke after it was sent may have arrived: it is
// not sent again, but the next call no longer uses the broken engine.
func TestBackendPOSTBrokenAfterSendNotRepeated(t *testing.T) {
	cfg := t.TempDir()
	a := newFakeEngine(t, "A")
	b := newFakeEngine(t, "B")
	a.writeInstance(t, cfg)
	ib := &instanceBackend{configDir: cfg, logger: log.New(io.Discard, "", 0)}
	defer ib.Close()
	if got, err := passages(ib); err != nil || got != "A" {
		t.Fatalf("before: %q %v", got, err)
	}
	// A restarts as B while it handles the next POST: the connection drops
	// after the request arrived.
	a.setOnPost(func(w http.ResponseWriter) {
		b.writeInstance(t, cfg)
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			conn.Close()
		}
	})
	if _, err := passages(ib); err == nil || !isConnErr(err) {
		t.Fatalf("broken POST: %v, want a connection error", err)
	}
	if n, m := a.posts.Load(), b.posts.Load(); n != 2 || m != 0 {
		t.Fatalf("the broken POST was sent again: A %d, B %d", n, m)
	}
	if got, err := passages(ib); err != nil || got != "B" {
		t.Fatalf("next POST: %q %v, want engine B", got, err)
	}
}
