//go:build linux

package finder

// The l* variants of the calls act on a symbolic link itself, like
// XATTR_NOFOLLOW on darwin: tags belong to the item, never to what a link
// points to. Linux allows no user.* attributes on links, so reading one
// finds none and writing one is refused (ErrTagsOnSymlink).

import (
	"errors"
	"os"
	"syscall"
	"unsafe"
)

var errNoAttr = syscall.ENODATA

func mapXattrErr(err error) error {
	if errors.Is(err, syscall.ENOTSUP) || errors.Is(err, syscall.EOPNOTSUPP) {
		return ErrXattrUnsupported
	}
	return err
}

// mapWriteErr explains the EPERM Linux gives for user.* attributes on a
// symbolic link.
func mapWriteErr(path string, err error) error {
	if errors.Is(err, syscall.EPERM) {
		if fi, lerr := os.Lstat(path); lerr == nil && fi.Mode()&os.ModeSymlink != 0 {
			return ErrTagsOnSymlink
		}
	}
	return mapXattrErr(err)
}

func pathAndName(path, name string) (*byte, *byte, error) {
	p, err := syscall.BytePtrFromString(path)
	if err != nil {
		return nil, nil, err
	}
	n, err := syscall.BytePtrFromString(name)
	if err != nil {
		return nil, nil, err
	}
	return p, n, nil
}

func lgetxattr(path, name string, buf []byte) (int, error) {
	p, n, err := pathAndName(path, name)
	if err != nil {
		return 0, err
	}
	var b unsafe.Pointer
	if len(buf) > 0 {
		b = unsafe.Pointer(&buf[0])
	}
	r, _, e := syscall.Syscall6(syscall.SYS_LGETXATTR, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(n)),
		uintptr(b), uintptr(len(buf)), 0, 0)
	if e != 0 {
		return 0, e
	}
	return int(r), nil
}

// getxattr reads attribute name of path. A value above limit bytes is
// refused with ErrTagsTooLarge before a buffer of its size is allocated.
func getxattr(path, name string, limit int) ([]byte, error) {
	for i := 0; i < 4; i++ {
		n, err := lgetxattr(path, name, nil)
		if err != nil {
			return nil, mapXattrErr(err)
		}
		if n > limit {
			return nil, ErrTagsTooLarge
		}
		buf := make([]byte, min(n+64, limit+1))
		n, err = lgetxattr(path, name, buf)
		if errors.Is(err, syscall.ERANGE) {
			continue // grew between the calls
		}
		if err != nil {
			return nil, mapXattrErr(err)
		}
		if n > limit {
			return nil, ErrTagsTooLarge
		}
		return buf[:n], nil
	}
	return nil, syscall.ERANGE
}

func setxattr(path, name string, data []byte) error {
	p, n, err := pathAndName(path, name)
	if err != nil {
		return err
	}
	var d unsafe.Pointer
	if len(data) > 0 {
		d = unsafe.Pointer(&data[0])
	}
	_, _, e := syscall.Syscall6(syscall.SYS_LSETXATTR, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(n)),
		uintptr(d), uintptr(len(data)), 0, 0)
	if e != 0 {
		return mapWriteErr(path, e)
	}
	return nil
}

func removexattr(path, name string) error {
	p, n, err := pathAndName(path, name)
	if err != nil {
		return err
	}
	_, _, e := syscall.Syscall(syscall.SYS_LREMOVEXATTR, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(n)), 0)
	if e != 0 {
		return mapWriteErr(path, e)
	}
	return nil
}
