package mind

// Watched roots that are not plain folders right now (WP G):
//
//   - offline: an unplugged drive or a network share that is not mounted.
//     What Strom Mind learned there is kept (not marked gone, not purged)
//     until the drive is back; only a root whose folder was really removed
//     from a volume that is there is forgotten.
//   - symlinked: a root that is a link to a folder is walked at its target,
//     and every path is kept in the frame the owner configured.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// mountParents are folders whose direct children are mount points.
var mountParents = []string{"/Volumes", "/media", "/mnt", "/run/media"}

// rootOffline reports whether root, which could not be read (err), is on a
// drive or share that is not there right now rather than removed. A root
// counts as offline when the error is not "does not exist" (an I/O error, a
// share that does not answer), when its parent folder is missing too, or
// when the missing part is a mount point (/Volumes/<name> …).
func rootOffline(root string, err error) bool {
	if err == nil {
		return false
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return true
	}
	root = filepath.Clean(root)
	parent := filepath.Dir(root)
	if parent == root {
		return true
	}
	if _, perr := os.Stat(parent); perr != nil {
		return true // more than the root itself is missing: its volume is
	}
	for _, mp := range mountParents {
		if parent == mp || (mp == "/run/media" && filepath.Dir(parent) == mp) {
			return true
		}
	}
	return false
}

// rootReachable stats root and reports whether it is a readable folder; if
// not, offline tells whether it is offline (keep) or removed (forget).
func rootReachable(root string) (ok, offline bool) {
	fi, err := os.Stat(root)
	if err == nil && fi.IsDir() {
		return true, false
	}
	if err == nil {
		return false, false // a file where the folder was
	}
	return false, rootOffline(root, err)
}

// OfflineRoots lists the watched roots that are offline right now.
func (m *Mind) OfflineRoots() []string {
	var out []string
	for _, r := range m.Roots() {
		if ok, off := rootReachable(r); !ok && off {
			out = append(out, r)
		}
	}
	return out
}

// underOfflineRoot reports whether p lies in a watched root that is offline.
func (m *Mind) underOfflineRoot(p string) bool {
	root := m.rootOf(m.GetSettings(), p)
	if root == "" {
		return false
	}
	ok, off := rootReachable(root)
	return !ok && off
}

// walkTarget returns the folder to walk for root and the function that
// maps a walked path back into root's frame: a root that is a link (or lies
// below one) is walked at its real location, so the walk does not stop at
// the link, while every stored path keeps the configured spelling.
func walkTarget(root string) (string, func(string) string) {
	same := func(p string) string { return p }
	fi, err := os.Lstat(root)
	if err != nil || fi.Mode()&os.ModeSymlink == 0 {
		return root, same
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil || real == root {
		return root, same
	}
	return real, func(p string) string {
		if p == real {
			return root
		}
		if strings.HasPrefix(p, real+"/") {
			return root + p[len(real):]
		}
		return p
	}
}

// toRootFrame maps a path reported in its real spelling (a watcher reports
// the target of a symlinked root, macOS /private/var for /var) back into the
// frame of the watched root it belongs to. Paths already in scope, and
// paths of no root, are returned unchanged.
func (m *Mind) toRootFrame(p string) string {
	s := m.GetSettings()
	if m.rootOf(s, p) != "" {
		return p
	}
	for _, r := range s.Roots {
		real := resolveExistingPath(r)
		if real == r {
			continue
		}
		if p == real {
			return r
		}
		if strings.HasPrefix(p, real+"/") {
			return r + p[len(real):]
		}
	}
	return p
}
