package mind

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// privacyModels: Lexical with per-folder privacy levels (inherited).
type privacyModels struct {
	Lexical
	off, cloud []string
}

func (p privacyModels) Allowed(path string) (bool, bool) {
	if underAny(path, p.off) {
		return false, false
	}
	if underAny(path, p.cloud) {
		return true, true
	}
	return true, false
}

func (f *fix) mkdir(rel string) string {
	f.t.Helper()
	p := filepath.Join(f.home, rel)
	if err := os.MkdirAll(p, 0o755); err != nil {
		f.t.Fatal(err)
	}
	return p
}

// visitDays visits dir once a day on n consecutive days (clock moves 24 h after each visit).
func (f *fix) visitDays(dir string, n int) {
	for i := 0; i < n; i++ {
		f.m.ObserveVisit(dir)
		f.clock.add(24 * time.Hour)
	}
}

func (f *fix) watchProps(status string) []Proposal {
	var out []Proposal
	for _, p := range f.m.Proposals(status, 0) {
		if p.Kind == PropWatchFolder {
			out = append(out, p)
		}
	}
	return out
}

func (f *fix) proposeWatch() []Proposal {
	f.t.Helper()
	f.m.GenerateProposals()
	return f.watchProps("open")
}

func folders(ps []Proposal) []string {
	var out []string
	for _, p := range ps {
		out = append(out, p.Folder)
	}
	return out
}

func (f *fix) learnEvents(dir string) []learnEvent {
	f.m.learnMu.Lock()
	defer f.m.learnMu.Unlock()
	if lf := f.m.learn.Folders[dir]; lf != nil {
		return append([]learnEvent(nil), lf.Events...)
	}
	return nil
}

func TestLearnSignalsDebounceAndDecay(t *testing.T) {
	f := newFix(t)
	dir := f.mkdir("Projects/Harbor")
	f.m.ObserveVisit(dir)
	f.clock.add(5 * time.Minute)
	f.m.ObserveVisit(dir) // debounced (10 min)
	if n := len(f.learnEvents(dir)); n != 1 {
		t.Fatalf("visits after debounce = %d, want 1", n)
	}
	f.clock.add(6 * time.Minute)
	f.m.ObserveVisit(dir)
	if n := len(f.learnEvents(dir)); n != 2 {
		t.Fatalf("visits = %d, want 2", n)
	}
	// the same file opened twice within 10 minutes counts once; another file counts
	file := f.write("Projects/Harbor/Notes.txt", "x", 0)
	f.m.ObserveOp("open", []string{file})
	f.m.ObserveOp("open", []string{file})
	f.m.ObserveOp("reveal", []string{f.write("Projects/Harbor/Crew.md", "x", 0)})
	opens := 0
	for _, e := range f.learnEvents(dir) {
		if e.Op == "open" {
			opens++
		}
	}
	if opens != 2 {
		t.Fatalf("opens = %d, want 2", opens)
	}
	// decay: half-life 14 days
	now := f.clock.now()
	if w := decayWeight(now, now.Add(-LearnHalfLife).UnixMilli()); w < 0.49 || w > 0.51 {
		t.Fatalf("weight after one half-life = %v", w)
	}
	if w := decayWeight(now, now.UnixMilli()); w != 1 {
		t.Fatalf("fresh weight = %v", w)
	}
	// signals older than LearnKeep are dropped
	f.clock.add(LearnKeep + time.Hour)
	f.m.learnMu.Lock()
	f.m.pruneLearnLocked()
	_, kept := f.m.learn.Folders[dir]
	f.m.learnMu.Unlock()
	if kept {
		t.Fatal("old signals were not pruned")
	}
}

func TestLearnThresholdVisitDays(t *testing.T) {
	f := newFix(t)
	dir := f.mkdir("Projects/Harbor")
	f.visitDays(dir, 2)
	if ps := f.proposeWatch(); len(ps) != 0 {
		t.Fatalf("proposed after 2 days: %v", folders(ps))
	}
	f.visitDays(dir, 1)
	ps := f.proposeWatch()
	if len(ps) != 1 || ps[0].Folder != dir {
		t.Fatalf("want a proposal for %s, got %v", dir, folders(ps))
	}
	p := ps[0]
	if p.Title != "You often work in ~/Projects/Harbor — include it in Strom Mind?" {
		t.Fatalf("title %q", p.Title)
	}
	if !strings.HasPrefix(p.Detail, "Visited on 3 days in the last 14 days.") || !strings.Contains(p.Detail, "It will be Local — local models only.") {
		t.Fatalf("detail %q", p.Detail)
	}
	if p.CreatedBy != "learning" || p.Privacy != "local" || p.PrivacyLabel != "Local — local models only" || p.External {
		t.Fatalf("proposal %+v", p)
	}
	if len(p.Paths) != 1 || p.Paths[0] != dir || p.Status != StatusOpen {
		t.Fatalf("paths %v status %s", p.Paths, p.Status)
	}
	// the same folder is not proposed twice while open
	if ps := f.proposeWatch(); len(ps) != 1 {
		t.Fatalf("duplicate proposals: %v", folders(ps))
	}
}

func TestLearnThresholdWindow(t *testing.T) {
	f := newFix(t)
	dir := f.mkdir("Projects/Old")
	f.visitDays(dir, 2)
	f.clock.add(20 * 24 * time.Hour) // the two visits fall out of the 14-day window
	f.visitDays(dir, 1)
	if ps := f.proposeWatch(); len(ps) != 0 {
		t.Fatalf("old visits counted: %v", folders(ps))
	}
}

func TestLearnThresholdActions(t *testing.T) {
	f := newFix(t)
	dir := f.mkdir("Work/Atlas")
	a := f.write("Work/Atlas/a.txt", "a", 0)
	b := f.write("Work/Atlas/b.txt", "b", 0)
	f.m.ObserveOp("open", []string{a})
	f.m.ObserveOp("rename", []string{b})
	if ps := f.proposeWatch(); len(ps) != 0 {
		t.Fatalf("proposed after 2 actions: %v", folders(ps))
	}
	f.m.ObserveOp("create", []string{f.write("Work/Atlas/c.txt", "c", 0)})
	ps := f.proposeWatch()
	if len(ps) != 1 || ps[0].Folder != dir {
		t.Fatalf("want %s, got %v", dir, folders(ps))
	}
	if !strings.HasPrefix(ps[0].Detail, "Opened 1 file, created 1 item, renamed or moved 1 item in the last 14 days.") {
		t.Fatalf("detail %q", ps[0].Detail)
	}
	// "terminal" and unknown ops are not file actions
	f.m.ObserveOp("terminal", []string{dir})
	if n := len(f.learnEvents(dir)); n != 3 {
		t.Fatalf("events = %d", n)
	}
}

func TestLearnRollupToCommonParent(t *testing.T) {
	f := newFix(t)
	f.mkdir("Work/Atlas/a")
	f.mkdir("Work/Atlas/b")
	// spread over two subfolders, neither qualifies alone → the common parent
	f.m.ObserveOp("create", []string{f.write("Work/Atlas/a/1.txt", "1", 0), f.write("Work/Atlas/a/2.txt", "2", 0)})
	f.m.ObserveOp("create", []string{f.write("Work/Atlas/b/3.txt", "3", 0), f.write("Work/Atlas/b/4.txt", "4", 0)})
	ps := f.proposeWatch()
	if want := filepath.Join(f.home, "Work/Atlas"); len(ps) != 1 || ps[0].Folder != want {
		t.Fatalf("want %s, got %v", want, folders(ps))
	}
	if !has(ps[0].Evidence, "activity spread over 2 subfolders") {
		t.Fatalf("evidence %v", ps[0].Evidence)
	}
}

func TestLearnRollupDeepestCovering70(t *testing.T) {
	f := newFix(t)
	hot := f.mkdir("Work/Atlas/hot")
	f.mkdir("Work/Atlas/cold")
	for i := 0; i < 4; i++ {
		f.m.ObserveOp("create", []string{f.write("Work/Atlas/hot/f"+string(rune('a'+i))+".txt", "x", 0)})
	}
	f.m.ObserveOp("create", []string{f.write("Work/Atlas/cold/z.txt", "z", 0)})
	ps := f.proposeWatch() // hot carries 80 % and qualifies on its own
	if len(ps) != 1 || ps[0].Folder != hot {
		t.Fatalf("want %s, got %v", hot, folders(ps))
	}
}

func TestLearnRollupLimits(t *testing.T) {
	f := newFix(t)
	// never the home: two top-level folders stay separate (neither qualifies)
	f.mkdir("A")
	f.mkdir("B")
	f.m.ObserveOp("create", []string{f.write("A/1.txt", "1", 0), f.write("A/2.txt", "2", 0)})
	f.m.ObserveOp("create", []string{f.write("B/1.txt", "1", 0), f.write("B/2.txt", "2", 0)})
	if ps := f.proposeWatch(); len(ps) != 0 {
		t.Fatalf("rolled up to the home: %v", folders(ps))
	}
	// not above a watched root's parent: root ~/Work/Clients/Examplecorp → never ~/Work
	g := newFix(t)
	examplecorp := g.mkdir("Work/Clients/Examplecorp")
	if _, err := g.m.UpdateSettings(SettingsPatch{Roots: append(g.m.Roots(), examplecorp)}); err != nil {
		t.Fatal(err)
	}
	g.mkdir("Work/Clients/X")
	g.mkdir("Work/Other")
	g.m.ObserveOp("create", []string{g.write("Work/Clients/X/1.txt", "1", 0), g.write("Work/Clients/X/2.txt", "2", 0)})
	g.m.ObserveOp("create", []string{g.write("Work/Other/1.txt", "1", 0), g.write("Work/Other/2.txt", "2", 0)})
	if ps := g.proposeWatch(); len(ps) != 0 {
		t.Fatalf("rolled up above a watched root's parent: %v", folders(ps))
	}
	// …while the root's parent itself is fine
	g.m.ObserveOp("create", []string{g.write("Work/Clients/X/3.txt", "3", 0)})
	g.m.ObserveOp("create", []string{g.write("Work/Clients/4.txt", "4", 0), g.write("Work/Clients/5.txt", "5", 0)})
	ps := g.proposeWatch()
	if len(ps) != 1 || ps[0].Folder != filepath.Join(g.home, "Work/Clients") {
		t.Fatalf("want ~/Work/Clients, got %v", folders(ps))
	}
}

func TestLearnPassThroughVisits(t *testing.T) {
	f := newFix(t)
	work := f.mkdir("Work")
	atlas := f.mkdir("Work/Atlas")
	for i := 0; i < 3; i++ {
		f.m.ObserveVisit(work) // on the way to Atlas
		f.clock.add(20 * time.Second)
		f.m.ObserveVisit(atlas)
		f.clock.add(24 * time.Hour)
	}
	if n := len(f.learnEvents(work)); n != 0 {
		t.Fatalf("pass-through visits kept: %d", n)
	}
	ps := f.proposeWatch()
	if len(ps) != 1 || ps[0].Folder != atlas {
		t.Fatalf("want %s, got %v", atlas, folders(ps))
	}
}

func TestLearnSafetyExclusions(t *testing.T) {
	f := newFix(t)
	off := f.mkdir("Private")
	f.m.SetModels(privacyModels{off: []string{off}})
	packs := f.mkdir("Packs")
	if _, err := f.m.UpdateSettings(SettingsPatch{PackDir: &packs}); err != nil {
		t.Fatal(err)
	}
	s := f.m.GetSettings()
	never := []string{
		f.home,                         // the home itself
		f.mkdir("Library/Caches/x"),    // ~/Library
		f.mkdir("Library/Mobile Docs"), // ~/Library
		f.mkdir("Applications/Tools"),  // ~/Applications
		f.mkdir(".config/x"),           // hidden
		f.mkdir("Projects/.secret"),    // hidden segment
		f.mkdir("Projects/node_modules/lib"),
		f.mkdir("Projects/web/.git"),
		f.mkdir("Projects/web/build"),
		f.mkdir("Projects/cache"),
		f.mkdir("Projects/Tool.app/Contents"), // package
		f.mkdir("Projects/Lib.framework"),
		filepath.Join(off, "Sub"), // under an off folder
		off,
		filepath.Join(packs, "Pack 2026-11-20"), // Strom's pack dir
		f.dir,                                   // Strom's own store
		t.TempDir(),                             // outside the home
		"/Applications/Safari.app",
		"/System/Library",
		"/Volumes/Disk", // a volume root
		"relative/path",
	}
	for _, p := range never {
		if ok, _ := f.m.learnEligible(s, p); ok {
			t.Errorf("eligible: %s", p)
		}
	}
	if ok, ext := f.m.learnEligible(s, f.mkdir("Projects/Harbor")); !ok || ext {
		t.Fatalf("~/Projects/Harbor: ok=%v external=%v", ok, ext)
	}
	if ok, ext := f.m.learnEligible(s, "/Volumes/Backup Drive/Projects"); !ok || !ext {
		t.Fatalf("external volume folder: ok=%v external=%v", ok, ext)
	}
	// end to end: visits on 3 days in ~/Library and the off folder → nothing recorded, nothing proposed
	lib := filepath.Join(f.home, "Library/Mobile Docs")
	inRoot := f.mkdir("Documents/Clients")
	for i := 0; i < 3; i++ {
		f.m.ObserveVisit(lib)
		f.m.ObserveVisit(off)
		f.m.ObserveVisit(inRoot)
		f.m.ObserveVisit(f.home)
		f.clock.add(24 * time.Hour)
	}
	for _, p := range []string{lib, off, inRoot, f.home} {
		if len(f.learnEvents(p)) != 0 {
			t.Errorf("signals recorded for %s", p)
		}
	}
	if ps := f.proposeWatch(); len(ps) != 0 {
		t.Fatalf("proposed: %v", folders(ps))
	}
}

func TestLearnExternalNeedsConfirm(t *testing.T) {
	f := newFix(t)
	s := f.m.GetSettings()
	a := newAgg()
	a.days["2026-11-18"], a.days["2026-11-19"], a.days["2026-11-20"] = true, true, true
	p := f.m.watchProposal(s, "/Volumes/Backup Drive/Projects", a, true, false, 0)
	if !p.External || !strings.Contains(p.Detail, "External drive — confirm") || !has(p.Evidence, "external drive or network mount") {
		t.Fatalf("external flag missing: %+v", p)
	}
	// accepting an external proposal needs confirm (a real folder stands in for the drive)
	dir := f.mkdir("Projects/Ext")
	p.Folder, p.Title = dir, "x"
	f.m.mu.Lock()
	st := f.m.addLocked(p, capInbox)
	f.m.mu.Unlock()
	if st == nil {
		t.Fatal("not added")
	}
	if _, err := f.m.AcceptWith(st.ID, AcceptOptions{}); !errors.Is(err, ErrNeedsConfirm) {
		t.Fatalf("accept without confirm: %v", err)
	}
	if got, _ := f.m.GetProposal(st.ID); got.Status != StatusOpen || has(f.m.Roots(), dir) {
		t.Fatalf("status %s roots %v", got.Status, f.m.Roots())
	}
	if _, err := f.m.AcceptWith(st.ID, AcceptOptions{Confirm: true}); err != nil {
		t.Fatal(err)
	}
	if !has(f.m.Roots(), dir) {
		t.Fatal("not added after confirm")
	}
}

func TestLearnRejectSuppressNeverAndMaxOpen(t *testing.T) {
	f := newFix(t)
	a, b, c := f.mkdir("Work/A"), f.mkdir("Work/B"), f.mkdir("Hobby/C")
	for i := 0; i < 3; i++ {
		f.m.ObserveVisit(a)
		f.m.ObserveVisit(b)
		f.m.ObserveVisit(c)
		f.clock.add(24 * time.Hour)
	}
	ps := f.proposeWatch()
	if len(ps) != LearnMaxOpen {
		t.Fatalf("open watch-folder proposals = %d (%v), want %d", len(ps), folders(ps), LearnMaxOpen)
	}
	// ~/Work/A and ~/Work/B roll up to ~/Work (spread): the two proposals are ~/Work and ~/Hobby/C (or its parent)
	byFolder := map[string]Proposal{}
	for _, p := range ps {
		byFolder[p.Folder] = p
	}
	work := filepath.Join(f.home, "Work")
	if _, ok := byFolder[work]; !ok {
		t.Fatalf("want ~/Work among %v", folders(ps))
	}
	// reject ~/Work → suppressed; its busy children may be proposed instead
	if _, err := f.m.Reject(byFolder[work].ID, RejectOptions{}); err != nil {
		t.Fatal(err)
	}
	ps = f.proposeWatch()
	for _, p := range ps {
		if p.Folder == work {
			t.Fatal("rejected folder proposed again")
		}
	}
	if !has(folders(ps), a) && !has(folders(ps), b) {
		t.Fatalf("children of the rejected parent not proposed: %v", folders(ps))
	}
	// never for this folder → roots.json never list, never proposed again
	var pa Proposal
	for _, p := range ps {
		if p.Folder == a || p.Folder == b {
			pa = p
			break
		}
	}
	if _, err := f.m.Reject(pa.ID, RejectOptions{Never: "folder"}); err != nil {
		t.Fatal(err)
	}
	if s := f.m.GetSettings(); !has(s.Never, pa.Folder) {
		t.Fatalf("never list %v", s.Never)
	}
	// 61 days later, with fresh activity: ~/Work may come back (rejection expired), the never folder not
	f.clock.add(61 * 24 * time.Hour)
	for _, p := range f.watchProps("open") {
		f.m.Reject(p.ID, RejectOptions{})
	}
	for i := 0; i < 3; i++ {
		f.m.ObserveVisit(pa.Folder)
		f.clock.add(24 * time.Hour)
	}
	if ps := f.proposeWatch(); has(folders(ps), pa.Folder) {
		t.Fatalf("never folder proposed: %v", folders(ps))
	}
	if len(f.learnEvents(pa.Folder)) == 0 {
		// signals may still be recorded; only the proposal is blocked
		t.Log("no signals for the never folder")
	}
	// removing it from the never list allows it again
	s := f.m.GetSettings()
	var keep []string
	for _, x := range s.Never {
		if x != pa.Folder {
			keep = append(keep, x)
		}
	}
	if _, err := f.m.UpdateSettings(SettingsPatch{Never: append([]string{}, keep...)}); err != nil {
		t.Fatal(err)
	}
	for _, p := range f.watchProps("open") {
		f.m.Reject(p.ID, RejectOptions{})
	}
	if ps := f.proposeWatch(); !has(folders(ps), pa.Folder) {
		t.Fatalf("not proposed after leaving the never list: %v", folders(ps))
	}
}

func TestLearnInsideRootsExtraAndRemovedRoots(t *testing.T) {
	f := newFix(t)
	// an on-demand ("Extra") root: activity inside → promote that root
	harbor := f.mkdir("Projects/Harbor")
	sub := f.mkdir("Projects/Harbor/Logs")
	f.m.addExtraRoots([]string{harbor})
	f.visitDays(sub, 3)
	ps := f.proposeWatch()
	if len(ps) != 1 || ps[0].Folder != harbor || !ps[0].Promote || !strings.Contains(ps[0].Detail, "on demand") {
		t.Fatalf("want promotion of %s, got %+v", harbor, ps)
	}
	if _, err := f.m.Accept(ps[0].ID); err != nil {
		t.Fatal(err)
	}
	f.m.ps.mu.RLock()
	_, still := f.m.ps.extra[harbor]
	f.m.ps.mu.RUnlock()
	if still {
		t.Fatal("promoted root is still an Extra root")
	}
	// inside a watched root: nothing is recorded
	f.visitDays(sub, 3)
	if len(f.learnEvents(sub)) != 0 {
		t.Fatal("signals recorded inside a watched root")
	}
	// a root the user removed isn't proposed again for 60 days
	dl := f.dl
	var roots []string
	for _, r := range f.m.Roots() {
		if r != dl {
			roots = append(roots, r)
		}
	}
	if _, err := f.m.UpdateSettings(SettingsPatch{Roots: roots}); err != nil {
		t.Fatal(err)
	}
	f.visitDays(dl, 3)
	if ps := f.proposeWatch(); has(folders(ps), dl) {
		t.Fatalf("removed root proposed: %v", folders(ps))
	}
	f.clock.add(61 * 24 * time.Hour)
	f.visitDays(dl, 3)
	if ps := f.proposeWatch(); !has(folders(ps), dl) {
		t.Fatalf("removed root not proposed after 60 days: %v", folders(ps))
	}
}

func TestLearnAcceptAddsLearnedRootAndQueuesIndexing(t *testing.T) {
	f := newFix(t)
	dir := f.mkdir("Projects/Atlas")
	file := f.write("Projects/Atlas/Launch plan.txt", "The Atlas launch codename is Bluebird.", 0)
	f.visitDays(dir, 3)
	ps := f.proposeWatch()
	if len(ps) != 1 {
		t.Fatalf("proposals %v", folders(ps))
	}
	res, err := f.m.Accept(ps[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Result, "now watches ~/Projects/Atlas") || !strings.Contains(res.Result, "1 file queued") {
		t.Fatalf("result %q", res.Result)
	}
	s := f.m.GetSettings()
	if !has(s.Roots, dir) || !has(s.Learned, dir) || f.m.RootSources()[dir] != "learned" {
		t.Fatalf("roots %v learned %v sources %v", s.Roots, s.Learned, f.m.RootSources())
	}
	if src := f.m.RootSources()[f.docs]; src != "default" {
		t.Fatalf("Documents source %q", src)
	}
	if !f.m.ps.q.has(file) {
		t.Fatal("file not queued for indexing")
	}
	if !f.m.InScope(file) {
		t.Fatal("file not in scope")
	}
	f.index()
	f.node(file) // the scan picked it up
	// accepted folders are not proposed again; activity there is no longer recorded
	f.visitDays(dir, 3)
	if ps := f.proposeWatch(); len(ps) != 0 {
		t.Fatalf("proposed again: %v", folders(ps))
	}
	// roots.json keeps the learned source across a restart
	f.reopen()
	if s := f.m.GetSettings(); !has(s.Learned, dir) || f.m.RootSources()[dir] != "learned" {
		t.Fatalf("after restart: %v", s.Learned)
	}
	// removing the root drops it from learned
	var roots []string
	for _, r := range f.m.Roots() {
		if r != dir {
			roots = append(roots, r)
		}
	}
	if _, err := f.m.UpdateSettings(SettingsPatch{Roots: roots}); err != nil {
		t.Fatal(err)
	}
	if s := f.m.GetSettings(); has(s.Learned, dir) {
		t.Fatalf("learned keeps a removed root: %v", s.Learned)
	}
}

func TestLearnPrivacyInheritanceShown(t *testing.T) {
	f := newFix(t)
	cloudRoot := f.mkdir("Shared")
	dir := f.mkdir("Shared/Team")
	local := f.mkdir("Projects/Local")
	f.m.SetModels(privacyModels{cloud: []string{cloudRoot}})
	for i := 0; i < 3; i++ {
		f.m.ObserveVisit(dir)
		f.m.ObserveVisit(local)
		f.clock.add(24 * time.Hour)
	}
	got := map[string]Proposal{}
	for _, p := range f.proposeWatch() {
		got[p.Folder] = p
	}
	if p := got[dir]; p.Privacy != "cloud" || p.PrivacyLabel != "Cloud — cloud models allowed" || !strings.Contains(p.Detail, "It will be Cloud — cloud models allowed.") {
		t.Fatalf("cloud folder: %+v", p)
	}
	if p := got[local]; p.Privacy != "local" || !strings.Contains(p.Detail, "It will be Local — local models only.") {
		t.Fatalf("local folder: %+v", p)
	}
	// setting the folder to off later makes the open proposal stale
	f.m.SetModels(privacyModels{off: []string{local}})
	f.m.GenerateProposals()
	for _, p := range f.watchProps("open") {
		if p.Folder == local {
			t.Fatal("proposal for an off folder stays open")
		}
	}
}

func TestLearnPersistenceAcrossRestart(t *testing.T) {
	f := newFix(t)
	dir := f.mkdir("Projects/Harbor")
	f.visitDays(dir, 2)
	f.reopen()
	if n := len(f.learnEvents(dir)); n != 2 {
		t.Fatalf("signals after restart = %d", n)
	}
	if _, err := os.Stat(filepath.Join(f.dir, "learn.json")); err != nil {
		t.Fatal(err)
	}
	f.visitDays(dir, 1)
	ps := f.proposeWatch()
	if len(ps) != 1 {
		t.Fatalf("proposals %v", folders(ps))
	}
	// a rejection and the never list survive a restart too
	if _, err := f.m.Reject(ps[0].ID, RejectOptions{Never: "folder"}); err != nil {
		t.Fatal(err)
	}
	f.reopen()
	if s := f.m.GetSettings(); !has(s.Never, dir) || !s.SuggestFolders {
		t.Fatalf("settings after restart: %+v", s)
	}
	f.visitDays(dir, 3)
	if ps := f.proposeWatch(); len(ps) != 0 {
		t.Fatalf("proposed after restart: %v", folders(ps))
	}
}

func TestLearnSuggestOff(t *testing.T) {
	f := newFix(t)
	dir := f.mkdir("Projects/Harbor")
	f.visitDays(dir, 3)
	if ps := f.proposeWatch(); len(ps) != 1 {
		t.Fatal("no proposal")
	}
	off := false
	if _, err := f.m.UpdateSettings(SettingsPatch{SuggestFolders: &off}); err != nil {
		t.Fatal(err)
	}
	if ps := f.watchProps("open"); len(ps) != 0 {
		t.Fatal("open proposal kept with suggestions off")
	}
	if len(f.learnEvents(dir)) != 0 {
		t.Fatal("signals kept with suggestions off")
	}
	f.visitDays(dir, 3)
	if len(f.learnEvents(dir)) != 0 || len(f.proposeWatch()) != 0 {
		t.Fatal("recorded or proposed with suggestions off")
	}
	f.reopen()
	if f.m.GetSettings().SuggestFolders {
		t.Fatal("suggestFolders not persisted")
	}
}

func TestLearnSpotlightLastUsed(t *testing.T) {
	f := newFix(t)
	dir := f.mkdir("Projects/Harbor")
	var files []string
	for _, n := range []string{"a.txt", "b.txt", "c.txt", "old.txt"} {
		files = append(files, f.write("Projects/Harbor/"+n, n, 0))
	}
	now := f.clock.now()
	f.meta.mu.Lock()
	f.meta.attrs[files[0]] = FileMeta{LastUsed: now.Add(-2 * time.Hour)}
	f.meta.attrs[files[1]] = FileMeta{LastUsed: now.Add(-26 * time.Hour)}
	f.meta.attrs[files[2]] = FileMeta{LastUsed: now.Add(-3 * 24 * time.Hour)}
	f.meta.attrs[files[3]] = FileMeta{LastUsed: now.Add(-30 * 24 * time.Hour)} // outside the window
	f.meta.mu.Unlock()
	f.m.ObserveOp("open", []string{files[0]}) // opened in Strom as well: counted once
	f.clock.add(time.Minute)
	f.m.ObserveVisit(dir)
	used := 0
	for _, e := range f.learnEvents(dir) {
		if e.Op == "used" {
			used++
		}
	}
	if used != 2 {
		t.Fatalf("used = %d, want 2 (b, c)", used)
	}
	ps := f.proposeWatch()
	if len(ps) != 1 || !strings.Contains(ps[0].Detail, "opened 3 files") {
		t.Fatalf("proposals %+v", ps)
	}
}

func TestLearnTooBigProposesConcentratedChild(t *testing.T) {
	f := newFix(t)
	big := f.mkdir("Big")
	hot := f.mkdir("Big/hot")
	for i := 0; i < 8; i++ {
		f.write("Big/f"+string(rune('a'+i))+".txt", "x", 0)
	}
	n := 3
	if _, err := f.m.UpdateSettings(SettingsPatch{MaxFilesPerRoot: &n}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		f.m.ObserveOp("create", []string{f.write("Big/hot/h"+string(rune('a'+i))+".txt", "x", 0)})
	}
	f.m.ObserveOp("open", []string{filepath.Join(big, "fa.txt"), filepath.Join(big, "fb.txt")})
	ps := f.proposeWatch()
	if len(ps) != 1 || ps[0].Folder != hot {
		t.Fatalf("want the concentrated child %s, got %v", hot, folders(ps))
	}
}

func TestLearnWatcherEvents(t *testing.T) {
	f := newFix(t)
	dir := f.mkdir("Projects/Harbor")
	f.m.ObserveVisit(dir)
	if got := f.m.learnWatchDirs(); len(got) != 1 || got[0] != dir {
		t.Fatalf("watch dirs %v", got)
	}
	f.m.learnWatchEvent(dir)
	f.clock.add(time.Minute)
	f.m.learnWatchEvent(dir) // burst: counted once per 10 minutes
	f.m.learnWatchEvent(filepath.Join(f.home, "Elsewhere"))
	edits := 0
	for _, e := range f.learnEvents(dir) {
		if e.Op == "edit" {
			edits++
		}
	}
	if edits != 1 {
		t.Fatalf("edits = %d", edits)
	}
	// right after one of Strom's own ops the watcher echo isn't counted again
	f.clock.add(11 * time.Minute)
	f.m.ObserveOp("create", []string{f.write("Projects/Harbor/n.txt", "n", 0)})
	f.m.learnWatchEvent(dir)
	edits = 0
	for _, e := range f.learnEvents(dir) {
		if e.Op == "edit" {
			edits++
		}
	}
	if edits != 1 {
		t.Fatalf("edits after an own op = %d", edits)
	}
}

func TestLearnAgentsCannotCreateWatchFolder(t *testing.T) {
	f := newFix(t)
	dir := f.mkdir("Projects/Harbor")
	_, err := f.m.AddProposals([]Proposal{{Kind: PropWatchFolder, Folder: dir, Title: "x"}}, "agent:claude")
	if err == nil {
		t.Fatal("agents can add watch-folder proposals")
	}
	// and the gardener digest never sees them
	f.visitDays(dir, 3)
	if len(f.proposeWatch()) != 1 {
		t.Fatal("no proposal")
	}
	d := f.m.Digest(50)
	for _, x := range d.Open {
		if x.Kind == PropWatchFolder {
			t.Fatal("watch-folder proposal in the gardener digest")
		}
	}
	_ = context.Background
}
