package cli

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"
)

func TestWriteReadRemove(t *testing.T) {
	dir := t.TempDir() + "/sub"
	p, err := Write(dir, Instance{Port: 1234, Token: "tok", PID: 42})
	if err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(p)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v %v", fi, err)
	}
	inst, err := Read(dir)
	if err != nil || inst != (Instance{V: InstanceVersion, Port: 1234, Token: "tok", PID: 42}) {
		t.Fatalf("%+v %v", inst, err)
	}
	var raw map[string]any
	b, _ := os.ReadFile(p)
	json.Unmarshal(b, &raw)
	if raw["port"] != 1234.0 || raw["token"] != "tok" || raw["pid"] != 42.0 || raw["v"] != 1.0 || raw["headless"] != false {
		t.Fatalf("json fields %s", b)
	}
	Remove(dir, 7) // other pid: kept
	if _, err := os.Stat(p); err != nil {
		t.Fatal("removed foreign instance file")
	}
	Remove(dir, 42)
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("not removed")
	}
	os.WriteFile(p, []byte(`{"port":0}`), 0o600)
	if _, err := Read(dir); err == nil {
		t.Fatal("invalid file accepted")
	}
}

func fakeInstance(t *testing.T, token string) (dir string, got chan map[string]string) {
	t.Helper()
	got = make(chan map[string]string, 4)
	var port int
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Strom-Token") != token || r.Host != "127.0.0.1:"+strconv.Itoa(port) {
			w.WriteHeader(403)
			io.WriteString(w, `{"error":"neplatný token"}`)
			return
		}
		switch r.URL.Path {
		case "/api/ping":
			io.WriteString(w, `{"ok":true}`)
		case "/api/remote":
			var m map[string]string
			json.NewDecoder(r.Body).Decode(&m)
			got <- m
			io.WriteString(w, `{"ok":true}`)
		default:
			w.WriteHeader(404)
		}
	}))
	srv.Start()
	t.Cleanup(srv.Close)
	port = srv.Listener.Addr().(*net.TCPAddr).Port
	dir = t.TempDir()
	if _, err := Write(dir, Instance{Port: port, Token: token, PID: 1}); err != nil {
		t.Fatal(err)
	}
	return dir, got
}

func TestForward(t *testing.T) {
	dir, got := fakeInstance(t, "secret")
	if err := Forward(dir, "reveal", "/tmp/x", time.Second); err != nil {
		t.Fatal(err)
	}
	if m := <-got; m["cmd"] != "reveal" || m["path"] != "/tmp/x" {
		t.Fatalf("%v", m)
	}
	// wrong token → error (caller falls back to starting a new instance)
	inst, _ := Read(dir)
	inst.Token = "wrong"
	Write(dir, inst)
	if err := Forward(dir, "open", "/tmp", time.Second); err == nil {
		t.Fatal("wrong token accepted")
	}
	// no instance file
	if err := Forward(t.TempDir(), "open", "/tmp", time.Second); err == nil {
		t.Fatal("missing instance accepted")
	}
	// stale instance (nothing listening)
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	stale := t.TempDir()
	Write(stale, Instance{Port: port, Token: "x", PID: 1})
	if err := Forward(stale, "open", "/tmp", time.Second); err == nil {
		t.Fatal("stale instance accepted")
	}
}

// A headless engine (an agent's) has no window: Forward must not hand it
// the path (it would only queue it and nothing would show), but report "no
// instance" so the caller starts Strom with a window, which takes over.
func TestForwardSkipsHeadless(t *testing.T) {
	dir, got := fakeInstance(t, "secret")
	inst, _ := Read(dir)
	inst.Headless = true
	Write(dir, inst)
	err := Forward(dir, "open", "/tmp", time.Second)
	var rej *RejectedError
	if err == nil || errors.As(err, &rej) {
		t.Fatalf("headless instance: err %v, want a plain error", err)
	}
	select {
	case m := <-got:
		t.Fatalf("path sent to a headless engine: %v", m)
	default:
	}
}
