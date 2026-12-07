//go:build darwin

package finder

// The darwin syscall package has no Getxattr/Setxattr wrappers, so the
// BSD system calls are invoked directly:
//
//	getxattr(path, name, value, size, position, options)
//	setxattr(path, name, value, size, position, options)
//	removexattr(path, name, options)
//
// Every call passes XATTR_NOFOLLOW: tags belong to the item itself, so a
// symbolic link's own attribute is read and written, never its target's
// (which may lie outside the selection or the rule's folder).
//
// Must be validated on a real Mac (built and vetted for darwin on Linux).

import (
	"errors"
	"syscall"
	"unsafe"
)

var errNoAttr = syscall.ENOATTR

// xattrNoFollow is XATTR_NOFOLLOW from <sys/xattr.h>.
const xattrNoFollow = 0x0001

func mapXattrErr(err error) error {
	if errors.Is(err, syscall.ENOTSUP) || errors.Is(err, syscall.EOPNOTSUPP) {
		return ErrXattrUnsupported
	}
	return err
}

// getxattr reads attribute name of path. A value above limit bytes is
// refused with ErrTagsTooLarge before a buffer of its size is allocated.
func getxattr(path, name string, limit int) ([]byte, error) {
	p, err := syscall.BytePtrFromString(path)
	if err != nil {
		return nil, err
	}
	n, err := syscall.BytePtrFromString(name)
	if err != nil {
		return nil, err
	}
	for i := 0; i < 4; i++ {
		sz, _, e := syscall.Syscall6(syscall.SYS_GETXATTR, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(n)), 0, 0, 0, xattrNoFollow)
		if e != 0 {
			return nil, mapXattrErr(e)
		}
		if sz > uintptr(limit) {
			return nil, ErrTagsTooLarge
		}
		buf := make([]byte, min(int(sz)+64, limit+1))
		got, _, e := syscall.Syscall6(syscall.SYS_GETXATTR, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(n)),
			uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, xattrNoFollow)
		if e == syscall.ERANGE {
			continue
		}
		if e != 0 {
			return nil, mapXattrErr(e)
		}
		if got > uintptr(limit) {
			return nil, ErrTagsTooLarge
		}
		return buf[:got], nil
	}
	return nil, syscall.ERANGE
}

func setxattr(path, name string, data []byte) error {
	p, err := syscall.BytePtrFromString(path)
	if err != nil {
		return err
	}
	n, err := syscall.BytePtrFromString(name)
	if err != nil {
		return err
	}
	var d unsafe.Pointer
	if len(data) > 0 {
		d = unsafe.Pointer(&data[0])
	}
	_, _, e := syscall.Syscall6(syscall.SYS_SETXATTR, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(n)),
		uintptr(d), uintptr(len(data)), 0, xattrNoFollow)
	if e != 0 {
		return mapXattrErr(e)
	}
	return nil
}

func removexattr(path, name string) error {
	p, err := syscall.BytePtrFromString(path)
	if err != nil {
		return err
	}
	n, err := syscall.BytePtrFromString(name)
	if err != nil {
		return err
	}
	_, _, e := syscall.Syscall(syscall.SYS_REMOVEXATTR, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(n)), xattrNoFollow)
	if e != 0 {
		return mapXattrErr(e)
	}
	return nil
}
