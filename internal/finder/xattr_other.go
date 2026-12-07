//go:build !linux && !darwin

package finder

import "errors"

var errNoAttr = errors.New("no such attribute")

func getxattr(path, name string, limit int) ([]byte, error) { return nil, ErrXattrUnsupported }
func setxattr(path, name string, data []byte) error         { return ErrXattrUnsupported }
func removexattr(path, name string) error                   { return ErrXattrUnsupported }

// itemID has no inode to offer here; the tag lock falls back to the path.
func itemID(path string) (dev, ino uint64, ok bool) { return 0, 0, false }
