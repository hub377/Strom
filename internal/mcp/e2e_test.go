package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"strom/internal/cli"
)

// End-to-end: build strom-server, run a real server (--test) and talk to
// `strom-server --mcp` over its stdio.

var (
	buildOnce sync.Once
	buildBin  string
	buildErr  error
	buildDir  string
)

func stromBinary(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("builds the binary")
	}
	buildOnce.Do(func() {
		root, err := filepath.Abs(filepath.Join("..", ".."))
		if err != nil {
			buildErr = err
			return
		}
		if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
			buildErr = fmt.Errorf("module root not found: %v", err)
			return
		}
		goBin := filepath.Join(runtime.GOROOT(), "bin", "go")
		if _, err := os.Stat(goBin); err != nil {
			if goBin, err = exec.LookPath("go"); err != nil {
				buildErr = err
				return
			}
		}
		buildDir, buildErr = os.MkdirTemp("", "strom-mcp-e2e-")
		if buildErr != nil {
			return
		}
		buildBin = filepath.Join(buildDir, "strom-server")
		// agents exist only in an experimental build
		cmd := exec.Command(goBin, "build", "-ldflags", "-X strom/internal/fsapi.ExperimentalBuild=1", "-o", buildBin, ".")
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			buildErr = fmt.Errorf("go build: %v\n%s", err, out)
		}
	})
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	return buildBin
}

func TestMain(m *testing.M) {
	os.Setenv("STROM_OLLAMA_LAUNCH", "off")             // never start the developer's Ollama
	os.Setenv("STROM_OLLAMA_URL", "http://127.0.0.1:1") // nor ask one that is running
	code := m.Run()
	if buildDir != "" {
		os.RemoveAll(buildDir)
	}
	os.Exit(code)
}

func e2eEnv(home, cfg string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "HOME=") && !strings.HasPrefix(kv, "STROM_") {
			env = append(env, kv)
		}
	}
	return append(env, "STROM_OLLAMA_LAUNCH=off", "HOME="+home, "STROM_CONFIG="+cfg, "STROM_SETTINGS_FILE=1",
		"STROM_TRASH="+filepath.Join(filepath.Dir(cfg), "trash"), "XDG_CONFIG_HOME="+filepath.Join(home, ".config"))
}

// mcpProc is a running `strom-server --mcp`.
type mcpProc struct {
	t     *testing.T
	cmd   *exec.Cmd
	stdin io.WriteCloser
	out   *bufio.Scanner
	id    int
}

func startMCP(t *testing.T, bin string, env []string, extra ...string) *mcpProc {
	t.Helper()
	cmd := exec.Command(bin, append([]string{"--mcp"}, extra...)...)
	cmd.Env = env
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	p := &mcpProc{t: t, cmd: cmd, stdin: stdin, out: bufio.NewScanner(stdout)}
	p.out.Buffer(make([]byte, 1<<20), 16<<20)
	t.Cleanup(func() {
		stdin.Close()
		done := make(chan struct{})
		go func() { cmd.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			cmd.Process.Kill()
		}
	})
	return p
}

func (p *mcpProc) call(method string, params any) map[string]any {
	p.t.Helper()
	p.id++
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": p.id, "method": method, "params": params})
	if _, err := p.stdin.Write(append(b, '\n')); err != nil {
		p.t.Fatal(err)
	}
	type line struct {
		b  []byte
		ok bool
	}
	ch := make(chan line, 1)
	go func() {
		ok := p.out.Scan()
		ch <- line{append([]byte(nil), p.out.Bytes()...), ok}
	}()
	select {
	case l := <-ch:
		if !l.ok {
			p.t.Fatalf("%s: MCP server closed stdout", method)
		}
		var m map[string]any
		if err := json.Unmarshal(l.b, &m); err != nil {
			p.t.Fatalf("stdout must only carry JSON-RPC messages, got %q", l.b)
		}
		if fmt.Sprint(m["id"]) != fmt.Sprint(p.id) {
			p.t.Fatalf("id %v, want %d", m["id"], p.id)
		}
		return m
	case <-time.After(60 * time.Second):
		p.t.Fatalf("%s: timeout", method)
	}
	return nil
}

func (p *mcpProc) tool(name string, args map[string]any) (map[string]any, bool, string) {
	p.t.Helper()
	m := p.call("tools/call", map[string]any{"name": name, "arguments": args})
	res, ok := m["result"].(map[string]any)
	if !ok {
		p.t.Fatalf("%s: %v", name, m["error"])
	}
	content := res["content"].([]any)
	text := content[0].(map[string]any)["text"].(string)
	sc, _ := res["structuredContent"].(map[string]any)
	return sc, res["isError"] == true, text
}

func (p *mcpProc) closeAndWait() int {
	p.t.Helper()
	p.stdin.Close()
	done := make(chan error, 1)
	go func() { done <- p.cmd.Wait() }()
	select {
	case err := <-done:
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode()
		}
		if err != nil {
			p.t.Fatal(err)
		}
		return 0
	case <-time.After(15 * time.Second):
		p.t.Fatal("--mcp did not exit after stdin closed")
	}
	return -1
}

func TestE2EAgainstRunningServer(t *testing.T) {
	bin := stromBinary(t)
	home, cfg := testHome(t)
	env := e2eEnv(home, cfg)
	srv := exec.Command(bin, "--test", "--no-browser")
	srv.Env = env
	srvOut, _ := srv.StdoutPipe()
	srv.Stderr = os.Stderr
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { srv.Process.Kill(); srv.Wait() })
	sc := bufio.NewScanner(srvOut)
	if !sc.Scan() || !strings.HasPrefix(sc.Text(), "STROM_URL=") {
		t.Fatalf("server did not start: %q", sc.Text())
	}
	go io.Copy(io.Discard, srvOut)
	inst, err := cli.Read(cfg)
	if err != nil || inst.PID != srv.Process.Pid {
		t.Fatalf("instance.json: %+v %v", inst, err)
	}

	p := startMCP(t, bin, env)
	init := p.call("initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "e2e", "version": "1"}})
	res := init["result"].(map[string]any)
	if res["protocolVersion"] != "2025-06-18" || res["serverInfo"].(map[string]any)["name"] != "strom" {
		t.Fatalf("initialize = %v", init)
	}
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})
	p.stdin.Write(append(b, '\n'))
	tl := p.call("tools/list", map[string]any{})
	if n := len(tl["result"].(map[string]any)["tools"].([]any)); n != len(tools) {
		t.Fatalf("tools/list = %d tools", n)
	}

	s, isErr, text := p.tool("strom_search", map[string]any{"query": "contract"})
	if isErr || len(s["results"].([]any)) != 1 || !strings.HasSuffix(s["results"].([]any)[0].(map[string]any)["path"].(string), "Documents/proj/contract.txt") {
		t.Fatalf("strom_search = %v %s", s, text)
	}
	l, isErr, text := p.tool("strom_list", map[string]any{})
	if isErr || len(l["results"].([]any)) != 1 {
		t.Fatalf("strom_list = %v %s", l, text)
	}
	rs, isErr, text := p.tool("strom_read_summary", map[string]any{"path": "~/Documents/proj/contract.txt"})
	if isErr || !strings.HasPrefix(rs["excerpt"].(string), "Contract") {
		t.Fatalf("strom_read_summary = %v %s", rs, text)
	}
	if _, isErr, text = p.tool("strom_read_summary", map[string]any{"path": "~/Private/contract-private.txt"}); !isErr || !strings.Contains(text, "Not visible to agents") {
		t.Fatalf("private file: %v %s", isErr, text)
	}
	if _, isErr, text = p.tool("strom_list", map[string]any{"path": "~/Documents/Off"}); !isErr {
		t.Fatalf("off folder: %s", text)
	}
	op, isErr, text := p.tool("strom_open", map[string]any{"path": "~/Documents/proj"})
	if isErr || op["ok"] != true {
		t.Fatalf("strom_open = %v %s", op, text)
	}
	// A mind tool: works when the mind module is present, else a clear error.
	ent, isErr, text := p.tool("strom_entities", map[string]any{})
	if isErr && !strings.Contains(text, "Strom Mind") && !strings.Contains(text, "not") {
		t.Fatalf("strom_entities error = %q", text)
	}
	if !isErr && ent == nil {
		t.Fatalf("strom_entities without structuredContent: %s", text)
	}
	rr := p.call("resources/read", map[string]any{"uri": "strom://pack/Examplecorp%202026"})
	if r, ok := rr["result"].(map[string]any); !ok || !strings.Contains(fmt.Sprint(r["contents"]), "Context: Examplecorp") {
		t.Fatalf("pack resource = %v", rr)
	}
	if code := p.closeAndWait(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	// The server we did not start keeps running.
	if err := srv.Process.Signal(syscall.Signal(0)); err != nil {
		t.Fatalf("the running Strom must not be stopped: %v", err)
	}
}

func TestE2EStartsHeadlessServer(t *testing.T) {
	bin := stromBinary(t)
	home, cfg := testHome(t)
	env := e2eEnv(home, cfg)
	p := startMCP(t, bin, env, "--test")
	p.call("initialize", map[string]any{"protocolVersion": "2024-11-05", "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "e2e", "version": "1"}})
	_, isErr, text := p.tool("strom_list", map[string]any{})
	if isErr || !strings.Contains(text, "Documents") {
		t.Fatalf("strom_list via headless Strom = %v %s", isErr, text)
	}
	inst, err := cli.Read(cfg)
	if err != nil {
		t.Fatalf("headless Strom wrote no instance.json: %v", err)
	}
	if code := p.closeAndWait(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	// The headless Strom we started is stopped with us (it removes its
	// instance.json on SIGTERM).
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(cli.Path(cfg)); os.IsNotExist(err) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("headless Strom (pid %d) still running", inst.PID)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
