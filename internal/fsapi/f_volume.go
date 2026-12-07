package fsapi

// WP F (A-11): operations on a hung network volume give up with a clear error
// instead of blocking a request for ever. A stat or listing of a dead SMB/NFS
// mount sits in an uninterruptible syscall, so the work runs in a goroutine
// and the request stops waiting after a timeout (one table:
// platform.ExecTimeouts). A volume that stalled once is remembered for a
// short while, so the next requests fail at once instead of piling up
// blocked goroutines.

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"strom/internal/platform"
	"strom/internal/safego"
)

var errVolumeStalled = &httpError{http.StatusGatewayTimeout,
	"This volume isn't responding. Check the connection, or eject it and connect again."}

// volumeStallMemory is how long a stalled volume fails fast.
var volumeStallMemory = 30 * time.Second

// volumeListTimeout is how long a listing may take before its volume counts
// as hung (from platform.ExecTimeouts; a variable so that tests can lower it).
var volumeListTimeout = platform.ExecTimeout("volume-list")

// runBounded runs fn and waits at most d (or until ctx ends). On timeout it
// returns errVolumeStalled; fn keeps running in its goroutine and its result
// is dropped.
func runBounded[T any](ctx context.Context, d time.Duration, fn func() (T, error)) (T, error) {
	type res struct {
		v   T
		err error
	}
	ch := make(chan res, 1)
	safego.Detached("volume.probe", func() {
		v, err := fn()
		ch <- res{v, err}
	})
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case r := <-ch:
		return r.v, r.err
	case <-t.C:
		var zero T
		return zero, errVolumeStalled
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}

// statBounded is os.Stat with a deadline (for volume roots and other paths
// that may sit on a dead network share).
func statBounded(ctx context.Context, p string, d time.Duration) (os.FileInfo, error) {
	return runBounded(ctx, d, func() (os.FileInfo, error) { return os.Stat(p) })
}

// volumeRootOf returns "/Volumes/<name>" when p lies on a mounted volume.
func volumeRootOf(p string) string {
	root := filepath.Clean(volumesRoot)
	rest, ok := strings.CutPrefix(filepath.Clean(p), root+string(filepath.Separator))
	if !ok || rest == "" {
		return ""
	}
	name, _, _ := strings.Cut(rest, string(filepath.Separator))
	return filepath.Join(root, name)
}

type stallMap struct {
	mu sync.Mutex
	at map[string]time.Time
}

func (a *API) stalls() *stallMap {
	return a.State("volumeStalls", func() any { return &stallMap{at: map[string]time.Time{}} }).(*stallMap)
}

func (a *API) markStalled(p string) {
	if root := volumeRootOf(p); root != "" {
		s := a.stalls()
		s.mu.Lock()
		s.at[root] = time.Now()
		s.mu.Unlock()
		appLog("volume %s did not answer; failing fast for %s", root, volumeStallMemory)
	}
}

func (a *API) isStalled(p string) bool {
	root := volumeRootOf(p)
	if root == "" {
		return false
	}
	s := a.stalls()
	s.mu.Lock()
	defer s.mu.Unlock()
	if t, ok := s.at[root]; ok {
		if time.Since(t) < volumeStallMemory {
			return true
		}
		delete(s.at, root)
	}
	return false
}

// bounded runs fn for path p under the volume timeout and records a stall.
func boundedFor[T any](a *API, ctx context.Context, p string, fn func() (T, error)) (T, error) {
	if a.isStalled(p) {
		var zero T
		return zero, errVolumeStalled
	}
	v, err := runBounded(ctx, volumeListTimeout, fn)
	if err == errVolumeStalled {
		a.markStalled(p)
	}
	return v, err
}
