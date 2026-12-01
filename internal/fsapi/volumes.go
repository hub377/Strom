package fsapi

// Volumes: POST /api/eject and "ejectable" on /api/places volume items
// (DESIGN §15.3).
//
//   POST /api/eject {"path":"/Volumes/USB"} → {"ok":true}
//     darwin: diskutil eject <path> (30 s); other OS: 501;
//     --test: logged no-op {"ok":true,"noop":true}.
//
// The path must be a direct child of /Volumes (volumesRoot). After a
// successful eject the "places" SSE event is sent (the /Volumes watch sends
// it as well once the mount point disappears).

import (
	"net/http"
	"os"
	"path/filepath"

	"strom/internal/platform"
)

// volumesRoot is the folder holding mount points (tests override it).
var volumesRoot = "/Volumes"

// volumeEjectable reports whether p (an item of volumesRoot) is a mount
// point that can be ejected. Platform-specific default; tests override it.
var volumeEjectable = isEjectableMount

// ejectTimeout bounds `diskutil eject`.
var ejectTimeout = platform.ExecTimeout("diskutil")

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		post("/api/eject", a.ejectHandler)
	})
}

func (a *API) ejectHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	p, err := a.cleanPath(req.Path)
	if err != nil {
		fail(w, err)
		return
	}
	if isVirtualPath(p) || filepath.Dir(p) != filepath.Clean(volumesRoot) {
		fail(w, badRequest("Not an ejectable volume: %s", p))
		return
	}
	li, err := os.Lstat(p)
	if err != nil {
		fail(w, err)
		return
	}
	if li.Mode()&os.ModeSymlink != 0 {
		// /Volumes/Macintosh HD → / (the boot volume) is never ejectable.
		if t, err := filepath.EvalSymlinks(p); err != nil || t == "/" {
			fail(w, badRequest("Not an ejectable volume: %s", p))
			return
		}
	} else if !li.IsDir() {
		fail(w, badRequest("Not an ejectable volume: %s", p))
		return
	}
	noop, err := a.runSys(r.Context(), "Eject", ejectTimeout, "diskutil", "eject", p)
	if err != nil {
		fail(w, err)
		return
	}
	if !noop {
		a.eventHub().Broadcast(map[string]any{"type": "places"})
	}
	resp := map[string]any{"ok": true}
	if noop {
		resp["noop"] = true
	}
	writeJSON(w, http.StatusOK, resp)
}
