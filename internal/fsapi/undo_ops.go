package fsapi

// Undo wiring for the file operations (DESIGN 9.3 /api/undo). Every
// recorder captures enough state to check, at undo time, that the world
// still looks like right after the operation; otherwise undo fails with a
// message (409) instead of touching changed data.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"strom/internal/platform"
)

// treeSig is a cheap fingerprint of a file or directory tree.
type treeSig struct {
	isDir bool
	count int64
	size  int64
	mtime int64 // max mtime (ns) in the tree
	ok    bool  // false when the tree was too large to fingerprint fully
}

const sigMaxEntries = 20000

func signature(p string) (treeSig, error) {
	fi, err := os.Lstat(p)
	if err != nil {
		return treeSig{}, err
	}
	s := treeSig{isDir: fi.IsDir(), size: fi.Size(), mtime: fi.ModTime().UnixNano(), ok: true}
	if !fi.IsDir() {
		return s, nil
	}
	s.size = 0
	deadline := time.Now().Add(time.Second)
	walkErr := filepath.WalkDir(p, func(q string, d fs.DirEntry, err error) error {
		if err != nil || q == p {
			return nil
		}
		s.count++
		if s.count > sigMaxEntries || time.Now().After(deadline) {
			s.ok = false
			return filepath.SkipAll
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if info.Mode().IsRegular() {
			s.size += info.Size()
		}
		if m := info.ModTime().UnixNano(); m > s.mtime {
			s.mtime = m
		}
		return nil
	})
	return s, walkErr
}

func errChanged(p string) error {
	return conflict("“%s” has changed in the meantime", filepath.Base(p))
}

func errGone(p string) error {
	return conflict("“%s” no longer exists", filepath.Base(p))
}

func errOccupied(p string) error {
	return errExists("The name “%s” is already taken", filepath.Base(p))
}

func pathExists(p string) bool { _, err := os.Lstat(p); return err == nil }

// itemID captures what identifies the item at p for a later sameItem check
// (nil when p can't be stat'ed).
func itemID(p string) os.FileInfo {
	fi, err := os.Lstat(p)
	if err != nil {
		return nil
	}
	return fi
}

// sameItem reports whether p is still the item that was described by was:
// the same file system object (device and inode) of the same kind, and for
// a file also the same size and modification time, so a recycled inode
// number can't pass for it. A folder compares by identity only, as Finder
// may write a .DS_Store into a folder shown in the Trash. Undo uses it for
// items in the Trash: after Empty Trash, Finder gives the freed name to the
// next item trashed with the same name.
func sameItem(p string, was os.FileInfo) bool {
	if was == nil {
		return false
	}
	cur, err := os.Lstat(p)
	if err != nil || !os.SameFile(was, cur) || was.Mode().Type() != cur.Mode().Type() {
		return false
	}
	return was.IsDir() || (was.Size() == cur.Size() && was.ModTime().Equal(cur.ModTime()))
}

// errNotInTrash: the Trash no longer holds the item moved there from orig.
func errNotInTrash(orig string) error {
	return conflict("“%s” is no longer in the Trash", filepath.Base(orig))
}

// checkUnchanged verifies p still matches sig.
func checkUnchanged(p string, sig treeSig) error {
	cur, err := signature(p)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return errGone(p)
		}
		return err
	}
	// A fingerprint that stopped early (too many items, or the walk took
	// too long) covers only part of the tree: two of them match while a
	// file further on was edited, so it can't show that p is unchanged.
	if !sig.ok {
		return conflict("“%s” is too large to check for changes; move it to the Trash yourself if you no longer need it", filepath.Base(p))
	}
	if cur != sig {
		return errChanged(p)
	}
	return nil
}

// countLabel builds "Move “a.txt”" (one item) or "Move 3 items".
func countLabel(verb string, paths []string) string {
	if len(paths) == 1 {
		return verb + " “" + filepath.Base(paths[0]) + "”"
	}
	return verb + " " + plural(len(paths), "item", "items")
}

// plural returns "1 item" / "3 items".
func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// trashItem moves p to the trash via the platform. warning is set when a
// cross-device trash copied the item but could not fully remove the source.
func (a *API) trashItem(p string) (res platform.TrashResult, warning string, err error) {
	res, err = platform.TrashWithResult(a.opts.Platform, p)
	var pe *platform.PartialMoveError
	if errors.As(err, &pe) && res.Target != "" {
		res.Restorable = false
		return res, partialMsg(pe), nil
	}
	return res, "", err
}

// trashCreated is the shared undo for "something was created": trash every
// path if it is unchanged. All paths are checked before anything is moved.
func (a *API) trashCreated(label string, paths []string, sigs []treeSig) error {
	for i, p := range paths {
		if err := checkUnchanged(p, sigs[i]); err != nil {
			return err
		}
	}
	var dirs []string
	defer func() { a.NotifyChanged(dirs...) }()
	for i, p := range paths {
		if _, _, err := a.trashItem(p); err != nil {
			// keep the rest undoable instead of losing it (QA2-13)
			a.recordTrashCreatedSigs(label, paths[i:], sigs[i:])
			return fmt.Errorf("%s", errMessage(err))
		}
		dirs = append(dirs, filepath.Dir(p))
	}
	return nil
}

func (a *API) recordTrashCreatedSigs(label string, paths []string, sigs []treeSig) {
	paths = append([]string(nil), paths...)
	sigs = append([]treeSig(nil), sigs...)
	a.RecordUndoEx(label, UndoSourceUser, paths, func() error { return a.trashCreated(label, paths, sigs) })
}

func (a *API) recordTrashCreated(label string, paths []string) {
	if len(paths) == 0 {
		return
	}
	sigs := make([]treeSig, len(paths))
	for i, p := range paths {
		s, err := signature(p)
		if err != nil {
			return
		}
		sigs[i] = s
	}
	a.recordTrashCreatedSigs(label, paths, sigs)
}

// recordCreateUndo: new folder / new file.
func (a *API) recordCreateUndo(created string, dir bool) {
	label := "New file “" + filepath.Base(created) + "”"
	if dir {
		label = "New folder “" + filepath.Base(created) + "”"
	}
	a.recordTrashCreated(label, []string{created})
}

// recordCopyUndo: copies are trashed if unchanged.
func (a *API) recordCopyUndo(targets []string) {
	a.recordTrashCreated(countLabel("Copy", targets), targets)
}

// recordRenameUndo: rename back if the new name still exists and the old
// name is free.
func (a *API) recordRenameUndo(oldPath, newPath string) {
	a.RecordUndoEx("Rename “"+filepath.Base(oldPath)+"”", UndoSourceUser, []string{newPath}, func() error {
		if !pathExists(newPath) {
			return errGone(newPath)
		}
		rename := renameExcl
		if fi, err := os.Lstat(oldPath); err == nil {
			ni, _ := os.Lstat(newPath)
			if ni == nil || !os.SameFile(fi, ni) { // case-only renames are the same file
				return errOccupied(oldPath)
			}
			// a case-only rename back: the old name is this very item, which
			// an exclusive rename would refuse
			rename = os.Rename
		}
		if err := rename(newPath, oldPath); err != nil {
			if errors.Is(err, fs.ErrExist) { // taken after the check above
				return errOccupied(oldPath)
			}
			return fmt.Errorf("%s", errMessage(err))
		}
		a.NotifyChanged(filepath.Dir(oldPath))
		return nil
	})
}

type movePair struct{ src, target string }

// recordMoveUndo: move every item back (all checked first).
func (a *API) recordMoveUndo(pairs []movePair) {
	if len(pairs) == 0 {
		return
	}
	srcs := make([]string, len(pairs))
	for i, p := range pairs {
		srcs[i] = p.src
	}
	targets := make([]string, 0, min(len(pairs), undoMaxPaths))
	for _, p := range pairs[:min(len(pairs), undoMaxPaths)] {
		targets = append(targets, p.target)
	}
	a.RecordUndoEx(countLabel("Move", srcs), UndoSourceUser, targets, func() error {
		for _, p := range pairs {
			if !pathExists(p.target) {
				return errGone(p.target)
			}
			if pathExists(p.src) {
				return errOccupied(p.src)
			}
			if !isDirPath(filepath.Dir(p.src)) {
				return conflict("The original folder “%s” no longer exists", filepath.Dir(p.src))
			}
		}
		var dirs []string
		defer func() { a.NotifyChanged(dirs...) }()
		for i, p := range pairs {
			if err := undoMovePath(p.target, p.src); err != nil {
				// the items moved back so far stay undone; the rest
				// remains undoable (QA2-13)
				a.recordMoveUndo(pairs[i:])
				return fmt.Errorf("%s", errMessage(err))
			}
			dirs = append(dirs, filepath.Dir(p.src), filepath.Dir(p.target))
		}
		return nil
	})
}

// recordTrashUndo: put back items whose trash location is known and
// restorable. It is called right after the items went to the Trash and
// records what each one is there, so undo never puts back another item that
// took the same name in the Trash later.
func (a *API) recordTrashUndo(pairs []movePair) {
	ids := make([]os.FileInfo, len(pairs))
	for i, p := range pairs {
		ids[i] = itemID(p.target)
	}
	a.recordTrashUndoIDs(pairs, ids)
}

func (a *API) recordTrashUndoIDs(pairs []movePair, ids []os.FileInfo) {
	if len(pairs) == 0 {
		return
	}
	label := "Move to Trash “" + filepath.Base(pairs[0].src) + "”"
	if len(pairs) > 1 {
		label = "Move to Trash (" + strconv.Itoa(len(pairs)) + ")"
	}
	var origs []string
	for _, p := range pairs[:min(len(pairs), undoMaxPaths)] {
		origs = append(origs, p.src)
	}
	a.RecordUndoEx(label, UndoSourceUser, origs, func() error {
		for i, p := range pairs {
			if !sameItem(p.target, ids[i]) {
				return errNotInTrash(p.src)
			}
			if pathExists(p.src) {
				return errOccupied(p.src)
			}
			if !isDirPath(filepath.Dir(p.src)) {
				return conflict("The original folder “%s” no longer exists", filepath.Dir(p.src))
			}
		}
		var dirs []string
		defer func() { a.NotifyChanged(dirs...) }()
		for i, p := range pairs {
			if err := platform.RestoreFromTrash(p.target, p.src); err != nil {
				a.recordTrashUndoIDs(pairs[i:], ids[i:]) // QA2-13
				return fmt.Errorf("%s", errMessage(err))
			}
			dirs = append(dirs, filepath.Dir(p.src))
		}
		return nil
	})
}

// renameExcl renames without ever replacing what is at the target (WP F
// A-07): another program may take the name between a check and the rename.
// A seam for tests that race for the name.
var renameExcl = platform.RenameNoReplace

// undoMovePath moves an item back during undo (a seam for tests).
var undoMovePath = platform.MovePath
