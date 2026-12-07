package mind

// Learned working folders (1.1.2, DESIGN §19.18). Strom notices folders
// outside the watched roots where the user really works — visits in Strom,
// files opened/revealed/created/renamed/moved there, changes reported by the
// watcher, macOS last-used dates — and PROPOSES adding them to the watched
// roots (proposal kind "watch-folder"). Nothing is ever added silently.
//
// Signals are kept per folder in ConfigDir/mind/learn.json (folder paths,
// times and kinds only — never file names or contents), decay with a
// half-life of LearnHalfLife and are dropped after LearnKeep. A folder (or
// the deepest common parent covering LearnRollupShare of the activity of a
// subtree) qualifies when it was visited on LearnMinVisitDays different days
// or saw LearnMinActions file actions within LearnWindow. Safety limits:
// only folders inside the home (never ~/Library, ~/Applications, hidden
// folders, packages, ignored/cache folders, Strom's own folders, "off"
// folders) or on /Volumes/* (flagged "external", accepting needs confirm).

import (
	"encoding/json"
	"hash/fnv"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"strom/internal/safego"
	"strom/internal/store"
)

// Learner tunables — the one place for the defaults (tests lower them).
var (
	LearnWindow        = 14 * 24 * time.Hour // thresholds count signals within this window
	LearnHalfLife      = 14 * 24 * time.Hour // signal weight halves every 14 days
	LearnKeep          = 60 * 24 * time.Hour // older signals are dropped (weight < 0.05)
	LearnMinVisitDays  = 3                   // visited on ≥ 3 different days …
	LearnMinActions    = 3                   // … or ≥ 3 file actions inside it
	LearnVisitDebounce = 10 * time.Minute    // one visit per folder per 10 minutes
	LearnTransit       = 2 * time.Minute     // a visit followed this fast by a visit below it was a pass-through
	LearnRejectFor     = 60 * 24 * time.Hour // a rejected (or un-watched) folder isn't proposed again for 60 days
	LearnMaxOpen       = 2                   // open watch-folder proposals at a time
	LearnRollupShare   = 0.7                 // the deepest folder covering ≥ 70 % of a subtree's activity is proposed
	LearnConcentrated  = 0.5                 // a too-large folder: propose its child carrying ≥ 50 % instead
	LearnSpotlightMax  = 40                  // files per folder asked for kMDItemLastUsedDate
	LearnSpotlightGap  = 24 * time.Hour      // per folder
	LearnWatchMax      = 10                  // visited folders subscribed to the watcher
	learnMaxFolders    = 2000
	learnMaxEvents     = 300 // per folder
	maxNeverFolders    = 500
)

// learnSkipSegments are never proposed (besides the ignore globs, hidden
// and package segments).
var learnSkipSegments = map[string]bool{"cache": true, "caches": true, "tmp": true, "temp": true, "trash": true,
	"node_modules": true, "build": true, "deriveddata": true}

type learnEvent struct {
	T  int64  `json:"t"`  // ms (learner clock)
	Op string `json:"op"` // visit | open | edit | create | rename | move | used
}

type learnFolder struct {
	Events []learnEvent     `json:"events"`
	Used   map[string]int64 `json:"used,omitempty"` // fnv hash of a file name → last counted open/use (dedupe)
	MdAt   int64            `json:"mdAt,omitempty"` // last kMDItemLastUsedDate check
}

type learnState struct {
	Version int                     `json:"version"`
	Folders map[string]*learnFolder `json:"folders"`
	Removed map[string]int64        `json:"removed,omitempty"` // roots the user stopped watching → when
}

type learnPrev struct {
	path  string
	t     int64
	fresh bool // the visit created an event (not debounced)
}

func newLearnState() *learnState {
	return &learnState{Version: 1, Folders: map[string]*learnFolder{}, Removed: map[string]int64{}}
}

func (m *Mind) learnPath() string { return filepath.Join(m.dir, "learn.json") }

func (m *Mind) loadLearn() {
	st := newLearnState()
	var f learnState
	if _, err := store.LoadJSON(m.learnPath(), learnSpec, &f); err != nil {
		logf("mind: learn.json: %v", err)
	}
	for k, v := range f.Folders {
		if v != nil && filepath.IsAbs(k) {
			st.Folders[filepath.Clean(k)] = v
		}
	}
	for k, v := range f.Removed {
		st.Removed[k] = v
	}
	m.learnMu.Lock()
	m.learn = st
	m.learnMu.Unlock()
}

// saveLearn writes learn.json when it changed. Only Save calls it, under
// saveMu, so an older learn.json is never renamed over a newer one.
func (m *Mind) saveLearn() error {
	m.learnMu.Lock()
	if !m.learnDirty {
		m.learnMu.Unlock()
		return nil
	}
	m.pruneLearnLocked()
	b, _ := json.Marshal(m.learn)
	m.learnDirty = false
	m.learnMu.Unlock()
	if err := store.Save(m.learnPath(), learnSpec, b); err != nil {
		m.learnMu.Lock()
		m.learnDirty = true
		m.learnMu.Unlock()
		return err
	}
	excludeFromBackup(m.learnPath()) // replaced: set the Time Machine exclusion again (o_backup.go)
	return nil
}

// learnNow is the learner's clock (Mind's clock + the --test offset).
func (m *Mind) learnNow() time.Time {
	m.learnMu.Lock()
	off := m.learnOffset
	m.learnMu.Unlock()
	return m.now().Add(off)
}

// AdvanceLearnClock moves the learner's clock forward (smoke tests in
// --test mode simulate visits on several days). Returns the total offset.
func (m *Mind) AdvanceLearnClock(d time.Duration) time.Duration {
	m.learnMu.Lock()
	defer m.learnMu.Unlock()
	if d < 0 {
		m.learnOffset = 0
	} else {
		m.learnOffset += d
	}
	return m.learnOffset
}

// ------------------------------------------------------------- eligibility

// learnEligible reports whether dir may ever be proposed (and whether it is
// on an external volume). Cheap: path checks + the privacy level.
func (m *Mind) learnEligible(s Settings, dir string) (ok, external bool) {
	if !filepath.IsAbs(dir) {
		return false, false
	}
	dir = filepath.Clean(dir)
	home := m.opts.Home
	base := ""
	switch {
	case home != "" && home != "/" && dir != home && within(dir, home):
		base = home
	case strings.HasPrefix(dir, "/Volumes/"):
		rest := strings.TrimPrefix(dir, "/Volumes/")
		vol, sub, _ := strings.Cut(rest, "/")
		if vol == "" || sub == "" {
			return false, false // a volume root itself is never proposed
		}
		vr := "/Volumes/" + vol
		if t, err := filepath.EvalSymlinks(vr); err == nil && t == "/" {
			return false, false // the boot volume's alias
		}
		if home != "" && (within(home, dir) || within(dir, home)) {
			return false, false
		}
		base, external = vr, true
	default:
		return false, false
	}
	rel := strings.TrimPrefix(dir, base+"/")
	segs := strings.Split(rel, "/")
	if base == home && (segs[0] == "Library" || segs[0] == "Applications") {
		return false, false
	}
	for _, seg := range segs {
		if seg == "" || strings.HasPrefix(seg, ".") || isPackageName(seg) || learnSkipSegments[strings.ToLower(seg)] {
			return false, false
		}
		for _, pat := range s.Ignores {
			if strings.Contains(pat, "/") {
				continue
			}
			if hit, _ := filepath.Match(pat, seg); hit {
				return false, false
			}
		}
	}
	for _, pat := range s.Ignores {
		if strings.HasSuffix(pat, "/**") && within(dir, strings.TrimSuffix(pat, "/**")) {
			return false, false
		}
	}
	cfg := filepath.Dir(m.dir) // Strom's config dir (mind/ lives inside)
	if within(dir, m.dir) || within(dir, cfg) || (s.PackDir != "" && within(dir, s.PackDir)) {
		return false, false
	}
	if ai, _ := m.getModels().Allowed(dir); !ai {
		return false, false // privacy "off" (or under an off folder)
	}
	return true, external
}

func underAny(p string, dirs []string) bool {
	for _, d := range dirs {
		if within(p, d) {
			return true
		}
	}
	return false
}

// ------------------------------------------------------------- recording

// ObserveVisit records that the user navigated to dir in Strom (the listing
// handler calls it for user navigations only). Debounced per folder.
func (m *Mind) ObserveVisit(dir string) {
	dir = filepath.Clean(dir)
	if m.recordLearn(dir, "visit", "") {
		m.learnSpotlight(dir)
	}
}

// learnOp attributes a Strom operation to the folder where it happened.
func (m *Mind) learnOp(op string, paths []string) {
	var kind string
	switch op {
	case "open", "reveal":
		kind = "open"
	case "create", "copy":
		kind = "create"
	case "rename":
		kind = "rename"
	case "move":
		kind = "move"
	case "edit":
		kind = "edit"
	default:
		return
	}
	if len(paths) > 200 {
		paths = paths[:200]
	}
	done := map[string]bool{}
	for _, p := range paths {
		if p == "" || !filepath.IsAbs(p) {
			continue
		}
		p = filepath.Clean(p)
		dir := filepath.Dir(p)
		key := dir + "\x00" + filepath.Base(p)
		if done[key] {
			continue
		}
		done[key] = true
		m.recordLearn(dir, kind, filepath.Base(p))
	}
}

// learnWatchEvent: the watcher reported a change in dir. Counted as an
// "edit" of a visited folder, at most once per LearnVisitDebounce and not
// right after one of Strom's own operations there.
func (m *Mind) learnWatchEvent(dir string) {
	m.learnMu.Lock()
	hit := false
	for _, d := range m.learnWatch {
		if d == dir {
			hit = true
			break
		}
	}
	m.learnMu.Unlock()
	if hit {
		m.recordLearn(dir, "watch", "")
	}
}

// recordLearn stores one signal; true when a new visit event was stored.
func (m *Mind) recordLearn(dir, op, file string) bool {
	s := m.GetSettings()
	if !s.SuggestFolders || m.rootOf(s, dir) != "" {
		return false
	}
	if ok, _ := m.learnEligible(s, dir); !ok {
		return false
	}
	now := m.learnNow().UnixMilli()
	deb := LearnVisitDebounce.Milliseconds()
	m.learnMu.Lock()
	defer m.learnMu.Unlock()
	if m.learn == nil {
		m.learn = newLearnState()
	}
	f := m.learn.Folders[dir]
	if f == nil {
		if len(m.learn.Folders) >= learnMaxFolders {
			m.pruneLearnLocked()
			if len(m.learn.Folders) >= learnMaxFolders {
				m.dropWeakestFolderLocked()
			}
		}
		f = &learnFolder{}
		m.learn.Folders[dir] = f
	}
	switch op {
	case "visit":
		last := int64(0)
		for _, e := range f.Events {
			if e.Op == "visit" && e.T > last {
				last = e.T
			}
		}
		if last != 0 && now-last < deb && now >= last {
			m.learnPrev = learnPrev{dir, now, false}
			return false
		}
		// the previous visit was a pass-through to get here (parent → child)
		pv := m.learnPrev
		if pv.fresh && pv.path != dir && within(dir, pv.path) && now-pv.t <= LearnTransit.Milliseconds() {
			if pf := m.learn.Folders[pv.path]; pf != nil {
				for i := len(pf.Events) - 1; i >= 0; i-- {
					if pf.Events[i].Op == "visit" && pf.Events[i].T == pv.t {
						pf.Events = append(pf.Events[:i], pf.Events[i+1:]...)
						break
					}
				}
			}
		}
		m.learnPrev = learnPrev{dir, now, true}
	case "watch":
		for _, e := range f.Events {
			if e.Op != "visit" && e.Op != "used" && now-e.T < deb && now >= e.T {
				return false // Strom's own op (or a burst of changes) already counted
			}
		}
		op = "edit"
	default:
		if file != "" {
			h := nameHash(file)
			if f.Used == nil {
				f.Used = map[string]int64{}
			}
			if op == "open" {
				if t, ok := f.Used[h]; ok && now-t < deb && now >= t {
					return false // the same file again within 10 minutes
				}
			}
			f.Used[h] = now
		}
	}
	f.Events = append(f.Events, learnEvent{T: now, Op: op})
	if len(f.Events) > learnMaxEvents {
		f.Events = append([]learnEvent(nil), f.Events[len(f.Events)-learnMaxEvents:]...)
	}
	m.learnDirty = true
	if op == "visit" {
		m.learnWatchDirty = true // the visited set (watcher subscription) may change
	}
	return op == "visit"
}

func nameHash(name string) string {
	h := fnv.New64a()
	h.Write([]byte(name))
	return strconv.FormatUint(h.Sum64(), 36)
}

// learnSpotlight reads kMDItemLastUsedDate for the newest files of a visited
// folder (at most once per LearnSpotlightGap, ≤ LearnSpotlightMax files, one
// check at a time) and counts recent uses not seen before as "used".
func (m *Mind) learnSpotlight(dir string) {
	now := m.learnNow()
	m.learnMu.Lock()
	f := m.learn.Folders[dir]
	if f == nil || (f.MdAt != 0 && now.UnixMilli()-f.MdAt < LearnSpotlightGap.Milliseconds()) || m.learnMdBusy {
		m.learnMu.Unlock()
		return
	}
	f.MdAt = now.UnixMilli()
	m.learnMdBusy = true
	m.learnDirty = true
	m.learnMu.Unlock()
	run := func() {
		defer func() {
			m.learnMu.Lock()
			m.learnMdBusy = false
			m.learnMu.Unlock()
		}()
		des, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		type fe struct {
			p string
			t int64
		}
		var files []fe
		for _, de := range des {
			if strings.HasPrefix(de.Name(), ".") || !de.Type().IsRegular() {
				continue
			}
			if fi, err := de.Info(); err == nil {
				files = append(files, fe{filepath.Join(dir, de.Name()), fi.ModTime().UnixMilli()})
			}
		}
		sort.Slice(files, func(i, j int) bool {
			if files[i].t != files[j].t {
				return files[i].t > files[j].t
			}
			return files[i].p < files[j].p
		})
		if len(files) > LearnSpotlightMax {
			files = files[:LearnSpotlightMax]
		}
		if len(files) == 0 {
			return
		}
		paths := make([]string, len(files))
		for i, x := range files {
			paths[i] = x.p
		}
		attrs := m.opts.Metadata.Attrs(bg(), paths)
		cut := now.Add(-LearnWindow).UnixMilli()
		deb := LearnVisitDebounce.Milliseconds()
		m.learnMu.Lock()
		defer m.learnMu.Unlock()
		f := m.learn.Folders[dir]
		if f == nil {
			return
		}
		for _, p := range paths {
			a, ok := attrs[p]
			if !ok || a.LastUsed.IsZero() {
				continue
			}
			t := a.LastUsed.UnixMilli()
			if t < cut || t > now.UnixMilli()+deb {
				continue
			}
			h := nameHash(filepath.Base(p))
			if f.Used == nil {
				f.Used = map[string]int64{}
			}
			if seen, ok := f.Used[h]; ok && t <= seen+deb {
				continue // already counted (e.g. opened in Strom)
			}
			f.Used[h] = t
			f.Events = append(f.Events, learnEvent{T: t, Op: "used"})
			m.learnDirty = true
		}
	}
	if m.opts.NoWatch {
		run()
		return
	}
	safego.Go("mind.learn", run)
}

// pruneLearnLocked drops old signals, empty folders and stale removals.
func (m *Mind) pruneLearnLocked() {
	if m.learn == nil {
		return
	}
	now := m.now().Add(m.learnOffset).UnixMilli()
	cut := now - LearnKeep.Milliseconds()
	for k, f := range m.learn.Folders {
		kept := f.Events[:0]
		for _, e := range f.Events {
			if e.T >= cut {
				kept = append(kept, e)
			}
		}
		f.Events = kept
		for h, t := range f.Used {
			if t < cut {
				delete(f.Used, h)
			}
		}
		if len(f.Events) == 0 && (f.MdAt == 0 || f.MdAt < cut) {
			delete(m.learn.Folders, k)
		}
	}
	for k, t := range m.learn.Removed {
		if now-t > LearnRejectFor.Milliseconds() {
			delete(m.learn.Removed, k)
		}
	}
}

func (m *Mind) dropWeakestFolderLocked() {
	now := m.now().Add(m.learnOffset)
	weakest, ww := "", math.MaxFloat64
	for k, f := range m.learn.Folders {
		w := 0.0
		for _, e := range f.Events {
			w += decayWeight(now, e.T)
		}
		if w < ww || (w == ww && k < weakest) {
			weakest, ww = k, w
		}
	}
	delete(m.learn.Folders, weakest)
}

func decayWeight(now time.Time, t int64) float64 {
	age := float64(now.UnixMilli()-t) / float64(LearnHalfLife.Milliseconds())
	if age < 0 {
		age = 0
	}
	return math.Pow(0.5, age)
}

// ------------------------------------------------------------- settings

// learnSettingsChanged reacts to roots.json changes: un-watched roots are
// suppressed for LearnRejectFor, folders removed from the never list may be
// proposed again, suggestions off clears the signals, and open watch-folder
// proposals that became invalid are marked stale.
func (m *Mind) learnSettingsChanged(old, nu Settings) {
	now := m.learnNow().UnixMilli()
	m.learnMu.Lock()
	if m.learn == nil {
		m.learn = newLearnState()
	}
	for _, r := range old.Roots {
		if !containsStr(nu.Roots, r) {
			m.learn.Removed[r] = now
			m.learnDirty = true
		}
	}
	for _, r := range nu.Roots {
		if _, ok := m.learn.Removed[r]; ok {
			delete(m.learn.Removed, r)
			m.learnDirty = true
		}
	}
	if !nu.SuggestFolders && len(m.learn.Folders) > 0 {
		m.learn.Folders = map[string]*learnFolder{}
		m.learnDirty = true
	}
	m.learnWatchDirty = true
	m.learnMu.Unlock()
	m.mu.Lock()
	for _, x := range old.Never {
		if !containsStr(nu.Never, x) {
			delete(m.rejected, PropWatchFolder+"|"+x)
		}
	}
	changed := m.staleWatchLocked()
	open := len(m.openLocked())
	m.mu.Unlock()
	if changed {
		m.emit("proposals", map[string]any{"open": open})
	}
}

// staleWatchLocked marks open watch-folder proposals that are blocked now.
func (m *Mind) staleWatchLocked() bool {
	changed := false
	s := m.GetSettings()
	for _, p := range m.props {
		if p.Status != StatusOpen || p.Kind != PropWatchFolder {
			continue
		}
		bad := m.watchBlockedLocked(p.Folder) != ""
		if !bad {
			if fi, err := os.Stat(p.Folder); err != nil || !fi.IsDir() {
				bad = true
			} else if ok, _ := m.learnEligible(s, p.Folder); !ok {
				bad = true
			}
		}
		if bad {
			p.Status, p.Decided = StatusStale, m.nowMs()
			m.dirty = true
			changed = true
		}
	}
	return changed
}

// watchBlockedLocked returns why dir must not be proposed now ("" = may).
func (m *Mind) watchBlockedLocked(dir string) string {
	s := m.GetSettings()
	switch {
	case !s.SuggestFolders:
		return "off"
	case underAny(dir, s.Never):
		return "never"
	case m.rootOf(s, dir) != "":
		return "watched"
	}
	now := m.learnNow().UnixMilli()
	if t, ok := m.rejected[PropWatchFolder+"|"+dir]; ok && now-t < LearnRejectFor.Milliseconds() {
		return "rejected"
	}
	m.learnMu.Lock()
	t, ok := m.learn.Removed[dir]
	m.learnMu.Unlock()
	if ok && now-t < LearnRejectFor.Milliseconds() {
		return "removed"
	}
	return ""
}

// RootSources labels every watched root: "default" (Strom's default
// roots), "learned" (accepted watch-folder proposal) or "user".
func (m *Mind) RootSources() map[string]string {
	s := m.GetSettings()
	def := m.defaultSettings().Roots
	out := map[string]string{}
	for _, r := range s.Roots {
		switch {
		case containsStr(s.Learned, r):
			out[r] = "learned"
		case containsStr(def, r):
			out[r] = "default"
		default:
			out[r] = "user"
		}
	}
	return out
}

// ------------------------------------------------------------- watcher

// learnWatchDirs are the visited folders (outside the roots) subscribed to
// the internal watcher, strongest first.
func (m *Mind) learnWatchDirs() []string {
	s := m.GetSettings()
	if !s.SuggestFolders {
		return nil
	}
	now := m.learnNow()
	cut := now.Add(-LearnWindow).UnixMilli()
	type fw struct {
		p string
		w float64
	}
	var list []fw
	m.learnMu.Lock()
	for p, f := range m.learn.Folders {
		w, visited := 0.0, false
		for _, e := range f.Events {
			w += decayWeight(now, e.T)
			if e.Op == "visit" && e.T >= cut {
				visited = true
			}
		}
		if visited {
			list = append(list, fw{p, w})
		}
	}
	m.learnMu.Unlock()
	sort.Slice(list, func(i, j int) bool {
		if list[i].w != list[j].w {
			return list[i].w > list[j].w
		}
		return list[i].p < list[j].p
	})
	var out []string
	for _, x := range list {
		if len(out) >= LearnWatchMax {
			break
		}
		if m.rootOf(s, x.p) != "" {
			continue
		}
		if ok, ext := m.learnEligible(s, x.p); !ok || ext {
			continue // external volumes are not watched automatically
		}
		if fi, err := os.Stat(x.p); err == nil && fi.IsDir() {
			out = append(out, x.p)
		}
	}
	sort.Strings(out)
	m.learnMu.Lock()
	m.learnWatch = out
	m.learnWatchDirty = false
	m.learnMu.Unlock()
	return out
}

func (m *Mind) learnWatchStale() bool {
	m.learnMu.Lock()
	defer m.learnMu.Unlock()
	return m.learnWatchDirty
}

// ------------------------------------------------------------- candidates

type learnAgg struct {
	days    map[string]bool
	ops     map[string]int // within the window
	actions int
	w       float64 // decayed weight of all signals
}

func (a *learnAgg) add(b *learnAgg) {
	for d := range b.days {
		a.days[d] = true
	}
	for k, v := range b.ops {
		a.ops[k] += v
	}
	a.actions += b.actions
	a.w += b.w
}

func newAgg() *learnAgg { return &learnAgg{days: map[string]bool{}, ops: map[string]int{}} }

func (a *learnAgg) qualifies() bool {
	return len(a.days) >= LearnMinVisitDays || a.actions >= LearnMinActions
}

// learnCandidates computes watch-folder proposals (not yet added): see the
// file comment for the rules. Runs without m.mu.
func (m *Mind) learnCandidates() []*Proposal {
	s := m.GetSettings()
	if !s.SuggestFolders {
		return nil
	}
	now := m.learnNow()
	cut := now.Add(-LearnWindow).UnixMilli()
	own := map[string]*learnAgg{}
	m.learnMu.Lock()
	for p, f := range m.learn.Folders {
		a := newAgg()
		for _, e := range f.Events {
			a.w += decayWeight(now, e.T)
			if e.T < cut || e.T > now.UnixMilli()+LearnVisitDebounce.Milliseconds() {
				continue
			}
			if e.Op == "visit" {
				a.days[time.UnixMilli(e.T).In(time.Local).Format("2006-01-02")] = true
			} else {
				a.ops[e.Op]++
				a.actions++
			}
		}
		if a.w > 0 {
			own[p] = a
		}
	}
	m.learnMu.Unlock()

	// the subtree tree: every eligible folder and its eligible ancestors up to
	// the home / volume (exclusive) and not above a watched root's parent
	agg := map[string]*learnAgg{}
	children := map[string]map[string]bool{}
	eligible := map[string]bool{}
	isEligible := func(p string) bool {
		if v, ok := eligible[p]; ok {
			return v
		}
		ok, _ := m.learnEligible(s, p)
		ok = ok && m.rootOf(s, p) == ""
		if ok {
			for _, r := range s.Roots {
				if rp := filepath.Dir(r); rp != p && within(rp, p) {
					ok = false // above a watched root's parent
					break
				}
			}
		}
		eligible[p] = ok
		return ok
	}
	for _, p := range sortedKeys(own) {
		if underAny(p, s.Never) || !isEligible(p) {
			continue
		}
		cur, child := p, ""
		for isEligible(cur) {
			a := agg[cur]
			if a == nil {
				a = newAgg()
				agg[cur] = a
			}
			a.add(own[p])
			if child != "" {
				if children[cur] == nil {
					children[cur] = map[string]bool{}
				}
				children[cur][child] = true
			}
			parent := filepath.Dir(cur)
			if parent == cur {
				break
			}
			cur, child = parent, cur
		}
	}
	var tops []string
	for p := range agg {
		if _, ok := agg[filepath.Dir(p)]; !ok {
			tops = append(tops, p)
		}
	}
	sort.Strings(tops)

	// blocked state (rejected/never/removed) needs m.mu; open ones are deduped later
	m.mu.RLock()
	blocked := map[string]string{}
	openWatch := map[string]bool{}
	for p := range agg {
		blocked[p] = m.watchBlockedLocked(p)
	}
	for _, q := range m.props {
		if q.Status == StatusOpen && q.Kind == PropWatchFolder {
			openWatch[q.Folder] = true
		}
	}
	m.mu.RUnlock()

	kidsOf := func(p string) []string {
		var out []string
		for c := range children[p] {
			if agg[c].qualifies() {
				out = append(out, c)
			}
		}
		sort.Slice(out, func(i, j int) bool {
			if agg[out[i]].w != agg[out[j]].w {
				return agg[out[i]].w > agg[out[j]].w
			}
			return out[i] < out[j]
		})
		return out
	}
	// descend: the deepest qualifying folder covering ≥ LearnRollupShare of top's weight
	descend := func(top string) string {
		cur := top
		for {
			next := ""
			for _, c := range kidsOf(cur) {
				if agg[c].w >= LearnRollupShare*agg[top].w {
					next = c
					break
				}
			}
			if next == "" {
				return cur
			}
			cur = next
		}
	}
	var picked []string
	var pick func(top string, depth int)
	pick = func(top string, depth int) {
		if depth > 32 || !agg[top].qualifies() {
			return
		}
		c := descend(top)
		if openWatch[c] {
			return
		}
		if blocked[c] != "" {
			for _, k := range kidsOf(c) { // e.g. the common parent was rejected: its busy children may still be proposed
				pick(k, depth+1)
			}
			return
		}
		if fi, err := os.Stat(c); err != nil || !fi.IsDir() {
			return
		}
		if m.learnTooBig(s, c) {
			for cur := c; ; {
				ks := kidsOf(cur)
				if len(ks) == 0 || agg[ks[0]].w < LearnConcentrated*agg[cur].w {
					return
				}
				cur = ks[0]
				if blocked[cur] != "" || openWatch[cur] {
					return
				}
				if !m.learnTooBig(s, cur) {
					picked = append(picked, cur)
					return
				}
			}
		}
		picked = append(picked, c)
	}
	for _, t := range tops {
		pick(t, 0)
	}

	// Extra (on-demand) roots: a folder inside one → propose promoting that root
	ps := m.passages()
	ps.mu.RLock()
	extras := make([]string, 0, len(ps.extra))
	for r := range ps.extra {
		extras = append(extras, r)
	}
	ps.mu.RUnlock()
	sort.Strings(extras)

	seen := map[string]bool{}
	var out []*Proposal
	for _, c := range picked {
		folder, promote := c, false
		for _, e := range extras {
			if within(c, e) {
				folder, promote = e, true
				break
			}
		}
		if seen[folder] || openWatch[folder] {
			continue
		}
		seen[folder] = true
		ok, external := m.learnEligible(s, folder)
		if !ok || m.rootOf(s, folder) != "" {
			continue
		}
		if folder != c {
			m.mu.RLock()
			b := m.watchBlockedLocked(folder)
			m.mu.RUnlock()
			if b != "" {
				continue
			}
		}
		a := agg[c]
		out = append(out, m.watchProposal(s, folder, a, external, promote, len(children[c])))
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Confidence > out[j].Confidence })
	return out
}

// learnTooBig reports whether dir holds more than the per-root file cap
// (bounded walk, cached for 6 hours).
func (m *Mind) learnTooBig(s Settings, dir string) bool {
	limit := s.MaxFilesPerRoot
	if limit <= 0 {
		limit = 200000
	}
	now := m.now()
	m.learnMu.Lock()
	if c, ok := m.learnCount[dir]; ok && now.Sub(c.at) < 6*time.Hour && c.limit == limit {
		m.learnMu.Unlock()
		return c.big
	}
	m.learnMu.Unlock()
	n := 0
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if p != dir && (strings.HasPrefix(d.Name(), ".") || walkSkipped(s, d.Name())) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if p == dir {
			return nil
		}
		n++
		if n > limit {
			return filepath.SkipAll
		}
		if d.IsDir() && isPackageName(d.Name()) {
			return filepath.SkipDir
		}
		return nil
	})
	big := n > limit
	m.learnMu.Lock()
	if m.learnCount == nil {
		m.learnCount = map[string]learnCountEntry{}
	}
	m.learnCount[dir] = learnCountEntry{at: now, limit: limit, big: big}
	m.learnMu.Unlock()
	return big
}

type learnCountEntry struct {
	at    time.Time
	limit int
	big   bool
}

// tilde shortens a path below the home to ~/….
func (m *Mind) tilde(p string) string {
	h := m.opts.Home
	if h != "" && h != "/" && within(p, h) {
		return "~" + strings.TrimPrefix(p, h)
	}
	return p
}

// PrivacyLabel is the inbox text of a privacy level.
func PrivacyLabel(level string) string {
	switch level {
	case "cloud":
		return "Cloud — cloud models allowed"
	case "off":
		return "Off — no AI"
	}
	return "Local — local models only"
}

func (m *Mind) watchProposal(s Settings, folder string, a *learnAgg, external, promote bool, subfolders int) *Proposal {
	level := "local"
	if _, cloud := m.getModels().Allowed(folder); cloud {
		level = "cloud"
	}
	var parts []string
	if n := len(a.days); n > 0 {
		parts = append(parts, sprintf("visited on %d %s", n, plural(n, "day", "days")))
	}
	if n := a.ops["open"] + a.ops["used"]; n > 0 {
		parts = append(parts, sprintf("opened %d %s", n, plural(n, "file", "files")))
	}
	if n := a.ops["edit"]; n > 0 {
		parts = append(parts, sprintf("files changed %d %s", n, plural(n, "time", "times")))
	}
	if n := a.ops["create"]; n > 0 {
		parts = append(parts, sprintf("created %d %s", n, plural(n, "item", "items")))
	}
	if n := a.ops["rename"] + a.ops["move"]; n > 0 {
		parts = append(parts, sprintf("renamed or moved %d %s", n, plural(n, "item", "items")))
	}
	summary := strings.Join(parts, ", ")
	if summary != "" {
		summary = strings.ToUpper(summary[:1]) + summary[1:]
	}
	ev := append([]string(nil), parts...)
	if subfolders > 1 {
		ev = append(ev, sprintf("activity spread over %d subfolders", subfolders))
	}
	label := PrivacyLabel(level)
	detail := summary + " in the last " + strconv.Itoa(int(LearnWindow/(24*time.Hour))) + " days. It will be " + label + "."
	if promote {
		detail += " Strom already reads it on demand for Chat; watching it keeps it up to date."
	}
	if external {
		detail += " External drive — confirm before Strom reads it."
		ev = append(ev, "external drive or network mount")
	}
	score := float64(len(a.days)) + float64(a.actions)
	conf := math.Min(0.95, 0.6+0.03*math.Max(0, score-3))
	conf = math.Round(conf*1000) / 1000
	p := &Proposal{Kind: PropWatchFolder, Folder: folder, Targets: []string{},
		Title:  "You often work in " + m.tilde(folder) + " — include it in Strom Mind?",
		Detail: detail, Evidence: ev, Confidence: conf, CreatedBy: "learning",
		Privacy: level, PrivacyLabel: label, External: external, Promote: promote,
		Features: []string{"folder:" + folder}}
	return p
}

// addWatchProposalsLocked stales invalid open watch-folder proposals and
// adds candidates while fewer than LearnMaxOpen are open.
func (m *Mind) addWatchProposalsLocked(cands []*Proposal) int {
	m.staleWatchLocked()
	open := 0
	for _, p := range m.props {
		if p.Status == StatusOpen && p.Kind == PropWatchFolder {
			open++
		}
	}
	added := 0
	for _, c := range cands {
		if open >= LearnMaxOpen {
			break
		}
		if st := m.addLocked(c, capInbox); st != nil {
			open++
			added++
		}
	}
	return added
}

// ------------------------------------------------------------- accept

// applyWatchFolder adds the proposal's folder to the watched roots (source
// "learned") and queues it for background indexing (load policy applies).
func (m *Mind) applyWatchFolder(p *Proposal, opt AcceptOptions) (AcceptResult, error) {
	dir := p.Folder
	fi, err := os.Stat(dir)
	if err != nil || !fi.IsDir() {
		return AcceptResult{}, errBad("“%s” no longer exists", filepath.Base(dir))
	}
	s := m.GetSettings()
	ok, external := m.learnEligible(s, dir)
	if !ok {
		return AcceptResult{}, errBad("Strom Mind can't watch %s (its privacy is Off, or it is a system, hidden or app folder)", m.tilde(dir))
	}
	if (external || p.External) && !opt.Confirm {
		return AcceptResult{}, ErrNeedsConfirm
	}
	u := &AcceptUndo{Folder: dir, Time: m.nowMs()}
	if m.rootOf(s, dir) == "" {
		u.AddedRoot = true
		roots := append(append([]string{}, s.Roots...), dir)
		learned := append(append([]string{}, s.Learned...), dir)
		if _, err := m.UpdateSettings(SettingsPatch{Roots: roots, Learned: learned}); err != nil {
			return AcceptResult{}, err
		}
	}
	// on-demand roots inside are now watched
	ps := m.passages()
	ps.mu.Lock()
	for r := range ps.extra {
		if within(r, dir) {
			if u.Extra == nil {
				u.Extra = map[string]int64{}
			}
			u.Extra[r] = ps.extra[r]
			delete(ps.extra, r)
			ps.dirty = true
		}
	}
	ps.mu.Unlock()
	m.learnMu.Lock()
	for k := range m.learn.Folders {
		if within(k, dir) {
			delete(m.learn.Folders, k)
		}
	}
	m.learnDirty, m.learnWatchDirty = true, true
	m.learnMu.Unlock()
	queue := func() int {
		n := m.queueUnder(dir)
		select {
		case m.ps.wake <- struct{}{}:
		default:
		}
		return n
	}
	res := AcceptResult{Paths: []string{dir}, undo: u}
	if m.opts.NoWatch {
		n := queue()
		res.Result = sprintf("Strom Mind now watches %s (%d %s queued for indexing)", m.tilde(dir), n, plural(n, "file", "files"))
	} else {
		safego.Go("mind.queue", func() { queue() })
		res.Result = sprintf("Strom Mind now watches %s — indexing in the background", m.tilde(dir))
	}
	return res, nil
}
