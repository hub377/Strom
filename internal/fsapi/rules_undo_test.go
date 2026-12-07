package fsapi

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestRulesUndoNotRedone: an item a rule run moved, renamed or trashed and
// that ⌘Z put back is not handled again by the same rule while it stays as
// the undo left it (the rule's memo notes it); a change to it, or a manual
// run, makes it due again.
func TestRulesUndoNotRedone(t *testing.T) {
	cases := []struct {
		name   string
		file   string
		action map[string]any
		gone   string // where the run puts it (relative to root), "" = trash
	}{
		{"move", "x.pdf", map[string]any{"type": "move", "to": "~/Documents"}, "Documents/x.pdf"},
		{"rename", "x.pdf", map[string]any{"type": "rename", "mask": "done-[N]"}, "Downloads/done-x.pdf"},
		{"trash", "x.pdf", map[string]any{"type": "trash"}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newRulesFix(t)
			in := f.mkdirB("Downloads")
			f.mkdirB("Documents")
			rel := "Downloads/" + c.file
			rules := f.saveRules(map[string]any{"id": "r-" + c.name, "name": "PDFs", "enabled": true, "folder": in, "applyTo": "all",
				"conditions": []any{cond("ext", "is", "pdf")},
				"actions":    []any{c.action}})
			f.write(rel, "example")
			waitFor(t, 3*time.Second, "rule run", func() bool { return !f.exists(rel) })
			if c.gone != "" && !f.exists(c.gone) {
				t.Fatalf("%s not at %s", rel, c.gone)
			}
			// let the run finish (undo entry recorded)
			waitFor(t, 3*time.Second, "undo entry", func() bool {
				var undo struct {
					Items []UndoEntry `json:"items"`
				}
				f.do("GET", "/api/undo", nil, &undo)
				return len(undo.Items) == 1
			})
			if code := f.do("POST", "/api/undo", nil, nil); code != 200 {
				t.Fatalf("undo %d", code)
			}
			if !f.exists(rel) {
				t.Fatalf("undo did not put %s back", rel)
			}
			e := f.api.rulesEngine()
			// the loop guard has run out (trash: 60 s), the folder changed
			e.mu.Lock()
			e.guard = map[string]time.Time{}
			e.scheduleLocked(in, 0)
			e.mu.Unlock()
			time.Sleep(300 * time.Millisecond)
			if out := e.runRule(rules[0], runAuto); out.processed != 0 {
				t.Fatalf("automatic run handled the restored item again: %+v", out)
			}
			if !f.exists(rel) {
				t.Fatalf("%s was handled again after the undo", rel)
			}
			// the memo holds across a restart
			e.flushMemo()
			raw, _ := os.ReadFile(filepath.Join(f.cfg, rulesMemoFile))
			if !strings.Contains(string(raw), filepath.Join(f.root, rel)) {
				t.Fatalf("restored item not in rules-memo.json: %s", raw)
			}
			// a manual run still handles it
			if out := e.runRule(rules[0], runManual); out.processed != 1 || f.exists(rel) {
				t.Fatalf("manual run %+v", out)
			}
		})
	}
}

// TestRulesUndoChangedItemDue: once the restored item changes, the rule
// handles it again.
func TestRulesUndoChangedItemDue(t *testing.T) {
	f := newRulesFix(t)
	in := f.mkdirB("Downloads")
	rules := f.saveRules(map[string]any{"id": "mv", "name": "PDFs", "enabled": false, "folder": in, "applyTo": "all",
		"conditions": []any{cond("ext", "is", "pdf")},
		"actions":    []any{map[string]any{"type": "move", "to": "~/Documents"}}})
	f.write("Downloads/x.pdf", "example")
	e := f.api.rulesEngine()
	if out := e.runRule(rules[0], runAuto); out.processed != 1 {
		t.Fatalf("first run %+v", out)
	}
	if code := f.do("POST", "/api/undo", nil, nil); code != 200 || !f.exists("Downloads/x.pdf") {
		t.Fatalf("undo %d", code)
	}
	if out := e.runRule(rules[0], runAuto); out.processed != 0 {
		t.Fatalf("restored item handled again: %+v", out)
	}
	f.write("Downloads/x.pdf", "example, edited")
	f.setMtime("Downloads/x.pdf", time.Now().Add(time.Minute))
	if out := e.runRule(rules[0], runAuto); out.processed != 1 || !f.exists("Documents/x.pdf") {
		t.Fatalf("changed item not handled: %+v", out)
	}
}

// TestRulesSlowUndoNotRedone: an undo that takes longer than the rule's
// debounce and stable wait (a large move back across volumes, a slow share)
// still keeps the rule from handling the items it has put back so far: the
// rule's own automatic runs, scheduled by each restored item, find them held.
func TestRulesSlowUndoNotRedone(t *testing.T) {
	f := newRulesFix(t)
	in := f.mkdirB("Downloads")
	f.mkdirB("Documents")
	rules := f.saveRules(map[string]any{"id": "slow", "name": "PDFs", "enabled": false, "folder": in, "applyTo": "all",
		"conditions": []any{cond("ext", "is", "pdf")},
		"actions":    []any{map[string]any{"type": "move", "to": "~/Documents"}}})
	const n = 5
	for i := 0; i < n; i++ {
		f.write("Downloads/x"+strconv.Itoa(i)+".pdf", "example")
	}
	e := f.api.rulesEngine()
	if out := e.runRule(rules[0], runAuto); out.processed != n {
		t.Fatalf("first run %+v", out)
	}
	// each step waits until an automatic run has had a chance to see the
	// items put back so far (debounce 40 ms + stable wait 30 ms)
	old := ruleUndoStepHook
	ruleUndoStepHook = func(s ruleUndoStep) {
		if out := e.runRule(rules[0], runAuto); out.processed != 0 {
			t.Errorf("automatic run during the undo handled %d items", out.processed)
		}
	}
	t.Cleanup(func() { ruleUndoStepHook = old })
	if code := f.do("POST", "/api/undo", nil, nil); code != 200 {
		t.Fatalf("undo %d", code)
	}
	ruleUndoStepHook = old
	e.mu.Lock()
	e.guard = map[string]time.Time{}
	e.mu.Unlock()
	if out := e.runRule(rules[0], runAuto); out.processed != 0 {
		t.Fatalf("automatic run after the undo handled %d items", out.processed)
	}
	for i := 0; i < n; i++ {
		if !f.exists("Downloads/x" + strconv.Itoa(i) + ".pdf") {
			t.Errorf("x%d.pdf not in Downloads", i)
		}
	}
}
