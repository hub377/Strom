package mind

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// holdWrite makes the first write of the file named base wait until the
// returned release is called; entered is closed when that write starts (the
// save that makes it has taken its snapshot by then).
func holdWrite(t *testing.T, base string) (entered <-chan struct{}, release func()) {
	t.Helper()
	in, hold := make(chan struct{}), make(chan struct{})
	var first atomic.Bool // not sync.Once: a second writer must not wait for the first
	beforeWrite = func(p string) {
		if filepath.Base(p) == base && first.CompareAndSwap(false, true) {
			close(in)
			<-hold
		}
	}
	var rel sync.Once
	release = func() { rel.Do(func() { close(hold) }) }
	t.Cleanup(func() { release(); beforeWrite = nil })
	return in, release
}

// purgeWhileSaving runs PurgeDerived(root) while an earlier save (started by
// start, standing in for the saverLoop or passageLoop tick) is held before
// its rename, then lets both finish.
func purgeWhileSaving(t *testing.T, f *fix, base, root string, start func() error) {
	t.Helper()
	entered, release := holdWrite(t, base)
	saved := make(chan error, 1)
	go func() { saved <- start() }()
	<-entered
	purged := make(chan int, 1)
	go func() { purged <- f.m.PurgeDerived(root) }()
	select {
	case <-purged: // saves not serialised: the purge's write is already on disk
		purged <- 0
	case <-time.After(300 * time.Millisecond): // serialised: the purge waits for the earlier save
	}
	release()
	if err := <-saved; err != nil {
		t.Fatal(err)
	}
	<-purged
	beforeWrite = nil
}

func diskSnapshot(t *testing.T, dir string) snapshot {
	t.Helper()
	fh, err := os.Open(filepath.Join(dir, "graph.json.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer fh.Close()
	zr, err := gzip.NewReader(fh)
	if err != nil {
		t.Fatal(err)
	}
	var s snapshot
	if err := json.NewDecoder(zr).Decode(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// stores#2: a periodic save that took its snapshot before an Off purge must
// not rename that older snapshot over the purge's, and the purged state must
// survive a restart.
func TestSaveAfterPurgeIsNotOverwrittenByAnOlderSave(t *testing.T) {
	f := newFix(t)
	priv := filepath.Join(f.docs, "Private")
	secret := f.write("Documents/Private/secret.txt", "harbour agreement for Project Alpha", 0)
	f.write("Documents/Public/keep.txt", "public notes", 0)
	tm := &testModels{}
	f.m.SetModels(tm)
	f.m.Scan()
	id := f.node(secret).ID
	f.m.mu.Lock()
	f.m.g.Nodes[id].Summary = "Summary: harbour agreement"
	f.m.vecs[id] = Vec{Model: "test", V: []float32{1, 2, 3}}
	f.m.dirty, f.m.vecDirty = true, true
	f.m.mu.Unlock()
	tm.off = []string{priv} // the user sets the folder Off (before any goroutine reads it)

	purgeWhileSaving(t, f, "graph.json.gz", priv, f.m.Save)

	for _, n := range diskSnapshot(t, f.dir).Nodes {
		if within(n.Path, priv) && n.Summary != "" {
			t.Errorf("graph.json.gz still holds the summary of %s after the purge", n.Path)
		}
	}
	if vv, err := readVectors(filepath.Join(f.dir, "vectors.bin")); err == nil {
		if _, ok := vv[id]; ok {
			t.Error("vectors.bin still holds the vector of a file in the Off folder")
		}
	}
	f.reopen()
	f.m.mu.RLock()
	n := f.m.g.byPathNode(secret)
	_, vec := f.m.vecs[id]
	f.m.mu.RUnlock()
	if (n != nil && n.Summary != "") || vec {
		t.Errorf("after a restart the Off folder's derived data is back (node %v, vector %v)", n != nil, vec)
	}
}

// mind#7: the same for the passage index, saved by passageLoop and by the
// purge.
func TestPassageSaveAfterPurgeIsNotOverwrittenByAnOlderSave(t *testing.T) {
	f := newFix(t)
	priv := filepath.Join(f.docs, "Private")
	secret := f.write("Documents/Private/secret.txt", "harbour agreement for Project Alpha", 0)
	f.write("Documents/Public/keep.txt", "public notes", 0)
	tm := &testModels{}
	f.m.SetModels(tm)
	f.index()
	f.m.IndexPassagesNow(context.Background())
	ps := f.m.passages()
	ps.mu.Lock()
	if ps.files[secret] == nil {
		ps.mu.Unlock()
		t.Fatal("the file was not indexed")
	}
	ps.dirty = true
	ps.mu.Unlock()
	tm.off = []string{priv}

	purgeWhileSaving(t, f, "index.gob.gz", priv, func() error { return ps.save(false) })

	var d passageIndexDisk
	if err := readGobGz(ps.indexPath(), &d); err != nil {
		t.Fatal(err)
	}
	if d.Files[secret] != nil {
		t.Error("index.gob.gz still lists the file of the Off folder after the purge")
	}
	if d.BM != nil {
		if _, ok := d.BM.ByFile[secret]; ok {
			t.Error("index.gob.gz still holds the BM25 entry of the file of the Off folder")
		}
	}
}
