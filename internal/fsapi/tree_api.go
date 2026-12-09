package fsapi

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"strom/internal/ai"
	"strom/internal/appdirs"
	"strom/internal/finder"
	"strom/internal/mind"
	"strom/internal/platform"
)

// The tree view (Tree and Net): GET /api/tree/data returns the files the tree
// shows, POST /api/tree/learned keeps what the tree learned from use.
//
// It needs no model. The files are the most recently changed ones in the
// folders Strom Mind watches (or Documents, Desktop and Downloads). A branch is
// the first folder below such a place, labels are Finder tags, and "used" is
// what the system recorded as the last use. Nothing set to Off is read, and
// nothing learned about it is kept or sent (see treeOff).
// What the tree learns (opens, favorites, files opened together) is kept in
// the app's data folder as tree-learned.json (0600), keyed by path, and
// nowhere else.

const (
	treeUseFiles   = 500 // of these, the newest are asked for their "last used" date
	treeMaxScan    = 60000
	treeMaxDepth   = 5
	treeMaxTopics  = 11
	treeMaxPlaces  = 6
	treeScanBudget = 3 * time.Second
	treeLearnedMax = 1 << 20
	treeMaxTimes   = 30  // opens remembered per file
	treeMaxSlots   = 400 // branches whose place on the map is remembered, per way of branching
)

// treeMaxFiles is how many files the tree gets: as many as it draws at once.
// (A variable only so that a test can try the limit with a handful of files.)
var treeMaxFiles = 1500

type treePlace struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Root  string `json:"root"`
	Cloud bool   `json:"cloud"`
}

type treeFile struct {
	ID      int      `json:"id"`
	Name    string   `json:"name"`
	Ext     string   `json:"ext"`
	Kind    string   `json:"kind"`
	Size    int64    `json:"size"`
	Changed int64    `json:"changed"`
	Rel     float64  `json:"rel"`
	Topic   int      `json:"topic"`
	Place   int      `json:"place"`
	Path    string   `json:"path"`
	Full    string   `json:"full"`
	Labels  []string `json:"labels"`
	People  []string `json:"people"`
	Uses    []int64  `json:"uses"`
	Fav     bool     `json:"fav"`
	// Storage: where the file's data lives ("synced", "online", "network",
	// "external"; omitted on this Mac's disk), as Entry.Storage.
	Storage string `json:"storage,omitempty"`
}

var treeKinds = map[string]string{
	"docx": "doc", "doc": "doc", "md": "doc", "txt": "doc", "rtf": "doc", "pages": "doc", "odt": "doc",
	"xlsx": "sheet", "xls": "sheet", "xlsm": "sheet", "csv": "sheet", "numbers": "sheet", "ods": "sheet",
	"pdf":  "pdf",
	"pptx": "deck", "ppt": "deck", "key": "deck", "odp": "deck",
}

// folders that are one thing to the user, or never theirs
var treeSkipExt = map[string]bool{".app": true, ".bundle": true, ".framework": true, ".photoslibrary": true, ".musiclibrary": true,
	".xcodeproj": true, ".xcworkspace": true, ".lproj": true, ".pkg": true, ".plugin": true, ".git": true}
var treeSkipName = map[string]bool{"node_modules": true, "Library": true, "vendor": true, "__pycache__": true, "build": true, "dist": true}

// ExperimentalBuild is "1" in a build made with STROM_EXPERIMENTAL=1 (set by
// the linker, see scripts/build-mac.sh). Only such a build has language
// models, agents (MCP) and the Pilot (camera); main.go switches models and
// agents off otherwise (ai.ModelsAllowed).
var ExperimentalBuild = ""

// Experimental reports whether the experimental features are in this build.
func Experimental() bool { return ExperimentalBuild == "1" }

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		get("/api/tree/data", a.treeData)
		post("/api/tree/learned", a.treeLearnedSave)
	})
}

func (a *API) treeLearnedPath() string {
	return filepath.Join(a.Dirs().AppSupport, "tree-learned.json")
}

// treeOff reports whether p is Off: a folder set to Off, anything inside
// one, or a file set to Off by itself. The tree reads nothing that is Off and
// keeps nothing it learned about it (PRIVACY.md › Tree). It asks the privacy
// settings, not Strom Mind, so that this holds while Strom Mind is not
// running too; settings that can't be read make every path Off.
func (a *API) treeOff() func(string) bool {
	pv := a.aiService().Privacy
	return func(p string) bool { return treeLevelOff(pv, p) }
}

// treeDropWait is how long setting a folder to Off waits for the tree's
// learned data to be cleaned before it answers (a variable for tests).
var treeDropWait = 2 * time.Second

// treeLevelOff asks the privacy level of one path (tests replace it to act
// as a path on a share that does not answer).
var treeLevelOff = func(pv *ai.Privacy, p string) bool { return pv.Level(p) == ai.LevelOff }

// treeRoots returns the places the tree reads: the folders Strom Mind
// watches (or, outside the app, Documents, Desktop and Downloads) that exist
// and are not Off. A place inside an Off folder is Off too. chosen reports
// whether there is any such folder, Off or not (none: the tree offers the
// chooser).
func (a *API) treeRoots(off func(string) bool) (out []string, chosen bool) {
	home := a.diagHome()
	var roots []string
	if m := a.Mind(); m != nil {
		roots = append(roots, m.Roots()...)
	}
	if len(roots) == 0 && !a.opts.PickFolders { // the app never falls back: no folder is read before the owner chose
		for _, n := range []string{"Documents", "Desktop", "Downloads"} {
			roots = append(roots, filepath.Join(home, n))
		}
	}
	for _, r := range roots {
		if fi, err := os.Stat(r); err == nil && fi.IsDir() {
			chosen = true
			if r = filepath.Clean(r); len(out) < treeMaxPlaces && !off(r) {
				out = append(out, r)
			}
		}
	}
	return out, chosen
}

// treeSet is what the tree shows: its places, branches and files.
type treeSet struct {
	places  []treePlace
	topics  []map[string]any
	files   []treeFile
	total   int
	partial bool
	chosen  bool
	off     func(string) bool
}

func (a *API) treeData(w http.ResponseWriter, r *http.Request) {
	ts := a.treeCollect(r.Context(), true)
	// what was learned about files that are Off now is never sent (it is
	// dropped from the file when a folder is set to Off, but a folder can
	// also become Off by being moved into one)
	var learned json.RawMessage
	if data, err := os.ReadFile(a.treeLearnedPath()); err == nil {
		var l treeLearned
		if json.Unmarshal(data, &l) == nil {
			l.drop(ts.off)
			learned, _ = json.Marshal(l)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"today": time.Now().UnixMilli(), "places": ts.places, "topics": ts.topics, "files": ts.files,
		"total": ts.total, "partial": ts.partial, "learned": learned,
		// choose: no folder has been chosen yet, so nothing was read (the tree offers the chooser)
		"choose": a.opts.PickFolders && !ts.chosen})
}

// treeCollect reads the files the tree shows. withUse asks the system for
// the "last used" dates of the newest files (the tree draws them; a Smart
// Folder made from the tree does not need them).
func (a *API) treeCollect(ctx context.Context, withUse bool) treeSet {
	home := a.diagHome()
	m := a.Mind()
	off := a.treeOff()
	roots, chosen := a.treeRoots(off)
	type found struct {
		path, top string
		place     int
		size, mod int64
		dataless  bool
	}
	var all []found
	deadline := time.Now().Add(treeScanBudget)
	scanned, partial := 0, false
	for pi, root := range roots {
		filepath.WalkDir(root, func(p string, de fs.DirEntry, err error) error {
			if err != nil {
				if de != nil && de.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			scanned++
			if scanned > treeMaxScan || (scanned%256 == 0 && time.Now().After(deadline)) || ctx.Err() != nil {
				partial = true
				return filepath.SkipAll
			}
			name := de.Name()
			if p == root {
				return nil
			}
			rel, _ := filepath.Rel(root, p)
			parts := strings.Split(rel, string(filepath.Separator))
			if de.IsDir() {
				if strings.HasPrefix(name, ".") || treeSkipName[name] || treeSkipExt[strings.ToLower(filepath.Ext(name))] || len(parts) >= treeMaxDepth || off(p) {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "~$") || !de.Type().IsRegular() || off(p) {
				return nil
			}
			fi, err := de.Info()
			if err != nil {
				return nil
			}
			top := ""
			if len(parts) > 1 {
				top = parts[0]
			}
			all = append(all, found{p, top, pi, fi.Size(), fi.ModTime().UnixMilli(), platform.IsDataless(fi)})
			return nil
		})
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].mod != all[j].mod {
			return all[i].mod > all[j].mod
		}
		return all[i].path < all[j].path
	})
	total := len(all)
	if len(all) > treeMaxFiles {
		all = all[:treeMaxFiles]
	}

	// branches: the first folder below a place; the smallest ones share
	// "Other". A branch never mixes locations (DESIGN §19.21): the folder
	// "Project Alpha" on this Mac and the one in a cloud are two branches,
	// the second named with its cloud and marked ("location").
	locs := map[string]mind.Location{} // by folder
	locOf := func(p string) mind.Location {
		d := filepath.Dir(p)
		l, ok := locs[d]
		if !ok {
			l = a.mindLocality(d)
			locs[d] = l
		}
		return l
	}
	type branch struct {
		top string
		loc mind.Location
	}
	bkey := func(top string, l mind.Location) string { return top + "\x00" + l.Key() }
	count := map[string]int{}
	branches := map[string]branch{}
	for _, f := range all {
		l := locOf(f.path)
		k := bkey(f.top, l)
		count[k]++
		branches[k] = branch{f.top, l}
	}
	names := make([]string, 0, len(count))
	for k, b := range branches {
		if b.top != "" {
			names = append(names, k)
		}
	}
	sort.Slice(names, func(i, j int) bool {
		if count[names[i]] != count[names[j]] {
			return count[names[i]] > count[names[j]]
		}
		return names[i] < names[j]
	})
	topicOf := map[string]int{}
	var topics []map[string]any
	addTopic := func(name string, l mind.Location) int {
		t := map[string]any{"id": len(topics), "name": treeBranchName(name, l)}
		if l.Key() != "" {
			t["location"] = mind.LocInfo{Kind: l.Kind, Label: l.Label}
		}
		topics = append(topics, t)
		return len(topics) - 1
	}
	for i, k := range names {
		if i >= treeMaxTopics {
			break
		}
		topicOf[k] = addTopic(branches[k].top, branches[k].loc)
	}
	loose, other := map[string]int{}, map[string]int{} // per location

	// "last used" is asked of the system for the newest files only: it costs one helper run per 50 files,
	// and the tree must open quickly. Older files still show what was opened in the tree itself.
	paths := make([]string, min(len(all), treeUseFiles))
	for i := range paths {
		paths[i] = all[i].path
	}
	var use map[string]int64
	if m != nil && withUse && !a.actTestMode() {
		ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
		use = map[string]int64{}
		for p, fm := range m.FileUse(ctx, paths) {
			if !fm.LastUsed.IsZero() {
				use[p] = fm.LastUsed.UnixMilli()
			}
		}
		cancel()
	}

	places := make([]treePlace, len(roots))
	for i, r := range roots {
		places[i] = treePlace{ID: "p" + string(rune('0'+i)), Name: filepath.Base(r), Root: diagClean(home, r),
			Cloud: strings.Contains(r, "/Library/CloudStorage/") || strings.Contains(r, "/Mobile Documents/")}
	}
	files := make([]treeFile, 0, len(all))
	sc := a.newStorageClassifier()
	for i, f := range all {
		l := locOf(f.path)
		ti, ok := topicOf[bkey(f.top, l)]
		if !ok {
			shared, name := other, "Other folders"
			if f.top == "" {
				shared, name = loose, "Loose files"
			}
			if ti, ok = shared[l.Key()]; !ok {
				ti = addTopic(name, l)
				shared[l.Key()] = ti
			}
		}
		base := filepath.Base(f.path)
		ext := strings.TrimPrefix(filepath.Ext(base), ".")
		name := strings.TrimSuffix(base, filepath.Ext(base))
		if name == "" {
			name, ext = base, ""
		}
		kind := treeKinds[strings.ToLower(ext)]
		if kind == "" {
			kind = "other"
		}
		rel := 1.0
		if len(all) > 1 {
			rel = 1 - 0.7*float64(i)/float64(len(all)-1)
		}
		labels := []string{}
		if tags, err := finder.ReadTags(f.path); err == nil {
			for _, t := range tags {
				labels = append(labels, t.Name)
			}
		}
		uses := []int64{}
		if t, ok := use[f.path]; ok {
			uses = append(uses, t)
		}
		files = append(files, treeFile{ID: i, Name: name, Ext: ext, Kind: kind, Size: f.size, Changed: f.mod, Rel: float64(int(rel*100)) / 100,
			Topic: ti, Place: f.place, Path: diagClean(home, filepath.Dir(f.path)), Full: f.path, Labels: labels, People: []string{}, Uses: uses})
		files[len(files)-1].Storage, _ = sc.classify(f.path, f.dataless, false)
	}
	return treeSet{places: places, topics: topics, files: files, total: total, partial: partial, chosen: chosen, off: off}
}

// treeBranchName names a branch: the folder, and for a branch that is not on
// this Mac the cloud or share it is in ("Project Alpha (OneDrive – ExampleOrg)").
func treeBranchName(name string, l mind.Location) string {
	if l.Key() == "" {
		return name
	}
	if l.Label == "" {
		return name + " (" + map[string]string{mind.LocCloud: "cloud", mind.LocNetwork: "network"}[l.Kind] + ")"
	}
	return name + " (" + l.Label + ")"
}

// treeSlot is the place a branch keeps on the map: which lane, where on the
// trunk it leaves, and its main limb.
type treeSlot struct {
	I    int     `json:"i"`
	Tb   float64 `json:"tb"`
	Main int     `json:"main"`
}

// treeLearned is what the tree keeps between visits, keyed by path (pairs of
// paths are "a\nb"): how often and when files were opened in the tree,
// favorites, files opened together, links the owner marked as wrong, files
// whose history the owner asked to forget, and the map (slots) that makes a
// branch stay where it is.
type treeLearned struct {
	Uses   map[string]int                 `json:"uses"`
	Fav    map[string]bool                `json:"fav"`
	Links  map[string]int                 `json:"links"`
	Unlink map[string]bool                `json:"unlink,omitempty"`
	Wiped  map[string]bool                `json:"wiped,omitempty"`
	Times  map[string][]int64             `json:"times,omitempty"`
	Slots  map[string]map[string]treeSlot `json:"slots,omitempty"`
}

func (l *treeLearned) empty() bool {
	return len(l.Uses) == 0 && len(l.Fav) == 0 && len(l.Links) == 0 && len(l.Unlink) == 0 && len(l.Wiped) == 0 && len(l.Times) == 0 && len(l.Slots) == 0
}

// drop removes what was learned about the paths gone selects (opens,
// favorites, files opened together, corrections) and reports whether
// anything went. The places of branches stay: they name no file.
func (l *treeLearned) drop(gone func(string) bool) bool {
	pair := func(k string) bool {
		a, b, _ := strings.Cut(k, "\n")
		return gone(a) || gone(b)
	}
	changed := false
	for k := range l.Uses {
		if gone(k) {
			delete(l.Uses, k)
			changed = true
		}
	}
	for k := range l.Fav {
		if gone(k) {
			delete(l.Fav, k)
			changed = true
		}
	}
	for k := range l.Wiped {
		if gone(k) {
			delete(l.Wiped, k)
			changed = true
		}
	}
	for k := range l.Times {
		if gone(k) {
			delete(l.Times, k)
			changed = true
		}
	}
	for k := range l.Links {
		if pair(k) {
			delete(l.Links, k)
			changed = true
		}
	}
	for k := range l.Unlink {
		if pair(k) {
			delete(l.Unlink, k)
			changed = true
		}
	}
	return changed
}

// clean drops what cannot be meant: times in the future or before 2000, more
// opens per file than the tree uses, more branches than a tree can have.
func (l *treeLearned) clean(now time.Time) {
	lo, hi := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli(), now.Add(24*time.Hour).UnixMilli()
	for p, ts := range l.Times {
		keep := ts[:0]
		for _, t := range ts {
			if t >= lo && t <= hi && len(keep) < treeMaxTimes {
				keep = append(keep, t)
			}
		}
		if len(keep) == 0 {
			delete(l.Times, p)
		} else {
			l.Times[p] = keep
		}
	}
	for cat, m := range l.Slots {
		if cat != "folder" && cat != "label" && cat != "kind" {
			delete(l.Slots, cat)
			continue
		}
		for name, sl := range m {
			if len(m) > treeMaxSlots || sl.I < 0 || sl.I > 4*treeMaxSlots || sl.Tb < 0 || sl.Tb > 1 || sl.Main < 0 || sl.Main > treeMaxPlaces || len(name) > 255 {
				delete(m, name)
			}
		}
		if len(m) == 0 {
			delete(l.Slots, cat)
		}
	}
}

// treeLearnedMu serialises the writers of tree-learned.json (a save from
// the tree, "Forget this folder", a folder set to Off), so that none of them
// writes back what another has just removed.
func (a *API) treeLearnedMu() *sync.Mutex {
	return a.State("tree-learned", func() any { return &sync.Mutex{} }).(*sync.Mutex)
}

// treeLearnedGen counts the drops from tree-learned.json (treeDrop); it
// changes under treeLearnedMu.
func (a *API) treeLearnedGen() *atomic.Int64 {
	return a.State("tree-learned-gen", func() any { return &atomic.Int64{} }).(*atomic.Int64)
}

// treeLearnedSave keeps what the tree learned (see treeLearned). Sending
// nothing forgets everything and removes the file. Nothing is kept about
// files that are Off: a tree window opened before a folder was set to Off
// still holds what it learned there and sends it back with its next save.
func (a *API) treeLearnedSave(w http.ResponseWriter, r *http.Request) {
	var req treeLearned
	if err := decodeLimit(w, r, &req, treeLearnedMax); err != nil {
		fail(w, err)
		return
	}
	req.clean(time.Now())
	if !req.empty() && a.aiService().Privacy.FailClosed() {
		// every path counts as Off until the privacy settings are restored:
		// keeping only what is left would delete everything the tree learned
		writeErrCode(w, http.StatusServiceUnavailable, CodeUnavailable, "The tree can't keep what it learned while the privacy settings can't be read.")
		return
	}
	// Which paths are Off is asked outside the lock (it can take a
	// file-system call per path). If a folder was set to Off meanwhile
	// (treeDrop ran), it is asked again, so nothing Off is written back.
	mu, gen := a.treeLearnedMu(), a.treeLearnedGen()
	for {
		g := gen.Load()
		req.drop(a.treeOff())
		mu.Lock()
		if gen.Load() == g {
			break
		}
		mu.Unlock()
	}
	defer mu.Unlock()
	p := a.treeLearnedPath()
	if req.empty() {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			writeErr(w, http.StatusInternalServerError, errMessage(err))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	data, err := json.Marshal(req)
	if err == nil {
		if err = appdirs.EnsurePrivateDir(filepath.Dir(p)); err == nil {
			err = appdirs.WriteFileAtomic(p, data)
		}
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not keep what the tree learned: "+errMessage(err))
		return
	}
	os.Chmod(p, 0o600)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// modelsAllowed reports whether this build has language models and agents.
func modelsAllowed() bool { return ai.ModelsAllowed() }
