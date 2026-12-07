//go:build linux

package fsapi

import (
	"os"
	"syscall"
	"time"
)

// ruleDateAdded approximates "Date Added" with the inode change time
// (Linux has no birth time in syscall.Stat_t; statx isn't in the stdlib).
// ctime also changes on rename/move into the folder, which is what
// "added" means, but also on chmod/xattr writes (tags).
func ruleDateAdded(fi os.FileInfo) time.Time {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok && st.Ctim.Sec > 0 {
		return time.Unix(st.Ctim.Sec, st.Ctim.Nsec)
	}
	return fi.ModTime()
}

// ruleChangeTime is the inode change time (see ruleDateAdded).
func ruleChangeTime(fi os.FileInfo) time.Time { return ruleDateAdded(fi) }
