//go:build darwin

package fsapi

import (
	"strings"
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

// MNT_LOCAL from <sys/mount.h>: the file system is stored locally (absent
// on SMB, AFP, NFS and WebDAV mounts).
const mntLocal = 0x00001000

// cstr returns the NUL-terminated string in b.
func cstr(b []int8) string {
	n := 0
	for n < len(b) && b[n] != 0 {
		n++
	}
	out := make([]byte, n)
	for i := range n {
		out[i] = byte(b[i])
	}
	return string(out)
}

// wholeDisk returns "disk3" for "/dev/disk3s1s1" ("" for anything else).
func wholeDisk(dev string) string {
	rest, ok := strings.CutPrefix(dev, "/dev/disk")
	if !ok {
		return ""
	}
	n := 0
	for n < len(rest) && rest[n] >= '0' && rest[n] <= '9' {
		n++
	}
	if n == 0 {
		return ""
	}
	return "disk" + rest[:n]
}

// mountLocality reports where the volume mounted at p lives: storageNetwork
// without MNT_LOCAL, "" for the root file system and for other volumes of
// the startup disk's container (an extra APFS volume), storageExternal for
// any other local disk (USB, Thunderbolt, SD card, disk image). One statfs
// of p and of "/"; nothing is read from the volume.
func mountLocality(p string) string {
	var st syscall.Statfs_t
	if err := syscall.Statfs(p, &st); err != nil || cstr(st.Mntonname[:]) != p {
		return ""
	}
	if st.Flags&mntLocal == 0 {
		return storageNetwork
	}
	if st.Flags&mntRootFS != 0 {
		return ""
	}
	var root syscall.Statfs_t
	if err := syscall.Statfs("/", &root); err == nil {
		if d := wholeDisk(cstr(st.Mntfromname[:])); d != "" && d == wholeDisk(cstr(root.Mntfromname[:])) {
			return ""
		}
	}
	return storageExternal
}
