package platform

// Extended attributes (DESIGN 12.2 items 1–2): copies keep tags, Finder info
// and quarantine like Finder does, and items extracted from an archive get
// the archive's com.apple.quarantine attribute (like Archive Utility).
//
// Names passed to GetXattr/SetXattr are macOS names ("com.apple.quarantine").
// On Linux unprivileged processes can only use the "user." namespace, so
// com.apple.* names are mapped to "user.com.apple.*" there (this is what
// makes the tests run on Linux; Linux is not a product target). CopyXattrs
// copies raw attribute names as listed by the OS.
//
// Every function is best effort: callers never fail a copy because of an
// attribute. Unsupported file systems report ENOTSUP, which is ignored.

import (
	"os"
	"path/filepath"
)

// QuarantineXattr is the Gatekeeper quarantine attribute.
const QuarantineXattr = "com.apple.quarantine"

// xattrBufMax caps one attribute value (resource forks can be large, but
// a copy must not allocate unbounded memory).
const xattrBufMax = 64 << 20

// GetXattr returns the value of the macOS-named attribute name.
func GetXattr(path, name string) ([]byte, error) {
	return getXattrRaw(path, osXattrName(name))
}

// SetXattr sets the macOS-named attribute name.
func SetXattr(path, name string, value []byte) error {
	return setXattrRaw(path, osXattrName(name), value)
}

// ListXattrs returns the raw attribute names of path (symlinks are followed).
func ListXattrs(path string) ([]string, error) {
	return listXattrRaw(path)
}

// CopyXattrs copies every extended attribute of src to dst. Errors (EPERM
// for system namespaces, ENOTSUP, ...) are ignored per attribute. Symlinks
// are skipped: attributes on links are rarely meaningful and Linux refuses
// user attributes on them.
func CopyXattrs(src, dst string) {
	if fi, err := os.Lstat(src); err != nil || fi.Mode()&os.ModeSymlink != 0 {
		return
	}
	names, err := listXattrRaw(src)
	if err != nil {
		return
	}
	for _, n := range names {
		v, err := getXattrRaw(src, n)
		if err != nil {
			continue
		}
		setXattrRaw(dst, n, v) // best effort
	}
}

// Quarantine returns the com.apple.quarantine value of path, or nil.
func Quarantine(path string) []byte {
	v, err := GetXattr(path, QuarantineXattr)
	if err != nil || len(v) == 0 {
		return nil
	}
	return v
}

// ApplyQuarantine sets value as com.apple.quarantine on root and, for a
// directory, on every file and folder below it (symlinks are skipped).
// A nil value does nothing.
func ApplyQuarantine(root string, value []byte) {
	if len(value) == 0 {
		return
	}
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.Type()&os.ModeSymlink == 0 {
			SetXattr(p, QuarantineXattr, value)
		}
		return nil
	})
}

// XattrSupported reports whether dir's file system accepts the attributes
// used by Strom (on Linux: user attributes). Tests use it to skip.
func XattrSupported(dir string) bool {
	f, err := os.CreateTemp(dir, ".strom-xattr-")
	if err != nil {
		return false
	}
	p := f.Name()
	f.Close()
	defer os.Remove(p)
	if err := SetXattr(p, QuarantineXattr, []byte("0081;00000000;Strom;")); err != nil {
		return false
	}
	v, err := GetXattr(p, QuarantineXattr)
	return err == nil && len(v) > 0
}
