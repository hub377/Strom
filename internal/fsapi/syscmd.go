package fsapi

// Shared runner for the macOS system commands of DESIGN §15.3 (diskutil,
// open, brctl). Tests inject a fake runner with setSysRunner, so no real
// command is ever executed by the test suite; in --test mode without an
// injected runner the commands are logged no-ops.

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"

	"strom/internal/execx"
)

// sysGOOS is the OS the system commands target (tests may override it).
var sysGOOS = runtime.GOOS

// SysRunner runs a system command with a timeout and optional standard
// input and returns its combined output.
type SysRunner func(ctx context.Context, timeout time.Duration, stdin []byte, name string, args ...string) ([]byte, error)

type sysRunnerBox struct{ run SysRunner }

// setSysRunner installs a fake runner for this API (tests). It bypasses the
// --test no-op and the darwin check so the invocation can be asserted.
func (a *API) setSysRunner(r SysRunner) {
	a.State("sysRunner", func() any { return &sysRunnerBox{} }).(*sysRunnerBox).run = r
}

func (a *API) injectedSysRunner() SysRunner {
	if v, ok := a.lookupState("sysRunner"); ok {
		return v.(*sysRunnerBox).run
	}
	return nil
}

// execRunner runs the real command (internal/execx).
func execRunner(ctx context.Context, timeout time.Duration, stdin []byte, name string, args ...string) ([]byte, error) {
	s := execx.Spec{Name: name, Args: args, Timeout: timeout}
	if stdin != nil {
		s.Stdin = bytes.NewReader(stdin)
	}
	res, err := execx.Run(ctx, s)
	var te *execx.TimeoutError
	if errors.As(err, &te) || errors.Is(err, context.DeadlineExceeded) {
		return res.Combined(), errors.New("timed out after " + timeout.String())
	}
	return res.Combined(), err
}

// errSysUnsupported is returned (501) when a command exists only on macOS.
var errSysUnsupported = &httpError{http.StatusNotImplemented, "This is only available on macOS"}

// runSys runs a system command for feature kind. It returns (noop, error):
// noop is true when the command was only logged (--test mode).
func (a *API) runSys(ctx context.Context, kind string, timeout time.Duration, name string, args ...string) (bool, error) {
	return a.runSysInput(ctx, kind, timeout, nil, name, args...)
}

// runSysInput is runSys with standard input (secrets go there, never into
// argv).
func (a *API) runSysInput(ctx context.Context, kind string, timeout time.Duration, stdin []byte, name string, args ...string) (bool, error) {
	if r := a.injectedSysRunner(); r != nil {
		out, err := r(ctx, timeout, stdin, name, args...)
		return false, sysError(kind, out, err)
	}
	if a.actTestMode() {
		appLog("[test] %s: %s %s (no-op)", kind, name, strings.Join(redactArgs(args), " "))
		return true, nil
	}
	if sysGOOS != "darwin" {
		return false, errSysUnsupported
	}
	out, err := execRunner(ctx, timeout, stdin, name, args...)
	return false, sysError(kind, out, err)
}

func sysError(kind string, out []byte, err error) error {
	if err == nil {
		return nil
	}
	msg := strings.TrimSpace(string(out))
	if len(msg) > 500 {
		msg = msg[:500] + "…"
	}
	if msg == "" {
		msg = err.Error()
	}
	return &httpError{http.StatusInternalServerError, kind + " failed: " + msg}
}

// redactArgs removes credentials from URL arguments before logging.
func redactArgs(args []string) []string {
	out := make([]string, len(args))
	for i, s := range args {
		out[i] = s
		if u, err := url.Parse(s); err == nil && u.User != nil {
			u.User = url.User("***")
			out[i] = u.String()
		}
	}
	return out
}
