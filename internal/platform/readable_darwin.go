//go:build darwin

package platform

import (
	"os"
	"syscall"
)

func isDatalessInfo(fi os.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && st.Flags&sfDataless != 0
}
