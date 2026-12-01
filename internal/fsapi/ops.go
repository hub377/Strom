package fsapi

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"strom/internal/platform"
)

func numberedName(name string, n int, isDir bool) string {
	return platform.NumberedName(name, n, isDir)
}

// isWithin reports whether p equals dir or lies below it.
func isWithin(p, dir string) bool {
	if p == dir {
		return true
	}
	if dir == "/" {
		return true
	}
	return strings.HasPrefix(p, dir+"/")
}

// intoItself reports whether placing src (a directory) into dest would put
// it inside itself, comparing both literal and symlink-resolved paths.
func intoItself(src, dest string) bool {
	if isWithin(dest, src) {
		return true
	}
	rs, err1 := filepath.EvalSymlinks(src)
	rd, err2 := filepath.EvalSymlinks(dest)
	return err1 == nil && err2 == nil && isWithin(rd, rs)
}

// copyItem copies src into the directory dest and returns the new path and
// the special files (FIFOs, sockets, devices) that were skipped.
// Name conflicts produce "name 2.ext", "name 3.ext", ...
//
// Unreadable items inside a folder don't abort the copy: they are listed
// in the report's Failed (QA2-23).
func copyItem(src, dest string) (string, platform.CopyReport, error) {
	var none platform.CopyReport
	info, err := os.Lstat(src)
	if err != nil {
		return "", none, err
	}
	if src == "/" {
		return "", none, badRequest("The root folder can't be copied")
	}
	isDir := info.IsDir()
	if isDir && intoItself(src, dest) {
		return "", none, badRequest("A folder can't be copied into itself: %s", filepath.Base(src))
	}
	target := platform.UniquePath(dest, filepath.Base(src), isDir)
	rep, err := platform.CopyTreeCtl(src, target, nil)
	if err != nil {
		platform.CleanupFailedCopy(target, err)
		return "", none, err
	}
	return target, rep, nil
}

// sameDir reports whether a and b are the same directory, also when one is
// reached through a symlink.
func sameDir(a, b string) bool {
	if a == b {
		return true
	}
	ra, err1 := filepath.EvalSymlinks(a)
	rb, err2 := filepath.EvalSymlinks(b)
	return err1 == nil && err2 == nil && ra == rb
}

// moveItem moves src into the directory dest and returns the new path.
// Moving within the same directory is a no-op. A *platform.PartialMoveError
// is returned together with the target when a cross-device move copied the
// item but could not fully remove the source.
func moveItem(src, dest string) (string, platform.CopyReport, error) {
	var none platform.CopyReport
	info, err := os.Lstat(src)
	if err != nil {
		return "", none, err
	}
	if src == "/" {
		return "", none, badRequest("The root folder can't be moved")
	}
	if sameDir(filepath.Dir(src), dest) {
		return src, none, nil
	}
	isDir := info.IsDir()
	if isDir && intoItself(src, dest) {
		return "", none, badRequest("A folder can't be moved into itself: %s", filepath.Base(src))
	}
	target := platform.UniquePath(dest, filepath.Base(src), isDir)
	skipped, err := platform.MovePathReport(src, target)
	rep := platform.CopyReport{Special: skipped}
	if err != nil {
		var pe *platform.PartialMoveError
		if errors.As(err, &pe) {
			return target, rep, err
		}
		return "", none, err
	}
	return target, rep, nil
}
