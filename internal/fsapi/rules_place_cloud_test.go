package fsapi

import (
	"context"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"strom/internal/platform"
)

// iPhone Inbox (§19.11): a file that arrives cloud-only is not sent to Strom
// Mind as a placeholder; the rule skips it (AD-6) and proposes a place once
// the file has been downloaded, without a manual run.
func TestRuleProposePlaceWaitsForDownload(t *testing.T) {
	f := newMindFix(t)
	inbox := f.mkdirB("Inbox")
	scan := f.write("Inbox/PYCH-12 Scan.pdf", "PYCH-12 payroll scan")
	var cloud atomic.Bool
	cloud.Store(true)
	t.Cleanup(platform.SetTestDatalessInfo(func(fi os.FileInfo) bool {
		return cloud.Load() && fi.Name() == "PYCH-12 Scan.pdf"
	}))
	e := f.api.rulesEngine()
	r := Rule{ID: "in", Name: "iPhone Inbox", Folder: inbox, Match: "all", ApplyTo: "all",
		Conditions: []RuleCondition{{"name", "matches", "*"}},
		Actions:    []RuleAction{{Type: "propose-place", MinConfidence: 0.9}, {Type: "tag", Tags: []string{"Filed"}}}}
	placed := func() bool {
		for _, p := range f.m.Proposals("open", 0) {
			if p.Kind == "place" && strings.HasPrefix(p.CreatedBy, "rule") && len(p.Paths) == 1 && p.Paths[0] == scan {
				return true
			}
		}
		return false
	}

	matches, _, err := e.dryRun(context.Background(), r)
	if err != nil || len(matches) != 1 || len(matches[0].Actions) != 1 || !strings.HasPrefix(matches[0].Actions[0].Error, "Skipped: in the cloud") {
		t.Fatalf("dry run of a cloud-only file: %+v %v", matches, err)
	}
	out := e.runRule(r, runAuto)
	if len(out.results) != 1 || out.results[0].Action != "propose-place" || !strings.HasPrefix(out.results[0].Error, "Skipped: in the cloud") {
		t.Fatalf("cloud-only file not skipped: %+v", out.results)
	}
	if placed() {
		t.Fatal("a place was proposed from the placeholder")
	}
	clearGuard := func() {
		e.mu.Lock()
		e.guard = map[string]time.Time{}
		e.mu.Unlock()
	}
	clearGuard()
	if out := e.runRule(r, runAuto); len(out.results) != 0 {
		t.Fatalf("still cloud-only, handled again: %+v", out.results)
	}
	cloud.Store(false) // downloaded: same size and date
	clearGuard()
	out = e.runRule(r, runAuto)
	if len(out.results) == 0 || out.results[0].Error != "" || !placed() {
		t.Fatalf("no proposal after the download: %+v", out.results)
	}
}

// A file Strom Mind found no place for is not proposed again every 5
// minutes, but is tried again after a restart (as before the memo was
// saved): by then Strom Mind may know where it belongs.
func TestRuleProposePlaceNoSuggestionRetriedAfterRestart(t *testing.T) {
	f := newMindFix(t)
	inbox := f.mkdirB("Inbox")
	p := f.write("Inbox/zzqx.bin", "qqqq zzzz")
	e := f.api.rulesEngine()
	r := f.saveRules(map[string]any{"id": "in", "name": "iPhone Inbox", "enabled": false, "folder": inbox, "applyTo": "all",
		"conditions": []any{cond("name", "matches", "*")},
		"actions":    []any{map[string]any{"type": "propose-place", "minConfidence": 0.9}}})[0]
	if m, _, err := e.dryRun(context.Background(), r); err != nil || len(m) != 1 || len(m[0].Actions) != 1 || m[0].Actions[0].Target != "No suggestion" {
		t.Fatalf("test file has a suggestion: %+v %v", m, err)
	}
	e.runRule(r, runAuto)
	for _, pr := range f.m.Proposals("open", 0) {
		if pr.Kind == "place" && len(pr.Paths) == 1 && pr.Paths[0] == p {
			t.Fatalf("a place was proposed: %+v", pr)
		}
	}
	e.mu.Lock()
	_, handled := e.memo["in"][p]
	e.mu.Unlock()
	if !handled {
		t.Fatal("not marked as handled while Strom runs (it would be asked every 5 minutes)")
	}
	f.api.Close()
	g := newRulesFixIn(t, f.root, f.cfg)
	ge := g.api.rulesEngine()
	ge.mu.Lock()
	_, kept := ge.memo["in"][p]
	ge.mu.Unlock()
	if kept {
		t.Fatal("the item with no suggestion is still marked as handled after a restart")
	}
}
