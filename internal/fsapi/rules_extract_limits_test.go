package fsapi

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// zipOfSize writes a zip whose one member expands to n zero bytes.
func zipOfSize(t *testing.T, p string, n int) {
	t.Helper()
	zf, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(zf)
	w, _ := zw.Create("big.bin")
	w.Write(make([]byte, n))
	zw.Close()
	zf.Close()
}

func extractRule(in string) Rule {
	return Rule{ID: "x", Name: "Extract downloaded archives", Folder: in, Match: "all", ApplyTo: "all",
		Conditions: []RuleCondition{{"ext", "is", "zip"}}, Actions: []RuleAction{{Type: "extract"}, {Type: "trash"}}}
}

// A rule never extracts more than rulesExtractMax: a small archive that
// expands to a huge size (a zip bomb in Downloads) is left alone, with the
// reason in the log, and the archive is not trashed.
func TestRulesExtractTotalLimit(t *testing.T) {
	f := newRulesFix(t)
	in := f.mkdirB("in")
	zipOfSize(t, filepath.Join(in, "bomb.zip"), 3e6)
	old := rulesExtractMax
	rulesExtractMax = 1e6
	t.Cleanup(func() { rulesExtractMax = old })
	e := f.api.rulesEngine()
	r := extractRule(in)
	matches, _, err := e.dryRun(context.Background(), r)
	if err != nil || len(matches) != 1 || !strings.HasPrefix(matches[0].Actions[0].Error, "Not extracted") {
		t.Fatalf("preview: %+v %v", matches, err)
	}
	out := e.runRule(r, runAuto)
	if out.processed != 0 || f.exists("in/bomb") || !f.exists("in/bomb.zip") {
		t.Fatalf("extracted beyond the limit: %+v", out.results)
	}
	if len(out.results) != 1 || !strings.Contains(out.results[0].Error, "3 MB") {
		t.Fatalf("no reason: %+v", out.results)
	}
}

// A rule extracts only what fits on the destination volume, keeping
// rulesExtractReserve free for everything else.
func TestRulesExtractFreeSpace(t *testing.T) {
	f := newRulesFix(t)
	in := f.mkdirB("in")
	zipOfSize(t, filepath.Join(in, "data.zip"), 3e6)
	oldR, oldF := rulesExtractReserve, rulesFreeSpace
	rulesExtractReserve = 1e6
	rulesFreeSpace = func(string) (int64, bool) { return 3.5e6, true }
	t.Cleanup(func() { rulesExtractReserve, rulesFreeSpace = oldR, oldF })
	e := f.api.rulesEngine()
	out := e.runRule(extractRule(in), runAuto)
	if out.processed != 0 || f.exists("in/data") || !f.exists("in/data.zip") {
		t.Fatalf("extracted without room: %+v", out.results)
	}
	if len(out.results) != 1 || !strings.Contains(out.results[0].Error, "free") {
		t.Fatalf("no reason: %+v", out.results)
	}
	rulesFreeSpace = func(string) (int64, bool) { return 10e6, true }
	if out := e.runRule(extractRule(in), runManual); out.processed != 1 || !f.exists("in/data/big.bin") {
		t.Fatalf("not extracted with room: %+v", out.results)
	}
}

// Quitting stops an extraction by a rule: the half-extracted folder is
// removed and the archive stays.
func TestRulesExtractCancelled(t *testing.T) {
	f := newRulesFix(t)
	in := f.mkdirB("in")
	files := map[string]string{}
	for i := 0; i < 4000; i++ {
		files["many/f"+strconv.Itoa(i)+".txt"] = "x"
	}
	rulesZip(t, filepath.Join(in, "many.zip"), files)
	e := f.api.rulesEngine()
	done := make(chan ruleRunOut)
	go func() { done <- e.runRule(extractRule(in), runAuto) }()
	waitFor(t, 5*time.Second, "extraction started", func() bool {
		des, _ := os.ReadDir(filepath.Join(in, "many", "many"))
		return len(des) > 0
	})
	e.cancel() // what close does when Strom quits
	<-done
	if f.exists("in/many") || !f.exists("in/many.zip") {
		t.Fatalf("extraction ran on after the cancel (left: %v)", f.listNames("in"))
	}
}
