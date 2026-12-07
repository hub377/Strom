package fsapi

// WP F (A-02, binding decision 1): replacing an existing item never destroys
// it before the new content is complete. New content is written to a hidden
// temp name in the destination folder; only when that succeeded the old item
// goes to the Trash (restorable, recorded in the undo journal) and the temp
// name is renamed into place. On any failure the temp is removed and the old
// item stays where it was; moved content is never removed: it goes back to
// its source, or stays visible next to the target. Used by job "replace",
// archive extraction over existing files (both through job.place), sync and
// folder rules.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"strom/internal/platform"
)

// replaceResult is what replaceInto did.
type replaceResult struct {
	trash  platform.TrashResult // where the old item went
	warn   string               // non-fatal problem trashing the old item
	rep    platform.CopyReport  // copy: skipped/failed items
	skip   []string             // move: skipped special files
	moveEr error                // move: a *platform.PartialMoveError, when the source was left partly
}

// replaceInto puts src at target, which exists. move=true removes src (a
// rename on the same volume, copy + verify + remove across volumes).
func (a *API) replaceInto(src, target string, move bool, ctl *platform.CopyControl) (replaceResult, error) {
	var res replaceResult
	tmp := platform.TempSibling(target)
	// Journalled (adverse-storage#5): after a crash the next start removes a
	// partial copy, and puts moved content (the only copy) back to src.
	origin := ""
	if move {
		origin = src
	}
	platform.StageBegin(tmp, origin)
	if move {
		skipped, err := platform.MovePathCtl(src, tmp, ctl)
		res.skip = skipped
		var pe *platform.PartialMoveError
		if err != nil && !errors.As(err, &pe) {
			platform.StageEnd(tmp) // MovePathCtl removed its own partial copy
			return res, platform.RetargetErr(err, tmp, target)
		}
		res.moveEr = err
	} else {
		rep, err := platform.CopyTreeCtl(src, tmp, ctl)
		for i := range rep.Failed {
			rep.Failed[i].Err = platform.RetargetErr(rep.Failed[i].Err, tmp, target)
		}
		res.rep = rep
		if err != nil {
			platform.RemoveStaging(tmp) // our own temp name
			return res, platform.RetargetErr(err, tmp, target)
		}
	}
	rollback := func(cause error) (replaceResult, error) {
		if move {
			// tmp holds moved content: never removed. After a partial move
			// (res.moveEr) it is the only complete copy of what already left
			// src, and src is in the way of putting it back.
			if res.moveEr == nil && !pathExists(src) {
				if err := platform.MovePath(tmp, src); err == nil {
					platform.StageEnd(tmp)
					return res, cause
				}
			}
			if p, err := showBeside(tmp, target); err == nil {
				return res, errors.New(errMessage(cause) + " (the moved content was kept as “" + filepath.Base(p) + "”)")
			}
			// stays journalled: the next start puts it back or shows it
			return res, errors.New(errMessage(cause) + " (the new content was left as “" + filepath.Base(tmp) + "”)")
		}
		platform.RemoveStaging(tmp)
		return res, cause
	}
	tr, warn, err := a.trashItem(target)
	if err != nil {
		return rollback(err)
	}
	res.trash, res.warn = tr, warn
	if err := platform.RenameNoReplace(tmp, target); err != nil {
		// put the old item back so nothing is lost
		if tr.Restorable && tr.Target != "" {
			platform.RestoreFromTrash(tr.Target, target)
		}
		res.trash = platform.TrashResult{}
		return rollback(err)
	}
	platform.StageEnd(tmp)
	return res, nil
}

// showBeside renames the temp name tmp to a free visible name next to
// target ("Photos 2") and takes it off the staging journal.
func showBeside(tmp, target string) (string, error) {
	fi, err := os.Lstat(tmp)
	if err != nil {
		return "", err
	}
	for try := 0; ; try++ {
		p := platform.UniquePath(filepath.Dir(target), filepath.Base(target), fi.IsDir())
		err := platform.RenameNoReplace(tmp, p)
		if err == nil {
			platform.StageEnd(tmp)
			return p, nil
		}
		if !errors.Is(err, fs.ErrExist) || try >= 100 {
			return "", err
		}
	}
}
