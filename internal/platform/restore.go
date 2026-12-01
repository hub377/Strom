package platform

import (
	"errors"
	"os"
	"path/filepath"
)

// TrashResult describes where Trash put an item.
type TrashResult struct {
	// Target is the item's location inside the trash ("" when unknown).
	Target string
	// Restorable is true when Strom itself may move Target back to the
	// original path (undo). It is false e.g. for items Finder deleted:
	// Finder keeps its own Put Back bookkeeping for those.
	Restorable bool
}

// TrashReporter is implemented by platforms that can report whether a
// trashed item can be put back by Strom. Platforms without it are treated
// as restorable whenever Trash returns a non-empty target.
type TrashReporter interface {
	TrashEx(path string) (TrashResult, error)
}

// TrashWithResult trashes path via p, reporting restorability.
func TrashWithResult(p Platform, path string) (TrashResult, error) {
	if tr, ok := p.(TrashReporter); ok {
		return tr.TrashEx(path)
	}
	target, err := p.Trash(path)
	return TrashResult{Target: target, Restorable: err == nil && target != ""}, err
}

// RestoreFromTrash moves a trashed item back to orig. orig must not exist.
// A freedesktop "../info/<name>.trashinfo" companion file is removed.
func RestoreFromTrash(trashed, orig string) error {
	if _, err := os.Lstat(orig); err == nil {
		return os.ErrExist
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := MovePath(trashed, orig); err != nil {
		return err
	}
	dir := filepath.Dir(trashed)
	if filepath.Base(dir) == "files" {
		os.Remove(filepath.Join(filepath.Dir(dir), "info", filepath.Base(trashed)+".trashinfo"))
	}
	return nil
}

// TrashEx implements TrashReporter.
func (l *Linux) TrashEx(p string) (TrashResult, error) {
	t, err := l.Trash(p)
	return TrashResult{Target: t, Restorable: err == nil && t != ""}, err
}

// TrashEx implements TrashReporter.
func (t *Test) TrashEx(p string) (TrashResult, error) {
	target, err := t.Trash(p)
	return TrashResult{Target: target, Restorable: err == nil}, err
}
