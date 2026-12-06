package main

import (
	"bufio"
	"context"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"strom/internal/fsapi"
	"strom/internal/platform"
)

func newTestEngineAPI(t *testing.T) *fsapi.API {
	t.Helper()
	p := platform.NewTest(nil)
	p.Dir = t.TempDir()
	return fsapi.New(fsapi.Options{Platform: p, Home: t.TempDir(), ConfigDir: t.TempDir()})
}

// readEvents returns the data lines of an /api/events stream; the channel
// closes when the stream ends.
func readEvents(t *testing.T, url string) (<-chan string, func()) {
	t.Helper()
	resp, err := http.Get(url + fsapi.EventsPath)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("events: %d", resp.StatusCode)
	}
	ch := make(chan string, 64)
	go func() {
		defer close(ch)
		br := bufio.NewReader(resp.Body)
		for {
			line, err := br.ReadString('\n')
			if err != nil {
				return
			}
			if strings.HasPrefix(line, "data: ") || strings.HasPrefix(line, ": connected") {
				ch <- strings.TrimSpace(line)
			}
		}
	}()
	return ch, func() { resp.Body.Close() }
}

func waitLine(t *testing.T, ch <-chan string, want string, d time.Duration) {
	t.Helper()
	deadline := time.After(d)
	for {
		select {
		case line, ok := <-ch:
			if !ok {
				t.Fatalf("stream ended before %q", want)
			}
			if strings.Contains(line, want) {
				return
			}
		case <-deadline:
			t.Fatalf("no %q within %v", want, d)
		}
	}
}

// The server has header and idle timeouts but none that would cut a long
// response: an event stream open longer than both still delivers events.
func TestServerTimeoutsKeepEventStream(t *testing.T) {
	srv := newHTTPServer(http.NotFoundHandler(), log.New(io.Discard, "", 0))
	if srv.ReadHeaderTimeout <= 0 || srv.IdleTimeout <= 0 || srv.ErrorLog == nil {
		t.Fatalf("timeouts not set: header %v idle %v", srv.ReadHeaderTimeout, srv.IdleTimeout)
	}
	if srv.ReadTimeout != 0 || srv.WriteTimeout != 0 {
		t.Fatalf("a read/write timeout would cut uploads, downloads and /api/events: %v / %v", srv.ReadTimeout, srv.WriteTimeout)
	}

	oldH, oldI := serverReadHeaderTimeout, serverIdleTimeout
	serverReadHeaderTimeout, serverIdleTimeout = 150*time.Millisecond, 150*time.Millisecond
	defer func() { serverReadHeaderTimeout, serverIdleTimeout = oldH, oldI }()
	api := newTestEngineAPI(t)
	defer api.Close()
	srv = newHTTPServer(api, log.New(io.Discard, "", 0))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	defer srv.Close()
	url := "http://" + ln.Addr().String()

	ch, closeStream := readEvents(t, url)
	defer closeStream()
	waitLine(t, ch, ": connected", 2*time.Second)
	time.Sleep(600 * time.Millisecond) // well past both timeouts
	api.NotifyChanged("/examplecorp")
	waitLine(t, ch, `"dir":"/examplecorp"`, 2*time.Second)

	// a client that never finishes its request header is dropped
	c, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.Write([]byte("GET /api/ping HTTP/1.1\r\n"))
	c.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := io.ReadAll(c); err != nil {
		t.Fatalf("slow header connection not closed by the server: %v", err)
	}
}

// One stop request runs the ordered shutdown: open event streams end at
// once, the release step runs, run returns the request's exit code, all
// within the budget.
func TestEngineShutdownWithOpenStream(t *testing.T) {
	api := newTestEngineAPI(t)
	logs := &strings.Builder{}
	logger := log.New(logs, "", 0)
	srv := newHTTPServer(api, logger)
	ctx, cancel := context.WithCancel(context.Background())
	api.SetRootContext(ctx)
	eng := newEngine(logger, srv, api, cancel)
	released := false
	eng.release = append(eng.release, func() { released = true })
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	codeCh := make(chan int, 1)
	go func() { codeCh <- eng.run(func() error { return srv.Serve(ln) }) }()
	ch, closeStream := readEvents(t, "http://"+ln.Addr().String())
	defer closeStream()
	waitLine(t, ch, ": connected", 2*time.Second)

	start := time.Now()
	eng.requestStop("test", 3)
	eng.requestStop("second request is ignored", 4)
	select {
	case code := <-codeCh:
		if code != 3 {
			t.Fatalf("exit code %d", code)
		}
	case <-time.After(shutdownBudget + time.Second):
		t.Fatal("shutdown exceeded its budget")
	}
	if took := time.Since(start); took > acceptBudget {
		t.Errorf("shutdown with an open event stream took %v; the stream should end at once", took)
	}
	if !released || ctx.Err() == nil || api.Context().Err() == nil {
		t.Fatalf("released %v, root cancelled %v", released, ctx.Err())
	}
	for range ch { // the stream has ended
	}
	if !strings.Contains(logs.String(), "shutting down (test)") || !strings.Contains(logs.String(), "stopped in") {
		t.Fatalf("log: %s", logs.String())
	}
}

// Fatal runtime output (an unrecovered panic) reaches the log file, not
// only stderr (which the app discards).
func TestCrashOutputGoesToLog(t *testing.T) {
	if p := os.Getenv("STROM_CRASH_LOG"); p != "" { // the child: crash
		crashToLog(p, log.New(io.Discard, "", 0))
		done := make(chan struct{})
		go func() {
			defer close(done)
			var m map[string]int
			m["examplecorp"]++ // unrecovered: kills the process
		}()
		<-done
		return
	}
	logPath := filepath.Join(t.TempDir(), "strom.log")
	cmd := exec.Command(os.Args[0], "-test.run=^TestCrashOutputGoesToLog$")
	cmd.Env = append(os.Environ(), "STROM_CRASH_LOG="+logPath)
	cmd.Stderr, cmd.Stdout = io.Discard, io.Discard
	if err := cmd.Run(); err == nil {
		t.Fatal("the child did not crash")
	}
	b, _ := os.ReadFile(logPath)
	if !strings.Contains(string(b), "assignment to entry in nil map") || !strings.Contains(string(b), "goroutine") {
		t.Fatalf("crash not in the log:\n%s", b)
	}
}
