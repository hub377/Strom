package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// ---------------------------------------------------------------- fakes

// freeAddr returns a loopback address nobody listens on.
func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	a := ln.Addr().String()
	ln.Close()
	return a
}

// ollamaAt serves a minimal Ollama on addr and counts requests.
type ollamaAt struct {
	srv    *http.Server
	reqs   atomic.Int32
	models atomic.Int32 // /api/embed and /api/chat
	done   chan struct{}
}

// ollamaAtRemote makes serveOllamaAt list its models as running on
// Ollama's online service (remote_host), as Ollama does for cloud models.
var ollamaAtRemote atomic.Bool

func serveOllamaAt(t *testing.T, addr string) *ollamaAt {
	t.Helper()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("listen %s: %v", addr, err)
	}
	o := &ollamaAt{done: make(chan struct{})}
	o.srv = &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o.reqs.Add(1)
		switch r.URL.Path {
		case "/api/tags":
			models := []map[string]any{{"name": "qwen3.5:4b"}, {"name": "qwen3-embedding:0.6b"}}
			if ollamaAtRemote.Load() {
				for _, m := range models {
					m["remote_model"], m["remote_host"] = m["name"], "https://ollama.example:443"
				}
			}
			writeJ(w, map[string]any{"models": models})
		case "/api/embed":
			o.models.Add(1)
			var body struct {
				Input []string `json:"input"`
			}
			json.NewDecoder(r.Body).Decode(&body)
			v := [][]float32{}
			for range body.Input {
				v = append(v, []float32{1, 0})
			}
			writeJ(w, map[string]any{"embeddings": v})
		case "/api/chat":
			o.models.Add(1)
			writeJ(w, map[string]any{"message": map[string]any{"content": `{}`}})
		default:
			http.NotFound(w, r)
		}
	})}
	go func() { o.srv.Serve(ln); close(o.done) }()
	t.Cleanup(o.stop)
	return o
}

func (o *ollamaAt) stop() {
	o.srv.Close()
	<-o.done
}

type fakeProc struct {
	pid    int
	exited chan struct{}
	once   sync.Once
	onSig  func(kill bool)
	sigs   atomic.Int32
	ignore bool // ignores SIGTERM
}

func (p *fakeProc) Pid() int                { return p.pid }
func (p *fakeProc) Exited() <-chan struct{} { return p.exited }
func (p *fakeProc) Err() error              { return errors.New("exit status 1") }
func (p *fakeProc) Signal(kill bool) error {
	p.sigs.Add(1)
	if p.ignore && !kill {
		return nil
	}
	if p.onSig != nil {
		p.onSig(kill)
	}
	p.once.Do(func() { close(p.exited) })
	return nil
}

// fakeLauncher brings up an Ollama on the requested host after delay.
type fakeLauncher struct {
	t         *testing.T
	inst      OllamaInstall
	delay     time.Duration
	launchErr error
	exitEarly bool // the started process dies at once
	noServer  bool // starts but never answers
	viaApp    bool

	mu       sync.Mutex
	launches int
	stops    int
	hosts    []string
	server   *ollamaAt
	proc     *fakeProc
	external *ollamaAt // a server "started elsewhere" (stopped by StopExternal)
}

func (f *fakeLauncher) Detect() OllamaInstall { return f.inst }

func (f *fakeLauncher) Launch(inst OllamaInstall, host, logPath string) (OllamaProcess, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.launches++
	f.hosts = append(f.hosts, host)
	if f.launchErr != nil {
		return nil, f.viaApp, f.launchErr
	}
	p := &fakeProc{pid: 4242, exited: make(chan struct{})}
	if f.exitEarly {
		close(p.exited)
		return p, false, nil
	}
	if !f.noServer {
		go func() {
			time.Sleep(f.delay)
			srv := serveOllamaAt(f.t, host)
			f.mu.Lock()
			f.server = srv
			f.mu.Unlock()
		}()
	}
	p.onSig = func(bool) {
		f.mu.Lock()
		srv := f.server
		f.mu.Unlock()
		if srv != nil {
			srv.stop()
		}
	}
	f.proc = p
	if f.viaApp {
		return nil, true, nil
	}
	return p, false, nil
}

func (f *fakeLauncher) StopExternal(OllamaInstall) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stops++
	if f.external != nil {
		f.external.stop()
	}
	if f.viaApp && f.server != nil {
		f.server.stop()
	}
	return nil
}

func (f *fakeLauncher) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.launches
}

type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *testClock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// launchService: a service whose Ollama lives at addr (nothing there yet)
// with embeddings routed to Ollama only.
func launchService(t *testing.T, fl *fakeLauncher, addr string) (*Service, *testClock) {
	t.Helper()
	dir := t.TempDir()
	clk := &testClock{t: time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)}
	fl.t = t
	s := New(Options{Dir: dir, Keys: NewFileKeys(dir + "/keys.json"), Launcher: fl, Now: clk.now,
		Hardware: StaticProbe{MemBytes: 16 * gib, AppleSilicon: true, OS: "darwin"},
		Power:    staticPower{IdleSeconds: 1000, BatteryPercent: -1}, Timeout: 2 * time.Second})
	s.ollama.readyTimeout = 3 * time.Second
	s.ollama.pollEvery = 20 * time.Millisecond
	s.ollama.stopWait = 500 * time.Millisecond
	t.Cleanup(s.Close)
	mustSettings(t, s, `{"providers":{"ollama":{"baseURL":"http://`+addr+`"}},"routing":{"embed":{"provider":"ollama","fallback":[]},"extract":{"provider":"ollama","fallback":[]}}}`)
	return s, clk
}

func waitState(t *testing.T, s *Service, want string) OllamaStatus {
	t.Helper()
	end := time.Now().Add(5 * time.Second)
	var st OllamaStatus
	for time.Now().Before(end) {
		if st = s.OllamaState(); st.State == want && !st.Starting && !st.Stopping {
			return st
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("state %q, want %q (%+v)", st.State, want, st)
	return st
}

func waitIdle(t *testing.T, s *Service) OllamaStatus {
	t.Helper()
	end := time.Now().Add(6 * time.Second)
	for time.Now().Before(end) {
		if st := s.OllamaState(); !st.Starting && !st.Stopping {
			return st
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("still starting")
	return OllamaStatus{}
}

var cliInst = OllamaInstall{CLI: "/usr/local/bin/ollama"}

// ---------------------------------------------------------------- detection

func TestOllamaDetectMatrix(t *testing.T) {
	type tc struct {
		name, goos, env string // env: $STROM_OLLAMA_CLI
		exists          []string
		want            OllamaInstall
	}
	cases := []tc{
		{"darwin app", "darwin", "", []string{"/Applications/Ollama.app"}, OllamaInstall{App: "/Applications/Ollama.app"}},
		{"darwin user app", "darwin", "", []string{"/Users/h/Applications/Ollama.app"}, OllamaInstall{App: "/Users/h/Applications/Ollama.app"}},
		{"darwin app wins over user app", "darwin", "", []string{"/Applications/Ollama.app", "/Users/h/Applications/Ollama.app"}, OllamaInstall{App: "/Applications/Ollama.app"}},
		{"darwin homebrew arm", "darwin", "", []string{"/opt/homebrew/bin/ollama"}, OllamaInstall{CLI: "/opt/homebrew/bin/ollama"}},
		{"darwin homebrew intel", "darwin", "", []string{"/usr/local/bin/ollama"}, OllamaInstall{CLI: "/usr/local/bin/ollama"}},
		{"darwin env + app", "darwin", "/Users/h/bin/ollama", []string{"/Applications/Ollama.app", "/Users/h/bin/ollama", "/opt/homebrew/bin/ollama"}, OllamaInstall{App: "/Applications/Ollama.app", CLI: "/Users/h/bin/ollama"}},
		{"darwin relative env ignored", "darwin", "bin/ollama", []string{"bin/ollama"}, OllamaInstall{}},
		{"darwin env missing", "darwin", "/Users/h/bin/ollama", []string{"/usr/local/bin/ollama"}, OllamaInstall{CLI: "/usr/local/bin/ollama"}},
		{"darwin unverified skipped", "darwin", "", []string{"/opt/homebrew/bin/ollama", "/usr/local/bin/ollama", "/bad"}, OllamaInstall{CLI: "/usr/local/bin/ollama"}},
		{"darwin nothing", "darwin", "", nil, OllamaInstall{}},
		{"darwin PATH is not searched", "darwin", "", []string{"/Users/h/bin/ollama"}, OllamaInstall{}},
		{"linux usr bin", "linux", "", []string{"/usr/bin/ollama"}, OllamaInstall{CLI: "/usr/bin/ollama"}},
		{"linux usr local bin", "linux", "", []string{"/usr/local/bin/ollama", "/usr/bin/ollama"}, OllamaInstall{CLI: "/usr/local/bin/ollama"}},
		{"linux ignores mac places", "linux", "", []string{"/Applications/Ollama.app", "/opt/homebrew/bin/ollama"}, OllamaInstall{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("PATH", "/Users/h/bin")
			l := SystemLauncher{GOOS: c.goos, Home: "/Users/h",
				Getenv: func(k string) string {
					if k == OllamaCLIEnv {
						return c.env
					}
					return ""
				},
				Verify: func(p string) error {
					if c.name == "darwin unverified skipped" && p == "/opt/homebrew/bin/ollama" {
						return errors.New("writable by everyone")
					}
					return nil
				},
				Exists: func(p string, dir bool) bool {
					for _, e := range c.exists {
						if e == p && dir == strings.HasSuffix(p, ".app") {
							return true
						}
					}
					return false
				}}
			if got := l.Detect(); got != c.want {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

// Launch refuses an ollama executable that fails the check (AD-9).
func TestOllamaLaunchVerifies(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "ollama")
	os.WriteFile(script, []byte("#!/bin/sh\nexit 0\n"), 0o755)
	os.Chmod(script, 0o757) // writable by everyone
	_, _, err := SystemLauncher{GOOS: "linux"}.Launch(OllamaInstall{CLI: script}, "127.0.0.1:5124", filepath.Join(dir, "log"))
	if err == nil || !strings.Contains(err.Error(), "writable by everyone") {
		t.Fatalf("launch of a world-writable ollama: %v", err)
	}
}

func TestOllamaHostAndAppLaunch(t *testing.T) {
	for in, want := range map[string]string{"http://127.0.0.1:11434": "127.0.0.1:11434", "http://localhost:9999/": "localhost:9999", "http://[::1]:5000": "[::1]:5000", "http://127.0.0.1": "127.0.0.1:80"} {
		if got := ollamaHost(in); got != want {
			t.Errorf("ollamaHost(%s) = %s, want %s", in, got, want)
		}
	}
	var calls [][]string
	run := func(_ context.Context, name string, args ...string) ([]byte, error) {
		calls = append(calls, append([]string{name}, args...))
		return nil, nil
	}
	l := SystemLauncher{GOOS: "darwin", Run: run}
	proc, viaApp, err := l.Launch(OllamaInstall{App: "/Applications/Ollama.app", CLI: "/opt/homebrew/bin/ollama"}, "127.0.0.1:11434", "/tmp/x.log")
	if err != nil || !viaApp || proc != nil {
		t.Fatalf("app launch: %v %v %v", proc, viaApp, err)
	}
	if len(calls) != 1 || strings.Join(calls[0], " ") != "/usr/bin/open -g -j -a /Applications/Ollama.app" {
		t.Errorf("open call %v", calls)
	}
	// a custom port can't use the app: needs a CLI
	if _, _, err := (SystemLauncher{GOOS: "darwin", Run: run, Exists: func(string, bool) bool { return false }}).Launch(OllamaInstall{App: "/Applications/Ollama.app"}, "127.0.0.1:5555", "/tmp/x.log"); err == nil {
		t.Error("custom port with app only should fail without the bundled CLI")
	}
	calls = nil
	if err := (SystemLauncher{GOOS: "darwin", Run: run}).StopExternal(OllamaInstall{App: "/Applications/Ollama.app"}); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || strings.Join(calls[0], " ") != `/usr/bin/osascript -e quit app "Ollama"` {
		t.Errorf("stop calls %v (the app is quit; nothing is killed by name)", calls)
	}
}

// The real `ollama serve` path: own process group, OLLAMA_HOST, log file,
// SIGTERM to the group.
func TestServeDetachedRealProcess(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix only")
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	script := filepath.Join(dir, "ollama")
	os.WriteFile(script, []byte("#!/bin/sh\necho \"$1 $OLLAMA_HOST\" > '"+out+"'\necho started\nexec sleep 30\n"), 0o755)
	log := filepath.Join(dir, "mind", "ollama-serve.log")
	proc, viaApp, err := SystemLauncher{GOOS: "linux"}.Launch(OllamaInstall{CLI: script}, "127.0.0.1:5123", log)
	if err != nil || viaApp || proc == nil {
		t.Fatalf("launch: %v %v", viaApp, err)
	}
	defer proc.Signal(true)
	var b []byte
	for i := 0; i < 100; i++ {
		if b, _ = os.ReadFile(out); len(b) > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if strings.TrimSpace(string(b)) != "serve 127.0.0.1:5123" {
		t.Errorf("args/env %q", b)
	}
	if pgid, err := syscall.Getpgid(proc.Pid()); err != nil || pgid != proc.Pid() || pgid == syscall.Getpgrp() {
		t.Errorf("not in its own process group: pgid %d pid %d ours %d (%v)", pgid, proc.Pid(), syscall.Getpgrp(), err)
	}
	if lb, _ := os.ReadFile(log); !strings.Contains(string(lb), "started") || !strings.Contains(string(lb), "OLLAMA_HOST=127.0.0.1:5123") {
		t.Errorf("log %q", lb)
	}
	if fi, _ := os.Stat(log); fi == nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("log mode %v", fi)
	}
	proc.Signal(false)
	select {
	case <-proc.Exited():
	case <-time.After(5 * time.Second):
		t.Fatal("SIGTERM did not stop the process")
	}
}

// ---------------------------------------------------------------- manager

func TestOllamaStartThenPoll(t *testing.T) {
	addr := freeAddr(t)
	fl := &fakeLauncher{inst: cliInst, delay: 150 * time.Millisecond}
	s, _ := launchService(t, fl, addr)
	if st := s.OllamaState(); st.State != "installed" || !st.Installed || st.Running || !st.AutoStart || !st.Local || st.CLI != cliInst.CLI {
		t.Fatalf("before %+v", st)
	}
	if err := s.StartOllama(); err != nil {
		t.Fatal(err)
	}
	if st := s.OllamaState(); st.State != "starting" || !st.Starting {
		t.Errorf("right after start %+v", st)
	}
	st := waitState(t, s, "running")
	if !st.OwnedByStrom || st.Via != "serve" || st.StartedBy != "manual" || st.LastError != "" || st.Attempts != 1 {
		t.Errorf("after %+v", st)
	}
	if fl.count() != 1 || fl.hosts[0] != addr {
		t.Errorf("launches %d hosts %v", fl.count(), fl.hosts)
	}
	if o := s.Overview(context.Background(), nil, true); len(o.Installed) != 2 || o.Ollama.State != "running" {
		t.Errorf("overview %+v %+v", o.Installed, o.Ollama)
	}
}

func TestOllamaStartFailures(t *testing.T) {
	t.Run("launch error", func(t *testing.T) {
		fl := &fakeLauncher{inst: cliInst, launchErr: errors.New("boom")}
		s, _ := launchService(t, fl, freeAddr(t))
		s.StartOllama()
		st := waitIdle(t, s)
		if st.State != "installed" || !strings.Contains(st.LastError, "boom") {
			t.Errorf("%+v", st)
		}
	})
	t.Run("process exits", func(t *testing.T) {
		fl := &fakeLauncher{inst: cliInst, exitEarly: true}
		s, _ := launchService(t, fl, freeAddr(t))
		s.StartOllama()
		st := waitIdle(t, s)
		if !strings.Contains(st.LastError, "stopped right after starting") || !strings.Contains(st.LastError, "ollama-serve.log") {
			t.Errorf("%+v", st)
		}
	})
	t.Run("never answers", func(t *testing.T) {
		fl := &fakeLauncher{inst: cliInst, noServer: true}
		s, _ := launchService(t, fl, freeAddr(t))
		s.ollama.readyTimeout = 300 * time.Millisecond
		s.StartOllama()
		st := waitIdle(t, s)
		if !strings.Contains(st.LastError, "did not answer") {
			t.Errorf("%+v", st)
		}
	})
	t.Run("not installed", func(t *testing.T) {
		fl := &fakeLauncher{}
		s, _ := launchService(t, fl, freeAddr(t))
		if err := s.StartOllama(); !errors.Is(err, ErrOllamaNotInstalled) {
			t.Errorf("err %v", err)
		}
		s.Embed(context.Background(), nil, []string{"x"})
		if st := s.OllamaState(); st.State != "missing" || st.Installed || st.LastAttempt != 0 || fl.count() != 0 {
			t.Errorf("%+v launches %d", st, fl.count())
		}
	})
}

func TestOllamaRateLimitAndGiveUp(t *testing.T) {
	fl := &fakeLauncher{inst: cliInst, launchErr: errors.New("boom")}
	s, clk := launchService(t, fl, freeAddr(t))
	embed := func() { s.Embed(context.Background(), nil, []string{"x"}) }
	embed() // refused → automatic attempt 1 (fails)
	if fl.count() != 1 {
		t.Fatalf("launches %d", fl.count())
	}
	for i := 0; i < 5; i++ {
		embed()
	}
	if fl.count() != 1 {
		t.Fatalf("rate limit: launches %d", fl.count())
	}
	clk.add(2*time.Minute + time.Second)
	embed()
	clk.add(2*time.Minute + time.Second)
	embed()
	if fl.count() != 3 {
		t.Fatalf("after 2 min: launches %d", fl.count())
	}
	clk.add(time.Hour)
	embed() // 3 failures in a row → automatic starts give up
	if fl.count() != 3 {
		t.Fatalf("give up: launches %d", fl.count())
	}
	if err := s.StartOllama(); err != nil || waitIdle(t, s).Attempts != 4 { // manual always allowed
		t.Errorf("manual after give-up: %v", err)
	}
}

func TestOllamaNoStartWhenNotAllowed(t *testing.T) {
	t.Run("not loopback", func(t *testing.T) {
		fl := &fakeLauncher{inst: cliInst}
		s, _ := launchService(t, fl, freeAddr(t))
		mustSettings(t, s, `{"providers":{"ollama":{"baseURL":"http://ollama.example.invalid:11434"}}}`)
		if _, err := s.ollama.start(false, "model"); !errors.Is(err, ErrOllamaNotLocal) {
			t.Errorf("auto: %v", err)
		}
		if err := s.StartOllama(); !errors.Is(err, ErrOllamaNotLocal) {
			t.Errorf("manual: %v", err)
		}
		if p, _ := s.provider(s.Settings(), ProvOllama); p == nil {
			t.Fatal("no provider")
		} else if _, ok := p.(*autoOllama); ok {
			t.Error("remote Ollama must not auto-start")
		}
		if fl.count() != 0 {
			t.Errorf("launches %d", fl.count())
		}
	})
	t.Run("autoStart off", func(t *testing.T) {
		fl := &fakeLauncher{inst: cliInst}
		s, _ := launchService(t, fl, freeAddr(t))
		mustSettings(t, s, `{"autoStartOllama":false}`)
		s.Embed(context.Background(), nil, []string{"x"})
		s.ollama.ensureOnce("mind")
		if fl.count() != 0 {
			t.Fatalf("launches %d", fl.count())
		}
		if st := s.OllamaState(); st.State != "installed" || st.AutoStart {
			t.Errorf("%+v", st)
		}
		if err := s.StartOllama(); err != nil { // the button still works
			t.Fatal(err)
		}
		waitState(t, s, "running")
	})
}

func TestOllamaLazyStartOnConnectionRefused(t *testing.T) {
	fl := &fakeLauncher{inst: cliInst, delay: 200 * time.Millisecond}
	s, _ := launchService(t, fl, freeAddr(t))
	vecs, meta, err := s.Embed(context.Background(), []string{"/x/a.txt"}, []string{"hello"})
	if err != nil || len(vecs) != 1 || meta.Provider != ProvOllama {
		t.Fatalf("embed after lazy start: %v %v %+v", vecs, err, meta)
	}
	if st := s.OllamaState(); fl.count() != 1 || st.StartedBy != "model" || st.State != "running" {
		t.Errorf("launches %d %+v", fl.count(), st)
	}
}

// privacy#2: Ollama was not running, so no listing could tell before the
// request whether it runs the model on its online service. The Ollama
// started for the request is asked first; a model it lists as remote does
// not get the Local folder's text, and the next request is refused by the
// privacy gate at once.
func TestOllamaRemoteModelFoundAtLazyStart(t *testing.T) {
	ollamaAtRemote.Store(true)
	t.Cleanup(func() { ollamaAtRemote.Store(false) })
	fl := &fakeLauncher{inst: cliInst, delay: 100 * time.Millisecond}
	s, _ := launchService(t, fl, freeAddr(t))
	for i := 0; i < 2; i++ {
		if _, _, err := s.Embed(context.Background(), []string{"/x/a.txt"}, []string{"secret"}); !errors.Is(err, ErrNoModel) {
			t.Fatalf("request %d: Local text went to a model Ollama runs online: %v", i+1, err)
		}
	}
	fl.mu.Lock()
	srv := fl.server
	fl.mu.Unlock()
	if fl.count() != 1 || srv == nil {
		t.Fatalf("Ollama was not started: launches %d", fl.count())
	}
	if n := srv.models.Load(); n != 0 {
		t.Fatalf("the remote model got %d requests for a Local folder", n)
	}
	// a Cloud folder may use it
	if err := s.Privacy.Set("/x", LevelCloud); err != nil {
		t.Fatal(err)
	}
	if _, meta, err := s.Embed(context.Background(), []string{"/x/a.txt"}, []string{"shared"}); err != nil || meta.Provider != ProvOllama || srv.models.Load() != 1 {
		t.Fatalf("Cloud folder: %+v %v (requests %d)", meta, err, srv.models.Load())
	}
}

func TestOllamaConcurrentCallersOneStart(t *testing.T) {
	fl := &fakeLauncher{inst: cliInst, delay: 300 * time.Millisecond}
	s, _ := launchService(t, fl, freeAddr(t))
	var wg sync.WaitGroup
	var okN atomic.Int32
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, _, err := s.Embed(context.Background(), nil, []string{"x"}); err == nil {
				okN.Add(1)
			}
		}()
	}
	wg.Wait()
	if fl.count() != 1 || okN.Load() != 12 {
		t.Errorf("launches %d ok %d", fl.count(), okN.Load())
	}
}

func TestOllamaMindTrigger(t *testing.T) {
	t.Run("down → started once", func(t *testing.T) {
		fl := &fakeLauncher{inst: cliInst}
		s, _ := launchService(t, fl, freeAddr(t))
		s.Overview(context.Background(), nil, true) // first status = Mind starts
		waitState(t, s, "running")
		s.Overview(context.Background(), nil, true)
		if st := s.OllamaState(); fl.count() != 1 || st.StartedBy != "mind" {
			t.Errorf("launches %d %+v", fl.count(), st)
		}
	})
	t.Run("already running → nothing", func(t *testing.T) {
		addr := freeAddr(t)
		serveOllamaAt(t, addr)
		fl := &fakeLauncher{inst: cliInst}
		s, _ := launchService(t, fl, addr)
		s.AutoStartOllama()
		s.Overview(context.Background(), nil, true)
		time.Sleep(100 * time.Millisecond)
		if st := s.OllamaState(); fl.count() != 0 || st.State != "running" || st.OwnedByStrom {
			t.Errorf("launches %d %+v", fl.count(), st)
		}
	})
}

func TestOllamaStopOwnedAndNoRestart(t *testing.T) {
	fl := &fakeLauncher{inst: cliInst}
	s, clk := launchService(t, fl, freeAddr(t))
	s.StartOllama()
	waitState(t, s, "running")
	if err := s.StopOllama(false); err != nil { // Strom started it: no confirmation
		t.Fatal(err)
	}
	st := s.OllamaState()
	if st.State != "installed" || !st.StoppedByUser || st.OwnedByStrom || fl.proc.sigs.Load() == 0 {
		t.Fatalf("after stop %+v", st)
	}
	clk.add(time.Hour)
	if _, _, err := s.Embed(context.Background(), nil, []string{"x"}); err == nil {
		t.Error("embed should fail while stopped")
	}
	s.Overview(context.Background(), nil, true)
	if fl.count() != 1 {
		t.Fatalf("auto-start after a user stop: launches %d", fl.count())
	}
	if err := s.StartOllama(); err != nil { // the user starts it again
		t.Fatal(err)
	}
	if st := waitState(t, s, "running"); st.StoppedByUser {
		t.Errorf("%+v", st)
	}
}

func TestOllamaStopKillsAfterTimeout(t *testing.T) {
	fl := &fakeLauncher{inst: cliInst}
	s, _ := launchService(t, fl, freeAddr(t))
	s.StartOllama()
	waitState(t, s, "running")
	fl.proc.ignore = true // ignores SIGTERM → SIGKILL after stopWait
	start := time.Now()
	if err := s.StopOllama(false); err != nil {
		t.Fatal(err)
	}
	if fl.proc.sigs.Load() != 2 || time.Since(start) < s.ollama.stopWait {
		t.Errorf("signals %d after %v", fl.proc.sigs.Load(), time.Since(start))
	}
}

func TestOllamaStopExternalNeedsConfirm(t *testing.T) {
	addr := freeAddr(t)
	fl := &fakeLauncher{inst: cliInst}
	fl.external = serveOllamaAt(t, addr)
	s, _ := launchService(t, fl, addr)
	if err := s.StopOllama(false); !errors.Is(err, ErrOllamaNeedsConfirm) {
		t.Fatalf("want confirm, got %v", err)
	}
	if st := s.OllamaState(); st.State != "running" || st.StoppedByUser || fl.stops != 0 {
		t.Fatalf("%+v stops %d", st, fl.stops)
	}
	if err := s.StopOllama(true); err != nil {
		t.Fatal(err)
	}
	if st := s.OllamaState(); st.State != "installed" || !st.StoppedByUser || fl.stops != 1 {
		t.Errorf("%+v stops %d", st, fl.stops)
	}
}

func TestOllamaStopOnQuit(t *testing.T) {
	for _, on := range []bool{false, true} {
		fl := &fakeLauncher{inst: cliInst}
		s, _ := launchService(t, fl, freeAddr(t))
		if on {
			mustSettings(t, s, `{"stopOllamaOnQuit":true}`)
		}
		s.StartOllama()
		waitState(t, s, "running")
		s.Close()
		if got := fl.proc.sigs.Load() > 0; got != on {
			t.Errorf("stopOllamaOnQuit=%v: signalled %v", on, got)
		}
		fl.proc.Signal(true)
	}
	// never an Ollama Strom did not start
	addr := freeAddr(t)
	fl := &fakeLauncher{inst: cliInst}
	fl.external = serveOllamaAt(t, addr)
	s, _ := launchService(t, fl, addr)
	mustSettings(t, s, `{"stopOllamaOnQuit":true}`)
	s.Close()
	if fl.stops != 0 {
		t.Errorf("stopped a foreign Ollama")
	}
}

func TestUseModelsOffMakesNoRequests(t *testing.T) {
	addr := freeAddr(t)
	srv := serveOllamaAt(t, addr) // running, so any request would be counted
	fl := &fakeLauncher{inst: cliInst}
	s, _ := launchService(t, fl, addr)
	mustSettings(t, s, `{"useModels":false}`)
	if _, _, err := s.Embed(context.Background(), []string{"/a"}, []string{"x"}); !errors.Is(err, ErrBuiltin) {
		t.Errorf("embed: %v", err)
	}
	if _, _, err := s.ChatJSON(context.Background(), ChatRequestSpec{Task: TaskExtract, User: "x"}); !errors.Is(err, ErrNoModel) {
		t.Errorf("chat: %v", err)
	}
	o := s.Overview(context.Background(), nil, true)
	s.AutoStartOllama()
	if _, err := s.Pulls.Start("qwen3.5:4b"); !errors.Is(err, ErrModelsOff) {
		t.Errorf("pull: %v", err)
	}
	if err := s.StartOllama(); !errors.Is(err, ErrModelsOff) {
		t.Errorf("start: %v", err)
	}
	time.Sleep(100 * time.Millisecond)
	if o.UseModels || o.Ollama.State != "off" {
		t.Errorf("overview %+v", o.Ollama)
	}
	if n := srv.reqs.Load(); n != 0 || fl.count() != 0 {
		t.Errorf("requests %d launches %d", n, fl.count())
	}
	// back on: models are used again
	mustSettings(t, s, `{"useModels":true}`)
	if _, _, err := s.Embed(context.Background(), nil, []string{"x"}); err != nil || srv.reqs.Load() == 0 {
		t.Errorf("on again: %v", err)
	}
}

// privacy#2: requests for a Local folder that arrive while Ollama is down
// or starting do not trigger the start themselves (one request does), so
// they never see the connection refused. They too must wait for the
// started Ollama's listing: a model it lists as remote gets none of them.
func TestOllamaRemoteModelConcurrentWithLazyStart(t *testing.T) {
	ollamaAtRemote.Store(true)
	t.Cleanup(func() { ollamaAtRemote.Store(false) })
	fl := &fakeLauncher{inst: cliInst, delay: 300 * time.Millisecond}
	s, _ := launchService(t, fl, freeAddr(t))
	var wg sync.WaitGroup
	var sent atomic.Int32
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			time.Sleep(time.Duration(i) * 20 * time.Millisecond)
			if _, _, err := s.Embed(context.Background(), []string{"/x/a.txt"}, []string{"secret"}); err == nil {
				sent.Add(1)
			}
		}(i)
	}
	wg.Wait()
	fl.mu.Lock()
	srv := fl.server
	fl.mu.Unlock()
	if fl.count() != 1 || srv == nil {
		t.Fatalf("launches %d", fl.count())
	}
	if n := srv.models.Load(); n != 0 || sent.Load() != 0 {
		t.Errorf("the remote model got %d requests with Local text (%d succeeded)", n, sent.Load())
	}
}

// privacy#2: Strom Mind's first status starts Ollama ("Mind starts"); a
// request for a Local folder made while that start is in progress waits
// for it and is checked against the new Ollama's listing.
func TestOllamaRemoteModelDuringMindStart(t *testing.T) {
	ollamaAtRemote.Store(true)
	t.Cleanup(func() { ollamaAtRemote.Store(false) })
	fl := &fakeLauncher{inst: cliInst, delay: 300 * time.Millisecond}
	s, _ := launchService(t, fl, freeAddr(t))
	s.Overview(context.Background(), nil, true) // first status: Mind starts Ollama
	_, _, err := s.Embed(context.Background(), []string{"/x/a.txt"}, []string{"secret"})
	fl.mu.Lock()
	srv := fl.server
	fl.mu.Unlock()
	if srv == nil {
		t.Fatal("Ollama was not started")
	}
	if n := srv.models.Load(); n != 0 || err == nil {
		t.Errorf("Local text reached a model the started Ollama lists as remote: %d requests (err %v)", n, err)
	}
}

// privacy#2: the gate let a step through as running on this Mac, and a
// listing made by another request before this one is sent reports the
// model as remote. The provider refuses rather than send Local text.
func TestOllamaRemoteModelListedAfterGate(t *testing.T) {
	ollamaAtRemote.Store(true)
	t.Cleanup(func() { ollamaAtRemote.Store(false) })
	addr := freeAddr(t)
	srv := serveOllamaAt(t, addr)
	fl := &fakeLauncher{inst: cliInst}
	s, _ := launchService(t, fl, addr)
	set := s.Settings()
	st := step{Provider: ProvOllama, Model: "qwen3-embedding:0.6b", Locality: LocThisMac}
	p, err := s.stepProvider(set, st) // the gate's view: not known as remote
	if err != nil {
		t.Fatal(err)
	}
	s.ollamaHealthCached(context.Background(), set, true) // another request lists
	if _, _, err := p.Embed(context.Background(), st.Model, []string{"secret"}); !errors.Is(err, ErrOllamaRemote) {
		t.Errorf("a step judged local went to a model now listed as remote: %v", err)
	}
	if n := srv.models.Load(); n != 0 {
		t.Errorf("the remote model got %d requests", n)
	}
	// a step the gate judged as leaving the Mac (a Cloud folder) may use it
	st.Locality, st.Cloud = LocCloud, true
	if p, err = s.stepProvider(set, st); err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.Embed(context.Background(), st.Model, []string{"shared"}); err != nil || srv.models.Load() != 1 {
		t.Errorf("Cloud step: %v (requests %d)", err, srv.models.Load())
	}
}
