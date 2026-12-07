package platform

import (
	"os"
	"path/filepath"
	"testing"
)

// What Recover does with each kind of entry, and what it never touches.
func TestStagingRecoverRules(t *testing.T) {
	dir, cfg := t.TempDir(), t.TempDir()
	jp := filepath.Join(cfg, "staging.jsonl")
	j, _, _ := OpenStagingJournal(jp)
	restore := SetStagingJournal(j)
	defer restore()
	p := func(rel string) string { return filepath.Join(dir, rel) }

	// a partial copy, and a moved item whose content came out of it
	// (extracted content): both removed
	copyTmp := p("Out/.strom-x-aaaaaaaaaaaa")
	fwrite(t, filepath.Join(copyTmp, "doc.txt"), "x")
	StageBegin(copyTmp, "")
	derived := p("Out/.strom-tmp-bbbbbbbbbbbb")
	fwrite(t, derived, "x")
	StageBegin(derived, filepath.Join(copyTmp, "doc.txt"))
	// moved content whose origin is free: put back
	back := p("Backup/.strom-tmp-cccccccccccc")
	fwrite(t, back, "only copy")
	StageBegin(back, p("Inbox/report.pdf"))
	os.MkdirAll(p("Inbox"), 0o755)
	// moved content whose origin is taken: made visible under a free name
	taken := p("Backup/.strom-tmp-dddddddddddd")
	fwrite(t, taken, "only copy 2")
	fwrite(t, p("Inbox/notes.txt"), "someone else's")
	StageBegin(taken, p("Inbox/notes.txt"))
	fwrite(t, p("Backup/notes.txt"), "old")
	// not one of Strom's temp names: never touched
	foreign := p("Backup/precious.txt")
	fwrite(t, foreign, "keep")
	StageBegin(foreign, "")
	// a folder that is gone (a volume not mounted): kept for later
	unmounted := "/nonexistent-volume-for-strom-test/.strom-tmp-eeeeeeeeeeee"
	StageBegin(unmounted, "")
	// finished in time: nothing to do
	StageBegin(p("Backup/.strom-tmp-ffffffffffff"), "")

	// "restart"
	j.Close()
	j2, left, err := OpenStagingJournal(jp)
	if err != nil || len(left) != 7 {
		t.Fatalf("left %d %v", len(left), err)
	}
	defer SetStagingJournal(j2)()
	j2.Recover(left)
	if pathPresent(copyTmp) || pathPresent(derived) {
		t.Error("partial copies not removed")
	}
	if fread(t, p("Inbox/report.pdf")) != "only copy" || pathPresent(back) {
		t.Error("moved item not put back")
	}
	if fread(t, p("Backup/notes 2.txt")) != "only copy 2" || pathPresent(taken) || fread(t, p("Inbox/notes.txt")) != "someone else's" || fread(t, p("Backup/notes.txt")) != "old" {
		t.Error("moved item with a taken origin not made visible next to its destination")
	}
	if fread(t, foreign) != "keep" {
		t.Error("a name that is not a Strom temp was touched")
	}
	j2.Close()
	_, left, _ = OpenStagingJournal(jp)
	if len(left) != 1 || left[0].Path != unmounted {
		t.Errorf("only the entry on the missing volume should stay: %+v", left)
	}
}
