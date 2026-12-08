// Strom - a Windows-Explorer-style file manager for macOS.
//
// A single binary serving an embedded web UI and a JSON file-system API on
// 127.0.0.1, opened in a chromeless browser app window.
package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"html"
	"io"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"strom/internal/ai"
	"sync/atomic"
	"syscall"
	"time"

	"strom/internal/appdirs"
	"strom/internal/cli"
	"strom/internal/execx"
	"strom/internal/fsapi"
	"strom/internal/mcp"
	"strom/internal/platform"
	"strom/internal/safego"
	"strom/web"
)

// version is the app version (also read by scripts/build-mac.sh).
const version = "1.3.0"

// build is the build number (CFBundleVersion), set by scripts/build-mac.sh
// with -ldflags "-X main.build=N".
var build = "0"

// indexCSP is the Content-Security-Policy of the UI page.
const indexCSP = "default-src 'self'; img-src 'self' data: blob:; media-src 'self'; frame-src 'self' blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; frame-ancestors 'none'; " + fsapi.UICSPHardening

// treePage is the one page that may be framed, and only by Strom itself.
const treePage = "tree/index.html"

// treeTestFlag is a script of the tree page that is empty unless the engine
// runs with --test; treeTestMode is set once in main, before serving.
const treeTestFlag = "tree/testflag.js"

var treeTestMode = false

// treeCSP is indexCSP with frame-ancestors 'self' and no frames of its own.
const treeCSP = "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; frame-src 'none'; frame-ancestors 'self'; " + fsapi.UICSPHardening

func main() {
	showVersion := flag.Bool("version", false, "print the version and exit")
	port := flag.Int("port", 0, "port to listen on (0 = random)")
	start := flag.String("start", "~", "initial folder (default: home)")
	noBrowser := flag.Bool("no-browser", false, "do not open a browser window")
	testMode := flag.Bool("test", false, "test mode: open/reveal/terminal are no-ops, trash goes to $STROM_TRASH")
	idle := flag.Duration("idle", 90*time.Second, "exit after no /api/ping and no open /api/events stream for this long (0 disables; default 0 with --no-browser)")
	shell := flag.Bool("shell", false, "run as the server of the native Strom.app window: no browser, stable port, exit when stdin closes")
	reveal := flag.Bool("reveal", false, "CLI: show the given file selected in the running Strom window")
	mcpMode := flag.Bool("mcp", false, "run as an MCP server on stdio for Claude and other agents (DESIGN §19.7)")
	headless := flag.Bool("headless", false, "run without a window for an agent (started by --mcp): the Strom app takes the data folder over; exits when its stdin pipe closes")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "usage: strom [flags] [--reveal] [path]\n\n"+
			"With a path (or --reveal) an already running Strom opens it in a new tab;\n"+
			"otherwise a new window starts there.\n\nflags:\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	idleSet, portSet, startSet := false, false, false
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "idle":
			idleSet = true
		case "port":
			portSet = true
		case "start":
			startSet = true
		}
	})
	// Run as the command (`strom-cli`, or the `strom` link to it that
	// install-cli.sh and Homebrew create) without a path: behave like
	// `strom .` so the current folder opens in Strom. A --start folder and
	// the other modes keep their meaning.
	if flag.NArg() == 0 && !*reveal && !*showVersion && !*shell && !*headless && !*mcpMode && !startSet && invokedAsCommand(os.Args[0]) {
		_ = flag.CommandLine.Parse(append(os.Args[1:], "."))
	}
	if *showVersion {
		fmt.Println(version)
		return
	}
	// Language models and agents are experimental: only a build made with STROM_EXPERIMENTAL=1 has them.
	ai.ModelsAllowed = fsapi.Experimental
	if *mcpMode && !fsapi.Experimental() {
		fmt.Fprintln(os.Stderr, "strom: agents (MCP) are not part of this build of Strom")
		os.Exit(2)
	}
	if *mcpMode {
		// MCP over stdio: stdout carries only protocol messages (§19.15).
		os.Exit(mcp.Main(mcp.Config{Version: version, ConfigDir: cliConfigDir(*testMode), TestMode: *testMode}))
	}

	if *shell {
		// The native app (Strom.app/Contents/MacOS/Strom) owns the window and
		// our lifetime: no browser, no idle exit, quit when its pipe closes.
		*noBrowser = true
		*headless = false
	}
	if *headless {
		*noBrowser = true
	}
	if *noBrowser && !idleSet {
		*idle = 0
	}

	logger := log.New(os.Stderr, "strom: ", log.LstdFlags)

	home, err := os.UserHomeDir()
	if err != nil {
		home = "/"
	}

	// A normal app launch uses a stable port (localStorage is per origin, so
	// tabs and settings survive restarts) and is single-instance.
	// $STROM_CONFIG (a private configuration) never takes a stable port.
	privateConfig := privateConfigDir() != ""
	stable := !portSet && (!*noBrowser || *shell) && !*testMode && !privateConfig

	// CLI mode: hand the path over to a running instance, if any.
	var startEvent map[string]any
	if flag.NArg() > 0 || *reveal {
		cmd, target, forwarded, rejected := forwardToInstance(cliConfigDir(*testMode), *reveal, flag.Arg(0), home)
		if rejected != nil {
			// A running Strom refused the request (e.g. the path does not
			// exist): report it, never start a second instance (QA2-08).
			fmt.Fprintf(os.Stderr, "strom: %v\n", rejected)
			os.Exit(1)
		}
		if forwarded {
			return
		}
		// Not running: from inside a native Strom.app, start the app itself
		// (macOS passes the folder to it) instead of a browser window.
		if !*shell && !*testMode && !privateConfig {
			if bundle := nativeBundle(); bundle != "" {
				if _, err := execx.Run(context.Background(), execx.Spec{Name: "/usr/bin/open", Args: []string{"-a", bundle, target}, Timeout: platform.ExecTimeout("open")}); err == nil {
					return
				}
			}
		}
		*start, startEvent = fallbackStart(cmd, target)
		startSet = true
	}

	// Per-user locations (§12.1): app data, caches, logs, preferences.
	// $STROM_CONFIG is honoured in every mode, the shell's included.
	treeTestMode = *testMode
	configDir, err := resolveConfigDir(*testMode)
	if err != nil {
		logger.Fatalf("config dir: %v", err)
	}
	dirs := appdirs.Default("")
	if *testMode || privateConfig {
		dirs = appdirs.Default(configDir)
	}
	dirs.AppSupport = configDir // the same folder the CLI looks in
	if err := appdirs.SecureAppSupport(configDir); err != nil {
		logger.Printf("app data folder: %v", err)
	}
	var logFile *appdirs.LogWriter
	logger, logFile = openLogger(dirs.LogFile(), logger)
	if logFile != nil {
		// fatal runtime errors land in strom.log too (in the app stderr goes nowhere)
		crashToLog(dirs.LogFile(), logger)
		logFile.OnRotate = func() { crashToLog(dirs.LogFile(), logger) }
	}
	log.SetOutput(logger.Writer()) // stray log.Printf / log.Fatal output, too
	safego.SetLogger(logger.Printf)
	logger.Printf("Strom %s (build %s) starting", version, build)
	fsapi.AppVersion, fsapi.AppBuild = version, build
	fsapi.SetAppLogger(logger)

	// STROM_SETTINGS_FILE=1 (tests) and $STROM_CONFIG keep the settings in configDir instead of the defaults domain
	useDefaults := runtime.GOOS == "darwin" && !*testMode && !privateConfig && os.Getenv("STROM_SETTINGS_FILE") != "1"
	settings := fsapi.NewSettings(fsapi.NewSettingsStore(configDir, useDefaults), configDir)
	if !startSet {
		// New window target from Settings › General (newWindow).
		eff, err := settings.Effective()
		if err != nil {
			logger.Printf("settings: %v", err)
			eff = fsapi.SettingsDefaults()
		}
		*start = fsapi.StartFolder(eff, home)
	}

	startDir, err := fsapi.ExpandPath(*start, home)
	if err != nil || !isDir(startDir) {
		logger.Printf("start folder is not a directory, using home")
		startDir = home
	}

	// Plain launch while Strom already runs: open a new tab there instead
	// (with $STROM_CONFIG: only an engine of that same private configuration).
	if (stable || privateConfig && !*testMode) && !*shell && flag.NArg() == 0 && !*reveal {
		if _, _, ok, _ := forwardToInstance(cliConfigDir(*testMode), false, startDir, home); ok {
			return
		}
	}

	// AD-2: one engine owns the data folder (strom.lock for our lifetime).
	lock, err := claimDataFolder(configDir, engineRole{headless: *headless, window: *shell || !*noBrowser}, startDir, logger)
	if errors.Is(err, errActivated) {
		logger.Printf("Strom already runs on this data folder: it opened %s", startDir)
		if *shell {
			fmt.Fprintln(os.Stdout, "STROM_ACTIVATED")
			os.Stdout.Sync()
		}
		return
	}
	if err != nil {
		logger.Printf("not starting: %v", err)
		fmt.Fprintf(os.Stderr, "strom: %v\n", err)
		if logFile != nil {
			logFile.Close()
		}
		os.Exit(1)
	}

	// AD-1: uiToken (page), clientToken (instance.json), shellToken (stdin handshake, --shell only).
	creds := fsapi.NewCredentials(*shell)

	ln, err := listen(stable, *port)
	if err != nil {
		logger.Fatalf("listen: %v", err)
	}
	actualPort := ln.Addr().(*net.TCPAddr).Port

	var lastPing atomic.Int64
	lastPing.Store(time.Now().UnixNano())
	var pinged atomic.Bool

	api := fsapi.New(fsapi.Options{
		Platform:  platform.New(*testMode, logger),
		Home:      home,
		ConfigDir: configDir,
		// Strom reads no folder (Strom Mind, Tree, Net) until the owner has chosen folders. The smoke
		// scripts' test mode starts with Documents, Desktop and Downloads as if he had chosen them,
		// unless STROM_TEST_PICK=1 asks for the app's real first start.
		PickFolders: !*testMode || os.Getenv("STROM_TEST_PICK") == "1",
		OnPing: func() {
			pinged.Store(true)
			lastPing.Store(time.Now().UnixNano())
		},
	})
	api.SetDirs(dirs)
	api.SetSettings(settings)

	static, err := fs.Sub(web.Static, "static")
	if err != nil {
		logger.Fatalf("embedded UI: %v", err)
	}

	mux := http.NewServeMux()
	mux.Handle("/api/", api)
	mux.Handle("/", staticHandler(static, creds, startDir))

	// the root context: jobs, Strom Mind and the watchers derive from it (§12.4)
	rootCtx, cancelRoot := context.WithCancel(context.Background())
	api.SetRootContext(rootCtx)
	srv := newHTTPServer(fsapi.GuardWith(creds, actualPort, mux), logger)
	eng := newEngine(logger, srv, api, cancelRoot)

	if startEvent != nil {
		api.QueueEvent(startEvent)
	}

	// instance.json lets `strom <path>` and `strom --mcp` talk to this server. It holds only the
	// clientToken, which reaches the CLI and agent routes and nothing else (AD-1).
	pid := os.Getpid()
	if _, err := cli.WriteIfFree(configDir, cli.Instance{Port: actualPort, Token: creds.Client, PID: pid, Headless: *headless}, time.Second); err != nil {
		logger.Printf("instance file: %v", err)
	}
	// step 5 of the shutdown (release), in order: instance.json, then the data folder (AD-2)
	eng.release = append(eng.release, func() { cli.Remove(configDir, pid) }, lock.Release)

	// "Quit Strom" in the UI (App Review 2.4.5(iii)): the same ordered shutdown.
	api.SetQuitHandler(func() {
		logger.Printf("quit requested, exiting")
		eng.requestStop("quit requested", 0)
	})
	sigs := make(chan os.Signal, 2)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	eng.handleSignals(sigs)

	// The launch URL carries the launch key (?k=): only a page loaded with it gets the uiToken.
	// stdout reaches only whoever started us (the Swift shell's pipe, the MCP server, a test,
	// or the terminal), so this key stays valid for the whole run.
	url := fmt.Sprintf("http://127.0.0.1:%d/", actualPort)
	fmt.Fprintf(os.Stdout, "STROM_URL=%s?k=%s\n", url, creds.LaunchKey())
	os.Stdout.Sync()
	// A browser gets its URL on its command line, which other programs can read in the process
	// list: each window the engine opens gets its own single-use key.
	browserURL := func() string { return url + "?k=" + creds.MintLaunchKey() }

	if *headless {
		// AD-2: the Strom app takes the data folder over (POST /api/handover).
		// The ordered shutdown (§12.4) saves, removes instance.json and then
		// releases strom.lock, so the app's engine can take it.
		api.SetHandoverHandler(func() {
			logger.Printf("handing the data folder over to the Strom app, exiting")
			eng.requestStop("handover to the Strom app", 0)
		})
		// The agent's MCP server holds our stdin pipe: exit when it goes away.
		if fi, err := os.Stdin.Stat(); err == nil && fi.Mode()&os.ModeNamedPipe != 0 {
			safego.Detached("stdin", func() {
				_, _ = io.Copy(io.Discard, os.Stdin)
				logger.Printf("the agent closed the pipe, exiting")
				eng.requestStop("the agent closed the pipe", 0)
			})
		}
	}

	if *idle > 0 {
		safego.Detached("idle", func() {
			watchIdle(*idle, &lastPing, &pinged, logger, func() bool { return api.EventClients() > 0 },
				func() { eng.requestStop("idle", 0) })
		})
	}

	if *shell {
		// The native app reads our stdout: ask it to show its window when a
		// CLI request arrives while no page is connected (QA2-09), and exit
		// when the app goes away (its end of our stdin closes).
		api.SetWindowLauncher(func() {
			fmt.Fprintln(os.Stdout, "STROM_SHOW")
			os.Stdout.Sync()
		})
		safego.Detached("stdin", func() {
			in := bufio.NewReaderSize(os.Stdin, 4096)
			readShellHandshake(in, creds, logger)
			_, _ = io.Copy(io.Discard, in)
			logger.Printf("native app closed the pipe, exiting")
			eng.requestStop("native app closed the pipe", 0)
		})
	}

	if !*noBrowser {
		// A CLI request while no window is connected opens a new one (QA2-09).
		api.SetWindowLauncher(func() {
			if err := platform.LaunchBrowser(browserURL(), logger); err != nil {
				logger.Printf("could not open browser: %v", err)
			}
		})
		safego.Detached("browser", func() {
			if err := platform.LaunchBrowser(browserURL(), logger); err != nil {
				logger.Printf("could not open browser: %v (open the STROM_URL printed on stdout manually)", err)
			}
		})
	}

	code := eng.run(func() error { return srv.Serve(ln) })
	if logFile != nil {
		logFile.Close()
	}
	os.Exit(code)
}

// openLogger switches logging to the rotating log file (§12.1: 1 MB × 3,
// tokens redacted). When stderr is a terminal the log is mirrored there.
// On failure the fallback logger (stderr) is kept.
func openLogger(path string, fallback *log.Logger) (*log.Logger, *appdirs.LogWriter) {
	lw, err := appdirs.OpenLog(path)
	if err != nil {
		fallback.Printf("log file: %v", err)
		return fallback, nil
	}
	var w io.Writer = lw
	if fi, err := os.Stderr.Stat(); err == nil && fi.Mode()&os.ModeCharDevice != 0 {
		w = io.MultiWriter(lw, appdirs.RedactWriter{W: os.Stderr})
	}
	w = io.MultiWriter(w, safego.LogTap{}) // error lines → last errors (/api/diagnostics)
	return log.New(w, "", log.LstdFlags), lw
}

// stablePorts are tried in order for a normal app launch.
var stablePorts = []int{47321, 47322, 47323, 47324, 47325, 47326, 47327, 47328, 47329, 47330}

// listen opens 127.0.0.1:port; with stable it tries stablePorts first and
// falls back to a random port.
func listen(stable bool, port int) (net.Listener, error) {
	if stable {
		for _, p := range stablePorts {
			if ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p)); err == nil {
				return ln, nil
			}
		}
		port = 0
	}
	return net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
}

// cliConfigDir is where instance.json is looked up: $STROM_CONFIG when set
// (the smoke test runs `strom <path>` without --test), else the user config
// dir. In --test mode without $STROM_CONFIG the server uses a private temp
// dir, so there is nothing to find ("").
func cliConfigDir(testMode bool) string {
	if d := privateConfigDir(); d != "" {
		return d
	}
	if testMode {
		return ""
	}
	return fsapi.DefaultConfigDir()
}

// forwardToInstance resolves the CLI target (relative to the working
// directory, ~ expanded) and sends it to a live instance. It returns the
// remote command, the absolute target and whether the instance took over.
// rejected is non-nil when an instance is running but refused the request.
func forwardToInstance(configDir string, reveal bool, arg, home string) (cmd, target string, ok bool, rejected error) {
	cmd = "open"
	if reveal {
		cmd = "reveal"
	}
	if arg == "" {
		arg = "."
	}
	target, err := fsapi.ExpandPath(arg, home)
	if err != nil {
		return cmd, arg, false, nil
	}
	if configDir == "" {
		return cmd, target, false, nil
	}
	err = cli.Forward(configDir, cmd, target, 3*time.Second)
	var rej *cli.RejectedError
	if errors.As(err, &rej) {
		return cmd, target, false, rej
	}
	return cmd, target, err == nil, nil
}

// invokedAsCommand reports whether argv0 is Strom's command-line entry
// point: the bundle's strom-cli link, or a link named strom that leads to
// this program (install-cli.sh, the Homebrew cask and the formula all name
// the command `strom`). A file that is itself named strom is not: it is the
// browser-window variant's bundle executable, which Finder starts without
// arguments in "/", or a development build. Those launch as before.
func invokedAsCommand(argv0 string) bool {
	switch filepath.Base(argv0) {
	case "strom-cli":
		return true
	case "strom":
	default:
		return false
	}
	p := argv0
	if !strings.ContainsRune(p, filepath.Separator) {
		// a bare name: the shell found it on $PATH, so look where it did
		// (only to read where the name points; nothing is started)
		p = ""
		for _, d := range filepath.SplitList(os.Getenv("PATH")) {
			if !filepath.IsAbs(d) {
				continue
			}
			c := filepath.Join(d, argv0)
			if fi, err := os.Stat(c); err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&0o111 != 0 {
				p = c
				break
			}
		}
		if p == "" {
			return false
		}
	}
	if fi, err := os.Lstat(p); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		return false
	}
	self, err := os.Executable()
	if err != nil {
		return false
	}
	a, err1 := os.Stat(p)
	b, err2 := os.Stat(self)
	return err1 == nil && err2 == nil && os.SameFile(a, b)
}

// fallbackStart returns the --start folder for a new instance when no
// running one took the CLI request, plus an event that selects the file
// once the window connects (nil when target is simply a folder to open).
func fallbackStart(cmd, target string) (string, map[string]any) {
	fi, err := os.Stat(target)
	if err != nil {
		return filepath.Dir(target), nil
	}
	if fi.IsDir() && cmd == "open" {
		return target, nil
	}
	return filepath.Dir(target), map[string]any{"type": "reveal", "path": target}
}

// watchIdle exits the process when no ping arrived within idle. Before the
// first ping a longer grace period (at least 60 s) applies so a slow browser
// start does not kill the server. While alive() reports true (an open SSE
// stream) the timer is paused, so a minimized window whose JS timers Chrome
// throttles does not lose its server.
func watchIdle(idle time.Duration, lastPing *atomic.Int64, pinged *atomic.Bool, logger *log.Logger, alive func() bool, exit func()) {
	tick := min(idle/4, time.Second)
	if tick <= 0 {
		tick = 100 * time.Millisecond
	}
	for range time.Tick(tick) {
		if alive != nil && alive() {
			lastPing.Store(time.Now().UnixNano())
			pinged.Store(true)
			continue
		}
		limit := idle
		if !pinged.Load() {
			limit = max(idle, 60*time.Second)
		}
		if time.Since(time.Unix(0, lastPing.Load())) > limit {
			logger.Printf("no heartbeat for %s, exiting", limit)
			exit()
			return
		}
	}
}

// readShellHandshake reads the first line the Swift shell writes to our stdin:
// {"v":1,"shellToken":"…","launchKey":"…"} (AD-1). A shell that sends nothing
// (Strom 1.2.0 and older) leaves this blocked until it closes the pipe, and the
// engine keeps the compatibility path for the native bridge (fsapi/auth.go).
// After a valid handshake the engine prints STROM_HANDSHAKE=ok; from then on the
// native bridge answers to the shellToken only.
func readShellHandshake(in *bufio.Reader, creds *fsapi.Credentials, logger *log.Logger) {
	line, err := in.ReadSlice('\n')
	if len(bytes.TrimSpace(line)) == 0 && err != nil {
		return // pipe closed without a line
	}
	if err != nil && err != io.EOF {
		logger.Printf("shell handshake: first line unreadable (%v), ignored", err)
		return
	}
	if err := creds.ApplyHandshake(bytes.TrimSpace(line)); err != nil {
		logger.Printf("shell handshake: %v, ignored", err)
		return
	}
	caps := strings.Join(creds.ShellCaps(), ", ")
	if caps == "" {
		caps = "none"
	}
	logger.Printf("shell handshake accepted: the native bridge now needs the shell's token (native services: %s)", caps)
	fmt.Fprintln(os.Stdout, "STROM_HANDSHAKE=ok")
	os.Stdout.Sync()
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

var (
	headTag       = regexp.MustCompile(`(?i)<head(\s[^>]*)?>`)
	existingMetas = regexp.MustCompile(`(?is)<meta\s[^>]*name\s*=\s*["']?strom-(token|start)["']?[^>]*>`)
)

// injectMeta removes any existing strom-token/strom-start meta tags and
// inserts fresh ones right after <head>.
func injectMeta(page []byte, token, start string) []byte {
	page = existingMetas.ReplaceAll(page, nil)
	metas := []byte(fmt.Sprintf(`<meta name="strom-token" content="%s"><meta name="strom-start" content="%s">`,
		html.EscapeString(token), html.EscapeString(start)))
	if loc := headTag.FindIndex(page); loc != nil {
		out := make([]byte, 0, len(page)+len(metas))
		out = append(out, page[:loc[1]]...)
		out = append(out, metas...)
		return append(out, page[loc[1]:]...)
	}
	return append(metas, page...)
}

var contentTypes = map[string]string{
	".html":  "text/html; charset=utf-8",
	".css":   "text/css; charset=utf-8",
	".js":    "text/javascript; charset=utf-8",
	".mjs":   "text/javascript; charset=utf-8",
	".json":  "application/json; charset=utf-8",
	".svg":   "image/svg+xml",
	".png":   "image/png",
	".ico":   "image/x-icon",
	".woff2": "font/woff2",
	".txt":   "text/plain; charset=utf-8",
}

func contentType(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if ct, ok := contentTypes[ext]; ok {
		return ct
	}
	if ct := mime.TypeByExtension(ext); ct != "" {
		return ct
	}
	return "application/octet-stream"
}

func noCache(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
}

// staticHandler serves the embedded UI. index.html gets the start folder and,
// only when the request carries a valid launch key (?k=, AD-1), the uiToken;
// without it the page shows how to open Strom.
func staticHandler(static fs.FS, creds *fsapi.Credentials, start string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}
		data, err := fs.ReadFile(static, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if name == treeTestFlag {
			// The tree lets its tests look inside only when the engine itself runs in test mode
			// (--test: private folders, nothing opens). In the app this file is always empty.
			data = nil
			if treeTestMode {
				data = []byte("window.__STROM_TEST = true;\n")
			}
		}
		if name == "index.html" {
			token := ""
			if creds.CheckLaunchKey(r.URL.Query().Get("k"), r.Method == http.MethodGet) {
				token = creds.UI
			}
			data = injectMeta(data, token, start)
		}
		noCache(w)
		w.Header().Set("Content-Type", contentType(name))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		if strings.HasSuffix(name, ".html") {
			w.Header().Set("Content-Security-Policy", indexCSP)
		}
		if name == treePage {
			// the tree view is shown inside Strom's own window, in a frame of the same origin, and nowhere else
			w.Header().Set("X-Frame-Options", "SAMEORIGIN")
			w.Header().Set("Content-Security-Policy", treeCSP)
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	})
}

// nativeBundle returns the path of the enclosing Strom.app when it contains
// the native window app (Contents/MacOS/Strom next to this binary), else "".
func nativeBundle() string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	macos := filepath.Dir(exe)
	app := filepath.Dir(filepath.Dir(macos))
	if filepath.Base(filepath.Dir(macos)) != "Contents" || !strings.HasSuffix(app, ".app") {
		return ""
	}
	self, err1 := os.Stat(exe)
	shellBin, err2 := os.Stat(filepath.Join(macos, "Strom"))
	if err1 != nil || err2 != nil || os.SameFile(self, shellBin) || shellBin.Mode()&0o111 == 0 {
		return "" // case-insensitive FS: "Strom" may just be this binary
	}
	return app
}
