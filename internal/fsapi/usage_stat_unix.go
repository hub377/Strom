//go:build darwin || linux

package fsapi

import (
	"os"
	"syscall"
)

// usageStat returns the allocated size (st_blocks*512, like Finder and du),
// device, inode and link count of an lstat'ed item.
func usageStat(fi os.FileInfo) (alloc int64, dev, ino, nlink uint64, ok bool) {
	st, isStat := fi.Sys().(*syscall.Stat_t)
	if !isStat {
		return fi.Size(), 0, 0, 1, false
	}
	return int64(st.Blocks) * 512, uint64(st.Dev), uint64(st.Ino), uint64(st.Nlink), true
}
