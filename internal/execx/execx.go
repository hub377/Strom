// Package execx is the one place where the engine starts external processes
// (docs/PLAN.md AD-9; G1-05, G1-07, G2-03, H-13, A-11, B-11).
//
// Every child process gets:
//   - an absolute executable path: a bare tool name is looked up once in a
//     fixed list of system folders (Tool, Find), never through $PATH;
//   - a minimal environment (MinimalEnv): a short list of non-secret
//     variables from Strom's own environment plus a fixed PATH, never the
//     whole environment, so nothing Strom was started with (API keys,
//     tokens, STROM_* settings) leaks into tools by accident;
//   - its own process group, killed as a whole when the context ends or the
//     timeout passes, so no grandchild is left behind;
//   - bounded output capture (Run);
//   - an argv that is passed as is: nothing goes through a shell.
//
// Secrets never go into argv (other processes of the same user can read
// argv in `ps`): pass them on stdin (Spec.Stdin) or in that child's own
// environment (Spec.Env).
package execx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

// SystemDirs are the folders of the operating system's own tools.
var SystemDirs = []string{"/usr/bin", "/bin", "/usr/sbin", "/sbin"}

// LocalDirs are the folders of tools the user installed (Homebrew on Apple
// silicon, then Intel / manual installs). They are searched only where a
// caller asks for them (Find), after nothing else.
var LocalDirs = []string{"/opt/homebrew/bin", "/usr/local/bin"}

// DefaultPATH is the PATH of every child (tools that start tools of their
// own find the system ones).
const DefaultPATH = "/usr/bin:/bin:/usr/sbin:/sbin"

// DefaultTimeout bounds a Run without Spec.Timeout.
const DefaultTimeout = 30 * time.Second

// Default output caps of Run.
const (
	DefaultMaxStdout = 8 << 20
	DefaultMaxStderr = 64 << 10
)

// passEnv are the variables a child inherits from Strom's environment:
// who and where the user is, language and time zone, the temp folder, and
// (Linux) the desktop session a GUI app needs. None of them is a secret.
var passEnv = []string{
	"HOME", "USER", "LOGNAME", "SHELL", "TMPDIR",
	"LANG", "LANGUAGE", "LC_ALL", "LC_CTYPE", "LC_MESSAGES", "LC_COLLATE", "LC_NUMERIC", "LC_TIME", "LC_MONETARY",
	"TZ", "__CF_USER_TEXT_ENCODING",
	"DISPLAY", "WAYLAND_DISPLAY", "XDG_RUNTIME_DIR", "XAUTHORITY", "DBUS_SESSION_BUS_ADDRESS",
}

// ErrNotFound is returned when a tool is not in the searched folders.
var ErrNotFound = errors.New("executable not found")

// ---------------------------------------------------------------- tools

var (
	toolMu    sync.Mutex
	toolCache = map[string]string{}
)

// Tool returns the absolute path of the system tool name (looked up in
// SystemDirs once and then cached). An absolute name is returned as is
// when it is an executable file.
func Tool(name string) (string, error) {
	return find(name, SystemDirs)
}

// Find is Tool for tools that may also be installed by the user: dirs are
// searched in order (nil: SystemDirs, then LocalDirs). Never $PATH.
func Find(name string, dirs ...string) (string, error) {
	if dirs == nil {
		dirs = append(append([]string(nil), SystemDirs...), LocalDirs...)
	}
	return find(name, dirs)
}

func find(name string, dirs []string) (string, error) {
	if filepath.IsAbs(name) {
		if isExecutable(name) {
			return filepath.Clean(name), nil
		}
		return "", &exec.Error{Name: name, Err: ErrNotFound}
	}
	if name == "" || strings.ContainsRune(name, '/') {
		return "", &exec.Error{Name: name, Err: errors.New("not an absolute path or a plain tool name")}
	}
	key := strings.Join(dirs, ":") + "\x00" + name
	toolMu.Lock()
	p, ok := toolCache[key]
	toolMu.Unlock()
	if ok && isExecutable(p) {
		return p, nil
	}
	for _, d := range dirs {
		if !filepath.IsAbs(d) {
			continue
		}
		c := filepath.Join(d, name)
		if isExecutable(c) {
			toolMu.Lock()
			toolCache[key] = c // only hits are cached: a tool installed later is found
			toolMu.Unlock()
			return c, nil
		}
	}
	return "", &exec.Error{Name: name, Err: ErrNotFound}
}

func isExecutable(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&0o111 != 0
}

// VerifyOwned checks that p is an executable regular file owned by root or
// by the current user that no other user can replace: neither the file
// nor its folder is writable by everyone (used for programs Strom starts
// on its own, such as `ollama serve`).
func VerifyOwned(p string) error {
	if !filepath.IsAbs(p) {
		return fmt.Errorf("%s is not an absolute path", p)
	}
	fi, err := os.Stat(p)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() || fi.Mode().Perm()&0o111 == 0 {
		return fmt.Errorf("%s is not an executable file", p)
	}
	uid := os.Getuid()
	check := func(path string, fi os.FileInfo) error {
		if st, ok := fi.Sys().(*syscall.Stat_t); ok && st.Uid != 0 && int(st.Uid) != uid {
			return fmt.Errorf("%s is owned by another user", path)
		}
		if fi.Mode().Perm()&0o002 != 0 && fi.Mode()&os.ModeSticky == 0 {
			return fmt.Errorf("%s is writable by everyone", path)
		}
		return nil
	}
	if err := check(p, fi); err != nil {
		return err
	}
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		return err
	}
	dir := filepath.Dir(real)
	dfi, err := os.Stat(dir)
	if err != nil {
		return err
	}
	return check(dir, dfi)
}

// ---------------------------------------------------------------- env

// MinimalEnv returns the environment of a child: the passEnv variables of
// Strom's own environment, PATH=DefaultPATH, then extra ("KEY=VALUE",
// overriding earlier entries of the same name).
func MinimalEnv(extra ...string) []string {
	return buildEnv(nil, extra)
}

func buildEnv(inherit, extra []string) []string {
	env := make([]string, 0, len(passEnv)+len(extra)+4)
	set := func(kv string) {
		k, _, _ := strings.Cut(kv, "=")
		for i, e := range env {
			if ek, _, _ := strings.Cut(e, "="); ek == k {
				env[i] = kv
				return
			}
		}
		env = append(env, kv)
	}
	for _, k := range passEnv {
		if v, ok := os.LookupEnv(k); ok {
			set(k + "=" + v)
		}
	}
	if len(inherit) > 0 {
		for _, kv := range os.Environ() {
			k, _, _ := strings.Cut(kv, "=")
			for _, pat := range inherit {
				if pre, ok := strings.CutSuffix(pat, "*"); ok && pre != "" && strings.HasPrefix(k, pre) || k == pat {
					set(kv)
					break
				}
			}
		}
	}
	set("PATH=" + DefaultPATH)
	for _, kv := range extra {
		if strings.ContainsRune(kv, '=') {
			set(kv)
		}
	}
	return env
}

// ---------------------------------------------------------------- spec

// Spec describes one child process.
type Spec struct {
	// Name is an absolute path or a plain system tool name (Tool). A
	// relative path is refused.
	Name string
	Args []string
	// Argv0 replaces argv[0] (default: Name as given).
	Argv0 string
	Dir   string
	// Env is added to the minimal environment (and overrides it): the place
	// for a secret the child needs.
	Env []string
	// Inherit names further variables taken from Strom's environment
	// ("OLLAMA_HOST", or a prefix "OLLAMA_*").
	Inherit []string
	// ExactEnv, when non-nil, is the child's whole environment instead of
	// the minimal one. Only for starting Strom's own executable again.
	ExactEnv []string
	// Stdin is the child's standard input (nil: /dev/null). Secrets go here.
	Stdin io.Reader
	// Timeout bounds Run (0: DefaultTimeout; negative: only ctx). Command
	// ignores it: give it a context with a deadline.
	Timeout time.Duration
	// MaxStdout and MaxStderr cap what Run keeps (0: the defaults).
	MaxStdout, MaxStderr int
	// Stdout and Stderr, when set, receive the output instead of Run's
	// capture (the caller bounds them).
	Stdout, Stderr io.Writer
	// Detached starts the child in its own process group that is NOT killed
	// with the context (a service that may outlive Strom, e.g. `ollama
	// serve`); the caller signals the group itself.
	Detached bool
	// SameGroup keeps the child in Strom's process group (a terminal's
	// Ctrl-C reaches both). Only for Strom's own executable.
	SameGroup bool
}

func (s Spec) resolve() (string, error) {
	if s.Name == "" {
		return "", errors.New("execx: no executable")
	}
	return Tool(s.Name)
}

func (s Spec) env() []string {
	if s.ExactEnv != nil {
		return s.ExactEnv
	}
	return buildEnv(s.Inherit, s.Env)
}

// Command returns a prepared, not yet started command for s: absolute
// path, minimal environment, stdin /dev/null unless given, and (unless
// Detached or SameGroup) a process group that is killed with SIGKILL when
// ctx ends. Use it for streaming and long-running children; Run for the
// rest.
func Command(ctx context.Context, s Spec) (*exec.Cmd, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	path, err := s.resolve()
	if err != nil {
		return nil, err
	}
	var cmd *exec.Cmd
	if s.Detached {
		cmd = exec.Command(path, s.Args...)
	} else {
		cmd = exec.CommandContext(ctx, path, s.Args...)
	}
	cmd.Args[0] = s.Name
	if s.Argv0 != "" {
		cmd.Args[0] = s.Argv0
	}
	cmd.Dir = s.Dir
	cmd.Env = s.env()
	cmd.Stdin = s.Stdin
	cmd.Stdout, cmd.Stderr = s.Stdout, s.Stderr
	switch {
	case s.SameGroup:
	case s.Detached:
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	default:
		ProcessGroup(cmd)
	}
	return cmd, nil
}

// ProcessGroup makes cmd start in its own process group and kills the whole
// group when its context ends.
func ProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if err != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
	cmd.WaitDelay = 2 * time.Second
}

// ---------------------------------------------------------------- run

// Result is what Run captured.
type Result struct {
	Stdout, Stderr                   []byte
	StdoutTruncated, StderrTruncated bool
	// ExitCode is the exit status (-1: did not exit normally or not run).
	ExitCode int
	TimedOut bool
	State    *os.ProcessState
}

// Combined is stdout followed by stderr.
func (r Result) Combined() []byte {
	if len(r.Stderr) == 0 {
		return r.Stdout
	}
	return append(append([]byte(nil), r.Stdout...), r.Stderr...)
}

// TimeoutError reports a child killed because Spec.Timeout passed.
type TimeoutError struct {
	Name  string
	After time.Duration
}

func (e *TimeoutError) Error() string {
	return fmt.Sprintf("%s timed out after %s", filepath.Base(e.Name), e.After)
}

func (e *TimeoutError) Unwrap() error { return context.DeadlineExceeded }

// Run runs s to the end under ctx and s.Timeout and returns its output
// (capped). The error is the start error, a *TimeoutError, ctx's error,
// or the *exec.ExitError of a failed exit.
func Run(ctx context.Context, s Spec) (Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	res := Result{ExitCode: -1}
	timeout := s.Timeout
	if timeout == 0 {
		timeout = DefaultTimeout
	}
	var tctx context.Context
	var cancel context.CancelFunc
	if timeout > 0 {
		tctx, cancel = context.WithTimeout(ctx, timeout)
	} else {
		tctx, cancel = context.WithCancel(ctx)
	}
	defer cancel()
	s.Detached = false
	cmd, err := Command(tctx, s)
	if err != nil {
		return res, err
	}
	maxOut, maxErr := s.MaxStdout, s.MaxStderr
	if maxOut <= 0 {
		maxOut = DefaultMaxStdout
	}
	if maxErr <= 0 {
		maxErr = DefaultMaxStderr
	}
	out := &CapBuffer{Max: maxOut}
	errb := &CapBuffer{Max: maxErr}
	if cmd.Stdout == nil {
		cmd.Stdout = out
	}
	if cmd.Stderr == nil {
		cmd.Stderr = errb
	}
	err = cmd.Run()
	res.Stdout, res.Stderr = out.Bytes(), errb.Bytes()
	res.StdoutTruncated, res.StderrTruncated = out.Full, errb.Full
	res.State = cmd.ProcessState
	if cmd.ProcessState != nil {
		res.ExitCode = cmd.ProcessState.ExitCode()
	}
	if err != nil && ctx.Err() == nil && errors.Is(tctx.Err(), context.DeadlineExceeded) {
		res.TimedOut = true
		return res, &TimeoutError{Name: s.Name, After: timeout}
	}
	if err != nil && ctx.Err() != nil {
		return res, ctx.Err()
	}
	if errors.Is(err, exec.ErrWaitDelay) && cmd.ProcessState != nil && cmd.ProcessState.Success() {
		// The child exited fine; a background grandchild still held the
		// output pipe.
		err = nil
	}
	return res, err
}

// Output runs s and returns its stdout (like exec.Cmd.Output); a failed
// exit carries the stderr text in the error.
func Output(ctx context.Context, s Spec) ([]byte, error) {
	res, err := Run(ctx, s)
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if msg := strings.TrimSpace(string(res.Stderr)); msg != "" {
			return res.Stdout, &ExitError{ExitError: ee, Stderr: msg}
		}
	}
	return res.Stdout, err
}

// ExitError is an *exec.ExitError with the child's stderr text.
type ExitError struct {
	*exec.ExitError
	Stderr string
}

func (e *ExitError) Error() string { return e.ExitError.Error() + ": " + e.Stderr }
func (e *ExitError) Unwrap() error { return e.ExitError }

// CapBuffer is a buffer that silently stops growing at Max bytes and
// records that it did (Full). It does not embed bytes.Buffer on purpose:
// io.Copy would use the embedded ReadFrom and bypass the cap.
type CapBuffer struct {
	buf  bytes.Buffer
	Max  int
	Full bool
}

func (c *CapBuffer) Write(p []byte) (int, error) {
	if room := c.Max - c.buf.Len(); room < len(p) {
		c.Full = true
		if room > 0 {
			c.buf.Write(p[:room])
		}
		return len(p), nil
	}
	return c.buf.Write(p)
}

// Bytes returns the kept bytes.
func (c *CapBuffer) Bytes() []byte { return c.buf.Bytes() }

// String returns the kept bytes as a string.
func (c *CapBuffer) String() string { return c.buf.String() }

// Len is the number of kept bytes.
func (c *CapBuffer) Len() int { return c.buf.Len() }
