package fsapi

import (
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"strom/internal/platform"
)

// stuckTrash is a platform whose Trash hangs for items under "share", the
// way a system call on a network volume that stopped answering does (no
// checkpoint is ever reached until the volume comes back).
type stuckTrash struct {
	t       *platform.Test
	release chan struct{}
	once    sync.Once
}

func (p *stuckTrash) Open(path string) error     { return p.t.Open(path) }
func (p *stuckTrash) Reveal(path string) error   { return p.t.Reveal(path) }
func (p *stuckTrash) Terminal(path string) error { return p.t.Terminal(path) }
func (p *stuckTrash) Trash(path string) (string, error) {
	if strings.Contains(path, "/share/") {
		<-p.release
	}
	return p.t.Trash(path)
}

func (p *stuckTrash) unblock() { p.once.Do(func() { close(p.release) }) }

// adverse-storage#4: a job blocked on a volume that stopped answering
// gives up its slot once the user cancels it, so later jobs run.
func TestCancelledStuckJobsFreeTheirSlots(t *testing.T) {
	root := t.TempDir()
	tp := platform.NewTest(nil)
	tp.Dir = t.TempDir()
	p := &stuckTrash{t: tp, release: make(chan struct{})}
	f := &fixture{t: t, root: root, trash: tp.Dir, api: New(Options{Platform: p, Home: root, ConfigDir: t.TempDir()})}
	t.Cleanup(f.api.Close)
	t.Cleanup(p.unblock) // runs first: let the stuck workers end
	a := f.write("share/a.txt", "a")
	b := f.write("share/b.txt", "b")
	j1 := f.startJob(map[string]any{"kind": "trash", "paths": []string{a}})
	j2 := f.startJob(map[string]any{"kind": "trash", "paths": []string{b}})
	f.waitJob(j1, func(v JobView) bool { return v.State == jobRunning && v.Current != "" })
	f.waitJob(j2, func(v JobView) bool { return v.State == jobRunning && v.Current != "" })
	f.jobAction(j1, "cancel", nil)
	f.jobAction(j2, "cancel", nil)

	// a local job behind them runs
	src := f.write("local/x.txt", "x")
	dest := f.mkdir("dest")
	j3 := f.startJob(map[string]any{"kind": "copy", "sources": []string{src}, "dest": dest})
	deadline := time.Now().Add(8 * time.Second)
	for {
		v := f.job(j3)
		if v.State == jobDone {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("a local job stays %s behind two cancelled jobs that hang (%s, %s)", v.State, f.job(j1).State, f.job(j2).State)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !exists(filepath.Join(dest, "x.txt")) {
		t.Fatal("copy missing")
	}
	for _, id := range []string{j1, j2} {
		f.waitJob(id, func(v JobView) bool { return v.State == jobCancelled })
	}

	// when the volume answers again, the workers end without taking a slot
	// twice: two more jobs run at once
	p.unblock()
	for _, id := range []string{j1, j2} {
		f.waitJob(id, finished)
	}
	time.Sleep(50 * time.Millisecond)
	m := f.api.jobs()
	m.mu.Lock()
	running := m.running
	m.mu.Unlock()
	if running != 0 {
		t.Errorf("running slots after everything ended: %d", running)
	}
}
