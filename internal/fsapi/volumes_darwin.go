//go:build darwin

package fsapi

import (
	"syscall"
	"unsafe"
)

// From <sys/mount.h>: MNT_ROOTFS (the boot volume) and MNT_DONTBROWSE (a
// volume macOS mounts "nobrowse": Recovery, Preboot, VM, Update; Finder
// hides these).
const (
	mntRootFS     = 0x00004000
	mntDontBrowse = 0x00100000
)

// mountFlags returns the statfs flags of p when p is itself a mount point.
func mountFlags(p string) (uint32, bool) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(p, &st); err != nil {
		return 0, false
	}
	b := (*[len(st.Mntonname)]byte)(unsafe.Pointer(&st.Mntonname[0]))[:]
	n := 0
	for n < len(b) && b[n] != 0 {
		n++
	}
	if string(b[:n]) != p {
		return 0, false
	}
	return st.Flags, true
}

// isHiddenMount reports whether p is a mount point macOS marks "nobrowse"
// (the Recovery volume after an update, for example): not shown in Volumes.
func isHiddenMount(p string) bool {
	f, ok := mountFlags(p)
	return ok && f&mntDontBrowse != 0
}

// isEjectableMount reports whether p is a mount point other than the root
// file system (removable, network and disk-image volumes in /Volumes).
func isEjectableMount(p string) bool {
	f, ok := mountFlags(p)
	return ok && f&mntRootFS == 0
}
