//go:build darwin

package fsapi

import (
	"syscall"
	"unsafe"
)

// mntRootFS is MNT_ROOTFS (the boot volume) from <sys/mount.h>.
const mntRootFS = 0x00004000

// isEjectableMount reports whether p is a mount point other than the root
// file system (removable, network and disk-image volumes in /Volumes).
func isEjectableMount(p string) bool {
	var st syscall.Statfs_t
	if err := syscall.Statfs(p, &st); err != nil {
		return false
	}
	if st.Flags&mntRootFS != 0 {
		return false
	}
	b := (*[len(st.Mntonname)]byte)(unsafe.Pointer(&st.Mntonname[0]))[:]
	n := 0
	for n < len(b) && b[n] != 0 {
		n++
	}
	return string(b[:n]) == p
}
