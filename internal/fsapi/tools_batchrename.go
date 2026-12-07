package fsapi

// POST /api/batchrename — atomic multi-rename (DESIGN 9.3 / feature E).
//
// All items are validated before anything is touched. An item whose new name
// is free is renamed straight to it; only the items of a swap or cycle
// (a→b, b→a) and case-only renames pass through a unique temporary name in
// their folder, one per cycle. The steps are written to a journal in the
// data folder before the first rename, so a batch cut short by a quit, a
// crash or a lost volume is rolled back when Strom next starts
// (tools_batchrename_journal.go). Any failure rolls back every step already
// done. A successful batch records one undo entry. One batch runs at a
// time, and none while Strom rolls back the batches of its last run.

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"strom/internal/platform"
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		post("/api/batchrename", a.batchRename)
		a.recoverBatchRenames()
	})
}

// brFoldCase: target names are compared case-insensitively (macOS default
// file systems are case-insensitive). Tests may toggle it.
var brFoldCase = runtime.GOOS == "darwin"

// brRename performs a single rename step (swappable to inject failures). It
// never replaces an item at the target (WP F A-07): another program may take
// a name between the checks and the rename.
var brRename = platform.RenameNoReplace

type brItem struct {
	Path    string `json:"path"`
	NewName string `json:"newName"`
}

type brResult struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Error  string `json:"error,omitempty"`
}

func (a *API) batchRename(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Items []brItem `json:"items"`
	}
	if err := decodeBulk(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	results, err := a.runBatchRename(req.Items, true)
	if err != nil {
		writeJSON(w, statusOf(err), errBody(err, map[string]any{"results": results}))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

type brPlan struct {
	src, dst string
	info     os.FileInfo
	noop     bool
	// holder is the item of the batch that is at dst now (itself for a
	// case-only rename), or -1 when dst is free.
	holder int
}

func brKey(p string) string {
	if brFoldCase {
		return strings.ToLower(p)
	}
	return p
}

// runBatchRename validates and executes items. On error the returned
// results carry per-item messages and nothing has been changed.
func (a *API) runBatchRename(items []brItem, record bool) ([]brResult, error) {
	if len(items) == 0 {
		return []brResult{}, badRequest("No items to rename")
	}
	if len(items) > 100000 {
		return []brResult{}, badRequest("Too many items")
	}
	release, err := a.brLock()
	if err != nil {
		return []brResult{}, err
	}
	defer release()
	results := make([]brResult, len(items))
	plans := make([]*brPlan, len(items))
	var firstErr error
	setErr := func(i int, err error) {
		if results[i].Error == "" {
			results[i].Error = errMessage(err)
		}
		if firstErr == nil {
			firstErr = err
		}
	}

	// 1) per-item checks
	srcSeen := map[string]int{}
	for i, it := range items {
		results[i].Source = it.Path
		p, err := a.cleanPath(it.Path)
		if err != nil {
			setErr(i, err)
			continue
		}
		results[i].Source = p
		if toolsInArchive(p) {
			setErr(i, errReadOnly())
			continue
		}
		if err := validName(it.NewName); err != nil {
			setErr(i, err)
			continue
		}
		if p == "/" {
			setErr(i, badRequest("The root folder can't be renamed"))
			continue
		}
		info, err := os.Lstat(p)
		if err != nil {
			setErr(i, err)
			continue
		}
		if j, dup := srcSeen[p]; dup {
			setErr(i, badRequest("The item is listed twice: %s", filepath.Base(p)))
			setErr(j, badRequest("The item is listed twice: %s", filepath.Base(p)))
			continue
		}
		srcSeen[p] = i
		dst := filepath.Join(filepath.Dir(p), it.NewName)
		results[i].Target = dst
		plans[i] = &brPlan{src: p, dst: dst, info: info, noop: dst == p, holder: -1}
	}
	if firstErr != nil {
		return results, firstErr
	}

	// 2) duplicate targets
	targetOwner := map[string]int{}
	for i, pl := range plans {
		k := brKey(pl.dst)
		if j, dup := targetOwner[k]; dup {
			e := conflict("The new name is used more than once: %s", filepath.Base(pl.dst))
			setErr(i, e)
			setErr(j, e)
			continue
		}
		targetOwner[k] = i
	}
	if firstErr != nil {
		return results, firstErr
	}

	// 3) collisions with existing items that are not moving away
	bySrc := map[string]int{}
	for i, pl := range plans {
		if !pl.noop {
			bySrc[brKey(pl.src)] = i
		}
	}
	for i, pl := range plans {
		if pl.noop {
			continue
		}
		ti, err := os.Lstat(pl.dst)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			setErr(i, err)
			continue
		}
		if os.SameFile(ti, pl.info) {
			pl.holder = i // case-only rename of the item itself
			continue
		}
		if pl.holder = brHolder(plans, bySrc, pl.dst, ti); pl.holder < 0 {
			setErr(i, errExists("An item named “%s” already exists", filepath.Base(pl.dst)))
		}
	}
	if firstErr != nil {
		return results, firstErr
	}

	// 4) execute
	steps, err := brSteps(plans)
	if err == nil {
		err = a.brExecute(steps)
	}
	if err != nil {
		cause := err
		var left *brLeftError
		if errors.As(err, &left) {
			cause = left.cause
		}
		for i := range results {
			if now, ok := left.at(i); ok {
				results[i].Error = "Not rolled back: now named “" + filepath.Base(now) + "”"
			} else if left.unsure(i) {
				results[i].Error = "Not rolled back: Strom can't reach it now"
			} else {
				results[i].Error = "Rolled back: " + errMessage(cause)
			}
		}
		return results, err
	}

	var dirs []string
	var undoItems []brItem
	for _, pl := range plans {
		dirs = append(dirs, filepath.Dir(pl.src))
		if !pl.noop {
			undoItems = append(undoItems, brItem{Path: pl.dst, NewName: filepath.Base(pl.src)})
		}
	}
	if record && len(undoItems) > 0 {
		label := fmt.Sprintf("Batch rename (%d)", len(undoItems))
		if len(undoItems) == 1 {
			label = "Rename “" + filepath.Base(undoItems[0].NewName) + "”"
		}
		var paths []string
		for _, it := range undoItems[:min(len(undoItems), undoMaxPaths)] {
			paths = append(paths, it.Path)
		}
		a.RecordUndoEx(label, UndoSourceUser, paths, func() error {
			res, err := a.runBatchRename(undoItems, false)
			if err != nil {
				var left *brLeftError
				if errors.As(err, &left) {
					return err // says where the items are now
				}
				for _, r := range res {
					if r.Error != "" {
						return errors.New(r.Error)
					}
				}
				return err
			}
			return nil
		})
	}
	a.NotifyChanged(dirs...)
	return results, nil
}

func brTempName(dir string) (string, error) {
	for n := 0; n < 100; n++ {
		b := make([]byte, 8)
		rand.Read(b)
		p := filepath.Join(dir, brTempPrefix+hex.EncodeToString(b))
		if _, err := os.Lstat(p); errors.Is(err, os.ErrNotExist) {
			return p, nil
		}
	}
	return "", errors.New("Couldn't create a temporary name")
}

// brHolder finds the item of the batch that is at dst now (ti), or -1.
func brHolder(plans []*brPlan, bySrc map[string]int, dst string, ti os.FileInfo) int {
	if j, ok := bySrc[brKey(dst)]; ok && os.SameFile(ti, plans[j].info) {
		return j
	}
	// a name the file system folds in a way brKey doesn't (Unicode forms)
	for j, other := range plans {
		if !other.noop && os.SameFile(ti, other.info) {
			return j
		}
	}
	return -1
}

// brStep is one rename of a batch. Item is the index of the item it moves,
// Ino its file ID (inode) when the batch started, so that a later start
// renames an item back only while it is the same item; Temp marks a step to
// a temporary hidden name.
type brStep struct {
	From string `json:"from"`
	To   string `json:"to"`
	Item int    `json:"item"`
	Ino  uint64 `json:"ino,omitempty"`
	Temp bool   `json:"temp,omitempty"`
}

// brIno is the file ID of an item (0: unknown).
func brIno(fi os.FileInfo) uint64 {
	if fi == nil {
		return 0
	}
	_, _, ino, _, _ := usageStat(fi)
	return ino
}

// brSteps orders the renames so that every item moves straight to its new
// name as soon as the item holding that name has moved away. Items that
// wait for each other in a cycle (a→b, b→a), and case-only renames, can't:
// one item of each cycle moves to a temporary name first, which frees its
// old name for the next one, and moves on to its new name last. Fewer
// temporary names mean fewer hidden items when a batch is cut short.
func brSteps(plans []*brPlan) ([]brStep, error) {
	n := len(plans)
	waiters := make([][]int, n) // waiters[h]: the items whose new name h holds
	var queue []int
	for i, pl := range plans {
		switch {
		case pl.noop:
		case pl.holder < 0:
			queue = append(queue, i)
		default:
			waiters[pl.holder] = append(waiters[pl.holder], i)
		}
	}
	var steps []brStep
	cur := make([]string, n) // where each item is now
	moved := make([]bool, n) // the item left its old name
	done := make([]bool, n)  // the item has its new name
	walked := make([]int, n) // cycle search marks
	for i, pl := range plans {
		cur[i] = pl.src
	}
	leave := func(i int) {
		if !moved[i] {
			moved[i] = true
			queue = append(queue, waiters[i]...)
		}
	}
	walk, next := 0, 0
	for {
		for len(queue) > 0 {
			i := queue[0]
			queue = queue[1:]
			if done[i] {
				continue
			}
			steps = append(steps, brStep{From: cur[i], To: plans[i].dst, Item: i, Ino: brIno(plans[i].info)})
			done[i] = true
			leave(i)
		}
		for next < n && (plans[next].noop || done[next] || moved[next]) {
			next++
		}
		if next == n {
			return steps, nil
		}
		// every item left waits for an item that waits too: following
		// them ends in a cycle
		walk++
		c := next
		for walked[c] != walk {
			walked[c] = walk
			c = plans[c].holder
		}
		tmp, err := brTempName(filepath.Dir(plans[c].src))
		if err != nil {
			return nil, err
		}
		steps = append(steps, brStep{From: plans[c].src, To: tmp, Item: c, Ino: brIno(plans[c].info), Temp: true})
		cur[c] = tmp
		leave(c)
	}
}

// brExecute runs the steps in order. The journal (brJournal) is written
// before the first rename and marks every step before and after it runs, so
// that the next start can roll back a batch this process could not finish.
// A failure rolls back every step already done.
func (a *API) brExecute(steps []brStep) error {
	if len(steps) == 0 {
		return nil // every item has its new name already
	}
	j, err := a.brJournalStart(steps)
	if err != nil {
		return &httpError{http.StatusInternalServerError, "Couldn't record the rename in Strom's data folder, so nothing was renamed: " + errMessage(err)}
	}
	for k, s := range steps {
		if err := j.set(k, brDoing); err != nil { // no step runs unrecorded
			j.set(k, brNotDone)
			return j.rollback(&httpError{http.StatusInternalServerError, "Couldn't record the rename in Strom's data folder: " + errMessage(err)})
		}
		if _, err := os.Lstat(s.To); err == nil {
			j.set(k, brNotDone)
			return j.rollback(errExists("An item named “%s” already exists", filepath.Base(s.To)))
		}
		if err := brRename(s.From, s.To); err != nil {
			switch brWhere(s) {
			case brDone: // a network volume can report an error for a rename it did
				j.set(k, brDone)
			case brNotDone:
				j.set(k, brNotDone)
				if errors.Is(err, fs.ErrExist) { // taken after the check above
					err = errExists("An item named “%s” already exists", filepath.Base(s.To))
				}
			} // else Strom can't tell (the volume went away): the step stays open
			return j.rollback(err)
		}
		j.set(k, brDone)
	}
	j.commit()
	return nil
}

// brWhere tells whether step s, whose rename reported an error, took place:
// brDone when its item is no longer at From and something is at To,
// brNotDone when something is still at From, brDoing when neither can be
// seen (its volume went away).
func brWhere(s brStep) byte {
	_, ferr := os.Lstat(s.From)
	if ferr == nil {
		return brNotDone
	}
	if _, terr := os.Lstat(s.To); terr == nil && errors.Is(ferr, fs.ErrNotExist) {
		return brDone
	}
	return brDoing
}

// brLeftError is a failed batch whose rollback could not give every item
// its old name back. left maps the item index to where the item is now;
// lost holds the items Strom could not find at all (their volume went away).
type brLeftError struct {
	cause error
	msg   string
	left  map[int]string
	lost  map[int]bool
}

func (e *brLeftError) Error() string { return e.msg }

// Unwrap: the full message and the cause's status come first (statusOf,
// errMessage), the cause's code and kind after it (errCode, errors.Is).
func (e *brLeftError) Unwrap() []error {
	return []error{&httpError{statusOf(e.cause), e.msg}, e.cause}
}

func (e *brLeftError) at(i int) (string, bool) {
	if e == nil {
		return "", false
	}
	p, ok := e.left[i]
	return p, ok
}

func (e *brLeftError) unsure(i int) bool { return e != nil && e.lost[i] }

// brLockWait is how long a batch waits for the one running before it, or
// for the rollback of the batches Strom's last run could not finish.
var brLockWait = 30 * time.Second

// brLock lets one batch run at a time: a batch plans its renames from what
// is on disk, and the rollback at start checks that every item is still
// where the journal says.
func (a *API) brLock() (release func(), err error) {
	sem := a.brSem()
	select {
	case sem <- struct{}{}:
		return func() { <-sem }, nil
	default:
	}
	t := time.NewTimer(brLockWait)
	defer t.Stop()
	select {
	case sem <- struct{}{}:
		return func() { <-sem }, nil
	case <-t.C:
		return nil, &httpError{http.StatusServiceUnavailable, "Strom is still busy with another rename, or with giving the items of an interrupted rename their old names back. Try again in a moment."}
	}
}

func (a *API) brSem() chan struct{} {
	return a.State("batchrename.lock", func() any { return make(chan struct{}, 1) }).(chan struct{})
}
