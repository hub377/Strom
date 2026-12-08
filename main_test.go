package main

import (
	"bufio"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/fstest"
	"time"

	"strom/internal/cli"
	"strom/internal/fsapi"
	"strom/web"
)

func TestInjectMeta(t *testing.T) {
	in := `<!doctype html><html><HEAD lang="cs"><meta name="strom-token" content="old"><meta name='strom-start' content=''><title>Strom</title></head></html>`
	out := string(injectMeta([]byte(in), "abc", `/tmp/a "b" <c>`))
	if strings.Contains(out, "old") || strings.Count(out, "strom-token") != 1 || strings.Count(out, "strom-start") != 1 {
		t.Fatalf("old metas not replaced: %s", out)
	}
	want := `<HEAD lang="cs"><meta name="strom-token" content="abc"><meta name="strom-start" content="/tmp/a &#34;b&#34; &lt;c&gt;">`
	if !strings.Contains(out, want) {
		t.Fatalf("got %s", out)
	}
	if got := string(injectMeta([]byte("<p>x</p>"), "t", "/")); !strings.HasPrefix(got, `<meta name="strom-token" content="t">`) {
		t.Fatalf("no-head: %s", got)
	}
}

func TestStaticHandler(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html": {Data: []byte("<html><head><title>x</title></head></html>")},
		"app.js":     {Data: []byte("console.log(1)")},
		"app.css":    {Data: []byte("body{}")},
	}
	creds := fsapi.NewCredentials(false)
	h := staticHandler(fsys, creds, "/start")
	key := "?k=" + creds.LaunchKey()
	for path, want := range map[string]string{"/": "text/html", "/index.html": "text/html", "/app.js": "text/javascript", "/app.css": "text/css"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path+key, nil))
		if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), want) || !strings.Contains(rec.Header().Get("Cache-Control"), "no-cache") {
			t.Errorf("%s: %d %q %q", path, rec.Code, rec.Header().Get("Content-Type"), rec.Header().Get("Cache-Control"))
		}
		if want == "text/html" && !strings.Contains(rec.Body.String(), `content="`+creds.UI+`"`) {
			t.Errorf("%s: token not injected", path)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/missing.js", nil))
	if rec.Code != 404 {
		t.Errorf("missing: %d", rec.Code)
	}
}

func TestStaticSecurityHeaders(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html": {Data: []byte("<html><head></head></html>")},
		"app.js":     {Data: []byte("1")},
	}
	h := staticHandler(fsys, &fsapi.Credentials{UI: "tok"}, "/")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if got := rec.Header().Get("Content-Security-Policy"); got != indexCSP {
		t.Errorf("CSP %q", got)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("headers %v", rec.Header())
	}
	for _, d := range []string{"default-src 'self'", "script-src 'self'", "frame-src 'self' blob:" /* the PDF preview in a browser */, "media-src 'self'", "img-src 'self' data: blob:"} {
		if !strings.Contains(indexCSP, d) {
			t.Errorf("CSP lacks %q", d)
		}
	}
}

// TestEmbeddedIndexCSPCompatible checks that the real UI page has no inline
// scripts or inline event handlers that script-src 'self' would block.
func TestEmbeddedIndexCSPCompatible(t *testing.T) {
	data, err := fs.ReadFile(web.Static, "static/index.html")
	if err != nil {
		t.Fatal(err)
	}
	page := string(data)
	for _, m := range regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script>`).FindAllStringSubmatch(page, -1) {
		if !strings.Contains(m[1], "src=") || strings.TrimSpace(m[2]) != "" {
			t.Errorf("inline script: %.80s", m[0])
		}
	}
	if m := regexp.MustCompile(`(?i)\son[a-z]+\s*=`).FindString(page); m != "" {
		t.Errorf("inline event handler %q", m)
	}
	if strings.Contains(strings.ToLower(page), "javascript:") {
		t.Error("javascript: URL")
	}
}

// The native Mac look (glass.css, glass.js; look.js switches it) uses the Mac's own fonts and symbols: no style sheet of the window loads a
// font or anything else from elsewhere, and the page links both files.
func TestNativeLookIsLocal(t *testing.T) {
	page, err := fs.ReadFile(web.Static, "static/index.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<link rel="stylesheet" href="glass.css">`, `<script src="glass.js"></script>`, `<script src="look.js"></script>`} {
		if !strings.Contains(string(page), want) {
			t.Errorf("index.html lacks %s", want)
		}
	}
	bad := regexp.MustCompile(`(?i)@font-face|@import|url\(\s*['"]?(https?:)?//`)
	err = fs.WalkDir(web.Static, "static", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".css") {
			return err
		}
		data, err := fs.ReadFile(web.Static, p)
		if err != nil {
			return err
		}
		if m := bad.FindString(string(data)); m != "" {
			t.Errorf("%s loads from elsewhere or a web font: %q", p, m)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"glass.js", "look.js"} {
		js, err := fs.ReadFile(web.Static, "static/"+name)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.ReplaceAll(string(js), "http://www.w3.org/", "") // the SVG namespace is a name, not a load
		for _, b := range []string{"http://", "https://", "eval(", "new Function(", "document.write("} {
			if strings.Contains(text, b) {
				t.Errorf("%s contains %q", name, b)
			}
		}
	}
}

func TestVersion(t *testing.T) {
	// three numeric parts; the number itself lives only in main.go
	parts := strings.Split(version, ".")
	if len(parts) != 3 {
		t.Fatalf("version %q is not MAJOR.MINOR.PATCH", version)
	}
	for _, p := range parts {
		if p == "" || strings.Trim(p, "0123456789") != "" {
			t.Errorf("version %q: part %q is not a number", version, p)
		}
	}
}

// ---------------------------------------------------------------- v0.3: instance.json, CLI, idle, framing

// TestMain lets tests run the real main() in a child process
// (STROM_RUN_MAIN=1, arguments after "--").
func TestMain(m *testing.M) {
	os.Setenv("STROM_OLLAMA_LAUNCH", "off")             // never start the developer's Ollama
	os.Setenv("STROM_OLLAMA_URL", "http://127.0.0.1:1") // nor ask one that is running
	if os.Getenv("STROM_RUN_MAIN") == "1" {
		for i, a := range os.Args {
			if a == "--" {
				os.Args = append([]string{"strom"}, os.Args[i+1:]...)
				break
			}
		}
		main()
		os.Exit(0)
	}
	os.Setenv("STROM_OLLAMA_LAUNCH", "off") // children never start the developer's Ollama
	os.Exit(m.Run())
}

func runMainCmd(cfg string, args ...string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], append([]string{"--"}, args...)...)
	cmd.Env = append(os.Environ(), "STROM_RUN_MAIN=1", "STROM_CONFIG="+cfg, "STROM_TRASH="+filepath.Join(cfg, "trash"), "STROM_SETTINGS_FILE=1")
	return cmd
}

func TestInstanceLifecycleAndCLIForward(t *testing.T) {
	cfg := t.TempDir()
	work := t.TempDir()
	if r, err := filepath.EvalSymlinks(work); err == nil {
		work = r // macOS: /var/folders/… is /private/var/folders/…, and getcwd reports the latter
	}
	os.WriteFile(filepath.Join(work, "f.txt"), []byte("x"), 0o644)

	srv := runMainCmd(cfg, "--test", "--no-browser", "--port", "0", "--start", work)
	stdout, _ := srv.StdoutPipe()
	srv.Stderr = io.Discard
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Process.Kill()
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil || !strings.HasPrefix(line, "STROM_URL=") {
		t.Fatalf("no URL: %q %v", line, err)
	}
	base, launch := launchURL(t, line)

	// instance.json: 0600, port/token/pid of the server; the token is the clientToken only
	inst, err := cli.Read(cfg)
	if err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(cli.Path(cfg))
	if fi.Mode().Perm() != 0o600 || inst.PID != srv.Process.Pid || !strings.HasSuffix(base, ":"+strconv.Itoa(inst.Port)+"/") || len(inst.Token) != 64 {
		t.Fatalf("instance %+v mode %v url %s", inst, fi.Mode(), base)
	}
	uiTok := pageToken(t, launch)
	if raw, _ := os.ReadFile(cli.Path(cfg)); uiTok == inst.Token || strings.Contains(string(raw), uiTok) || strings.Contains(string(raw), strings.SplitN(launch, "?k=", 2)[1]) {
		t.Fatalf("instance.json holds more than the clientToken: %s", raw)
	}
	// the clientToken is limited to the CLI and agent routes
	if code, body := tokenRequest(t, "GET", base+"api/places", inst.Token); code != 403 || !strings.Contains(body, `"code":"scope"`) {
		t.Fatalf("clientToken on /api/places: %d %s", code, body)
	}
	if code, _ := tokenRequest(t, "GET", base+"api/events?t="+inst.Token, ""); code != 403 {
		t.Fatalf("clientToken as t= on /api/events: %d", code)
	}

	// subscribe to events (t query param), then run the CLI client
	resp, err := http.Get(base + "api/events?t=" + uiTok)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("events: %v %v", err, resp)
	}
	defer resp.Body.Close()
	events := make(chan string, 8)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			if l := sc.Text(); strings.HasPrefix(l, "data: ") {
				events <- l[6:]
			}
		}
	}()
	time.Sleep(100 * time.Millisecond)

	for _, c := range []struct {
		args []string
		want string
	}{
		// plain `strom <path>` (no --test), as the smoke test calls it: found via $STROM_CONFIG
		{[]string{"."}, `{"newTab":true,"path":"` + work + `","type":"open"}`},
		{[]string{"--test", "--no-browser", "--reveal", "f.txt"}, `{"path":"` + filepath.Join(work, "f.txt") + `","type":"reveal"}`},
	} {
		cl := runMainCmd(cfg, c.args...)
		cl.Dir = work
		timer := time.AfterFunc(10*time.Second, func() { cl.Process.Kill() })
		out, err := cl.CombinedOutput()
		timer.Stop()
		if err != nil || len(out) != 0 {
			t.Fatalf("cli %v: err %v output %q", c.args, err, out)
		}
		select {
		case ev := <-events:
			if ev != c.want {
				t.Fatalf("event %s, want %s", ev, c.want)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("no event for %v", c.args)
		}
	}

	// SIGTERM removes instance.json
	srv.Process.Signal(syscall.SIGTERM)
	done := make(chan error, 1)
	go func() { done <- srv.Wait() }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("server did not exit")
	}
	if _, err := os.Stat(cli.Path(cfg)); !os.IsNotExist(err) {
		t.Fatalf("instance.json not removed: %v", err)
	}
}

func TestForwardToInstanceFallback(t *testing.T) {
	home := t.TempDir()
	f := filepath.Join(home, "a.txt")
	os.WriteFile(f, nil, 0o644)
	// no instance: not forwarded; start folder / reveal event computed
	cmd, target, ok, _ := forwardToInstance(t.TempDir(), true, "~/a.txt", home)
	if ok || cmd != "reveal" || target != f {
		t.Fatalf("%s %s %v", cmd, target, ok)
	}
	start, ev := fallbackStart(cmd, target)
	if start != home || ev["type"] != "reveal" || ev["path"] != f {
		t.Fatalf("%s %v", start, ev)
	}
	if start, ev := fallbackStart("open", home); start != home || ev != nil {
		t.Fatalf("open dir: %s %v", start, ev)
	}
	if start, ev := fallbackStart("open", f); start != home || ev["type"] != "reveal" {
		t.Fatalf("open file: %s %v", start, ev)
	}
	if _, _, ok, _ := forwardToInstance("", false, home, home); ok {
		t.Fatal("forwarded without config dir")
	}
}

func TestWatchIdleSSELiveness(t *testing.T) {
	var last atomic.Int64
	var pinged atomic.Bool
	last.Store(time.Now().UnixNano())
	pinged.Store(true)
	var alive atomic.Bool
	alive.Store(true)
	exited := make(chan struct{})
	logger := log.New(io.Discard, "", 0)
	go watchIdle(200*time.Millisecond, &last, &pinged, logger, alive.Load, func() { close(exited) })
	select {
	case <-exited:
		t.Fatal("exited while an SSE client is connected")
	case <-time.After(700 * time.Millisecond):
	}
	alive.Store(false)
	select {
	case <-exited:
	case <-time.After(2 * time.Second):
		t.Fatal("did not exit after the SSE client left")
	}
}

func TestFrameProtection(t *testing.T) {
	fsys := fstest.MapFS{"index.html": {Data: []byte("<html><head></head></html>")}, "app.js": {Data: []byte("1")}}
	h := fsapi.Guard("tok", 80, staticHandler(fsys, &fsapi.Credentials{UI: "tok"}, "/"))
	for _, p := range []string{"/", "/app.js"} {
		req := httptest.NewRequest("GET", p, nil)
		req.Host = "127.0.0.1:80"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Header().Get("X-Frame-Options") != "DENY" || !strings.Contains(rec.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Errorf("%s: %v", p, rec.Header())
		}
	}
	if !strings.Contains(indexCSP, "frame-ancestors 'none'") {
		t.Error("index CSP lacks frame-ancestors")
	}
}

func TestListenStablePort(t *testing.T) {
	// pick three free ports, occupy the first two
	var ports []int
	var held []net.Listener
	for i := 0; i < 3; i++ {
		ln, _ := net.Listen("tcp", "127.0.0.1:0")
		ports = append(ports, ln.Addr().(*net.TCPAddr).Port)
		held = append(held, ln)
	}
	held[2].Close()
	defer held[0].Close()
	defer held[1].Close()
	old := stablePorts
	stablePorts = ports
	defer func() { stablePorts = old }()

	ln, err := listen(true, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := ln.Addr().(*net.TCPAddr).Port; got != ports[2] {
		t.Errorf("stable: got %d want %d", got, ports[2])
	}
	// all taken → random
	held2 := ln
	defer held2.Close()
	ln2, err := listen(true, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer ln2.Close()
	for _, p := range ports {
		if ln2.Addr().(*net.TCPAddr).Port == p {
			t.Errorf("fallback reused %d", p)
		}
	}
	// --port 0 stays random (never a stable port)
	ln3, _ := listen(false, 0)
	defer ln3.Close()
	if p := ln3.Addr().(*net.TCPAddr).Port; p >= 47321 && p <= 47330 {
		t.Errorf("random port in stable range: %d", p)
	}
}

func TestForwardToLiveInstance(t *testing.T) {
	home := t.TempDir()
	api := fsapi.New(fsapi.Options{Home: home, ConfigDir: t.TempDir()})
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	port := ln.Addr().(*net.TCPAddr).Port
	srv := &http.Server{Handler: fsapi.Guard("tok", port, api)}
	go srv.Serve(ln)
	defer srv.Close()
	cfg := t.TempDir()
	cli.Write(cfg, cli.Instance{Port: port, Token: "tok", PID: 1})

	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/api/events?t=tok", port))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("%v %v", err, resp)
	}
	defer resp.Body.Close()
	events := make(chan string, 4)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			if l := sc.Text(); strings.HasPrefix(l, "data: ") {
				events <- l[6:]
			}
		}
	}()
	time.Sleep(50 * time.Millisecond)
	// plain launch of a second app instance → new tab in the running one
	// QA2-08: a path the instance rejects is reported, not treated as
	// "no instance" (which would start a second server)
	if _, _, ok, rej := forwardToInstance(cfg, false, filepath.Join(home, "missing"), home); ok || rej == nil || !strings.Contains(rej.Error(), "missing") {
		t.Fatalf("rejected: ok=%v err=%v", ok, rej)
	}
	// a second server must not clobber the live instance's instance.json
	if _, err := cli.WriteIfFree(cfg, cli.Instance{Port: 1, Token: "x", PID: os.Getpid()}, time.Second); err != cli.ErrLiveInstance {
		t.Fatalf("WriteIfFree: %v", err)
	}
	if inst, _ := cli.Read(cfg); inst.Port != port {
		t.Fatalf("instance.json overwritten: %+v", inst)
	}
	if _, _, ok, _ := forwardToInstance(cfg, false, home, home); !ok {
		t.Fatal("not forwarded")
	}
	select {
	case ev := <-events:
		if ev != `{"newTab":true,"path":"`+home+`","type":"open"}` {
			t.Fatalf("event %s", ev)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no event")
	}
}

func TestCLIConfigDir(t *testing.T) {
	t.Setenv("STROM_CONFIG", "/x/cfg")
	if cliConfigDir(false) != "/x/cfg" || cliConfigDir(true) != "/x/cfg" {
		t.Error("STROM_CONFIG not honored")
	}
	t.Setenv("STROM_CONFIG", "")
	if cliConfigDir(true) != "" || cliConfigDir(false) != fsapi.DefaultConfigDir() {
		t.Error("fallback")
	}
}

// TestSettingsStartQuitAndLog runs main in --test mode without --start:
// the start folder comes from the settings file, the log goes to
// $STROM_CONFIG/Logs/strom.log without the token, and POST /api/quit stops
// the server and removes instance.json.
func TestSettingsStartQuitAndLog(t *testing.T) {
	cfg := t.TempDir()
	os.Chmod(cfg, 0o755)
	work := t.TempDir()
	os.WriteFile(filepath.Join(cfg, "cz.strom.app.json"), []byte(`{"newWindow":"custom","newWindowPath":"`+work+`"}`), 0o644)

	srv := runMainCmd(cfg, "--test", "--no-browser", "--port", "0")
	stdout, _ := srv.StdoutPipe()
	srv.Stderr = io.Discard
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Process.Kill()
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil || !strings.HasPrefix(line, "STROM_URL=") {
		t.Fatalf("no URL: %q %v", line, err)
	}
	base, launch := launchURL(t, line)
	resp, err := http.Get(launch)
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	uiTok := pageToken(t, launch)
	if !strings.Contains(string(page), `name="strom-start" content="`+work+`"`) {
		t.Fatalf("start folder not taken from settings")
	}
	inst, err := cli.Read(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]os.FileMode{cfg: 0o700, filepath.Join(cfg, "cz.strom.app.json"): 0o600, filepath.Join(cfg, "Logs"): 0o700} {
		if fi, err := os.Stat(p); err != nil || fi.Mode().Perm() != want {
			t.Errorf("%s: %v %v", p, fi, err)
		}
	}

	req, _ := http.NewRequest("POST", base+"api/quit", strings.NewReader("{}"))
	req.Header.Set("X-Strom-Token", uiTok)
	resp, err = http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("quit: %v %v", err, resp)
	}
	resp.Body.Close()
	done := make(chan error, 1)
	go func() { done <- srv.Wait() }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("server did not exit after /api/quit")
	}
	if _, err := os.Stat(cli.Path(cfg)); !os.IsNotExist(err) {
		t.Errorf("instance.json not removed: %v", err)
	}
	logData, err := os.ReadFile(filepath.Join(cfg, "Logs", "strom.log"))
	if err != nil || !strings.Contains(string(logData), "Strom "+version) || !strings.Contains(string(logData), "quit requested") {
		t.Fatalf("log %q %v", logData, err)
	}
	if strings.Contains(string(logData), inst.Token) || strings.Contains(string(logData), uiTok) || strings.Contains(string(logData), strings.SplitN(launch, "?k=", 2)[1]) {
		t.Fatal("token or launch key in log")
	}
}

// The tree page that ships in the app (web/static/tree): every file it names
// is there, nothing is loaded from the internet, the old green design files
// are gone, and the test flag is empty unless the engine runs with --test.
func TestTreePageIsCompleteLocalAndClean(t *testing.T) {
	static, err := fs.Sub(web.Static, "static")
	if err != nil {
		t.Fatal(err)
	}
	page, err := fs.ReadFile(static, "tree/index.html")
	if err != nil {
		t.Fatal(err)
	}
	refs := regexp.MustCompile(`(?:src|href)="([^"]+)"`).FindAllStringSubmatch(string(page), -1)
	if len(refs) < 6 {
		t.Fatalf("the tree page names only %d files", len(refs))
	}
	names := []string{"index.html", "tree.js", "selftest.js"} // tree.js and selftest.js are loaded by live.js
	for _, m := range refs {
		if strings.Contains(m[1], "://") || strings.HasPrefix(m[1], "//") {
			t.Errorf("the tree page loads %q from elsewhere", m[1])
		}
		names = append(names, m[1])
	}
	for _, n := range names {
		// a shared page script may be named from the parent folder (../sidebarsize.js), never from outside the app
		p := path.Clean("tree/" + n)
		if p == ".." || strings.HasPrefix(p, "../") {
			t.Errorf("tree/%s points outside the app", n)
			continue
		}
		data, err := fs.ReadFile(static, p)
		if err != nil {
			t.Errorf("tree/%s is named but not in the app: %v", n, err)
			continue
		}
		text := strings.ReplaceAll(string(data), "http://www.w3.org/", "")
		for _, bad := range []string{"http://", "https://", "eval(", "new Function(", "document.write(", "XMLHttpRequest", "WebSocket(", "sendBeacon"} {
			if strings.Contains(text, bad) {
				t.Errorf("tree/%s contains %q", n, bad)
			}
		}
	}
	for _, old := range []string{"tree/jantar.css", "tree/tokens.css", "tree/tree.css", "tree/hands.js"} {
		if _, err := fs.ReadFile(static, old); err == nil {
			t.Errorf("%s (the old green tree) is still in the app", old)
		}
	}
	if !strings.Contains(string(page), `src="live.js"`) || strings.Contains(string(page), "classic.js") || strings.Contains(string(page), "smoke.js") {
		t.Error("the tree page must start through live.js and carry no sample Folders or sample smoke test")
	}

	get := func(test bool, name string) *httptest.ResponseRecorder {
		treeTestMode = test
		defer func() { treeTestMode = false }()
		rec := httptest.NewRecorder()
		staticHandler(static, &fsapi.Credentials{UI: "tok"}, "/").ServeHTTP(rec, httptest.NewRequest("GET", "/"+name, nil))
		return rec
	}
	if rec := get(false, treeTestFlag); rec.Code != 200 || rec.Body.Len() != 0 {
		t.Errorf("in the app the test flag must be empty: %d %q", rec.Code, rec.Body.String())
	}
	if rec := get(true, treeTestFlag); !strings.Contains(rec.Body.String(), "__STROM_TEST = true") || !strings.Contains(rec.Header().Get("Content-Type"), "javascript") {
		t.Errorf("with --test the flag must be set: %q %q", rec.Body.String(), rec.Header().Get("Content-Type"))
	}
	rec := get(false, treePage)
	csp := rec.Header().Get("Content-Security-Policy")
	for _, d := range []string{"default-src 'self'", "script-src 'self'", "frame-src 'none'", "frame-ancestors 'self'"} {
		if !strings.Contains(csp, d) {
			t.Errorf("the tree page's policy lacks %q: %s", d, csp)
		}
	}
	if strings.Contains(csp, "unsafe-eval") || strings.Contains(strings.SplitN(csp, "script-src", 2)[1][:20], "unsafe-inline") {
		t.Errorf("the tree page's policy allows inline or evaluated scripts: %s", csp)
	}
}
