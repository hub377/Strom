package fsapi

// Automations / actions (DESIGN 9.4 / feature N): user scripts in
// <config>/actions, built-in actions and Apple Shortcuts.
//
//   GET  /api/actions             list
//   POST /api/actions/run         run one action on a selection
//   POST /api/actions/reveal-dir  create + show the actions folder

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"strom/internal/execx"
	"strom/internal/platform"
	"strom/internal/safego"
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		get("/api/actions", a.actionsList)
		post("/api/actions/run", a.actionsRun)
		post("/api/actions/reveal-dir", a.actionsRevealDir)
	})
}

var (
	// actTimeout limits one action run (tests may lower it).
	actTimeout = 120 * time.Second
	// actOutputCap caps captured stdout and stderr each.
	actOutputCap = 64 << 10
	// actToolDirs are searched, in order, for the tools actions use
	// (python3, sips, xattr, …): Homebrew, then the system. Never $PATH
	// (AD-9). Tests override it.
	actToolDirs = append(filepath.SplitList(actExtraPath), execx.SystemDirs...)
)

const (
	actHeaderLines = 20
	actExtraPath   = "/opt/homebrew/bin:/usr/local/bin"
)

// Action is one entry of GET /api/actions.
type Action struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Icon      string   `json:"icon"`
	Applies   string   `json:"applies"` // files | folders | any | none
	Ext       []string `json:"ext"`
	Source    string   `json:"source"` // builtin | script | shortcut
	Available bool     `json:"available"`
	// Blocked is the reason a script is refused (unsafe permissions or
	// owner); empty for runnable actions. Run returns 403 while blocked.
	Blocked string `json:"blocked,omitempty"`
	// Confirm is true for actions that need "confirmed":true in the run
	// request (Remove quarantine).
	Confirm bool `json:"confirm,omitempty"`

	file    string                                                       // script path
	run     func(ctx context.Context, paths []string, cwd string) actRun // builtin
	example bool                                                         // builtin listed only with the exampleActions setting
}

// ActionsDir is <ConfigDir>/actions.
func (a *API) ActionsDir() string { return filepath.Join(a.opts.ConfigDir, "actions") }

func (a *API) actTestMode() bool {
	_, ok := a.opts.Platform.(*platform.Test)
	return ok
}

// ---------------------------------------------------------------- listing

func (a *API) allActions() []Action {
	var out []Action
	out = append(out, a.builtinActions()...)
	out = append(out, a.scriptActions()...)
	out = append(out, a.shortcutActions()...)
	return out
}

func (a *API) findAction(id string) (Action, bool) {
	switch {
	case strings.HasPrefix(id, "builtin:"):
		for _, ac := range a.builtinActions() {
			if ac.ID == id {
				return ac, true
			}
		}
	case strings.HasPrefix(id, "script:"):
		name := strings.TrimPrefix(id, "script:")
		if name == "" || strings.ContainsRune(name, '/') || name == "." || name == ".." {
			return Action{}, false
		}
		if ac, ok := a.scriptAction(name); ok {
			return ac, true
		}
	case strings.HasPrefix(id, "shortcut:"):
		for _, ac := range a.shortcutActions() {
			if ac.ID == id {
				return ac, true
			}
		}
	}
	return Action{}, false
}

func (a *API) actionsList(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"actions":            a.allActions(),
		"dir":                a.ActionsDir(),
		"shortcutsAvailable": a.shortcutsAvailable(),
	})
}

// scriptActions lists the scripts in the actions folder, sorted by name.
func (a *API) scriptActions() []Action {
	des, err := os.ReadDir(a.ActionsDir())
	if err != nil {
		return nil
	}
	var out []Action
	for _, de := range des {
		if ac, ok := a.scriptAction(de.Name()); ok {
			out = append(out, ac)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return lessName(out[i].Name, out[j].Name) })
	return out
}

// actScriptExts are run through an interpreter even without the exec bit.
var actScriptExts = map[string]bool{"sh": true, "bash": true, "zsh": true, "py": true, "command": true}

// scriptAction parses one file of the actions folder.
func (a *API) scriptAction(name string) (Action, bool) {
	if strings.HasPrefix(name, ".") {
		return Action{}, false
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".txt", ".rtf", ".json", ".plist":
		return Action{}, false
	}
	p := filepath.Join(a.ActionsDir(), name)
	fi, err := os.Stat(p)
	if err != nil || !fi.Mode().IsRegular() {
		return Action{}, false
	}
	hdr, shebang := readActionHeader(p)
	if fi.Mode().Perm()&0o111 == 0 && !actScriptExts[extOf(name)] && shebang == "" {
		return Action{}, false
	}
	ac := Action{
		ID:        "script:" + name,
		Name:      hdr["name"],
		Icon:      hdr["icon"],
		Applies:   normApplies(hdr["applies"], "any"),
		Ext:       parseExtList(hdr["ext"]),
		Source:    "script",
		Available: true,
		Blocked:   actScriptBlocked(a.opts.ConfigDir, a.ActionsDir(), p),
		file:      p,
	}
	if ac.Name == "" {
		ac.Name, _ = platform.SplitName(name)
	}
	if ac.Icon == "" {
		ac.Icon = "script"
	}
	return ac, true
}

// readActionHeader parses `strom-<key>: value` comments in the first 20
// lines and returns them plus the shebang line ("" if none).
func readActionHeader(p string) (map[string]string, string) {
	out := map[string]string{}
	f, err := os.Open(p)
	if err != nil {
		return out, ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 4096), 64<<10)
	shebang := ""
	for n := 0; n < actHeaderLines && sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if n == 0 {
			line = strings.TrimPrefix(line, "\uFEFF")
			if strings.HasPrefix(line, "#!") {
				shebang = strings.TrimSpace(line[2:])
				continue
			}
		}
		// comment markers of sh/py/zsh/ruby (#), AppleScript/JS/Lua (--, //)
		var body string
		switch {
		case strings.HasPrefix(line, "#"):
			body = line[1:]
		case strings.HasPrefix(line, "//"), strings.HasPrefix(line, "--"):
			body = line[2:]
		default:
			continue
		}
		body = strings.TrimSpace(body)
		if !strings.HasPrefix(strings.ToLower(body), "strom-") {
			continue
		}
		k, v, ok := strings.Cut(body[len("strom-"):], ":")
		if !ok {
			continue
		}
		// strip trailing "# comment" on the value (as in the docs example)
		if i := strings.Index(v, " #"); i >= 0 {
			v = v[:i]
		}
		k = strings.ToLower(strings.TrimSpace(k))
		if _, dup := out[k]; !dup {
			out[k] = strings.TrimSpace(v)
		}
	}
	return out, shebang
}

func normApplies(v, def string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "files", "file":
		return "files"
	case "folders", "folder", "dirs", "dir":
		return "folders"
	case "any", "all":
		return "any"
	case "none":
		return "none"
	}
	return def
}

func parseExtList(v string) []string {
	out := []string{}
	for _, f := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		f = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(f), "."))
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}

// ---------------------------------------------------------------- running

type actRun struct {
	OK        bool   `json:"ok"`
	Code      int    `json:"code"`
	Stdout    string `json:"stdout"`
	Stderr    string `json:"stderr"`
	Ms        int64  `json:"ms"`
	Clipboard string `json:"clipboard,omitempty"`
	// Select lists existing files the action reported or produced (stdout
	// lines that are paths, `shortcuts run -o` output, built-in outputs);
	// the UI selects them (DESIGN §16.6).
	Select []string `json:"select,omitempty"`
}

func (a *API) actionsRun(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID        string   `json:"id"`
		Paths     []string `json:"paths"`
		Cwd       string   `json:"cwd"`
		Confirmed bool     `json:"confirmed"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	ac, ok := a.findAction(req.ID)
	if !ok {
		writeErr(w, http.StatusNotFound, "Unknown action: "+req.ID)
		return
	}
	if !ac.Available {
		writeErr(w, http.StatusBadRequest, "The action “"+ac.Name+"” is not available on this system")
		return
	}
	if ac.Blocked != "" {
		writeErr(w, http.StatusForbidden, "The action “"+ac.Name+"” was not run: "+ac.Blocked)
		return
	}
	if ac.Confirm && !req.Confirmed {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error":                "Removing the quarantine attribute skips the Gatekeeper check for these items. Confirm to continue.",
			"confirmationRequired": true,
		})
		return
	}
	paths := make([]string, 0, len(req.Paths))
	for _, p := range req.Paths {
		cp, err := a.cleanPath(p)
		if err != nil {
			fail(w, err)
			return
		}
		if toolsInArchive(cp) {
			fail(w, errReadOnly())
			return
		}
		paths = append(paths, cp)
	}
	cwd := strings.TrimSpace(req.Cwd)
	if cwd == "" {
		if len(paths) > 0 {
			cwd = filepath.Dir(paths[0])
		} else {
			cwd = a.opts.Home
		}
	}
	cwd, err := a.cleanPath(cwd)
	if err != nil {
		fail(w, err)
		return
	}
	if toolsInArchive(cwd) {
		fail(w, errReadOnly())
		return
	}
	if err := requireDir(cwd); err != nil {
		fail(w, err)
		return
	}
	if (ac.Confirm || (ac.Applies != "none" && ac.Applies != "any")) && len(paths) == 0 {
		writeErr(w, http.StatusBadRequest, "This action needs selected items")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), actTimeout)
	defer cancel()
	var res actRun
	switch {
	case ac.run != nil:
		res = ac.run(ctx, paths, cwd)
	case ac.file != "":
		argv, err := actInterpreter(ac.file)
		if err != nil {
			res = actRun{Code: -1, Stderr: err.Error()}
			break
		}
		res = actExec(ctx, append(argv, paths...), cwd, paths)
	default:
		res = a.runShortcut(ctx, strings.TrimPrefix(ac.ID, "shortcut:"), paths, cwd)
	}
	if ac.run == nil { // scripts and shortcuts: file paths printed on stdout
		res.Select = actMergeSelect(res.Select, actPathsFromText(res.Stdout, a.opts.Home))
	}
	dirs := []string{cwd}
	for _, p := range paths {
		dirs = append(dirs, filepath.Dir(p))
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			dirs = append(dirs, p)
		}
	}
	a.NotifyChanged(dirs...)
	writeJSON(w, http.StatusOK, res)
}

// actInterpreter returns the argv prefix that runs script p.
func actInterpreter(p string) ([]string, error) {
	fi, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	_, shebang := readActionHeader(p)
	if fi.Mode().Perm()&0o111 != 0 && (shebang != "" || !actScriptExts[extOf(p)]) {
		return []string{p}, nil
	}
	// No exec bit, or an executable script without a #! line (which the
	// kernel refuses with ENOEXEC): pick the interpreter by extension.
	switch extOf(p) {
	case "sh", "command":
		return []string{"/bin/sh", p}, nil
	case "bash":
		return []string{"/bin/bash", p}, nil
	case "zsh":
		return []string{"/bin/zsh", p}, nil
	case "py":
		py, err := actLookPath("python3")
		if err != nil {
			return nil, errors.New("python3 was not found")
		}
		return []string{py, p}, nil
	}
	if shebang != "" {
		f := strings.Fields(shebang)
		if len(f) > 0 {
			// "#!/usr/bin/env python3" → [/usr/bin/env python3 p]
			return append(f[:min(len(f), 2):min(len(f), 2)], p), nil
		}
	}
	return nil, fmt.Errorf("script %s is not executable (chmod +x)", filepath.Base(p))
}

// actPath is the PATH of action scripts: the Homebrew locations, then the
// system folders (the classic minimal-PATH trap of Quick Actions).
func actPath() string {
	return actExtraPath + ":" + execx.DefaultPATH
}

// actLookPath resolves a tool in actToolDirs (an absolute name is checked
// as is). Never $PATH.
func actLookPath(name string) (string, error) {
	return execx.Find(name, actToolDirs...)
}

// actSelEnvMax is the largest selection passed in STROM_SELECTION; bigger
// selections go to a temp file named by STROM_SELECTION_FILE (QA2-21: the
// paths are also in argv, and argv + environment share ARG_MAX).
var actSelEnvMax = 256 << 10

// actArgMax is the argv + environment budget (macOS ARG_MAX is 1 MiB),
// minus a safety margin.
var actArgMax = 1<<20 - 32<<10

const actTooManyMsg = "Too many items are selected for this action (the argument list would be too long). Select fewer items and run it again."

// actEnv builds the child environment: the minimal one of internal/execx
// (HOME, USER, language, TMPDIR, …; nothing else of Strom's environment)
// plus PATH, PWD, STROM_DIR and the selection. With selFile set,
// STROM_SELECTION is replaced by STROM_SELECTION_FILE.
func actEnv(cwd string, sel []string, selFile string) []string {
	extra := []string{"PATH=" + actPath(), "PWD=" + cwd, "STROM_DIR=" + cwd}
	if selFile != "" {
		extra = append(extra, "STROM_SELECTION_FILE="+selFile)
	} else {
		extra = append(extra, "STROM_SELECTION="+strings.Join(sel, "\n"))
	}
	return execx.MinimalEnv(extra...)
}

func actArgBytes(list []string) int {
	n := 0
	for _, a := range list {
		n += len(a) + 1 + 8 // string + NUL + pointer
	}
	return n
}

// actDrainGrace is how long a finished run waits for the end of its output
// when a background process the script started still holds the pipe.
var actDrainGrace = 200 * time.Millisecond

// actOutput is one output stream (stdout or stderr) of an action: a pipe
// whose write end the child gets as a file, and a reader that keeps the
// first max+1 bytes and discards everything after them. The output is
// bounded where it is written, not only where it is read back: a script
// that prints without end costs neither disk nor memory, and neither does a
// background process it started that inherits the pipe and keeps printing
// after the script ended.
type actOutput struct {
	mu   sync.Mutex
	buf  execx.CapBuffer
	max  int
	done chan struct{} // closed when every writer has closed the pipe
}

// actPipe returns the write end for the child (the caller closes it once
// the child has started, or on failure) and the stream that drains the
// read end until its last writer is gone.
func actPipe(max int) (*os.File, *actOutput, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return nil, nil, err
	}
	o := &actOutput{buf: execx.CapBuffer{Max: max + 1}, max: max, done: make(chan struct{})}
	// Detached: a background process of the script may hold the write end
	// for as long as it lives; the reader keeps draining (and discarding)
	// until then, so that process is never blocked by a full pipe nor
	// stopped by a closed one while Strom runs.
	safego.Detached("actions.output", func() {
		defer close(o.done)
		defer r.Close()
		b := make([]byte, 32<<10)
		for {
			n, err := r.Read(b)
			if n > 0 {
				o.mu.Lock()
				o.buf.Write(b[:n])
				o.mu.Unlock()
			}
			if err != nil {
				return
			}
		}
	})
	return w, o, nil
}

// text waits until every writer has closed the pipe or until deadline (a
// background process still holds it), then returns what was kept, marked
// when more was printed. Later output is discarded.
func (o *actOutput) text(deadline time.Time) string {
	t := time.NewTimer(time.Until(deadline))
	select {
	case <-o.done:
	case <-t.C:
	}
	t.Stop()
	o.mu.Lock()
	b := append([]byte(nil), o.buf.Bytes()...)
	o.buf = execx.CapBuffer{} // Max 0: nothing more is kept
	o.mu.Unlock()
	truncated := len(b) > o.max
	if truncated {
		b = b[:o.max]
	}
	s := strings.ToValidUTF8(string(b), "\uFFFD")
	if truncated {
		s += "\n… (output truncated)"
	}
	return s
}

// actExec runs argv in cwd with the action environment.
//
// stdout/stderr are pipes that Strom creates and drains itself (actPipe)
// and hands to the child as files. Background processes started by the
// script (`cmd &`, nohup) inherit them; Wait still returns when the script
// exits, not when they do, and does not fail with "WaitDelay expired"
// although the script itself succeeded (QA2-11), as it would with the
// pipes os/exec creates and copies itself.
func actExec(ctx context.Context, argv []string, cwd string, sel []string) actRun {
	start := time.Now()
	fail := func(msg string) actRun {
		return actRun{Code: -1, Stderr: msg, Ms: time.Since(start).Milliseconds()}
	}
	bin, err := actLookPath(argv[0])
	if err != nil {
		return fail(fmt.Sprintf("%s was not found", argv[0]))
	}
	selFile := ""
	if joined := strings.Join(sel, "\n"); len(joined) > actSelEnvMax {
		f, err := os.CreateTemp("", "strom-selection-*.txt") // 0600
		if err != nil {
			return fail("cannot write the selection file: " + err.Error())
		}
		selFile = f.Name()
		_, err = f.WriteString(joined + "\n")
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		defer os.Remove(selFile)
		if err != nil {
			return fail("cannot write the selection file: " + err.Error())
		}
	}
	env := actEnv(cwd, sel, selFile)
	if actArgBytes(argv)+actArgBytes(env) > actArgMax {
		return fail(actTooManyMsg)
	}
	outW, out, err := actPipe(actOutputCap)
	if err != nil {
		return fail(err.Error())
	}
	errW, errOut, err := actPipe(actOutputCap)
	if err != nil {
		outW.Close()
		return fail(err.Error())
	}
	// Strom's copies of the write ends are closed once the child has them
	// (or did not start): from then on only the child and what it starts
	// hold them, and the readers see the end of the output when they exit.
	closeW := func() { outW.Close(); errW.Close() }

	// Own process group, killed as a whole when ctx ends; stdin /dev/null.
	cmd, err := execx.Command(ctx, execx.Spec{Name: bin, Args: argv[1:], Argv0: argv[0], Dir: cwd, Env: env,
		Stdout: outW, Stderr: errW})
	if err != nil {
		closeW()
		return fail(err.Error())
	}
	err = cmd.Start()
	closeW()
	if err == nil {
		err = cmd.Wait()
	}
	res := actRun{Ms: time.Since(start).Milliseconds()}
	drain := time.Now().Add(actDrainGrace)
	res.Stdout = out.text(drain)
	res.Stderr = errOut.text(drain)
	exitedOK := cmd.ProcessState != nil && cmd.ProcessState.Success()
	switch {
	case err == nil, errors.Is(err, exec.ErrWaitDelay) && exitedOK:
		res.OK = true
	case ctx.Err() == context.DeadlineExceeded:
		res.Code = -1
		res.Stderr = strings.TrimRight(res.Stderr+"\n", "\n") + fmt.Sprintf("\nTime limit exceeded (%s)", actTimeout)
		res.Stderr = strings.TrimLeft(res.Stderr, "\n")
	case errors.Is(err, syscall.E2BIG):
		res.Code = -1
		res.Stderr = actTooManyMsg
	default:
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			res.Code = ee.ExitCode()
		} else {
			res.Code = -1
			if res.Stderr != "" {
				res.Stderr += "\n"
			}
			res.Stderr += err.Error()
		}
	}
	return res
}

// ---------------------------------------------------------------- reveal-dir

func (a *API) actionsRevealDir(w http.ResponseWriter, r *http.Request) {
	dir, err := a.ensureActionsDir()
	if err != nil {
		fail(w, err)
		return
	}
	if err := a.opts.Platform.Reveal(dir); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "dir": dir})
}

// ensureActionsDir creates the actions folder with README.md and the sample
// script (each only if missing).
func (a *API) ensureActionsDir() (string, error) {
	dir := a.ActionsDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	// Private folder: scripts in a folder others can write to are refused.
	if fi, err := os.Stat(dir); err == nil && fi.Mode().Perm() != 0o700 {
		os.Chmod(dir, 0o700)
	}
	files := []struct {
		name, body string
		mode       os.FileMode
	}{
		{"README.md", actReadme, 0o644},
		{actSampleName, actSampleScript, 0o755},
	}
	for _, f := range files {
		p := filepath.Join(dir, f.name)
		if _, err := os.Lstat(p); err == nil {
			continue
		}
		if err := os.WriteFile(p, []byte(f.body), f.mode); err != nil {
			return "", err
		}
		os.Chmod(p, f.mode) // umask-independent
	}
	return dir, nil
}
