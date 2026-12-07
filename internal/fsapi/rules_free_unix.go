//go:build darwin || linux

package fsapi

import "syscall"

// volumeFree returns the bytes an ordinary user can still write on the
// volume of dir (statfs f_bavail × f_bsize).
func volumeFree(dir string) (int64, bool) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, false
	}
	return int64(st.Bavail) * int64(st.Bsize), true
}
