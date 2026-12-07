package main

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"strom/internal/cli"
)

// fakeInstance is a running Strom as the command line sees it: an
// instance.json in cfg and a server that answers /api/ping and records
// what /api/remote was asked to open.
func fakeInstance(t *testing.T, cfg string) <-chan string {
	t.Helper()
	got := make(chan string, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Strom-Token") != "tok" {
			http.Error(w, `{"error":"token"}`, http.StatusForbidden)
			return
		}
		switch r.URL.Path {
		case "/api/ping":
			w.Write([]byte(`{}`))
		case "/api/remote":
			var b struct{ Cmd, Path string }
			json.NewDecoder(r.Body).Decode(&b)
			got <- b.Cmd + " " + b.Path
			w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	if _, err := cli.Write(cfg, cli.Instance{Port: srv.Listener.Addr().(*net.TCPAddr).Port, Token: "tok", PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	return got
}

// realPath resolves symlinks (macOS' TMPDIR is under /var -> /private/var).
func realPath(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestStromCommandOpensCurrentFolder runs main() the way a shell runs the
// installed command: argv[0] is the bare name "strom", found on $PATH as a
// symlink to this program (install-cli.sh, the Homebrew cask and formula all
// create such a link). Without a path it must open the working directory
// in the running Strom, as the user guide says. An explicit --start, and a
// file that is itself named strom (the browser-window bundle's executable,
// a development build), keep the plain launch.
func TestStromCommandOpensCurrentFolder(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	linkDir := t.TempDir()
	if err := os.Symlink(self, filepath.Join(linkDir, "strom")); err != nil {
		t.Skipf("symlinks not supported: %v", err)
	}
	fileDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(fileDir, "strom"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	home, work, start := t.TempDir(), t.TempDir(), t.TempDir()

	run := func(t *testing.T, pathDir string, args ...string) string {
		t.Helper()
		cfg := t.TempDir()
		// New windows open the home folder: the default, Finder's choice,
		// reads the Finder preferences of the person running the tests
		os.WriteFile(filepath.Join(cfg, "settings.json"), []byte(`{"newWindow":"home"}`), 0o600)
		got := fakeInstance(t, cfg)
		cmd := runMainCmd(cfg, args...)
		cmd.Dir = work
		cmd.Env = append(cmd.Env, "HOME="+home, "XDG_CONFIG_HOME="+filepath.Join(home, "c"), "XDG_CACHE_HOME="+filepath.Join(home, "k"),
			"XDG_STATE_HOME="+filepath.Join(home, "s"), "PATH="+pathDir+string(os.PathListSeparator)+os.Getenv("PATH"))
		timer := time.AfterFunc(15*time.Second, func() { cmd.Process.Kill() })
		out, err := cmd.CombinedOutput()
		timer.Stop()
		if err != nil || strings.Contains(string(out), "STROM_URL=") {
			t.Fatalf("the command did not hand the request to the running Strom: %v %q", err, out)
		}
		select {
		case req := <-got:
			cmdName, p, _ := strings.Cut(req, " ")
			if cmdName != "open" {
				t.Fatalf("remote command %q", req)
			}
			return realPath(t, p)
		case <-time.After(5 * time.Second):
			t.Fatalf("nothing was sent to the running Strom; output %q", out)
		}
		return ""
	}

	t.Run("link on PATH opens the working directory", func(t *testing.T) {
		if got, want := run(t, linkDir), realPath(t, work); got != want {
			t.Fatalf("`strom` opened %s, want the current folder %s", got, want)
		}
	})
	t.Run("explicit --start wins", func(t *testing.T) {
		if got, want := run(t, linkDir, "--start", start), realPath(t, start); got != want {
			t.Fatalf("`strom --start %s` opened %s", start, got)
		}
	})
	t.Run("a file named strom is a plain launch", func(t *testing.T) {
		if got, want := run(t, fileDir), realPath(t, home); got != want {
			t.Fatalf("plain launch opened %s, want the New windows folder %s", got, want)
		}
	})
}

// TestInvokedAsCommand covers the names under which a run without a path
// opens the current folder.
func TestInvokedAsCommand(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	linkDir := t.TempDir()
	link := filepath.Join(linkDir, "strom")
	if err := os.Symlink(self, link); err != nil {
		t.Skipf("symlinks not supported: %v", err)
	}
	fileDir := t.TempDir() // a file that is itself named strom
	file := filepath.Join(fileDir, "strom")
	os.WriteFile(file, []byte("#!/bin/sh\nexit 0\n"), 0o755)
	otherDir := t.TempDir() // a strom link to another program
	other := filepath.Join(otherDir, "strom")
	os.WriteFile(filepath.Join(otherDir, "prog"), []byte("#!/bin/sh\nexit 0\n"), 0o755)
	os.Symlink(filepath.Join(otherDir, "prog"), other)
	for _, c := range []struct {
		argv0, path string
		want        bool
	}{
		{"strom-cli", "", true},
		{"/Applications/Strom.app/Contents/MacOS/strom-cli", "", true},
		{"strom", linkDir, true},
		{link, "", true},
		{"strom", fileDir + string(os.PathListSeparator) + linkDir, false}, // the shell runs the first one
		{file, "", false},
		{"strom", otherDir, false},
		{other, "", false},
		{"strom", "", false},
		{"strom", "relative" + string(os.PathListSeparator) + "", false},
		{"strom-server", linkDir, false},
		{self, linkDir, false},
	} {
		t.Setenv("PATH", c.path)
		if got := invokedAsCommand(c.argv0); got != c.want {
			t.Errorf("invokedAsCommand(%q) with PATH=%q = %v, want %v", c.argv0, c.path, got, c.want)
		}
	}
}
