package fsapi

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"strom/internal/ai"
)

// Setting a folder to Off cleans what the tree learned about its files, but
// asking the level of a learned path that lies on a share that does not
// answer must not hold up the answer, nor the tree's own saves. When the share
// answers again, the cleaning finishes.
func TestTreeOffDropDoesNotWaitForAHungPath(t *testing.T) {
	f := bxNew(t)
	f.write("Documents/Sub/inner.txt", "b")
	f.write("Documents/Shared/plan.txt", "c")
	f.write("Hung/far.txt", "d")
	in := filepath.Join(f.root, "Documents/Sub/inner.txt")
	out := filepath.Join(f.root, "Documents/Shared/plan.txt")
	hung := filepath.Join(f.root, "Hung/far.txt")
	body := map[string]any{"uses": map[string]int{in: 2, out: 1, hung: 1}}
	if code := f.do("POST", "/api/tree/learned", body, nil); code != 200 {
		t.Fatal(code)
	}

	block := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(block) }) }
	t.Cleanup(unblock)
	oldOff, oldWait := treeLevelOff, treeDropWait
	treeLevelOff = func(pv *ai.Privacy, p string) bool {
		if strings.Contains(p, "/Hung/") {
			<-block // a share that stopped answering
		}
		return oldOff(pv, p)
	}
	treeDropWait = 200 * time.Millisecond
	t.Cleanup(func() { treeLevelOff, treeDropWait = oldOff, oldWait })

	start := time.Now()
	if code := f.do("POST", "/api/mind/privacy", map[string]any{"path": filepath.Join(f.root, "Documents/Sub"), "level": "off"}, nil); code != 200 {
		t.Fatal(code)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Fatalf("setting a folder to Off waited for a share that does not answer: %v", took)
	}
	// the tree's own save of other paths goes through meanwhile, and keeps
	// nothing of the Off folder
	start = time.Now()
	if code := f.do("POST", "/api/tree/learned", map[string]any{"uses": map[string]int{in: 3, out: 2}}, nil); code != 200 {
		t.Fatal(code)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Fatalf("a save from the tree waited for the cleaning: %v", took)
	}
	if b, _ := os.ReadFile(f.api.treeLearnedPath()); strings.Contains(string(b), "Documents/Sub") || !strings.Contains(string(b), "Documents/Shared") {
		t.Fatalf("a save kept paths of an Off folder, or lost the others: %s", b)
	}

	// learned before, written back by an older Strom; then the share
	// answers again: the cleaning finishes and keeps the rest
	if err := os.WriteFile(f.api.treeLearnedPath(), mustJSONBytes(t, body), 0o600); err != nil {
		t.Fatal(err)
	}
	unblock()
	deadline := time.Now().Add(5 * time.Second)
	for {
		b, _ := os.ReadFile(f.api.treeLearnedPath())
		if !strings.Contains(string(b), "Documents/Sub") {
			if !strings.Contains(string(b), "Documents/Shared") || !strings.Contains(string(b), "Hung/far.txt") {
				t.Fatalf("the cleaning lost what was learned about other files: %s", b)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("tree-learned.json keeps paths of an Off folder: %s", b)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
