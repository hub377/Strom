package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"strom/internal/cli"
	"strom/internal/fsapi"
)

func TestResolveConfigDir(t *testing.T) {
	t.Setenv("STROM_CONFIG", "/x/private")
	for _, test := range []bool{false, true} {
		if d, err := resolveConfigDir(test); err != nil || d != "/x/private" {
			t.Fatalf("test=%v: %q %v", test, d, err)
		}
	}
	t.Setenv("STROM_CONFIG", "rel/cfg")
	if d := privateConfigDir(); !filepath.IsAbs(d) || !strings.HasSuffix(d, "rel/cfg") {
		t.Fatalf("relative: %q", d)
	}
	t.Setenv("STROM_CONFIG", "")
	if d, _ := resolveConfigDir(false); d != fsapi.DefaultConfigDir() {
		t.Fatalf("default: %q", d)
	}
	d, err := resolveConfigDir(true)
	if err != nil || !strings.Contains(filepath.Base(d), "strom-config-") {
		t.Fatalf("test temp: %q %v", d, err)
	}
	os.RemoveAll(d)
}

// The engine started the way Strom.app starts it (--shell, no --test) keeps
// all its data in $STROM_CONFIG: instance.json, the log and the settings,
// stays off the stable ports, and exits when the app closes its stdin.
func TestShellModeHonoursStromConfig(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "private")
	home := t.TempDir()
	cmd := runMainCmd(cfg, "--shell")
	cmd.Env = append(cmd.Env, "HOME="+home, "XDG_CONFIG_HOME="+filepath.Join(home, "xdg-config"),
		"XDG_CACHE_HOME="+filepath.Join(home, "xdg-cache"), "XDG_STATE_HOME="+filepath.Join(home, "xdg-state"))
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil || !strings.HasPrefix(line, "STROM_URL=") {
		t.Fatalf("no URL: %q %v", line, err)
	}
	inst, err := cli.Read(cfg)
	if err != nil || inst.PID != cmd.Process.Pid {
		t.Fatalf("instance.json not in $STROM_CONFIG: %+v %v", inst, err)
	}
	for _, p := range stablePorts {
		if inst.Port == p {
			t.Fatalf("private configuration took stable port %d", p)
		}
	}
	if !strings.Contains(line, ":"+strconv.Itoa(inst.Port)+"/") {
		t.Fatalf("url %q port %d", line, inst.Port)
	}
	if _, err := os.Stat(filepath.Join(cfg, "Logs", "strom.log")); err != nil {
		t.Fatalf("log not under $STROM_CONFIG: %v", err)
	}
	// nothing in the per-user folders of the (fake) home
	for _, d := range []string{"xdg-config", "xdg-cache", "xdg-state", "Library"} {
		if _, err := os.Stat(filepath.Join(home, d)); err == nil {
			t.Fatalf("engine wrote to %s", d)
		}
	}
	stdin.Close()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("shell engine did not exit when stdin closed")
	}
	if _, err := os.Stat(cli.Path(cfg)); err == nil {
		t.Fatal("instance.json left behind")
	}
}

// A plain second launch on the same private configuration opens a tab in the
// running engine of that configuration instead of starting another engine.
func TestPrivateConfigPlainLaunchForwards(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "private")
	home := t.TempDir()
	env := []string{"HOME=" + home, "XDG_CONFIG_HOME=" + filepath.Join(home, "c"), "XDG_CACHE_HOME=" + filepath.Join(home, "k"), "XDG_STATE_HOME=" + filepath.Join(home, "s")}
	srv := runMainCmd(cfg, "--no-browser", "--port", "0", "--start", home)
	srv.Env = append(srv.Env, env...)
	stdout, _ := srv.StdoutPipe()
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Process.Kill()
	if line, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || !strings.HasPrefix(line, "STROM_URL=") {
		t.Fatalf("no URL: %q %v", line, err)
	}
	cl := runMainCmd(cfg, "--no-browser")
	cl.Env = append(cl.Env, env...)
	timer := time.AfterFunc(10*time.Second, func() { cl.Process.Kill() })
	out, err := cl.CombinedOutput()
	timer.Stop()
	if err != nil || strings.Contains(string(out), "STROM_URL=") {
		t.Fatalf("second launch started its own engine: %v %q", err, out)
	}
	if inst, err := cli.Read(cfg); err != nil || inst.PID != srv.Process.Pid {
		t.Fatalf("instance.json: %+v %v", inst, err)
	}
}
