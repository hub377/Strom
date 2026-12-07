package fsapi

// Staging (adverse-storage#1, #5; platform/staging.go): new items are
// written under a hidden temp name and renamed into place when complete,
// and the temp names are journalled in the data folder so that the next
// start removes what a crash left behind (or puts back content that was
// moved into a temp name).

import (
	"errors"
	"io/fs"
	"net/http"
	"path/filepath"
	"sync"

	"strom/internal/platform"
)

// stagingJournalName is the journal file in the data folder. It exists
// while a copy, move, compression or extraction is writing, and after a
// crash until the next start deals with what it lists.
const stagingJournalName = "staging.jsonl"

type stagingState struct {
	once  sync.Once
	j     *platform.StagingJournal
	unset func()
}

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		a.startStaging()
	})
	RegisterCloseHook(func(a *API) {
		if v, ok := a.lookupState("staging"); ok {
			st := v.(*stagingState)
			st.once.Do(func() {
				st.unset()
				st.j.Close()
			})
		}
	})
}

// startStaging opens the journal, makes it this process's journal and, in
// the background (a stat on a volume that stopped answering can hang),
// deals with what an earlier run left.
func (a *API) startStaging() {
	j, left, err := platform.OpenStagingJournal(filepath.Join(a.opts.ConfigDir, stagingJournalName))
	if err != nil {
		return // no journal: a crash leaks its temp names, as before
	}
	a.State("staging", func() any { return &stagingState{j: j, unset: platform.SetStagingJournal(j)} })
	if len(left) > 0 {
		a.goSafe("staging.recover", func() {
			if changed := j.Recover(left); len(changed) > 0 {
				a.NotifyChanged(changed...)
			}
		})
	}
}

// stageNew creates a new item named name (or "name 2", "name 3", ... when
// that is taken, like createUnique) in dir: write gets a hidden temp path
// in dir, which it must create, and the result is renamed into place only
// when write succeeded, so nothing appears under the real name while it is
// written and a crash leaves only the temp name. keepOnCancel publishes
// what a cancelled write completed (extraction keeps completed items, DESIGN
// 10.2); the cancel error is returned with the path. Errors name the item
// (dir/name), not the temp name.
func stageNew(dir, name string, isDir bool, write func(tmp string) error, keepOnCancel bool) (string, error) {
	tmp := platform.TempSibling(filepath.Join(dir, name))
	platform.StageBegin(tmp, "")
	err := platform.RetargetErr(write(tmp), tmp, filepath.Join(dir, name))
	if err != nil && !(keepOnCancel && isCancel(err) && pathExists(tmp)) {
		platform.RemoveStaging(tmp)
		return "", err
	}
	for n := 1; n < 10000; n++ {
		p := filepath.Join(dir, numberedName(name, n, isDir))
		rerr := platform.RenameNoReplace(tmp, p)
		if rerr == nil {
			platform.StageEnd(tmp)
			return p, err
		}
		if !errors.Is(rerr, fs.ErrExist) {
			platform.RemoveStaging(tmp)
			if err != nil {
				return "", err // cancelled: the completed items can't be kept
			}
			return "", platform.RetargetErr(rerr, tmp, p)
		}
	}
	platform.RemoveStaging(tmp)
	if err != nil {
		return "", err
	}
	return "", conflict("Couldn't find a free name for %s", name)
}
