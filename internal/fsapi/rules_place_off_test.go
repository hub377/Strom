package fsapi

import (
	"net/url"
	"path/filepath"
	"testing"
)

// A propose-place rule on a folder set to Off, tested or run, gives no
// suggestion and leaves nothing in Strom Mind: no node, no proposal, no
// entry in the Tree (PRIVACY.md: Off means Strom Mind knows nothing about
// those files, not even their names).
func TestRuleProposePlaceSkipsOffFolders(t *testing.T) {
	f := newRulesFix(t)
	for _, n := range []string{"Kickoff", "Budget", "Plan", "Minutes"} {
		f.write("Documents/Work/PYCH-12 "+n+".txt", "project alpha "+n)
	}
	secret := f.write("Documents/Private/PYCH-12 Salary review.pdf", "x")
	private := filepath.Dir(secret)
	if code := f.do("POST", "/api/mind/privacy", map[string]any{"path": private, "level": "off"}, nil); code != 200 {
		t.Fatal(code)
	}
	m := f.api.Mind()
	if m == nil {
		t.Fatal("no Strom Mind")
	}
	m.Scan()
	m.ProcessAll()
	rule := map[string]any{"name": "Place private", "folder": "~/Documents/Private",
		"conditions": []any{cond("ext", "is", "pdf")},
		"actions":    []any{map[string]any{"type": "propose-place"}}}
	var out ruleTestResp
	if code := f.do("POST", "/api/rules/test", map[string]any{"rule": rule}, &out); code != 200 {
		t.Fatalf("test %d %s", code, out.Error)
	}
	if len(out.Matches) != 1 || out.Matches[0].Actions[0].Target != "No suggestion" {
		t.Fatalf("dry run %+v", out)
	}
	rules := f.saveRules(rule)
	f.do("POST", "/api/rules/run", map[string]any{"id": rules[0].ID}, nil)
	for _, p := range m.Proposals("all", 0) {
		if p.Kind == "place" {
			t.Errorf("place proposal for an Off folder: %+v", p)
		}
	}
	for _, p := range []string{secret, private} {
		if code := f.do("GET", "/api/mind/node?"+url.Values{"path": {p}}.Encode(), nil, nil); code != 404 {
			t.Errorf("node for %s: %d, want 404", p, code)
		}
	}
	var d struct{ Files []treeFile }
	if code := f.do("GET", "/api/tree/data", nil, &d); code != 200 {
		t.Fatal(code)
	}
	for _, x := range d.Files {
		if x.Full == secret {
			t.Fatalf("a file of an Off folder is in the tree: %s", x.Full)
		}
	}
}
