package mcp

import (
	"context"
	"io"
	"log"
	"net"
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

// tokenEngine serves on ln and checks the token as Strom does: any other
// token gets 403 {"code":"auth"} before a handler runs. ran counts the
// requests it handled (not the refused ones).
type tokenEngine struct {
	*httptest.Server
	ran atomic.Int32
}

func newTokenEngine(t *testing.T, ln net.Listener, name, token string) *tokenEngine {
	t.Helper()
	e := &tokenEngine{}
	e.Server = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("X-Strom-Token") != token {
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"error":"invalid token","code":"auth"}`))
			return
		}
		if r.URL.Path != "/api/ping" {
			e.ran.Add(1)
		}
		w.Write([]byte(`{"engine":"` + name + `"}`))
	}))
	e.Listener.Close()
	e.Listener = ln
	e.Start()
	t.Cleanup(e.Close)
	return e
}

// The Strom app listens on its stable port, with a new token each run. When
// it is quit and opened again while an agent makes no call, the agent's next
// calls reach the new engine with the old token. That engine turns them away
// before anything runs, so the backend reads instance.json again and sends
// the request once to the new engine, whatever the method.
func TestBackendRestartOnSamePortWithNewToken(t *testing.T) {
	cfg := t.TempDir()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	a := newTokenEngine(t, ln, "A", "token-A")
	if _, err := cli.Write(cfg, cli.Instance{Port: port, Token: "token-A", PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	ib := &instanceBackend{configDir: cfg, logger: log.New(io.Discard, "", 0)}
	defer ib.Close()
	if got, err := passages(ib); err != nil || got != "A" {
		t.Fatalf("before the restart: %q %v", got, err)
	}
	a.Close()
	ln2, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		t.Skipf("the port is not free again at once here: %v", err)
	}
	b := newTokenEngine(t, ln2, "B", "token-B")
	if _, err := cli.Write(cfg, cli.Instance{Port: port, Token: "token-B", PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if got, err := passages(ib); err != nil || got != "B" {
			t.Fatalf("POST %d after the restart: %q %v", i+1, got, err)
		}
	}
	var out struct{ Engine string }
	if err := ib.Do(context.Background(), http.MethodGet, "/api/list", nil, nil, &out); err != nil || out.Engine != "B" {
		t.Fatalf("GET after the restart: %q %v", out.Engine, err)
	}
	if n := b.ran.Load(); n != 3 {
		t.Fatalf("engine B ran %d requests, want 3 (each once)", n)
	}
}

// A token refused while no engine with a valid one can be found: the refusal
// is the answer (no loop), and the next call looks again.
func TestBackendTokenRefusedNoOtherEngine(t *testing.T) {
	cfg := t.TempDir()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	e := newTokenEngine(t, ln, "A", "token-A")
	if _, err := cli.Write(cfg, cli.Instance{Port: port, Token: "token-A", PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	ib := &instanceBackend{configDir: cfg, logger: log.New(io.Discard, "", 0)}
	defer ib.Close()
	if got, err := passages(ib); err != nil || got != "A" {
		t.Fatalf("before: %q %v", got, err)
	}
	// instance.json now names a token the engine does not take
	if _, err := cli.Write(cfg, cli.Instance{Port: port, Token: "token-old", PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	ib.mu.Lock()
	ib.cur.Token = "token-old"
	ib.mu.Unlock()
	if _, err := passages(ib); !isAuthErr(err) {
		t.Fatalf("POST with a refused token: %v, want the refusal", err)
	}
	ib.mu.Lock()
	cur := ib.cur
	ib.mu.Unlock()
	if cur != nil {
		t.Fatal("the refused engine is still in use")
	}
	if n := e.ran.Load(); n != 1 {
		t.Fatalf("engine ran %d requests, want 1", n)
	}
}
