package fsapi

// Folder sync (DESIGN §17.6), built on the Compare Folders rules.
//
//   POST /api/sync/plan {"left","right","mode":"mirror"|"update"|"two-way",
//                        "recursive":true,"hidden":false,"content":false,"deleteExtra":false}
//   → {"items":[{"rel","op","reason","size","left"?:Entry,"right"?:Entry}],
//      "summary":{"copy":n,"delete":n,"conflicts":n,"bytes":n},"truncated":bool}
//
//   POST /api/sync/run {"left","right","items":[{"rel","op"}]} → 202 {"id":"j3","job":Job}
//
// op: copy-right | copy-left | delete-right | delete-left | conflict | skip.
// Items the compare reports as "same" are left out of the plan.
//   mirror:  right becomes equal to left — only-left / newer / differing
//            items → copy-right (newer-right too: left wins); only-right →
//            delete-right with deleteExtra, else skip.
//   update:  only-left and newer-left → copy-right; everything else skip.
//   two-way: only-left / newer-left → copy-right, only-right / newer-right →
//            copy-left, same date but different (size, content, kind) →
//            conflict. There is no persistent state, so deletions are never
//            propagated in two-way mode.
// Dates within 2 s count as equal (compare rules). "size" is the bytes the
// op copies (folder trees summed) or deletes.
//
// run: a background job (kind "sync": progress, pause, cancel). Copies run
// first, then deletions. An existing target is moved to the Trash before
// the copy replaces it; deletions go to the Trash, never permanently.
// conflict / skip items are reported as skipped. One undo entry "Sync":
// removes what was copied (if unchanged) and puts replaced / deleted items
// back from the Trash. Validation (400): left and right must be different,
// existing, non-nested real folders (no archive paths); every rel must be a
// clean relative path without "..", and no existing parent component of a
// target may be a symlink (checked again while running).

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"strom/internal/platform"
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		post("/api/sync/plan", a.syncPlan)
		post("/api/sync/run", a.syncRun)
	})
}

const (
	syncCopyRight   = "copy-right"
	syncCopyLeft    = "copy-left"
	syncDeleteRight = "delete-right"
	syncDeleteLeft  = "delete-left"
	syncConflict    = "conflict"
	syncSkip        = "skip"
)

// SyncItem is one row of a sync plan.
type SyncItem struct {
	Rel    string `json:"rel"`
	Op     string `json:"op"`
	Reason string `json:"reason"`
	Size   int64  `json:"size"`
	Left   *Entry `json:"left,omitempty"`
	Right  *Entry `json:"right,omitempty"`
}

// SyncSummary totals a plan.
type SyncSummary struct {
	Copy      int   `json:"copy"`
	Delete    int   `json:"delete"`
	Conflicts int   `json:"conflicts"`
	Bytes     int64 `json:"bytes"`
}

type syncStep struct {
	Rel string `json:"rel"`
	Op  string `json:"op"`
}

// syncSpec is a validated run request.
type syncSpec struct {
	left, right string
	steps       []syncStep
	plan        *syncSnapshot // what the plan saw (nil: unknown)
}

// syncRoots validates the two folders.
func (a *API) syncRoots(l, r string) (string, string, error) {
	left, err := a.cleanPath(l)
	if err != nil {
		return "", "", err
	}
	right, err := a.cleanPath(r)
	if err != nil {
		return "", "", err
	}
	if toolsInArchive(left) || toolsInArchive(right) || isVirtualPath(left) || isVirtualPath(right) {
		return "", "", badRequest("Folders inside archives can't be synchronized")
	}
	for _, d := range []string{left, right} {
		if err := requireDir(d); err != nil {
			return "", "", err
		}
	}
	// by identity, not spelling: a case variant or a firmlink path of a
	// folder inside the other would make the plan copy a folder into itself
	if intoItself(left, right) || intoItself(right, left) {
		return "", "", badRequest("The two folders must be different and not inside each other")
	}
	return left, right, nil
}

// ---------------------------------------------------------------- plan

type syncPlanReq struct {
	Left        string `json:"left"`
	Right       string `json:"right"`
	Mode        string `json:"mode"`
	Recursive   *bool  `json:"recursive"`
	Hidden      bool   `json:"hidden"`
	Content     bool   `json:"content"`
	DeleteExtra bool   `json:"deleteExtra"`
}

func (a *API) syncPlan(w http.ResponseWriter, r *http.Request) {
	var req syncPlanReq
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	switch req.Mode {
	case "":
		req.Mode = "mirror"
	case "mirror", "update", "two-way":
	default:
		fail(w, badRequest("Invalid mode: %s (mirror, update, two-way)", req.Mode))
		return
	}
	left, right, err := a.syncRoots(req.Left, req.Right)
	if err != nil {
		fail(w, err)
		return
	}
	recursive := req.Recursive == nil || *req.Recursive
	cmp, truncated := compareDirs(r.Context(), left, right, recursive, req.Content, req.Hidden, cmpBudget)
	if r.Context().Err() != nil {
		return
	}
	items, summary := buildSyncPlan(r.Context(), cmp, req.Mode, req.DeleteExtra)
	a.syncPlans().remember(left, right, items)
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "summary": summary, "truncated": truncated})
}

// syncDecide maps one compare result to an op and a reason.
func syncDecide(it cmpItem, mode string, deleteExtra bool) (op, reason string) {
	kindDiff := it.Left != nil && it.Right != nil && it.Left.IsDir != it.Right.IsDir
	switch it.Status {
	case "same":
		return "", ""
	case "only-left":
		if mode == "two-way" || mode == "update" || mode == "mirror" {
			return syncCopyRight, "Only on the left"
		}
	case "only-right":
		switch mode {
		case "mirror":
			if deleteExtra {
				return syncDeleteRight, "Only on the right"
			}
			return syncSkip, "Only on the right"
		case "two-way":
			return syncCopyLeft, "Only on the right"
		default:
			return syncSkip, "Only on the right"
		}
	case "newer-left":
		return syncCopyRight, "Newer on the left"
	case "newer-right":
		switch mode {
		case "mirror":
			return syncCopyRight, "Newer on the right (left wins)"
		case "two-way":
			return syncCopyLeft, "Newer on the right"
		default:
			return syncSkip, "Newer on the right"
		}
	case "differ":
		reason = "Same date, different content"
		if kindDiff {
			reason = "A folder on one side, a file on the other"
		}
		switch mode {
		case "mirror":
			return syncCopyRight, reason
		case "two-way":
			return syncConflict, reason
		default:
			return syncSkip, reason
		}
	}
	return syncSkip, it.Status
}

func buildSyncPlan(ctx context.Context, cmp []cmpItem, mode string, deleteExtra bool) ([]SyncItem, SyncSummary) {
	items := []SyncItem{}
	var sum SyncSummary
	for _, it := range cmp {
		op, reason := syncDecide(it, mode, deleteExtra)
		if op == "" {
			continue
		}
		si := SyncItem{Rel: it.Rel, Op: op, Reason: reason, Left: it.Left, Right: it.Right}
		var e *Entry
		switch op {
		case syncCopyRight, syncDeleteLeft:
			e = it.Left
		case syncCopyLeft, syncDeleteRight:
			e = it.Right
		}
		if e != nil {
			si.Size = syncEntrySize(ctx, e)
		}
		switch op {
		case syncCopyRight, syncCopyLeft:
			sum.Copy++
			sum.Bytes += si.Size
		case syncDeleteRight, syncDeleteLeft:
			sum.Delete++
		case syncConflict:
			sum.Conflicts++
		}
		items = append(items, si)
	}
	return items, sum
}

// syncEntrySize is the file size, or the summed regular-file sizes of a
// folder tree (symlinks not followed).
func syncEntrySize(ctx context.Context, e *Entry) int64 {
	if !e.IsDir || e.IsSymlink {
		return e.Size
	}
	var total int64
	n := 0
	filepath.WalkDir(e.Path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if n++; n%512 == 0 && ctx.Err() != nil {
			return filepath.SkipAll
		}
		if d.Type().IsRegular() {
			if fi, err := d.Info(); err == nil {
				total += fi.Size()
			}
		}
		return nil
	})
	return total
}

// ---------------------------------------------------------------- run

// syncRel validates a plan-relative path.
func syncRel(rel string) (string, error) {
	if rel == "" || strings.ContainsRune(rel, 0) || strings.HasPrefix(rel, "/") {
		return "", badRequest("Invalid item path: %q", rel)
	}
	c := path.Clean(rel)
	if c != rel || c == "." || c == ".." || strings.HasPrefix(c, "../") {
		return "", badRequest("Invalid item path: %q", rel)
	}
	for _, comp := range strings.Split(c, "/") {
		if comp == ".." || comp == "." || comp == "" {
			return "", badRequest("Invalid item path: %q", rel)
		}
	}
	return c, nil
}

// syncSafeParents rejects targets whose existing parent components (below
// root) are symlinks or not folders, so nothing is written outside root.
func syncSafeParents(root, rel string) error {
	comps := strings.Split(rel, "/")
	cur := root
	for _, c := range comps[:len(comps)-1] {
		cur = filepath.Join(cur, c)
		fi, err := os.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return badRequest("“%s” is a symbolic link; it can't be synchronized into", rel)
		}
		if !fi.IsDir() {
			return badRequest("“%s”: a parent is not a folder", rel)
		}
	}
	return nil
}

func (a *API) syncRun(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Left  string     `json:"left"`
		Right string     `json:"right"`
		Items []syncStep `json:"items"`
	}
	if err := decodeBulk(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	left, right, err := a.syncRoots(req.Left, req.Right)
	if err != nil {
		fail(w, err)
		return
	}
	if len(req.Items) == 0 {
		fail(w, badRequest("No items"))
		return
	}
	if len(req.Items) > cmpMaxItems {
		fail(w, badRequest("Too many items"))
		return
	}
	spec := &syncSpec{left: left, right: right, plan: a.syncPlans().find(left, right)}
	seen := map[string]bool{}
	for _, it := range req.Items {
		switch it.Op {
		case syncCopyRight, syncCopyLeft, syncDeleteRight, syncDeleteLeft, syncConflict, syncSkip:
		default:
			fail(w, badRequest("Invalid op: %s", it.Op))
			return
		}
		rel, err := syncRel(it.Rel)
		if err != nil {
			fail(w, err)
			return
		}
		if seen[rel] {
			fail(w, badRequest("Duplicate item: %s", rel))
			return
		}
		seen[rel] = true
		if it.Op != syncConflict && it.Op != syncSkip {
			target := filepath.Join(right, rel)
			troot := right
			if it.Op == syncCopyLeft || it.Op == syncDeleteLeft {
				target, troot = filepath.Join(left, rel), left
			}
			if toolsInArchive(target) || isVirtualPath(target) {
				fail(w, badRequest("Items inside archives can't be synchronized: %s", rel))
				return
			}
			if err := syncSafeParents(troot, rel); err != nil {
				fail(w, err)
				return
			}
		}
		spec.steps = append(spec.steps, syncStep{Rel: rel, Op: it.Op})
	}
	// leave guard, per direction: what is copied into a synced side or a
	// share from a side that is not in the same provider
	var toRight, toLeft []string
	for _, st := range spec.steps {
		switch st.Op {
		case syncCopyRight:
			toRight = append(toRight, filepath.Join(left, filepath.FromSlash(st.Rel)))
		case syncCopyLeft:
			toLeft = append(toLeft, filepath.Join(right, filepath.FromSlash(st.Rel)))
		}
	}
	if err := a.leaveGuard(r, toRight, right, leaveFiles); err != nil {
		fail(w, err)
		return
	}
	if err := a.leaveGuard(r, toLeft, left, leaveFiles); err != nil {
		fail(w, err)
		return
	}
	ctx, cancel := a.jobContext()
	label := "Synchronizing “" + filepath.Base(left) + "” and “" + filepath.Base(right) + "”"
	j := &job{a: a, req: jobReq{Kind: "sync", Dest: right, Conflict: policyReplace}, ctx: ctx, cancel: cancel,
		doneCh: make(chan struct{}), decide: make(chan jobDecision, 1), kind: "sync", label: label,
		state: jobQueued, policy: policyReplace, results: []JobResult{}, sync: spec}
	a.jobs().add(j)
	writeJSON(w, http.StatusAccepted, map[string]any{"id": j.id, "job": j.view()})
}

// runSync executes a sync job: copies first, then deletions.
func (j *job) runSync() error {
	sp := j.sync
	u := &jobUndo{}
	defer func() {
		j.a.NotifyChanged(u.changed...)
		j.a.recordJobUndo("Sync", u)
	}()
	var copies, deletes []syncStep
	for _, s := range sp.steps {
		switch s.Op {
		case syncCopyRight, syncCopyLeft:
			copies = append(copies, s)
		case syncDeleteRight, syncDeleteLeft:
			deletes = append(deletes, s)
		}
	}
	paths := func(s syncStep) (src, dst, droot string) {
		switch s.Op {
		case syncCopyRight, syncDeleteRight:
			return filepath.Join(sp.left, s.Rel), filepath.Join(sp.right, s.Rel), sp.right
		default:
			return filepath.Join(sp.right, s.Rel), filepath.Join(sp.left, s.Rel), sp.left
		}
	}
	// totals
	counts := make([]JobCounts, len(copies))
	var total JobCounts
	for i, s := range copies {
		src, _, _ := paths(s)
		counts[i] = j.treeCounts(src)
		total = addCounts(total, counts[i])
		if j.ctx.Err() != nil {
			return errJobCancelled
		}
	}
	total.Items += int64(len(deletes))
	j.setTotal(total)

	var cum JobCounts
	listed := map[string]map[string]bool{} // folder listings, for syncOnDisk
	for i, s := range copies {
		if err := j.wait(); err != nil {
			return err
		}
		src, dst, droot := paths(s)
		res := JobResult{Source: src, Target: dst}
		if why := syncStale(sp.plan, sp.left, sp.right, s); why != "" {
			res.Target, res.Skipped = "", true
			res.Warning = "Not copied: “" + s.Rel + "” " + why + ". Compare the folders again."
			j.addResult(res)
			cum = addCounts(cum, counts[i])
			j.syncDone(cum)
			continue
		}
		target, warn, placed, err := j.syncCopy(src, dst, droot, s.Rel, u, listed)
		res.Target, res.Warning = target, warn
		if err != nil {
			res.Error = errMessage(err)
		}
		if !placed {
			// an item at the target now is the old one (a failed replace) or
			// another app's (it took the free name while the copy was
			// staged): never listed as this copy's result
			res.Target = ""
		}
		j.addResult(res)
		if isCancel(err) {
			return errJobCancelled
		}
		cum = addCounts(cum, counts[i])
		j.syncDone(cum)
	}
	written := syncWritten(copies, paths)
	for _, s := range deletes {
		if err := j.wait(); err != nil {
			return err
		}
		_, dst, droot := paths(s)
		res := JobResult{Source: dst}
		j.setCurrent(dst)
		why := syncStale(sp.plan, sp.left, sp.right, s)
		if fi, err := os.Lstat(dst); why == "" && err == nil {
			if k, ok := fileKeyOf(fi); ok && written[k] {
				why = "is the same item as one this sync copies to"
			}
		}
		if why != "" {
			res.Skipped = true
			res.Warning = "Not deleted: “" + s.Rel + "” " + why + ". Compare the folders again."
			j.addResult(res)
			cum.Items++
			j.syncDone(cum)
			continue
		}
		err := syncSafeParents(droot, s.Rel)
		if err == nil {
			_, err = os.Lstat(dst)
		}
		if err == nil {
			var tr platform.TrashResult
			tr, res.Warning, err = j.a.trashItem(dst)
			if err == nil {
				res.Target = tr.Target
				u.replaced = append(u.replaced, replacedOf(dst, tr))
				u.changed = append(u.changed, filepath.Dir(dst))
			}
		}
		if err != nil {
			res.Error = errMessage(err)
		}
		j.addResult(res)
		cum.Items++
		j.syncDone(cum)
	}
	return nil
}

// syncWritten returns the items the copy steps of a run write to (whether
// they ran or were skipped), with every folder above them up to the root,
// by identity. A delete step never removes one of them: on a volume that
// ignores case or Unicode normalisation, "report.pdf" is the "Report.pdf" a
// copy step writes, and deleting it would remove the copy (or, when the
// copy was skipped, the only copy on that side).
func syncWritten(copies []syncStep, paths func(syncStep) (string, string, string)) map[fileKey]bool {
	out := map[fileKey]bool{}
	for _, s := range copies {
		_, dst, droot := paths(s)
		for d := dst; d != droot && isWithin(d, droot); d = filepath.Dir(d) {
			if fi, err := os.Lstat(d); err == nil {
				if k, ok := fileKeyOf(fi); ok {
					out[k] = true
				}
			}
		}
	}
	return out
}

// syncOnDisk returns dst spelled as its folder lists it. On a volume that
// ignores case or Unicode normalisation, the plan's name (the left side's
// "Report.pdf") can be an item the folder lists as "report.pdf". Replacing
// it under that spelling keeps the destination's name (sync never renames)
// and lets undo put the old item back under the name it had. listed caches
// the folder listings of one run; a folder is read only when an item in it
// is replaced.
func syncOnDisk(dst string, listed map[string]map[string]bool) string {
	dir, base := filepath.Dir(dst), filepath.Base(dst)
	read := func() map[string]bool {
		names := map[string]bool{}
		if f, err := os.Open(dir); err == nil {
			ns, _ := f.Readdirnames(-1)
			f.Close()
			for _, n := range ns {
				names[n] = true
			}
		}
		listed[dir] = names
		return names
	}
	names, ok := listed[dir]
	if !ok {
		names = read()
	}
	if names[base] {
		return dst
	}
	if ok { // the cached listing may predate the item: read it again
		if names = read(); names[base] {
			return dst
		}
	}
	fi, err := os.Lstat(dst)
	if err != nil {
		return dst
	}
	want, ok := fileKeyOf(fi)
	if !ok {
		return dst
	}
	var hits []string
	for n := range names {
		if fi, err := os.Lstat(filepath.Join(dir, n)); err == nil {
			if k, ok := fileKeyOf(fi); ok && k == want {
				hits = append(hits, n)
			}
		}
	}
	if len(hits) == 0 {
		return dst
	}
	// a hard link under an unrelated name is the same item too; prefer the
	// spelling that differs only in case (accents written another way do not
	// fold, hence the fallback)
	sort.Strings(hits)
	for _, n := range hits {
		if strings.EqualFold(n, base) {
			return filepath.Join(dir, n)
		}
	}
	return filepath.Join(dir, hits[0])
}

// syncCopy copies src to dst (replacing dst via the Trash) and returns the
// path it wrote: dst, or the existing item's own spelling of it (see
// syncOnDisk). Missing parent folders are created; the topmost one counts
// as created for undo. placed says whether that path now holds this copy
// (complete, or after a cancel the completed items of a folder).
func (j *job) syncCopy(src, dst, droot, rel string, u *jobUndo, listed map[string]map[string]bool) (target, warn string, placed bool, err error) {
	j.setCurrent(src)
	if err := syncSafeParents(droot, rel); err != nil {
		return dst, "", false, err
	}
	if _, err := os.Lstat(src); err != nil {
		return dst, "", false, err
	}
	parent := filepath.Dir(dst)
	var warns []string
	if !isDirPath(parent) {
		top := parent
		for d := parent; d != droot && isWithin(d, droot) && !pathExists(d); d = filepath.Dir(d) {
			top = d
		}
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return dst, "", false, err
		}
		syncAddCreated(u, top)
		u.changed = append(u.changed, filepath.Dir(top))
	}
	_, derr := os.Lstat(dst)
	if derr != nil && !errors.Is(derr, fs.ErrNotExist) {
		return dst, "", false, derr
	}
	var rep platform.CopyReport
	if derr == nil {
		dst = syncOnDisk(dst, listed)
		// A-02: the old item stays until the new content is complete
		var rr replaceResult
		rr, err = j.a.replaceInto(src, dst, false, j.ctl())
		rep = rr.rep
		if err == nil {
			if rr.warn != "" {
				warns = append(warns, rr.warn)
			}
			u.replaced = append(u.replaced, replacedOf(dst, rr.trash))
		}
	} else {
		rep, err = platform.CopyTreeCtl(src, dst, j.ctl())
	}
	if w := reportText(rep, nil); w != "" {
		warns = append(warns, w)
	}
	u.changed = append(u.changed, parent)
	if err != nil {
		if derr != nil && rep.Placed { // cancelled: dst holds the completed items
			syncAddCreated(u, dst)
			return dst, joinWarnings(warns), true, err
		}
		return dst, joinWarnings(warns), false, err
	}
	// keep the source's modification time so the next plan sees "same"
	if fi, err := os.Lstat(src); err == nil && fi.Mode()&os.ModeSymlink == 0 {
		os.Chtimes(dst, time.Now(), fi.ModTime())
	}
	syncAddCreated(u, dst)
	return dst, joinWarnings(warns), true, nil
}

// syncAddCreated records p unless it lies inside an already created item.
func syncAddCreated(u *jobUndo, p string) {
	for _, c := range u.created {
		if isWithin(p, c) {
			return
		}
	}
	u.created = append(u.created, p)
}
