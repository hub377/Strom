package fsapi

// Undo for tag changes (the user's edits through /api/tags/set and the
// folder rules' tag/untag steps). A change is undone as the change it was,
// not by writing back the old list: tags set since (in Strom or Finder)
// stay. Undo refuses when another item now has the path.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"strom/internal/finder"
)

// tagEdit is one item's tag change, kept for undo.
type tagEdit struct {
	path          string
	item          os.FileInfo // the item changed (nil: identity not checked)
	before, after []finder.Tag
}

func newTagEdit(p string, before, after []finder.Tag) tagEdit {
	fi, _ := os.Lstat(p)
	return tagEdit{path: p, item: fi, before: before, after: after}
}

// check verifies that the path still names the item whose tags changed.
func (e tagEdit) check() error {
	fi, err := os.Lstat(e.path)
	if err != nil {
		return errGone(e.path)
	}
	if e.item != nil && !os.SameFile(e.item, fi) {
		return conflict("“%s” has been replaced by another item since", filepath.Base(e.path))
	}
	return nil
}

// undo reverts the change after checking the item.
func (e tagEdit) undo() error {
	if err := e.check(); err != nil {
		return err
	}
	if err := finder.RevertTags(e.path, e.before, e.after); err != nil {
		return conflict("%s", tagErr(err))
	}
	return nil
}

// recordTagUndo records one undo entry for a tag edit by the user.
func (a *API) recordTagUndo(label string, edits []tagEdit) {
	if len(edits) == 0 {
		return
	}
	edits = append([]tagEdit(nil), edits...)
	var paths []string
	for _, e := range edits[:min(len(edits), undoMaxPaths)] {
		paths = append(paths, e.path)
	}
	a.RecordUndoEx(label, UndoSourceUser, paths, func() error {
		for _, e := range edits {
			if err := e.check(); err != nil {
				return err
			}
		}
		var dirs []string
		defer func() { a.NotifyChanged(dirs...) }()
		for i, e := range edits {
			if err := e.undo(); err != nil {
				a.recordTagUndo(label, edits[i:]) // the rest stays undoable (QA2-13)
				return err
			}
			dirs = append(dirs, filepath.Dir(e.path))
		}
		return nil
	})
}

// tagEditLabel names a tag edit for the undo history, e.g. `Add tag “Red”
// to 3 items`.
func tagEditLabel(add []finder.Tag, remove []string, edits []tagEdit) string {
	target := "“" + filepath.Base(edits[0].path) + "”"
	if len(edits) > 1 {
		target = plural(len(edits), "item", "items")
	}
	switch {
	case len(remove) == 0 && len(add) == 1:
		return fmt.Sprintf("Add tag “%s” to %s", finder.NormalizeTag(add[0]).Name, target)
	case len(remove) == 0:
		return "Add tags to " + target
	case len(add) == 0 && len(remove) == 1:
		return fmt.Sprintf("Remove tag “%s” from %s", strings.TrimSpace(remove[0]), target)
	case len(add) == 0:
		return "Remove tags from " + target
	}
	return "Change tags of " + target
}
