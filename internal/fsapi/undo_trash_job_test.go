package fsapi

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"strom/internal/platform"
)

// trashHook is the test platform's log: it calls fn with each Trash target
// right after the item went there, inside the trash call.
type trashHook struct {
	mu sync.Mutex
	fn func(target string)
}

func (h *trashHook) Write(b []byte) (int, error) {
	line := strings.TrimSpace(string(b))
	if i := strings.LastIndex(line, " -> "); strings.HasPrefix(line, "[test] trash ") && i > 0 {
		h.mu.Lock()
		fn := h.fn
		h.mu.Unlock()
		if fn != nil {
			fn(line[i+len(" -> "):])
		}
	}
	return len(b), nil
}

// A trash job records what each item is in the Trash right after it went
// there. Before, it did so when the whole job ended, so a slot that was
// emptied and given to an unrelated item while later items were still being
// trashed passed the check, and undo moved that item into the old folder.
func TestUndoTrashJobRefusesASlotRecycledWhileTheJobRan(t *testing.T) {
	root, trash := t.TempDir(), t.TempDir()
	hook := &trashHook{}
	p := platform.NewTest(log.New(hook, "", 0))
	p.Dir = trash
	f := &fixture{t: t, root: root, trash: trash, api: New(Options{Platform: p, Home: root, ConfigDir: t.TempDir()})}
	t.Cleanup(f.api.Close)
	a := f.write("Work/A/report.pdf", "ORIGINAL")
	b := f.write("Work/B/notes.txt", "NOTES")
	other := filepath.Join(root, "Desktop", "report.pdf")
	var first string
	var hookErr error
	hook.mu.Lock()
	hook.fn = func(target string) {
		if first == "" {
			first = target
			return
		}
		// the second item went to the Trash: empty the first one's slot and
		// trash an unrelated item with the same name, as Finder does after
		// Empty Trash
		if err := os.MkdirAll(filepath.Dir(other), 0o755); err != nil {
			hookErr = err
			return
		}
		if err := os.WriteFile(other, []byte("UNRELATED file trashed elsewhere"), 0o644); err != nil {
			hookErr = err
			return
		}
		if err := os.Remove(first); err != nil {
			hookErr = err
			return
		}
		hookErr = os.Rename(other, first)
	}
	hook.mu.Unlock()
	v := f.runJob(map[string]any{"kind": "trash", "paths": []string{a, b}})
	if v.State != jobDone || len(v.Results) != 2 || hookErr != nil || first == "" {
		t.Fatalf("job: %+v (hook: %v)", v, hookErr)
	}
	var ur map[string]any
	if c := f.post("/api/undo", map[string]any{}, &ur); c != 409 {
		t.Fatalf("undo with a different item in the Trash slot: %d %v", c, ur)
	}
	if exists(a) {
		t.Fatal("the unrelated item was put into Work/A")
	}
	if got, _ := os.ReadFile(first); string(got) != "UNRELATED file trashed elsewhere" {
		t.Fatal("the unrelated item left the Trash")
	}
}
