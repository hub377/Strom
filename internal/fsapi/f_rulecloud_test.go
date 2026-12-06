package fsapi

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"strom/internal/platform"
)

// AD-6: the compress and extract rule actions never read a cloud-only item;
// they skip it with a reason in the rule log and leave it where it is.
func TestFRuleCloudOnlyCompressExtract(t *testing.T) {
	f := newRulesFix(t)
	in := f.mkdirB("in")
	rulesZip(t, filepath.Join(in, "cloud-pack.zip"), map[string]string{"x.txt": "x"})
	rulesZip(t, filepath.Join(in, "local-pack.zip"), map[string]string{"y.txt": "y"})
	f.write("in/cloud-report.csv", "1,2")
	f.write("in/local-report.csv", "3,4")
	f.write("in/Project Examplecorp/notes.txt", "local")
	f.write("in/Project Examplecorp/cloud-scan.txt", "remote")
	f.write("in/Holiday/a.txt", "local")
	t.Cleanup(platform.SetTestDatalessInfo(func(fi os.FileInfo) bool {
		return strings.HasPrefix(fi.Name(), "cloud-")
	}))
	e := f.api.rulesEngine()

	// extract + trash: the cloud-only archive is skipped and NOT trashed
	rx := Rule{ID: "x", Name: "Unpack", Folder: in, Match: "all", Conditions: []RuleCondition{{"ext", "is", "zip"}},
		Actions: []RuleAction{{Type: "extract"}, {Type: "trash"}}}
	out := e.runRule(rx, runManual)
	if out.processed != 1 || f.read("in/local-pack/y.txt") != "y" || f.exists("in/local-pack.zip") {
		t.Fatalf("local archive not handled: %+v", out)
	}
	if !f.exists("in/cloud-pack.zip") || f.exists("in/cloud-pack") {
		t.Fatal("cloud-only archive was extracted or trashed")
	}
	skip := findResult(out.results, filepath.Join(in, "cloud-pack.zip"))
	if skip == nil || skip.Action != "extract" || !strings.Contains(skip.Error, "in the cloud, not downloaded") {
		t.Fatalf("no skip reason: %+v", out.results)
	}
	logged := false
	for _, en := range e.logEntries() {
		if en.Path == filepath.Join(in, "cloud-pack.zip") && strings.HasPrefix(en.Error, "Skipped: in the cloud") {
			logged = true
		}
		if en.Path == filepath.Join(in, "cloud-pack.zip") && en.Action == "trash" {
			t.Fatal("trash ran after a skipped extract")
		}
	}
	if !logged {
		t.Fatalf("skip not in the rule log: %+v", e.logEntries())
	}

	// compress of files
	rc := Rule{ID: "c", Name: "Zip", Folder: in, Match: "all", Conditions: []RuleCondition{{"ext", "is", "csv"}},
		Actions: []RuleAction{{Type: "compress", To: filepath.Join(f.root, "zips")}}}
	out = e.runRule(rc, runManual)
	if out.processed != 1 || !f.exists("zips/local-report.csv.zip") || f.exists("zips/cloud-report.csv.zip") {
		t.Fatalf("compress files: %+v", out)
	}

	// compress of folders: one with a cloud-only file inside is skipped
	rf := Rule{ID: "f", Name: "Zip folders", Folder: in, Match: "all", Conditions: []RuleCondition{{"kind", "is", "folder"}},
		Actions: []RuleAction{{Type: "compress", To: filepath.Join(f.root, "folderzips")}}}
	out = e.runRule(rf, runManual)
	if !f.exists("folderzips/Holiday.zip") || f.exists("folderzips/Project Examplecorp.zip") {
		t.Fatalf("compress folders: %+v", out)
	}
	if r := findResult(out.results, filepath.Join(in, "Project Examplecorp")); r == nil || !strings.Contains(r.Error, "1 item inside is in the cloud") {
		t.Fatalf("folder skip reason: %+v", out.results)
	}

	// the dry run (rule preview) shows the same skip
	matches, _, err := e.dryRun(context.Background(), rc)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range matches {
		if m.Path == filepath.Join(in, "cloud-report.csv") && len(m.Actions) == 1 && strings.HasPrefix(m.Actions[0].Error, "Skipped: in the cloud") {
			found = true
		}
	}
	if !found {
		t.Fatalf("dry run: %+v", matches)
	}
}

// An automatic run skips a cloud-only file once (memo) and handles it after
// it has been downloaded, even when size and date stay the same.
func TestFRuleCloudOnlyHandledAfterDownload(t *testing.T) {
	f := newRulesFix(t)
	in := f.mkdirB("in")
	f.write("in/report.csv", "1,2")
	var cloud atomic.Bool
	cloud.Store(true)
	t.Cleanup(platform.SetTestDatalessInfo(func(fi os.FileInfo) bool {
		return cloud.Load() && fi.Name() == "report.csv"
	}))
	e := f.api.rulesEngine()
	r := Rule{ID: "c", Name: "Zip", Folder: in, Match: "all", ApplyTo: "all", Conditions: []RuleCondition{{"ext", "is", "csv"}},
		Actions: []RuleAction{{Type: "compress", To: filepath.Join(f.root, "zips")}}}
	clearGuard := func() {
		e.mu.Lock()
		e.guard = map[string]time.Time{}
		e.mu.Unlock()
	}
	if out := e.runRule(r, runAuto); out.processed != 0 || len(out.results) != 1 || out.results[0].Error == "" {
		t.Fatalf("first run: %+v", out)
	}
	clearGuard()
	if out := e.runRule(r, runAuto); len(out.results) != 0 {
		t.Fatalf("still cloud-only, logged again: %+v", out)
	}
	cloud.Store(false) // downloaded
	clearGuard()
	if out := e.runRule(r, runAuto); out.processed != 1 || !f.exists("zips/report.csv.zip") {
		t.Fatalf("after download: %+v", out)
	}
}

func findResult(rs []RuleResult, p string) *RuleResult {
	for i := range rs {
		if rs[i].Path == p {
			return &rs[i]
		}
	}
	return nil
}
