package fsapi

// Job kinds: validation (synchronous, 400 before the job is created) and
// the background work for copy / move / trash / extract / compress.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"strom/internal/platform"
)

// ---------------------------------------------------------------- validation

func (a *API) newJob(req jobReq) (*job, error) {
	switch req.Conflict {
	case "":
		req.Conflict = policyKeepBoth // like the synchronous endpoints
	case policyAsk, policyReplace, policySkip, policyKeepBoth:
	default:
		return nil, badRequest("Invalid conflict policy: %s (ask, replace, skip, keepboth)", req.Conflict)
	}
	if req.Kind == "trash" && len(req.Sources) == 0 {
		req.Sources = req.Paths
	}
	var label string
	switch req.Kind {
	case "copy", "move", "trash":
		if len(req.Sources) == 0 {
			return nil, badRequest("No items")
		}
		if req.Kind != "trash" {
			dest, err := a.cleanPath(req.Dest)
			if err != nil {
				return nil, err
			}
			if err := guardWritable(dest); err != nil {
				return nil, err
			}
			if err := requireDir(dest); err != nil {
				return nil, err
			}
			req.Dest = dest
		} else {
			req.Dest = ""
		}
		label = transferLabel(req.Kind, req.Sources)
	case "extract":
		arch, err := a.cleanPath(req.Archive)
		if err != nil {
			return nil, err
		}
		if req.Dest == "" {
			req.Dest = filepath.Dir(arch)
		}
		dest, err := a.cleanPath(req.Dest)
		if err != nil {
			return nil, err
		}
		switch req.Mode {
		case "":
			req.Mode = "folder"
		case "here", "folder":
		default:
			return nil, badRequest("Invalid mode: %s", req.Mode)
		}
		if isVirtualPath(arch) {
			return nil, badRequest("An archive inside an archive can't be extracted; copy it out first")
		}
		if err := guardWritable(dest); err != nil {
			return nil, err
		}
		if err := requireDir(dest); err != nil {
			return nil, err
		}
		fi, err := os.Stat(arch)
		if err != nil {
			return nil, err
		}
		if !fi.Mode().IsRegular() {
			return nil, badRequest("Not a file: %s", arch)
		}
		if supportedArchive(arch) == "" {
			return nil, errUnsupportedArchive(filepath.Base(arch))
		}
		req.Archive, req.Dest = arch, dest
		label = "Extracting “" + filepath.Base(arch) + "”"
	case "compress":
		srcs, dest, name, err := a.validateCompress(req.Sources, req.Dest, req.Name)
		if err != nil {
			return nil, err
		}
		req.Sources, req.Dest, req.Name = srcs, dest, name
		label = "Compressing “" + name + "”"
	default:
		return nil, badRequest("Invalid job kind: %s (copy, move, trash, extract, compress)", req.Kind)
	}
	ctx, cancel := a.jobContext() // derived from the root context: shutdown cancels it
	j := &job{a: a, req: req, ctx: ctx, cancel: cancel, doneCh: make(chan struct{}),
		decide: make(chan jobDecision, 1), kind: req.Kind, label: label, state: jobQueued,
		policy: req.Conflict, results: []JobResult{}}
	return j, nil
}

func transferLabel(kind string, sources []string) string {
	what := plural(len(sources), "item", "items")
	if len(sources) == 1 {
		what = "“" + filepath.Base(sources[0]) + "”"
	}
	switch kind {
	case "copy":
		return "Copying " + what
	case "move":
		return "Moving " + what
	default:
		return "Moving " + what + " to the Trash"
	}
}

// ---------------------------------------------------------------- dispatch

func (j *job) run() error {
	switch j.kind {
	case "copy", "move":
		return j.runTransfer(j.kind == "move")
	case "trash":
		return j.runTrash()
	case "extract":
		return j.runExtract()
	case "compress":
		return j.runCompress()
	case "sync":
		return j.runSync()
	case "organize":
		return j.runOrganize()
	}
	return badRequest("Invalid job kind: %s", j.kind)
}

// ---------------------------------------------------------------- pre-scan

// treeCounts walks p without following symlinks: every entry counts as an
// item, regular files add their size.
func (j *job) treeCounts(p string) JobCounts {
	var c JobCounts
	n := 0
	filepath.WalkDir(p, func(q string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if n++; n%256 == 0 && j.ctx.Err() != nil {
			return filepath.SkipAll
		}
		c.Items++
		if d.Type().IsRegular() {
			if info, err := d.Info(); err == nil {
				c.Bytes += info.Size()
			}
		}
		return nil
	})
	return c
}

func (j *job) setTotal(c JobCounts) {
	j.mu.Lock()
	j.total = c
	j.mu.Unlock()
	j.emit(true)
}

func (j *job) setKnownConflicts(n int) {
	j.mu.Lock()
	j.conflictsKnow = n
	j.mu.Unlock()
}

func addCounts(a, b JobCounts) JobCounts {
	return JobCounts{a.Bytes + b.Bytes, a.Items + b.Items}
}

// ---------------------------------------------------------------- undo bookkeeping

type replacedItem struct {
	orig, trash string
	restorable  bool
	id          os.FileInfo // what was at trash right after the move (sameItem)
}

// replacedOf records orig, which tr moved to the Trash to make room, with
// what it is in the Trash, so undo puts back only that item.
func replacedOf(orig string, tr platform.TrashResult) replacedItem {
	r := replacedItem{orig: orig, trash: tr.Target, restorable: tr.Restorable && tr.Target != ""}
	if r.restorable {
		r.id = itemID(tr.Target)
	}
	return r
}

// jobUndo collects what a job changed; one undo entry per job.
type jobUndo struct {
	created     []string       // new items: trashed on undo (if unchanged)
	moves       []movePair     // moved items: moved back
	removedDirs []string       // source folders removed after a merge: recreated
	replaced    []replacedItem // old targets moved to the Trash: put back
	changed     []string       // directories to NotifyChanged
}

func (u *jobUndo) empty() bool {
	return len(u.created)+len(u.moves)+len(u.replaced) == 0
}

// placeCtx describes where src items come from. For items extracted into a
// private temp folder, tmpRoot/virtRoot map the temp path back to the
// archive path shown in conflicts, and placed items count as created.
type placeCtx struct {
	move     bool
	fromTemp bool
	tmpRoot  string
	virtRoot string
}

func (pc placeCtx) display(p string) Entry {
	e := makeEntryAt(p)
	if pc.fromTemp && pc.tmpRoot != "" && isWithin(p, pc.tmpRoot) {
		e.Path = pc.virtRoot + strings.TrimPrefix(p, pc.tmpRoot)
	}
	return e
}

type placeResult struct {
	target  string
	warns   []string
	skipped bool
}

// place puts src into destDir under its own name, honouring the job's
// conflict policy. Replacing a folder with a folder merges them (recursing
// with the same policy); replacing anything else first moves the old
// target to the Trash.
func (j *job) place(src, destDir string, pc placeCtx, u *jobUndo) (placeResult, error) {
	var res placeResult
	if err := j.wait(); err != nil {
		return res, err
	}
	info, err := os.Lstat(src)
	if err != nil {
		return res, err
	}
	if src == "/" {
		return res, badRequest("The root folder can't be copied")
	}
	isDir := info.IsDir()
	if pc.move && !pc.fromTemp && sameDir(filepath.Dir(src), destDir) {
		res.target = src // moving into the same folder is a no-op
		return res, nil
	}
	if isDir && !pc.fromTemp && intoItself(src, destDir) {
		if pc.move {
			return res, badRequest("A folder can't be moved into itself: %s", filepath.Base(src))
		}
		return res, badRequest("A folder can't be copied into itself: %s", filepath.Base(src))
	}
	name := filepath.Base(src)
	target := filepath.Join(destDir, name)
	if ti, err := os.Lstat(target); err == nil {
		action := policyKeepBoth
		if pc.move || pc.fromTemp || !os.SameFile(info, ti) { // a copy onto itself = duplicate
			canReplace := isDir == ti.IsDir()
			action, err = j.decideConflict(pc.display(src), target, canReplace)
			if err != nil {
				return res, err
			}
		}
		switch action {
		case policySkip:
			res.skipped = true
			return res, nil
		case policyKeepBoth:
			target = platform.UniquePath(destDir, name, isDir)
		case policyReplace:
			if isDir && ti.IsDir() {
				return j.merge(src, target, pc, u)
			}
			if isDir != ti.IsDir() {
				return res, badRequest("A folder and a file can't replace each other")
			}
			return j.placeReplacing(src, target, pc, u)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return res, err
	}
	res.target = target
	if pc.move || pc.fromTemp {
		skipped, err := platform.MovePathCtl(src, target, j.ctl())
		res.warns = append(res.warns, warningText(skipped, err))
		var pe *platform.PartialMoveError
		if err != nil && !errors.As(err, &pe) {
			res.target = ""
			return res, err
		}
		if pc.fromTemp {
			u.created = append(u.created, target)
		} else {
			u.moves = append(u.moves, movePair{src, target})
			u.changed = append(u.changed, filepath.Dir(src))
		}
		return res, nil
	}
	rep, err := platform.CopyTreeCtl(src, target, j.ctl())
	if w := reportText(rep, nil); w != "" {
		res.warns = append(res.warns, w)
	}
	if err != nil {
		if rep.Placed {
			// cancelled: keep what was completed (the partial file is already gone)
			u.created = append(u.created, target)
			return res, err
		}
		// nothing of the copy is at target (its temp name is removed): an
		// item there now is someone else's, never removed or claimed
		res.target = ""
		return res, err
	}
	u.created = append(u.created, target)
	return res, nil
}

// merge places every child of the folder src into the existing folder
// target. Moved-from folders that end up empty are removed.
// placeReplacing replaces the existing file target with src without ever
// destroying target before the new content is complete (A-02).
func (j *job) placeReplacing(src, target string, pc placeCtx, u *jobUndo) (placeResult, error) {
	var res placeResult
	move := pc.move || pc.fromTemp
	rr, err := j.a.replaceInto(src, target, move, j.ctl())
	if move {
		res.warns = append(res.warns, warningText(rr.skip, rr.moveEr))
	} else if w := reportText(rr.rep, nil); w != "" {
		res.warns = append(res.warns, w)
	}
	if err != nil {
		return res, err
	}
	if rr.warn != "" {
		res.warns = append(res.warns, rr.warn)
	}
	u.replaced = append(u.replaced, replacedOf(target, rr.trash))
	res.target = target
	switch {
	case pc.fromTemp:
		u.created = append(u.created, target)
	case pc.move:
		u.moves = append(u.moves, movePair{src, target})
		u.changed = append(u.changed, filepath.Dir(src))
	default:
		u.created = append(u.created, target)
	}
	return res, nil
}

func (j *job) merge(src, target string, pc placeCtx, u *jobUndo) (placeResult, error) {
	res := placeResult{target: target}
	des, err := os.ReadDir(src)
	if err != nil {
		return res, err
	}
	for _, de := range des {
		r, err := j.place(filepath.Join(src, de.Name()), target, pc, u)
		res.warns = append(res.warns, r.warns...)
		if r.skipped {
			res.warns = append(res.warns, "Skipped “"+de.Name()+"”")
		}
		if err != nil {
			if isCancel(err) {
				return res, err
			}
			res.warns = append(res.warns, "“"+de.Name()+"”: "+errMessage(err))
		}
	}
	if pc.move && !pc.fromTemp {
		if os.Remove(src) == nil {
			u.removedDirs = append(u.removedDirs, src)
			u.changed = append(u.changed, filepath.Dir(src))
		}
	}
	return res, nil
}

func joinWarnings(ws []string) string {
	out := ws[:0:0]
	for _, w := range ws {
		if w != "" {
			out = append(out, w)
		}
	}
	return strings.Join(out, "; ")
}

// ---------------------------------------------------------------- copy / move

func (j *job) runTransfer(move bool) error {
	dest := j.req.Dest
	u := &jobUndo{changed: []string{dest}}
	defer j.finishUndo(u, move)

	type src struct {
		path    string
		virtual bool
		counts  JobCounts
		err     error
	}
	srcs := make([]src, len(j.req.Sources))
	var total JobCounts
	known := 0
	for i, s := range j.req.Sources {
		p, err := j.a.cleanPath(s)
		srcs[i] = src{path: s, err: err}
		if err != nil {
			continue
		}
		srcs[i].path = p
		if isVirtualPath(p) {
			srcs[i].virtual = true
			if move {
				srcs[i].err = errReadOnly()
				continue
			}
			ix, n, _, err := j.a.archLookup(p)
			if err != nil {
				srcs[i].err = err
				continue
			}
			items, bytes := ix.subtreeSize(n)
			name := n.name
			if n == ix.root {
				name = archiveBaseName(ix.ref.Archive)
				items++ // the folder created for the archive root
			}
			ix.release()
			srcs[i].counts = JobCounts{bytes, items}
			if pathExists(filepath.Join(dest, name)) {
				known++
			}
		} else {
			srcs[i].counts = j.treeCounts(p)
			t := filepath.Join(dest, filepath.Base(p))
			if !(move && sameDir(filepath.Dir(p), dest)) && t != p && pathExists(t) {
				known++
			}
		}
		total = addCounts(total, srcs[i].counts)
		if j.ctx.Err() != nil {
			return errJobCancelled
		}
	}
	j.setKnownConflicts(known)
	j.setTotal(total)

	var cum JobCounts
	for _, s := range srcs {
		if j.ctx.Err() != nil {
			return errJobCancelled
		}
		res := JobResult{Source: s.path}
		err := s.err
		if err == nil {
			var pr placeResult
			if s.virtual {
				pr, err = j.placeFromArchive(s.path, dest, u)
			} else {
				pr, err = j.place(s.path, dest, placeCtx{move: move}, u)
			}
			res.Target, res.Skipped, res.Warning = pr.target, pr.skipped, joinWarnings(pr.warns)
		}
		if err != nil {
			res.Error = errMessage(err)
			if !isCancel(err) || !pathExists(res.Target) {
				res.Target = ""
			}
		}
		j.addResult(res)
		if isCancel(err) {
			return errJobCancelled
		}
		cum = addCounts(cum, s.counts)
		j.syncDone(cum)
	}
	return nil
}

// placeFromArchive extracts an archive item into a private temp folder in
// dest (quarantine applied there) and then places it with the conflict
// policy. A cancelled extraction is discarded.
func (j *job) placeFromArchive(vsrc, dest string, u *jobUndo) (placeResult, error) {
	var res placeResult
	ix, n, _, err := j.a.archLookup(vsrc)
	if err != nil {
		return res, err
	}
	defer ix.release()
	name := n.name
	if n == ix.root {
		name = archiveBaseName(ix.ref.Archive)
	}
	tmp, err := platform.MkdirStaging(dest)
	if err != nil {
		return res, err
	}
	defer platform.RemoveStaging(tmp)
	staged := filepath.Join(tmp, name)
	_, warns, err := ix.extractNodeCtl(n, staged, j.ctl())
	if err != nil {
		return res, errArchive(err)
	}
	if !pathExists(staged) {
		if len(warns) > 0 {
			return res, badRequest("%s", warns[0])
		}
		return res, badRequest("Nothing to copy: %s", n.name)
	}
	res, err = j.place(staged, dest, placeCtx{fromTemp: true, tmpRoot: staged, virtRoot: strings.TrimSuffix(vsrc, "/")}, u)
	res.warns = append(res.warns, warns...)
	return res, err
}

// ---------------------------------------------------------------- trash

func (j *job) runTrash() error {
	j.setTotal(JobCounts{Items: int64(len(j.req.Sources))})
	var restorable []movePair
	var ids []os.FileInfo // what each item is in the Trash, taken right after it went there
	var changed []string
	defer func() {
		j.a.NotifyChanged(changed...)
		j.a.recordTrashUndoIDs(restorable, ids)
	}()
	for i, s := range j.req.Sources {
		if err := j.wait(); err != nil {
			return err
		}
		res := JobResult{Source: s}
		p, err := j.a.cleanPath(s)
		if err == nil {
			res.Source = p
			j.setCurrent(p)
			if p == "/" || p == j.a.opts.Home {
				err = badRequest("This folder can't be moved to the Trash")
			} else if err = guardWritable(p); err == nil {
				if _, err = os.Lstat(p); err == nil {
					var tr platform.TrashResult
					tr, res.Warning, err = j.a.trashItem(p)
					res.Target = tr.Target
					if err == nil {
						changed = append(changed, filepath.Dir(p))
						if tr.Restorable && tr.Target != "" {
							restorable = append(restorable, movePair{p, tr.Target})
							ids = append(ids, itemID(tr.Target))
						}
					}
				}
			}
		}
		if err != nil {
			res.Error = errMessage(err)
		}
		j.addResult(res)
		j.syncDone(JobCounts{Items: int64(i + 1)})
	}
	return nil
}

// ---------------------------------------------------------------- extract

func (j *job) runExtract() error {
	arch, dest := j.req.Archive, j.req.Dest
	ix, err := j.a.archives().acquire(archRef{Archive: arch, Format: supportedArchive(arch)})
	if err != nil {
		return err
	}
	defer ix.release()
	items, bytes := ix.subtreeSize(ix.root)
	u := &jobUndo{changed: []string{dest}}
	defer func() {
		j.a.NotifyChanged(u.changed...)
		j.a.recordJobUndo("Extract “"+filepath.Base(arch)+"”", u)
	}()

	if j.req.Mode == "folder" {
		j.setTotal(JobCounts{bytes, items + 1})
		// extracted under a hidden temp name, renamed into place when done
		// (adverse-storage#1): no partial folder that looks complete
		name := archiveBaseName(arch)
		j.mu.Lock()
		j.path = platform.UniquePath(dest, name, true)
		j.mu.Unlock()
		j.addItem(name)
		var warns []string
		target, err := stageNew(dest, name, true, func(tmp string) error {
			if err := os.Mkdir(tmp, 0o755); err != nil {
				return err
			}
			var err error
			_, warns, err = ix.extractNodeCtl(ix.root, tmp, j.ctl())
			return err
		}, true)
		j.mu.Lock()
		j.path = target
		j.mu.Unlock()
		res := JobResult{Source: arch, Target: target, Warning: strings.Join(warns, "; ")}
		if err != nil {
			if !isCancel(err) {
				res.Error = errMessage(errArchive(err))
				j.addResult(res)
				return errArchive(err)
			}
			res.Error = errJobCancelled.Error()
		}
		if target == "" { // cancelled before anything was written
			j.addResult(res)
			return errJobCancelled
		}
		u.created = append(u.created, target)
		j.addResult(res)
		if err != nil {
			return errJobCancelled
		}
		j.syncDone(JobCounts{bytes, items + 1})
		return nil
	}

	// mode "here": extract into a private temp folder, then place every
	// top-level item with the conflict policy.
	j.setTotal(JobCounts{bytes, items})
	j.mu.Lock()
	j.path = dest
	j.mu.Unlock()
	known := 0
	for name := range ix.root.children {
		if !skipOnExtract(ix.root, ix.root.children[name]) && pathExists(filepath.Join(dest, name)) {
			known++
		}
	}
	j.setKnownConflicts(known)
	tmp, err := platform.MkdirStaging(dest)
	if err != nil {
		return err
	}
	defer platform.RemoveStaging(tmp)
	_, warns, err := ix.extractNodeCtl(ix.root, tmp, j.ctl())
	if err != nil {
		if isCancel(err) {
			return errJobCancelled
		}
		return errArchive(err)
	}
	if len(warns) > 0 {
		j.addResult(JobResult{Source: arch, Warning: strings.Join(warns, "; "), Skipped: true})
	}
	des, err := os.ReadDir(tmp)
	if err != nil {
		return err
	}
	for _, de := range des {
		staged := filepath.Join(tmp, de.Name())
		vpath := archVPath(arch, de.Name())
		pr, err := j.place(staged, dest, placeCtx{fromTemp: true, tmpRoot: staged, virtRoot: vpath}, u)
		res := JobResult{Source: vpath, Target: pr.target, Skipped: pr.skipped, Warning: joinWarnings(pr.warns)}
		if err != nil {
			res.Error, res.Target = errMessage(err), ""
		}
		j.addResult(res)
		if isCancel(err) {
			return errJobCancelled
		}
	}
	j.syncDone(JobCounts{bytes, items})
	return nil
}

// ---------------------------------------------------------------- compress

// validateCompress checks compress sources and resolves the archive name
// (shared by /api/compress and jobs).
func (a *API) validateCompress(sources []string, destIn, nameIn string) ([]string, string, string, error) {
	if len(sources) == 0 {
		return nil, "", "", badRequest("No items to compress")
	}
	dest, err := a.cleanPath(destIn)
	if err != nil {
		return nil, "", "", err
	}
	if err := guardWritable(dest); err != nil {
		return nil, "", "", err
	}
	if err := requireDir(dest); err != nil {
		return nil, "", "", err
	}
	srcs := make([]string, 0, len(sources))
	for _, s := range sources {
		p, err := a.cleanPath(s)
		if err == nil && isVirtualPath(p) {
			err = badRequest("Items inside an archive can't be compressed: %s", p)
		}
		if err == nil && p == "/" {
			err = badRequest("The root folder can't be compressed")
		}
		if err == nil {
			_, err = os.Lstat(p)
		}
		if err != nil {
			return nil, "", "", err
		}
		srcs = append(srcs, p)
	}
	name := strings.TrimSpace(nameIn)
	if name == "" {
		if len(srcs) == 1 {
			name = filepath.Base(srcs[0]) + ".zip"
		} else {
			name = "Archive.zip"
		}
	}
	if !strings.HasSuffix(strings.ToLower(name), ".zip") {
		name += ".zip"
	}
	if err := validName(name); err != nil {
		return nil, "", "", err
	}
	return srcs, dest, name, nil
}

func (j *job) runCompress() error {
	var total JobCounts
	for _, s := range j.req.Sources {
		total = addCounts(total, j.treeCounts(s))
	}
	j.setTotal(total)
	if j.ctx.Err() != nil {
		return errJobCancelled
	}
	// written under a hidden temp name, renamed into place when complete
	// (adverse-storage#1): never a partial archive under the real name
	want := platform.UniquePath(j.req.Dest, j.req.Name, false)
	j.mu.Lock()
	j.path = want
	j.label = "Compressing “" + filepath.Base(want) + "”"
	j.mu.Unlock()
	created, err := stageNew(j.req.Dest, j.req.Name, false, func(tmp string) error {
		return writeZipNew(tmp, j.req.Sources, commonParent(j.req.Sources), j.ctl())
	}, false)
	j.mu.Lock()
	j.path = created
	if created != "" {
		j.label = "Compressing “" + filepath.Base(created) + "”"
	}
	j.mu.Unlock()
	if err != nil {
		if isCancel(err) {
			return errJobCancelled
		}
		return err
	}
	for _, s := range j.req.Sources {
		j.addResult(JobResult{Source: s, Target: created})
	}
	j.syncDone(total)
	j.a.NotifyChanged(j.req.Dest)
	j.a.recordTrashCreated("Compress “"+filepath.Base(created)+"”", []string{created})
	return nil
}

// ---------------------------------------------------------------- undo

func (j *job) finishUndo(u *jobUndo, move bool) {
	j.a.NotifyChanged(u.changed...)
	if move { // learned working folders (§19.18): where the user works
		var targets []string
		for _, mv := range u.moves {
			targets = append(targets, mv.target)
		}
		j.a.observeOp("move", targets)
	} else {
		j.a.observeOp("copy", u.created)
	}
	var label string
	if move {
		srcs := make([]string, len(u.moves))
		for i, m := range u.moves {
			srcs[i] = m.src
		}
		if len(srcs) == 0 {
			srcs = u.created
		}
		label = countLabel("Move", topLevel(j, srcs, true))
	} else {
		label = countLabel("Copy", topLevel(j, u.created, false))
	}
	j.a.recordJobUndo(label, u)
}

// topLevel returns the job's successful top-level results (sources for a
// move, targets for a copy) for the undo label; falls back to paths.
func topLevel(j *job, paths []string, sources bool) []string {
	j.mu.Lock()
	defer j.mu.Unlock()
	var out []string
	for _, r := range j.results {
		if r.Error != "" || r.Skipped || r.Target == "" {
			continue
		}
		if sources {
			out = append(out, r.Source)
		} else {
			out = append(out, r.Target)
		}
	}
	if len(out) == 0 {
		return paths
	}
	return out
}

// recordJobUndo registers one undo entry for everything a job changed.
func (a *API) recordJobUndo(label string, u *jobUndo) {
	if u.empty() {
		return
	}
	var created []string
	var sigs []treeSig
	for _, p := range u.created {
		if s, err := signature(p); err == nil {
			created, sigs = append(created, p), append(sigs, s)
		}
	}
	moves := append([]movePair(nil), u.moves...)
	removed := append([]string(nil), u.removedDirs...)
	sort.Slice(removed, func(i, k int) bool { return len(removed[i]) < len(removed[k]) })
	replaced := append([]replacedItem(nil), u.replaced...)
	a.recordJobUndoParts(label, created, sigs, moves, removed, replaced)
}

func (a *API) recordJobUndoParts(label string, created []string, sigs []treeSig, moves []movePair, removed []string, replaced []replacedItem) {
	var paths []string
	for _, p := range created {
		paths = append(paths, p)
	}
	for _, m := range moves {
		paths = append(paths, m.target)
	}
	for _, r := range replaced {
		paths = append(paths, r.orig)
	}
	if len(paths) > undoMaxPaths {
		paths = paths[:undoMaxPaths]
	}
	a.RecordUndoEx(label, UndoSourceUser, paths, func() error {
		return a.undoJob(label, created, sigs, moves, removed, replaced)
	})
}

// undoJob reverts a job. If a step fails, what was already reverted stays
// reverted and the remaining steps are recorded again as an undo entry
// (QA2-13).
func (a *API) undoJob(label string, created []string, sigs []treeSig, moves []movePair, removed []string, replaced []replacedItem) error {
	willExist := func(dir string) bool {
		if isDirPath(dir) {
			return true
		}
		for _, r := range removed {
			if isWithin(dir, r) || r == dir {
				return true
			}
		}
		return false
	}
	for i, p := range created {
		if err := checkUnchanged(p, sigs[i]); err != nil {
			return err
		}
	}
	for _, m := range moves {
		if !pathExists(m.target) {
			return errGone(m.target)
		}
		if pathExists(m.src) {
			return errOccupied(m.src)
		}
		if !willExist(filepath.Dir(m.src)) {
			return conflict("The original folder “%s” no longer exists", filepath.Dir(m.src))
		}
	}
	for _, r := range replaced {
		if r.restorable && !sameItem(r.trash, r.id) {
			return errNotInTrash(r.orig)
		}
	}
	var dirs []string
	defer func() { a.NotifyChanged(dirs...) }()
	for i, p := range created {
		if _, _, err := a.trashItem(p); err != nil {
			a.recordJobUndoParts(label, created[i:], sigs[i:], moves, removed, replaced)
			return errors.New(errMessage(err))
		}
		dirs = append(dirs, filepath.Dir(p))
	}
	for _, d := range removed {
		os.MkdirAll(d, 0o755)
	}
	for i := len(moves) - 1; i >= 0; i-- {
		m := moves[i]
		if err := platform.MovePath(m.target, m.src); err != nil {
			a.recordJobUndoParts(label, nil, nil, moves[:i+1], nil, replaced)
			return errors.New(errMessage(err))
		}
		dirs = append(dirs, filepath.Dir(m.src), filepath.Dir(m.target))
	}
	var failed []string
	for _, r := range replaced {
		if !r.restorable {
			continue // Finder owns Put Back for it
		}
		if err := platform.RestoreFromTrash(r.trash, r.orig); err != nil {
			failed = append(failed, filepath.Base(r.orig))
			continue
		}
		dirs = append(dirs, filepath.Dir(r.orig))
	}
	if len(failed) > 0 {
		return conflict("Couldn't put back from the Trash: %s", strings.Join(failed, ", "))
	}
	return nil
}
