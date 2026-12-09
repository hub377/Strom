package fsapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/user"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"strom/internal/platform"
	"strom/internal/safego"
)

// treeScanLimit is the max number of entries inspected for hasChildren.
const treeScanLimit = 2000

func (a *API) ping(w http.ResponseWriter, r *http.Request) {
	if a.opts.OnPing != nil {
		a.opts.OnPing()
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---------------------------------------------------------------- places

type place struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Icon    string `json:"icon"`
	Pinned  bool   `json:"pinned,omitempty"`
	Missing bool   `json:"missing,omitempty"`
	// Ejectable marks mounted volumes that /api/eject can unmount (§15.3).
	Ejectable bool `json:"ejectable,omitempty"`
	// Unreachable marks a volume that did not answer in time (A-11).
	Unreachable bool `json:"unreachable,omitempty"`
	// Storage says where the place's data lives (storage.go): "synced",
	// "network", "external"; omitted on this Mac's own disk.
	Storage string `json:"storage,omitempty"`
}

type section struct {
	ID    string  `json:"id"`
	Title string  `json:"title"`
	Items []place `json:"items"`
}

func (a *API) places(w http.ResponseWriter, r *http.Request) {
	home := a.opts.Home
	quick := []place{}
	for _, q := range []place{
		{Name: "Desktop", Path: filepath.Join(home, "Desktop"), Icon: "desktop"},
		{Name: "Downloads", Path: filepath.Join(home, "Downloads"), Icon: "downloads"},
		{Name: "Documents", Path: filepath.Join(home, "Documents"), Icon: "documents"},
		{Name: "Pictures", Path: filepath.Join(home, "Pictures"), Icon: "pictures"},
		{Name: "Music", Path: filepath.Join(home, "Music"), Icon: "music"},
		{Name: "Movies", Path: filepath.Join(home, "Movies"), Icon: "movies"},
		{Name: "Applications", Path: "/Applications", Icon: "apps"},
	} {
		if fi, err := os.Stat(q.Path); err == nil && fi.IsDir() {
			quick = append(quick, q)
		}
	}
	cloudCh := make(chan []place, 1) // listed while the pins are probed
	safego.Detached("places.cloud", func() { cloudCh <- listCloud(r.Context(), home) })
	pins := a.loadPins()
	pinned := make([]place, len(pins))
	var pwg sync.WaitGroup
	for i, pin := range pins {
		pwg.Add(1)
		safego.Detached("places.pin", func() { // a pin on a dead share must not stall the sidebar
			defer pwg.Done()
			fi, err := statBounded(r.Context(), pin.Path, platform.ExecTimeout("volume-probe"))
			pinned[i] = place{Name: pin.Name, Path: pin.Path, Icon: "folder", Pinned: true,
				Missing: err != nil || !fi.IsDir(), Unreachable: err == errVolumeStalled}
		})
	}
	pwg.Wait()
	quick = append(quick, pinned...)
	username := filepath.Base(home)
	if u, err := user.Current(); err == nil && u.Username != "" && u.HomeDir == home {
		username = u.Username
	}
	mac := []place{
		{Name: "Macintosh HD", Path: "/", Icon: "disk"},
		{Name: username, Path: home, Icon: "home"},
	}
	cloud, vols := <-cloudCh, listVolumes(volumesRoot)
	a.markPlaceStorage(quick, cloud, vols)
	writeJSON(w, http.StatusOK, map[string]any{
		"home": home,
		"sections": []section{
			{"quick", "Quick access", quick},
			{"cloud", "Cloud", cloud}, // iCloud Drive + ~/Library/CloudStorage
			{"mac", "This Mac", mac},
			{"volumes", "Volumes", vols},
		},
	})
}

// listVolumes lists mounted volumes, skipping the symlink to "/" (the boot
// volume) that macOS keeps in /Volumes.
func listVolumes(dir string) []place {
	out := []place{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	var cand []place
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		p := filepath.Join(dir, e.Name())
		if e.Type()&os.ModeSymlink != 0 {
			if t, err := filepath.EvalSymlinks(p); err != nil || t == "/" {
				continue
			}
		}
		cand = append(cand, place{Name: e.Name(), Path: p, Icon: "volume"})
	}
	// Probe every volume at the same time with a short deadline: a dead
	// network share must not stall the sidebar (A-11).
	type probe struct{ ok, dead bool }
	probes := make([]probe, len(cand))
	var wg sync.WaitGroup
	for i := range cand {
		wg.Add(1)
		safego.Detached("places.volume", func() {
			defer wg.Done()
			type r struct{ ok, eject bool }
			v, err := runBounded(context.Background(), platform.ExecTimeout("volume-probe"), func() (r, error) {
				fi, err := os.Stat(cand[i].Path)
				if err != nil || !fi.IsDir() || isHiddenMount(cand[i].Path) {
					return r{}, nil // gone, not a folder, or "nobrowse" (Recovery): Finder hides it too
				}
				return r{true, volumeEjectable(cand[i].Path)}, nil
			})
			switch {
			case err != nil:
				probes[i] = probe{ok: true, dead: true}
			case v.ok:
				probes[i] = probe{ok: true}
				cand[i].Ejectable = v.eject
			}
		})
	}
	wg.Wait()
	for i, c := range cand {
		if !probes[i].ok {
			continue
		}
		c.Unreachable = probes[i].dead
		out = append(out, c)
	}
	return out
}

// ---------------------------------------------------------------- list

func (a *API) list(w http.ResponseWriter, r *http.Request) {
	p, err := a.queryPath(r)
	if err != nil {
		fail(w, err)
		return
	}
	if a.archList(w, r, p) {
		return
	}
	if queryBool(r, "recursive") {
		if err := requireDir(p); err != nil {
			fail(w, err)
			return
		}
		a.branch(w, r, p)
		return
	}
	type listed struct {
		entries []Entry
		err     error
	}
	showHidden := queryBool(r, "hidden")
	lr, terr := boundedFor(a, r.Context(), p, func() (listed, error) {
		if err := requireDir(p); err != nil {
			return listed{}, err
		}
		e, err := listDir(p, showHidden)
		return listed{e, err}, nil
	})
	if terr != nil {
		fail(w, terr)
		return
	}
	entries, err := lr.entries, lr.err
	if err != nil && len(entries) == 0 {
		fail(w, err)
		return
	}
	var parent any
	if p != "/" {
		parent = filepath.Dir(p)
	}
	a.markCloud(entries)
	if queryBool(r, "visit") && !IsMCPRequest(r) {
		// a user navigation (the UI sends visit=1, never on refreshes):
		// learned working folders, §19.18 — debounced per folder in Mind
		if m := a.existingMind(); m != nil {
			m.ObserveVisit(p)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": p, "parent": parent, "entries": entries, "stored": a.storedOf(p, false)})
}

// listDir returns the sorted entries of dir. It uses one getdents pass and
// DirEntry.Info (a single lstat per entry); only symlinks get an extra stat.
// Partial results are returned together with an error if reading stops
// midway.
func listDir(dir string, showHidden bool) ([]Entry, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	des, err := f.ReadDir(-1)
	f.Close()
	out := make([]Entry, 0, len(des))
	kindCache := map[string]string{}
	prefix := dir
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	for _, de := range des {
		name := de.Name()
		hidden := strings.HasPrefix(name, ".")
		if hidden && !showHidden {
			continue
		}
		e := Entry{Name: name, Path: prefix + name, Hidden: hidden, Ext: extOf(name)}
		info, ierr := de.Info()
		if ierr == nil && info.Mode()&os.ModeSymlink != 0 {
			e.IsSymlink = true
			if ti, serr := os.Stat(e.Path); serr == nil {
				info = ti
			}
		}
		if ierr != nil {
			e.Kind = kindFor(e.Ext, false, false)
		} else {
			e.Mtime = info.ModTime().UnixMilli()
			if platform.IsDataless(info) {
				e.Cloud = cloudNotDownloaded
			}
			if info.IsDir() {
				if isPackageName(name) {
					e.IsPackage = true
				} else {
					e.IsDir = true
					e.Ext = ""
				}
			} else if info.Mode()&os.ModeSymlink == 0 {
				e.Size = info.Size()
				e.Archive = isArchiveEntry(name, e.Ext)
			}
			if e.IsDir {
				e.Kind = kindFolder
			} else {
				key := e.Ext
				if e.IsPackage {
					key = "\x00pkg:" + e.Ext
				}
				k, ok := kindCache[key]
				if !ok {
					k = kindFor(e.Ext, false, e.IsPackage)
					kindCache[key] = k
				}
				e.Kind = k
			}
		}
		out = append(out, e)
	}
	sortEntries(out)
	return out, err
}

// entrySorter sorts entries folders-first, then case-insensitively by
// name, with the lowercase keys computed once.
type entrySorter struct {
	es    []Entry
	lower []string
}

func (s *entrySorter) Len() int { return len(s.es) }
func (s *entrySorter) Swap(i, j int) {
	s.es[i], s.es[j] = s.es[j], s.es[i]
	s.lower[i], s.lower[j] = s.lower[j], s.lower[i]
}
func (s *entrySorter) Less(i, j int) bool {
	a, b := &s.es[i], &s.es[j]
	if a.IsDir != b.IsDir {
		return a.IsDir
	}
	if s.lower[i] != s.lower[j] {
		return s.lower[i] < s.lower[j]
	}
	return a.Name < b.Name
}

func sortEntries(es []Entry) {
	lower := make([]string, len(es))
	for i := range es {
		lower[i] = strings.ToLower(es[i].Name)
	}
	sort.Sort(&entrySorter{es, lower})
}

func lessName(a, b string) bool {
	la, lb := strings.ToLower(a), strings.ToLower(b)
	if la != lb {
		return la < lb
	}
	return a < b
}

// ---------------------------------------------------------------- tree

type treeNode struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	HasChildren bool   `json:"hasChildren"`
}

func (a *API) tree(w http.ResponseWriter, r *http.Request) {
	p, err := a.queryPath(r)
	if err != nil {
		fail(w, err)
		return
	}
	if a.archTree(w, r, p) {
		return
	}
	showHidden := queryBool(r, "hidden")
	// Only the listing itself counts against the volume timeout: a call that
	// does not return in that time means the volume hangs. Finding out which
	// children have subfolders takes a few calls per child, which on a slow
	// but working share adds up past that timeout; it has a budget of its own
	// (markLeaves).
	children, terr := boundedFor(a, r.Context(), p, func() ([]treeNode, error) {
		if err := requireDir(p); err != nil {
			return nil, err
		}
		des, err := os.ReadDir(p)
		if err != nil && len(des) == 0 {
			return nil, err
		}
		children := []treeNode{}
		for _, de := range des {
			if !showHidden && strings.HasPrefix(de.Name(), ".") {
				continue
			}
			if !isNavigableDir(p, de) {
				continue
			}
			children = append(children, treeNode{de.Name(), filepath.Join(p, de.Name()), true})
		}
		return children, nil
	})
	if terr != nil {
		fail(w, terr)
		return
	}
	a.markLeaves(r.Context(), p, children, showHidden)
	sort.SliceStable(children, func(i, j int) bool { return lessName(children[i].Name, children[j].Name) })
	writeJSON(w, http.StatusOK, map[string]any{"path": p, "children": children})
}

// treeChildBudget is how long /api/tree spends finding out which children
// have subfolders (a variable so that tests can shorten it).
var treeChildBudget = 2 * time.Second

// treeSubdirs is hasSubdirs (tests replace it to act as a slow volume).
var treeSubdirs = hasSubdirs

// treeOverruns counts, per volume (or per folder off /Volumes), the subfolder
// checks that are still running after their request gave up on them. While
// one is, a further request does not start another: on a share that stopped
// answering each one would leave a goroutine stuck in a system call.
type treeOverruns struct {
	mu sync.Mutex
	n  map[string]int
}

func (a *API) treeOverruns() *treeOverruns {
	return a.State("treeOverruns", func() any { return &treeOverruns{n: map[string]int{}} }).(*treeOverruns)
}

// treeCheckKey is what a stuck subfolder check holds up: the whole volume
// for a folder on /Volumes, else the folder itself.
func treeCheckKey(dir string) string {
	if root := volumeRootOf(dir); root != "" {
		return root
	}
	return filepath.Clean(dir)
}

// markLeaves sets HasChildren (true until then) of as many children of dir as
// it gets to within treeChildBudget. It works in a goroutine of its own, so a
// volume that stops answering midway does not hold the request. The children
// it does not reach keep true, as a folder too big to scan does: the tree
// finds out when one is expanded. While an earlier check on the same volume
// is still running past its budget, it does not look at all.
func (a *API) markLeaves(ctx context.Context, dir string, children []treeNode, showHidden bool) {
	if len(children) == 0 {
		return
	}
	ov, key := a.treeOverruns(), treeCheckKey(dir)
	ov.mu.Lock()
	busy := ov.n[key] > 0
	ov.mu.Unlock()
	if busy {
		return
	}
	subdirs := treeSubdirs
	paths := make([]string, len(children))
	for i, c := range children {
		paths[i] = c.Path
	}
	has := make([]bool, len(paths))
	var reached atomic.Int64 // has[:reached] is final
	var stop atomic.Bool
	var finished, overran bool // under ov.mu
	done := make(chan struct{})
	safego.Detached("tree.subdirs", func() {
		defer func() {
			ov.mu.Lock()
			finished = true
			if overran {
				if ov.n[key]--; ov.n[key] <= 0 {
					delete(ov.n, key)
				}
			}
			ov.mu.Unlock()
			close(done)
		}()
		for i, p := range paths {
			if stop.Load() {
				return
			}
			has[i] = subdirs(p, showHidden)
			reached.Store(int64(i + 1))
		}
	})
	t := time.NewTimer(treeChildBudget)
	defer t.Stop()
	select {
	case <-done:
	case <-t.C:
	case <-ctx.Done():
	}
	stop.Store(true)
	ov.mu.Lock()
	if !finished {
		overran = true
		ov.n[key]++
	}
	ov.mu.Unlock()
	n := int(reached.Load())
	for i := 0; i < n; i++ {
		children[i].HasChildren = has[i]
	}
}

// hasSubdirs reports whether dir contains at least one non-package
// subdirectory. After treeScanLimit entries without a hit it assumes true.
func hasSubdirs(dir string, showHidden bool) bool {
	f, err := os.Open(dir)
	if err != nil {
		return false
	}
	defer f.Close()
	scanned := 0
	for scanned < treeScanLimit {
		batch, err := f.ReadDir(256)
		for _, de := range batch {
			scanned++
			if !showHidden && strings.HasPrefix(de.Name(), ".") {
				continue
			}
			if isNavigableDir(dir, de) {
				return true
			}
		}
		if err != nil || len(batch) == 0 {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------- search

func (a *API) search(w http.ResponseWriter, r *http.Request) {
	p, err := a.queryPath(r)
	if err != nil {
		fail(w, err)
		return
	}
	q := r.URL.Query().Get("q")
	if strings.TrimSpace(q) == "" {
		fail(w, badRequest("Search text is missing"))
		return
	}
	limit := 500
	if s := r.URL.Query().Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n <= 0 {
			fail(w, badRequest("Invalid limit"))
			return
		}
		limit = min(n, 10000)
	}
	engine, err := searchEngine(r)
	if err != nil {
		fail(w, err)
		return
	}
	content, showHidden := queryBool(r, "content"), queryBool(r, "hidden")
	if content && isVirtualPath(p) {
		fail(w, errContentSpotlight) // archives always walk (names only)
		return
	}
	if a.archSearch(w, r, p, q, showHidden, limit) {
		return
	}
	if err := requireDir(p); err != nil {
		fail(w, err)
		return
	}
	if a.searchSpotlight(w, r, p, q, engine, content, showHidden, limit) {
		return
	}
	res, truncated := searchTree(r, p, foldName(q), showHidden, limit, a.opts.SearchBudget)
	a.markCloud(res)
	writeJSON(w, http.StatusOK, map[string]any{"path": p, "q": q, "entries": res, "truncated": truncated, "engine": engineWalk})
}

// searchTree walks root breadth-first collecting entries whose folded name
// (see foldName) contains q (already folded). It does not follow symlinked directories and does not
// descend into packages.
func searchTree(r *http.Request, root, q string, showHidden bool, limit int, budget time.Duration) ([]Entry, bool) {
	deadline := time.Now().Add(budget)
	out := []Entry{}
	queue := []string{root}
	for len(queue) > 0 {
		dir := queue[0]
		queue = queue[1:]
		if time.Now().After(deadline) || r.Context().Err() != nil {
			return out, true
		}
		f, err := os.Open(dir)
		if err != nil {
			continue
		}
		for {
			batch, err := f.ReadDir(512)
			for _, de := range batch {
				name := de.Name()
				if !showHidden && strings.HasPrefix(name, ".") {
					continue
				}
				if strings.Contains(foldName(name), q) {
					out = append(out, makeEntry(dir, name))
					if len(out) >= limit {
						f.Close()
						return out, true
					}
				}
				if de.IsDir() && !isPackageName(name) {
					queue = append(queue, filepath.Join(dir, name))
				}
			}
			if err != nil || len(batch) == 0 {
				break
			}
			if time.Now().After(deadline) {
				f.Close()
				return out, true
			}
		}
		f.Close()
	}
	return out, false
}

// ---------------------------------------------------------------- create

type createReq struct {
	Path string `json:"path"`
	Name string `json:"name"`
}

func (a *API) mkdir(w http.ResponseWriter, r *http.Request) { a.create(w, r, true) }

func (a *API) newfile(w http.ResponseWriter, r *http.Request) { a.create(w, r, false) }

func (a *API) create(w http.ResponseWriter, r *http.Request, dir bool) {
	var req createReq
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	parent, err := a.cleanPath(req.Path)
	if err != nil {
		fail(w, err)
		return
	}
	if req.Name == "" {
		if dir {
			req.Name = "New folder"
		} else {
			req.Name = "New text document.txt"
		}
	}
	if err := validName(req.Name); err != nil {
		fail(w, err)
		return
	}
	if err := guardWritable(parent); err != nil {
		fail(w, err)
		return
	}
	if err := requireDir(parent); err != nil {
		fail(w, err)
		return
	}
	created, err := createUnique(parent, req.Name, dir)
	if err != nil {
		fail(w, err)
		return
	}
	a.NotifyChanged(parent)
	a.observeOp("create", []string{created})
	a.recordCreateUndo(created, dir)
	writeJSON(w, http.StatusOK, map[string]string{"path": created})
}

// createUnique creates parent/name (directory or empty file), suffixing
// " 2", " 3", ... on conflicts. Creation is exclusive, so concurrent
// requests never clobber each other.
func createUnique(parent, name string, dir bool) (string, error) {
	for n := 1; n < 10000; n++ {
		p := filepath.Join(parent, numberedName(name, n, dir))
		var err error
		if dir {
			err = os.Mkdir(p, 0o755)
		} else {
			var f *os.File
			f, err = os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
			if err == nil {
				err = f.Close()
			}
		}
		if err == nil {
			return p, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return "", err
		}
	}
	return "", conflict("Couldn't find a free name for %s", name)
}

// ---------------------------------------------------------------- rename

func (a *API) rename(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path    string `json:"path"`
		NewName string `json:"newName"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	p, err := a.cleanPath(req.Path)
	if err != nil {
		fail(w, err)
		return
	}
	if err := validName(req.NewName); err != nil {
		fail(w, err)
		return
	}
	if err := guardWritable(p); err != nil {
		fail(w, err)
		return
	}
	if p == a.opts.Home {
		fail(w, badRequest("The home folder can't be renamed"))
		return
	}
	newPath, err := renameItem(p, req.NewName)
	if err != nil {
		fail(w, err)
		return
	}
	if newPath != p {
		a.NotifyChanged(filepath.Dir(p))
		a.observeOp("rename", []string{newPath})
		a.recordRenameUndo(p, newPath)
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": newPath})
}

func renameItem(p, newName string) (string, error) {
	if p == "/" {
		return "", badRequest("The root folder can't be renamed")
	}
	srcInfo, err := os.Lstat(p)
	if err != nil {
		return "", err
	}
	target := filepath.Join(filepath.Dir(p), newName)
	if target == p {
		return p, nil
	}
	if ti, err := os.Lstat(target); err == nil {
		// The new name can find the item itself: on a case- or
		// normalisation-insensitive volume (APFS, HFS+) "report.txt" finds
		// "Report.txt", and "Café.txt" typed (NFC) finds the NFD "Café.txt"
		// from an old disk. That is a respelling of the same item. A second
		// hard link is the same file under another name, where a rename
		// would do nothing, so with several links only a case change counts.
		if !os.SameFile(srcInfo, ti) || !(singleName(srcInfo) || strings.EqualFold(filepath.Base(p), newName)) {
			return "", errExists("An item named “%s” already exists", newName)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err := renameKeepingOthers(p, target); err != nil {
		return "", err
	}
	return target, nil
}

// singleName reports whether the item fi describes (from Lstat) has only
// one name: a folder, or anything with a single hard link.
func singleName(fi os.FileInfo) bool {
	if fi.IsDir() {
		return true
	}
	_, _, _, nlink, ok := usageStat(fi)
	return ok && nlink == 1
}

// ---------------------------------------------------------------- copy/move/trash

type opResult struct {
	Source  string `json:"source"`
	Target  string `json:"target"`
	Error   string `json:"error,omitempty"`
	Warning string `json:"warning,omitempty"`
}

type transferReq struct {
	Sources []string `json:"sources"`
	Dest    string   `json:"dest"`
}

func (a *API) copy(w http.ResponseWriter, r *http.Request) { a.transfer(w, r, false) }

func (a *API) move(w http.ResponseWriter, r *http.Request) { a.transfer(w, r, true) }

func (a *API) transfer(w http.ResponseWriter, r *http.Request, move bool) {
	var req transferReq
	if err := decodeBulk(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	dest, err := a.cleanPath(req.Dest)
	if err != nil {
		fail(w, err)
		return
	}
	if len(req.Sources) == 0 {
		fail(w, badRequest("No items to transfer"))
		return
	}
	if err := guardWritable(dest); err != nil {
		fail(w, err)
		return
	}
	if err := requireDir(dest); err != nil {
		fail(w, err)
		return
	}
	if err := a.leaveGuard(r, a.cleanPaths(req.Sources), dest, leaveFiles); err != nil {
		fail(w, err) // leave guard: local items into a synced folder or a share
		return
	}
	results := make([]opResult, 0, len(req.Sources))
	var copies []string
	var moves []movePair
	changed := []string{dest}
	for _, s := range req.Sources {
		res := opResult{Source: s}
		src, err := a.cleanPath(s)
		if err == nil {
			res.Source = src
			var rep platform.CopyReport
			var extra string // archive members skipped
			switch {
			case isVirtualPath(src):
				if move {
					err = errReadOnly()
				} else {
					res.Target, extra, err = a.copyArchiveSource(src, dest)
				}
			case move:
				res.Target, rep, err = moveItem(src, dest)
			default:
				res.Target, rep, err = copyItem(src, dest)
			}
			res.Warning = reportText(rep, err)
			if extra != "" {
				res.Warning = strings.TrimPrefix(res.Warning+"; "+extra, "; ")
			}
			if res.Warning != "" && res.Target != "" {
				err = nil // partial success: reported as a warning
			}
		}
		if err != nil {
			res.Error = errMessage(err)
			res.Target = ""
		} else if res.Target != res.Source {
			if move {
				moves = append(moves, movePair{res.Source, res.Target})
				changed = append(changed, filepath.Dir(res.Source))
			} else {
				copies = append(copies, res.Target)
			}
		}
		results = append(results, res)
	}
	if len(copies)+len(moves) > 0 {
		a.NotifyChanged(changed...)
		if move {
			var targets []string
			for _, mv := range moves {
				targets = append(targets, mv.target)
			}
			a.observeOp("move", targets)
		} else {
			a.observeOp("copy", copies)
		}
		if move {
			a.recordMoveUndo(moves)
		} else {
			a.recordCopyUndo(copies)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

// copyArchiveSource extracts an item from inside an archive into dest.
func (a *API) copyArchiveSource(src, dest string) (string, string, error) {
	ix, n, _, err := a.archLookup(src)
	if err != nil {
		return "", "", err
	}
	defer ix.release()
	t, warns, err := ix.copyFromArchiveCtl(n, dest, nil)
	if err != nil {
		return "", "", errArchive(err)
	}
	return t, strings.Join(warns, "; "), nil
}

func (a *API) trash(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Paths []string `json:"paths"`
	}
	if err := decodeBulk(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	if len(req.Paths) == 0 {
		fail(w, badRequest("No items"))
		return
	}
	results := make([]opResult, 0, len(req.Paths))
	var restorable []movePair
	var changed []string
	for _, s := range req.Paths {
		res := opResult{Source: s}
		p, err := a.cleanPath(s)
		if err == nil {
			res.Source = p
			if p == "/" || p == a.opts.Home {
				err = badRequest("This folder can't be moved to the Trash")
			} else if err = guardWritable(p); err == nil {
				if _, err = os.Lstat(p); err == nil {
					var tr platform.TrashResult
					tr, res.Warning, err = a.trashItem(p)
					res.Target = tr.Target
					if err == nil {
						changed = append(changed, filepath.Dir(p))
						if tr.Restorable && tr.Target != "" {
							restorable = append(restorable, movePair{p, tr.Target})
						}
					}
				}
			}
		}
		if err != nil {
			res.Error = errMessage(err)
		}
		results = append(results, res)
	}
	a.NotifyChanged(changed...)
	a.recordTrashUndo(restorable)
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

// ---------------------------------------------------------------- open/reveal/terminal

func (a *API) open(w http.ResponseWriter, r *http.Request) {
	a.platformCall(w, r, "open", false, a.opts.Platform.Open)
}

func (a *API) reveal(w http.ResponseWriter, r *http.Request) {
	a.platformCall(w, r, "reveal", false, a.opts.Platform.Reveal)
}

func (a *API) terminal(w http.ResponseWriter, r *http.Request) {
	a.platformCall(w, r, "terminal", true, a.opts.Platform.Terminal)
}

func (a *API) platformCall(w http.ResponseWriter, r *http.Request, kind string, needDir bool, fn func(string) error) {
	var req struct {
		Path string `json:"path"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	p, err := a.cleanPath(req.Path)
	if err != nil {
		fail(w, err)
		return
	}
	if ref, virtual, verr := parseArchivePath(p); virtual {
		switch {
		case needDir:
			err = errReadOnly()
		case verr != nil:
			err = verr
		case kind == "open":
			_, err = a.archOpen(p)
		default: // reveal: show the archive file itself
			err = fn(ref.Archive)
		}
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	if needDir {
		err = requireDir(p)
	} else {
		_, err = os.Lstat(p)
	}
	if err != nil {
		fail(w, err)
		return
	}
	if err := fn(p); err != nil {
		fail(w, err)
		return
	}
	a.observeOp(kind, []string{p}) // Strom Mind (co-use sessions)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// reportText describes all non-fatal problems of a copy/move.
func reportText(rep platform.CopyReport, err error) string {
	parts := []string{}
	if w := warningText(rep.Special, err); w != "" {
		parts = append(parts, w)
	}
	if w := failedText(rep.Failed); w != "" {
		parts = append(parts, w)
	}
	return strings.Join(parts, "; ")
}

// failedText lists items that couldn't be copied (first three with reason).
func failedText(failed []platform.CopyFailure) string {
	if len(failed) == 0 {
		return ""
	}
	names := make([]string, 0, 4)
	for i, f := range failed {
		if i == 3 {
			names = append(names, "…")
			break
		}
		msg := errMessage(f.Err)
		if i := strings.Index(msg, " — "); i > 0 { // keep it short
			msg = msg[:i]
		}
		names = append(names, filepath.Base(f.Path)+" ("+strings.TrimSuffix(msg, ": "+f.Path)+")")
	}
	return fmt.Sprintf("Couldn't copy %s: %s", plural(len(failed), "item", "items"), strings.Join(names, ", "))
}

// warningText joins non-fatal problems of a copy/move into one message.
func warningText(skipped []string, err error) string {
	var parts []string
	var pe *platform.PartialMoveError
	if errors.As(err, &pe) {
		parts = append(parts, partialMsg(pe))
	}
	if len(skipped) > 0 {
		names := make([]string, 0, 4)
		for i, s := range skipped {
			if i == 3 {
				names = append(names, "…")
				break
			}
			names = append(names, filepath.Base(s))
		}
		parts = append(parts, fmt.Sprintf("Skipped special files (%d): %s", len(skipped), strings.Join(names, ", ")))
	}
	return strings.Join(parts, "; ")
}

// ---------------------------------------------------------------- branch view

const (
	branchDefaultLimit = 20000
	branchMaxLimit     = 100000
)

// branchEntry is an Entry plus its parent folder relative to the listed
// folder ("" = top level).
type branchEntry struct {
	Entry
	Dir string `json:"dir"`
}

func branchLimit(r *http.Request) (int, error) {
	limit := branchDefaultLimit
	if s := r.URL.Query().Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n <= 0 {
			return 0, badRequest("Invalid limit")
		}
		limit = min(n, branchMaxLimit)
	}
	return limit, nil
}

// branch serves /api/list?recursive=1: every non-directory item below p
// (breadth-first), without descending into packages or symlinked folders.
func (a *API) branch(w http.ResponseWriter, r *http.Request, p string) {
	limit, err := branchLimit(r)
	if err != nil {
		fail(w, err)
		return
	}
	showHidden := queryBool(r, "hidden")
	deadline := time.Now().Add(a.opts.SearchBudget)
	out := []branchEntry{}
	truncated := false
	type item struct{ abs, rel string }
	queue := []item{{p, ""}}
	for len(queue) > 0 && !truncated {
		d := queue[0]
		queue = queue[1:]
		if time.Now().After(deadline) || r.Context().Err() != nil {
			truncated = true
			break
		}
		entries, _ := listDir(d.abs, showHidden)
		for _, e := range entries {
			if e.IsDir {
				if !e.IsSymlink {
					queue = append(queue, item{e.Path, path.Join(d.rel, e.Name)})
				}
				continue
			}
			if len(out) >= limit {
				truncated = true
				break
			}
			if e.Cloud == "" && a.inCloudDrive(e.Path) {
				e.Cloud = cloudLocal
			}
			out = append(out, branchEntry{e, d.rel})
		}
	}
	if len(out) > 0 {
		c := a.newStorageClassifier()
		for i := range out {
			e := &out[i].Entry
			e.Storage, _ = c.classify(e.Path, e.Cloud == cloudNotDownloaded, e.IsSymlink)
		}
	}
	var parent any
	if p != "/" {
		parent = filepath.Dir(p)
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": p, "parent": parent, "entries": out,
		"truncated": truncated, "recursive": true})
}

func partialMsg(pe *platform.PartialMoveError) string {
	return "The item was copied, but the original couldn't be removed completely (" + errMessage(pe.Err) + ")"
}
