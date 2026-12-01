package fsapi

// Spotlight search for /api/search (DESIGN §15.4).
//
//   GET /api/search?path=P&q=Q&hidden=0|1&limit=500&content=0|1&engine=auto|spotlight|walk
//   → {"path":P,"q":Q,"entries":[Entry...],"truncated":bool,"engine":"spotlight"|"walk"}
//
// engine=auto (default):
//   names    — `mdfind -onlyin P -name Q`; falls back to the walk when mdfind
//              is missing, fails, or returns 0 usable results (unindexed
//              volume).
//   content  — `mdfind -onlyin P Q` (contents & metadata); without Spotlight
//              → 501 {"error":"Content search needs Spotlight"}; mdfind
//              failing → 502.
// engine=spotlight: like auto but never falls back (names without mdfind →
//   501 "Spotlight is not available"; 0 results are returned as such).
// engine=walk: the breadth-first walk; content=1 → 501.
// Archive paths always walk (content=1 inside archives → 501).
//
// mdfind runs with a 10 s timeout; on timeout the lines read so far are used
// and truncated=true. Results are filtered: strictly under P (also when
// Spotlight reports the resolved path, e.g. /private/var for /var), the
// hidden rule (no component starting with "." unless hidden=1), and nothing
// inside packages (the search root itself may be inside one); then stat'ed
// into Entries (vanished items are skipped), sorted shallow-first and cut at
// limit.
//
// mdfind binary: $STROM_MDFIND (test hook, any OS and mode), else on macOS
// outside --test /usr/bin/mdfind; nothing otherwise.

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"strom/internal/platform"
)

// mdfindTimeout bounds one mdfind run (tests shorten it).
var mdfindTimeout = platform.ExecTimeout("mdfind")

// mdfindMaxOutput caps the bytes read from mdfind.
const mdfindMaxOutput = 32 << 20

const (
	engineSpotlight = "spotlight"
	engineWalk      = "walk"
)

var (
	errNoSpotlight      = errors.New("spotlight unavailable")
	errContentSpotlight = &httpError{http.StatusNotImplemented, "Content search needs Spotlight"}
	errSpotlightMissing = &httpError{http.StatusNotImplemented, "Spotlight is not available"}
)

// mdfindPath returns the mdfind binary to use, or "".
func (a *API) mdfindPath() string {
	if p := os.Getenv("STROM_MDFIND"); p != "" {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p
		}
		return ""
	}
	if a.actTestMode() || sysGOOS != "darwin" {
		return ""
	}
	if fi, err := os.Stat("/usr/bin/mdfind"); err == nil && !fi.IsDir() {
		return "/usr/bin/mdfind"
	}
	if p, err := exec.LookPath("mdfind"); err == nil {
		return p
	}
	return ""
}

// capBuffer is a bytes.Buffer that silently stops growing at max.
type capBuffer struct {
	bytes.Buffer
	max  int
	full bool
}

func (c *capBuffer) Write(p []byte) (int, error) {
	if room := c.max - c.Len(); room < len(p) {
		c.full = true
		if room > 0 {
			c.Buffer.Write(p[:room])
		}
		return len(p), nil
	}
	return c.Buffer.Write(p)
}

// runMdfind runs mdfind and returns its output lines. partial is true when
// the output is incomplete (timeout or output cap).
func runMdfind(ctx context.Context, bin, root, q string, content bool) (lines []string, partial bool, err error) {
	args := []string{"-onlyin", root}
	if content {
		if strings.HasPrefix(q, "-") {
			// would be read as an option: search for it as a phrase
			q = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(q) + `"`
		}
		args = append(args, q)
	} else {
		args = append(args, "-name", q)
	}
	return runMdfindArgs(ctx, bin, args)
}

// runMdfindArgs runs mdfind with the given arguments (see runMdfind).
func runMdfindArgs(ctx context.Context, bin string, args []string) (lines []string, partial bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, mdfindTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	out := &capBuffer{max: mdfindMaxOutput}
	errOut := &capBuffer{max: 4096}
	cmd.Stdout, cmd.Stderr = out, errOut
	runErr := cmd.Run()
	timedOut := errors.Is(ctx.Err(), context.DeadlineExceeded)
	if runErr != nil && !timedOut {
		if ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		msg := strings.TrimSpace(errOut.String())
		if msg == "" {
			msg = runErr.Error()
		}
		return nil, false, errors.New(msg)
	}
	data := out.String()
	partial = timedOut || out.full
	if partial {
		// drop a possibly cut last line
		if i := strings.LastIndexByte(data, '\n'); i >= 0 {
			data = data[:i]
		} else {
			data = ""
		}
	}
	for _, l := range strings.Split(data, "\n") {
		l = strings.TrimSuffix(l, "\r")
		if l != "" {
			lines = append(lines, l)
		}
	}
	return lines, partial, nil
}

// spotlightFilter maps mdfind output lines to paths under root that pass
// the hidden and package rules, deduplicated and sorted shallow-first.
func spotlightFilter(lines []string, root string, showHidden bool) []string {
	roots := []string{root}
	if real, err := filepath.EvalSymlinks(root); err == nil && real != root {
		roots = append(roots, real)
	}
	seen := map[string]bool{}
	type cand struct {
		path  string
		depth int
		key   string
	}
	var cands []cand
	for _, l := range lines {
		if !filepath.IsAbs(l) {
			continue
		}
		l = filepath.Clean(l)
		rel := ""
		for _, r := range roots {
			prefix := r
			if prefix != "/" {
				prefix += "/"
			}
			if strings.HasPrefix(l, prefix) {
				rel = l[len(prefix):]
				break
			}
		}
		if rel == "" {
			continue
		}
		comps := strings.Split(rel, "/")
		ok := true
		for i, c := range comps {
			if !showHidden && strings.HasPrefix(c, ".") {
				ok = false
				break
			}
			if i < len(comps)-1 && isPackageName(c) {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		p := filepath.Join(root, rel)
		if seen[p] {
			continue
		}
		seen[p] = true
		cands = append(cands, cand{p, len(comps), strings.ToLower(p)})
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].depth != cands[j].depth {
			return cands[i].depth < cands[j].depth
		}
		if cands[i].key != cands[j].key {
			return cands[i].key < cands[j].key
		}
		return cands[i].path < cands[j].path
	})
	out := make([]string, len(cands))
	for i, c := range cands {
		out[i] = c.path
	}
	return out
}

// spotlightSearch runs a Spotlight query under root. It returns
// errNoSpotlight when mdfind is unavailable.
func (a *API) spotlightSearch(ctx context.Context, root, q string, content, showHidden bool, limit int) ([]Entry, bool, error) {
	bin := a.mdfindPath()
	if bin == "" {
		return nil, false, errNoSpotlight
	}
	lines, partial, err := runMdfind(ctx, bin, root, q, content)
	if err != nil {
		return nil, false, err
	}
	out := []Entry{}
	truncated := partial
	for _, p := range spotlightFilter(lines, root, showHidden) {
		if _, err := os.Lstat(p); err != nil {
			continue // stale index entry
		}
		if len(out) >= limit {
			truncated = true
			break
		}
		out = append(out, makeEntry(filepath.Dir(p), filepath.Base(p)))
	}
	a.markCloud(out)
	return out, truncated, nil
}

// searchEngine reads and validates the engine parameter.
func searchEngine(r *http.Request) (string, error) {
	switch e := r.URL.Query().Get("engine"); e {
	case "", "auto":
		return "auto", nil
	case engineSpotlight, engineWalk:
		return e, nil
	default:
		return "", badRequest("Invalid engine: %s (auto, spotlight, walk)", e)
	}
}

// searchSpotlight handles the Spotlight part of /api/search for a real
// folder. It returns true when it wrote the response; false means "use the
// walk".
func (a *API) searchSpotlight(w http.ResponseWriter, r *http.Request, p, q, engine string, content, showHidden bool, limit int) bool {
	if engine == engineWalk {
		if content {
			fail(w, errContentSpotlight)
			return true
		}
		return false
	}
	res, truncated, err := a.spotlightSearch(r.Context(), p, q, content, showHidden, limit)
	switch {
	case errors.Is(err, errNoSpotlight):
		if content {
			fail(w, errContentSpotlight)
			return true
		}
		if engine == engineSpotlight {
			fail(w, errSpotlightMissing)
			return true
		}
		return false
	case err != nil:
		if r.Context().Err() != nil {
			fail(w, &httpError{http.StatusServiceUnavailable, "Search cancelled"})
			return true
		}
		if content || engine == engineSpotlight {
			appLog("spotlight: mdfind failed: %v", err)
			fail(w, &httpError{http.StatusBadGateway, "Spotlight search failed: " + err.Error()})
			return true
		}
		appLog("spotlight: mdfind failed, walking instead: %v", err)
		return false
	case len(res) == 0 && !content && engine == "auto":
		return false // unindexed volume: walk
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": p, "q": q, "entries": res,
		"truncated": truncated, "engine": engineSpotlight})
	return true
}
