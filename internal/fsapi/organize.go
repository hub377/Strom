package fsapi

// Organize (DESIGN §22, PLAN E3 and the extras of 2026-11-28): Collect,
// Tidy Folder and topics written as Finder tags.
//
//	POST /api/organize/collect    {paths|entity|cluster|q, dest, folder?, mode, dryRun?}
//	     dryRun → {dest, folder, target, mode, items:[CollectItem], count, skipped}
//	     else   → 202 {id, job, preview}
//	POST /api/organize/tidy/plan  {path, by?, mode?} → TidyPlan (nothing changes)
//	     mode: folders (default) | tags | both; tags and both add plan.tagging
//	POST /api/organize/tidy/apply {path, moves?:[{source, folder}], tags?:[{source, tags:[{name,color}]}]}
//	     → 202 {id, job}
//	POST /api/organize/tag        {entity|cluster|paths, tag?, color?, dryRun?}
//	     → {tag, files:[{path,name,has}], add, errors?}
//
// Collect and Tidy run as one background job (kind "organize": progress,
// pause, cancel) and leave ONE undo entry: copies and links are moved to the
// Trash (if unchanged), moved items go back, and the folders the job made
// are moved to the Trash once they are empty again. Nothing is replaced:
// name clashes get a number ("Report 2.pdf"), and a name another program
// takes meanwhile is never overwritten (the no-replace rename and copy
// helpers of platform). Links are symbolic links (like context packs): they
// never change or move the original. Tidy never touches anything outside
// the folder: only items directly in it move, only into folders directly in
// it. Neither reads a file's contents: the plan comes from names, dates,
// kinds and what Strom Mind already knows, so a cloud-only file is never
// downloaded by planning (copying one downloads it; the preview says so).
// Strom Mind's sources show only files whose privacy is not Off; agents
// can't reach these routes.

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"strom/internal/finder"
	"strom/internal/mind"
	"strom/internal/platform"
)

const (
	orgMaxItems     = 5000
	orgMaxTagFiles  = 2000
	orgMinTopic     = 3 // files that share a topic before Tidy proposes a folder for it
	orgMinKind      = 2 // files of a kind before Tidy proposes a folder for them (auto)
	orgMaxFolderLen = 80
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		post("/api/organize/collect", a.orgCollect)
		post("/api/organize/tidy/plan", a.orgTidyPlan)
		post("/api/organize/tidy/apply", a.orgTidyApply)
		post("/api/organize/tag", a.orgTag)
	})
}

// ---------------------------------------------------------------- the job

// orgStep puts one item into a folder.
type orgStep struct {
	src, dir, mode string // mode: copy|move|link
}

// orgSpec is the validated plan of an "organize" job.
type orgSpec struct {
	label    string
	dirs     []string // folders to make, parents first (existing ones are used)
	steps    []orgStep
	tags     []orgTagStep // Finder tags to add first (Tidy with tags)
	listTags []finder.Tag // tags to list in the sidebar (not known to Finder)
	dir      string       // the folder tidied (Strom's tag list keeps it per job)
}

func (a *API) startOrganize(spec *orgSpec, title, dest string) *job {
	ctx, cancel := a.jobContext()
	j := &job{a: a, req: jobReq{Kind: "organize", Dest: dest, Conflict: policyKeepBoth}, ctx: ctx, cancel: cancel,
		doneCh: make(chan struct{}), decide: make(chan jobDecision, 1), kind: "organize", label: title,
		state: jobQueued, policy: policyKeepBoth, results: []JobResult{}, org: spec}
	a.jobs().add(j)
	return j
}

func (j *job) runOrganize() error {
	sp := j.org
	u := &jobUndo{}
	var made []madeDir
	var edits []tagEdit
	defer func() {
		listed := j.a.addStromTags(sp.listTags, edits, sp.dir)
		j.a.NotifyChanged(u.changed...)
		var targets []string
		for _, mv := range u.moves {
			targets = append(targets, mv.target)
		}
		if len(targets) > 0 {
			j.a.observeOp("move", targets)
		}
		if len(u.created) > 0 {
			j.a.observeOp("copy", u.created)
		}
		j.a.recordOrganizeUndo(sp.label, u, made, edits, listed)
	}()
	counts := make([]JobCounts, len(sp.steps))
	total := JobCounts{Items: int64(len(sp.tags))}
	for i, s := range sp.steps {
		if s.mode == "link" {
			counts[i] = JobCounts{Items: 1}
		} else {
			counts[i] = j.treeCounts(s.src)
		}
		total = addCounts(total, counts[i])
		if j.ctx.Err() != nil {
			return errJobCancelled
		}
	}
	j.setTotal(total)
	var cum JobCounts
	for _, t := range sp.tags {
		if err := j.wait(); err != nil {
			return err
		}
		j.setCurrent(t.path)
		e, added, err := orgAddTags(t)
		res := JobResult{Source: t.path, Target: t.path, Tags: added}
		if err != nil {
			res.Error, res.Target = errMessage(err), ""
		} else if e != nil {
			edits = append(edits, *e)
			u.changed = append(u.changed, filepath.Dir(t.path))
		} else {
			res.Skipped = true // it has every tag already
		}
		j.addResult(res)
		cum = addCounts(cum, JobCounts{Items: 1})
		j.syncDone(cum)
	}
	for _, d := range sp.dirs {
		fi, err := os.Lstat(d)
		switch {
		case err == nil && fi.IsDir():
			continue // there already (or made by someone else meanwhile): used, never claimed
		case err == nil:
			return conflict("“%s” exists and is not a folder", filepath.Base(d))
		case !errors.Is(err, fs.ErrNotExist):
			return err
		}
		if err := os.Mkdir(d, 0o755); err != nil { // fails if anything took the name: never replaces
			if errors.Is(err, fs.ErrExist) && isDirPath(d) {
				continue
			}
			return err
		}
		md := madeDir{path: d}
		md.id, _ = os.Lstat(d)
		made = append(made, md)
		u.changed = append(u.changed, filepath.Dir(d))
	}
	for i, s := range sp.steps {
		if err := j.wait(); err != nil {
			return err
		}
		j.setCurrent(s.src)
		res := JobResult{Source: s.src}
		var pr placeResult
		var err error
		switch s.mode {
		case "link":
			pr.target, err = orgLink(s.src, s.dir, u)
		default:
			pr, err = j.place(s.src, s.dir, placeCtx{move: s.mode == "move"}, u)
		}
		res.Target, res.Skipped, res.Warning = pr.target, pr.skipped, joinWarnings(pr.warns)
		if err != nil {
			res.Error = errMessage(err)
			if !isCancel(err) || !pathExists(res.Target) {
				res.Target = ""
			}
		}
		u.changed = append(u.changed, s.dir)
		j.addResult(res)
		if isCancel(err) {
			return errJobCancelled
		}
		cum = addCounts(cum, counts[i])
		j.syncDone(cum)
	}
	return nil
}

// orgLink makes a symbolic link to src in dir under src's name, numbered
// when the name is taken. os.Symlink never replaces an existing item.
func orgLink(src, dir string, u *jobUndo) (string, error) {
	fi, err := os.Lstat(src)
	if err != nil {
		return "", err
	}
	name := filepath.Base(src)
	for n := 1; n < 10000; n++ {
		target := filepath.Join(dir, platform.NumberedName(name, n, fi.IsDir()))
		err := os.Symlink(src, target)
		if err == nil {
			u.created = append(u.created, target)
			return target, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	}
	return "", conflict("No free name for a link to “%s”", name)
}

// madeDir is a folder the job made, with what it was right after.
type madeDir struct {
	path string
	id   os.FileInfo
}

// recordOrganizeUndo records one undo entry for an organize job: the job's
// copies, links and moves are undone like any job's (undoJob), then the
// folders it made are moved to the Trash, newest first, if they are the
// same folders and empty again (a Finder .DS_Store aside). A folder that
// holds something else now stays. Last, the tags the job added are removed
// as the change they were (tagEdit.undo: tags set since stay, an old list
// is never written back) and the tags it listed in the sidebar go again.
func (a *API) recordOrganizeUndo(label string, u *jobUndo, made []madeDir, edits []tagEdit, listed string) {
	if u.empty() && len(made) == 0 && len(edits) == 0 {
		return
	}
	edits = append([]tagEdit(nil), edits...)
	var created []string
	var sigs []treeSig
	for _, p := range u.created {
		if s, err := signature(p); err == nil {
			created, sigs = append(created, p), append(sigs, s)
		}
	}
	moves := append([]movePair(nil), u.moves...)
	replaced := append([]replacedItem(nil), u.replaced...)
	var paths []string
	for _, m := range moves {
		paths = append(paths, m.target)
	}
	paths = append(paths, created...)
	for _, d := range made {
		paths = append(paths, d.path)
	}
	for _, e := range edits {
		paths = append(paths, e.path)
	}
	made = append([]madeDir(nil), made...)
	a.RecordUndoEx(label, UndoSourceUser, paths, func() error {
		var dirs []string
		defer func() { a.NotifyChanged(dirs...) }()
		if len(created)+len(moves)+len(replaced) > 0 {
			if err := a.undoJob(label, created, sigs, moves, nil, replaced); err != nil {
				// the moves that could not go back keep their files where
				// they are; the tags still come off wherever they can
				if len(edits) > 0 {
					a.undoOrganizeTags(label, edits, listed, &dirs)
				}
				return err
			}
		}
		for i := len(made) - 1; i >= 0; i-- {
			d := made[i]
			if !orgEmptySame(d) {
				continue
			}
			if _, _, err := a.trashItem(d.path); err == nil {
				dirs = append(dirs, filepath.Dir(d.path))
			}
		}
		if len(edits) > 0 {
			return a.undoOrganizeTags(label, edits, listed, &dirs)
		}
		return nil
	})
}

func orgEmptySame(d madeDir) bool {
	fi, err := os.Lstat(d.path)
	if err != nil || !fi.IsDir() || (d.id != nil && !os.SameFile(d.id, fi)) {
		return false
	}
	des, err := os.ReadDir(d.path)
	if err != nil {
		return false
	}
	for _, de := range des {
		if de.Name() != ".DS_Store" {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------- shared

// orgOff returns the privacy filter: true for a path set to Off.
func (a *API) orgOff() func(string) bool { return a.treeOff() }

// orgSource is the source of a Collect or of topic tags.
type orgSource struct {
	Paths   []string `json:"paths"`
	Entity  string   `json:"entity"`
	Cluster string   `json:"cluster"`
	Q       string   `json:"q"`
}

func (s orgSource) fromMind() bool { return s.Entity != "" || s.Cluster != "" || s.Q != "" }

// resolve returns the cleaned paths of the source and a name for it. Paths
// from Strom Mind drop anything set to Off (never named, not even as
// skipped); paths the user picked are taken as they are.
func (a *API) orgResolve(s orgSource) (paths []string, name string, err error) {
	n := 0
	for _, b := range []bool{len(s.Paths) > 0, s.Entity != "", s.Cluster != "", s.Q != ""} {
		if b {
			n++
		}
	}
	if n != 1 {
		return nil, "", badRequest("Give exactly one of paths, entity, cluster or q")
	}
	if !s.fromMind() {
		if len(s.Paths) > orgMaxItems {
			return nil, "", badRequest("Too many items (max. %d)", orgMaxItems)
		}
		seen := map[string]bool{}
		for _, raw := range s.Paths {
			p, err := a.cleanPath(raw)
			if err != nil {
				return nil, "", err
			}
			if !seen[p] {
				seen[p] = true
				paths = append(paths, p)
			}
		}
		name = "Selection"
		if len(paths) == 1 {
			name = strings.TrimSuffix(filepath.Base(paths[0]), filepath.Ext(paths[0]))
		}
		return paths, name, nil
	}
	m := a.Mind()
	if m == nil {
		return nil, "", &httpError{http.StatusServiceUnavailable, "Strom Mind is not available"}
	}
	ps, _, nm, err := m.SourcePaths(mind.PackRequest{Entity: s.Entity, Cluster: s.Cluster, Q: s.Q})
	if err != nil {
		if errors.Is(err, mind.ErrNotFound) {
			return nil, "", &httpError{http.StatusNotFound, "Not found in Strom Mind"}
		}
		if mind.IsBadRequest(err) {
			return nil, "", badRequest("%v", err)
		}
		return nil, "", err
	}
	off := a.orgOff()
	seen := map[string]bool{}
	for _, p := range ps {
		if p = filepath.Clean(p); !seen[p] && !off(p) {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	if len(paths) > orgMaxItems {
		paths = paths[:orgMaxItems]
	}
	return paths, nm, nil
}

// orgFolderName turns a topic or a typed name into a folder name: one path
// segment, not hidden, not too long.
func orgFolderName(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '/' || r == ':' || r == '\\':
			return '-'
		case r < 0x20 || r == 0x7f:
			return -1
		}
		return r
	}, s)
	s = strings.TrimLeft(strings.TrimSpace(s), ". ")
	if r := []rune(s); len(r) > orgMaxFolderLen {
		s = strings.TrimSpace(string(r[:orgMaxFolderLen]))
	}
	if validName(s) != nil {
		return ""
	}
	return s
}

func isCloudOnly(fi os.FileInfo) bool { return platform.IsDataless(fi) }

// ---------------------------------------------------------------- Collect

// CollectItem is one row of the Collect preview.
type CollectItem struct {
	Source  string `json:"source"`
	Name    string `json:"name"`             // the name it gets in the folder
	Target  string `json:"target,omitempty"` // where it ends up
	Renamed bool   `json:"renamed,omitempty"`
	Dir     bool   `json:"dir,omitempty"`
	Cloud   bool   `json:"cloud,omitempty"` // cloud-only: a copy downloads it
	Skip    string `json:"skip,omitempty"`  // why it is left out
}

type collectReq struct {
	orgSource
	Dest   string `json:"dest"`
	Folder string `json:"folder"`
	Mode   string `json:"mode"`
	DryRun bool   `json:"dryRun"`
}

func (a *API) orgCollect(w http.ResponseWriter, r *http.Request) {
	var req collectReq
	if err := decodeBulk(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	switch req.Mode {
	case "":
		req.Mode = "copy"
	case "copy", "move", "link":
	default:
		fail(w, badRequest("Invalid mode: %s (copy, move, link)", req.Mode))
		return
	}
	dest, err := a.cleanPath(req.Dest)
	if err == nil && isVirtualPath(dest) {
		err = badRequest("Items can't be collected into an archive")
	}
	if err == nil {
		err = guardWritable(dest)
	}
	if err == nil {
		err = requireDir(dest)
	}
	if err != nil {
		fail(w, err)
		return
	}
	target := dest
	folder := strings.TrimSpace(req.Folder)
	if folder != "" {
		if f := orgFolderName(folder); f != folder {
			fail(w, badRequest("Invalid folder name: %s", folder))
			return
		}
		target = filepath.Join(dest, folder)
		if fi, err := os.Lstat(target); err == nil && !fi.IsDir() {
			fail(w, conflict("“%s” exists and is not a folder", folder))
			return
		}
	}
	paths, name, err := a.orgResolve(req.orgSource)
	if err != nil {
		fail(w, err)
		return
	}
	items := a.collectPlan(paths, target, req.Mode)
	count := 0
	for _, it := range items {
		if it.Skip == "" {
			count++
		}
	}
	preview := map[string]any{"dest": dest, "folder": folder, "target": target, "mode": req.Mode, "name": name,
		"items": items, "count": count, "skipped": len(items) - count}
	// leave guard: copies, moved items and links (a link carries the path
	// of its original) put into a synced folder or onto a share
	var going []string
	for _, it := range items {
		if it.Skip == "" {
			going = append(going, it.Source)
		}
	}
	if li := a.leaveInfo(going, target, leaveFiles); li != nil {
		preview["leave"], preview["leaveText"], preview["leaveAllowed"] = li, li.Text(), a.leaveAllowed(target)
		if !req.DryRun {
			if err := a.leaveDecide(r, li); err != nil {
				fail(w, err)
				return
			}
		}
	}
	// leave guard: a new folder named after a topic, a person or a project
	// of Strom Mind, created in a synced folder: the name goes with it even
	// when the files are in that provider already. A name the owner typed
	// instead is theirs (like New Folder and Rename).
	if _, asked := preview["leave"]; !asked && count > 0 && folder != "" && (req.Entity != "" || req.Cluster != "") &&
		!isDirPath(target) && foldName(folder) == foldName(orgFolderName(name)) {
		if li := a.leaveInfoContent(1, dest, leaveNames); li != nil {
			preview["leave"], preview["leaveText"], preview["leaveAllowed"] = li, li.Text(), a.leaveAllowed(dest)
			if !req.DryRun {
				if err := a.leaveDecide(r, li); err != nil {
					fail(w, err)
					return
				}
			}
		}
	}
	if req.DryRun {
		writeJSON(w, http.StatusOK, preview)
		return
	}
	if count == 0 {
		fail(w, badRequest("Nothing to collect"))
		return
	}
	spec := &orgSpec{}
	if folder != "" && !isDirPath(target) {
		spec.dirs = []string{target}
	}
	for _, it := range items {
		if it.Skip == "" {
			spec.steps = append(spec.steps, orgStep{src: it.Source, dir: target, mode: req.Mode})
		}
	}
	verb := map[string]string{"copy": "Copy", "move": "Move", "link": "Link"}[req.Mode]
	spec.label = verb + " " + plural(count, "item", "items") + " into “" + filepath.Base(target) + "”"
	title := map[string]string{"copy": "Collecting copies", "move": "Collecting", "link": "Collecting links"}[req.Mode] +
		" in “" + filepath.Base(target) + "”"
	j := a.startOrganize(spec, title, target)
	writeJSON(w, http.StatusAccepted, map[string]any{"id": j.id, "job": j.view(), "preview": preview})
}

// collectPlan is the preview: what each source becomes in target, with the
// numbered names name clashes get (the job works the same out again when it
// runs, and never replaces anything).
func (a *API) collectPlan(paths []string, target string, mode string) []CollectItem {
	used := map[string]bool{}
	if des, err := os.ReadDir(target); err == nil {
		for _, de := range des {
			used[foldName(de.Name())] = true
		}
	}
	set := map[string]bool{}
	for _, p := range paths {
		set[p] = true
	}
	out := make([]CollectItem, 0, len(paths))
	for _, p := range paths {
		it := CollectItem{Source: p, Name: filepath.Base(p)}
		fi, err := os.Lstat(p)
		switch {
		case isVirtualPath(p):
			it.Skip = "inside an archive"
		case err != nil:
			it.Skip = "no longer there"
		case p == "/" || p == a.opts.Home:
			it.Skip = "can't be collected"
		case orgUnderListed(p, set):
			it.Skip = "its folder is collected too"
		case fi.IsDir() && (p == target || isWithin(target, p)):
			it.Skip = "the folder would go into itself"
		case mode == "move" && sameDir(filepath.Dir(p), target):
			it.Skip = "already in this folder"
		case mode == "move" && guardWritable(filepath.Dir(p)) != nil:
			it.Skip = "its folder is read-only"
		}
		if err == nil {
			it.Dir = fi.IsDir()
			it.Cloud = mode == "copy" && isCloudOnly(fi)
		}
		if it.Skip == "" {
			name := it.Name
			for n := 1; used[foldName(name)]; n++ {
				name = platform.NumberedName(it.Name, n+1, it.Dir)
			}
			used[foldName(name)] = true
			it.Renamed, it.Name, it.Target = name != it.Name, name, filepath.Join(target, name)
		}
		out = append(out, it)
	}
	return out
}

// orgUnderListed reports whether a folder above p is in the set.
func orgUnderListed(p string, set map[string]bool) bool {
	for d := filepath.Dir(p); d != p && d != "/" && d != "."; p, d = d, filepath.Dir(d) {
		if set[d] {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- Tidy Folder

// TidyItem is a file in the Tidy plan.
type TidyItem struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Cloud bool   `json:"cloud,omitempty"`
	Mtime int64  `json:"mtime"`
}

// TidyGroup is a folder Tidy proposes and the files it would hold.
type TidyGroup struct {
	Folder string     `json:"folder"`
	Exists bool       `json:"exists"`          // a folder of this name is there already: used as it is
	Reason string     `json:"reason"`          // topic|kind|year
	Topic  string     `json:"topic,omitempty"` // the entity or cluster id
	Items  []TidyItem `json:"items"`
}

// TidyPlan is the proposal for a folder, shown whole before anything moves.
type TidyPlan struct {
	Path   string      `json:"path"`
	By     string      `json:"by"`
	Groups []TidyGroup `json:"groups"`
	Stays  []TidyItem  `json:"stays"`  // loose files no group takes
	Kept   int         `json:"kept"`   // folders, links and hidden items: never moved
	Topics bool        `json:"topics"` // whether Strom Mind's topics were available
	Mode   string      `json:"mode"`   // folders|tags|both
	// Tagging is the tag plan (modes tags and both): the tags proposed and
	// each file with the tags it gets (organize_tags.go).
	Tagging *TidyTagPlan `json:"tagging,omitempty"`
	// Leave is set when the files that get tags are synced or on a share:
	// the tag names go with them (leaveguard.go). LeaveAllowed: the owner
	// allowed this folder already.
	Leave        *LeaveInfo `json:"leave,omitempty"`
	LeaveText    string     `json:"leaveText,omitempty"`
	LeaveAllowed bool       `json:"leaveAllowed,omitempty"`
}

func (a *API) orgTidyPlan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
		By   string `json:"by"`
		Mode string `json:"mode"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	switch req.Mode {
	case "":
		req.Mode = "folders"
	case "folders", "tags", "both":
	default:
		fail(w, badRequest("Invalid mode: %s (folders, tags, both)", req.Mode))
		return
	}
	switch req.By {
	case "":
		req.By = "auto"
	case "auto", "topic", "kind", "year":
	default:
		fail(w, badRequest("Invalid grouping: %s (auto, topic, kind, year)", req.By))
		return
	}
	dir, err := a.tidyDir(req.Path)
	if err == nil {
		err = a.tidyCloudGuard(r, dir)
	}
	if err != nil {
		fail(w, err)
		return
	}
	plan, err := a.tidyPlanMode(dir, req.By, req.Mode)
	if err != nil {
		fail(w, err)
		return
	}
	// leave guard: in a folder that is synced or on a share the tags go
	// with the files, and the names of the new folders go with the folder
	var tagged []string
	if plan.Tagging != nil {
		for _, f := range plan.Tagging.Files {
			if len(f.Tags) > 0 {
				tagged = append(tagged, f.Path)
			}
		}
	}
	names := 0
	if req.Mode != "tags" {
		for _, g := range plan.Groups {
			if !g.Exists && len(g.Items) > 0 {
				names++
			}
		}
	}
	if li := tidyLeave(a.leaveInfoInPlace(tagged, leaveTags), a.leaveInfoContent(names, dir, leaveNames)); li != nil {
		plan.Leave, plan.LeaveText, plan.LeaveAllowed = li, li.Text(), a.leaveAllowed(li.Dest)
	}
	writeJSON(w, http.StatusOK, plan)
}

// CodeTidyCloud is the error code of a Tidy refused because the folder is
// synced or on a network share and the owner has not switched Tidy on for
// such folders (403).
const CodeTidyCloud = "tidy_cloud"

// TidyCloudOff is the sentence shown wherever Tidy is not offered.
const TidyCloudOff = "Tidy is off for cloud folders. Turn it on in Settings › Privacy & Security."

// tidyCloudGuard refuses Tidy Folder (every mode, plan and apply) for a
// folder that is synced, online or on a network share, unless the owner
// switched "Allow Tidy in cloud folders" on (setting tidyInCloud, off by
// default). Such a folder is usually shared: its order belongs to everyone
// who uses it. An agent is refused whatever the setting says.
func (a *API) tidyCloudGuard(r *http.Request, dir string) error {
	k, l := leaveStored(a.newStorageClassifier(), dir)
	if k == "" {
		return nil
	}
	if a.settingBool("tidyInCloud") && !IsMCPRequest(r) {
		return nil
	}
	where := "is synced with " + l
	if l == "" {
		where = "is synced with a cloud service"
	}
	if k == storageNetwork {
		where = "is on the network share " + l
		if l == "" {
			where = "is on a network share"
		}
	}
	return withCode(CodeTidyCloud, &httpError{http.StatusForbidden, "“" + filepath.Base(dir) + "” " + where + ". " + TidyCloudOff})
}

// tidyLeave joins what a Tidy sends along: the tags (which name the files)
// and the names of the new folders. One question covers both.
func tidyLeave(tags, names *LeaveInfo) *LeaveInfo {
	if tags == nil {
		return names
	}
	if names != nil {
		tags.Names = names.Items
	}
	return tags
}

func (a *API) tidyDir(raw string) (string, error) {
	dir, err := a.cleanPath(raw)
	if err != nil {
		return "", err
	}
	if isVirtualPath(dir) {
		return "", badRequest("A folder inside an archive can't be tidied")
	}
	if dir == "/" || dir == a.opts.Home {
		return "", badRequest("This folder can't be tidied")
	}
	if err := requireDir(dir); err != nil {
		return "", err
	}
	if err := guardWritable(dir); err != nil {
		return "", err
	}
	return dir, nil
}

// tidyKind names the folder for a file's kind ("" = no kind folder).
func tidyKind(name string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	if ext == "" {
		return ""
	}
	switch ext {
	case "xls", "xlsx", "xlsm", "ods", "numbers", "csv", "tsv":
		return "Spreadsheets"
	case "ppt", "pptx", "odp", "key":
		return "Presentations"
	case "pdf":
		return "PDFs"
	}
	for _, k := range []struct{ kind, folder string }{
		{"image", "Images"}, {"video", "Movies"}, {"audio", "Music"}, {"document", "Documents"},
		{"archive", "Archives"}, {"diskimage", "Installers"}, {"installer", "Installers"}, {"code", "Code"}, {"text", "Documents"},
	} {
		for _, e := range ruleKinds[k.kind] {
			if e == ext {
				return k.folder
			}
		}
	}
	return ""
}

// tidyFiles lists the loose files directly in dir that Tidy may move or
// tag (sorted by name), the folders already there (folded name → name) and
// how many items it leaves alone (folders, links, hidden items). Only
// Lstat: a cloud-only file is never opened.
func tidyFiles(dir string) (files []TidyItem, existing map[string]string, kept int, err error) {
	des, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, 0, err
	}
	existing = map[string]string{}
	for _, de := range des {
		name := de.Name()
		if strings.HasPrefix(name, ".") || platform.IsStagingName(name) {
			kept++
			continue
		}
		fi, err := de.Info() // Lstat: a cloud-only file is never opened
		if err != nil {
			continue
		}
		if fi.IsDir() && !isPackageName(name) {
			existing[foldName(name)] = name
			kept++
			continue
		}
		if !fi.Mode().IsRegular() && !fi.IsDir() { // links, FIFOs…: left alone
			kept++
			continue
		}
		files = append(files, TidyItem{Path: filepath.Join(dir, name), Name: name, Cloud: isCloudOnly(fi), Mtime: fi.ModTime().UnixMilli()})
	}
	if len(files) > orgMaxItems {
		return nil, nil, 0, badRequest("This folder has too many items to tidy at once (max. %d)", orgMaxItems)
	}
	sort.Slice(files, func(i, j int) bool { return foldName(files[i].Name) < foldName(files[j].Name) })
	return files, existing, kept, nil
}

// tidyDirSegs are the folded names of the folders on the way to dir: a
// topic named like one of them says nothing about how to split dir.
func tidyDirSegs(dir string) map[string]bool {
	segs := map[string]bool{}
	for _, s := range strings.Split(dir, string(filepath.Separator)) {
		if s != "" {
			segs[foldName(s)] = true
		}
	}
	return segs
}

// tidyGroups proposes the folders for files (the folder plan of Tidy).
func (a *API) tidyGroups(plan TidyPlan, files []TidyItem, existing map[string]string) TidyPlan {
	dir, by := plan.Path, plan.By
	groups := map[string]*TidyGroup{}
	var order []string
	add := func(folder, reason, topic string, it TidyItem) {
		k := foldName(folder)
		g := groups[k]
		if g == nil {
			if real, ok := existing[k]; ok {
				folder = real
			}
			g = &TidyGroup{Folder: folder, Reason: reason, Topic: topic, Exists: existing[k] != ""}
			groups[k] = g
			order = append(order, k)
		}
		g.Items = append(g.Items, it)
	}
	taken := make([]bool, len(files))

	// topics: what Strom Mind already knows about the files (never for a
	// folder set to Off: Strom Mind holds nothing about it)
	if by == "auto" || by == "topic" {
		off := a.orgOff()
		if m := a.Mind(); m != nil && !off(dir) {
			plan.Topics = true
			paths := make([]string, len(files))
			for i, f := range files {
				paths[i] = f.Path
			}
			topics := m.FileTopics(paths)
			segs := tidyDirSegs(dir)
			type cand struct {
				ref   mind.TopicRef
				files []int
			}
			cands := map[string]*cand{}
			for i, f := range files {
				for _, t := range topics[f.Path] {
					if segs[foldName(t.Name)] || orgFolderName(t.Name) == "" {
						continue // the folder's own name, or no usable name
					}
					c := cands[t.ID]
					if c == nil {
						c = &cand{ref: t}
						cands[t.ID] = c
					}
					c.files = append(c.files, i)
				}
			}
			list := make([]*cand, 0, len(cands))
			for _, c := range cands {
				// a topic every file shares says nothing about how to split them
				if len(c.files) >= orgMinTopic && len(c.files) < len(files) {
					list = append(list, c)
				}
			}
			// entities first (a customer or project is a better folder than a
			// lexical cluster), then the larger topic, then the name
			sort.Slice(list, func(i, j int) bool {
				if (list[i].ref.Kind == mind.KindEntity) != (list[j].ref.Kind == mind.KindEntity) {
					return list[i].ref.Kind == mind.KindEntity
				}
				if len(list[i].files) != len(list[j].files) {
					return len(list[i].files) > len(list[j].files)
				}
				return list[i].ref.Name < list[j].ref.Name
			})
			for _, c := range list {
				var free []int
				for _, i := range c.files {
					if !taken[i] {
						free = append(free, i)
					}
				}
				if len(free) < orgMinTopic {
					continue
				}
				for _, i := range free {
					taken[i] = true
					add(orgFolderName(c.ref.Name), "topic", c.ref.ID, files[i])
				}
			}
		}
	}
	// kinds and years: from the name and the date alone
	if by == "auto" || by == "kind" {
		byKind := map[string][]int{}
		var kinds []string
		for i, f := range files {
			if taken[i] {
				continue
			}
			if k := tidyKind(f.Name); k != "" {
				if byKind[k] == nil {
					kinds = append(kinds, k)
				}
				byKind[k] = append(byKind[k], i)
			}
		}
		for _, k := range kinds {
			if by == "auto" && len(byKind[k]) < orgMinKind && existing[foldName(k)] == "" {
				continue
			}
			for _, i := range byKind[k] {
				taken[i] = true
				add(k, "kind", "", files[i])
			}
		}
	}
	if by == "year" {
		for i, f := range files {
			taken[i] = true
			add(strconv.Itoa(time.UnixMilli(f.Mtime).Year()), "year", "", f)
		}
	}
	for i, f := range files {
		if !taken[i] {
			plan.Stays = append(plan.Stays, f)
		}
	}
	for _, k := range order {
		plan.Groups = append(plan.Groups, *groups[k])
	}
	sort.SliceStable(plan.Groups, func(i, j int) bool {
		ri, rj := tidyReasonRank(plan.Groups[i].Reason), tidyReasonRank(plan.Groups[j].Reason)
		if ri != rj {
			return ri < rj
		}
		return foldName(plan.Groups[i].Folder) < foldName(plan.Groups[j].Folder)
	})
	return plan
}

func tidyReasonRank(r string) int {
	switch r {
	case "topic":
		return 0
	case "kind":
		return 1
	}
	return 2
}

func (a *API) orgTidyApply(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path  string `json:"path"`
		Moves []struct {
			Source string `json:"source"`
			Folder string `json:"folder"`
		} `json:"moves"`
		Tags []tidyTagReq `json:"tags"`
	}
	if err := decodeBulk(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	dir, err := a.tidyDir(req.Path)
	if err == nil {
		err = a.tidyCloudGuard(r, dir)
	}
	if err != nil {
		fail(w, err)
		return
	}
	if len(req.Moves) == 0 && len(req.Tags) == 0 {
		fail(w, badRequest("Nothing to move or tag"))
		return
	}
	if len(req.Moves) > orgMaxItems || len(req.Tags) > orgMaxItems {
		fail(w, badRequest("Too many items (max. %d)", orgMaxItems))
		return
	}
	spec := &orgSpec{}
	// the tags first: they are written before anything moves (and go with
	// the file when it moves), and undone after the moves are undone
	if spec.tags, spec.listTags, err = a.tidyTagSteps(dir, req.Tags); err != nil {
		fail(w, err)
		return
	}
	seenDir := map[string]string{} // folded folder name → its path
	seenSrc := map[string]bool{}
	for _, mv := range req.Moves {
		src, err := a.tidySource(dir, mv.Source, seenSrc)
		if err != nil {
			fail(w, err)
			return
		}
		name := filepath.Base(src)
		folder := strings.TrimSpace(mv.Folder)
		if orgFolderName(folder) != folder || folder == "" {
			fail(w, badRequest("Invalid folder name: %s", mv.Folder))
			return
		}
		k := foldName(folder)
		target, ok := seenDir[k]
		if !ok {
			target = filepath.Join(dir, folder)
			// a folder of that name (in any case) is used as it is
			if des, err := os.ReadDir(dir); err == nil {
				for _, de := range des {
					if foldName(de.Name()) == k {
						target = filepath.Join(dir, de.Name())
						break
					}
				}
			}
			if fi, err := os.Lstat(target); err == nil {
				if !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
					fail(w, conflict("“%s” exists and is not a folder", filepath.Base(target)))
					return
				}
			} else {
				spec.dirs = append(spec.dirs, target)
			}
			seenDir[k] = target
		}
		if foldName(name) == foldName(filepath.Base(target)) {
			fail(w, badRequest("“%s” can't go into a folder of its own name", name))
			return
		}
		spec.steps = append(spec.steps, orgStep{src: src, dir: target, mode: "move"})
	}
	// leave guard: tags written onto synced files travel with them, and so
	// do the names of the folders Tidy creates in a synced folder (they come
	// from topics, people and projects). One question for both; folders that
	// are there already are no new names.
	if !leaveConfirmed(r) {
		var tagged []string
		for _, st := range spec.tags {
			tagged = append(tagged, st.path)
		}
		var names *LeaveInfo
		if !a.leaveAllowed(dir) {
			names = a.leaveInfoContent(len(spec.dirs), dir, leaveNames)
		}
		if li := tidyLeave(a.leaveInPlacePending(tagged, 0, leaveTags), names); li != nil {
			fail(w, &leaveError{info: *li, agent: !leaveCanConfirm(r)})
			return
		}
	}
	label, title := "Tidy “"+filepath.Base(dir)+"”", "Tidying “"+filepath.Base(dir)+"”"
	switch {
	case len(spec.tags) > 0 && len(spec.steps) > 0:
		label, title = "Tidy and tag “"+filepath.Base(dir)+"”", "Tidying and tagging “"+filepath.Base(dir)+"”"
	case len(spec.tags) > 0:
		label, title = "Tag the files in “"+filepath.Base(dir)+"”", "Tagging the files in “"+filepath.Base(dir)+"”"
	}
	spec.label, spec.dir = label, dir
	j := a.startOrganize(spec, title, dir)
	writeJSON(w, http.StatusAccepted, map[string]any{"id": j.id, "job": j.view()})
}

// tidySource checks one item of a Tidy apply: it lies directly in dir, is
// named once, and is a loose file or a package (folders, links and hidden
// items stay).
func (a *API) tidySource(dir, raw string, seen map[string]bool) (string, error) {
	src, err := a.cleanPath(raw)
	if err != nil {
		return "", err
	}
	// only what lies directly in the folder, only into a folder directly in it
	if filepath.Dir(src) != dir || seen[src] {
		return "", badRequest("Only items in “%s” can be tidied: %s", filepath.Base(dir), src)
	}
	seen[src] = true
	fi, err := os.Lstat(src)
	if err != nil {
		return "", err
	}
	name := filepath.Base(src)
	if strings.HasPrefix(name, ".") || (fi.IsDir() && !isPackageName(name)) || (!fi.Mode().IsRegular() && !fi.IsDir()) {
		return "", badRequest("“%s” is not moved or tagged by Tidy Folder (folders, links and hidden items stay)", name)
	}
	return src, nil
}

// ---------------------------------------------------------------- topics as Finder tags

func (a *API) orgTag(w http.ResponseWriter, r *http.Request) {
	var req struct {
		orgSource
		Tag    string `json:"tag"`
		Color  string `json:"color"`
		DryRun bool   `json:"dryRun"`
	}
	if err := decodeBulk(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	paths, name, err := a.orgResolve(req.orgSource)
	if err != nil {
		fail(w, err)
		return
	}
	tag := strings.TrimSpace(req.Tag)
	if tag == "" {
		tag = strings.TrimSpace(name)
	}
	if tag == "" || len(tag) > 255 || strings.ContainsAny(tag, "\x00\n\r") {
		fail(w, badRequest("Invalid tag name"))
		return
	}
	color := req.Color
	if color == "" {
		color = "none"
	}
	if finder.NormalizeTag(finder.Tag{Name: tag, Color: color}).Color != color {
		fail(w, badRequest("Invalid tag colour: %s", req.Color))
		return
	}
	type file struct {
		Path string `json:"path"`
		Name string `json:"name"`
		Has  bool   `json:"has"`
	}
	files := []file{}
	errs := map[string]string{}
	for _, p := range paths {
		fi, err := os.Lstat(p)
		if err != nil || isVirtualPath(p) {
			continue
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			continue // a link's tags are not the file's
		}
		if len(files) >= orgMaxTagFiles {
			break
		}
		f := file{Path: p, Name: filepath.Base(p)}
		if tags, err := finder.ReadTags(p); err == nil { // an extended attribute: the contents are not read
			for _, t := range tags {
				f.Has = f.Has || strings.EqualFold(t.Name, tag)
			}
		}
		files = append(files, f)
	}
	add := 0
	for _, f := range files {
		if !f.Has {
			add++
		}
	}
	// leave guard: the tag name goes with the files that are synced
	var tagged []string
	for _, f := range files {
		if !f.Has {
			tagged = append(tagged, f.Path)
		}
	}
	li := a.leaveInfoInPlace(tagged, leaveTags)
	if req.DryRun {
		out := map[string]any{"tag": tag, "color": color, "files": files, "add": add, "name": name}
		if li != nil {
			out["leave"], out["leaveText"], out["leaveAllowed"] = li, li.Text(), a.leaveAllowed(li.Dest)
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	if err := a.leaveDecideInPlace(r, tagged, len(files), leaveTags); err != nil {
		fail(w, err)
		return
	}
	var edits []tagEdit
	var dirs []string
	want := []finder.Tag{{Name: tag, Color: color}}
	for i := range files {
		f := &files[i]
		if f.Has {
			continue // already tagged: left exactly as it is (its colour too)
		}
		if r.Context().Err() != nil {
			break
		}
		before, after, err := finder.UpdateTags(f.Path, want, nil)
		if err != nil {
			errs[f.Path] = tagErr(err)
			continue
		}
		if !finder.TagsEqual(before, after) {
			edits = append(edits, newTagEdit(f.Path, before, after))
			dirs = append(dirs, filepath.Dir(f.Path))
		}
		f.Has = true
	}
	if len(edits) > 0 {
		a.recordTagUndo(tagEditLabel(want, nil, edits), edits)
	}
	a.NotifyChanged(dirs...)
	resp := map[string]any{"tag": tag, "color": color, "files": files, "add": len(edits), "name": name}
	if len(errs) > 0 {
		resp["errors"] = errs
	}
	writeJSON(w, http.StatusOK, resp)
}
