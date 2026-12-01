//go:build linux

package platform

import (
	"strings"
	"syscall"
)

// osXattrName maps macOS attribute names into the Linux user namespace.
func osXattrName(name string) string {
	if strings.HasPrefix(name, "com.apple.") {
		return "user." + name
	}
	return name
}

func listXattrRaw(path string) ([]string, error) {
	n, err := syscall.Listxattr(path, nil)
	if err != nil || n <= 0 {
		return nil, err
	}
	buf := make([]byte, n+256)
	n, err = syscall.Listxattr(path, buf)
	if err != nil {
		return nil, err
	}
	return splitNames(buf[:n]), nil
}

func getXattrRaw(path, name string) ([]byte, error) {
	n, err := syscall.Getxattr(path, name, nil)
	if err != nil {
		return nil, err
	}
	if n > xattrBufMax {
		return nil, syscall.E2BIG
	}
	buf := make([]byte, n)
	if n == 0 {
		return buf, nil
	}
	n, err = syscall.Getxattr(path, name, buf)
	if err != nil {
		return nil, err
	}
	return buf[:n], nil
}

func setXattrRaw(path, name string, value []byte) error {
	return syscall.Setxattr(path, name, value, 0)
}
