package main

import (
	"bufio"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"strom/internal/fsapi"
	"strom/web"
)

// AD-1: the page token only for a page loaded with the launch key.

var metaTokenRe = regexp.MustCompile(`name="strom-token" content="([^"]*)"`)

// launchURL splits a STROM_URL line into the origin ("http://127.0.0.1:port/")
// and the launch URL (with ?k=).
func launchURL(t *testing.T, line string) (base, launch string) {
	t.Helper()
	launch = strings.TrimSpace(strings.TrimPrefix(line, "STROM_URL="))
	base, key, ok := strings.Cut(launch, "?k=")
	if !ok || len(key) != 64 || !strings.HasSuffix(base, "/") {
		t.Fatalf("launch URL without a launch key: %q", launch)
	}
	return base, launch
}

// pageToken loads the page at url and returns the uiToken in it ("" if none).
func pageToken(t *testing.T, url string) string {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	m := metaTokenRe.FindStringSubmatch(string(b))
	if m == nil {
		t.Fatalf("no strom-token meta in the page of %s", url)
	}
	return m[1]
}

// tokenRequest sends a request with X-Strom-Token tok ("" = none).
func tokenRequest(t *testing.T, method, url, tok string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, url, nil)
	if tok != "" {
		req.Header.Set("X-Strom-Token", tok)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return resp.StatusCode, string(b)
}

func TestPageTokenNeedsLaunchKey(t *testing.T) {
	static, err := fs.Sub(web.Static, "static")
	if err != nil {
		t.Fatal(err)
	}
	creds := fsapi.NewCredentials(false)
	h := staticHandler(static, creds, "/start")
	get := func(method, url string) string {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, url, nil))
		if rec.Code != 200 {
			t.Fatalf("%s %s: %d", method, url, rec.Code)
		}
		return rec.Body.String()
	}
	tokenOf := func(page string) string {
		m := metaTokenRe.FindStringSubmatch(page)
		if m == nil {
			t.Fatal("no strom-token meta")
		}
		return m[1]
	}

	// without a key, with a wrong or short key: no token, and the page says how to open Strom
	for _, u := range []string{"/", "/index.html", "/?k=", "/?k=" + strings.Repeat("0", 64), "/?k=abc", "/?t=" + creds.UI} {
		page := get("GET", u)
		if tokenOf(page) != "" || strings.Contains(page, creds.UI) {
			t.Errorf("%s: the page carries the token", u)
		}
		if !strings.Contains(page, `id="no-access"`) || !strings.Contains(page, "link printed in the terminal") {
			t.Errorf("%s: the page does not explain how to open Strom", u)
		}
	}
	// the printed (reusable) launch key: the token, every time
	for i := 0; i < 2; i++ {
		if got := tokenOf(get("GET", "/?k="+creds.LaunchKey())); got != creds.UI {
			t.Fatalf("launch key, load %d: token %q", i+1, got)
		}
	}
	// a single-use key (browser command line): one page load, HEAD does not spend it
	once := creds.MintLaunchKey()
	get("HEAD", "/?k="+once)
	if got := tokenOf(get("GET", "/?k="+once)); got != creds.UI {
		t.Fatalf("single-use key: token %q", got)
	}
	if got := tokenOf(get("GET", "/?k="+once)); got != "" {
		t.Fatal("single-use key worked twice")
	}
	// the page resolves the token before any other script runs
	page := get("GET", "/")
	if a, b := strings.Index(page, `src="auth.js"`), strings.Index(page, `src="app.js"`); a < 0 || b < 0 || a > b {
		t.Error("auth.js must load before app.js")
	}
}

// TestShellHandshake runs the engine as the Swift shell does (--shell, stdin
// pipe). Without a handshake (today's shell) the native bridge accepts the
// page's token; after {"v":1,"shellToken":…} only the shellToken.
func TestShellHandshake(t *testing.T) {
	for _, handshake := range []bool{false, true} {
		cfg := t.TempDir()
		srv := runMainCmd(cfg, "--test", "--shell", "--port", "0", "--start", cfg)
		stdin, _ := srv.StdinPipe()
		stdout, _ := srv.StdoutPipe()
		srv.Stderr = io.Discard
		if err := srv.Start(); err != nil {
			t.Fatal(err)
		}
		defer srv.Process.Kill()
		rd := bufio.NewReader(stdout)
		line, err := rd.ReadString('\n')
		if err != nil || !strings.HasPrefix(line, "STROM_URL=") {
			t.Fatalf("no URL: %q %v", line, err)
		}
		base, launch := launchURL(t, line)
		uiTok := pageToken(t, launch)
		if uiTok == "" {
			t.Fatal("no page token with the printed launch key")
		}
		shellTok, shellKey := fsapi.NewSecret(), fsapi.NewSecret()
		if handshake {
			io.WriteString(stdin, `{"v":1,"shellToken":"`+shellTok+`","launchKey":"`+shellKey+`"}`+"\n")
			ack := make(chan string, 1)
			go func() { l, _ := rd.ReadString('\n'); ack <- strings.TrimSpace(l) }()
			select {
			case l := <-ack:
				if l != "STROM_HANDSHAKE=ok" {
					t.Fatalf("handshake answer %q", l)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("no handshake answer")
			}
			if pageToken(t, base+"?k="+shellKey) != uiTok {
				t.Fatal("the shell's launch key does not open the page")
			}
		}
		code, body := tokenRequest(t, "GET", base+"api/mind/native", uiTok)
		if handshake {
			if code != 403 || !strings.Contains(body, `"code":"scope"`) {
				t.Fatalf("after the handshake the page token reached the native bridge: %d %s", code, body)
			}
			if code, body := tokenRequest(t, "GET", base+"api/mind/native", shellTok); code != 200 {
				t.Fatalf("shellToken on the native bridge: %d %s", code, body)
			}
			if code, _ := tokenRequest(t, "GET", base+"api/places", shellTok); code != 200 {
				t.Fatalf("shellToken on /api/places: %d", code)
			}
		} else if code != 200 {
			t.Fatalf("today's shell (no handshake) lost the native bridge: %d %s", code, body)
		}
		stdin.Close() // the shell went away: the engine exits
		done := make(chan error, 1)
		go func() { done <- srv.Wait() }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("engine did not exit when stdin closed")
		}
	}
}

func TestBrowserModeHasNoNativeBridge(t *testing.T) {
	cfg := t.TempDir()
	srv := runMainCmd(cfg, "--test", "--no-browser", "--port", "0", "--start", cfg)
	stdout, _ := srv.StdoutPipe()
	srv.Stderr = io.Discard
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Process.Kill()
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	base, launch := launchURL(t, line)
	if pageToken(t, base) != "" {
		t.Fatal("GET / without the launch key carries the token")
	}
	uiTok := pageToken(t, launch)
	if code, body := tokenRequest(t, "GET", base+"api/mind/native", uiTok); code != 403 || !strings.Contains(body, `"code":"scope"`) {
		t.Fatalf("page token on the native bridge without a shell: %d %s", code, body)
	}
	if code, _ := tokenRequest(t, "GET", base+"api/places", uiTok); code != 200 {
		t.Fatalf("page token on /api/places: %d", code)
	}
}
