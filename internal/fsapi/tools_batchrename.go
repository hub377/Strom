package fsapi

// POST /api/batchrename — atomic multi-rename (DESIGN 9.3 / feature E).
//
// All items are validated before anything is touched. The renames are then
// performed in two phases through unique temporary names in each item's
// directory, so swaps and cycles (a→b, b→a) work. Any failure rolls back
// every step already done. A successful batch records one undo entry.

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
	tmp      string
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
		plans[i] = &brPlan{src: p, dst: dst, info: info, noop: dst == p}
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
			continue // case-only rename of the item itself
		}
		participant := false
		for _, other := range plans {
			if other != pl && !other.noop && os.SameFile(ti, other.info) {
				participant = true
				break
			}
		}
		if !participant {
			setErr(i, errExists("An item named “%s” already exists", filepath.Base(pl.dst)))
		}
	}
	if firstErr != nil {
		return results, firstErr
	}

	// 4) execute
	if err := brExecute(plans); err != nil {
		for i := range results {
			results[i].Error = "Rolled back: " + errMessage(err)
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
		p := filepath.Join(dir, ".strom-rename-"+hex.EncodeToString(b))
		if _, err := os.Lstat(p); errors.Is(err, os.ErrNotExist) {
			return p, nil
		}
	}
	return "", errors.New("Couldn't create a temporary name")
}

// brExecute runs the two-phase rename with rollback.
func brExecute(plans []*brPlan) error {
	type step struct{ from, to string }
	var done []step
	// rollback puts the names back without replacing anything: an old name
	// that another program took meanwhile stays theirs, the item gets the
	// next free name instead (or keeps its current one), and the error says
	// so.
	rollback := func(err error) error {
		var stuck []string
		for i := len(done) - 1; i >= 0; i-- {
			s := done[i]
			if platform.RenameNoReplace(s.to, s.from) == nil {
				continue
			}
			now := s.to
			if fi, err := os.Lstat(s.to); err == nil {
				alt := platform.UniquePath(filepath.Dir(s.from), filepath.Base(s.from), fi.IsDir())
				if platform.RenameNoReplace(s.to, alt) == nil {
					now = alt
				}
			}
			stuck = append(stuck, "“"+filepath.Base(s.from)+"” is now named “"+filepath.Base(now)+"”")
		}
		if len(stuck) > 0 {
			return &httpError{statusOf(err), errMessage(err) + ". Not all old names could be restored: " + strings.Join(stuck, ", ")}
		}
		return err
	}
	// phase 1: sources → temp names
	for _, pl := range plans {
		if pl.noop {
			continue
		}
		tmp, err := brTempName(filepath.Dir(pl.src))
		if err == nil {
			err = brRename(pl.src, tmp)
		}
		if err != nil {
			return rollback(err)
		}
		pl.tmp = tmp
		done = append(done, step{pl.src, tmp})
	}
	// phase 2: temp names → targets
	for _, pl := range plans {
		if pl.noop {
			continue
		}
		taken := errExists("An item named “%s” already exists", filepath.Base(pl.dst))
		if _, err := os.Lstat(pl.dst); err == nil {
			return rollback(taken)
		}
		if err := brRename(pl.tmp, pl.dst); err != nil {
			if errors.Is(err, fs.ErrExist) { // taken after the check above
				err = taken
			}
			return rollback(err)
		}
		done = append(done, step{pl.tmp, pl.dst})
	}
	return nil
}
