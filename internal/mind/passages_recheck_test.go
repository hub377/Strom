package mind

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// offSwitch is a Models whose folder dir turns Off when off is set; it
// records the paths given to Embed. Safe for concurrent use.
type offSwitch struct {
	dir string
	off atomic.Bool

	mu     sync.Mutex
	embeds []string
}

func (o *offSwitch) Embed(ctx context.Context, path string, texts []string) ([][]float32, string, error) {
	o.mu.Lock()
	o.embeds = append(o.embeds, path)
	o.mu.Unlock()
	if ai, _ := o.Allowed(path); !ai {
		return nil, "", ErrNoModel
	}
	return Lexical{}.Embed(ctx, path, texts)
}

func (o *offSwitch) ExtractJSON(context.Context, string, string, string, string, map[string]any, any) error {
	return ErrNoModel
}

func (o *offSwitch) Allowed(p string) (bool, bool) {
	if o.off.Load() && within(p, o.dir) {
		return false, false
	}
	return true, false
}

func (o *offSwitch) reset() {
	o.mu.Lock()
	o.embeds = nil
	o.mu.Unlock()
}

func (o *offSwitch) embedded(p string) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, e := range o.embeds {
		if e == p {
			return true
		}
	}
	return false
}

// slowPDF is the shell's PDF bridge taking its time: ExtractPDF waits for
// the test, then returns text.
type slowPDF struct {
	entered chan string
	release chan struct{}
}

func (s *slowPDF) Available() bool { return true }

func (s *slowPDF) ExtractPDF(ctx context.Context, path string, _ int) ([]Segment, bool, error) {
	s.entered <- path
	select {
	case <-s.release:
	case <-ctx.Done():
		return nil, false, ctx.Err()
	}
	return []Segment{{Loc: "page:1", Text: "Settlement terms of the harbour case for Example Ltd."}}, false, nil
}

// indexWhile indexes pdf in the background and runs during while the PDF
// bridge is still extracting it (after the indexer's first privacy check).
func indexWhile(t *testing.T, f *fix, pdf string, during func()) {
	t.Helper()
	sp := &slowPDF{entered: make(chan string, 1), release: make(chan struct{})}
	f.m.SetNativePDF(sp)
	done := make(chan struct{})
	go func() {
		defer close(done)
		f.m.indexPassageFile(context.Background(), pdf)
	}()
	select {
	case <-sp.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the indexer never reached the PDF bridge")
	}
	during()
	close(sp.release)
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the indexer did not finish")
	}
}

func checkNothingStored(t *testing.T, f *fix, o *offSwitch, path string) {
	t.Helper()
	checkNoPassages(t, f, path)
	if o.embedded(path) {
		t.Error("the text of the purged file was given to the embedder")
	}
}

func checkNoPassages(t *testing.T, f *fix, path string) {
	t.Helper()
	ps := f.m.passages()
	ps.mu.RLock()
	meta := ps.files[path]
	_, inBM := ps.bm.ByFile[path]
	_, vec := ps.vecs[path]
	ps.mu.RUnlock()
	if meta != nil || inBM || vec {
		t.Errorf("passages stored after the purge: files %v, BM25 %v, vectors %v", meta != nil, inBM, vec)
	}
	if _, err := os.Stat(ps.docPath(passageKey(path))); err == nil {
		t.Error("the passage file of the purged file is on disk")
	}
}

// privacy#8: a folder set to Off while one of its files is being extracted
// stores nothing of that file (DESIGN §21.3).
func TestPassageIndexerRechecksPrivacyAfterExtraction(t *testing.T) {
	f := newFix(t)
	legal := filepath.Join(f.docs, "Legal")
	o := &offSwitch{dir: legal}
	f.m.SetModels(o)
	f.write("Documents/Legal/notes.txt", "notes", 0)
	pdf := f.write("Documents/Legal/case.pdf", "%PDF-1.4 case", 0)
	f.index()
	o.reset() // the graph worker embedded the name; only the passage text counts here
	indexWhile(t, f, pdf, func() {
		o.off.Store(true) // the user sets the folder Off: Privacy.OnChange
		f.m.PurgeDerived(legal)
	})
	checkNothingStored(t, f, o, pdf)
}

// mind#8: the same for Forget this folder, which takes the folder out of
// the index scope (it stays allowed by privacy).
func TestPassageIndexerRechecksScopeAfterExtraction(t *testing.T) {
	f := newFix(t)
	legal := filepath.Join(f.docs, "Legal")
	o := &offSwitch{dir: legal}
	f.m.SetModels(o)
	f.write("Documents/Legal/notes.txt", "notes", 0)
	pdf := f.write("Documents/Legal/case.pdf", "%PDF-1.4 case", 0)
	f.index()
	o.reset() // the graph worker embedded the name; only the passage text counts here
	indexWhile(t, f, pdf, func() {
		if _, err := f.m.ForgetFolder(legal); err != nil {
			t.Fatal(err)
		}
	})
	checkNothingStored(t, f, o, pdf)
}

// holdEmbed holds the first passage embedding after it is armed.
type holdEmbed struct {
	*offSwitch
	armed   atomic.Bool
	entered chan string
	release chan struct{}
}

func (h *holdEmbed) Embed(ctx context.Context, path string, texts []string) ([][]float32, string, error) {
	if h.armed.CompareAndSwap(true, false) {
		h.entered <- path
		<-h.release
	}
	return h.offSwitch.Embed(ctx, path, texts)
}

// embedWhile indexes a text file of the Legal folder in the background and
// runs during while its passages are being embedded, after the check that
// follows the extraction; then nothing of the file may be stored.
func embedWhile(t *testing.T, during func(f *fix, h *holdEmbed, legal string)) {
	f := newFix(t)
	legal := filepath.Join(f.docs, "Legal")
	h := &holdEmbed{offSwitch: &offSwitch{dir: legal}, entered: make(chan string, 1), release: make(chan struct{})}
	f.m.SetModels(h)
	memo := f.write("Documents/Legal/memo.txt", "Settlement terms of the harbour case for Example Ltd.", 0)
	f.index()
	h.armed.Store(true)
	done := make(chan struct{})
	go func() {
		defer close(done)
		f.m.indexPassageFile(context.Background(), memo)
	}()
	select {
	case <-h.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the indexer never reached the embedder")
	}
	during(f, h, legal)
	close(h.release)
	<-done
	checkNoPassages(t, f, memo)
}

// privacy#8: a purge that runs while the passages are being embedded, after
// the check that follows the extraction, still leaves nothing behind.
func TestPassageIndexerRechecksPrivacyBeforeStoring(t *testing.T) {
	embedWhile(t, func(f *fix, h *holdEmbed, legal string) {
		h.off.Store(true)
		f.m.PurgeDerived(legal)
	})
}

// mind#8: the same for Forget this folder (the index scope half of the
// check made under the passage lock).
func TestPassageIndexerRechecksScopeBeforeStoring(t *testing.T) {
	embedWhile(t, func(f *fix, _ *holdEmbed, legal string) {
		if _, err := f.m.ForgetFolder(legal); err != nil {
			t.Error(err)
		}
	})
}
