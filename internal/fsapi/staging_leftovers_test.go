package fsapi

// adverse-storage#5: hidden temp copies (.strom-tmp-*, .strom-x-*) that a
// crash, a kill or a power cut leaves in the user's folders are dealt with
// at the next start: a partial copy is removed, content that was moved
// into a temp name goes back where it came from.

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"strom/internal/platform"
)

// crashTrash ends the process when asked to trash anything: a crash in the
// middle of a replace, after the new content was staged.
type crashTrash struct{ t *platform.Test }

func (p crashTrash) Open(path string) error     { return p.t.Open(path) }
func (p crashTrash) Reveal(path string) error   { return p.t.Reveal(path) }
func (p crashTrash) Terminal(path string) error { return p.t.Terminal(path) }
func (crashTrash) Trash(string) (string, error) { os.Exit(3); return "", nil }

// TestStagingLeftoverHelper is not a test: TestStagingLeftovers runs the
// test binary again with STROM_LEFTOVER_HELPER set, and this function then
// starts an engine on the given data folder and "crashes" in the middle of
// a replace.
func TestStagingLeftoverHelper(t *testing.T) {
	mode := os.Getenv("STROM_LEFTOVER_HELPER")
	if mode == "" {
		t.Skip("helper process for TestStagingLeftovers")
	}
	cfg, root := os.Getenv("STROM_CFG"), os.Getenv("STROM_ROOT")
	src, target := os.Getenv("STROM_SRC"), os.Getenv("STROM_TARGET")
	tp := platform.NewTest(nil)
	tp.Dir = filepath.Join(root, ".trash")
	switch mode {
	case "replace-copy": // killed while the new content is being copied
		a := New(Options{Platform: tp, Home: root, ConfigDir: cfg})
		n := 0
		a.replaceInto(src, target, false, &platform.CopyControl{Wait: func() error {
			if n++; n > 4 {
				os.Exit(3)
			}
			return nil
		}})
	case "replace-move": // killed after the source was moved to the temp name
		a := New(Options{Platform: crashTrash{tp}, Home: root, ConfigDir: cfg})
		a.replaceInto(src, target, true, nil)
	}
	os.Exit(4)
}

// hiddenTemps lists Strom's temp names directly in dir.
func hiddenTemps(t *testing.T, dir string) []string {
	t.Helper()
	des, _ := os.ReadDir(dir)
	var out []string
	for _, de := range des {
		if strings.HasPrefix(de.Name(), ".strom-") {
			out = append(out, de.Name())
		}
	}
	return out
}

func runLeftoverHelper(t *testing.T, mode, cfg, root, src, target string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestStagingLeftoverHelper$")
	cmd.Env = append(os.Environ(), "STROM_LEFTOVER_HELPER="+mode, "STROM_CFG="+cfg, "STROM_ROOT="+root, "STROM_SRC="+src, "STROM_TARGET="+target)
	out, err := cmd.CombinedOutput()
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != 3 {
		t.Fatalf("helper did not crash where expected: %v\n%s", err, out)
	}
}

// restartUntil starts an engine on cfg and waits until cond holds.
func restartUntil(t *testing.T, cfg, root string, what string, cond func() bool) {
	t.Helper()
	tp := platform.NewTest(nil)
	tp.Dir = filepath.Join(root, ".trash")
	a := New(Options{Platform: tp, Home: root, ConfigDir: cfg})
	defer a.Close()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("after a restart: %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// leftoverFix is a home folder and a data folder for the crash tests.
func leftoverFix(t *testing.T) (root, cfg string, write func(rel, s string) string) {
	root, cfg = t.TempDir(), t.TempDir()
	write = func(rel, s string) string {
		p := filepath.Join(root, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	return root, cfg, write
}

// A replace by copy killed while copying: the hidden partial copy goes.
func TestStagingLeftoverPartialCopy(t *testing.T) {
	root, cfg, write := leftoverFix(t)
	backup := filepath.Join(root, "Backup")
	big := strings.Repeat("v", 8<<20)
	src := write("Videos/video.mov", big)
	target := write("Backup/video.mov", "old backup")
	runLeftoverHelper(t, "replace-copy", cfg, root, src, target)
	if len(hiddenTemps(t, backup)) == 0 {
		t.Fatal("the crash left no hidden temp: the test does not reproduce the leftover")
	}
	restartUntil(t, cfg, root, "the hidden partial copy is still there: "+strings.Join(hiddenTemps(t, backup), ", "), func() bool {
		return len(hiddenTemps(t, backup)) == 0
	})
	if readFile(t, target) != "old backup" || readFile(t, src) != big {
		t.Fatal("start-up cleanup touched a real item")
	}
}

// A replace by move killed after the item was moved to the temp name: the
// temp holds the only copy and is put back where it was.
func TestStagingLeftoverMovedItem(t *testing.T) {
	root, cfg, write := leftoverFix(t)
	backup := filepath.Join(root, "Backup")
	moved := write("Inbox/report.pdf", "the only copy")
	target := write("Backup/report.pdf", "older report")
	runLeftoverHelper(t, "replace-move", cfg, root, moved, target)
	if exists(moved) || len(hiddenTemps(t, backup)) == 0 {
		t.Fatal("the crash did not leave the moved item under a temp name")
	}
	restartUntil(t, cfg, root, "the moved item was not put back: "+strings.Join(hiddenTemps(t, backup), ", "), func() bool {
		return exists(moved) && len(hiddenTemps(t, backup)) == 0
	})
	if readFile(t, moved) != "the only copy" || readFile(t, target) != "older report" {
		t.Fatal("content changed")
	}
}
