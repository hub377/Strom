package fsapi

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

// A recursive rule never enters a download in progress: Safari keeps the
// partial file inside a "<name>.download" folder, and the file in it has the
// final name (DESIGN §16.4: downloads in progress are ignored).
func TestRulesRecursiveSkipsDownloadBundles(t *testing.T) {
	f := newRulesFix(t)
	in := f.mkdirB("in")
	f.write("in/Report.zip.download/Report.zip", "partial")
	f.write("in/Report.zip.download/Info.plist", "<plist/>")
	f.write("in/sub/Done.zip", "done")
	e := f.api.rulesEngine()
	r := Rule{ID: "z", Name: "Archives", Folder: in, Recursive: true, Match: "all", ApplyTo: "all",
		Conditions: []RuleCondition{{"ext", "is", "zip"}},
		Actions:    []RuleAction{{Type: "move", To: filepath.Join(f.root, "Archives"), Conflict: "keepboth"}}}

	matches, _, err := e.dryRun(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range matches {
		if strings.Contains(m.Path, ".download") {
			t.Fatalf("the preview lists the partial download: %+v", matches)
		}
	}
	for _, mode := range []runMode{runAuto, runManual} {
		e.runRule(r, mode)
		if !f.exists("in/Report.zip.download/Report.zip") || f.exists("Archives/Report.zip") {
			t.Fatalf("mode %d: the partial download was moved out of its bundle", mode)
		}
	}
	if !f.exists("Archives/Done.zip") {
		t.Fatal("the finished archive in a subfolder was not moved")
	}
	// the bundle is not watched either
	_, dirs, _ := ruleWalk(context.Background(), in, true, rulesWalkMax)
	for _, d := range dirs {
		if strings.HasSuffix(d, ".download") {
			t.Fatalf("walked into %s", d)
		}
	}
}

// listNames returns the sorted names in dir (relative to the fixture root).
func (f *rulesFix) listNames(rel string) []string {
	f.t.Helper()
	des, _ := os.ReadDir(filepath.Join(f.root, rel))
	var out []string
	for _, de := range des {
		out = append(out, de.Name())
	}
	sort.Strings(out)
	return out
}

// Items a rule has handled stay handled after a restart: a rename or copy
// that is not idempotent must not run again at every launch.
func TestRulesHandledItemsSurviveRestart(t *testing.T) {
	f := newRulesFix(t)
	in := f.mkdirB("in")
	f.saveRules(
		map[string]any{"id": "ren", "name": "Prefix PDFs", "enabled": true, "folder": in,
			"conditions": []any{cond("ext", "is", "pdf")},
			"actions":    []any{map[string]any{"type": "rename", "mask": "a-[N]"}}},
		map[string]any{"id": "cp", "name": "Back up notes", "enabled": true, "folder": in,
			"conditions": []any{cond("ext", "is", "txt")},
			"actions":    []any{map[string]any{"type": "copy", "to": "~/Backup"}}})
	time.Sleep(100 * time.Millisecond) // past enabledAt: the next files are new
	f.write("in/invoice.pdf", "pdf")
	f.write("in/notes.txt", "notes")
	waitFor(t, 3*time.Second, "first run", func() bool {
		return f.exists("in/a-invoice.pdf") && f.exists("Backup/notes.txt")
	})
	time.Sleep(300 * time.Millisecond) // let the watcher's own events settle
	f.api.Close()

	for round := 1; round <= 2; round++ {
		g := newRulesFixIn(t, f.root, f.cfg)
		time.Sleep(500 * time.Millisecond)
		g.api.Close()
		if got := f.listNames("in"); !reflect.DeepEqual(got, []string{"a-invoice.pdf", "notes.txt"}) {
			t.Fatalf("restart %d: rule folder %v", round, got)
		}
		if got := f.listNames("Backup"); !reflect.DeepEqual(got, []string{"notes.txt"}) {
			t.Fatalf("restart %d: backup folder %v", round, got)
		}
	}
}

// Renaming a rule, or turning it off and on again, does not make it handle
// the items it already handled once more.
func TestRulesRetitleKeepsHandledItems(t *testing.T) {
	f := newRulesFix(t)
	in := f.mkdirB("in")
	f.write("in/scan.pdf", "pdf")
	rule := map[string]any{"id": "ren", "name": "Prefix", "enabled": true, "folder": in, "applyTo": "all",
		"conditions": []any{cond("ext", "is", "pdf")},
		"actions":    []any{map[string]any{"type": "rename", "mask": "a-[N]"}}}
	f.saveRules(rule)
	waitFor(t, 3*time.Second, "first run", func() bool { return f.exists("in/a-scan.pdf") })
	time.Sleep(300 * time.Millisecond)
	e := f.api.rulesEngine()
	expireGuard := func() { // as if the 60 s loop guard had run out
		e.mu.Lock()
		e.guard = map[string]time.Time{}
		e.mu.Unlock()
	}
	expireGuard()
	rule["name"] = "Prefix scans"
	f.saveRules(rule)
	time.Sleep(300 * time.Millisecond)
	if got := f.listNames("in"); !reflect.DeepEqual(got, []string{"a-scan.pdf"}) {
		t.Fatalf("after a new title: %v", got)
	}
	expireGuard()
	rule["enabled"] = false
	f.saveRules(rule)
	rule["enabled"] = true
	f.saveRules(rule)
	time.Sleep(300 * time.Millisecond)
	if got := f.listNames("in"); !reflect.DeepEqual(got, []string{"a-scan.pdf"}) {
		t.Fatalf("after off and on: %v", got)
	}
	// a changed definition still handles everything again
	expireGuard()
	rule["actions"] = []any{map[string]any{"type": "rename", "mask": "b-[N]"}}
	f.saveRules(rule)
	waitFor(t, 3*time.Second, "run with the new action", func() bool { return f.exists("in/b-a-scan.pdf") })
}

// A shutdown that stops a run before anything happened to an item leaves the
// item unhandled, so the next start handles it; once an action has changed
// it, the item counts as handled and nothing is repeated.
func TestRulesCancelledItemMemo(t *testing.T) {
	for _, shortcutOK := range []bool{false, true} {
		f := newRulesFix(t)
		in := f.mkdirB("in")
		p := f.write("in/a.md", "a")
		e := f.api.rulesEngine()
		e.shortcut = func(ctx context.Context, name string, paths []string, cwd string) actRun {
			e.cancel() // the app quits while the shortcut runs
			return actRun{OK: shortcutOK, Code: 1}
		}
		r := Rule{ID: "c", Name: "C", Folder: in, Match: "all", ApplyTo: "all", Conditions: []RuleCondition{{"ext", "is", "md"}},
			Actions: []RuleAction{{Type: "shortcut", Shortcut: "Notify"}, {Type: "rename", Mask: "x-[N]", Conflict: "keepboth"}}}
		e.runRule(r, runAuto)
		e.mu.Lock()
		_, memo := e.memo["c"][p]
		e.mu.Unlock()
		if memo != shortcutOK {
			t.Fatalf("shortcut ok=%v: memoized=%v", shortcutOK, memo)
		}
		if !f.exists("in/a.md") {
			t.Fatal("the rename ran after the cancel")
		}
	}
}

// Two rules whose actions match each other's results act once each instead
// of feeding each other: the loop guard and the memo follow an item through
// the other rule's changes.
func TestRulesCrossRuleLoopStops(t *testing.T) {
	f := newRulesFix(t)
	in := f.mkdirB("in")
	f.write("in/scan.pdf", "pdf")
	e := f.api.rulesEngine()
	r1 := Rule{ID: "r1", Name: "Prefix", Folder: in, Match: "all", ApplyTo: "all", Conditions: []RuleCondition{{"ext", "is", "pdf"}},
		Actions: []RuleAction{{Type: "rename", Mask: "a-[N]", Conflict: "keepboth"}}}
	r2 := Rule{ID: "r2", Name: "Suffix", Folder: in, Match: "all", ApplyTo: "all", Conditions: []RuleCondition{{"name", "contains", "scan"}},
		Actions: []RuleAction{{Type: "rename", Mask: "[N]-b", Conflict: "keepboth"}}}
	runs := func(n int) int {
		done := 0
		for i := 0; i < n; i++ {
			done += e.runRule(r1, runAuto).processed
			done += e.runRule(r2, runAuto).processed
		}
		return done
	}
	if n := runs(4); n != 2 {
		t.Errorf("%d renames, want one per rule", n)
	}
	if got := f.listNames("in"); !reflect.DeepEqual(got, []string{"a-scan-b.pdf"}) {
		t.Fatalf("names grew: %v", got)
	}
	// still after the 60 s guard has run out (the 5-minute scan)
	e.mu.Lock()
	e.guard = map[string]time.Time{}
	e.mu.Unlock()
	if n := runs(2); n != 0 {
		t.Errorf("%d renames after the guard ran out", n)
	}

	// moves back and forth between two rule folders stop as well
	a, b := f.mkdirB("a"), f.mkdirB("b")
	f.write("a/x.txt", "x")
	ra := Rule{ID: "ra", Name: "A to B", Folder: a, Match: "all", ApplyTo: "all", Conditions: []RuleCondition{{"ext", "is", "txt"}},
		Actions: []RuleAction{{Type: "move", To: b, Conflict: "keepboth"}}}
	rb := Rule{ID: "rb", Name: "B to A", Folder: b, Match: "all", ApplyTo: "all", Conditions: []RuleCondition{{"ext", "is", "txt"}},
		Actions: []RuleAction{{Type: "move", To: a, Conflict: "keepboth"}}}
	moves := 0
	for i := 0; i < 3; i++ {
		moves += e.runRule(ra, runAuto).processed
		moves += e.runRule(rb, runAuto).processed
	}
	e.mu.Lock()
	e.guard = map[string]time.Time{}
	e.mu.Unlock()
	moves += e.runRule(ra, runAuto).processed
	moves += e.runRule(rb, runAuto).processed
	if moves != 2 || !f.exists("a/x.txt") {
		t.Fatalf("%d moves, want 2 (there and back once)", moves)
	}

	// a chain that is not a loop still runs at once: the second rule handles
	// what the first one delivered
	c, d := f.mkdirB("c"), f.mkdirB("d")
	f.write("c/y.md", "y")
	rc := Rule{ID: "rc", Name: "C to D", Folder: c, Match: "all", ApplyTo: "all", Conditions: []RuleCondition{{"ext", "is", "md"}},
		Actions: []RuleAction{{Type: "move", To: d, Conflict: "keepboth"}}}
	rd := Rule{ID: "rd", Name: "Mark", Folder: d, Match: "all", ApplyTo: "all", Conditions: []RuleCondition{{"ext", "is", "md"}},
		Actions: []RuleAction{{Type: "rename", Mask: "[N]-done", Conflict: "keepboth"}}}
	if e.runRule(rc, runAuto).processed != 1 || e.runRule(rd, runAuto).processed != 1 || !f.exists("d/y-done.md") {
		t.Fatalf("chain: %v", f.listNames("d"))
	}
}

// The engine itself (watcher-driven runs) stops the same loop.
func TestRulesCrossRuleLoopEngine(t *testing.T) {
	f := newRulesFix(t)
	in := f.mkdirB("in")
	f.saveRules(
		map[string]any{"id": "r1", "name": "Prefix", "enabled": true, "folder": in, "applyTo": "all",
			"conditions": []any{cond("ext", "is", "pdf")},
			"actions":    []any{map[string]any{"type": "rename", "mask": "a-[N]"}}},
		map[string]any{"id": "r2", "name": "Suffix", "enabled": true, "folder": in, "applyTo": "all",
			"conditions": []any{cond("name", "contains", "scan")},
			"actions":    []any{map[string]any{"type": "rename", "mask": "[N]-b"}}})
	f.write("in/scan.pdf", "pdf")
	waitFor(t, 3*time.Second, "both rules ran", func() bool { return f.exists("in/a-scan-b.pdf") })
	time.Sleep(time.Second)
	if got := f.listNames("in"); !reflect.DeepEqual(got, []string{"a-scan-b.pdf"}) {
		t.Fatalf("names grew: %v", got)
	}
}

// "Downloads older than 30 days → Trash": a file that has just arrived is
// never old, whatever modification date it brings along (Finder copies,
// curl -R, unpacked archives; on macOS such a date also moves the birth time
// back).
func TestRuleAgeNewArrivalIsNotOld(t *testing.T) {
	f := newRulesFix(t)
	in := f.mkdirB("in")
	f.write("in/contract.pdf", "old document")
	f.setMtime("in/contract.pdf", time.Now().AddDate(-2, 0, 0))
	e := f.api.rulesEngine()
	r := Rule{ID: "old", Name: "Clean up old downloads", Folder: in, Match: "all", ApplyTo: "all",
		Conditions: []RuleCondition{{"age", "gt", "30"}}, Actions: []RuleAction{{Type: "trash"}}}
	if out := e.runRule(r, runAuto); out.processed != 0 || !f.exists("in/contract.pdf") {
		t.Fatalf("a file that just arrived was trashed as old: %+v", out.results)
	}
}

// An item whose actions failed without changing anything is not retried
// while Strom runs (no error every 5 minutes), but is tried again after a
// restart, as before the memo was saved: the cause may be gone by then.
func TestRulesFailedItemRetriedAfterRestart(t *testing.T) {
	f := newRulesFix(t)
	in := f.mkdirB("in")
	f.write("blocked", "a file where the destination folder should be")
	p := f.write("in/a.pdf", "a")
	e := f.api.rulesEngine()
	r := f.saveRules(map[string]any{"id": "mv", "name": "Move", "enabled": false, "folder": in, "applyTo": "all",
		"conditions": []any{cond("ext", "is", "pdf")},
		"actions":    []any{map[string]any{"type": "move", "to": "~/blocked/PDFs"}}})[0]
	if out := e.runRule(r, runAuto); len(out.results) != 1 || out.results[0].Error == "" {
		t.Fatalf("move did not fail: %+v", out.results)
	}
	e.mu.Lock()
	e.guard = map[string]time.Time{}
	e.mu.Unlock()
	if out := e.runRule(r, runAuto); len(out.results) != 0 {
		t.Fatalf("retried while running: %+v", out.results)
	}
	f.api.Close()
	g := newRulesFixIn(t, f.root, f.cfg)
	ge := g.api.rulesEngine()
	ge.mu.Lock()
	_, kept := ge.memo["mv"][p]
	ge.mu.Unlock()
	if kept {
		t.Fatal("the failed item is still marked as handled after a restart")
	}
}

// Only saved rules are written to rules-memo.json: a run of a rule that is
// not saved (a manual run from the editor) leaves nothing behind on disk.
func TestRulesMemoFileHoldsSavedRulesOnly(t *testing.T) {
	f := newRulesFix(t)
	in := f.mkdirB("in")
	f.write("in/a.txt", "a")
	e := f.api.rulesEngine()
	saved := f.saveRules(map[string]any{"id": "kept", "name": "Tag", "enabled": false, "folder": in, "applyTo": "all",
		"conditions": []any{cond("ext", "is", "txt")},
		"actions":    []any{map[string]any{"type": "tag", "tags": []string{"Red"}}}})[0]
	draft := saved
	draft.ID = "draft"
	e.runRule(saved, runManual)
	e.runRule(draft, runManual)
	var doc rulesMemoDoc
	data, err := os.ReadFile(filepath.Join(f.cfg, rulesMemoFile))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if _, ok := doc.Rules["kept"]; !ok {
		t.Fatalf("saved rule missing from the memo file: %s", data)
	}
	if _, ok := doc.Rules["draft"]; ok {
		t.Fatalf("unsaved rule written to the memo file: %s", data)
	}
}

// Switching "Apply to" or "Include subfolders" changes which items are due,
// not what the rule does to an item: an item the rule already handled is
// not handled again (a prefix rename would give a-a-scan.pdf).
func TestRulesApplyToSwitchKeepsHandledItems(t *testing.T) {
	f := newRulesFix(t)
	in := f.mkdirB("in")
	rule := map[string]any{"id": "ren", "name": "Prefix", "enabled": true, "folder": in, "applyTo": "new",
		"conditions": []any{cond("ext", "is", "pdf")},
		"actions":    []any{map[string]any{"type": "rename", "mask": "a-[N]"}}}
	f.saveRules(rule)
	f.write("in/scan.pdf", "pdf")
	waitFor(t, 3*time.Second, "first run", func() bool { return f.exists("in/a-scan.pdf") })
	time.Sleep(300 * time.Millisecond)
	e := f.api.rulesEngine()
	for _, change := range []struct{ key, val any }{{"applyTo", "all"}, {"recursive", true}, {"recursive", false}, {"applyTo", "new"}} {
		e.mu.Lock()
		e.guard = map[string]time.Time{} // as if the 60 s loop guard had run out
		e.mu.Unlock()
		rule[change.key.(string)] = change.val
		f.saveRules(rule)
		time.Sleep(300 * time.Millisecond)
		if got := f.listNames("in"); !reflect.DeepEqual(got, []string{"a-scan.pdf"}) {
			t.Fatalf("after %v=%v: %v", change.key, change.val, got)
		}
	}
}

// Two rules that feed each other stop even when each run takes longer than
// the loop guard (a shortcut over many files, a slow share, a folder only
// the 5-minute scan reaches): the item is still the other rule's product
// because that rule handled it and it has not changed since.
func TestRulesCrossRuleLoopSlowRuns(t *testing.T) {
	f := newRulesFix(t)
	in := f.mkdirB("in")
	f.write("in/scan.pdf", "pdf")
	e := f.api.rulesEngine()
	e.loopGuard = 100 * time.Millisecond
	e.shortcut = func(ctx context.Context, name string, paths []string, cwd string) actRun {
		time.Sleep(150 * time.Millisecond) // longer than the guard
		return actRun{OK: true}
	}
	slow := RuleAction{Type: "shortcut", Shortcut: "Notify"}
	r1 := Rule{ID: "r1", Name: "Prefix", Folder: in, Match: "all", ApplyTo: "all", Conditions: []RuleCondition{{"ext", "is", "pdf"}},
		Actions: []RuleAction{slow, {Type: "rename", Mask: "a-[N]", Conflict: "keepboth"}}}
	r2 := Rule{ID: "r2", Name: "Suffix", Folder: in, Match: "all", ApplyTo: "all", Conditions: []RuleCondition{{"name", "contains", "scan"}},
		Actions: []RuleAction{slow, {Type: "rename", Mask: "[N]-b", Conflict: "keepboth"}}}
	renames := 0
	for i := 0; i < 4; i++ {
		renames += e.runRule(r1, runAuto).processed
		renames += e.runRule(r2, runAuto).processed
	}
	if got := f.listNames("in"); renames != 2 || !reflect.DeepEqual(got, []string{"a-scan-b.pdf"}) {
		t.Fatalf("%d renames, names %v", renames, got)
	}
}

// rules-memo.json is written again after a failed write, even when the memo
// does not change in the meantime, and never after the engine has stopped.
func TestRulesMemoFlushRetriesAndStopsAtClose(t *testing.T) {
	f := newRulesFix(t)
	in := f.mkdirB("in")
	p := f.write("in/a.txt", "a")
	e := f.api.rulesEngine()
	r := f.saveRules(map[string]any{"id": "t", "name": "Tag", "enabled": false, "folder": in, "applyTo": "all",
		"conditions": []any{cond("ext", "is", "txt")},
		"actions":    []any{map[string]any{"type": "tag", "tags": []string{"Red"}}}})[0]
	memoFile := filepath.Join(f.cfg, rulesMemoFile)
	os.Remove(memoFile)
	if err := os.MkdirAll(filepath.Join(memoFile, "x"), 0o755); err != nil { // the write fails
		t.Fatal(err)
	}
	e.runRule(r, runAuto)
	if err := os.RemoveAll(memoFile); err != nil {
		t.Fatal(err)
	}
	e.flushMemo() // nothing changed since the failed write
	readMemo := func() rulesMemoDoc {
		var doc rulesMemoDoc
		data, err := os.ReadFile(memoFile)
		if err != nil {
			t.Fatalf("memo not written after a failed write: %v", err)
		}
		json.Unmarshal(data, &doc)
		return doc
	}
	if _, ok := readMemo().Rules["t"][p]; !ok {
		t.Fatal("handled item missing from the memo file")
	}
	f.api.Close()
	os.Remove(memoFile)
	e.mu.Lock()
	e.memoDirty = true
	e.mu.Unlock()
	e.flushMemo()
	if _, err := os.Stat(memoFile); err == nil {
		t.Fatal("memo written after the engine stopped")
	}
}
