//go:build darwin

package platform

// The Go standard library has no xattr wrappers for darwin, so the BSD
// system calls are invoked directly through syscall.Syscall6 (their numbers
// and signatures have been stable since Mac OS X 10.4):
//
//	ssize_t listxattr(const char *path, char *namebuf, size_t size, int options);
//	ssize_t getxattr(const char *path, const char *name, void *value, size_t size, u_int32_t position, int options);
//	int     setxattr(const char *path, const char *name, void *value, size_t size, u_int32_t position, int options);

import (
	"syscall"
	"unsafe"
)

func osXattrName(name string) string { return name }

// bytePtr returns a pointer to b's first byte (nil when empty). It is
// converted to uintptr inside the Syscall6 argument list, as unsafe.Pointer
// rules require.
func bytePtr(b []byte) unsafe.Pointer {
	if len(b) == 0 {
		return nil
	}
	return unsafe.Pointer(&b[0])
}

func listXattrRaw(path string) ([]string, error) {
	p, err := syscall.BytePtrFromString(path)
	if err != nil {
		return nil, err
	}
	n, _, e := syscall.Syscall6(syscall.SYS_LISTXATTR, uintptr(unsafe.Pointer(p)), 0, 0, 0, 0, 0)
	if e != 0 {
		return nil, e
	}
	if n == 0 {
		return nil, nil
	}
	buf := make([]byte, n+256)
	n, _, e = syscall.Syscall6(syscall.SYS_LISTXATTR, uintptr(unsafe.Pointer(p)), uintptr(bytePtr(buf)), uintptr(len(buf)), 0, 0, 0)
	if e != 0 {
		return nil, e
	}
	return splitNames(buf[:n]), nil
}

func getXattrRaw(path, name string) ([]byte, error) {
	p, err := syscall.BytePtrFromString(path)
	if err != nil {
		return nil, err
	}
	nm, err := syscall.BytePtrFromString(name)
	if err != nil {
		return nil, err
	}
	n, _, e := syscall.Syscall6(syscall.SYS_GETXATTR, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(nm)), 0, 0, 0, 0)
	if e != 0 {
		return nil, e
	}
	if n > xattrBufMax {
		return nil, syscall.E2BIG
	}
	buf := make([]byte, n)
	if n == 0 {
		return buf, nil
	}
	n, _, e = syscall.Syscall6(syscall.SYS_GETXATTR, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(nm)), uintptr(bytePtr(buf)), uintptr(len(buf)), 0, 0)
	if e != 0 {
		return nil, e
	}
	return buf[:n], nil
}

func setXattrRaw(path, name string, value []byte) error {
	p, err := syscall.BytePtrFromString(path)
	if err != nil {
		return err
	}
	nm, err := syscall.BytePtrFromString(name)
	if err != nil {
		return err
	}
	_, _, e := syscall.Syscall6(syscall.SYS_SETXATTR, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(nm)), uintptr(bytePtr(value)), uintptr(len(value)), 0, 0)
	if e != 0 {
		return e
	}
	return nil
}
