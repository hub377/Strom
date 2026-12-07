package platform

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestStagingHelper is not a test: the crash tests below run the test
// binary again with STROM_STAGING_HELPER set, and this function then copies
// as told and exits in the middle of the copy, the way a crash, a kill or a
// power cut stops the engine (no deferred cleanup runs).
func TestStagingHelper(t *testing.T) {
	mode := os.Getenv("STROM_STAGING_HELPER")
	if mode == "" {
		t.Skip("helper process for the crash tests")
	}
	src, dst := os.Getenv("STROM_SRC"), os.Getenv("STROM_DST")
	if jp := os.Getenv("STROM_JOURNAL"); jp != "" {
		j, _, err := OpenStagingJournal(jp)
		if err != nil {
			t.Fatal(err)
		}
		SetStagingJournal(j)
	}
	n := 0
	ctl := &CopyControl{Wait: func() error {
		if n++; n > 4 {
			os.Exit(3) // "crash" after a few chunks
		}
		return nil
	}}
	switch mode {
	case "copy":
		CopyTreeCtl(src, dst, ctl)
	case "move":
		MovePathCtl(src, dst, ctl)
	}
	os.Exit(4) // finished without crashing
}

// runCrashHelper runs TestStagingHelper in a child process and checks that
// it "crashed" in the middle of the copy.
func runCrashHelper(t *testing.T, mode, src, dst string, env ...string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestStagingHelper$")
	cmd.Env = append(os.Environ(), append([]string{"STROM_STAGING_HELPER=" + mode, "STROM_SRC=" + src, "STROM_DST=" + dst}, env...)...)
	out, err := cmd.CombinedOutput()
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != 3 {
		t.Fatalf("helper did not stop in the middle of the copy: %v\n%s", err, out)
	}
}

func writeSized(t *testing.T, p string, size int, mtime time.Time) {
	t.Helper()
	fwrite(t, p, strings.Repeat("v", size))
	if err := os.Chtimes(p, mtime, mtime); err != nil {
		t.Fatal(err)
	}
}

// adverse-storage#1: a copy killed in the middle never leaves a truncated
// file under the real name. Such a file has the modification date "now",
// so a later sync rated it newer than the complete original: "update"
// skipped it for good and "two-way" copied it back over the original.
func TestCopyCrashLeavesNothingUnderFinalName(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().Add(-48 * time.Hour)
	src := filepath.Join(dir, "Videos", "video.mov")
	writeSized(t, src, 8<<20, old)
	dst := filepath.Join(dir, "Backup", "video.mov")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	runCrashHelper(t, "copy", src, dst)
	if fi, err := os.Lstat(dst); err == nil {
		t.Fatalf("a crashed copy left %d of %d bytes under the final name (modified %v, source %v)", fi.Size(), 8<<20, fi.ModTime(), old)
	}

	// a folder: nothing under the folder's name until all of it is there
	srcDir := filepath.Join(dir, "Album")
	for _, n := range []string{"a.jpg", "b.jpg", "c.jpg"} {
		writeSized(t, filepath.Join(srcDir, n), 2<<20, old)
	}
	dstDir := filepath.Join(dir, "Backup", "Album")
	runCrashHelper(t, "copy", srcDir, dstDir)
	if _, err := os.Lstat(dstDir); err == nil {
		names, _ := os.ReadDir(dstDir)
		t.Fatalf("a crashed folder copy left a partial folder under the final name (%d items)", len(names))
	}
}

// adverse-storage#5: the temp name of a crashed copy is in the journal, and
// the next start removes it.
func TestStagingJournalRemovesCrashLeftover(t *testing.T) {
	dir, cfg := t.TempDir(), t.TempDir()
	jp := filepath.Join(cfg, "staging.jsonl")
	src := filepath.Join(dir, "a", "big.bin")
	writeSized(t, src, 8<<20, time.Now())
	dst := filepath.Join(dir, "b", "big.bin")
	os.MkdirAll(filepath.Dir(dst), 0o755)
	runCrashHelper(t, "copy", src, dst, "STROM_JOURNAL="+jp)
	des, _ := os.ReadDir(filepath.Dir(dst))
	if len(des) != 1 || !IsStagingName(des[0].Name()) {
		t.Fatalf("expected one hidden temp after the crash: %v", des)
	}
	j, left, err := OpenStagingJournal(jp)
	if err != nil || len(left) != 1 || left[0].Path != filepath.Join(filepath.Dir(dst), des[0].Name()) || left[0].Origin != "" {
		t.Fatalf("journal: %+v %v", left, err)
	}
	j.Recover(left)
	if des, _ := os.ReadDir(filepath.Dir(dst)); len(des) != 0 {
		t.Fatalf("leftover not removed: %v", des)
	}
	if _, err := os.Stat(jp); !os.IsNotExist(err) {
		t.Errorf("journal file kept with nothing in flight: %v", err)
	}
	if fi, err := os.Stat(src); err != nil || fi.Size() != 8<<20 {
		t.Fatal("source touched")
	}
}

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
