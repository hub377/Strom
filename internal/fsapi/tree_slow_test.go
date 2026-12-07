package fsapi

import (
	"net/http"
	"net/url"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// slowVolume makes the folder tree's look into each child take d (a share
// over a slow connection), and the volume timeout short.
func slowVolume(t *testing.T, timeout, d time.Duration) {
	t.Helper()
	oldSub, oldTimeout := treeSubdirs, volumeListTimeout
	treeSubdirs = func(dir string, hidden bool) bool { time.Sleep(d); return hasSubdirs(dir, hidden) }
	volumeListTimeout = timeout
	t.Cleanup(func() { treeSubdirs, volumeListTimeout = oldSub, oldTimeout })
}

// A folder on a slow but working volume with many subfolders: finding out
// which of them have subfolders takes longer than the volume timeout. The
// folder is still listed (children not reached count as having subfolders),
// and the volume is not taken for one that hangs.
func TestTreeSlowVolumeIsNotStalled(t *testing.T) {
	f := newFixture(t)
	old := volumesRoot
	volumesRoot = f.mkdir("Volumes")
	t.Cleanup(func() { volumesRoot = old })
	projects := filepath.Join("Volumes", "Share", "Projects")
	f.mkdir(filepath.Join(projects, "a-leaf"))
	for _, n := range []string{"b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m"} {
		f.mkdir(filepath.Join(projects, "p-"+n, "sub"))
	}
	slowVolume(t, 400*time.Millisecond, 100*time.Millisecond)

	var r struct {
		Children []treeNode `json:"children"`
	}
	if c := f.get("/api/tree", url.Values{"path": {filepath.Join(f.root, projects)}}, &r); c != http.StatusOK {
		t.Fatalf("a slow volume answered %d", c)
	}
	if len(r.Children) != 13 {
		t.Fatalf("children: %+v", r.Children)
	}
	for _, ch := range r.Children {
		if want := ch.Name != "a-leaf"; ch.HasChildren != want {
			t.Fatalf("%s: hasChildren %v", ch.Name, ch.HasChildren)
		}
	}
	if c := f.get("/api/list", url.Values{"path": {filepath.Join(f.root, projects, "p-b")}}, nil); c != http.StatusOK {
		t.Fatalf("the volume was taken for one that hangs: list answered %d", c)
	}
}

// Past its budget, or when a child does not answer at all, the tree stops
// looking: the children it did not reach count as having subfolders, and the
// answer comes at once.
func TestTreeChildBudget(t *testing.T) {
	f := newFixture(t)
	f.mkdir(filepath.Join("P", "a-leaf"))
	f.mkdir(filepath.Join("P", "b-leaf"))
	f.mkdir(filepath.Join("P", "c-leaf"))
	block := make(chan struct{})
	t.Cleanup(func() { close(block) })
	oldSub, oldBudget := treeSubdirs, treeChildBudget
	treeSubdirs = func(dir string, hidden bool) bool {
		if filepath.Base(dir) != "a-leaf" {
			<-block // a volume that stopped answering
		}
		return hasSubdirs(dir, hidden)
	}
	treeChildBudget = 200 * time.Millisecond
	t.Cleanup(func() { treeSubdirs, treeChildBudget = oldSub, oldBudget })

	var r struct {
		Children []treeNode `json:"children"`
	}
	start := time.Now()
	if c := f.get("/api/tree", url.Values{"path": {filepath.Join(f.root, "P")}}, &r); c != http.StatusOK {
		t.Fatalf("status %d", c)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Fatalf("the answer waited for a child that does not answer: %v", took)
	}
	got := map[string]bool{}
	for _, ch := range r.Children {
		got[ch.Name] = ch.HasChildren
	}
	if len(got) != 3 || got["a-leaf"] || !got["b-leaf"] || !got["c-leaf"] {
		t.Fatalf("hasChildren: %v (want false for the child looked at, true for the others)", got)
	}
}

// A share whose folders list (from a cache) but one of whose subfolders does
// not answer: the first request leaves one check stuck, and further requests
// on that share start no more checks until it ends (each would leave another
// goroutine stuck in a system call). Once it ends, checks run again.
func TestTreeStuckCheckIsNotRepeated(t *testing.T) {
	f := newFixture(t)
	old := volumesRoot
	volumesRoot = f.mkdir("Volumes")
	t.Cleanup(func() { volumesRoot = old })
	share := filepath.Join("Volumes", "Share")
	f.mkdir(filepath.Join(share, "P1", "a-leaf"))
	f.mkdir(filepath.Join(share, "P1", "b-hung"))
	f.mkdir(filepath.Join(share, "P2", "c-leaf"))
	f.mkdir(filepath.Join(share, "P2", "d-leaf"))
	block := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(block) }) }
	t.Cleanup(unblock)
	var calls atomic.Int32
	oldSub, oldBudget := treeSubdirs, treeChildBudget
	treeSubdirs = func(dir string, hidden bool) bool {
		calls.Add(1)
		if filepath.Base(dir) == "b-hung" {
			<-block
		}
		return hasSubdirs(dir, hidden)
	}
	treeChildBudget = 200 * time.Millisecond
	t.Cleanup(func() { treeSubdirs, treeChildBudget = oldSub, oldBudget })

	tree := func(dir string) map[string]bool {
		t.Helper()
		var r struct {
			Children []treeNode `json:"children"`
		}
		start := time.Now()
		if c := f.get("/api/tree", url.Values{"path": {filepath.Join(f.root, share, dir)}}, &r); c != http.StatusOK {
			t.Fatalf("%s: status %d", dir, c)
		}
		if took := time.Since(start); took > 3*time.Second {
			t.Fatalf("%s: the answer waited for a child that does not answer: %v", dir, took)
		}
		got := map[string]bool{}
		for _, ch := range r.Children {
			got[ch.Name] = ch.HasChildren
		}
		return got
	}

	if got := tree("P1"); got["a-leaf"] || !got["b-hung"] {
		t.Fatalf("P1: %v", got)
	}
	before := calls.Load()
	for i := 0; i < 5; i++ {
		for _, d := range []string{"P1", "P2"} {
			if got := tree(d); len(got) != 2 {
				t.Fatalf("%s: %v", d, got)
			}
		}
	}
	if n := calls.Load() - before; n != 0 {
		t.Fatalf("%d more subfolder checks started on a share with a stuck one", n)
	}

	unblock()
	deadline := time.Now().Add(5 * time.Second)
	for {
		got := tree("P2")
		if !got["c-leaf"] && !got["d-leaf"] {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("checks did not resume after the stuck one ended: %v", got)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
