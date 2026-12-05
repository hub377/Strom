package execx

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// script writes an executable /bin/sh script and returns its path.
func script(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "s.sh")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

// gone reports whether pid no longer runs (a zombie counts as gone).
func gone(pid int) bool {
	if err := syscall.Kill(pid, 0); err != nil {
		return true
	}
	if b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat"); err == nil {
		if i := bytes.LastIndexByte(b, ')'); i > 0 && i+2 < len(b) && b[i+2] == 'Z' {
			return true
		}
	}
	return false
}

func TestTimeoutKillsProcessGroup(t *testing.T) {
	pidf := filepath.Join(t.TempDir(), "pids")
	// A grandchild in the background, then the script waits forever.
	s := script(t, "sleep 60 &\necho $! > "+pidf+"\nsleep 60\n")
	start := time.Now()
	res, err := Run(context.Background(), Spec{Name: s, Timeout: 300 * time.Millisecond})
	var te *TimeoutError
	if !errors.As(err, &te) || !res.TimedOut || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want a timeout, got %v %+v", err, res)
	}
	if time.Since(start) > 5*time.Second {
		t.Fatalf("took %s", time.Since(start))
	}
	b, err := os.ReadFile(pidf)
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	for i := 0; i < 100 && !gone(pid); i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if pid <= 0 || !gone(pid) {
		t.Fatalf("grandchild %d survived the timeout", pid)
	}
}

func TestContextCancelKillsProcessGroup(t *testing.T) {
	pidf := filepath.Join(t.TempDir(), "pids")
	s := script(t, "sleep 60 &\necho $! > "+pidf+"\nsleep 60\n")
	ctx, cancel := context.WithCancel(context.Background())
	cmd, err := Command(ctx, Spec{Name: s})
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if pgid, _ := syscall.Getpgid(cmd.Process.Pid); pgid != cmd.Process.Pid {
		t.Errorf("not in its own process group: pgid %d pid %d", pgid, cmd.Process.Pid)
	}
	var pid int
	for i := 0; i < 200 && pid == 0; i++ {
		b, _ := os.ReadFile(pidf)
		pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	cmd.Wait()
	for i := 0; i < 100 && !gone(pid); i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if pid == 0 || !gone(pid) {
		t.Fatalf("grandchild %d survived the cancel", pid)
	}
}

func TestOutputCap(t *testing.T) {
	s := script(t, "head -c 100000 /dev/zero\nhead -c 5000 /dev/zero >&2\n")
	res, err := Run(context.Background(), Spec{Name: s, MaxStdout: 1000, MaxStderr: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Stdout) != 1000 || !res.StdoutTruncated || len(res.Stderr) != 10 || !res.StderrTruncated {
		t.Fatalf("stdout %d %v stderr %d %v", len(res.Stdout), res.StdoutTruncated, len(res.Stderr), res.StderrTruncated)
	}
	res, _ = Run(context.Background(), Spec{Name: s})
	if len(res.Stdout) != 100000 || res.StdoutTruncated {
		t.Fatalf("default cap: %d %v", len(res.Stdout), res.StdoutTruncated)
	}
}

func TestMinimalEnv(t *testing.T) {
	t.Setenv("STROM_TEST_API_KEY", "sk-should-not-leak")
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-should-not-leak")
	t.Setenv("PATH", "/nonexistent:"+os.Getenv("PATH"))
	t.Setenv("HOME", "/home/person-a")
	t.Setenv("OLLAMA_MODELS", "/models")
	env, err := Output(context.Background(), Spec{Name: "env", Env: []string{"EXTRA=1"}})
	if err != nil {
		t.Fatal(err)
	}
	got := "\n" + string(env)
	for _, bad := range []string{"sk-should-not-leak", "sk-ant-should-not-leak", "/nonexistent", "OLLAMA_MODELS"} {
		if strings.Contains(got, bad) {
			t.Errorf("child environment contains %q:%s", bad, got)
		}
	}
	for _, want := range []string{"\nPATH=" + DefaultPATH + "\n", "\nHOME=/home/person-a\n", "\nEXTRA=1\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("child environment lacks %q:%s", want, got)
		}
	}
	env, _ = Output(context.Background(), Spec{Name: "env", Inherit: []string{"OLLAMA_*"}, Env: []string{"HOME=/elsewhere"}})
	if !strings.Contains(string(env), "OLLAMA_MODELS=/models") || !strings.Contains(string(env), "HOME=/elsewhere") ||
		strings.Contains(string(env), "HOME=/home/person-a") {
		t.Errorf("inherit/override: %s", env)
	}
	if n := strings.Count("\n"+strings.Join(MinimalEnv("PATH=/x"), "\n"), "\nPATH="); n != 1 {
		t.Errorf("PATH appears %d times", n)
	}
}

func TestNoPathLookup(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, "strom-fake-tool")
	os.WriteFile(fake, []byte("#!/bin/sh\necho ran\n"), 0o755)
	t.Setenv("PATH", dir)
	if _, err := Run(context.Background(), Spec{Name: "strom-fake-tool"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("a tool in $PATH only was run: %v", err)
	}
	if _, err := Tool("strom-fake-tool"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Tool searched $PATH: %v", err)
	}
	// System tools are found with an empty or hostile PATH.
	t.Setenv("PATH", "")
	p, err := Tool("sh")
	if err != nil || !filepath.IsAbs(p) {
		t.Errorf("sh: %q %v", p, err)
	}
	// Relative paths are refused; absolute ones run.
	for _, bad := range []string{"./strom-fake-tool", "bin/sh", ""} {
		if _, err := Run(context.Background(), Spec{Name: bad, Dir: dir}); err == nil {
			t.Errorf("%q ran", bad)
		}
	}
	out, err := Output(context.Background(), Spec{Name: fake})
	if err != nil || strings.TrimSpace(string(out)) != "ran" {
		t.Errorf("absolute: %q %v", out, err)
	}
	// Find searches only the folders it is given.
	if p, err := Find("strom-fake-tool", dir); err != nil || p != fake {
		t.Errorf("Find: %q %v", p, err)
	}
}

// A secret given on stdin or in the child's environment never shows up in
// its argv (/proc/<pid>/cmdline; G1-07, G2-03).
func TestSecretNotInArgv(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("reads /proc")
	}
	const secret = "sk-ant-examplecorp-0000-secret"
	dir := t.TempDir()
	ready := filepath.Join(dir, "ready")
	got := filepath.Join(dir, "got")
	// Reads the secret from stdin, records stdin + env, then waits.
	s := script(t, `read line
printf '%s|%s' "$line" "$STROM_CHILD_TOKEN" > `+got+`
touch `+ready+`
sleep 30
`)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd, err := Command(ctx, Spec{Name: s, Args: []string{"--provider", "anthropic"},
		Stdin: strings.NewReader(secret + "\n"), Env: []string{"STROM_CHILD_TOKEN=" + secret}})
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Wait()
	defer cancel()
	for i := 0; i < 300; i++ {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if b, _ := os.ReadFile(got); string(b) != secret+"|"+secret {
		t.Fatalf("child did not get the secret: %q", b)
	}
	cmdline, err := os.ReadFile("/proc/" + strconv.Itoa(cmd.Process.Pid) + "/cmdline")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(cmdline, []byte("anthropic")) {
		t.Fatalf("unexpected cmdline %q", cmdline)
	}
	if bytes.Contains(cmdline, []byte(secret)) {
		t.Errorf("secret in argv: %q", cmdline)
	}
	// Nor in the argv of any other process of this test.
	procs, _ := filepath.Glob("/proc/[0-9]*/cmdline")
	for _, p := range procs {
		if b, err := os.ReadFile(p); err == nil && bytes.Contains(b, []byte(secret)) {
			t.Errorf("secret in %s: %q", p, b)
		}
	}
}

func TestRunExitAndStdin(t *testing.T) {
	s := script(t, "cat\necho oops >&2\nexit 3\n")
	res, err := Run(context.Background(), Spec{Name: s, Stdin: strings.NewReader("hello")})
	if err == nil || res.ExitCode != 3 || string(res.Stdout) != "hello" || strings.TrimSpace(string(res.Stderr)) != "oops" {
		t.Fatalf("%v %+v", err, res)
	}
	if _, err := Output(context.Background(), Spec{Name: s}); err == nil || !strings.Contains(err.Error(), "oops") {
		t.Errorf("Output error lacks stderr: %v", err)
	}
	// No shell: arguments arrive verbatim.
	echo := script(t, `printf '%s\n' "$@"`)
	out, _ := Output(context.Background(), Spec{Name: echo, Args: []string{"$(id)", "a b", "`x`;y"}})
	if string(out) != "$(id)\na b\n`x`;y\n" {
		t.Errorf("args were interpreted: %q", out)
	}
}

func TestDetachedSurvivesContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cmd, err := Command(ctx, Spec{Name: "sleep", Args: []string{"30"}, Detached: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	cancel()
	time.Sleep(100 * time.Millisecond)
	if gone(cmd.Process.Pid) {
		t.Error("a detached child was killed with the context")
	}
	if pgid, _ := syscall.Getpgid(cmd.Process.Pid); pgid != cmd.Process.Pid {
		t.Errorf("detached child not in its own group")
	}
	syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	cmd.Wait()
}

func TestVerifyOwned(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "tool")
	os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755)
	if err := VerifyOwned(p); err != nil {
		t.Fatalf("own tool: %v", err)
	}
	os.Chmod(p, 0o757)
	if err := VerifyOwned(p); err == nil {
		t.Error("world-writable tool accepted")
	}
	os.Chmod(p, 0o755)
	os.Chmod(dir, 0o777)
	defer os.Chmod(dir, 0o700)
	if err := VerifyOwned(p); err == nil {
		t.Error("tool in a world-writable folder accepted")
	}
	if err := VerifyOwned("tool"); err == nil {
		t.Error("relative path accepted")
	}
	os.Chmod(dir, 0o700)
	os.Chmod(p, 0o644)
	if err := VerifyOwned(p); err == nil {
		t.Error("non-executable accepted")
	}
}
