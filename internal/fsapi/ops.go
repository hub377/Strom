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
// it inside itself. The folders are compared as file system objects, not
// by spelling: on a Mac one folder has many paths (names that differ only
// in case or Unicode normalisation on APFS, firmlinks such as
// /System/Volumes/Data/Users, symlinks), and a copy into its own subfolder
// keeps walking into the copy it is writing until the path is too long.
// dest and each folder above it, as given and with symlinks resolved, are
// compared with src.
func intoItself(src, dest string) bool {
	if isWithin(dest, src) {
		return true
	}
	si, err := os.Stat(src)
	if err != nil {
		return false
	}
	starts := []string{dest}
	if rd, err := filepath.EvalSymlinks(dest); err == nil && rd != dest {
		starts = append(starts, rd)
	}
	for _, d := range starts {
		for {
			if fi, err := os.Stat(d); err == nil && os.SameFile(si, fi) {
				return true
			}
			parent := filepath.Dir(d)
			if parent == d {
				break
			}
			d = parent
		}
	}
	return false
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
// reached through a symlink or spelled differently (see intoItself).
func sameDir(a, b string) bool {
	if a == b {
		return true
	}
	ai, err1 := os.Stat(a)
	bi, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(ai, bi)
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
