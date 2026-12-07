package fsapi

// Journal of a running batch rename (POST /api/batchrename, /api/rename/mask
// with apply, their undo). Without it, a batch cut short between its steps
// (Strom quits or is killed while a slow network or USB volume renames
// thousands of items, a crash, a volume that goes away) left items under
// temporary hidden names, and nothing recorded their old names.
//
// <config>/rename-journal/<time>-<random>.journal, one per batch:
//
//	{"version":1,"steps":[{"from","to","item","ino","temp"?},…]}
//	        written with store.WriteAtomic before the first rename
//	>3      step 3 is about to run
//	+3      step 3 is done
//	<3      the undo of step 3 is about to run
//	-3      step 3 is not done (it failed, or was undone)
//	=3      the item of step 3 is no longer part of the batch: the undo gave
//	        it another free name, or its folder changed after Strom stopped
//	ok      the batch finished
//
// The last mark of a step is its state; a step without one is not done.
// After ">" or "<" the step is open: Strom stopped while its rename ran, and
// the rename may or may not have taken place. The marks are appended without
// fsync: a quit, crash or kill of Strom keeps all of them, only a power cut
// can lose the last ones. The file is removed when the batch finished or was
// rolled back completely; a rollback that could not reach every item (its
// volume went away) leaves it for the next start.
//
// At start (fsapi.New, while Strom holds the data folder, AD-2), the
// journals left behind are rolled back, the newest first, folder by folder
// (the items of a batch that wait for each other are in one folder):
//
//   - A folder that can't be reached (a volume that is not connected) waits:
//     its items stay in the journal for the next start.
//   - Every item is looked for where the marks say it is (for an open step:
//     before or after it). It counts as found only if it is the same item,
//     by its file ID (ino); under one of the batch's temporary names, whose
//     random names no one else uses, the name is enough.
//   - If an item is at another of the batch's names for it than the marks
//     say, the folder changed after Strom stopped (the user finished or
//     redid the rename by hand, or a power cut lost marks): its visible
//     names are left as they are, and only items under temporary names get
//     their old names back.
//   - Otherwise the done steps of the items found are undone, newest first,
//     never replacing anything; an item whose old name was taken gets the
//     next free name next to it. Items not found (renamed, moved or deleted
//     since) are left alone. The undo marks its steps like the rollback of
//     a running batch, so a start that is itself cut short is finished by
//     the next one, and a journal that comes back changes nothing.

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"strom/internal/platform"
	"strom/internal/store"
)

const (
	brJournalDir     = "rename-journal"
	brJournalExt     = ".journal"
	brJournalVersion = 1
	brTempPrefix     = ".strom-rename-"
	// brNameMax is how many items a message names; the per-item results
	// name all of them.
	brNameMax = 5
)

// Step states: a step's last mark in the journal.
const (
	brNotDone byte = '-'
	brDoing   byte = '>'
	brDone    byte = '+'
	brUndoing byte = '<'
	brOut     byte = '='
)

// brUndoRename reverts one step (swappable to cut a rollback short).
var brUndoRename = platform.RenameNoReplace

// brOpenMarks opens a journal for appending marks (swappable to make the
// marks fail).
var brOpenMarks = func(p string) (*os.File, error) { return os.OpenFile(p, os.O_WRONLY|os.O_APPEND, 0) }

type brJournalHead struct {
	Version int      `json:"version"`
	Steps   []brStep `json:"steps"`
}

// brJournal is the journal of one batch: its steps and their states.
type brJournal struct {
	path  string
	f     *os.File // marks are appended here; nil once closed
	steps []brStep
	state []byte
	stop  func() bool // the undo stops early when it returns true (Strom quits)
}

// brJournalStart writes the journal of steps; the batch must not start
// without it.
func (a *API) brJournalStart(steps []brStep) (*brJournal, error) {
	var rnd [8]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return nil, err
	}
	// the name sorts by time: the next start rolls back the newest first
	name := fmt.Sprintf("%016x-%s%s", time.Now().UnixNano(), hex.EncodeToString(rnd[:]), brJournalExt)
	p := filepath.Join(a.opts.ConfigDir, brJournalDir, name)
	if err := brWriteJournal(p, steps, nil); err != nil {
		return nil, err
	}
	f, err := brOpenMarks(p)
	if err != nil {
		os.Remove(p)
		return nil, err
	}
	return &brJournal{path: p, f: f, steps: steps, state: brNewState(len(steps))}, nil
}

func brNewState(n int) []byte {
	st := make([]byte, n)
	for i := range st {
		st[i] = brNotDone
	}
	return st
}

// brWriteJournal writes a journal: the steps, then a mark for every step
// whose state (nil: none) is not brNotDone.
func brWriteJournal(p string, steps []brStep, state []byte) error {
	head, err := json.Marshal(brJournalHead{Version: brJournalVersion, Steps: steps})
	if err != nil {
		return err
	}
	b := append(head, '\n')
	for k, st := range state {
		if st != brNotDone {
			b = append(strconv.AppendInt(append(b, st), int64(k), 10), '\n')
		}
	}
	return store.WriteAtomic(p, b, store.DefaultPerm)
}

// set records the new state of step k.
func (j *brJournal) set(k int, st byte) error {
	j.state[k] = st
	if j.f == nil {
		return nil
	}
	_, err := j.f.Write(append(strconv.AppendInt([]byte{st}, int64(k), 10), '\n'))
	return err
}

func (j *brJournal) close() {
	if j.f != nil {
		j.f.Close()
		j.f = nil
	}
}

// commit ends a batch that finished. The "ok" mark keeps the next start
// from rolling it back should the file outlive this call.
func (j *brJournal) commit() {
	if j.f != nil {
		j.f.Write([]byte("ok\n"))
	}
	j.close()
	brRemoveJournal(j.path)
}

// pending reports whether a later start has steps to finish: done, or open.
func (j *brJournal) pending() bool {
	for _, st := range j.state {
		if st == brDone || st == brDoing || st == brUndoing {
			return true
		}
	}
	return false
}

// rollback undoes the done steps after cause stopped the batch. The items
// that did not get their old name back are named in the error; the journal
// stays for the next start while any of them is still at a name of the
// batch or could not be found.
func (j *brJournal) rollback(cause error) error {
	left, _ := j.undo(nil, false)
	lost := map[int]bool{}
	for k, st := range j.state {
		if st == brDoing {
			lost[j.steps[k].Item] = true
		}
	}
	retry := j.pending()
	j.close()
	if !retry {
		brRemoveJournal(j.path)
	}
	if len(left) == 0 && len(lost) == 0 {
		return cause
	}
	return &brLeftError{cause: cause, msg: brLeftMessage(cause, j.steps, left, lost, retry), left: left, lost: lost}
}

// brLeftMessage names the first brNameMax items not back at their old
// names, and how many more there are.
func brLeftMessage(cause error, steps []brStep, left map[int]string, lost map[int]bool, retry bool) string {
	src := brSources(steps)
	var items []int
	for i := range left {
		items = append(items, i)
	}
	for i := range lost {
		if _, ok := left[i]; !ok {
			items = append(items, i)
		}
	}
	sort.Ints(items)
	var names []string
	for _, i := range items[:min(len(items), brNameMax)] {
		if p, ok := left[i]; ok {
			names = append(names, "“"+filepath.Base(src[i])+"” is now named “"+filepath.Base(p)+"”")
		} else {
			names = append(names, "“"+filepath.Base(src[i])+"” can't be reached")
		}
	}
	if more := len(items) - brNameMax; more > 0 {
		names = append(names, fmt.Sprintf("and %d more", more))
	}
	msg := errMessage(cause) + ". Not all old names could be restored: " + strings.Join(names, ", ")
	if retry {
		msg += ". Strom tries again when it next starts"
	}
	return msg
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

// undo reverts the done steps of the items in sel (nil: every item), newest
// first, never replacing anything. An item whose old name another program
// took meanwhile gets the next free name next to it instead (“a 2.txt”);
// one whose old name an item of the batch still holds (its undo failed)
// waits for a later start. With verify (the rollback at start) a step is
// undone only while its item is at the step's new name (brFound). Items
// with an open step, or no longer part of the batch, are left out. It
// returns where each item it dealt with that is not back at its old name is
// now, and the number of steps undone.
func (j *brJournal) undo(sel map[int]bool, verify bool) (left map[int]string, undone int) {
	src := map[int]string{}
	at := map[int]string{}
	skip := map[int]bool{}
	for k, s := range j.steps {
		if _, ok := src[s.Item]; !ok {
			src[s.Item], at[s.Item] = s.From, s.From
		}
		switch j.state[k] {
		case brDone:
			at[s.Item] = s.To
		case brDoing, brUndoing, brOut:
			skip[s.Item] = true
		}
		if sel != nil && !sel[s.Item] {
			skip[s.Item] = true
		}
	}
	whoAt := map[string]int{} // where the items of the batch are
	for item, p := range at {
		whoAt[brKey(p)] = item
	}
	move := func(item int, to string) {
		if whoAt[brKey(at[item])] == item {
			delete(whoAt, brKey(at[item]))
		}
		at[item] = to
		whoAt[brKey(to)] = item
	}
	gone := map[int]bool{} // not where the journal says any more
	for k := len(j.steps) - 1; k >= 0; k-- {
		s := j.steps[k]
		if j.state[k] != brDone || skip[s.Item] || gone[s.Item] || at[s.Item] != s.To {
			continue // not done, not ours to undo, or an earlier failure left the item elsewhere
		}
		if j.stop != nil && j.stop() {
			break // Strom quits: the next start goes on from the marks
		}
		if verify {
			if found, _ := brFound(s, s.To, s.Temp); !found {
				gone[s.Item] = true
				continue
			}
		}
		j.set(k, brUndoing)
		err := brUndoRename(s.To, s.From)
		if err == nil {
			move(s.Item, s.From)
			j.set(k, brNotDone)
			undone++
			continue
		}
		ti, terr := os.Lstat(s.To)
		holder, held := whoAt[brKey(s.From)]
		switch {
		case brNotThere(terr):
			if fi, ferr := os.Lstat(s.From); ferr == nil && (!verify || brIsTemp(s.From) || brSame(fi, s)) {
				move(s.Item, s.From) // it got there all the same
				j.set(k, brNotDone)
				undone++
			}
			// else gone, or its volume is: the step stays open, and a
			// later start looks for the item
		case terr == nil && s.From == src[s.Item] && errors.Is(err, fs.ErrExist) && !(held && holder != s.Item):
			alt := platform.UniquePath(filepath.Dir(s.From), filepath.Base(s.From), ti.IsDir())
			if brUndoRename(s.To, alt) == nil {
				move(s.Item, alt)
				j.set(k, brOut)
				undone++
			} else {
				j.set(k, brDone)
			}
		case terr == nil:
			j.set(k, brDone) // still at its new name: a later start tries again
		}
		// else Strom can't tell (the volume went away): the step stays open
	}
	left = map[int]string{}
	for item, p := range at {
		if p != src[item] && !skip[item] {
			left[item] = p
		}
	}
	return left, undone
}

// out reports whether the item whose steps are ks is no longer part of the
// batch.
func (j *brJournal) out(ks []int) bool {
	for _, k := range ks {
		if j.state[k] == brOut {
			return true
		}
	}
	return false
}

// brIsTemp reports whether p is one of the batch's temporary names.
func brIsTemp(p string) bool { return strings.HasPrefix(filepath.Base(p), brTempPrefix) }

func brNotThere(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

// brSame reports whether fi is the item of step s, by its file ID.
func brSame(fi os.FileInfo, s brStep) bool {
	ino := brIno(fi)
	return ino != 0 && ino == s.Ino
}

// brFound reports whether the item of step s is at p: under one of the
// batch's temporary names (temp) whatever is there, at a visible name only
// the same item. err is set when p can't be checked (its volume went away).
func brFound(s brStep, p string, temp bool) (bool, error) {
	fi, err := os.Lstat(p)
	if brNotThere(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return temp || brSame(fi, s), nil
}

func brRemoveJournal(p string) {
	if os.Remove(p) != nil {
		return
	}
	// make the removal durable: a journal that comes back after a power cut
	// must not roll back a batch that finished (and changes nothing, see
	// checkFolder, when it does)
	if d, err := os.Open(filepath.Dir(p)); err == nil {
		d.Sync()
		d.Close()
	}
}

// brParseJournal reads a journal: its steps, their states and whether the
// batch finished. A mark cut off by a crash is ignored.
func brParseJournal(b []byte) (steps []brStep, state []byte, finished bool, err error) {
	headLine, rest, _ := bytes.Cut(b, []byte("\n"))
	var head brJournalHead
	if err := json.Unmarshal(headLine, &head); err != nil {
		return nil, nil, false, err
	}
	if head.Version != brJournalVersion {
		return nil, nil, false, fmt.Errorf("unknown journal version %d", head.Version)
	}
	if !brValidSteps(head.Steps) {
		return nil, nil, false, errors.New("invalid steps")
	}
	state = brNewState(len(head.Steps))
	lines := strings.Split(string(rest), "\n")
	for _, line := range lines[:len(lines)-1] { // the last one has no end: cut off, or empty
		if line == "ok" {
			finished = true
			continue
		}
		if len(line) < 2 || !strings.ContainsRune("-><+=", rune(line[0])) {
			continue
		}
		k, err := strconv.Atoi(line[1:])
		if err != nil || k < 0 || k >= len(head.Steps) {
			continue
		}
		state[k] = line[0]
	}
	return head.Steps, state, finished, nil
}

// brValidSteps: a batch step renames within one folder, its temporary names
// are Strom's own, and the steps of an item follow on from each other.
// Anything else in a journal is not acted on.
func brValidSteps(steps []brStep) bool {
	last := map[int]brStep{}
	for _, s := range steps {
		if !filepath.IsAbs(s.From) || !filepath.IsAbs(s.To) || filepath.Clean(s.From) != s.From || filepath.Clean(s.To) != s.To ||
			filepath.Dir(s.From) != filepath.Dir(s.To) || s.From == s.To || s.Item < 0 {
			return false
		}
		if s.Temp && !brIsTemp(s.To) {
			return false
		}
		if prev, ok := last[s.Item]; ok && (prev.To != s.From || prev.Ino != s.Ino) {
			return false
		}
		last[s.Item] = s
	}
	return true
}

// recoverBatchRenames rolls back the batch renames an earlier run of Strom
// could not finish. The journals are listed, and the batch lock taken, now,
// before any request can start a new batch; the renames run in the
// background.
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
			os.Remove(filepath.Join(dir, name)) // a journal write cut short (store.WriteAtomic's temp file)
		}
	}
	if len(paths) == 0 {
		return
	}
	sort.Sort(sort.Reverse(sort.StringSlice(paths))) // newest first
	release, err := a.brLock()
	if err != nil {
		return
	}
	a.goSafe("batchrename.recover", func() {
		defer release()
		for _, p := range paths {
			if a.closing.Load() {
				return
			}
			a.brRecover(p)
		}
	})
}

// Verdicts of checkFolder.
const (
	brFolderOK      = iota
	brFolderAway    // can't be reached now
	brFolderChanged // changed after Strom stopped
)

// brRecover rolls back the batch of one journal left behind (see the top of
// this file) and keeps in the journal what must wait for a later start.
func (a *API) brRecover(p string) {
	name := filepath.Base(p)
	j, finished, err := brOpenJournal(p)
	if err != nil {
		appLog("batch rename: %s not used: %v", name, err)
		return
	}
	defer j.close()
	if finished {
		brRemoveJournal(p)
		return
	}
	j.stop = a.closing.Load

	chains := map[int][]int{} // item → its steps, in order
	for k, s := range j.steps {
		chains[s.Item] = append(chains[s.Item], k)
	}
	byDir := map[string][]int{}
	for item, ks := range chains {
		d := filepath.Dir(j.steps[ks[0]].From)
		byDir[d] = append(byDir[d], item)
	}
	dirs := make([]string, 0, len(byDir))
	for d := range byDir {
		dirs = append(dirs, d)
		sort.Ints(byDir[d])
	}
	sort.Strings(dirs)

	sel := map[int]bool{}  // items to roll back
	keep := map[int]bool{} // items a later start must deal with
	var touched []string
	missing, away, changed := 0, 0, 0
	for _, d := range dirs {
		items := byDir[d]
		found, miss, verdict := j.checkFolder(d, items, chains)
		switch verdict {
		case brFolderAway:
			away++
			for _, it := range items {
				keep[it] = true
			}
		case brFolderChanged:
			changed++
			touched = append(touched, d)
			// first the items that stay where they are, then the hidden
			// ones: a start cut short in between finds the folder changed
			// again
			var hidden []int
			for _, it := range items {
				if j.hidden(chains[it]) {
					hidden = append(hidden, it)
				} else if !j.out(chains[it]) {
					j.set(chains[it][0], brOut)
				}
			}
			for _, it := range hidden {
				if j.unhide(chains[it]) {
					j.set(chains[it][0], brOut)
				} else {
					keep[it] = true
				}
			}
		default:
			missing += miss
			for _, it := range found {
				sel[it] = true
			}
			if len(found) > 0 {
				touched = append(touched, d)
			}
		}
	}
	undone := 0
	if len(sel) > 0 {
		_, undone = j.undo(sel, true)
	}
	for it := range sel {
		for _, k := range chains[it] {
			if st := j.state[k]; st == brDone || st == brDoing || st == brUndoing {
				keep[it] = true
			}
		}
	}
	a.NotifyChanged(touched...)

	j.close()
	if len(keep) == 0 {
		brRemoveJournal(p)
	} else {
		var steps []brStep
		var state []byte
		for k, s := range j.steps {
			if keep[s.Item] {
				steps = append(steps, s)
				state = append(state, j.state[k])
			}
		}
		if err := brWriteJournal(p, steps, state); err != nil {
			appLog("batch rename: can't update %s: %v", name, err)
		}
	}
	if undone > 0 {
		appLog("batch rename: rolled back a rename that was cut short: %d step(s) undone", undone)
	}
	if missing > 0 {
		appLog("batch rename: %d item(s) of a rename that was cut short were renamed, moved or deleted since; left as they are", missing)
	}
	if changed > 0 {
		appLog("batch rename: %d folder(s) of a rename that was cut short changed since; their names are left as they are", changed)
	}
	if away > 0 {
		appLog("batch rename: %d folder(s) of a rename that was cut short can't be reached; Strom tries again at the next start", away)
	}
}

// brOpenJournal reads the journal at p and opens it for more marks.
func brOpenJournal(p string) (j *brJournal, finished bool, err error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, false, err
	}
	steps, state, finished, err := brParseJournal(b)
	if err != nil {
		return nil, false, err
	}
	j = &brJournal{path: p, steps: steps, state: state}
	if !finished {
		if j.f, err = brOpenMarks(p); err != nil {
			return nil, false, err
		}
	}
	return j, finished, nil
}

// checkFolder looks for the items of folder d where the journal says they
// are, and settles their open steps by where it finds them. It returns the
// items found, the number of items not found at any of the batch's names
// for them, and its verdict.
func (j *brJournal) checkFolder(d string, items []int, chains map[int][]int) (found []int, missing int, verdict int) {
	if fi, err := os.Stat(d); err != nil || !fi.IsDir() {
		return nil, 0, brFolderAway
	}
	for _, it := range items {
		ks := chains[it]
		if j.out(ks) {
			continue
		}
		// the item's way: position 0 is its old name, position c the new
		// name of its c-th step. The done steps come first, then maybe one
		// open step, then steps not done.
		pos := 0
		for pos < len(ks) && j.state[ks[pos]] == brDone {
			pos++
		}
		cands := []int{pos}
		rest := pos
		if pos < len(ks) && (j.state[ks[pos]] == brDoing || j.state[ks[pos]] == brUndoing) {
			cands = append(cands, pos+1)
			rest++
		}
		for _, k := range ks[rest:] {
			if j.state[k] != brNotDone {
				return nil, 0, brFolderChanged // marks out of order: lost to a power cut
			}
		}
		hit := -1
		for _, c := range cands {
			ok, err := j.foundAt(ks, c)
			if err != nil {
				return nil, 0, brFolderAway
			}
			if ok {
				hit = c
				break
			}
		}
		if hit < 0 {
			// at another of the batch's names for it?
			for c := 0; c <= len(ks); c++ {
				if c == cands[0] || (len(cands) > 1 && c == cands[1]) {
					continue
				}
				ok, err := j.foundAt(ks, c)
				if err != nil {
					return nil, 0, brFolderAway
				}
				if ok {
					return nil, 0, brFolderChanged
				}
			}
			missing++
			continue
		}
		if len(cands) > 1 { // settle the open step
			if hit == pos+1 {
				j.set(ks[pos], brDone)
			} else {
				j.set(ks[pos], brNotDone)
			}
		}
		found = append(found, it)
	}
	return found, missing, brFolderOK
}

// foundAt reports whether the item whose steps are ks is at position c of
// its way (see checkFolder).
func (j *brJournal) foundAt(ks []int, c int) (bool, error) {
	if c == 0 {
		s := j.steps[ks[0]]
		return brFound(s, s.From, false)
	}
	s := j.steps[ks[c-1]]
	return brFound(s, s.To, s.Temp)
}

// hidden reports whether the item whose steps are ks may be under one of
// the batch's temporary names.
func (j *brJournal) hidden(ks []int) bool {
	for _, k := range ks {
		if s := j.steps[k]; s.Temp {
			if _, err := os.Lstat(s.To); !brNotThere(err) {
				return true
			}
		}
	}
	return false
}

// unhide gives the item whose steps are ks, if it is under one of the
// batch's temporary names, its old name back, or the next free name next to
// it. It returns false when the item may still be hidden.
func (j *brJournal) unhide(ks []int) bool {
	src := j.steps[ks[0]].From
	for _, k := range ks {
		s := j.steps[k]
		if !s.Temp {
			continue
		}
		ti, err := os.Lstat(s.To)
		if brNotThere(err) {
			continue
		}
		if err != nil {
			return false
		}
		err = brUndoRename(s.To, src)
		if errors.Is(err, fs.ErrExist) {
			err = brUndoRename(s.To, platform.UniquePath(filepath.Dir(src), filepath.Base(src), ti.IsDir()))
		}
		if err != nil {
			return false
		}
	}
	return true
}
