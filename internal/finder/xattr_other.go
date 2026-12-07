//go:build !linux && !darwin

package finder

import "errors"

var errNoAttr = errors.New("no such attribute")

func getxattr(path, name string, max int) ([]byte, error) { return nil, ErrXattrUnsupported }
func setxattr(path, name string, data []byte) error       { return ErrXattrUnsupported }
func removexattr(path, name string) error                 { return ErrXattrUnsupported }
