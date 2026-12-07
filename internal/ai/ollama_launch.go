package ai

// Ollama auto-start and stop (DESIGN §19.14 "1.0.1: Ollama auto-start").
//
// Strom detects an installed Ollama and starts it when Mind needs it and
// it is not running: the Ollama app on macOS (`open -g -j -a`, background
// and hidden) when the configured address is Ollama's default, otherwise
// `ollama serve` detached in its own process group with OLLAMA_HOST set to
// the configured address. A started Ollama is a shared service (other apps
// and the user's terminal may use it), so it keeps running when Strom
// quits, unless the user turns on "Stop Ollama when Strom quits" (which
// only ever stops an Ollama that Strom itself started).

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"strom/internal/execx"
	"strom/internal/safego"
)

// OllamaInstall describes a detected Ollama installation.
type OllamaInstall struct {
	App string `json:"app,omitempty"` // path of Ollama.app (darwin)
	CLI string `json:"cli,omitempty"` // path of the ollama executable
}

// Installed reports whether anything was found.
func (i OllamaInstall) Installed() bool { return i.App != "" || i.CLI != "" }

// OllamaProcess is an `ollama serve` process Strom started.
type OllamaProcess interface {
	Pid() int
	// Exited is closed when the process has ended.
	Exited() <-chan struct{}
	// Err is the process's exit status (valid after Exited).
	Err() error
	// Signal sends SIGTERM (kill=false) or SIGKILL to the process group.
	Signal(kill bool) error
}

// OllamaLauncher detects, starts and stops Ollama (an interface for tests).
type OllamaLauncher interface {
	Detect() OllamaInstall
	// Launch starts Ollama so that it listens on host ("127.0.0.1:11434").
	// It returns once the start was issued (readiness is polled by the
	// caller). proc is nil when the Ollama app was opened.
	Launch(inst OllamaInstall, host, logPath string) (proc OllamaProcess, viaApp bool, err error)
	// StopExternal stops an Ollama Strom has no process handle for by
	// quitting the Ollama app (darwin). It never kills processes by name:
	// an `ollama serve` started elsewhere is left to whoever started it.
	StopExternal(inst OllamaInstall) error
}

// SystemLauncher is the real launcher. Zero fields mean the real system.
type SystemLauncher struct {
	GOOS   string
	Home   string
	Getenv func(string) string
	Exists func(path string, dir bool) bool
	// Verify checks an ollama executable before it is used (default
	// execx.VerifyOwned: owned by root or the user, not writable by
	// everyone).
	Verify func(path string) error
	Run    Runner
}

// OllamaCLIEnv names an ollama executable in a place Strom does not look
// by itself (absolute path; checked like the others).
const OllamaCLIEnv = "STROM_OLLAMA_CLI"

func (l SystemLauncher) getenv(k string) string {
	if l.Getenv != nil {
		return l.Getenv(k)
	}
	return os.Getenv(k)
}

func (l SystemLauncher) verify(p string) error {
	if l.Verify != nil {
		return l.Verify(p)
	}
	return execx.VerifyOwned(p)
}

func (l SystemLauncher) goos() string {
	if l.GOOS != "" {
		return l.GOOS
	}
	return runtime.GOOS
}

func (l SystemLauncher) exists(p string, dir bool) bool {
	if l.Exists != nil {
		return l.Exists(p, dir)
	}
	fi, err := os.Stat(p)
	if err != nil {
		return false
	}
	if dir {
		return fi.IsDir()
	}
	return !fi.IsDir() && fi.Mode()&0o111 != 0
}

// Detect: darwin — /Applications/Ollama.app or ~/Applications/Ollama.app,
// and an `ollama` executable in /opt/homebrew/bin or /usr/local/bin;
// elsewhere /usr/local/bin/ollama or /usr/bin/ollama; everywhere first the
// path in $STROM_OLLAMA_CLI. $PATH is never searched (AD-9), and an
// executable that fails Verify is ignored.
func (l SystemLauncher) Detect() OllamaInstall {
	var inst OllamaInstall
	home := l.Home
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	cands := []string{"/usr/local/bin/ollama", "/usr/bin/ollama"}
	if l.goos() == "darwin" {
		cands = []string{"/opt/homebrew/bin/ollama", "/usr/local/bin/ollama"}
	}
	if p := l.getenv(OllamaCLIEnv); p != "" && filepath.IsAbs(p) {
		cands = append([]string{filepath.Clean(p)}, cands...)
	}
	for _, c := range cands {
		if l.exists(c, false) && l.verify(c) == nil {
			inst.CLI = c
			break
		}
	}
	if l.goos() == "darwin" {
		apps := []string{"/Applications/Ollama.app"}
		if home != "" {
			apps = append(apps, filepath.Join(home, "Applications", "Ollama.app"))
		}
		for _, a := range apps {
			if l.exists(a, true) {
				inst.App = a
				break
			}
		}
	}
	return inst
}

// Launch opens the app (darwin, default port) or runs `ollama serve`.
func (l SystemLauncher) Launch(inst OllamaInstall, host, logPath string) (OllamaProcess, bool, error) {
	if l.goos() == "darwin" && inst.App != "" && isDefaultOllamaHost(host) {
		run := l.Run
		if run == nil {
			run = ExecRunner
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		// -g: do not bring the app to the foreground; -j: launch it hidden.
		if out, err := run(ctx, "/usr/bin/open", "-g", "-j", "-a", inst.App); err != nil {
			return nil, true, fmt.Errorf("couldn’t open the Ollama app: %v %s", err, strings.TrimSpace(string(out)))
		}
		return nil, true, nil
	}
	cli := inst.CLI
	if cli == "" && inst.App != "" {
		if c := filepath.Join(inst.App, "Contents", "Resources", "ollama"); l.exists(c, false) {
			cli = c
		}
	}
	if cli == "" {
		return nil, false, errors.New("the ollama command-line tool was not found (needed for an address other than 127.0.0.1:11434)")
	}
	// Only a verified executable is started (AD-9).
	if err := l.verify(cli); err != nil {
		return nil, false, fmt.Errorf("ollama was not started: %v", err)
	}
	p, err := serveDetached(cli, host, logPath)
	return p, false, err
}

// StopExternal quits the Ollama app (darwin). No process is ever killed by
// name (B-11, AD-9): other tools may use their own `ollama serve`.
func (l SystemLauncher) StopExternal(inst OllamaInstall) error {
	if l.goos() != "darwin" {
		return nil
	}
	run := l.Run
	if run == nil {
		run = ExecRunner
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := run(ctx, "/usr/bin/osascript", "-e", `quit app "Ollama"`); err != nil {
		return errors.New("osascript: " + err.Error())
	}
	return nil
}

func isDefaultOllamaHost(host string) bool {
	return host == "127.0.0.1:11434" || host == "localhost:11434"
}

// ollamaHost turns a base URL into OLLAMA_HOST ("127.0.0.1:11434").
func ollamaHost(baseURL string) string {
	u, err := url.Parse(baseURL)
	if err != nil || u.Host == "" {
		return "127.0.0.1:11434"
	}
	if u.Port() == "" {
		if u.Scheme == "https" {
			return u.Hostname() + ":443"
		}
		return u.Hostname() + ":80"
	}
	return u.Host
}

// sysProcess wraps an exec.Cmd started by serveDetached.
type sysProcess struct {
	cmd    *exec.Cmd
	exited chan struct{}
	err    error
}

func (p *sysProcess) Pid() int                { return p.cmd.Process.Pid }
func (p *sysProcess) Exited() <-chan struct{} { return p.exited }
func (p *sysProcess) Err() error {
	select {
	case <-p.exited:
		return p.err
	default:
		return nil
	}
}
func (p *sysProcess) Signal(kill bool) error { return signalGroup(p.cmd.Process, kill) }

// serveDetached runs `cli serve` in its own process group (so a Ctrl-C or
// SIGHUP to Strom's group does not reach it) with output appended to
// logPath (rotated at 5 MB).
func serveDetached(cli, host, logPath string) (OllamaProcess, error) {
	if err := os.MkdirAll(filepath.Dir(logPath), 0o700); err != nil {
		return nil, err
	}
	if fi, err := os.Stat(logPath); err == nil && fi.Size() > 5<<20 {
		os.Rename(logPath, logPath+".1")
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	defer f.Close() // the child has its own copy of the descriptor
	fmt.Fprintf(f, "--- %s Strom runs %s serve (OLLAMA_HOST=%s)\n", time.Now().Format(time.RFC3339), cli, host)
	// Detached: its own process group, not killed with Strom's. The minimal
	// environment plus the user's own OLLAMA_* settings; OLLAMA_HOST is ours.
	cmd, err := execx.Command(context.Background(), execx.Spec{
		Name: cli, Args: []string{"serve"}, Dir: "/",
		Inherit: []string{"OLLAMA_*"}, Env: []string{"OLLAMA_HOST=" + host},
		Stdout: f, Stderr: f, Detached: true,
	})
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	p := &sysProcess{cmd: cmd, exited: make(chan struct{})}
	go func() {
		p.err = cmd.Wait() // reaps the child
		close(p.exited)
	}()
	return p, nil
}

// noLauncher detects nothing and starts nothing (tests of other packages).
type noLauncher struct{}

func (noLauncher) Detect() OllamaInstall { return OllamaInstall{} }
func (noLauncher) Launch(OllamaInstall, string, string) (OllamaProcess, bool, error) {
	return nil, false, errors.New("launching is disabled")
}
func (noLauncher) StopExternal(OllamaInstall) error { return errors.New("stopping is disabled") }

// NoOllamaLauncher returns a launcher that never finds or starts Ollama.
// Test mains of packages that create services install it via
// DefaultOllamaLauncher, so `go test` never starts the developer's Ollama.
func NoOllamaLauncher() OllamaLauncher { return noLauncher{} }

// DefaultOllamaLauncher builds the launcher of services created without
// Options.Launcher.
// STROM_OLLAMA_LAUNCH=off turns detection and starting off (test suites
// that run Strom binaries set it).
var DefaultOllamaLauncher = func() OllamaLauncher {
	if os.Getenv("STROM_OLLAMA_LAUNCH") == "off" {
		return noLauncher{}
	}
	return SystemLauncher{}
}

// ---------------------------------------------------------------- manager

// Errors of the Ollama manager.
var (
	ErrOllamaNotInstalled = errors.New("Ollama is not installed — get it from ollama.com")
	ErrOllamaNotLocal     = errors.New("Ollama’s address is not on this Mac, so Strom can’t start it")
	ErrOllamaOff          = errors.New("Ollama is turned off in Settings › Intelligence")
	ErrModelsOff          = errors.New("AI models are turned off in Settings › Intelligence")
	ErrOllamaNeedsConfirm = errors.New("Ollama was not started by Strom and may be used by other apps")
	ErrOllamaBusy         = errors.New("Ollama is starting — try again in a moment")
	errAutoOff            = errors.New("automatic start is off")
	errStoppedByUser      = errors.New("Ollama was stopped by the user")
	errRateLimited        = errors.New("an automatic start was tried less than 2 minutes ago")
	errGaveUp             = errors.New("automatic start failed repeatedly")
)

// OllamaStatus is the `ollama` object of /api/mind/models and status.
type OllamaStatus struct {
	// State: running | starting | installed (not running) | missing (not
	// installed or, for an address elsewhere, not reachable) | off (Ollama
	// or AI models turned off).
	State         string `json:"state"`
	Installed     bool   `json:"installed"`
	Running       bool   `json:"running"`
	Starting      bool   `json:"starting"`
	Stopping      bool   `json:"stopping"`
	App           string `json:"app,omitempty"`
	CLI           string `json:"cli,omitempty"`
	BaseURL       string `json:"baseURL"`
	Local         bool   `json:"local"` // address is loopback: Strom can start it
	AutoStart     bool   `json:"autoStart"`
	StopOnQuit    bool   `json:"stopOnQuit"`
	OwnedByStrom  bool   `json:"ownedByStrom"` // this Strom started the running Ollama
	StoppedByUser bool   `json:"stoppedByUser"`
	LastError     string `json:"lastError,omitempty"`
	LastAttempt   int64  `json:"lastAttempt,omitempty"` // ms
	Attempts      int    `json:"attempts"`
	StartedBy     string `json:"startedBy,omitempty"` // mind | model | manual
	Via           string `json:"via,omitempty"`       // app | serve
	Log           string `json:"log,omitempty"`
	// OnQuit says what happens to this Ollama when Strom quits: "stop"
	// (Strom started it and the setting is on) or "leave" (anything else);
	// empty while Ollama is not running. OnQuitNote is the plain-English
	// reason for the UI.
	OnQuit     string `json:"onQuit,omitempty"`
	OnQuitNote string `json:"onQuitNote,omitempty"`
}

type ollamaManager struct {
	s *Service
	l OllamaLauncher

	readyTimeout time.Duration // how long a start may take (20 s)
	pollEvery    time.Duration
	minInterval  time.Duration // between automatic attempts (2 min)
	maxAutoFails int           // automatic attempts stop after this many failures in a row
	stopWait     time.Duration // SIGTERM → SIGKILL (5 s)

	initOnce sync.Once

	mu            sync.Mutex
	starting      bool
	stopping      bool
	done          chan struct{}
	lastAttempt   time.Time
	lastErr       string
	fails         int
	attempts      int
	by            string
	via           string
	proc          OllamaProcess
	startedApp    bool
	stoppedByUser bool
}

func newOllamaManager(s *Service, l OllamaLauncher) *ollamaManager {
	return &ollamaManager{s: s, l: l, readyTimeout: 20 * time.Second, pollEvery: 250 * time.Millisecond,
		minInterval: 2 * time.Minute, maxAutoFails: 3, stopWait: 5 * time.Second}
}

func (m *ollamaManager) logPath() string { return filepath.Join(m.s.dir, "ollama-serve.log") }

// probe reports whether Ollama answers /api/tags at baseURL (no retry).
func (m *ollamaManager) probe(baseURL string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(baseURL, "/")+"/api/tags", nil)
	if err != nil {
		return false
	}
	resp, err := m.s.client.Do(req)
	if err != nil {
		return false
	}
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func (m *ollamaManager) procAlive() bool {
	if m.proc == nil {
		return false
	}
	select {
	case <-m.proc.Exited():
		return false
	default:
		return true
	}
}

// gate checks the settings that apply to every start.
func (m *ollamaManager) gate(set Settings) error {
	pc := set.Providers[ProvOllama]
	switch {
	case !set.UseModels:
		return ErrModelsOff
	case !pc.Enabled:
		return ErrOllamaOff
	case !isLoopbackURL(pc.BaseURL):
		return ErrOllamaNotLocal
	}
	return nil
}

// start begins a start attempt (or joins the running one) and returns a
// channel closed when it has finished. manual = the user asked.
func (m *ollamaManager) start(manual bool, reason string) (<-chan struct{}, error) {
	set := m.s.Settings()
	if err := m.gate(set); err != nil {
		return nil, err
	}
	if !manual && !set.AutoStartOllama {
		return nil, errAutoOff
	}
	m.mu.Lock()
	if m.starting {
		ch := m.done
		m.mu.Unlock()
		return ch, nil
	}
	if m.stopping {
		m.mu.Unlock()
		return nil, ErrOllamaBusy
	}
	now := m.s.now()
	if !manual {
		switch {
		case m.stoppedByUser:
			m.mu.Unlock()
			return nil, errStoppedByUser
		case !m.lastAttempt.IsZero() && now.Sub(m.lastAttempt) < m.minInterval:
			m.mu.Unlock()
			return nil, errRateLimited
		case m.fails >= m.maxAutoFails:
			m.mu.Unlock()
			return nil, errGaveUp
		}
	}
	inst := m.l.Detect()
	if !inst.Installed() {
		m.mu.Unlock()
		return nil, ErrOllamaNotInstalled
	}
	if manual {
		m.stoppedByUser = false
		m.fails = 0
	}
	m.starting = true
	m.done = make(chan struct{})
	m.lastAttempt = now
	m.attempts++
	m.by = reason
	ch := m.done
	m.mu.Unlock()
	m.emit()
	baseURL := set.Providers[ProvOllama].BaseURL
	safego.Go("ai.ollama", func() { m.run(inst, baseURL, ch) })
	return ch, nil
}

func (m *ollamaManager) run(inst OllamaInstall, baseURL string, done chan struct{}) {
	if m.probe(baseURL) { // somebody else started it meanwhile
		m.finish(nil, nil, false, done)
		return
	}
	proc, viaApp, err := m.l.Launch(inst, ollamaHost(baseURL), m.logPath())
	if err != nil {
		m.finish(err, nil, viaApp, done)
		return
	}
	var exited <-chan struct{}
	if proc != nil {
		exited = proc.Exited()
	}
	deadline := time.Now().Add(m.readyTimeout)
	t := time.NewTicker(m.pollEvery)
	defer t.Stop()
	for {
		select {
		case <-exited:
			if m.probe(baseURL) { // e.g. a second server lost the port race to the first
				m.finish(nil, nil, viaApp, done)
				return
			}
			msg := "ollama serve stopped right after starting"
			if e := proc.Err(); e != nil {
				msg += " (" + e.Error() + ")"
			}
			m.finish(fmt.Errorf("%s — see %s", msg, m.logPath()), nil, viaApp, done)
			return
		case <-t.C:
			if m.probe(baseURL) {
				m.finish(nil, proc, viaApp, done)
				return
			}
			if time.Now().After(deadline) {
				m.finish(fmt.Errorf("Ollama did not answer at %s within %d s", baseURL, int(m.readyTimeout/time.Second)), proc, viaApp, done)
				return
			}
		}
	}
}

func (m *ollamaManager) finish(err error, proc OllamaProcess, viaApp bool, done chan struct{}) {
	m.mu.Lock()
	m.starting = false
	if err != nil {
		m.lastErr = err.Error()
		m.fails++
	} else {
		m.lastErr = ""
		m.fails = 0
	}
	if proc != nil {
		m.proc, m.via, m.startedApp = proc, "serve", false
	} else if viaApp && err == nil {
		m.startedApp, m.via = true, "app"
	}
	close(done)
	m.mu.Unlock()
	m.s.InvalidateHealth()
	m.emit()
}

// ensureOnce is the "Mind starts" trigger: once per service, start
// Ollama when it does not answer.
func (m *ollamaManager) ensureOnce(reason string) {
	m.initOnce.Do(func() {
		set := m.s.Settings()
		if m.gate(set) != nil || !set.AutoStartOllama {
			return
		}
		if !m.probe(set.Providers[ProvOllama].BaseURL) {
			m.start(false, reason)
		}
	})
}

// wait blocks until ch is closed, ctx ends or the ready timeout passes.
func (m *ollamaManager) wait(ctx context.Context, ch <-chan struct{}) bool {
	if ch == nil {
		return false
	}
	t := time.NewTimer(m.readyTimeout + time.Second)
	defer t.Stop()
	select {
	case <-ch:
		return true
	case <-ctx.Done():
	case <-t.C:
	}
	return false
}

// waitIfStarting lets a model call wait for a start in progress.
func (m *ollamaManager) waitIfStarting(ctx context.Context) {
	m.mu.Lock()
	var ch chan struct{}
	if m.starting {
		ch = m.done
	}
	m.mu.Unlock()
	m.wait(ctx, ch)
}

// ok reports whether the last attempt succeeded.
func (m *ollamaManager) ok() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lastErr == ""
}

// Stop stops Ollama. An Ollama this Strom did not start needs confirm
// (it may be used by other apps). Afterwards automatic starts are off
// until the user starts it again or Strom is relaunched.
func (m *ollamaManager) Stop(confirm bool) error {
	set := m.s.Settings()
	baseURL := set.Providers[ProvOllama].BaseURL
	m.mu.Lock()
	if m.starting || m.stopping {
		m.mu.Unlock()
		return ErrOllamaBusy
	}
	owned := m.procAlive()
	startedApp := m.startedApp
	proc := m.proc
	running := owned || m.probe(baseURL)
	if running && !owned && !startedApp && !confirm {
		m.mu.Unlock()
		return ErrOllamaNeedsConfirm
	}
	m.stoppedByUser = true
	m.stopping = true
	m.mu.Unlock()
	m.emit()
	var err error
	switch {
	case owned:
		err = m.stopProc(proc)
	case running:
		err = m.l.StopExternal(m.l.Detect())
		if !m.waitDown(baseURL) {
			if err == nil {
				err = errors.New("Ollama is still running — Strom only stops an Ollama it started; quit it where it was started (its menu bar icon or terminal)")
			}
		} else {
			err = nil
		}
	}
	m.mu.Lock()
	m.stopping = false
	if err == nil {
		m.proc, m.startedApp, m.via = nil, false, ""
	}
	m.mu.Unlock()
	m.s.InvalidateHealth()
	m.emit()
	return err
}

func (m *ollamaManager) waitDown(baseURL string) bool {
	end := time.Now().Add(m.stopWait)
	for {
		if !m.probe(baseURL) {
			return true
		}
		if time.Now().After(end) {
			return false
		}
		time.Sleep(m.pollEvery)
	}
}

// stopProc: SIGTERM to the process group, SIGKILL after stopWait.
func (m *ollamaManager) stopProc(p OllamaProcess) error {
	p.Signal(false)
	select {
	case <-p.Exited():
		return nil
	case <-time.After(m.stopWait):
	}
	p.Signal(true)
	select {
	case <-p.Exited():
		return nil
	case <-time.After(2 * time.Second):
		return fmt.Errorf("ollama serve (pid %d) did not stop", p.Pid())
	}
}

// onQuit stops an Ollama this Strom started when stopOllamaOnQuit is on.
func (m *ollamaManager) onQuit() {
	if !m.s.Settings().StopOllamaOnQuit {
		return
	}
	m.mu.Lock()
	proc, alive, app := m.proc, m.procAlive(), m.startedApp
	m.mu.Unlock()
	switch {
	case alive:
		m.stopProc(proc)
	case app:
		m.l.StopExternal(OllamaInstall{App: "Ollama"})
	}
}

// Status reports the manager's view; running comes from the health check.
func (m *ollamaManager) Status(set Settings, running bool) OllamaStatus {
	pc := set.Providers[ProvOllama]
	inst := m.l.Detect()
	m.mu.Lock()
	defer m.mu.Unlock()
	st := OllamaStatus{Installed: inst.Installed() || running, Running: running, Starting: m.starting, Stopping: m.stopping,
		App: inst.App, CLI: inst.CLI, BaseURL: pc.BaseURL, Local: isLoopbackURL(pc.BaseURL),
		AutoStart: set.AutoStartOllama, StopOnQuit: set.StopOllamaOnQuit, StoppedByUser: m.stoppedByUser,
		LastError: m.lastErr, Attempts: m.attempts, StartedBy: m.by, Via: m.via}
	st.OwnedByStrom = running && (m.procAlive() || m.startedApp)
	switch {
	case !running:
	case st.OwnedByStrom && set.StopOllamaOnQuit:
		st.OnQuit, st.OnQuitNote = "stop", "Strom started this Ollama and stops it when Strom quits."
	case st.OwnedByStrom:
		st.OnQuit, st.OnQuitNote = "leave", "Strom started this Ollama and leaves it running when it quits (the setting is off)."
	default:
		st.OnQuit, st.OnQuitNote = "leave", "Ollama was not started by Strom, so it keeps running when Strom quits."
	}
	if !m.lastAttempt.IsZero() {
		st.LastAttempt = m.lastAttempt.UnixMilli()
	}
	if m.via == "serve" {
		st.Log = m.logPath()
	}
	switch {
	case !set.UseModels || !pc.Enabled:
		st.State = "off"
	case running:
		st.State = "running"
	case m.starting:
		st.State = "starting"
	case st.Installed && st.Local:
		st.State = "installed"
	default:
		st.State = "missing"
	}
	return st
}

func (m *ollamaManager) emit() {
	set := m.s.Settings()
	oh := m.s.ollamaHealthCached(context.Background(), set, true)
	running := oh.Running != nil && *oh.Running
	m.s.emit(map[string]any{"type": "mind", "what": "ollama", "ollama": m.Status(set, running)})
}

// ---------------------------------------------------------------- lazy start

// autoOllama is the Ollama provider for a loopback address: a call made
// while Ollama is starting waits for it (≤ 20 s); a call refused because
// Ollama is not running triggers an automatic start (rate limited) and is
// retried once when the start succeeds.
//
// A model the privacy gate let through as one on this Mac, and that no
// listing of the last minute showed as local, is listed first: Ollama may
// run it on its online service under a plain name (ollama cp). When
// Ollama does not answer that listing, nothing is sent until Ollama has
// been started (or the start in progress has finished) and listed again;
// this holds for every request, not only the one that starts Ollama.
type autoOllama struct {
	*Ollama
	m    *ollamaManager
	gate int // how the privacy gate judged the step (stepProvider)
}

const (
	gateUnknown = iota // not told: judged by what is known now
	gateLocal          // let through as running on this Mac
	gateCloud          // let through as leaving this Mac (a Cloud folder)
)

func (o *autoOllama) do(ctx context.Context, model string, f func() error) error {
	s := o.m.s
	o.m.waitIfStarting(ctx)
	// what the privacy gate decided: a step it judged as on this Mac must
	// not reach a model a listing has since reported as remote
	gatedLocal := o.gate == gateLocal
	if o.gate == gateUnknown {
		gatedLocal = !isCloudModelName(model) && !s.isRemoteModel(model)
	}
	if gatedLocal && (isCloudModelName(model) || s.isRemoteModel(model)) {
		return ErrOllamaRemote
	}
	started := false
	if gatedLocal && !s.listedLocal(model) {
		set := s.Settings()
		if !s.listOllama(ctx, set) {
			// Ollama did not answer: start it, or wait for the start in
			// progress, and list the new Ollama before anything is sent
			if ch, serr := o.m.start(false, "model"); serr == nil && o.m.wait(ctx, ch) && o.m.ok() {
				started = true
				s.ollamaHealthCached(ctx, set, true)
			}
		}
		if s.isRemoteModel(model) {
			return ErrOllamaRemote
		}
	}
	err := f()
	if err == nil || !isConnRefused(err) || ctx.Err() != nil || started {
		return err
	}
	ch, serr := o.m.start(false, "model")
	if serr != nil || !o.m.wait(ctx, ch) || !o.m.ok() {
		return err
	}
	// Ollama was not running, so no listing could tell before whether it
	// runs this model on its online service: ask now, before the retry
	if gatedLocal {
		s.ollamaHealthCached(ctx, s.Settings(), true)
		if s.isRemoteModel(model) {
			return ErrOllamaRemote
		}
	}
	return f()
}

// ErrOllamaRemote: a request was let through as one on this Mac, and the
// Ollama started for it lists the model as running on its online service.
var ErrOllamaRemote = fmt.Errorf("%w: Ollama runs this model on its online service", ErrPrivacy)

func (o *autoOllama) Chat(ctx context.Context, req ChatRequest) (ChatResponse, error) {
	var r ChatResponse
	err := o.do(ctx, req.Model, func() (e error) { r, e = o.Ollama.Chat(ctx, req); return })
	return r, err
}

func (o *autoOllama) Embed(ctx context.Context, model string, texts []string) ([][]float32, Usage, error) {
	var v [][]float32
	var u Usage
	err := o.do(ctx, model, func() (e error) { v, u, e = o.Ollama.Embed(ctx, model, texts); return })
	return v, u, err
}

// isConnRefused: nothing listens at the address (Ollama not running).
func isConnRefused(err error) bool {
	return errors.Is(err, syscall.ECONNREFUSED) || strings.Contains(err.Error(), "connection refused")
}

// ---------------------------------------------------------------- Service API

// StartOllama starts Ollama on the user's request (POST
// /api/mind/ollama/start). It returns at once; the status says
// "starting" until Ollama answers or the attempt fails.
func (s *Service) StartOllama() error {
	_, err := s.ollama.start(true, "manual")
	return err
}

// StopOllama stops Ollama on the user's request (POST
// /api/mind/ollama/stop); see ollamaManager.Stop.
func (s *Service) StopOllama(confirm bool) error { return s.ollama.Stop(confirm) }

// OllamaState returns the current Ollama status (fresh health check).
func (s *Service) OllamaState() OllamaStatus {
	set := s.Settings()
	oh := s.ollamaHealthCached(context.Background(), set, true)
	return s.ollama.Status(set, oh.Running != nil && *oh.Running)
}

// AutoStartOllama is Mind's start trigger (asynchronous, once).
func (s *Service) AutoStartOllama() {
	if !ModelsAllowed() {
		return
	}
	safego.Detached("ai.ollama.start", func() { s.ollama.ensureOnce("mind") })
}
