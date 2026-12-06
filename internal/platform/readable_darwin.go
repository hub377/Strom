//go:build darwin

package platform

import (
	"os"
	"syscall"
)

// StatFlags returns the BSD st_flags of fi (SF_DATALESS etc.). The info
// comes from lstat/stat, which never materialises a dataless file.
func StatFlags(fi os.FileInfo) uint32 {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return st.Flags
	}
	return 0
}
