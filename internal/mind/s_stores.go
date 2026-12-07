package mind

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"strom/internal/store"
)

// Versioned stores of Strom Mind (PLAN AD-3): a damaged file is moved
// aside as <name>.corrupt-<timestamp> and its previous generation
// (<name>.bak) is used; a file from a newer Strom is used read-only and never
// overwritten. Version 1 is the first versioned format: roots.json files
// written before it have no version field and load unchanged; learn.json
// already carried "version": 1.
//
// learn.json is derived from file and folder names, so it keeps no previous
// generation: a copy must not outlive the purge of a folder set to Off
// (AD-5). A damaged learn.json starts over and is learned again.
var (
	rootsSpec = store.Spec{Name: "Strom Mind folders", Version: 1, Indent: true}
	learnSpec = store.Spec{Name: "Strom Mind learning", Version: 1, NoBackup: true}
)

// reportWriteFailed tells the banner that a save of a Strom Mind file failed
// (adverse-storage#6). The store stays dirty and is saved again at the next
// interval and at quit; a repeated failure keeps the first report, so a
// dismissed banner stays dismissed.
func reportWriteFailed(path, name string, err error) {
	logf("mind: cannot save %s: %v", path, err)
	store.Report(path, name, false, store.Issue{Kind: store.KindWriteFailed,
		Message: fmt.Sprintf("%s could not be saved (%s). Strom keeps the changes and tries again; free some disk space or check the data folder.", name, saveErrText(err))})
}

// clearWriteFailed forgets a write failure once a save of path succeeded.
func clearWriteFailed(path string) {
	if is, ok := store.IssueOf(path); ok && is.Kind == store.KindWriteFailed {
		store.Clear(path)
	}
}

// saveErrText is the cause of a failed save without the file's full path.
func saveErrText(err error) string {
	var pe *fs.PathError
	var le *os.LinkError
	switch {
	case errors.As(err, &pe):
		return pe.Err.Error()
	case errors.As(err, &le):
		return le.Err.Error()
	}
	return err.Error()
}
