package fsapi

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"strom/internal/mind"
	"strom/internal/safego"
)

// holdPDF stands in for the shell's PDF bridge while the shell is quitting:
// the extraction waits until its ctx ends (NativePDFWait, 20 s) or the test
// releases it.
type holdPDF struct {
	entered chan string
	release chan struct{}
	once    sync.Once
}

func (h *holdPDF) Available() bool { return true }

func (h *holdPDF) ExtractPDF(ctx context.Context, path string, _ int) ([]mind.Segment, bool, error) {
	select {
	case h.entered <- path:
	default:
	}
	select {
	case <-ctx.Done():
		return nil, false, ctx.Err()
	case <-h.release:
		return nil, false, errors.New("released")
	}
}

func (h *holdPDF) done() { h.once.Do(func() { close(h.release) }) }

func mindLoopsRunning() bool {
	for _, p := range safego.Default.Running() {
		if strings.HasPrefix(p, "mind.") {
			return true
		}
	}
	return false
}

// gzContains reports whether the gzipped file at path contains needle.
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

// stores#3: the ordered shutdown writes Strom Mind's snapshot and removes the
// temp folders of opened archive items within the budget, also while a Mind
// loop is busy with a file and does not stop in time (§12.4 step 3).
func TestShutdownSavesMindWhileALoopIsBusy(t *testing.T) {
	f := newMindFix(t)
	f.drainPassages()
	snap := filepath.Join(f.cfg, "mind", "graph.json.gz")
	if err := f.m.Save(); err != nil { // what the periodic saver wrote earlier
		t.Fatal(err)
	}
	tmpOpen := filepath.Join(t.TempDir(), openTempPrefix+"test")
	if err := os.MkdirAll(tmpOpen, 0o700); err != nil {
		t.Fatal(err)
	}
	f.api.trackOpenTemp(tmpOpen)

	hp := &holdPDF{entered: make(chan string, 1), release: make(chan struct{})}
	f.m.SetNativePDF(hp)
	pdf := f.write("Documents/Work/Scan.pdf", "%PDF-1.4 scan")
	f.m.Scan()
	f.m.ProcessAll()   // the worker has nothing left: only the passage loop is busy
	t.Cleanup(func() { // before the test's folders are removed: let the stopped Mind finish
		hp.done()
		index := filepath.Join(f.cfg, "mind", "passages", "index.gob.gz")
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) && (mindLoopsRunning() || !gzContains(index, pdf)) {
			time.Sleep(10 * time.Millisecond) // the save after the loops ended records the PDF
		}
		time.Sleep(100 * time.Millisecond) // the rest of Close writes nothing more
	})
	f.m.RebuildPassages(pdf)
	select {
	case <-hp.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the passage indexer never reached the PDF bridge")
	}

	// a decision of the user: it only marks the index changed
	const newName = "Renamed Project Alpha"
	if _, err := f.m.Rename("e:project:pych-12", newName); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if gzContains(snap, newName) {
		t.Fatal("the rename is on disk before the shutdown (unexpected)")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second) // main's shutdownBudget
	defer cancel()
	err := f.api.Shutdown(ctx)
	t.Logf("shutdown: %v", err)
	// main releases the lock and exits right after Shutdown returns
	if !gzContains(snap, newName) {
		t.Error("the shutdown did not write Strom Mind's snapshot while a loop was busy")
	}
	if _, err := os.Stat(tmpOpen); err == nil {
		t.Error("the shutdown did not remove the temp folder of an opened archive item")
	}
}
