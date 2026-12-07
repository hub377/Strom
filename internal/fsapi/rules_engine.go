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
// is skipped while its size and mtime are unchanged), evaluate the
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
// The log (last rulesLogMax entries) is kept in memory only.

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"

	"strom/internal/platform"
)

// Tunables (tests shorten them before creating the API).
var (
	rulesDebounce     = 2 * time.Second
	rulesScanInterval = 5 * time.Minute
	rulesStableWait   = 1 * time.Second
	rulesLoopGuard    = 60 * time.Second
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
	rulesWatchID         = "rules"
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
	cur.cloudSkip = s.cloudSkip
	if cur != s {
		return false
	}
	return !s.cloudSkip || fi.IsDir() || platform.IsDataless(fi)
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

	saveMu sync.Mutex // serialises save+arm

	mu       sync.Mutex
	rules    []Rule
	base     map[string]*ruleBaseline
	timers   map[string]*time.Timer
	guard    map[string]time.Time
	memo     map[string]map[string]ruleSig
	log      []RuleLogEntry
	closed   bool
	ticking  bool
	stopTick chan struct{}
	watching bool

	runMu sync.Mutex // one rule run at a time
	wg    sync.WaitGroup
}

func (a *API) rulesEngine() *rulesEngine {
	root := a.Context() // outside State's lock (State is not reentrant)
	return a.State("rules", func() any {
		ctx, cancel := context.WithCancel(root)
		e := &rulesEngine{a: a, debounce: rulesDebounce, scanEvery: rulesScanInterval,
			stableWait: rulesStableWait, loopGuard: rulesLoopGuard, ctx: ctx, cancel: cancel,
			base: map[string]*ruleBaseline{}, timers: map[string]*time.Timer{},
			guard: map[string]time.Time{}, memo: map[string]map[string]ruleSig{}}
		e.shortcut = a.runShortcut
		if rulesShortcutHook != nil {
			e.shortcut = rulesShortcutHook
		}
		return e
	}).(*rulesEngine)
}

// start loads rules.json and arms the enabled rules.
func (e *rulesEngine) start() {
	rules := e.a.loadRules()
	e.saveMu.Lock()
	defer e.saveMu.Unlock()
	e.mu.Lock()
	e.rules = rules
	e.mu.Unlock()
	e.arm()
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
func (e *rulesEngine) save(in []Rule) ([]Rule, error) {
	e.saveMu.Lock()
	defer e.saveMu.Unlock()
	prev := e.snapshot()
	rules, err := e.a.validateRules(in, prev, time.Now())
	if err != nil {
		return nil, err
	}
	if err := e.a.saveRules(rules); err != nil {
		return nil, err
	}
	old := map[string]Rule{}
	for _, r := range prev {
		old[r.ID] = r
	}
	e.mu.Lock()
	e.rules = rules
	for _, r := range rules {
		o, ok := old[r.ID]
		o.EnabledAt, r.EnabledAt = 0, 0
		if !ok || !reflect.DeepEqual(o, r) {
			delete(e.memo, r.ID) // definition changed: handle everything again
		}
	}
	e.mu.Unlock()
	e.arm()
	return rules, nil
}

// arm rebuilds baselines, watcher subscriptions and the periodic scan,
// and schedules a run of every enabled folder. Caller holds saveMu.
func (e *rulesEngine) arm() {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	var enabled []Rule
	for _, r := range e.rules {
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
	for id := range e.memo {
		if !keep[id] {
			delete(e.memo, id)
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

	e.mu.Lock()
	if e.closed {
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
		e.a.watchHub().setInternal(rulesWatchID, watch, e.onChange)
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
		des, err := os.ReadDir(cur.dir)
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
	cr, err := compileRule(r)
	if err != nil {
		e.addLog(RuleLogEntry{RuleID: r.ID, Rule: r.Name, Path: r.Folder, Action: "run", Error: errMessage(err)})
		return out
	}
	ctx := e.ctx
	cands, truncated := e.candidates(ctx, cr, mode, time.Now())
	out.again = truncated && mode == runAuto
	if len(cands) == 0 {
		return out
	}
	// wait until sizes are stable (downloads in progress)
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
		if !it.fi.IsDir() && (fi.Size() != it.fi.Size() || !fi.ModTime().Equal(it.fi.ModTime())) {
			out.again = true
			continue
		}
		it.fi = fi
		stable = append(stable, it)
	}
	x := &ruleExec{a: e.a, e: e, ctx: ctx, rule: cr, planned: map[string]bool{}}
	var finals []string
	for _, it := range stable {
		if ctx.Err() != nil {
			break
		}
		results, changed := x.apply(it.path)
		final := it.path
		for _, res := range results {
			if res.Error == "" && (res.Action == "move" || res.Action == "rename" || res.Action == "propose-place" && filepath.IsAbs(res.Target)) && res.Target != "" {
				final = res.Target
			}
		}
		finals = append(finals, final)
		if changed {
			out.processed++
		}
		out.results = append(out.results, results...)
		for _, res := range results {
			e.addLog(RuleLogEntry{RuleID: r.ID, Rule: r.Name, Path: res.Path, Action: res.Action, Target: res.Target, Error: res.Error})
		}
	}
	label := "Rule “" + r.Name + "”"
	if out.processed == 1 && len(stable) > 0 {
		label += ": “" + filepath.Base(stable[0].path) + "”"
	} else if out.processed > 1 {
		label += " (" + plural(out.processed, "item", "items") + ")"
	}
	e.a.recordRuleUndo(label, x.steps)
	e.a.NotifyChanged(x.dirs...)

	now := time.Now()
	e.mu.Lock()
	memo := e.memo[r.ID]
	if memo == nil {
		memo = map[string]ruleSig{}
		e.memo[r.ID] = memo
	}
	for _, p := range append(append([]string(nil), x.produced...), finals...) {
		e.guard[e.guardKey(r.ID, p)] = now.Add(e.loopGuard)
		if fi, err := os.Lstat(p); err == nil && len(memo) < rulesMemoMax {
			sig := ruleSigOf(fi)
			sig.cloudSkip = x.cloudSkipped[p]
			memo[p] = sig
		}
	}
	e.mu.Unlock()
	if out.processed > 0 {
		e.a.eventHub().Broadcast(map[string]any{"type": "rule", "id": r.ID, "rule": r.Name, "count": out.processed})
	}
	return out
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
