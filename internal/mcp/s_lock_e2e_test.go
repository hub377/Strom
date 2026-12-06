package mcp

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"strom/internal/cli"
	"strom/internal/store"
)

func waitFor(t *testing.T, what string, d time.Duration, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timeout: %s", what)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func pidAlive(pid int) bool { return syscall.Kill(pid, 0) == nil }

// AD-2 end to end: --mcp starts a headless engine (instance.json "headless");
// the Strom app starting on the same data folder takes it over (the headless
// engine exits, the MCP server reconnects to the app's engine); a second
// --mcp never starts another engine.
func TestE2EHandoverToApp(t *testing.T) {
	bin := stromBinary(t)
	home, cfg := testHome(t)
	env := e2eEnv(home, cfg)
	p := startMCP(t, bin, env, "--test")
	p.call("initialize", map[string]any{"protocolVersion": "2024-11-05", "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "e2e", "version": "1"}})
	if _, isErr, text := p.tool("strom_list", map[string]any{}); isErr {
		t.Fatalf("strom_list: %s", text)
	}
	if _, isErr, text := p.tool("strom_passages", map[string]any{"question": "contract"}); isErr {
		t.Fatalf("strom_passages: %s", text)
	}
	head, err := cli.Read(cfg)
	if err != nil || !head.Headless || head.V != cli.InstanceVersion || store.LockOwner(cfg) != head.PID {
		t.Fatalf("headless instance %+v %v (lock owner %d)", head, err, store.LockOwner(cfg))
	}

	// a second agent uses the same engine
	p2 := startMCP(t, bin, env, "--test")
	p2.call("initialize", map[string]any{"protocolVersion": "2024-11-05", "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "e2e2", "version": "1"}})
	if _, isErr, text := p2.tool("strom_list", map[string]any{}); isErr {
		t.Fatalf("second agent: %s", text)
	}
	if inst, _ := cli.Read(cfg); inst.PID != head.PID {
		t.Fatalf("a second engine was started: %+v", inst)
	}
	p2.closeAndWait()

	// the app's engine starts (here as a --no-browser server: not headless)
	app := exec.Command(bin, "--test", "--no-browser")
	app.Env = env
	out, _ := app.StdoutPipe()
	app.Stderr = os.Stderr
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Process.Kill(); app.Wait() })
	sc := bufio.NewScanner(out)
	if !sc.Scan() || !strings.HasPrefix(sc.Text(), "STROM_URL=") {
		t.Fatalf("app engine did not start: %q", sc.Text())
	}
	go io.Copy(io.Discard, out)
	waitFor(t, "headless engine exits", 10*time.Second, func() bool { return !pidAlive(head.PID) })
	inst, err := cli.Read(cfg)
	if err != nil || inst.PID != app.Process.Pid || inst.Headless || store.LockOwner(cfg) != app.Process.Pid {
		t.Fatalf("after handover: %+v %v", inst, err)
	}
	// the agent goes on, through the app's engine: first with a POST that
	// carries no idempotency key (ask, passages, chat), which must not keep
	// using the engine that is gone
	if _, isErr, text := p.tool("strom_passages", map[string]any{"question": "contract"}); isErr {
		t.Fatalf("strom_passages after handover: %s", text)
	}
	if _, isErr, text := p.tool("strom_list", map[string]any{}); isErr {
		t.Fatalf("strom_list after handover: %s", text)
	}
	if code := p.closeAndWait(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	if !pidAlive(app.Process.Pid) {
		t.Fatal("the app's engine must keep running when the agent leaves")
	}
}

// A headless engine goes away with the MCP server even when that is killed
// (its stdin pipe closes), and gives the data folder free.
func TestE2EHeadlessExitsWhenAgentKilled(t *testing.T) {
	bin := stromBinary(t)
	home, cfg := testHome(t)
	env := e2eEnv(home, cfg)
	p := startMCP(t, bin, env, "--test")
	p.call("initialize", map[string]any{"protocolVersion": "2024-11-05", "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "e2e", "version": "1"}})
	if _, isErr, text := p.tool("strom_list", map[string]any{}); isErr {
		t.Fatalf("strom_list: %s", text)
	}
	head, err := cli.Read(cfg)
	if err != nil {
		t.Fatal(err)
	}
	p.cmd.Process.Kill()
	waitFor(t, "headless engine exits after its agent was killed", 10*time.Second, func() bool { return !pidAlive(head.PID) })
	waitFor(t, "lock released", 5*time.Second, func() bool { return !store.LockHeld(cfg) })
}
