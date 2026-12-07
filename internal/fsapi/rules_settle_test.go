package fsapi

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// concurrent-actors#1: a folder another app is still filling (here: files
// written into a subfolder, which changes neither the folder's own size nor
// its date) is left for a later run, like a growing file, and moved only
// once it is complete.
func TestRulesFolderStability(t *testing.T) {
	f := newRulesFix(t)
	in := f.mkdirB("Inbox")
	f.write("Inbox/Album/disc 1/track 0.mp3", "x")
	out := filepath.Join(f.root, "Projects")
	e := f.api.rulesEngine()
	e.stableWait = 300 * time.Millisecond
	r := Rule{ID: "f", Name: "F", Folder: in, Match: "all", Conditions: []RuleCondition{{"kind", "is", "folder"}},
		Actions: []RuleAction{{Type: "move", To: out, Conflict: "keepboth"}}}
	done := make(chan ruleRunOut)
	go func() { done <- e.runRule(r, runAuto) }()
	time.Sleep(100 * time.Millisecond)
	for i := 1; i <= 3; i++ {
		os.WriteFile(filepath.Join(in, "Album", "disc 1", "track "+strconv.Itoa(i)+".mp3"), []byte("x"), 0o644)
	}
	res := <-done
	if res.processed != 0 || !res.again || !f.exists("Inbox/Album") {
		t.Fatalf("a folder that was still being filled was handled: %+v (moved: %v)", res, f.exists("Projects/Album"))
	}
	e.stableWait = 10 * time.Millisecond
	if res := e.runRule(r, runAuto); res.processed != 1 {
		t.Fatalf("a settled folder was not handled: %+v", res)
	}
	des, _ := os.ReadDir(filepath.Join(out, "Album", "disc 1"))
	if len(des) != 4 {
		t.Fatalf("Projects/Album has %d of 4 files", len(des))
	}
}
