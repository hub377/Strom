package ai

import (
	"container/list"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"strom/internal/platform"
	"strom/internal/safego"
	"strom/internal/store"
)

// Privacy levels (§19.8).
const (
	LevelOff   = "off"
	LevelLocal = "local"
	LevelCloud = "cloud"
	// DefaultLevel applies where no folder up the tree sets a level.
	DefaultLevel = LevelLocal
)

// levelRank orders levels from most to least restrictive.
func levelRank(l string) int {
	switch l {
	case LevelOff:
		return 0
	case LevelLocal:
		return 1
	case LevelCloud:
		return 2
	}
	return 1
}

// OnPrivacyChange, when non-nil, is called after a successful Set that
// changed the effective level of path (oldLevel/newLevel are "off",
// "local" or "cloud"). It runs outside any Privacy lock; the purge of
// derived data (AD-5) is connected here by the owner of the engine wiring.
var OnPrivacyChange func(path, oldLevel, newLevel string)

// Tunables of the identity evaluator.
const (
	identityTTL    = 5 * time.Second // folder identities and parent-directory results
	parentCacheMax = 2048            // parent directories kept in the LRU
	maxFolderKeys  = 8               // identities remembered per configured folder
)

// A stat of a configured folder on a network share that stopped answering
// can block in the kernel for ever (WP F, A-11). Refreshing the identities
// waits at most privacyStatTimeout for such a folder, keeps the identity it
// had and does not ask it again for privacyStallMemory. Variables so tests
// can shorten them.
var (
	privacyStatTimeout = platform.ExecTimeout("volume-probe")
	privacyStallMemory = 30 * time.Second
)

// fsOps are the file-system calls of the evaluator (injectable for tests).
type fsOps struct {
	stat         func(string) (os.FileInfo, error)
	lstat        func(string) (os.FileInfo, error)
	sameFile     func(a, b os.FileInfo) bool
	evalSymlinks func(string) (string, error)
	now          func() time.Time
	key          func(os.FileInfo) (fileKey, bool) // device + inode, when the platform says
	// stall is what every evaluator of this file system knows about
	// configured folders that do not answer (nil: one of its own).
	stall *stallState
}

// osStall is the hung-folder memory of the process: the engine's
// evaluator and every view built for an agent request share it, so a
// share that stopped answering is asked once, not once per view.
var osStall = newStallState()

func osFS() fsOps {
	return fsOps{stat: os.Stat, lstat: os.Lstat, sameFile: os.SameFile, evalSymlinks: filepath.EvalSymlinks, now: time.Now, key: fileKeyOf, stall: osStall}
}

// stallState: configured folders (clean paths) that did not answer, and
// the checks of them that have not returned yet.
type stallState struct {
	mu       sync.Mutex
	stalled  map[string]time.Time  // configured folder → when its stat did not return
	inflight map[string]*statCall  // configured folder → its stat that has not returned yet
	scoping  map[string]*scopeCall // configured folder → ScopePaths' check of it that has not returned yet
}

func newStallState() *stallState {
	return &stallState{stalled: map[string]time.Time{}, inflight: map[string]*statCall{}, scoping: map[string]*scopeCall{}}
}

// fileKey is a file's identity as numbers (device + inode, what os.SameFile
// compares), so it can be kept in privacy.json and survive a restart.
type fileKey struct {
	Dev uint64 `json:"dev"`
	Ino uint64 `json:"ino"`
}

// folderID is one configured folder with the identity it had when last
// looked at (fi == nil: it does not exist right now).
type folderID struct {
	path  string
	level string
	fi    os.FileInfo
}

// privacyDoc is privacy.json. IDs remembers, per configured folder, the
// identities it had at its path (oldest first): a folder renamed or moved
// on its volume is still found by them, so its level follows it (PRIVACY.md
// "the level follows the real file").
type privacyDoc struct {
	Folders map[string]string    `json:"folders"`
	IDs     map[string][]fileKey `json:"ids,omitempty"`
}

// privSnap is an immutable view of the configuration: built (with the disk
// calls that takes) before it is installed, replaced, never modified, so
// readers load it without a lock and nothing holds a lock across the disk.
type privSnap struct {
	folders map[string]string
	ids     []folderID           // sorted by path
	keys    map[string][]fileKey // remembered identities per folder (privacyDoc.IDs)
	// moved holds the remembered identities that are not at their folder's
	// path now (renamed or moved away, or replaced there): the most
	// restrictive level per identity.
	moved map[fileKey]match
	anyID bool // at least one folder has an identity (current or remembered)
	at    time.Time
}

// Privacy holds per-folder levels (ConfigDir/mind/privacy.json:
// {"folders":{"/abs/path":"off|local|cloud"}}). Levels are inherited down
// the tree; the nearest explicit ancestor wins. "Inside" is decided by file
// identity (AD-5): a path is inside a folder when an existing ancestor of
// its real location is the same file (device + inode) as that folder, so
// case- and normalisation-insensitive volumes and symlinks cannot be used
// to get around a level. Names are compared only as a fallback.
type Privacy struct {
	// OnChange, when non-nil, is called like OnPrivacyChange for this
	// instance only (the engine wiring sets it once, before use).
	OnChange func(path, oldLevel, newLevel string)

	path string
	fs   fsOps
	snap atomic.Pointer[privSnap]
	// wmu serialises the writers (Set, ResetFailClosed), so the file and
	// the snapshot installed after it change together. Readers never take it.
	wmu sync.Mutex
	// refreshing: one caller refreshes stale identities at a time; the
	// others keep using the current snapshot meanwhile.
	refreshing atomic.Bool
	// failClosed: privacy.json could not be read (AD-3). Every path is Off
	// and Set is refused until ResetFailClosed.
	failClosed atomic.Bool

	st *stallState // shared by the evaluators of one file system (fsOps.stall)

	cmu    sync.Mutex
	cache  map[string]*list.Element
	lru    *list.List
	cacheG uint64
}

// statCall is one stat of a configured folder; fi is set before done is
// closed. Every refresh that needs the folder meanwhile waits for this one
// instead of starting another: a stat on a share that stopped answering
// can block in the kernel for ever, and each would hold a thread.
type statCall struct {
	done chan struct{}
	fi   os.FileInfo
}

type parentEntry struct {
	key string
	at  time.Time
	m   match
	ok  bool
}

// match is the outcome of an identity lookup.
type match struct {
	level    string
	source   string
	explicit bool
}

// NewPrivacy loads path (missing/corrupt → empty).
func NewPrivacy(path string) *Privacy { return newPrivacy(path, osFS()) }

func newPrivacy(path string, ops fsOps) *Privacy {
	p := &Privacy{path: path, fs: ops}
	p.init()
	var f privacyDoc
	if _, err := store.LoadJSON(path, privacySpec, &f); err != nil {
		// AD-3: privacy settings that can't be read (damaged with no usable
		// previous copy, unreadable, or newer and unusable) must not fall
		// back to the default level: that would show Off folders to Strom
		// Mind and agents. Fail closed until the owner decides.
		p.failClosed.Store(true)
		store.Report(path, privacySpec.Name, true, store.Issue{Kind: store.KindFailClosed,
			Message: "Strom Mind is paused and agents see nothing: the privacy settings (privacy.json) could not be read. " +
				"Restore the file from a backup, or start over with every folder at the default level (Local)."})
	}
	folders, keys := cleanSettings(f.Folders, f.IDs)
	sn, learned := p.buildSnap(folders, keys, nil)
	p.snap.Store(sn)
	if learned && !p.failClosed.Load() {
		_ = p.save(sn) // best effort; a read-only (newer) file is never written
	}
	return p
}

func (p *Privacy) init() {
	p.cache, p.lru = map[string]*list.Element{}, list.New()
	p.st = p.fs.stall
	if p.st == nil {
		p.st = newStallState()
	}
}

// cleanSettings keeps the valid settings of privacy.json: absolute folders
// with a known level, and the remembered identities of those folders (at
// most maxFolderKeys, the newest).
func cleanSettings(fs map[string]string, ids map[string][]fileKey) (folders map[string]string, keys map[string][]fileKey) {
	folders, keys = map[string]string{}, map[string][]fileKey{}
	for k, v := range fs {
		if filepath.IsAbs(k) && (v == LevelOff || v == LevelLocal || v == LevelCloud) {
			folders[filepath.Clean(k)] = v
		}
	}
	for k, ks := range ids {
		if k = filepath.Clean(k); folders[k] != "" && len(ks) > 0 {
			keys[k] = ks[max(0, len(ks)-maxFolderKeys):]
		}
	}
	return folders, keys
}

// FileKey is a folder identity as privacy.json keeps it under "ids".
type FileKey = fileKey

// NewPrivacyView is an evaluator over settings read elsewhere (folders:
// path → level; ids: their remembered identities, as privacy.json keeps
// them) that no file backs: Set refuses and nothing is written. The agents'
// filter uses one when privacy.json no longer says what the engine's
// evaluator holds (the file was changed outside it), so agents are judged
// by the file with the same identity rules as Strom Mind (AD-5).
func NewPrivacyView(folders map[string]string, ids map[string][]FileKey) *Privacy {
	return newPrivacyView(folders, ids, osFS())
}

func newPrivacyView(folders map[string]string, ids map[string][]fileKey, ops fsOps) *Privacy {
	p := &Privacy{fs: ops}
	p.init()
	f, k := cleanSettings(folders, ids)
	sn, _ := p.buildSnap(f, k, nil)
	p.snap.Store(sn)
	return p
}

// SameSettings reports whether folders (path → level, as privacy.json
// lists them) are the explicit settings p holds.
func (p *Privacy) SameSettings(folders map[string]string) bool {
	f, _ := cleanSettings(folders, nil)
	cur := p.snap.Load().folders
	if len(f) != len(cur) {
		return false
	}
	for k, v := range f {
		if cur[k] != v {
			return false
		}
	}
	return true
}

// buildSnap looks up the identities of folders (keys: their remembered
// identities; prev: the view they replace, for folders that do not answer).
// No lock is held meanwhile. learned is true when a folder was found at its
// path with an identity not remembered yet (worth saving).
func (p *Privacy) buildSnap(folders map[string]string, keys map[string][]fileKey, prev *privSnap) (sn *privSnap, learned bool) {
	fis := p.statFolders(folders, prev)
	sn = &privSnap{folders: folders, keys: map[string][]fileKey{}, moved: map[fileKey]match{}, at: p.fs.now()}
	for k, v := range folders {
		f := folderID{path: k, level: v, fi: fis[k]}
		ks := keys[k]
		var cur fileKey
		hasCur := false
		if f.fi != nil {
			sn.anyID = true
			if p.fs.key != nil {
				cur, hasCur = p.fs.key(f.fi)
			}
			if hasCur && !slices.Contains(ks, cur) {
				ks = append(slices.Clone(ks), cur)
				ks = ks[max(0, len(ks)-maxFolderKeys):]
				learned = true
			}
		}
		if len(ks) > 0 {
			sn.keys[k] = ks
		}
		for _, id := range ks {
			if hasCur && id == cur {
				continue
			}
			m := match{level: v, source: k}
			if old, ok := sn.moved[id]; ok {
				m = moreRestrictive(old, m)
			}
			sn.moved[id] = m
			sn.anyID = true
		}
		sn.ids = append(sn.ids, f)
	}
	sort.Slice(sn.ids, func(i, j int) bool { return sn.ids[i].path < sn.ids[j].path })
	return sn, learned
}

// save writes the settings of sn with the identities it remembers.
func (p *Privacy) save(sn *privSnap) error {
	return store.SaveJSON(p.path, privacySpec, privacyDoc{Folders: sn.folders, IDs: sn.keys})
}

// movedMatch: fi is a configured folder that was renamed or moved away
// from its path (found by a remembered identity).
func (sn *privSnap) movedMatch(fi os.FileInfo, key func(os.FileInfo) (fileKey, bool)) (match, bool) {
	if len(sn.moved) == 0 || key == nil {
		return match{}, false
	}
	k, ok := key(fi)
	if !ok {
		return match{}, false
	}
	m, ok := sn.moved[k]
	return m, ok
}

// restrictTo applies a moved folder's level found at or below the place
// where (m, ok) was decided: it may make the answer stricter, never looser,
// so a remembered identity (or a reused inode number) can't open anything.
func restrictTo(m match, ok bool, moved match) (match, bool) {
	base := DefaultLevel
	if ok {
		base = m.level
	}
	if levelRank(moved.level) < levelRank(base) {
		return moved, true
	}
	return m, ok
}

// identity is the identity folder had in sn (nil: missing, or sn is nil).
func (sn *privSnap) identity(folder string) os.FileInfo {
	if sn == nil {
		return nil
	}
	i := sort.Search(len(sn.ids), func(i int) bool { return sn.ids[i].path >= folder })
	if i < len(sn.ids) && sn.ids[i].path == folder {
		return sn.ids[i].fi
	}
	return nil
}

// statFolders stats the configured folders side by side and waits at most
// privacyStatTimeout for all of them. A folder that does not answer in
// time, or did not answer within privacyStallMemory, keeps its identity
// from prev: forgetting it would let the evaluator fall back to names. A
// folder whose earlier stat has not returned yet is not asked again: this
// call waits for that stat (statCall).
func (p *Privacy) statFolders(folders map[string]string, prev *privSnap) map[string]os.FileInfo {
	out := make(map[string]os.FileInfo, len(folders))
	now := p.fs.now()
	calls := map[string]*statCall{}
	var start []string
	p.st.mu.Lock()
	for k := range folders {
		if t, ok := p.st.stalled[k]; ok && now.Sub(t) < privacyStallMemory {
			out[k] = prev.identity(k)
			continue
		}
		delete(p.st.stalled, k)
		c := p.st.inflight[k]
		if c == nil {
			c = &statCall{done: make(chan struct{})}
			p.st.inflight[k] = c
			start = append(start, k)
		}
		calls[k] = c
	}
	p.st.mu.Unlock()
	for _, k := range start {
		c := calls[k]
		safego.Detached("privacy.stat", func() {
			fi, err := p.fs.stat(k)
			if err != nil {
				fi = nil
			}
			c.fi = fi
			p.st.mu.Lock()
			if p.st.inflight[k] == c {
				delete(p.st.inflight, k)
			}
			p.st.mu.Unlock()
			close(c.done)
		})
	}
	if len(calls) == 0 {
		return out
	}
	timer := time.NewTimer(privacyStatTimeout)
	defer timer.Stop()
	expired := false
	var late []string
	for k, c := range calls {
		if !expired {
			select {
			case <-c.done:
				out[k] = c.fi
				continue
			case <-timer.C:
				expired = true
			}
		}
		select {
		case <-c.done:
			out[k] = c.fi
		default:
			late = append(late, k)
		}
	}
	if len(late) > 0 {
		p.st.mu.Lock()
		for _, k := range late {
			p.st.stalled[k] = now
			out[k] = prev.identity(k)
		}
		p.st.mu.Unlock()
	}
	return out
}

// snapshot returns the current view, refreshing folder identities when
// they are older than identityTTL. The refresh runs without a lock; callers
// that come while another one refreshes use the current view.
func (p *Privacy) snapshot() *privSnap {
	sn := p.snap.Load()
	if len(sn.folders) == 0 || p.fs.now().Sub(sn.at) < identityTTL {
		return sn
	}
	if !p.refreshing.CompareAndSwap(false, true) {
		return sn
	}
	defer p.refreshing.Store(false)
	next, learned := p.buildSnap(sn.folders, sn.keys, sn)
	if p.snap.CompareAndSwap(sn, next) { // fails when a Set installed a newer view meanwhile
		p.clearCache()
		if learned {
			p.saveLearned(next)
		}
		return next
	}
	return p.snap.Load()
}

// saveLearned writes identities a refresh found, so a rename while Strom is
// not running is still followed after the next start.
func (p *Privacy) saveLearned(sn *privSnap) {
	if p.FailClosed() || p.path == "" {
		return
	}
	p.wmu.Lock()
	defer p.wmu.Unlock()
	if p.snap.Load() == sn { // else a Set wrote a newer view, which has them
		_ = p.save(sn)
	}
}

func (p *Privacy) clearCache() {
	p.cmu.Lock()
	p.cache = map[string]*list.Element{}
	p.lru.Init()
	p.cacheG++
	p.cmu.Unlock()
}

// PrivacyInfo is the effective level of a path.
type PrivacyInfo struct {
	Path     string `json:"path"`
	Level    string `json:"level"`
	Source   string `json:"source"` // folder that sets it, or "default"
	Explicit bool   `json:"explicit"`
}

// matchFI returns the most restrictive configured folder that is the same
// file as fi (ties: smallest path, deterministic).
func (sn *privSnap) matchFI(fi os.FileInfo, same func(a, b os.FileInfo) bool) (folderID, bool) {
	var best folderID
	found := false
	for _, f := range sn.ids {
		if f.fi == nil || !same(fi, f.fi) {
			continue
		}
		if !found || levelRank(f.level) < levelRank(best.level) {
			best, found = f, true
		}
	}
	return best, found
}

// walkMatch walks start and its ancestors upward and returns the deepest
// ancestor that is a configured folder. A configured folder that was
// renamed or moved away and is passed on the way restricts the answer.
func (p *Privacy) walkMatch(sn *privSnap, start string) (match, bool) {
	var moved match
	hasMoved := false
	for a := start; ; {
		if fi, err := p.fs.stat(a); err == nil {
			if f, ok := sn.matchFI(fi, p.fs.sameFile); ok {
				m := match{level: f.level, source: f.path, explicit: a == start}
				if hasMoved {
					return restrictTo(m, true, moved)
				}
				return m, true
			}
			if mm, ok := sn.movedMatch(fi, p.fs.key); ok {
				if hasMoved {
					mm = moreRestrictive(moved, mm)
				}
				moved, hasMoved = mm, true
			}
		}
		parent := filepath.Dir(a)
		if parent == a {
			if hasMoved {
				return restrictTo(match{}, false, moved)
			}
			return match{}, false
		}
		a = parent
	}
}

// realPath resolves symlinks of the deepest existing ancestor of path and
// appends the components that do not exist (any more).
func (p *Privacy) realPath(path string) string {
	a := path
	var rest []string
	for {
		if r, err := p.fs.evalSymlinks(a); err == nil {
			for i := len(rest) - 1; i >= 0; i-- {
				r = filepath.Join(r, rest[i])
			}
			return r
		}
		parent := filepath.Dir(a)
		if parent == a {
			return path
		}
		rest = append(rest, filepath.Base(a))
		a = parent
	}
}

func moreRestrictive(a, b match) match {
	if levelRank(b.level) < levelRank(a.level) || levelRank(b.level) == levelRank(a.level) && b.source < a.source {
		return b
	}
	return a
}

// chain looks path up by identity along its literal ancestors and along
// its real location; when both match, the more restrictive level wins.
func (p *Privacy) chain(sn *privSnap, path string) (match, bool) {
	lit, litOK := p.walkMatch(sn, path)
	real := p.realPath(path)
	if real == path {
		return lit, litOK
	}
	res, resOK := p.walkMatch(sn, real)
	switch {
	case litOK && resOK:
		return moreRestrictive(lit, res), true
	case resOK:
		return res, true
	}
	return lit, litOK
}

// parentMatch is chain(parent) cached per parent directory.
func (p *Privacy) parentMatch(sn *privSnap, parent string) (match, bool) {
	now := p.fs.now()
	p.cmu.Lock()
	gen := p.cacheG
	if el, ok := p.cache[parent]; ok {
		e := el.Value.(*parentEntry)
		if now.Sub(e.at) < identityTTL {
			p.lru.MoveToFront(el)
			m, ok := e.m, e.ok
			p.cmu.Unlock()
			return m, ok
		}
		p.lru.Remove(el)
		delete(p.cache, parent)
	}
	p.cmu.Unlock()
	m, ok := p.chain(sn, parent)
	m.explicit = false
	p.cmu.Lock()
	if p.cacheG == gen {
		p.cache[parent] = p.lru.PushFront(&parentEntry{key: parent, at: now, m: m, ok: ok})
		for p.lru.Len() > parentCacheMax {
			old := p.lru.Back()
			p.lru.Remove(old)
			delete(p.cache, old.Value.(*parentEntry).key)
		}
	}
	p.cmu.Unlock()
	return m, ok
}

// splitComps splits a clean absolute path into components.
func splitComps(path string) []string {
	return strings.FieldsFunc(path, func(r rune) bool { return r == '/' })
}

// underFold: path is root or inside it, comparing components with EqualFold.
func underFold(path, root string) bool {
	pc, rc := splitComps(path), splitComps(root)
	if len(rc) > len(pc) {
		return false
	}
	for i := range rc {
		if !strings.EqualFold(pc[i], rc[i]) {
			return false
		}
	}
	return true
}

// nameMatch is the name-based rule: the deepest configured folder whose
// components equal (case-insensitively) a prefix of path; most restrictive
// on ties. With onlyMissing it looks only at configured folders that do not
// exist right now: identity cannot speak for those, while for a folder that
// exists identity is the only truth (on a case-sensitive volume a different
// folder whose name differs just in case must not inherit its level).
func (sn *privSnap) nameMatch(path string, onlyMissing bool) (match, bool) {
	best := -1
	var bm match
	pc := splitComps(path)
	for _, f := range sn.ids {
		if onlyMissing && f.fi != nil {
			continue
		}
		if !underFold(path, f.path) {
			continue
		}
		d := len(splitComps(f.path))
		m := match{level: f.level, source: f.path, explicit: d == len(pc)}
		if d > best {
			best, bm = d, m
		} else if d == best {
			bm = moreRestrictive(bm, m)
			bm.explicit = d == len(pc)
		}
	}
	return bm, best >= 0
}

// stringRule is nameMatch over every configured folder, as a PrivacyInfo
// (used when nothing can be decided by identity).
func (sn *privSnap) stringRule(path string) PrivacyInfo {
	m, ok := sn.nameMatch(path, false)
	if !ok {
		return PrivacyInfo{Path: path, Level: DefaultLevel, Source: "default"}
	}
	return PrivacyInfo{Path: path, Level: m.level, Source: m.source, Explicit: m.explicit}
}

// Effective returns the level of p (inherited).
func (p *Privacy) Effective(path string) PrivacyInfo {
	path = filepath.Clean(path)
	if p.FailClosed() {
		return PrivacyInfo{Path: path, Level: LevelOff, Source: "unreadable"}
	}
	sn := p.snapshot()
	if len(sn.folders) == 0 {
		return PrivacyInfo{Path: path, Level: DefaultLevel, Source: "default"}
	}
	if !filepath.IsAbs(path) || !sn.anyID {
		return sn.stringRule(path)
	}
	var m match
	var ok bool
	var target os.FileInfo // the file itself, for the hard-link cap
	parent := filepath.Dir(path)
	if parent == path {
		m, ok = p.chain(sn, path)
	} else {
		fi, err := p.fs.lstat(path)
		switch {
		case err != nil: // vanished: the deepest existing ancestor decides
			m, ok = p.parentMatch(sn, parent)
		case fi.Mode()&os.ModeSymlink != 0:
			m, ok = p.chain(sn, path)
			target, _ = p.fs.stat(path)
		default:
			target = fi
			if f, hit := sn.matchFI(fi, p.fs.sameFile); hit {
				m, ok = match{level: f.level, source: f.path, explicit: true}, true
			} else {
				m, ok = p.parentMatch(sn, parent)
				if mm, hit := sn.movedMatch(fi, p.fs.key); hit {
					m, ok = restrictTo(m, ok, mm)
				}
			}
		}
	}
	// Configured folders that are missing right now (unplugged drive, deleted
	// folder) can only be matched by name; the more restrictive answer wins.
	if nm, nok := sn.nameMatch(path, true); nok {
		if ok {
			m = moreRestrictive(m, nm)
		} else {
			m, ok = nm, true
		}
	}
	// a file with several hard links is capped at the most restrictive
	// level of its volume (g_hardlink.go)
	if hm, hok := hardLinkCap(sn, target); hok {
		cur := DefaultLevel
		if ok {
			cur = m.level
		}
		if levelRank(hm.level) < levelRank(cur) {
			m, ok = hm, true
		}
	}
	if !ok {
		return PrivacyInfo{Path: path, Level: DefaultLevel, Source: "default"}
	}
	return PrivacyInfo{Path: path, Level: m.level, Source: m.source, Explicit: m.explicit}
}

// Within reports whether path is root or inside it, by file identity
// (names, case-insensitively, when either does not exist).
func (p *Privacy) Within(path, root string) bool {
	path, root = filepath.Clean(path), filepath.Clean(root)
	if underFold(path, root) {
		return true
	}
	rfi, err := p.fs.stat(root)
	if err != nil || !filepath.IsAbs(path) {
		return false
	}
	for _, start := range []string{path, p.realPath(path)} {
		for a := start; ; {
			if fi, err := p.fs.stat(a); err == nil && p.fs.sameFile(fi, rfi) {
				return true
			}
			parent := filepath.Dir(a)
			if parent == a {
				break
			}
			a = parent
		}
	}
	return false
}

// Level is Effective(path).Level.
func (p *Privacy) Level(path string) string { return p.Effective(path).Level }

// MinLevel is the most restrictive level over paths; no paths → the level
// of "/" (requests not tied to files, e.g. an Ask question).
func (p *Privacy) MinLevel(paths []string) string {
	if len(paths) == 0 {
		return p.Level("/")
	}
	min := LevelCloud
	for _, x := range paths {
		if l := p.Level(x); levelRank(l) < levelRank(min) {
			min = l
			if min == LevelOff {
				break
			}
		}
	}
	return min
}

// Set stores level for path; "inherit" or "" removes the explicit level.
func (p *Privacy) Set(path, level string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("path must be absolute")
	}
	path = filepath.Clean(path)
	switch level {
	case LevelOff, LevelLocal, LevelCloud, "inherit", "":
	default:
		return fmt.Errorf("level must be off, local, cloud or inherit")
	}
	if p.FailClosed() {
		return fmt.Errorf("the privacy settings could not be read; restore privacy.json or start over first")
	}
	if p.path == "" {
		return fmt.Errorf("this view of the privacy settings cannot change them")
	}
	old := p.Level(path)
	p.wmu.Lock()
	cur := p.snap.Load()
	next := make(map[string]string, len(cur.folders)+1)
	for k, v := range cur.folders {
		next[k] = v
	}
	keys := make(map[string][]fileKey, len(cur.keys))
	for k, v := range cur.keys {
		keys[k] = v
	}
	if level == "inherit" || level == "" {
		// the owner removed the setting: its remembered identities go too
		delete(next, path)
		delete(keys, path)
	} else {
		next[path] = level
	}
	sn, _ := p.buildSnap(next, keys, cur)
	err := p.save(sn)
	if err == nil {
		p.snap.Store(sn)
		p.clearCache()
	}
	p.wmu.Unlock()
	if err != nil {
		return err
	}
	if now := p.Level(path); now != old {
		if hook := p.OnChange; hook != nil {
			hook(path, old, now)
		}
		if hook := OnPrivacyChange; hook != nil {
			hook(path, old, now)
		}
	}
	return nil
}

// FolderLevel is one explicit setting.
type FolderLevel struct {
	Path  string `json:"path"`
	Level string `json:"level"`
}

// List returns explicit settings sorted by path.
func (p *Privacy) List() []FolderLevel {
	sn := p.snap.Load()
	out := make([]FolderLevel, 0, len(sn.folders))
	for k, v := range sn.folders {
		out = append(out, FolderLevel{k, v})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// under reports whether path is root or inside it (plain name rule, used
// where no Privacy is at hand; case-insensitive per component).
func under(path, root string) bool { return underFold(path, root) }

// ScopePaths returns the paths whose privacy level governs a request built
// from graph-wide data (Ask vocabulary, gardener digest): the watched
// roots plus every explicitly "local" folder inside them. A cloud model is
// therefore used only when all roots are "cloud" and no folder inside them
// is restricted to "local". ("off" folders are excluded from such data by
// the caller and do not block local models.)
func (p *Privacy) ScopePaths(roots []string) []string {
	out := []string{}
	for _, r := range roots {
		if p.Level(r) != LevelOff {
			out = append(out, r)
		}
	}
	if len(out) == 0 {
		return roots // everything off → no model at all
	}
	for _, f := range p.List() {
		if f.Level == LevelLocal && p.scopeWithin(f.Path, roots) {
			out = append(out, f.Path)
		}
	}
	return out
}

// scopeCall is one running check of scopeWithin: roots is what it was
// asked about, in its answer once done is closed.
type scopeCall struct {
	roots string
	done  chan struct{}
	in    bool
}

// scopeWithin is Within(folder, root) for any of roots, for ScopePaths. It
// waits at most privacyStatTimeout: a configured folder on a share that
// stopped answering counts as inside, so the request stays as strict as
// that folder, and it is not asked again while it does not answer
// (privacyStallMemory). A caller that finds a check of the folder still
// running waits for it (within the same bound) instead of asking again,
// and takes its answer when it was about the same roots.
func (p *Privacy) scopeWithin(folder string, roots []string) bool {
	for _, r := range roots {
		if underFold(filepath.Clean(folder), filepath.Clean(r)) {
			return true
		}
	}
	key := strings.Join(roots, "\x00")
	now := p.fs.now()
	timer := time.NewTimer(privacyStatTimeout)
	defer timer.Stop()
	stalled := func() bool {
		p.st.mu.Lock()
		p.st.stalled[folder] = now
		p.st.mu.Unlock()
		return true
	}
	for {
		p.st.mu.Lock()
		if t, ok := p.st.stalled[folder]; ok && now.Sub(t) < privacyStallMemory {
			p.st.mu.Unlock()
			return true
		}
		c := p.st.scoping[folder]
		if c != nil {
			p.st.mu.Unlock()
			select {
			case <-c.done:
				if c.roots == key {
					return c.in
				}
				continue // another question: the folder answers, ask ours
			case <-timer.C:
				return stalled()
			}
		}
		c = &scopeCall{roots: key, done: make(chan struct{})}
		p.st.scoping[folder] = c
		p.st.mu.Unlock()
		safego.Detached("privacy.within", func() {
			in := false
			for _, r := range roots {
				if p.Within(folder, r) {
					in = true
					break
				}
			}
			c.in = in
			p.st.mu.Lock()
			if p.st.scoping[folder] == c {
				delete(p.st.scoping, folder)
			}
			p.st.mu.Unlock()
			close(c.done)
		})
		select {
		case <-c.done:
			return c.in
		case <-timer.C:
			return stalled()
		}
	}
}

// privacySpec is privacy.json as a versioned store (AD-3). Its previous
// generation (privacy.json.bak) is what a damaged file falls back to.
// FailClosed: a file moved aside after damage keeps failing closed on the
// next start instead of reading as a fresh install (every folder Local).
var privacySpec = store.Spec{Name: "Privacy settings", Version: 1, Indent: true, FailClosed: true}

// FailClosed reports whether the privacy settings could not be read: every
// path is Off, Strom Mind is paused and agents see nothing.
func (p *Privacy) FailClosed() bool { return p.failClosed.Load() }

// ResetFailClosed starts the privacy settings over (the owner chose so):
// empty settings are written, so every folder is at the default level.
// A no-op when they were readable.
func (p *Privacy) ResetFailClosed() error {
	p.wmu.Lock()
	defer p.wmu.Unlock()
	if !p.failClosed.Load() {
		return nil
	}
	store.Clear(p.path)
	if err := store.SaveJSON(p.path, privacySpec, privacyDoc{Folders: map[string]string{}}); err != nil {
		store.Report(p.path, privacySpec.Name, true, store.Issue{Kind: store.KindFailClosed,
			Message: "Strom Mind is paused and agents see nothing: the privacy settings could not be written (" + err.Error() + ")."})
		return err
	}
	sn, _ := p.buildSnap(map[string]string{}, nil, nil)
	p.snap.Store(sn)
	p.clearCache()
	p.failClosed.Store(false) // after the new view: no reader sees the old one as open
	return nil
}
