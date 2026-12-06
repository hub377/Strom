package platform

// WP F (A-07): moves never overwrite an existing target, and a failed
// copy never removes a path that this call did not create.

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// TargetExistsError means the destination of a copy or move already exists.
// Nothing at the destination was touched.
type TargetExistsError struct{ Path string }

func (e *TargetExistsError) Error() string {
	return "An item named “" + filepath.Base(e.Path) + "” already exists"
}
func (e *TargetExistsError) Unwrap() error { return fs.ErrExist }

// CleanupFailedCopy removes dst after a failed copy, unless the failure was
// that dst already existed (then dst belongs to someone else).
func CleanupFailedCopy(dst string, err error) {
	var te *TargetExistsError
	if errors.As(err, &te) || errors.Is(err, fs.ErrExist) {
		return
	}
	os.RemoveAll(dst)
}

// TempSibling returns a hidden, unused name in the folder of path, for
// writing new content before it replaces path.
func TempSibling(path string) string {
	dir := filepath.Dir(path)
	for i := 0; i < 1000; i++ {
		var b [6]byte
		if _, err := rand.Read(b[:]); err != nil {
			binaryFallback(b[:], i)
		}
		p := filepath.Join(dir, ".strom-tmp-"+hex.EncodeToString(b[:]))
		if _, err := os.Lstat(p); errors.Is(err, fs.ErrNotExist) {
			return p
		}
	}
	return filepath.Join(dir, fmt.Sprintf(".strom-tmp-%d", time.Now().UnixNano()))
}

func binaryFallback(b []byte, i int) {
	n := time.Now().UnixNano() + int64(i)
	for k := range b {
		b[k] = byte(n >> (8 * k))
	}
}

// renameFn is the rename used by moves (a seam for tests).
var renameFn = renameNoReplace

// RenameNoReplace renames src to dst and fails with an error satisfying
// errors.Is(err, fs.ErrExist) when dst exists, instead of overwriting it.
func RenameNoReplace(src, dst string) error { return renameFn(src, dst) }

// renameNoReplaceGeneric: files are hard-linked into place (link fails if
// dst exists) and the source unlinked; everything else is checked with
// Lstat and then renamed. It is the fallback where the platform or file
// system offers no atomic exclusive rename (f_rename_excl.go): only there a
// narrow race remains for folders and links.
func renameNoReplaceGeneric(src, dst string) error {
	si, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(dst); err == nil {
		return &os.LinkError{Op: "rename", Old: src, New: dst, Err: fs.ErrExist}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if si.Mode().IsRegular() {
		lerr := os.Link(src, dst)
		if lerr == nil {
			if rerr := os.Remove(src); rerr != nil {
				os.Remove(dst)
				return rerr
			}
			return nil
		}
		if errors.Is(lerr, fs.ErrExist) {
			return lerr
		}
		// links unsupported here (exFAT, SMB, ...): plain rename
	}
	return os.Rename(src, dst)
}
