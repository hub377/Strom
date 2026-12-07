package fsapi

// Staging journal (adverse-storage#5; platform/staging.go): the hidden temp
// names that moves, replacements and extractions write are journalled in
// the data folder, so that the next start removes what a crash left behind
// (or puts back content that was moved into a temp name).

import (
	"net/http"
	"path/filepath"
	"sync"

	"strom/internal/platform"
)

// stagingJournalName is the journal file in the data folder. It exists only
// while a copy, move, compression or extraction is writing.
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
