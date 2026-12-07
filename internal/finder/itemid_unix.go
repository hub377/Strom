//go:build darwin || linux

package finder

import (
	"os"
	"syscall"
)

// itemID returns the device and inode of path itself (a final symbolic
// link is not followed, like the tag calls). Every spelling of one item
// gives the same pair: a symlinked parent folder, another case on a
// case-insensitive volume, a hard link.
func itemID(path string) (dev, ino uint64, ok bool) {
	fi, err := os.Lstat(path)
	if err != nil {
		return 0, 0, false
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, false
	}
	return uint64(st.Dev), uint64(st.Ino), true
}
