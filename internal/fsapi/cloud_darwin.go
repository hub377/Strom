//go:build darwin

package fsapi

import (
	"os"
	"syscall"
)

// statFlags returns st_flags (SF_DATALESS etc.) without materialising
// dataless files: the info comes from lstat/stat, which never downloads.
func statFlags(fi os.FileInfo) uint32 {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return st.Flags
	}
	return 0
}
