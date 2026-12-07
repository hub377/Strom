package fsapi

// Journal of a running batch rename (POST /api/batchrename, /api/rename/mask
// with apply, their undo). Without it, a batch cut short between its steps
// (Strom quits or is killed while a slow network or USB volume renames
// thousands of items, a crash, a volume that goes away) left items under
// temporary hidden names, and nothing recorded their old names.
//
// <config>/rename-journal/<random>.journal, one per running batch:
//
//	{"version":1,"steps":[{"from","to","item","temp"?},…]}   written with
//	                                   store.WriteAtomic before the first rename
//	+3                                 step 3 done
//	-3                                 step 3 undone (rollback)
//	ok                                 the batch finished
//
// The marks are appended without fsync: a quit, crash or kill of Strom keeps
// what was written; only a power cut can lose the last ones, and recovery
// then goes by what it finds on disk. The file is removed when the batch
// finished or was rolled back completely. When a rollback leaves items
// under temporary names (their volume went away), the journal keeps just
// those for the next start.
//
// At start (fsapi.New, while Strom holds the data folder, AD-2) every
// journal left behind is rolled back: the steps marked done and not undone,
// plus the step that was running if it took place, are undone newest first,
// never replacing anything; an item still under a temporary name always goes
// back to its old name, or to the next free name next to it.

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"strom/internal/store"
)

const (
	brJournalDir     = "rename-journal"
	brJournalExt     = ".journal"
	brJournalVersion = 1
	brTempPrefix     = ".strom-rename-"
)

type brJournalHead struct {
	Version int      `json:"version"`
	Steps   []brStep `json:"steps"`
}

// brJournal is the journal of one running batch.
type brJournal struct {
	path string
	f    *os.File // marks are appended here
}

// brJournalStart writes the journal of steps; the batch must not start
// without it.
func (a *API) brJournalStart(steps []brStep) (*brJournal, error) {
	var rnd [8]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return nil, err
	}
	p := filepath.Join(a.opts.ConfigDir, brJournalDir, hex.EncodeToString(rnd[:])+brJournalExt)
	if err := brWriteHead(p, steps); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		os.Remove(p)
		return nil, err
	}
	return &brJournal{path: p, f: f}, nil
}

func brWriteHead(p string, steps []brStep) error {
	head, err := json.Marshal(brJournalHead{Version: brJournalVersion, Steps: steps})
	if err != nil {
		return err
	}
	return store.WriteAtomic(p, append(head, '\n'), store.DefaultPerm)
}

// mark records that step k was done (or undone).
func (j *brJournal) mark(k int, done bool) {
	c := "+"
	if !done {
		c = "-"
	}
	j.f.Write([]byte(c + strconv.Itoa(k) + "\n"))
}

// commit ends a batch that finished. The "ok" mark keeps the next start
// from rolling it back should the file outlive this call.
func (j *brJournal) commit() {
	j.f.Write([]byte("ok\n"))
	j.f.Close()
	brRemoveJournal(j.path)
}

// rollback undoes the done steps after cause stopped the batch. Items that
// can't get their old name back are named in the error; those still under a
// temporary name stay in the journal for the next start.
func (j *brJournal) rollback(steps []brStep, done []int, cause error) error {
	left := brUndo(steps, done, func(k int) { j.mark(k, false) })
	j.f.Close()
	if len(left) == 0 {
		brRemoveJournal(j.path)
		return cause
	}
	hidden := brHiddenSteps(steps, left)
	kept := false
	if len(hidden) > 0 {
		kept = brWriteHead(j.path, hidden) == nil
	} else {
		brRemoveJournal(j.path)
	}
	src := brSources(steps)
	items := make([]int, 0, len(left))
	for i := range left {
		items = append(items, i)
	}
	sort.Ints(items)
	var names []string
	for _, i := range items {
		names = append(names, "“"+filepath.Base(src[i])+"” is now named “"+filepath.Base(left[i])+"”")
	}
	msg := errMessage(cause) + ". Not all old names could be restored: " + strings.Join(names, ", ")
	if kept {
		msg += ". Strom gives the hidden items their old names back when it next starts"
	}
	return &brLeftError{cause: cause, msg: msg, left: left}
}

// brSources maps every item to its old name (the From of its first step).
func brSources(steps []brStep) map[int]string {
	src := map[int]string{}
	for _, s := range steps {
		if _, ok := src[s.Item]; !ok {
			src[s.Item] = s.From
		}
	}
	return src
}

// brHiddenSteps returns, for every item left under one of the batch's
// temporary names, the step that put it there.
func brHiddenSteps(steps []brStep, left map[int]string) []brStep {
	var out []brStep
	for _, s := range steps {
		if s.Temp && left[s.Item] == s.To {
			out = append(out, s)
		}
	}
	return out
}

func brRemoveJournal(p string) {
	if os.Remove(p) != nil {
		return
	}
	// make the removal durable: a journal that comes back after a power cut
	// would roll back a batch that finished
	if d, err := os.Open(filepath.Dir(p)); err == nil {
		d.Sync()
		d.Close()
	}
}

// brParseJournal reads a journal: its steps, the marks (step → done or
// undone, the last mark wins), the first step after the last one marked done,
// and whether the batch finished. A mark cut off by a crash is ignored.
func brParseJournal(b []byte) (steps []brStep, marks map[int]bool, next int, finished bool, err error) {
	headLine, rest, _ := bytes.Cut(b, []byte("\n"))
	var head brJournalHead
	if err := json.Unmarshal(headLine, &head); err != nil {
		return nil, nil, 0, false, err
	}
	if head.Version != brJournalVersion {
		return nil, nil, 0, false, fmt.Errorf("unknown journal version %d", head.Version)
	}
	for _, s := range head.Steps {
		if !brValidStep(s) {
			return nil, nil, 0, false, errors.New("invalid step")
		}
	}
	marks = map[int]bool{}
	for _, line := range strings.Split(string(rest), "\n") {
		if line == "ok" {
			finished = true
			continue
		}
		if len(line) < 2 || (line[0] != '+' && line[0] != '-') {
			continue
		}
		k, err := strconv.Atoi(line[1:])
		if err != nil || k < 0 || k >= len(head.Steps) {
			continue
		}
		marks[k] = line[0] == '+'
		if line[0] == '+' && k+1 > next {
			next = k + 1
		}
	}
	return head.Steps, marks, next, finished, nil
}

// brValidStep: a batch step renames within one folder, and its temporary
// names are Strom's own. Anything else in a journal is not acted on.
func brValidStep(s brStep) bool {
	if !filepath.IsAbs(s.From) || !filepath.IsAbs(s.To) || filepath.Clean(s.From) != s.From || filepath.Clean(s.To) != s.To ||
		filepath.Dir(s.From) != filepath.Dir(s.To) || s.From == s.To || s.Item < 0 {
		return false
	}
	return !s.Temp || strings.HasPrefix(filepath.Base(s.To), brTempPrefix)
}

// recoverBatchRenames rolls back the batch renames an earlier run of Strom
// could not finish. The journals are listed now, before any request can
// start a new batch; the renames run in the background.
func (a *API) recoverBatchRenames() {
	dir := filepath.Join(a.opts.ConfigDir, brJournalDir)
	des, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var paths []string
	for _, de := range des {
		name := de.Name()
		switch {
		case !de.Type().IsRegular():
		case strings.HasSuffix(name, brJournalExt):
			paths = append(paths, filepath.Join(dir, name))
		case strings.HasPrefix(name, "."):
			os.Remove(filepath.Join(dir, name)) // a journal write cut short: no rename had started
		}
	}
	if len(paths) == 0 {
		return
	}
	a.goSafe("batchrename.recover", func() {
		for _, p := range paths {
			a.brRecover(p)
		}
	})
}

// brRecover rolls back the batch of one journal left behind.
func (a *API) brRecover(p string) {
	b, err := os.ReadFile(p)
	if err != nil {
		appLog("batch rename: can't read %s: %v", filepath.Base(p), err)
		return
	}
	steps, marks, next, finished, err := brParseJournal(b)
	if err != nil {
		appLog("batch rename: %s not used: %v", filepath.Base(p), err)
		return
	}
	if finished {
		brRemoveJournal(p)
		return
	}
	in := map[int]bool{}
	for k, done := range marks {
		if done {
			in[k] = true
		}
	}
	// the step that was running when Strom stopped may have taken place
	for k := next; k < len(steps) && brHappened(steps[k]); k++ {
		in[k] = true
	}
	// an item still under a temporary name always goes back
	for k, s := range steps {
		if s.Temp && !in[k] && pathExists(s.To) {
			in[k] = true
		}
	}
	done := make([]int, 0, len(in))
	for k := range in {
		done = append(done, k)
	}
	sort.Ints(done)
	left := brUndo(steps, done, func(int) {})
	var dirs []string
	for _, k := range done {
		dirs = append(dirs, filepath.Dir(steps[k].From))
	}
	a.NotifyChanged(dirs...)
	if hidden := brHiddenSteps(steps, left); len(hidden) > 0 {
		// their folders are not reachable now (a volume that is not
		// connected): try again at the next start
		if err := brWriteHead(p, hidden); err != nil {
			appLog("batch rename: can't keep %s: %v", filepath.Base(p), err)
		}
		appLog("batch rename: rolled back a rename that was cut short; %d hidden item(s) wait for their folder", len(hidden))
		return
	}
	brRemoveJournal(p)
	if len(done) > 0 {
		appLog("batch rename: rolled back a rename that was cut short (%d step(s) undone, %d item(s) not at their old name)", len(done), len(left))
	}
}
