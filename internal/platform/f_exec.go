package platform

// WP F (A-11, H-13): every external command of this package runs under a
// context timeout and is killed as a process group. One table, one place.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// ExecTimeouts is the ONE table of timeouts for external tools (binding
// decision 9 of WP F). Opening an app or revealing a file returns at once;
// the Finder trash call waits for the first-use Automation prompt; listing
// and extracting archives and Spotlight queries are bounded by what they
// can sensibly take. Variables elsewhere that tests may lower are
// initialised from this table.
var ExecTimeouts = map[string]time.Duration{
	"open":           20 * time.Second,
	"osascript":      30 * time.Second,
	"mdfind":         10 * time.Second,
	"mdls":           20 * time.Second,
	"qlmanage-thumb": 10 * time.Second,
	"qlmanage-panel": time.Hour, // the Quick Look window is closed by the user; this only stops a leaked one
	"brctl":          60 * time.Second,
	"diskutil":       30 * time.Second,
	"connect":        15 * time.Second,
	"defaults":       10 * time.Second,
	"shortcuts":      10 * time.Second,
	"bsdtar-list":    2 * time.Minute,
	"bsdtar-member":  5 * time.Minute,
	"bsdtar-extract": time.Hour,
	"volume-probe":   2 * time.Second,  // stat of a volume root (hung network share)
	"volume-list":    10 * time.Second, // listing a folder on a network volume
}

// ExecTimeout looks up a tool in the table (30 s when unknown).
func ExecTimeout(tool string) time.Duration {
	if d, ok := ExecTimeouts[tool]; ok {
		return d
	}
	return 30 * time.Second
}

func execTimeout(tool string) time.Duration { return ExecTimeout(tool) }

// ProcessGroup makes cmd start in its own process group and kills the whole
// group when its context ends.
func ProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 2 * time.Second
}

// runTool runs name under the timeout of the table key tool and returns
// its combined output. A timeout is reported as such.
func runTool(tool, name string, args ...string) ([]byte, error) {
	timeout := execTimeout(tool)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	ProcessGroup(cmd)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return out.Bytes(), fmt.Errorf("%s timed out after %s", name, timeout)
	}
	return out.Bytes(), err
}

// osascriptRun runs osascript with argv (a seam: tests replace it, since
// the Finder script itself can only run on a Mac).
var osascriptRun = func(args ...string) ([]byte, error) {
	timeout := execTimeout("osascript")
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "osascript", args...)
	ProcessGroup(cmd)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return nil, fmt.Errorf("osascript timed out after %s", timeout)
	}
	if err != nil && strings.TrimSpace(errb.String()) != "" {
		err = fmt.Errorf("%w: %s", err, strings.TrimSpace(errb.String()))
	}
	return out.Bytes(), err
}

// finderTrashScript asks Finder to delete the item named by argv[1] and
// returns the POSIX path of the trashed item ("" when Finder would not say).
// The path is an argument, never part of the script text. The reference
// that "delete" returns belongs to Finder, so it is turned into a path
// inside the tell block: first as an alias, then through its HFS text form.
var finderTrashScript = []string{
	"-e", "on run argv",
	"-e", "set f to POSIX file (item 1 of argv)",
	"-e", `set p to ""`,
	"-e", `tell application "Finder"`,
	"-e", "set r to delete f",
	"-e", "try",
	"-e", "set p to POSIX path of (r as alias)",
	"-e", "on error",
	"-e", "try",
	"-e", "set p to POSIX path of (r as text)",
	"-e", "end try",
	"-e", "end try",
	"-e", "end tell",
	"-e", "return p",
	"-e", "end run",
}

// finderTrash trashes p through Finder and returns the item's location in
// the Trash ("" when Finder didn't say).
func finderTrash(p string) (string, error) {
	args := append(append([]string(nil), finderTrashScript...), p)
	out, err := osascriptRun(args...)
	if err != nil {
		return "", err
	}
	if _, statErr := os.Lstat(p); !os.IsNotExist(statErr) {
		return "", errors.New("Finder did not move the item")
	}
	return strings.TrimRight(strings.TrimSpace(string(out)), "/"), nil
}
