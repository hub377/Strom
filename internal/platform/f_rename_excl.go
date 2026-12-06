//go:build darwin || (linux && (amd64 || arm64))

package platform

// Folder rename race (WP F, 1.2.0). renameNoReplaceGeneric checks the
// destination with Lstat and then renames. For a folder that leaves a window:
// an empty folder created at the destination in between (a copy or sync job
// creating its target, a rule, another app) is silently replaced by rename(2),
// and whatever the other party then puts into "its" folder lands in the
// renamed one, mixed with its items. Here the kernel checks and renames in one
// step: renameatx_np(RENAME_EXCL) on macOS, renameat2(RENAME_NOREPLACE) on
// Linux. A file system without the flag (some network and FAT volumes) gets
// the generic rename.

import (
	"errors"
	"os"
	"syscall"
	"unsafe"
)

// exclusiveRename reports whether renames here are atomic and exclusive.
const exclusiveRename = true

// renameExclHook runs just before the exclusive rename (tests use it to
// create the destination at the last moment).
var renameExclHook func(src, dst string)

func renameNoReplace(src, dst string) error {
	err := renameExcl(src, dst)
	if err == nil {
		return nil
	}
	var errno syscall.Errno
	if errors.As(err, &errno) && (errno == syscall.ENOTSUP || errno == syscall.EOPNOTSUPP || errno == syscall.ENOSYS ||
		errno == syscall.EINVAL) {
		// the flag is not supported by this file system (or kernel)
		return renameNoReplaceGeneric(src, dst)
	}
	return &os.LinkError{Op: "rename", Old: src, New: dst, Err: err}
}

// renameExcl renames src to dst unless dst exists (EEXIST), atomically.
func renameExcl(src, dst string) error {
	s, err := syscall.BytePtrFromString(src)
	if err != nil {
		return err
	}
	d, err := syscall.BytePtrFromString(dst)
	if err != nil {
		return err
	}
	if renameExclHook != nil {
		renameExclHook(src, dst)
	}
	fd := atFdcwd
	_, _, e := syscall.Syscall6(sysRenameExcl, uintptr(fd), uintptr(unsafe.Pointer(s)), uintptr(fd), uintptr(unsafe.Pointer(d)), renameExclFlag, 0)
	if e != 0 {
		return e
	}
	return nil
}
