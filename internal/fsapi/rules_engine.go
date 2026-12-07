package fsapi

// Folder rules engine (DESIGN §16.4).
//
// Triggers: an internal watcher subscription (watchHub.setInternal) on the
// folders of enabled rules (recursive rules: also their subfolders, up to
// rulesMaxWatchPerRule), a scan every rulesScanInterval (age conditions)
// and every save of the rules. Changes are debounced per folder
// (rulesDebounce, reset by every change).
//
// A run of a rule: walk the folder (recursive: up to rulesWalkDepth
// levels, no hidden folders, package contents or the inside of a Safari
// "<name>.download" folder), skip hidden items and
// downloads in progress (.download/.crdownload/.part/.tmp) unless a
// condition names them, apply applyTo "new" (see below), the loop guard
// (an item the rule produced isn't touched by the same rule for
// rulesLoopGuard) and the per-rule memo (an item the rule already handled
// is skipped while its size and mtime are unchanged), both of which follow
// an item through other rules (followLocked), evaluate the
// conditions, take at most rulesMaxFiles items, wait rulesStableWait and
// drop items whose size or mtime changed (they are retried later), then
// apply the actions. One undo entry per run covers every step; changed
// folders are announced with NotifyChanged; SSE {"type":"rule","id","rule","count"}
// reports the number of items changed.
//
// applyTo "new": when a rule is (re)armed, the items present in its folder
// whose date added is ≤ enabledAt form its baseline and are never handled
// automatically; anything else (items that appeared later — also while
// Strom wasn't running, per date added — or appear while it runs) is new.
// The baseline lives in memory and is rebuilt from enabledAt at start-up.
// Manual runs (/api/rules/run) and dry runs ignore applyTo, the memo and
// the loop guard.
//
// The memo is kept in <ConfigDir>/rules-memo.json and loaded at start-up:
// many actions are not idempotent (a rename that adds a prefix, a copy that
// keeps both), and items a rule handled while Strom ran are not in its
// baseline, so without it every launch would handle them again. It is reset
// for a rule when its definition changes (folder, conditions, actions),
// never for a new title, a change of applyTo or recursive, or for turning
// the rule off and on, and dropped when the rule is deleted. An item an
// undo of the rule's run put back (noteUndone) is noted as the undo left it,
// so the rule does not take it for a new item. Items whose actions failed without
// changing anything, and items propose-place found no suggestion for, are
// memoized in memory only (ruleSig.failed).
//
// The log (last rulesLogMax entries) is kept in memory only.

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"strom/internal/platform"
	"strom/internal/safego"
	"strom/internal/store"
)

// Tunables (tests shorten them before creating the API).
var (
	rulesDebounce     = 2 * time.Second
	rulesScanInterval = 5 * time.Minute
	rulesStableWait   = 1 * time.Second
	rulesLoopGuard    = 60 * time.Second
	// rulesArmWait is how long a save waits for its arm before it answers;
	// the arm goes on in the background (a rule folder on a share that
	// stopped answering)
	rulesArmWait = 2 * time.Second
	// rulesShortcutHook replaces the Shortcuts runner (tests).
	rulesShortcutHook func(ctx context.Context, name string, paths []string, cwd string) actRun
)

const (
	rulesMaxFiles        = 500
	rulesLogMax          = 500
	rulesWalkMax         = 20000
	rulesWalkDepth       = 8
	rulesMaxWatchPerRule = 32
	rulesMemoMax         = 20000
	rulesMemoTotalMax    = 200000 // all rules together (bounds rules-memo.json)
	rulesWatchID         = "rules"
	rulesMemoFile        = "rules-memo.json"
)

// rulesMemoSpec is the store of the per-rule memo.
var rulesMemoSpec = store.Spec{Name: "Folder rules memo", Version: 1}

// rulesMemoDoc is rules-memo.json: rule id → path → [size, mtime (Unix
// ns), flags (memoDir | memoCloud)].
type rulesMemoDoc struct {
	Rules map[string]map[string][3]int64 `json:"rules"`
}

const (
	memoDir   = 1
	memoCloud = 2
)

type runMode int

const (
	runAuto runMode = iota
	runManual
)

// RuleLogEntry is one line of GET /api/rules/log.
type RuleLogEntry struct {
	Time   int64  `json:"time"`
	RuleID string `json:"ruleId"`
	Rule   string `json:"rule"`
	Path   string `json:"path"`
	Action string `json:"action"`
	Target string `json:"target,omitempty"`
	Error  string `json:"error,omitempty"`
}

type ruleSig struct {
	size  int64
	mtime int64
	dir   bool
	// cloudSkip: the run skipped the item because it was cloud-only (AD-6).
	cloudSkip bool
	// failed: the actions failed without changing anything. Such an entry
	// is not saved, so the item is tried again after a restart (the cause,
	// say an unmounted destination, may be gone), not every 5 minutes.
	failed bool
}

func ruleSigOf(fi os.FileInfo) ruleSig {
	return ruleSig{size: fi.Size(), mtime: fi.ModTime().UnixNano(), dir: fi.IsDir()}
}

// unchanged reports whether fi still matches the stored signature. A file
// skipped because it was cloud-only counts as changed once it has been
// downloaded, so the rule handles it then without a manual run (a download
// need not change size or date).
func (s ruleSig) unchanged(fi os.FileInfo) bool {
	cur := ruleSigOf(fi)
	if cur.size != s.size || cur.mtime != s.mtime || cur.dir != s.dir {
		return false
	}
	return !s.cloudSkip || fi.IsDir() || platform.IsDataless(fi)
}

// sameItem reports whether fi has the size, date and type stored in s,
// whatever the cloud state.
func (s ruleSig) sameItem(fi os.FileInfo) bool {
	cur := ruleSigOf(fi)
	return cur.size == s.size && cur.mtime == s.mtime && cur.dir == s.dir
}

type ruleBaseline struct {
	enabledAt int64
	folder    string
	recursive bool
	paths     map[string]bool
}

type rulesEngine struct {
	a                                          *API
	debounce, scanEvery, stableWait, loopGuard time.Duration
	shortcut                                   func(ctx context.Context, name string, paths []string, cwd string) actRun
	ctx                                        context.Context
	cancel                                     context.CancelFunc

	saveMu sync.Mutex // serialises saves (validate, store, memo reset)
	// armMu serialises the end of an arm (applying its result and the
	// watcher subscription); the slow part, listing the folders, runs
	// outside every lock but mu's short sections
	armMu sync.Mutex
	// memoSaveMu serialises writes of rules-memo.json (taken before mu).
	memoSaveMu sync.Mutex
	// memoStopped (under memoSaveMu): close wrote the memo for the last
	// time; nothing writes rules-memo.json after the engine has stopped
	memoStopped bool

	mu        sync.Mutex
	rules     []Rule
	base      map[string]*ruleBaseline
	timers    map[string]*time.Timer
	guard     map[string]time.Time
	memo      map[string]map[string]ruleSig
	memoDirty bool // memo changed since rules-memo.json was written
	log       []RuleLogEntry
	closed    bool
	ticking   bool
	stopTick  chan struct{}
	watching  bool
	// armGen counts saves: an arm started for an older set of rules (the
	// first arm still waiting for a share that stopped answering) drops its
	// result
	armGen uint64

	runMu sync.Mutex // one rule run at a time
	wg    sync.WaitGroup

	armed chan struct{} // closed when the first arm (start) has finished
}

func (a *API) rulesEngine() *rulesEngine {
	root := a.Context() // outside State's lock (State is not reentrant)
	return a.State("rules", func() any {
		ctx, cancel := context.WithCancel(root)
		e := &rulesEngine{a: a, debounce: rulesDebounce, scanEvery: rulesScanInterval,
			stableWait: rulesStableWait, loopGuard: rulesLoopGuard, ctx: ctx, cancel: cancel,
			base: map[string]*ruleBaseline{}, timers: map[string]*time.Timer{},
			guard: map[string]time.Time{}, memo: map[string]map[string]ruleSig{},
			armed: make(chan struct{})}
		e.shortcut = a.runShortcut
		if rulesShortcutHook != nil {
			e.shortcut = rulesShortcutHook
		}
		return e
	}).(*rulesEngine)
}

// start loads rules.json and the memo (in the config folder), then arms the
// enabled rules in the background. Arming lists and watches the rule
// folders, and a folder on a network volume that stopped answering can
// block that for minutes (a hard NFS mount: for ever); it must not hold up
// the start of the app, which serves its window only once New has returned.
// The goroutine is detached (DESIGN §12.4): a blocked file system call can't
// be cancelled, and shutdown does not wait for it.
func (e *rulesEngine) start() {
	rules := e.a.loadRules()
	e.mu.Lock()
	e.rules = rules
	e.mu.Unlock()
	e.loadMemo(rules)
	safego.Detached("rules.arm", func() {
		defer close(e.armed)
		e.arm()
		e.flushMemo()
	})
}

func (e *rulesEngine) memoPath() string { return filepath.Join(e.a.opts.ConfigDir, rulesMemoFile) }

// loadMemo reads rules-memo.json; entries of rules that no longer exist are
// dropped. A missing or damaged file (with no usable previous copy) leaves
// the memo empty.
func (e *rulesEngine) loadMemo(rules []Rule) {
	var doc rulesMemoDoc
	if _, err := store.LoadJSON(e.memoPath(), rulesMemoSpec, &doc); err != nil {
		appLog("rules: %v", err)
	}
	ids := map[string]bool{}
	for _, r := range rules {
		ids[r.ID] = true
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	total := 0
	for id, m := range doc.Rules {
		if !ids[id] {
			e.memoDirty = true
			continue
		}
		memo := make(map[string]ruleSig, len(m))
		for p, v := range m {
			if len(memo) >= rulesMemoMax || total >= rulesMemoTotalMax {
				break
			}
			memo[p] = ruleSig{size: v[0], mtime: v[1], dir: v[2]&memoDir != 0, cloudSkip: v[2]&memoCloud != 0}
			total++
		}
		e.memo[id] = memo
	}
}

// flushMemo writes rules-memo.json if the memo changed since the last
// successful write.
func (e *rulesEngine) flushMemo() { e.writeMemo(false) }

// writeMemo is flushMemo; final is the last write, by close: later calls
// (a detached arm that ends after close) write nothing.
func (e *rulesEngine) writeMemo(final bool) {
	e.memoSaveMu.Lock()
	defer e.memoSaveMu.Unlock()
	if e.memoStopped {
		return
	}
	if final {
		e.memoStopped = true
	}
	e.mu.Lock()
	if !e.memoDirty {
		e.mu.Unlock()
		return
	}
	e.memoDirty = false
	// only saved rules: a manual run of a rule not saved yet, or a deleted
	// rule's loop guard followed by another rule (followLocked), leaves a
	// memo in memory that the next arm drops
	exists := make(map[string]bool, len(e.rules))
	for _, r := range e.rules {
		exists[r.ID] = true
	}
	doc := rulesMemoDoc{Rules: make(map[string]map[string][3]int64, len(e.memo))}
	for id, memo := range e.memo {
		if len(memo) == 0 || !exists[id] {
			continue
		}
		m := make(map[string][3]int64, len(memo))
		for p, s := range memo {
			if s.failed {
				continue
			}
			var fl int64
			if s.dir {
				fl |= memoDir
			}
			if s.cloudSkip {
				fl |= memoCloud
			}
			m[p] = [3]int64{s.size, s.mtime, fl}
		}
		if len(m) > 0 {
			doc.Rules[id] = m
		}
	}
	e.mu.Unlock()
	if err := store.SaveJSON(e.memoPath(), rulesMemoSpec, doc); err != nil {
		appLog("rules: memo: %v", err)
		// written again by the next flush, even if the memo does not
		// change until then
		e.mu.Lock()
		e.memoDirty = true
		e.mu.Unlock()
	}
}

// memoTotalLocked counts the memo entries of all rules. Caller holds mu.
func (e *rulesEngine) memoTotalLocked() int {
	n := 0
	for _, m := range e.memo {
		n += len(m)
	}
	return n
}

// sameDefinition reports whether a and b do the same to an item: same
// folder, conditions and actions. The title, the on/off state, "Apply to"
// and "Include subfolders" don't count: they change which items are due, not
// what happens to one the rule already handled (entries outside the walk are
// pruned by the next complete run).
func sameDefinition(a, b Rule) bool {
	a.Name, b.Name = "", ""
	a.Enabled, b.Enabled = false, false
	a.EnabledAt, b.EnabledAt = 0, 0
	a.ApplyTo, b.ApplyTo = "", ""
	a.Recursive, b.Recursive = false, false
	return reflect.DeepEqual(a, b)
}

func (e *rulesEngine) snapshot() []Rule {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]Rule, len(e.rules))
	copy(out, e.rules)
	return out
}

func (e *rulesEngine) find(id string) (Rule, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, r := range e.rules {
		if r.ID == id {
			return r, true
		}
	}
	return Rule{}, false
}

// save validates, stores and re-arms the rules.
//
// saveMu is not held while the rules are armed: arming lists the rule
// folders, and one on a share that stopped answering would otherwise hold
// up every later save, including the one that turns that rule off. A newer
// save makes an arm still running for older rules drop its result.
func (e *rulesEngine) save(in []Rule) ([]Rule, error) {
	e.saveMu.Lock()
	prev := e.snapshot()
	rules, err := e.a.validateRules(in, prev, time.Now())
	if err != nil {
		e.saveMu.Unlock()
		return nil, err
	}
	if err := e.a.saveRules(rules); err != nil {
		e.saveMu.Unlock()
		return nil, err
	}
	old := map[string]Rule{}
	for _, r := range prev {
		old[r.ID] = r
	}
	e.mu.Lock()
	e.rules = rules
	for _, r := range rules {
		if o, ok := old[r.ID]; !ok || !sameDefinition(o, r) {
			if _, had := e.memo[r.ID]; had {
				delete(e.memo, r.ID) // definition changed: handle everything again
				e.memoDirty = true
			}
		}
	}
	e.armGen++
	e.mu.Unlock()
	e.saveMu.Unlock()
	done := make(chan struct{})
	// detached (DESIGN §12.4): a blocked file system call can't be
	// cancelled, and shutdown does not wait for it
	safego.Detached("rules.arm", func() {
		defer close(done)
		e.arm()
		e.flushMemo()
	})
	select {
	case <-done:
	case <-time.After(rulesArmWait):
		appLog("rules: arming goes on in the background (a rule folder does not answer)")
	}
	return rules, nil
}

// arm rebuilds baselines, watcher subscriptions and the periodic scan,
// and schedules a run of every enabled folder, for the rules as they are
// when it starts. If the rules are saved again before it ends, it drops its
// result: the arm of that save applies the newer rules.
func (e *rulesEngine) arm() {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	gen := e.armGen
	var enabled []Rule
	exists := map[string]bool{}
	for _, r := range e.rules {
		exists[r.ID] = true
		if r.Enabled {
			enabled = append(enabled, r)
		}
	}
	keep := map[string]bool{}
	for _, r := range enabled {
		keep[r.ID] = true
	}
	for id := range e.base {
		if !keep[id] {
			delete(e.base, id)
		}
	}
	// a disabled rule keeps its memo: turned on again, it still knows what
	// it has handled
	for id := range e.memo {
		if !exists[id] {
			delete(e.memo, id)
			e.memoDirty = true
		}
	}
	type need struct {
		r     Rule
		build bool
	}
	var needs []need
	for _, r := range enabled {
		b := e.base[r.ID]
		build := r.ApplyTo == "new" && (b == nil || b.enabledAt != r.EnabledAt || b.folder != r.Folder || b.recursive != r.Recursive)
		if r.ApplyTo != "new" {
			delete(e.base, r.ID)
		}
		needs = append(needs, need{r, build})
	}
	e.mu.Unlock()

	// walk outside the lock
	var watch []string
	seen := map[string]bool{}
	addWatch := func(d string) {
		if !seen[d] {
			seen[d] = true
			watch = append(watch, d)
		}
	}
	built := map[string]*ruleBaseline{}
	for _, n := range needs {
		addWatch(n.r.Folder)
		if !n.build && !n.r.Recursive {
			continue
		}
		items, dirs, _ := ruleWalk(e.ctx, n.r.Folder, n.r.Recursive, rulesWalkMax)
		for i, d := range dirs {
			if i >= rulesMaxWatchPerRule-1 {
				break
			}
			addWatch(d)
		}
		if n.build {
			b := &ruleBaseline{enabledAt: n.r.EnabledAt, folder: n.r.Folder, recursive: n.r.Recursive, paths: map[string]bool{}}
			for _, it := range items {
				if ruleDateAdded(it.fi).UnixMilli() <= n.r.EnabledAt {
					b.paths[it.path] = true
				}
			}
			built[n.r.ID] = b
		}
	}

	e.armMu.Lock()
	defer e.armMu.Unlock()
	e.mu.Lock()
	if e.closed || e.armGen != gen {
		e.mu.Unlock()
		return
	}
	for id, b := range built {
		e.base[id] = b
	}
	if len(enabled) > 0 && !e.ticking {
		e.ticking = true
		e.stopTick = make(chan struct{})
		e.wg.Add(1)
		stop := e.stopTick
		e.a.goSafe("rules.ticker", func() { e.ticker(stop) })
	}
	if len(enabled) == 0 && e.ticking {
		e.ticking = false
		close(e.stopTick)
	}
	for _, r := range enabled {
		e.scheduleLocked(r.Folder, e.debounce)
	}
	watching := e.watching
	e.watching = len(watch) > 0
	e.mu.Unlock()

	if len(watch) > 0 {
		h := e.a.watchHub()
		h.setInternal(rulesWatchID, watch, e.onChange)
		// close may have run since the check above (the first arm runs in
		// the background) and found nothing to unsubscribe yet
		e.mu.Lock()
		closed := e.closed
		e.mu.Unlock()
		if closed {
			h.setInternal(rulesWatchID, nil, nil)
		}
	} else if watching {
		if v, ok := e.a.lookupState("watch"); ok {
			v.(*watchHub).setInternal(rulesWatchID, nil, nil)
		}
	}
}

func (e *rulesEngine) ticker(stop chan struct{}) {
	defer e.wg.Done()
	t := time.NewTicker(e.scanEvery)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-e.ctx.Done():
			return
		case <-t.C:
			e.mu.Lock()
			for _, r := range e.rules {
				if r.Enabled {
					e.scheduleLocked(r.Folder, 0)
				}
			}
			e.mu.Unlock()
		}
	}
}

// onChange is the watcher callback (must not block).
func (e *rulesEngine) onChange(dir string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, r := range e.rules {
		if r.Enabled && (dir == r.Folder || (r.Recursive && isWithin(dir, r.Folder))) {
			e.scheduleLocked(r.Folder, e.debounce)
		}
	}
}

// scheduleLocked runs folder's rules d after the last call (debounce).
func (e *rulesEngine) scheduleLocked(folder string, d time.Duration) {
	if e.closed {
		return
	}
	if t, ok := e.timers[folder]; ok {
		t.Stop()
	}
	var t *time.Timer
	t = time.AfterFunc(d, func() {
		e.mu.Lock()
		if e.closed || e.timers[folder] != t {
			e.mu.Unlock()
			return
		}
		delete(e.timers, folder)
		e.wg.Add(1)
		e.mu.Unlock()
		defer e.wg.Done()
		e.runFolder(folder)
	})
	e.timers[folder] = t
}

// runFolder runs every enabled rule of folder, in list order.
func (e *rulesEngine) runFolder(folder string) {
	e.runMu.Lock()
	defer e.runMu.Unlock()
	var rules []Rule
	e.mu.Lock()
	for _, r := range e.rules {
		if r.Enabled && r.Folder == folder {
			rules = append(rules, r)
		}
	}
	e.mu.Unlock()
	again := false
	for _, r := range rules {
		if e.ctx.Err() != nil {
			return
		}
		if !isDirPath(r.Folder) {
			continue
		}
		out := e.runRuleLocked(r, runAuto)
		again = again || out.again
	}
	if again {
		e.mu.Lock()
		e.scheduleLocked(folder, e.debounce)
		e.mu.Unlock()
	}
}

// ruleReadDirHook replaces os.ReadDir in ruleWalk (tests: a folder that
// does not answer).
var ruleReadDirHook atomic.Pointer[func(dir string) ([]os.DirEntry, error)]

func ruleReadDir(dir string) ([]os.DirEntry, error) {
	if h := ruleReadDirHook.Load(); h != nil {
		return (*h)(dir)
	}
	return os.ReadDir(dir)
}

type ruleWalkItem struct {
	path string
	fi   os.FileInfo
}

// ruleWalk lists root's items (recursive: subfolders too, breadth-first,
// skipping hidden folders, packages, symlinked folders and folders of a
// download in progress). dirs are the subfolders visited; complete is false
// when max was reached.
//
// A download in progress can be a folder: Safari keeps the partial file,
// already under its final name, inside "<name>.download". The bundle itself
// is skipped as an item (skipName), and its contents must never be reached
// either, even by a rule whose condition names .download items.
func ruleWalk(ctx context.Context, root string, recursive bool, max int) (items []ruleWalkItem, dirs []string, complete bool) {
	type lvl struct {
		dir   string
		depth int
	}
	queue := []lvl{{root, 0}}
	complete = true
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if ctx.Err() != nil {
			return items, dirs, false
		}
		des, err := ruleReadDir(cur.dir)
		if err != nil {
			continue
		}
		for _, de := range des {
			if len(items) >= max {
				return items, dirs, false
			}
			fi, err := de.Info()
			if err != nil {
				continue
			}
			p := filepath.Join(cur.dir, de.Name())
			items = append(items, ruleWalkItem{p, fi})
			if recursive && fi.IsDir() && !isPackageName(de.Name()) && !strings.HasPrefix(de.Name(), ".") && !ruleTempName(de.Name()) && cur.depth+1 < rulesWalkDepth {
				queue = append(queue, lvl{p, cur.depth + 1})
				dirs = append(dirs, p)
			}
		}
	}
	return items, dirs, complete
}

type ruleRunOut struct {
	processed int
	results   []RuleResult
	again     bool
}

// runRule runs rule now (manual runs).
func (e *rulesEngine) runRule(r Rule, mode runMode) ruleRunOut {
	e.runMu.Lock()
	defer e.runMu.Unlock()
	return e.runRuleLocked(r, mode)
}

func (e *rulesEngine) guardKey(id, p string) string { return id + "\x00" + p }

// candidates walks the rule's folder and returns the matching items.
func (e *rulesEngine) candidates(ctx context.Context, cr *compiledRule, mode runMode, now time.Time) (cands []*ruleItem, truncated bool) {
	items, _, complete := ruleWalk(ctx, cr.Folder, cr.Recursive, rulesWalkMax)
	var pre []ruleWalkItem
	e.mu.Lock()
	for k, until := range e.guard {
		if now.After(until) {
			delete(e.guard, k)
		}
	}
	base := e.base[cr.ID]
	memo := e.memo[cr.ID]
	if complete && mode == runAuto {
		present := make(map[string]bool, len(items))
		for _, it := range items {
			present[it.path] = true
		}
		if base != nil {
			for p := range base.paths {
				if !present[p] {
					delete(base.paths, p) // a new item with this name is new
				}
			}
		}
		for p := range memo {
			if !present[p] {
				delete(memo, p)
				e.memoDirty = true
			}
		}
	}
	for _, it := range items {
		if cr.skipName(filepath.Base(it.path)) {
			continue
		}
		if mode == runAuto {
			if cr.ApplyTo == "new" && base != nil && base.paths[it.path] {
				continue
			}
			if _, ok := e.guard[e.guardKey(cr.ID, it.path)]; ok {
				continue
			}
			if s, ok := memo[it.path]; ok && s.unchanged(it.fi) {
				continue
			}
		}
		pre = append(pre, it)
	}
	e.mu.Unlock()
	for _, it := range pre {
		if ctx.Err() != nil {
			break
		}
		name := filepath.Base(it.path)
		item := &ruleItem{path: it.path, name: name, fi: it.fi, isDir: it.fi.IsDir() && !isPackageName(name), metaFn: e.a.metaOne}
		if !cr.matches(item, now) {
			continue
		}
		if len(cands) >= rulesMaxFiles {
			truncated = true
			break
		}
		cands = append(cands, item)
	}
	return cands, truncated
}

func (e *rulesEngine) runRuleLocked(r Rule, mode runMode) ruleRunOut {
	var out ruleRunOut
	defer e.flushMemo()
	cr, err := compileRule(r)
	if err != nil {
		e.addLog(RuleLogEntry{RuleID: r.ID, Rule: r.Name, Path: r.Folder, Action: "run", Error: errMessage(err)})
		return out
	}
	ctx := e.ctx
	// ownership of an item by another rule (followLocked) is judged by the
	// loop guard as it stood when this run took its candidates: a run can
	// last longer than the guard
	start := time.Now()
	cands, truncated := e.candidates(ctx, cr, mode, start)
	out.again = truncated && mode == runAuto
	if len(cands) == 0 {
		return out
	}
	// wait until sizes are stable (downloads in progress); folders by
	// their whole tree (rules_settle.go)
	sigs := folderSigs(ctx, cands)
	if e.stableWait > 0 {
		select {
		case <-ctx.Done():
			return out
		case <-time.After(e.stableWait):
		}
	}
	stable := cands[:0]
	for _, it := range cands {
		fi, err := os.Lstat(it.path)
		if err != nil {
			continue
		}
		if it.fi.IsDir() && !folderSettled(it.path, sigs[it.path], it.fi, fi) ||
			!it.fi.IsDir() && (fi.Size() != it.fi.Size() || !fi.ModTime().Equal(it.fi.ModTime())) {
			out.again = true
			continue
		}
		it.fi = fi
		stable = append(stable, it)
	}
	x := &ruleExec{a: e.a, e: e, ctx: ctx, rule: cr, planned: map[string]bool{}}
	var finals []string
	var changes []ruleChange
	failed := map[string]bool{}
	for _, it := range stable {
		if ctx.Err() != nil {
			break
		}
		nProduced := len(x.produced)
		results, changed := x.apply(it.path)
		final := it.path
		for _, res := range results {
			if res.Error == "" && (res.Action == "move" || res.Action == "rename" || res.Action == "propose-place" && filepath.IsAbs(res.Target)) && res.Target != "" {
				final = res.Target
			}
		}
		if changed {
			out.processed++
		}
		out.results = append(out.results, results...)
		for _, res := range results {
			e.addLog(RuleLogEntry{RuleID: r.ID, Rule: r.Name, Path: res.Path, Action: res.Action, Target: res.Target, Error: res.Error})
		}
		if x.cut && !changed {
			// stopped (shutdown) before anything happened to the item: not
			// marked as handled, so the next start handles it
			break
		}
		finals = append(finals, final)
		if !changed && !x.cloudSkipped[it.path] && (ruleFailed(results) || x.noSuggestion[it.path]) {
			failed[final] = true
		}
		if changed || len(x.produced) > nProduced {
			changes = append(changes, ruleChange{src: it.path, srcFi: it.fi, final: final, produced: append([]string(nil), x.produced[nProduced:]...)})
		}
	}
	label := "Rule “" + r.Name + "”"
	if out.processed == 1 && len(stable) > 0 {
		label += ": “" + filepath.Base(stable[0].path) + "”"
	} else if out.processed > 1 {
		label += " (" + plural(out.processed, "item", "items") + ")"
	}
	e.a.recordRuleUndo(r.ID, label, x.steps)
	e.a.NotifyChanged(x.dirs...)

	now := time.Now()
	e.mu.Lock()
	memo := e.memo[r.ID]
	if memo == nil {
		memo = map[string]ruleSig{}
		e.memo[r.ID] = memo
	}
	total := e.memoTotalLocked()
	for _, p := range append(append([]string(nil), x.produced...), finals...) {
		e.guard[e.guardKey(r.ID, p)] = now.Add(e.loopGuard)
		e.memoNoteLocked(memo, p, ruleSig{cloudSkip: x.cloudSkipped[p], failed: failed[p]}, &total)
	}
	e.followLocked(r.ID, changes, start, now, &total)
	e.mu.Unlock()
	if out.processed > 0 {
		e.a.eventHub().Broadcast(map[string]any{"type": "rule", "id": r.ID, "rule": r.Name, "count": out.processed})
	}
	return out
}

// undoHold is how long holdUndone keeps a path from the rule at most (an
// undo that never returns, on a share that stopped answering).
const undoHold = 24 * time.Hour

// holdUndone keeps rule id's automatic runs off paths, which an undo of one
// of its runs is about to put back, until releaseUndone: the loop guard
// covers them from before the first step, so a run the restored items
// schedule (2 s debounce and 1 s stable wait, less than a long undo takes)
// or one that takes its candidates between a restore and the memo note does
// not handle them again.
func (e *rulesEngine) holdUndone(id string, paths []string) {
	until := time.Now().Add(undoHold)
	e.mu.Lock()
	for _, p := range paths {
		e.guard[e.guardKey(id, p)] = until
	}
	e.mu.Unlock()
}

// releaseUndone ends holdUndone; the memo note (noteUndone) has taken over
// for the items that came back.
func (e *rulesEngine) releaseUndone(id string, paths []string) {
	e.mu.Lock()
	for _, p := range paths {
		delete(e.guard, e.guardKey(id, p))
	}
	e.mu.Unlock()
}

// noteUndone records in rule id's memo the items of restored, which an undo
// of one of its runs put back (a move, rename or trash step undone), with
// their size and date as they are now. Without it the restored item is new
// to the rule (its old path left the memo and the baseline when the run
// moved it away) and an automatic run would handle it again within seconds
// (move, rename) or once the loop guard ran out (trash), so ⌘Z could not
// hold while the rule is on. The rule leaves the item alone until it
// changes; a manual run still handles it. Items of a rule that no longer
// exists are not noted. e may be nil (no engine: nothing to note).
func (e *rulesEngine) noteUndone(id string, restored map[string]bool) {
	if e == nil || len(restored) == 0 {
		return
	}
	e.mu.Lock()
	exists := false
	for _, r := range e.rules {
		if r.ID == id {
			exists = true
			break
		}
	}
	if !exists {
		e.mu.Unlock()
		return
	}
	memo := e.memo[id]
	if memo == nil {
		memo = map[string]ruleSig{}
		e.memo[id] = memo
	}
	total := e.memoTotalLocked()
	for p := range restored {
		e.memoNoteLocked(memo, p, ruleSig{}, &total)
	}
	e.mu.Unlock()
	e.flushMemo()
}

// ruleChange is what a run did to one item: src (srcFi: as the run found
// it) became final, and produced lists the items the run created from it
// (copies, archives, folders).
type ruleChange struct {
	src, final string
	srcFi      os.FileInfo
	produced   []string
}

// ruleFailed reports whether one of the results is an error.
func ruleFailed(results []RuleResult) bool {
	for _, res := range results {
		if res.Error != "" {
			return true
		}
	}
	return false
}

// memoNoteLocked stores p's current size and date in memo, with the flags
// of flags. Caller holds mu; total counts the entries of all rules.
func (e *rulesEngine) memoNoteLocked(memo map[string]ruleSig, p string, flags ruleSig, total *int) {
	fi, err := os.Lstat(p)
	if err != nil {
		return
	}
	sig := ruleSigOf(fi)
	sig.cloudSkip, sig.failed = flags.cloudSkip, flags.failed
	if old, ok := memo[p]; ok {
		if old != sig {
			memo[p] = sig
			e.memoDirty = true
		}
	} else if len(memo) < rulesMemoMax && *total < rulesMemoTotalMax {
		memo[p] = sig
		*total++
		e.memoDirty = true
	}
}

// followLocked carries the loop guard and the memo of other rules along with
// the items rule id just changed. An item another rule produced or handled,
// and that this run renamed, moved, changed or made something from, still
// counts as that rule's product: the rule leaves the result alone until it
// changes. Another rule owns src when its loop guard covered src when this
// run started (start), or when src is in its memo with the size and date
// this run found (it handled the item and nothing changed it since). The
// memo makes this hold when runs take longer than the guard (a shortcut over
// many files, a slow share, a folder only the periodic scan reaches).
// Without this, two rules whose actions match each other's results (a
// prefix and a suffix rename, moves back and forth between two rule
// folders, compress and extract) feed each other until a file system limit
// stops them, each round adding an undo entry. Caller holds mu.
func (e *rulesEngine) followLocked(id string, changes []ruleChange, start, now time.Time, total *int) {
	if len(changes) == 0 {
		return
	}
	srcs := make(map[string]bool, len(changes))
	for _, c := range changes {
		srcs[c.src] = true
	}
	guarded := map[string]map[string]bool{} // src → other rules whose guard covered it
	for k, until := range e.guard {
		rid, p, _ := strings.Cut(k, "\x00")
		if rid != id && srcs[p] && start.Before(until) {
			if guarded[p] == nil {
				guarded[p] = map[string]bool{}
			}
			guarded[p][rid] = true
		}
	}
	for _, c := range changes {
		owners := map[string]ruleSig{} // rule → its memo entry of src
		for rid := range guarded[c.src] {
			owners[rid] = e.memo[rid][c.src]
		}
		for rid, memo := range e.memo {
			if rid == id {
				continue
			}
			if s, ok := memo[c.src]; ok && c.srcFi != nil && s.sameItem(c.srcFi) {
				owners[rid] = s
			}
		}
		for rid, old := range owners {
			memo := e.memo[rid]
			if memo == nil {
				memo = map[string]ruleSig{}
				e.memo[rid] = memo
			}
			// a file the owner skipped because it was cloud-only stays due
			// for it once downloaded, and one whose actions failed is tried
			// again after a restart, wherever this run put it
			e.guard[e.guardKey(rid, c.final)] = now.Add(e.loopGuard)
			e.memoNoteLocked(memo, c.final, ruleSig{cloudSkip: old.cloudSkip, failed: old.failed}, total)
			for _, p := range c.produced {
				e.guard[e.guardKey(rid, p)] = now.Add(e.loopGuard)
				e.memoNoteLocked(memo, p, ruleSig{}, total)
			}
		}
	}
}

// RuleMatch is one item of a dry run.
type RuleMatch struct {
	Path    string          `json:"path"`
	Actions []RulePlanEntry `json:"actions"`
}

// RulePlanEntry is one planned action.
type RulePlanEntry struct {
	Type   string `json:"type"`
	Target string `json:"target,omitempty"`
	Error  string `json:"error,omitempty"`
}

// dryRun lists the items rule matches now with the planned targets.
func (e *rulesEngine) dryRun(ctx context.Context, r Rule) ([]RuleMatch, bool, error) {
	cr, err := compileRule(r)
	if err != nil {
		return nil, false, badRequest("%s", err.Error())
	}
	cands, truncated := e.candidates(ctx, cr, runManual, time.Now())
	x := &ruleExec{a: e.a, e: e, ctx: ctx, rule: cr, planned: map[string]bool{}, dry: true}
	out := make([]RuleMatch, 0, len(cands))
	for _, it := range cands {
		results, _ := x.apply(it.path)
		m := RuleMatch{Path: it.path, Actions: make([]RulePlanEntry, 0, len(results))}
		for _, res := range results {
			m.Actions = append(m.Actions, RulePlanEntry{Type: res.Action, Target: res.Target, Error: res.Error})
		}
		out = append(out, m)
	}
	return out, truncated, nil
}

func (e *rulesEngine) addLog(en RuleLogEntry) {
	if en.Time == 0 {
		en.Time = time.Now().UnixMilli()
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.log = append(e.log, en)
	if len(e.log) > rulesLogMax {
		e.log = append([]RuleLogEntry(nil), e.log[len(e.log)-rulesLogMax:]...)
	}
}

// logEntries returns the log, newest first.
func (e *rulesEngine) logEntries() []RuleLogEntry {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]RuleLogEntry, len(e.log))
	for i, en := range e.log {
		out[len(e.log)-1-i] = en
	}
	return out
}

// close stops timers, the ticker and running rules (API.Close).
func (e *rulesEngine) close() {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	e.closed = true
	for k, t := range e.timers {
		t.Stop()
		delete(e.timers, k)
	}
	if e.ticking {
		e.ticking = false
		close(e.stopTick)
	}
	watching := e.watching
	e.mu.Unlock()
	e.cancel()
	e.wg.Wait()
	// what the runs cut short by the shutdown handled is kept
	e.writeMemo(true)
	if watching {
		if v, ok := e.a.lookupState("watch"); ok {
			v.(*watchHub).setInternal(rulesWatchID, nil, nil)
		}
	}
}

// ruleFolders returns the folders of enabled rules (tests).
func (e *rulesEngine) ruleFolders() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []string
	for _, r := range e.rules {
		if r.Enabled {
			out = append(out, r.Folder)
		}
	}
	sort.Strings(out)
	return out
}
