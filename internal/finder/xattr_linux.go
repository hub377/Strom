//go:build linux

package finder

import (
	"errors"
	"syscall"
)

var errNoAttr = syscall.ENODATA

func mapXattrErr(err error) error {
	if errors.Is(err, syscall.ENOTSUP) || errors.Is(err, syscall.EOPNOTSUPP) {
		return ErrXattrUnsupported
	}
	return err
}

// getxattr reads attribute name of path. A value above max bytes is
// refused with ErrTagsTooLarge before a buffer of its size is allocated.
func getxattr(path, name string, max int) ([]byte, error) {
	for i := 0; i < 4; i++ {
		n, err := syscall.Getxattr(path, name, nil)
		if err != nil {
			return nil, mapXattrErr(err)
		}
		if n > max {
			return nil, ErrTagsTooLarge
		}
		buf := make([]byte, min(n+64, max+1))
		n, err = syscall.Getxattr(path, name, buf)
		if errors.Is(err, syscall.ERANGE) {
			continue // grew between the calls
		}
		if err != nil {
			return nil, mapXattrErr(err)
		}
		if n > max {
			return nil, ErrTagsTooLarge
		}
		return buf[:n], nil
	}
	return nil, syscall.ERANGE
}

func setxattr(path, name string, data []byte) error {
	return mapXattrErr(syscall.Setxattr(path, name, data, 0))
}

func removexattr(path, name string) error {
	return mapXattrErr(syscall.Removexattr(path, name))
}
