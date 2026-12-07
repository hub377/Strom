package platform

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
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

// While a copy is staged its final name is free, and another app may take
// it. A copy that then fails reports that nothing of it is there (Placed is
// false), leaves that item alone, and names the item being copied in its
// error, not the hidden temp name.
func TestStagedCopyFailureLeavesTheNameAlone(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "Videos", "movie.mp4")
	writeSized(t, src, 4<<20, time.Now().Add(-time.Hour))
	dst := filepath.Join(dir, "Downloads", "movie.mp4")
	os.MkdirAll(filepath.Dir(dst), 0o755)
	n := 0
	ctl := &CopyControl{Wait: func() error {
		if n++; n == 2 {
			// another app creates the name; the drive drops the temp name
			fh, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
			if err != nil {
				t.Fatalf("the name is held while the copy runs: %v", err)
			}
			fh.WriteString("someone else's")
			fh.Close()
			des, _ := os.ReadDir(filepath.Dir(dst))
			for _, de := range des {
				if IsStagingName(de.Name()) {
					os.Remove(filepath.Join(filepath.Dir(dst), de.Name()))
				}
			}
		}
		return nil
	}}
	rep, err := CopyTreeCtl(src, dst, ctl)
	if err == nil || rep.Placed {
		t.Fatalf("the copy should fail without placing anything: %v %+v", err, rep)
	}
	if strings.Contains(err.Error(), StagingPrefix) || !strings.Contains(err.Error(), "movie.mp4") {
		t.Errorf("the error should name the item, not the temp name: %v", err)
	}
	if fread(t, dst) != "someone else's" {
		t.Fatal("the other app's item was changed")
	}
	if des, _ := os.ReadDir(filepath.Dir(dst)); len(des) != 1 {
		t.Errorf("leftovers: %v", des)
	}
}

func TestRetargetErr(t *testing.T) {
	tmp, dst := "/v/Downloads/.strom-tmp-0123456789ab", "/v/Downloads/Album"
	cases := []struct {
		err  error
		want string
	}{
		{&os.PathError{Op: "write", Path: tmp + "/a/b.jpg", Err: errors.New("no space left on device")}, "write /v/Downloads/Album/a/b.jpg: no space left on device"},
		{&os.PathError{Op: "open", Path: tmp, Err: errors.New("x")}, "open /v/Downloads/Album: x"},
		{&os.PathError{Op: "open", Path: tmp + "x/b", Err: errors.New("x")}, "open " + tmp + "x/b: x"},
		{&os.LinkError{Op: "rename", Old: tmp, New: dst, Err: errors.New("x")}, "rename /v/Downloads/Album /v/Downloads/Album: x"},
		{&TargetExistsError{tmp + "/c"}, (&TargetExistsError{dst + "/c"}).Error()},
	}
	for _, c := range cases {
		if got := RetargetErr(c.err, tmp, dst).Error(); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
	if RetargetErr(nil, tmp, dst) != nil {
		t.Error("nil")
	}
	// the unfinished copy itself went missing (removed by another app or
	// the drive): not “does not exist” under dst, where an item may well
	// exist (another app's), and it names dst, never the temp
	for _, err := range []error{
		&os.PathError{Op: "chtimes", Path: tmp, Err: syscall.ENOENT},
		&os.PathError{Op: "open", Path: tmp + "/a/b.jpg", Err: syscall.ENOENT},
		&os.LinkError{Op: "rename", Old: tmp, New: dst, Err: syscall.ENOENT},
		fmt.Errorf("The copy of “Album” is missing: %w", &os.PathError{Op: "lstat", Path: tmp, Err: syscall.ENOENT}),
	} {
		got := RetargetErr(err, tmp, dst)
		if errors.Is(got, fs.ErrNotExist) || strings.Contains(got.Error(), ".strom-tmp-") ||
			!strings.Contains(got.Error(), "interrupted") || !strings.Contains(got.Error(), "Album") {
			t.Errorf("lost temp: got %q", got)
		}
	}
	// a missing source item keeps its own error
	src := &os.PathError{Op: "open", Path: "/v/Photos/a.jpg", Err: syscall.ENOENT}
	if got := RetargetErr(src, tmp, dst); !errors.Is(got, fs.ErrNotExist) {
		t.Errorf("source error changed: %q", got)
	}
}

// An entry that stays listed (here one on a volume that is not mounted)
// keeps the journal file from being removed. Every later copy still adds
// two lines, so the file is rewritten with only the listed names before it
// grows large, and a restart still finds exactly what is listed.
func TestStagingJournalStaysSmall(t *testing.T) {
	dir, cfg := t.TempDir(), t.TempDir()
	jp := filepath.Join(cfg, "staging.jsonl")
	j, _, _ := OpenStagingJournal(jp)
	defer SetStagingJournal(j)()
	kept := "/nonexistent-volume-for-strom-test/.strom-tmp-eeeeeeeeeeee"
	StageBegin(kept, "")
	open := filepath.Join(dir, ".strom-tmp-000000000001")
	StageBegin(open, "")
	maxLines := 0
	for i := 0; i < 5000; i++ {
		p := filepath.Join(dir, ".strom-tmp-"+strconv.Itoa(100000+i))
		StageBegin(p, "")
		StageEnd(p)
		if i%100 == 0 {
			b, err := os.ReadFile(jp)
			if err != nil {
				t.Fatal(err)
			}
			if n := strings.Count(string(b), "\n"); n > maxLines {
				maxLines = n
			}
		}
	}
	if maxLines > 2*2+stagingCompactSlack+2 {
		t.Fatalf("the journal grew to %d lines for 2 listed names", maxLines)
	}
	j.Close()
	_, left, err := OpenStagingJournal(jp)
	if err != nil || len(left) != 2 {
		t.Fatalf("after a restart: %+v %v", left, err)
	}
	got := map[string]bool{left[0].Path: true, left[1].Path: true}
	if !got[kept] || !got[open] {
		t.Fatalf("after a restart: %+v", left)
	}
}

// adverse-storage#5: a move to another volume killed in the middle of its
// copy leaves the partial copy under a hidden temp name on the destination
// volume; the next start removes it, and the source is complete.
func TestStagingJournalRemovesCrashedMoveLeftover(t *testing.T) {
	dir, cfg := t.TempDir(), t.TempDir()
	vol := otherVolumeDir(t, dir)
	jp := filepath.Join(cfg, "staging.jsonl")
	src := filepath.Join(dir, "Photos")
	for _, n := range []string{"a.jpg", "b.jpg", "c.jpg"} {
		writeSized(t, filepath.Join(src, n), 2<<20, time.Now().Add(-time.Hour))
	}
	dst := filepath.Join(vol, "Backup", "Photos")
	os.MkdirAll(filepath.Dir(dst), 0o755)
	runCrashHelper(t, "move", src, dst, "STROM_JOURNAL="+jp)
	des, _ := os.ReadDir(filepath.Dir(dst))
	if len(des) != 1 || !IsStagingName(des[0].Name()) {
		t.Fatalf("expected one hidden temp on the other volume after the crash: %v", des)
	}
	j, left, err := OpenStagingJournal(jp)
	if err != nil || len(left) != 1 || left[0].Origin != "" {
		t.Fatalf("journal: %+v %v", left, err)
	}
	j.Recover(left)
	if des, _ := os.ReadDir(filepath.Dir(dst)); len(des) != 0 {
		t.Fatalf("leftover not removed: %v", des)
	}
	for _, n := range []string{"a.jpg", "b.jpg", "c.jpg"} {
		if fi, err := os.Stat(filepath.Join(src, n)); err != nil || fi.Size() != 2<<20 {
			t.Fatalf("source damaged: %s %v", n, err)
		}
	}
}
