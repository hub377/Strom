//go:build unix

package ai

import (
	"os"
	"syscall"
)

// linkInfo returns the hard-link count and device of fi (ok=false when the
// platform does not say, e.g. for test doubles).
func linkInfo(fi os.FileInfo) (nlink, dev uint64, ok bool) {
	st, isSt := fi.Sys().(*syscall.Stat_t)
	if !isSt || st == nil {
		return 0, 0, false
	}
	return uint64(st.Nlink), uint64(st.Dev), true
}

// fileKeyOf returns the device and inode of fi (ok=false for test doubles).
func fileKeyOf(fi os.FileInfo) (fileKey, bool) {
	st, isSt := fi.Sys().(*syscall.Stat_t)
	if !isSt || st == nil {
		return fileKey{}, false
	}
	return fileKey{Dev: uint64(st.Dev), Ino: uint64(st.Ino)}, true
}
