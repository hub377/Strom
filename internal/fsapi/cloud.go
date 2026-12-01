package fsapi

// iCloud status (DESIGN §15.3).
//
// Entry "cloud":
//   "cloud" — the item is not downloaded: darwin stat flag SF_DATALESS
//             (0x40000000). Also set for other File Provider items
//             (Desktop & Documents sync, third-party providers).
//   "local" — inside iCloud Drive (~/Library/Mobile Documents, which holds
//             com~apple~CloudDocs and the app folders) and downloaded.
//   omitted elsewhere.
//
// POST /api/cloud {"action":"download"|"evict","paths":[...]}
//   → {"ok":true,"results":[{"path":P,"error"?:msg}]}
//   darwin: `brctl download|evict <path>` per path (60 s each); other OS: 501;
//   --test: logged no-ops, {"ok":true,"noop":true,"results":[...]}.
//   If every path fails the response is an error (status of the first one).
//   Parent folders are announced with NotifyChanged so the badges refresh.

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"strom/internal/platform"
)

// sfDataless is SF_DATALESS from <sys/stat.h>.
const sfDataless = 0x40000000

const (
	cloudNotDownloaded = "cloud"
	cloudLocal         = "local"
)

// cloudStatFlags returns the BSD st_flags of fi (0 where unsupported).
// Tests replace it to simulate dataless files.
var cloudStatFlags = statFlags

func isDataless(fi os.FileInfo) bool { return cloudStatFlags(fi)&sfDataless != 0 }

const cloudMaxPaths = 1000

var cloudTimeout = platform.ExecTimeout("brctl")

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		post("/api/cloud", a.cloudHandler)
	})
}

// cloudRoot is the iCloud Drive storage folder of the user.
func (a *API) cloudRoot() string {
	return filepath.Join(a.opts.Home, "Library", "Mobile Documents")
}

// inCloudDrive reports whether p lies strictly inside iCloud Drive.
func (a *API) inCloudDrive(p string) bool {
	return strings.HasPrefix(p, a.cloudRoot()+"/")
}

// markCloud sets "cloud":"local" on downloaded entries inside iCloud Drive.
func (a *API) markCloud(es []Entry) {
	for i := range es {
		if es[i].Cloud == "" && a.inCloudDrive(es[i].Path) {
			es[i].Cloud = cloudLocal
		}
	}
}

func (a *API) cloudHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action string   `json:"action"`
		Paths  []string `json:"paths"`
	}
	if err := decodeBulk(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	if req.Action != "download" && req.Action != "evict" {
		fail(w, badRequest("Unknown action: %s (download, evict)", req.Action))
		return
	}
	if len(req.Paths) == 0 {
		fail(w, badRequest("No items selected"))
		return
	}
	if len(req.Paths) > cloudMaxPaths {
		fail(w, badRequest("Too many items (max. %d)", cloudMaxPaths))
		return
	}
	paths := make([]string, 0, len(req.Paths))
	for _, raw := range req.Paths {
		p, err := a.cleanPath(raw)
		if err != nil {
			fail(w, err)
			return
		}
		if isVirtualPath(p) {
			fail(w, badRequest("Items inside archives are not in iCloud: %s", p))
			return
		}
		paths = append(paths, p)
	}
	type result struct {
		Path  string `json:"path"`
		Error string `json:"error,omitempty"`
	}
	results := make([]result, 0, len(paths))
	var firstErr error
	failed, noop := 0, false
	var dirs []string
	for _, p := range paths {
		var err error
		if _, err = os.Lstat(p); err == nil {
			var n bool
			n, err = a.runSys(r.Context(), "iCloud "+req.Action, cloudTimeout, "brctl", req.Action, p)
			noop = noop || n
		}
		if err != nil {
			if errors.Is(err, errSysUnsupported) {
				fail(w, err)
				return
			}
			failed++
			if firstErr == nil {
				firstErr = err
			}
			results = append(results, result{Path: p, Error: errMessage(err)})
			continue
		}
		results = append(results, result{Path: p})
		dirs = append(dirs, filepath.Dir(p))
	}
	if failed == len(paths) {
		fail(w, firstErr)
		return
	}
	a.NotifyChanged(dirs...)
	resp := map[string]any{"ok": true, "results": results}
	if noop {
		resp["noop"] = true
	}
	writeJSON(w, http.StatusOK, resp)
}
