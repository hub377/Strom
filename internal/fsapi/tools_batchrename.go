package fsapi

// POST /api/batchrename — atomic multi-rename (DESIGN 9.3 / feature E).
//
// All items are validated before anything is touched. An item whose new name
// is free is renamed straight to it; only the items of a swap or cycle
// (a→b, b→a) and case-only renames pass through a unique temporary name in
// their folder, one per cycle. The steps are written to a journal in the
// data folder before the first rename, so a batch cut short by a quit, a
// crash or a lost volume is rolled back when Strom next starts. Any failure
// rolls back every step already done. A successful batch records one undo
// entry.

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

// brStep is one rename of a batch. Item is the index of the item it moves;
// Temp marks a step to a temporary hidden name.
type brStep struct {
	From string `json:"from"`
	To   string `json:"to"`
	Item int    `json:"item"`
	Temp bool   `json:"temp,omitempty"`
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
			steps = append(steps, brStep{From: cur[i], To: plans[i].dst, Item: i})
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
		steps = append(steps, brStep{From: plans[c].src, To: tmp, Item: c, Temp: true})
		cur[c] = tmp
		leave(c)
	}
}

// brExecute runs the steps in order. The journal (brJournal) is written
// before the first rename and marks every step done or undone, so that the
// next start can roll back a batch this process could not finish. A failure
// rolls back every step already done.
func (a *API) brExecute(steps []brStep) error {
	j, err := a.brJournalStart(steps)
	if err != nil {
		return &httpError{http.StatusInternalServerError, "Couldn't record the rename in Strom's data folder, so nothing was renamed: " + errMessage(err)}
	}
	var done []int
	for k, s := range steps {
		if _, err := os.Lstat(s.To); err == nil {
			return j.rollback(steps, done, errExists("An item named “%s” already exists", filepath.Base(s.To)))
		}
		if err := brRename(s.From, s.To); err != nil {
			if brHappened(s) { // a network volume can report an error for a rename it did
				done = append(done, k)
				j.mark(k, true)
			} else if errors.Is(err, fs.ErrExist) { // taken after the check above
				err = errExists("An item named “%s” already exists", filepath.Base(s.To))
			}
			return j.rollback(steps, done, err)
		}
		done = append(done, k)
		j.mark(k, true)
	}
	j.commit()
	return nil
}

// brHappened reports whether step s took place: its item is no longer at
// From and something is at To.
func brHappened(s brStep) bool {
	_, ferr := os.Lstat(s.From)
	_, terr := os.Lstat(s.To)
	return errors.Is(ferr, fs.ErrNotExist) && terr == nil
}

// brLeftError is a failed batch whose rollback could not give every item
// its old name back. left maps the item index to where the item is now.
type brLeftError struct {
	cause error
	msg   string
	left  map[int]string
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

// brUndo reverts the done steps (indices into steps, in the order they were
// done), newest first, never replacing anything. An item whose old name
// another program took meanwhile gets the next free name next to it
// instead (“a 2.txt”). It returns where every item that did not get its old
// name back is now. undone is called for each reverted step.
func brUndo(steps []brStep, done []int, undone func(k int)) map[int]string {
	src := map[int]string{} // the old name: From of the item's first step
	for _, s := range steps {
		if _, ok := src[s.Item]; !ok {
			src[s.Item] = s.From
		}
	}
	at := map[int]string{}
	for _, k := range done {
		at[steps[k].Item] = steps[k].To
	}
	for i := len(done) - 1; i >= 0; i-- {
		k := done[i]
		s := steps[k]
		if at[s.Item] != s.To {
			continue // an earlier failure left the item elsewhere
		}
		err := platform.RenameNoReplace(s.To, s.From)
		if err == nil {
			at[s.Item] = s.From
			undone(k)
			continue
		}
		ti, terr := os.Lstat(s.To)
		switch {
		case errors.Is(terr, fs.ErrNotExist):
			if _, ferr := os.Lstat(s.From); ferr == nil {
				at[s.Item] = s.From // already back (a rollback that was cut short)
				undone(k)
			}
			// else: gone, or its volume is: it stays where it was last
		case terr == nil && s.From == src[s.Item] && errors.Is(err, fs.ErrExist):
			alt := platform.UniquePath(filepath.Dir(s.From), filepath.Base(s.From), ti.IsDir())
			if platform.RenameNoReplace(s.To, alt) == nil {
				at[s.Item] = alt
				undone(k)
			}
		}
	}
	left := map[int]string{}
	for item, p := range at {
		if p != src[item] {
			left[item] = p
		}
	}
	return left
}
