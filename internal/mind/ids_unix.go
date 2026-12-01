//go:build unix

package mind

import (
	"os"
	"strconv"
	"syscall"
)

// fileKey returns the stable node id of a file or folder: dev+inode
// (survives renames and moves on the same volume), path as fallback.
func fileKey(path string, fi os.FileInfo) string {
	prefix := "f:"
	if fi != nil && fi.IsDir() && !isPackageName(path) {
		prefix = "d:"
	}
	if fi != nil {
		if st, ok := fi.Sys().(*syscall.Stat_t); ok && st.Ino != 0 {
			return prefix + strconv.FormatUint(uint64(st.Dev), 36) + ":" + strconv.FormatUint(uint64(st.Ino), 36)
		}
	}
	return prefix + "p:" + path
}
