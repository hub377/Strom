package mcp

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"strom/internal/cli"
	"strom/internal/execx"
	"strom/internal/safego"
	"strom/internal/store"
)

// Backend performs a request against Strom's HTTP API. query may be nil;
// body (POST) is JSON-encoded; out (may be nil) receives the JSON answer.
// Non-2xx answers yield an *APIError.
type Backend interface {
	Do(ctx context.Context, method, path string, query url.Values, body, out any) error
}

type idemKeyType struct{}

// withIdempotencyKey marks the requests made with the returned context as one
// logical write: the key goes to Strom in the Idempotency-Key header, so a
// retry after a lost connection cannot add the proposal or pack twice.
func withIdempotencyKey(ctx context.Context) context.Context {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return ctx
	}
	return context.WithValue(ctx, idemKeyType{}, hex.EncodeToString(b[:]))
}

func idempotencyKey(ctx context.Context) string {
	k, _ := ctx.Value(idemKeyType{}).(string)
	return k
}

// APIError is a non-2xx answer of the Strom API: the status, the message and
// the error code (the contract for programs, DESIGN "Error codes").
type APIError struct {
	Status int
	Msg    string
	Code   string
}

func (e *APIError) Error() string { return e.Msg }

// isMissingRoute reports whether err means the endpoint does not exist
// (yet): the mind API is an optional module.
func isMissingRoute(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && (ae.Status == http.StatusNotFound && ae.Msg == "Unknown endpoint" || ae.Status == http.StatusMethodNotAllowed)
}

// isNotFound reports a 404 that is not a missing route.
func isNotFound(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.Status == http.StatusNotFound && !isMissingRoute(err)
}

// httpBackend talks to one Strom instance (port + token).
type httpBackend struct {
	BaseURL string // http://127.0.0.1:PORT
	Token   string
	Client  *http.Client
}

func (b *httpBackend) Do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	u := b.BaseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	var rd io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return err
	}
	req.Header.Set("X-Strom-Token", b.Token)
	req.Header.Set("X-Strom-Client", "mcp")
	if k := idempotencyKey(ctx); k != "" && method == http.MethodPost {
		req.Header.Set("Idempotency-Key", k)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	c := b.Client
	if c == nil {
		c = http.DefaultClient
	}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var e struct {
			Error string `json:"error"`
			Code  string `json:"code"`
		}
		_ = json.Unmarshal(data, &e)
		if e.Error == "" {
			e.Error = resp.Status
		}
		return &APIError{Status: resp.StatusCode, Msg: e.Error, Code: e.Code}
	}
	if out == nil || len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("invalid answer from Strom: %v", err)
	}
	return nil
}

// instanceBackend finds the running Strom through instance.json, starts a
// headless one when none runs, and reconnects when Strom restarts.
type instanceBackend struct {
	configDir string
	// start launches a headless Strom (nil: never start one).
	start  func() (*exec.Cmd, io.ReadCloser, error)
	logger *log.Logger

	mu        sync.Mutex
	cur       *httpBackend
	child     *exec.Cmd
	childDone chan struct{} // closed when child exited
	stopped   bool
	pingCh    chan struct{}
	// connecting is non-nil while one caller looks for (or starts) Strom;
	// the others wait on it without holding mu (B2-22).
	connecting chan struct{}
}

func (ib *instanceBackend) Do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	b, err := ib.connect(ctx, nil)
	if err != nil {
		return err
	}
	err = b.Do(ctx, method, path, query, body, out)
	if err == nil || ctx.Err() != nil {
		return err
	}
	switch {
	case isAuthErr(err):
		// The engine turned the token away before anything ran: Strom
		// restarted on the same port (the app's stable port) with a new
		// token. The request goes to the engine instance.json names now,
		// whatever the method.
	case isConnErr(err):
		// Strom quit or restarted, so this engine is gone for every later
		// call too. The request is sent again only when it cannot have
		// arrived (the connection was refused) or is safe to repeat: a GET,
		// or a write with an idempotency key. Otherwise the next call looks
		// again.
		if method != http.MethodGet && idempotencyKey(ctx) == "" && !isDialErr(err) {
			ib.drop(b)
			return err
		}
	default:
		return err
	}
	if b, err2 := ib.connect(ctx, b); err2 == nil {
		return b.Do(ctx, method, path, query, body, out)
	}
	return err
}

// isAuthErr reports that Strom refused the credential (403, code "auth"),
// which it does before any handler runs: the token is from an engine that
// is gone.
func isAuthErr(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.Status == http.StatusForbidden && ae.Code == "auth"
}

func isConnErr(err error) bool {
	var ne *net.OpError
	return errors.As(err, &ne) || errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, io.EOF) || errors.Is(err, syscall.ECONNRESET)
}

// isDialErr reports a connection that could not be made: nothing was sent.
func isDialErr(err error) bool {
	var ne *net.OpError
	return errors.As(err, &ne) && ne.Op == "dial"
}

// drop forgets b if it is still the engine in use, so the next call reads
// instance.json again (and starts a headless engine if none answers).
func (ib *instanceBackend) drop(b *httpBackend) {
	ib.mu.Lock()
	if ib.cur == b {
		ib.cur = nil
	}
	ib.mu.Unlock()
}

// connect returns a live backend other than stale (nil: the cached one is
// fine), looking again when it has none. Only one caller looks for or
// starts Strom at a time; the lock is never held while waiting for it, so
// Close and cancellation are not blocked.
func (ib *instanceBackend) connect(ctx context.Context, stale *httpBackend) (*httpBackend, error) {
	for {
		ib.mu.Lock()
		if ib.stopped {
			ib.mu.Unlock()
			return nil, errors.New("shutting down")
		}
		if ib.cur != nil && ib.cur != stale {
			b := ib.cur
			ib.mu.Unlock()
			return b, nil
		}
		if wait := ib.connecting; wait != nil {
			ib.mu.Unlock()
			select {
			case <-wait: // the other caller has just looked
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		done := make(chan struct{})
		ib.connecting = done
		ib.cur = nil
		ib.mu.Unlock()
		b, err := ib.find(ctx)
		ib.mu.Lock()
		ib.connecting = nil
		if err == nil {
			if ib.stopped {
				b, err = nil, errors.New("shutting down")
			} else {
				ib.cur = b
			}
		}
		ib.mu.Unlock()
		close(done)
		return b, err
	}
}

// find reads instance.json or starts a headless Strom (no lock held while
// it waits).
func (ib *instanceBackend) find(ctx context.Context) (*httpBackend, error) {
	if b := ib.fromInstanceFile(); b != nil {
		return b, nil
	}
	if ib.start == nil || ib.configDir == "" {
		return nil, errors.New("Strom is not running (no instance.json in " + ib.configDir + ")")
	}
	// AD-2: never start an engine while one owns the data folder (it may be
	// starting up, or handing over to the Strom app): wait for it instead.
	if b, waited := ib.waitForOwner(ctx, ownerWait); b != nil {
		return b, nil
	} else if waited {
		return nil, errors.New("Strom is running but does not answer (data folder locked)")
	}
	ib.stopChild()
	ib.logger.Printf("no running Strom found, starting a headless one")
	cmd, stdout, err := ib.start()
	if err != nil {
		return nil, fmt.Errorf("could not start Strom: %v", err)
	}
	done := make(chan struct{})
	ib.mu.Lock()
	stopped := ib.stopped
	if !stopped {
		ib.child, ib.childDone = cmd, done
	}
	ib.mu.Unlock()
	go func() { _ = cmd.Wait(); releasePipe(cmd); close(done) }()
	if stopped {
		_ = cmd.Process.Kill()
		return nil, errors.New("shutting down")
	}
	// The child prints STROM_URL=… once it listens; its stdout must never
	// reach ours (our stdout is the MCP channel).
	ready := make(chan bool, 1)
	safego.Detached("mcp.engine.stdout", func() {
		defer stdout.Close()
		sc := bufio.NewScanner(stdout)
		ok := false
		for sc.Scan() {
			if strings.HasPrefix(sc.Text(), "STROM_URL=") && !ok {
				ok = true
				ready <- true
			}
		}
		if !ok {
			ready <- false
		}
	})
	select {
	case ok := <-ready:
		if !ok {
			// another engine took the data folder first (a second agent, or
			// the Strom app starting at the same moment): use it
			if b, _ := ib.waitForOwner(ctx, ownerWait); b != nil {
				return b, nil
			}
			return nil, errors.New("could not start Strom: it exited before listening")
		}
	case <-time.After(20 * time.Second):
		return nil, errors.New("could not start Strom: timeout")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if b := ib.fromInstanceFile(); b != nil {
			ib.mu.Lock()
			if ib.pingCh == nil && !ib.stopped {
				ib.pingCh = make(chan struct{})
				ch := ib.pingCh
				safego.Detached("mcp.keepalive", func() { ib.keepAlive(ch) })
			}
			ib.mu.Unlock()
			return b, nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return nil, errors.New("could not start Strom: no instance.json")
}

// ownerWait bounds how long find waits for an engine that holds the data
// folder lock to answer (tests shorten it).
var ownerWait = 12 * time.Second

// waitForOwner waits while another engine holds the data folder lock until
// it answers through instance.json. waited is false when the lock was free
// at once (nobody owns the folder: starting an engine is fine).
func (ib *instanceBackend) waitForOwner(ctx context.Context, max time.Duration) (b *httpBackend, waited bool) {
	deadline := time.Now().Add(max)
	free := 0
	for time.Now().Before(deadline) {
		if b := ib.fromInstanceFile(); b != nil {
			return b, waited
		}
		if store.LockHeld(ib.configDir) {
			waited, free = true, 0
		} else if free++; free >= 3 {
			// free three times in a row (a handover takes the lock again
			// within one poll): nobody owns the folder
			return nil, false
		}
		select {
		case <-ctx.Done():
			return nil, waited
		case <-time.After(100 * time.Millisecond):
		}
	}
	return nil, waited
}

// fromInstanceFile reads instance.json and pings the instance.
func (ib *instanceBackend) fromInstanceFile() *httpBackend {
	if ib.configDir == "" {
		return nil
	}
	inst, err := cli.Read(ib.configDir)
	if err != nil {
		return nil
	}
	b := &httpBackend{
		BaseURL: "http://127.0.0.1:" + strconv.Itoa(inst.Port),
		Token:   inst.Token,
		Client:  &http.Client{Timeout: 150 * time.Second},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := b.Do(ctx, http.MethodGet, "/api/ping", nil, nil, nil); err != nil {
		return nil
	}
	return b
}

// keepAlive pings the headless child we started (it exits after 60 s
// without pings, so it never outlives us by much even if we crash).
func (ib *instanceBackend) keepAlive(stop chan struct{}) {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			ib.mu.Lock()
			b := ib.cur
			ib.mu.Unlock()
			if b != nil {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				_ = b.Do(ctx, http.MethodGet, "/api/ping", nil, nil, nil)
				cancel()
			}
		}
	}
}

// Close stops the headless Strom we started, if any.
func (ib *instanceBackend) Close() {
	ib.mu.Lock()
	ib.stopped = true
	if ib.pingCh != nil {
		close(ib.pingCh)
		ib.pingCh = nil
	}
	ib.mu.Unlock()
	ib.stopChild()
}

// stopChild stops the child we started (no lock held while it waits).
func (ib *instanceBackend) stopChild() {
	ib.mu.Lock()
	c, done := ib.child, ib.childDone
	ib.child, ib.childDone = nil, nil
	ib.mu.Unlock()
	if c == nil || c.Process == nil {
		return
	}
	releasePipe(c) // EOF on its stdin: it saves and exits
	_ = c.Process.Signal(syscall.SIGTERM)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		_ = c.Process.Kill()
		<-done
	}
}

// headlessStarter returns the function that starts `exe --no-browser
// --idle 60s [--test]` with stdout piped (STROM_URL line) and stderr
// passed through.
func headlessStarter(exe string, testMode bool, env []string) func() (*exec.Cmd, io.ReadCloser, error) {
	return func() (*exec.Cmd, io.ReadCloser, error) {
		args := []string{"--headless", "--no-browser", "--idle", "60s"}
		if testMode {
			args = append(args, "--test")
		}
		// The child exits when this pipe closes, i.e. when we exit, however
		// we exit (AD-2). Its write end is ours for the rest of our life.
		in, inW, err := os.Pipe()
		if err != nil {
			return nil, nil, err
		}
		// Strom's own executable: it keeps Strom's environment (STROM_*
		// settings) and process group (a Ctrl-C reaches both), through
		// internal/execx like every other child.
		cmd, err := execx.Command(context.Background(), execx.Spec{
			Name: exe, Args: args, ExactEnv: env, SameGroup: true, Stdin: in, Stderr: os.Stderr,
		})
		if err != nil {
			in.Close()
			inW.Close()
			return nil, nil, err
		}
		pr, pw, err := os.Pipe()
		if err != nil {
			return nil, nil, err
		}
		cmd.Stdout = pw
		err = cmd.Start()
		pw.Close() // the child holds its own copy; EOF when it exits
		in.Close()
		if err != nil {
			pr.Close()
			inW.Close()
			return nil, nil, err
		}
		keepPipe(cmd, inW)
		return cmd, pr, nil
	}
}

// stdin pipes of the headless engines we started: open while the child
// runs, so it sees EOF when we go away (however we exit) or stop it.
var (
	pipesMu sync.Mutex
	pipes   = map[*exec.Cmd]*os.File{}
)

func keepPipe(c *exec.Cmd, f *os.File) {
	pipesMu.Lock()
	pipes[c] = f
	pipesMu.Unlock()
}

// releasePipe closes the stdin pipe of c (the child exits on EOF).
func releasePipe(c *exec.Cmd) {
	pipesMu.Lock()
	f := pipes[c]
	delete(pipes, c)
	pipesMu.Unlock()
	if f != nil {
		f.Close()
	}
}
