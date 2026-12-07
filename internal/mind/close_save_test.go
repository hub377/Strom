package mind

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// slowExtractModels stands in for a model that is slow to answer: the
// extract call blocks until its ctx ends or the test releases it.
type slowExtractModels struct {
	entered chan string
	release chan struct{}
}

func (s *slowExtractModels) Embed(ctx context.Context, path string, texts []string) ([][]float32, string, error) {
	return Lexical{}.Embed(ctx, path, texts)
}

func (s *slowExtractModels) ExtractJSON(ctx context.Context, path, task, _, _ string, _ map[string]any, _ any) error {
	if task != "extract" {
		return ErrNoModel
	}
	select {
	case s.entered <- path:
	default:
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.release:
		return ErrNoModel
	}
}

func (s *slowExtractModels) Allowed(string) (bool, bool) { return true, false }

func gzContains(path, needle string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return false
	}
	b, err := io.ReadAll(zr)
	return err == nil && bytes.Contains(b, []byte(needle))
}

// stores#3: Close writes the snapshot and the passage index before it waits
// for the loops. A worker inside a model call (bounded only by FileTimeout)
// must not keep the final save past the 3 s shutdown budget (§12.4 step 3).
func TestCloseSavesBeforeWaitingForABusyLoop(t *testing.T) {
	home := filepath.Clean(t.TempDir()) // Mind cleans it; $TMPDIR may hold "//"
	docs := filepath.Join(home, "Documents")
	os.MkdirAll(docs, 0o755)
	kick := filepath.Join(docs, "kickoff.txt")
	os.WriteFile(kick, []byte("kickoff notes for Project Alpha"), 0o644)
	dir := filepath.Join(t.TempDir(), "mind")
	sm := &slowExtractModels{entered: make(chan string, 1), release: make(chan struct{})}
	m, err := New(Options{Dir: dir, Home: home, Metadata: &fakeMeta{attrs: map[string]FileMeta{}},
		Watch: func([]string, func(string)) {}})
	if err != nil {
		t.Fatal(err)
	}
	m.SetModels(sm)
	m.SetLoadPolicy(LoadPolicyFunc(func(int) bool { return true }))
	m.Start()
	closed := make(chan error, 1)
	released := false
	t.Cleanup(func() {
		if !released {
			close(sm.release)
		}
		m.Close()
	})

	select {
	case <-sm.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the worker never reached the model call")
	}
	// the passage indexer reads the file meanwhile (it needs no model)
	deadline := time.Now().Add(10 * time.Second)
	for m.IndexStatus().Files == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if m.IndexStatus().Files == 0 {
		t.Fatal("the passage indexer did not index the file")
	}
	// a file indexed after the passage loop's last save (it saves at most
	// every 30 s)
	budget := filepath.Join(docs, "budget.txt")
	os.WriteFile(budget, []byte("budget table for Project Alpha"), 0o644)
	m.indexPassageFile(context.Background(), budget)
	graph, index := filepath.Join(dir, "graph.json.gz"), filepath.Join(dir, "passages", "index.gob.gz")
	if gzContains(graph, kick) {
		t.Fatal("the snapshot was written before Close (unexpected)")
	}
	if d := (passageIndexDisk{}); readGobGz(index, &d) == nil && d.Files[budget] != nil {
		t.Fatal("the passage index was written before Close (unexpected)")
	}

	go func() { closed <- m.Close() }()
	deadline = time.Now().Add(2 * time.Second) // well inside the shutdown budget
	for !gzContains(graph, kick) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	select {
	case <-closed:
		t.Fatal("Close returned while the worker was still in the model call")
	default:
	}
	if !gzContains(graph, kick) {
		t.Error("Close did not write the snapshot while a loop was busy")
	}
	var d passageIndexDisk
	if err := readGobGz(index, &d); err != nil || d.Files[budget] == nil {
		t.Errorf("Close did not write the passage index while a loop was busy (err %v)", err)
	}

	close(sm.release)
	released = true
	select {
	case err := <-closed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Close did not return after the model call ended")
	}
}
