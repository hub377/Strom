//go:build linux

package fsapi

import (
	"io/fs"
	"syscall"
	"testing"
	"time"
)

// statFI is an os.FileInfo with chosen times (Sys is a *syscall.Stat_t).
type statFI struct {
	name string
	mod  time.Time
	st   *syscall.Stat_t
}

func (f statFI) Name() string       { return f.name }
func (f statFI) Size() int64        { return 1 }
func (f statFI) Mode() fs.FileMode  { return 0o644 }
func (f statFI) ModTime() time.Time { return f.mod }
func (f statFI) IsDir() bool        { return false }
func (f statFI) Sys() any           { return f.st }

// The age condition ("Age (days since added or changed)") never counts from
// before the item was last modified: here the date-added stand-in (ctime on
// Linux, the birth time on macOS) is old, as for a file created 60 days ago,
// and the file was edited yesterday.
func TestRuleAgeCountsFromLastChange(t *testing.T) {
	now := time.Now()
	old := now.AddDate(0, 0, -60)
	fi := statFI{name: "notes.txt", mod: now.AddDate(0, 0, -1),
		st: &syscall.Stat_t{Ctim: syscall.Timespec{Sec: old.Unix()}}}
	it := &ruleItem{path: "/x/notes.txt", name: "notes.txt", fi: fi}
	older, err := compileCondition(RuleCondition{Field: "age", Op: "gt", Value: "30"})
	if err != nil {
		t.Fatal(err)
	}
	if older.eval(it, now) {
		t.Fatal("a file edited yesterday is older than 30 days")
	}
	newer, _ := compileCondition(RuleCondition{Field: "age", Op: "lt", Value: "2"})
	if !newer.eval(it, now) {
		t.Fatal("a file edited yesterday is not newer than 2 days")
	}
}
