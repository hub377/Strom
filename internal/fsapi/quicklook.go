package fsapi

// POST /api/quicklook {"paths":[...]} (DESIGN §10.3)
//
// macOS: opens the Quick Look panel with `qlmanage -p` (detached). Calling
// it again with the same selection while the panel is open closes it
// (⌘Y toggles like in Finder); a different selection replaces the panel.
// Files inside archives are extracted to a private temp folder first,
// removed again when the panel closes.
// Linux / --test: logged no-op.
//
// → {"ok":true} | {"ok":true,"closed":true} | {"ok":true,"noop":true}

import (
	"context"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"syscall"

	"strom/internal/execx"
	"strom/internal/platform"
	"strom/internal/safego"
)

var (
	quicklookGOOS = runtime.GOOS
	quicklookBin  = "/usr/bin/qlmanage"
)

const quicklookMaxPaths = 200

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		post("/api/quicklook", a.quicklookHandler)
	})
}

type qlState struct {
	mu   sync.Mutex
	cmd  *exec.Cmd
	key  string
	done chan struct{}
}

func (a *API) quicklookState() *qlState {
	return a.State("quicklook", func() any { return &qlState{} }).(*qlState)
}

func (a *API) quicklookHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Paths []string `json:"paths"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	if len(req.Paths) == 0 {
		fail(w, badRequest("no items selected"))
		return
	}
	if len(req.Paths) > quicklookMaxPaths {
		fail(w, badRequest("too many items (max. %d)", quicklookMaxPaths))
		return
	}
	paths := make([]string, 0, len(req.Paths))
	for _, p := range req.Paths {
		cp, err := a.cleanPath(p)
		if err != nil {
			fail(w, err)
			return
		}
		if isVirtualPath(cp) {
			paths = append(paths, cp) // resolved below (darwin only)
			continue
		}
		if _, err := os.Stat(cp); err != nil {
			fail(w, err)
			return
		}
		paths = append(paths, cp)
	}
	if quicklookGOOS != "darwin" || a.actTestMode() {
		appLog("quicklook: %d item(s) (no-op on this platform)", len(paths))
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "noop": true})
		return
	}
	key := strings.Join(paths, "\x00")
	st := a.quicklookState()
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.cmd != nil {
		select {
		case <-st.done: // already closed by the user
		default:
			syscall.Kill(-st.cmd.Process.Pid, syscall.SIGTERM)
			same := st.key == key
			st.cmd = nil
			if same {
				writeJSON(w, http.StatusOK, map[string]any{"ok": true, "closed": true})
				return
			}
		}
		st.cmd = nil
	}
	real := make([]string, 0, len(paths))
	var temps []string // copies of archive members, removed with the panel
	for _, p := range paths {
		if !isVirtualPath(p) {
			real = append(real, p)
			continue
		}
		rp, dir, err := a.quicklookExtract(p)
		if err != nil {
			a.dropOpenTemps(temps)
			fail(w, err)
			return
		}
		temps = append(temps, dir)
		real = append(real, rp)
	}
	qctx, qcancel := context.WithTimeout(context.Background(), platform.ExecTimeout("qlmanage-panel"))
	cmd, err := execx.Command(qctx, execx.Spec{Name: quicklookBin, Args: append([]string{"-p"}, real...)})
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		qcancel()
		a.dropOpenTemps(temps)
		writeErr(w, http.StatusInternalServerError, "Quick Look could not be started: "+err.Error())
		return
	}
	done := make(chan struct{})
	safego.Detached("quicklook.cleanup", func() {
		defer close(done)
		cmd.Wait() // the user closed the panel, or another selection replaced it
		qcancel()
		a.dropOpenTemps(temps)
	})
	st.cmd, st.key, st.done = cmd, key, done
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// quicklookTempPrefix names the private temp folders of archive members
// shown in Quick Look. A folder is needed only while its panel is open: it
// is removed when that qlmanage process exits, at clean shutdown
// (API.Close) while the panel is still open, and, after a crash, by the
// start-up sweep (SweepOpenTemps).
const quicklookTempPrefix = "strom-ql-"

// quicklookExtract copies an archive member into a private temp folder
// and returns the extracted path and the folder.
func (a *API) quicklookExtract(p string) (string, string, error) {
	ix, n, _, err := a.archLookup(p)
	if err != nil {
		return "", "", err
	}
	defer ix.release()
	dir, err := os.MkdirTemp("", quicklookTempPrefix)
	if err != nil {
		return "", "", err
	}
	target, err := ix.copyFromArchive(n, dir)
	if err != nil {
		os.RemoveAll(dir)
		return "", "", errArchive(err)
	}
	a.trackOpenTemp(dir)
	return target, dir, nil
}
