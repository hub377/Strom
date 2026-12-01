//go:build linux

package fsapi

import (
	"os"
	"testing"
	"time"
)

func openFDs(t *testing.T) int {
	t.Helper()
	des, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Skip("no /proc/self/fd")
	}
	return len(des)
}

func TestWatchInotifyReleasesWatches(t *testing.T) {
	w := newWatchTest(t)
	before := openFDs(t)
	d1, d2, d3 := w.mkdir("a"), w.mkdir("b"), w.mkdir("c")
	w.mustWatch("p", 3, d1, d2, d3)
	b, ok := w.api.watchHub().backend.(*inotifyBackend)
	if !ok {
		t.Fatalf("backend = %T, want inotify", w.api.watchHub().backend)
	}
	if n := b.watchCount(); n != 3 {
		t.Fatalf("watches = %d", n)
	}
	w.mustWatch("p", 1, d2)
	if n := b.watchCount(); n != 1 {
		t.Errorf("after shrinking: watches = %d", n)
	}
	os.RemoveAll(d2)
	time.Sleep(300 * time.Millisecond)
	if n := b.watchCount(); n != 0 {
		t.Errorf("after deleting the dir: watches = %d", n)
	}
	w.api.Close()
	time.Sleep(50 * time.Millisecond)
	if after := openFDs(t); after > before {
		t.Errorf("fd leak: %d open before, %d after Close", before, after)
	}
}
