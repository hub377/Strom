package fsapi

import (
	"context"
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
