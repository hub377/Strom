package fsapi

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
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
