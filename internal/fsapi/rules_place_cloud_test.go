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
