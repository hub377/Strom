package main

import (
	"bufio"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"strom/internal/cli"
	"strom/internal/store"
)

// startEngine runs main() in a child on cfg and waits for its STROM_URL.
func startEngine(t *testing.T, cfg string, args ...string) (*exec.Cmd, io.WriteCloser) {
	t.Helper()
	cmd := runMainCmd(cfg, append([]string{"--test", "--port", "0"}, args...)...)
	stdin, _ := cmd.StdinPipe()
	stdout, _ := cmd.StdoutPipe()
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	got := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			if strings.HasPrefix(sc.Text(), "STROM_URL=") {
				got <- sc.Text()
				io.Copy(io.Discard, stdout)
				return
			}
		}
		got <- ""
	}()
	select {
	case l := <-got:
		if l == "" {
			t.Fatalf("engine %v exited before listening", args)
		}
	case <-time.After(20 * time.Second):
		t.Fatalf("engine %v did not start", args)
	}
	return cmd, stdin
}

func waitExit(t *testing.T, cmd *exec.Cmd, d time.Duration) (int, bool) {
	t.Helper()
	done := make(chan int, 1)
	go func() {
		ps, err := cmd.Process.Wait()
		if err != nil {
			done <- -1
			return
		}
		done <- ps.ExitCode()
	}()
	select {
	case code := <-done:
		return code, true
	case <-time.After(d):
		return -1, false
	}
}

func readInstance(t *testing.T, cfg string, pid int) cli.Instance {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if inst, err := cli.Read(cfg); err == nil && inst.PID == pid {
			return inst
		}
		if time.Now().After(deadline) {
			inst, err := cli.Read(cfg)
			t.Fatalf("instance.json of pid %d: %+v %v", pid, inst, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// AD-2: the engine holds strom.lock; a second engine on the same folder is
// refused (headless) or handed the folder over (headless owner); the lock
// is released when the owner exits.
func TestSecondEngineRefusedOrHandedOver(t *testing.T) {
	cfg := t.TempDir()
	work := t.TempDir()

	// 1. a headless engine (as --mcp starts it) owns the folder
	h, hIn := startEngine(t, cfg, "--headless", "--idle", "0", "--start", work)
	inst := readInstance(t, cfg, h.Process.Pid)
	if !inst.Headless || inst.V != cli.InstanceVersion {
		t.Fatalf("instance %+v", inst)
	}
	if !store.LockHeld(cfg) || store.LockOwner(cfg) != h.Process.Pid {
		t.Fatalf("lock not held by the engine (owner %d)", store.LockOwner(cfg))
	}

	// 2. a second headless engine is refused while the first lives
	h2 := runMainCmd(cfg, "--test", "--headless", "--port", "0", "--idle", "0")
	out, err := h2.CombinedOutput()
	if err == nil || h2.ProcessState.ExitCode() != 1 || !strings.Contains(string(out), "another Strom engine") {
		t.Fatalf("second headless engine: %v %q", err, out)
	}
	if inst2, _ := cli.Read(cfg); inst2.PID != h.Process.Pid {
		t.Fatalf("instance.json clobbered: %+v", inst2)
	}

	// 3. an engine with a "window" (here a --no-browser server) takes over:
	// POST /api/handover, the headless one saves, removes instance.json, exits
	srv, _ := startEngine(t, cfg, "--no-browser", "--start", work)
	if code, ok := waitExit(t, h, 10*time.Second); !ok || code != 0 {
		t.Fatalf("headless engine did not hand over: exit %d %v", code, ok)
	}
	inst = readInstance(t, cfg, srv.Process.Pid)
	if inst.Headless || store.LockOwner(cfg) != srv.Process.Pid {
		t.Fatalf("after handover: %+v owner %d", inst, store.LockOwner(cfg))
	}
	_ = hIn

	// 4. a headless engine never takes over from an engine with a window
	h3 := runMainCmd(cfg, "--test", "--headless", "--port", "0", "--idle", "0")
	if out, err := h3.CombinedOutput(); err == nil || !strings.Contains(string(out), "another Strom engine") {
		t.Fatalf("headless over a window engine: %v %q", err, out)
	}
	// and the server refuses a direct handover request
	c := &cli.Client{Inst: inst, HTTP: httpClient()}
	if err := c.Handover(); err == nil || !strings.Contains(err.Error(), "window") {
		t.Fatalf("handover of a window engine: %v", err)
	}

	// 5. SIGTERM: instance.json removed, lock released
	srv.Process.Signal(syscall.SIGTERM)
	if _, ok := waitExit(t, srv, 10*time.Second); !ok {
		t.Fatal("server did not exit")
	}
	if store.LockHeld(cfg) {
		t.Fatal("lock still held after exit")
	}
	if _, err := os.Stat(cli.Path(cfg)); !os.IsNotExist(err) {
		t.Fatalf("instance.json kept: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cfg, store.LockName)); err != nil {
		t.Fatal("lock file removed")
	}
}

// A headless engine exits when the agent's pipe (its stdin) closes, and
// even a killed engine leaves the lock free.
func TestHeadlessExitsWhenPipeClosesAndKillFreesLock(t *testing.T) {
	cfg := t.TempDir()
	h, hIn := startEngine(t, cfg, "--headless", "--idle", "0")
	hIn.Close()
	if _, ok := waitExit(t, h, 10*time.Second); !ok {
		t.Fatal("headless engine kept running after its pipe closed")
	}
	if store.LockHeld(cfg) {
		t.Fatal("lock held after exit")
	}
	h2, _ := startEngine(t, cfg, "--headless", "--idle", "0")
	h2.Process.Kill()
	waitExit(t, h2, 5*time.Second)
	if store.LockHeld(cfg) {
		t.Fatal("lock held after SIGKILL")
	}
	// a stale instance.json of the killed engine does not block the next one
	h3, _ := startEngine(t, cfg, "--no-browser")
	readInstance(t, cfg, h3.Process.Pid)
}

// The app (a window launch) while another window engine owns the folder:
// the owner opens the start folder, the app's engine prints STROM_ACTIVATED
// and exits 0 instead of running beside it.
func TestWindowLaunchActivatesTheOwner(t *testing.T) {
	cfg := t.TempDir()
	work := t.TempDir()
	srv, _ := startEngine(t, cfg, "--no-browser", "--start", work)
	readInstance(t, cfg, srv.Process.Pid)
	old := lockWait
	lockWait = 3 * time.Second
	defer func() { lockWait = old }()
	_, err := claimDataFolder(cfg, engineRole{window: true}, work, log.New(io.Discard, "", 0))
	if err != errActivated {
		t.Fatalf("window launch: %v", err)
	}
	_, err = claimDataFolder(cfg, engineRole{}, work, log.New(io.Discard, "", 0))
	if err == nil || !strings.Contains(err.Error(), "another Strom engine") {
		t.Fatalf("server launch: %v", err)
	}
}

func httpClient() *http.Client { return &http.Client{Timeout: 3 * time.Second} }
