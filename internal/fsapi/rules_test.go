package fsapi

import (
	"archive/zip"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"strom/internal/finder"
	"strom/internal/platform"
)

// rulesFix is a bxFix with short engine timings and an SSE subscription.
type rulesFix struct {
	*bxFix
	trash string
	ch    chan []byte
}

func newRulesFix(t *testing.T) *rulesFix {
	t.Helper()
	oldD, oldS, oldW, oldG, oldHook := rulesDebounce, rulesScanInterval, rulesStableWait, rulesLoopGuard, rulesShortcutHook
	oldSweep, oldPoll, oldVol := watchTunables()
	rulesDebounce = 40 * time.Millisecond
	rulesScanInterval = time.Hour
	rulesStableWait = 30 * time.Millisecond
	rulesLoopGuard = time.Minute
	watchTunablesMu.Lock()
	watchVolumes = false
	watchSweepInterval = 50 * time.Millisecond
	watchPollInterval = 100 * time.Millisecond
	watchTunablesMu.Unlock()
	t.Cleanup(func() {
		rulesDebounce, rulesScanInterval, rulesStableWait, rulesLoopGuard, rulesShortcutHook = oldD, oldS, oldW, oldG, oldHook
		watchTunablesMu.Lock()
		watchVolumes, watchSweepInterval, watchPollInterval = oldVol, oldSweep, oldPoll
		watchTunablesMu.Unlock()
	})
	return newRulesFixIn(t, t.TempDir(), t.TempDir())
}

func newRulesFixIn(t *testing.T, root, cfg string) *rulesFix {
	p := platform.NewTest(nil)
	p.Dir = t.TempDir()
	api := New(Options{Platform: p, Home: root, ConfigDir: cfg})
	f := &rulesFix{bxFix: &bxFix{t: t, root: root, cfg: cfg, api: api}, trash: p.Dir}
	hub := api.eventHub()
	f.ch = hub.subscribe()
	t.Cleanup(func() {
		api.Close()
		hub.unsubscribe(f.ch)
	})
	// the first arm runs in the background; tests start from an armed
	// engine (and an arm that ends later would drop the memo of the
	// unsaved rules they run directly)
	select {
	case <-api.rulesEngine().armed:
	case <-time.After(10 * time.Second):
		t.Fatal("rules engine not armed")
	}
	return f
}

func (f *rulesFix) saveRules(rules ...map[string]any) []Rule {
	f.t.Helper()
	if rules == nil {
		rules = []map[string]any{}
	}
	var out struct {
		OK    bool   `json:"ok"`
		Rules []Rule `json:"rules"`
		Error string `json:"error"`
	}
	if code := f.do("POST", "/api/rules", map[string]any{"rules": rules}, &out); code != 200 || !out.OK {
		f.t.Fatalf("save rules: %d %s", code, out.Error)
	}
	return out.Rules
}

func (f *rulesFix) ruleEvents(d time.Duration) []map[string]any {
	var out []map[string]any
	deadline := time.After(d)
	for {
		select {
		case data := <-f.ch:
			var ev map[string]any
			json.Unmarshal(data, &ev)
			if ev["type"] == "rule" {
				out = append(out, ev)
			}
		case <-deadline:
			return out
		}
	}
}

func waitFor(t *testing.T, d time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func cond(field, op string, v any) map[string]any {
	return map[string]any{"field": field, "op": op, "value": v}
}

func TestRulesValidation(t *testing.T) {
	f := newRulesFix(t)
	dir := f.mkdirB("in")
	good := func() map[string]any {
		return map[string]any{"name": "R", "enabled": true, "folder": dir,
			"conditions": []any{cond("ext", "is", "pdf")},
			"actions":    []any{map[string]any{"type": "move", "to": "~/Out/{YYYY}"}}}
	}
	with := func(k string, v any) map[string]any { r := good(); r[k] = v; return r }
	bad := []struct {
		label string
		rule  map[string]any
		want  string
	}{
		{"relative folder", with("folder", "in"), "absolute"},
		{"missing folder", with("folder", filepath.Join(f.root, "nope")), "doesn't exist"},
		{"root", with("folder", "/"), "root"},
		{"no folder", with("folder", ""), "folder"},
		{"match", with("match", "some"), "match"},
		{"applyTo", with("applyTo", "old"), "applyTo"},
		{"no conditions", with("conditions", []any{}), "condition"},
		{"unknown field", with("conditions", []any{cond("color", "is", "x")}), "unknown condition field"},
		{"bad op", with("conditions", []any{cond("size", "contains", "1")}), "operator"},
		{"bad size", with("conditions", []any{cond("size", "gt", "big")}), "invalid size"},
		{"bad age", with("conditions", []any{cond("age", "gt", "old")}), "days"},
		{"bad date", with("conditions", []any{cond("added", "lt", "2024-13-40")}), "invalid date"},
		{"bad glob", with("conditions", []any{cond("name", "matches", "[a")}), "pattern"},
		{"empty value", with("conditions", []any{cond("name", "is", "")}), "needs a value"},
		{"no actions", with("actions", []any{}), "action"},
		{"unknown action", with("actions", []any{map[string]any{"type": "delete"}}), "unknown action"},
		{"move without to", with("actions", []any{map[string]any{"type": "move"}}), "destination"},
		{"relative to", with("actions", []any{map[string]any{"type": "copy", "to": "Docs"}}), "absolute"},
		{"unknown token", with("actions", []any{map[string]any{"type": "move", "to": "~/{HOUR}"}}), "unknown token"},
		{"bad conflict", with("actions", []any{map[string]any{"type": "move", "to": "~/x", "conflict": "merge"}}), "conflict"},
		{"rename without mask", with("actions", []any{map[string]any{"type": "rename"}}), "mask"},
		{"tag without tags", with("actions", []any{map[string]any{"type": "tag", "tags": []string{" "}}}), "tag"},
		{"script path", with("actions", []any{map[string]any{"type": "script", "script": "script:../x.sh"}}), "script"},
		{"shortcut name", with("actions", []any{map[string]any{"type": "shortcut"}}), "shortcut"},
		{"trash not last", with("actions", []any{map[string]any{"type": "trash"}, map[string]any{"type": "tag", "tags": []string{"Red"}}}), "last"},
	}
	for _, c := range bad {
		var out map[string]any
		code := f.do("POST", "/api/rules", map[string]any{"rules": []any{c.rule}}, &out)
		msg, _ := out["error"].(string)
		if code != 400 || !strings.Contains(msg, c.want) {
			t.Errorf("%s: %d %q (want %q)", c.label, code, msg, c.want)
		}
	}
	many := make([]any, 21)
	for i := range many {
		many[i] = cond("ext", "is", "pdf")
	}
	if code := f.do("POST", "/api/rules", map[string]any{"rules": []any{with("conditions", many)}}, nil); code != 400 {
		t.Errorf("21 conditions: %d", code)
	}
	tooMany := make([]any, 101)
	for i := range tooMany {
		tooMany[i] = good()
	}
	if code := f.do("POST", "/api/rules", map[string]any{"rules": tooMany}, nil); code != 400 {
		t.Errorf("101 rules: %d", code)
	}
	dup := good()
	dup["id"] = "x"
	if code := f.do("POST", "/api/rules", map[string]any{"rules": []any{dup, dup}}, nil); code != 400 {
		t.Errorf("duplicate ids: %d", code)
	}

	// normalization: id, defaults, script id, ~ folder; a disabled rule may point at a missing folder
	disabled := with("folder", filepath.Join(f.root, "unplugged"))
	disabled["enabled"] = false
	sc := with("actions", []any{map[string]any{"type": "script", "script": "tidy.sh"}, map[string]any{"type": "shortcut", "shortcut": "shortcut:Send"}})
	sc["folder"] = "~/in"
	rules := f.saveRules(good(), disabled, sc)
	if len(rules) != 3 || rules[0].ID == "" || rules[0].ID == rules[2].ID {
		t.Fatalf("ids: %+v", rules)
	}
	r := rules[0]
	if r.Match != "all" || r.ApplyTo != "new" || r.Actions[0].Conflict != "keepboth" || r.EnabledAt == 0 {
		t.Errorf("defaults: %+v", r)
	}
	if rules[1].EnabledAt != 0 || rules[2].Folder != dir || rules[2].Actions[0].Script != "script:tidy.sh" || rules[2].Actions[1].Shortcut != "Send" {
		t.Errorf("normalized: %+v", rules[1:])
	}
}

func (f *bxFix) mkdirB(rel string) string {
	p := filepath.Join(f.root, rel)
	if err := os.MkdirAll(p, 0o755); err != nil {
		f.t.Fatal(err)
	}
	return p
}

func TestRulesStorage(t *testing.T) {
	f := newRulesFix(t)
	dir := f.mkdirB("in")
	rule := map[string]any{"id": "r1", "name": "Keep", "enabled": true, "folder": dir,
		"conditions": []any{cond("name", "contains", "zzz")},
		"actions":    []any{map[string]any{"type": "tag", "tags": []string{"Red"}}}}
	rules := f.saveRules(rule)
	fi, err := os.Stat(filepath.Join(f.cfg, "rules.json"))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("rules.json: %v %v", fi, err)
	}
	enabledAt := rules[0].EnabledAt
	time.Sleep(5 * time.Millisecond)
	// re-saving keeps enabledAt (even when the client sends something else)
	rule["enabledAt"] = 1
	rule["name"] = "Keep 2"
	if again := f.saveRules(rule); again[0].EnabledAt != enabledAt {
		t.Errorf("enabledAt changed: %d → %d", enabledAt, again[0].EnabledAt)
	}
	var got struct {
		Rules []Rule `json:"rules"`
	}
	f.do("GET", "/api/rules", nil, &got)
	if len(got.Rules) != 1 || got.Rules[0].Name != "Keep 2" || got.Rules[0].EnabledAt != enabledAt {
		t.Fatalf("GET: %+v", got)
	}
	// disabling clears it; re-enabling sets a new one
	rule["enabled"] = false
	if r := f.saveRules(rule); r[0].EnabledAt != 0 {
		t.Errorf("disabled enabledAt %d", r[0].EnabledAt)
	}
	rule["enabled"] = true
	if r := f.saveRules(rule); r[0].EnabledAt <= enabledAt {
		t.Errorf("re-enabled enabledAt %d", r[0].EnabledAt)
	}
	// a second API on the same config dir loads the file; corrupt entries are dropped
	data, _ := os.ReadFile(filepath.Join(f.cfg, "rules.json"))
	var doc map[string][]map[string]any
	json.Unmarshal(data, &doc)
	doc["rules"] = append(doc["rules"], map[string]any{"name": "broken", "folder": "relative"})
	data, _ = json.Marshal(doc)
	os.WriteFile(filepath.Join(f.cfg, "rules.json"), data, 0o600)
	g := newRulesFixIn(t, f.root, f.cfg)
	var got2 struct {
		Rules []Rule `json:"rules"`
	}
	g.do("GET", "/api/rules", nil, &got2)
	if len(got2.Rules) != 1 || got2.Rules[0].ID != "r1" {
		t.Fatalf("reload: %+v", got2)
	}
	if code := g.do("GET", "/api/rules/log", nil, nil); code != 200 {
		t.Errorf("log %d", code)
	}
	if code := g.do("PUT", "/api/rules", nil, nil); code != 405 {
		t.Errorf("PUT %d", code)
	}
}

func TestRuleConditions(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, size int) *ruleItem {
		p := filepath.Join(dir, name)
		os.WriteFile(p, make([]byte, size), 0o644)
		fi, _ := os.Lstat(p)
		return &ruleItem{path: p, name: name, fi: fi}
	}
	os.Mkdir(filepath.Join(dir, "Sub.dir"), 0o755)
	sfi, _ := os.Lstat(filepath.Join(dir, "Sub.dir"))
	sub := &ruleItem{path: filepath.Join(dir, "Sub.dir"), name: "Sub.dir", fi: sfi, isDir: true}
	pdf := write("Invoice-2024.PDF", 2500)
	img := write("IMG_0001.heic", 10)
	now := time.Now()
	cases := []struct {
		c    RuleCondition
		it   *ruleItem
		want bool
	}{
		{RuleCondition{"name", "is", "invoice-2024.pdf"}, pdf, true},
		{RuleCondition{"name", "isNot", "invoice-2024.pdf"}, pdf, false},
		{RuleCondition{"name", "contains", "VOICE"}, pdf, true},
		{RuleCondition{"name", "startsWith", "img_"}, img, true},
		{RuleCondition{"name", "endsWith", ".heic"}, img, true},
		{RuleCondition{"name", "matches", "invoice-*.pdf"}, pdf, true},
		{RuleCondition{"name", "matches", "IMG_[0-9]*"}, img, true},
		{RuleCondition{"name", "matches", "*.jpg"}, img, false},
		{RuleCondition{"ext", "is", ".pdf"}, pdf, true},
		{RuleCondition{"ext", "is", "jpg, heic"}, img, true},
		{RuleCondition{"ext", "isNot", "jpg,heic"}, img, false},
		{RuleCondition{"ext", "is", "dir"}, sub, false},
		{RuleCondition{"kind", "is", "pdf"}, pdf, true},
		{RuleCondition{"kind", "is", "document"}, pdf, true},
		{RuleCondition{"kind", "is", "image"}, img, true},
		{RuleCondition{"kind", "isNot", "image"}, pdf, true},
		{RuleCondition{"kind", "is", "folder"}, sub, true},
		{RuleCondition{"kind", "is", "folder"}, pdf, false},
		{RuleCondition{"kind", "is", "PDF document"}, pdf, true},
		{RuleCondition{"size", "gt", "2 KB"}, pdf, true},
		{RuleCondition{"size", "gt", "2 KiB"}, pdf, true},
		{RuleCondition{"size", "lt", "2.4k"}, pdf, false},
		{RuleCondition{"size", "is", 2500.0}, pdf, true},
		{RuleCondition{"size", "gt", "0"}, sub, false},
		{RuleCondition{"age", "lt", "1"}, pdf, true},
		{RuleCondition{"age", "gt", "30 days"}, pdf, false},
		{RuleCondition{"age", "is", 0.0}, pdf, true},
		{RuleCondition{"added", "is", "today"}, pdf, true},
		{RuleCondition{"added", "is", "yesterday"}, pdf, false},
		{RuleCondition{"added", "gt", now.AddDate(0, 0, -3).Format("2006-01-02")}, pdf, true},
		{RuleCondition{"added", "lt", now.AddDate(0, 0, -3).Format("2006-01-02")}, pdf, false},
		{RuleCondition{"added", "isNot", "yesterday"}, pdf, true},
	}
	for _, c := range cases {
		rc, err := compileCondition(c.c)
		if err != nil {
			t.Errorf("%+v: %v", c.c, err)
			continue
		}
		c.it.tagOK = false
		if got := rc.eval(c.it, now); got != c.want {
			t.Errorf("%+v on %s: %v want %v", c.c, c.it.name, got, c.want)
		}
	}
	// all / any
	cr, _ := compileRule(Rule{Match: "all", Conditions: []RuleCondition{{"ext", "is", "pdf"}, {"name", "contains", "nope"}}})
	if cr.matches(pdf, now) {
		t.Error("all matched")
	}
	cr.Match = "any"
	if !cr.matches(pdf, now) {
		t.Error("any didn't match")
	}
	// hidden and temp names are skipped unless a condition names them
	if !cr.skipName(".DS_Store") || !cr.skipName("a.pdf.crdownload") || !cr.skipName("x.part") || cr.skipName("a.pdf") {
		t.Error("skipName defaults")
	}
	cr2, _ := compileRule(Rule{Conditions: []RuleCondition{{"name", "startsWith", ".env"}, {"ext", "is", "part"}}})
	if cr2.skipName(".envrc") || cr2.skipName("x.part") || !cr2.skipName("x.download") {
		t.Error("skipName with conditions")
	}
	// tags
	requireXattrs(t, dir)
	finder.SetTagTestMode(true)
	if _, err := finder.ChangeTags(pdf.path, []finder.Tag{{Name: "Work", Color: "blue"}}, nil); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		c    RuleCondition
		want bool
	}{
		{RuleCondition{"tag", "is", "work"}, true},
		{RuleCondition{"tag", "isNot", "Work"}, false},
		{RuleCondition{"tag", "contains", "or"}, true},
		{RuleCondition{"tag", "matches", "W*"}, true},
		{RuleCondition{"tag", "is", "Red"}, false},
	} {
		rc, _ := compileCondition(c.c)
		pdf.tagOK = false
		if got := rc.eval(pdf, now); got != c.want {
			t.Errorf("%+v: %v", c.c, got)
		}
	}
}

func TestRuleTokens(t *testing.T) {
	p := filepath.Join(t.TempDir(), "Scan 01.PDF")
	os.WriteFile(p, nil, 0o644)
	fi, _ := os.Lstat(p)
	d := ruleDateAdded(fi).Local()
	got := expandRuleTokens("/x/{YYYY}/{MM}-{DD}/{ext}/{name}{FOO}", p, fi)
	want := "/x/" + strconv.Itoa(d.Year()) + "/" + pad2(int(d.Month())) + "-" + pad2(d.Day()) + "/pdf/Scan 01{FOO}"
	if got != want {
		t.Fatalf("%q want %q", got, want)
	}
}

type ruleTestResp struct {
	Matches []struct {
		Path    string          `json:"path"`
		Actions []RulePlanEntry `json:"actions"`
	} `json:"matches"`
	Truncated bool   `json:"truncated"`
	Error     string `json:"error"`
}

type ruleRunResp struct {
	Processed int          `json:"processed"`
	Results   []RuleResult `json:"results"`
	Error     string       `json:"error"`
}

func TestRulesDryRun(t *testing.T) {
	f := newRulesFix(t)
	inv := f.write("Downloads/invoice.pdf", "pdf")
	f.write("Downloads/notes.txt", "t")
	f.write("Downloads/.hidden.pdf", "h")
	f.write("Downloads/big.pdf.crdownload", "x")
	fi, _ := os.Lstat(inv)
	year := strconv.Itoa(ruleDateAdded(fi).Local().Year())
	f.write("Invoices/"+year+"/invoice.pdf", "taken")
	rule := map[string]any{"name": "Invoices", "folder": "~/Downloads",
		"conditions": []any{cond("ext", "is", "pdf")},
		"actions": []any{
			map[string]any{"type": "move", "to": "~/Invoices/{YYYY}"},
			map[string]any{"type": "rename", "mask": "[N]-{YYYY}"},
			map[string]any{"type": "tag", "tags": []string{"Red", "Paid"}},
			map[string]any{"type": "trash"},
		}}
	var out ruleTestResp
	if code := f.do("POST", "/api/rules/test", map[string]any{"rule": rule}, &out); code != 200 {
		t.Fatalf("test %d %s", code, out.Error)
	}
	if len(out.Matches) != 1 || out.Matches[0].Path != inv || out.Truncated {
		t.Fatalf("matches %+v", out)
	}
	acts := out.Matches[0].Actions
	wantMove := filepath.Join(f.root, "Invoices", year, "invoice 2.pdf")
	if len(acts) != 4 || acts[0].Type != "move" || acts[0].Target != wantMove ||
		acts[1].Target != filepath.Join(f.root, "Invoices", year, "invoice 2-"+year+".pdf") ||
		acts[2].Target != "Red, Paid" || acts[3].Target != "Trash" {
		t.Fatalf("plan %+v", acts)
	}
	if !f.exists("Downloads/invoice.pdf") || f.exists("Invoices/"+year+"/invoice 2.pdf") {
		t.Fatal("dry run changed files")
	}
	if code := f.do("POST", "/api/rules/test", map[string]any{}, nil); code != 400 {
		t.Errorf("no rule: %d", code)
	}
	if code := f.do("POST", "/api/rules/test", map[string]any{"rule": map[string]any{"folder": "/nope/x", "conditions": []any{cond("ext", "is", "a")}, "actions": []any{map[string]any{"type": "trash"}}}}, nil); code != 400 {
		t.Errorf("missing folder: %d", code)
	}
}

func TestRulesRunManualAndUndo(t *testing.T) {
	f := newRulesFix(t)
	requireXattrs(t, f.root)
	a := f.write("in/a.pdf", "a")
	f.write("in/b.pdf", "b")
	f.write("in/keep.txt", "k")
	rules := f.saveRules(map[string]any{"id": "inv", "name": "Invoices", "enabled": false, "folder": filepath.Join(f.root, "in"),
		"conditions": []any{cond("ext", "is", "pdf")},
		"actions": []any{
			map[string]any{"type": "tag", "tags": []string{"Red"}},
			map[string]any{"type": "move", "to": "~/out/{ext}"},
			map[string]any{"type": "rename", "mask": "done-[N]"},
		}})
	var out ruleRunResp
	if code := f.do("POST", "/api/rules/run", map[string]any{"id": rules[0].ID}, &out); code != 200 {
		t.Fatalf("run %d %s", code, out.Error)
	}
	if out.Processed != 2 || len(out.Results) != 6 {
		t.Fatalf("run %+v", out)
	}
	for _, r := range out.Results {
		if r.Error != "" {
			t.Errorf("result error %+v", r)
		}
	}
	if !f.exists("out/pdf/done-a.pdf") || !f.exists("out/pdf/done-b.pdf") || f.exists("in/a.pdf") || !f.exists("in/keep.txt") {
		t.Fatal("files not moved/renamed")
	}
	tags, _ := finder.ReadTags(filepath.Join(f.root, "out/pdf/done-a.pdf"))
	if len(tags) != 1 || tags[0].Name != "Red" || tags[0].Color != "red" {
		t.Fatalf("tags %+v", tags)
	}
	evs := f.ruleEvents(100 * time.Millisecond)
	if len(evs) != 1 || evs[0]["rule"] != "Invoices" || evs[0]["count"] != float64(2) {
		t.Fatalf("events %+v", evs)
	}
	var lg struct {
		Entries []RuleLogEntry `json:"entries"`
	}
	f.do("GET", "/api/rules/log", nil, &lg)
	if len(lg.Entries) != 6 || lg.Entries[0].Action != "rename" || lg.Entries[0].Rule != "Invoices" || lg.Entries[5].Path != a {
		t.Fatalf("log %+v", lg.Entries)
	}
	var undo struct {
		Items []UndoEntry `json:"items"`
	}
	f.do("GET", "/api/undo", nil, &undo)
	if len(undo.Items) != 1 || undo.Items[0].Label != "Rule “Invoices” (2 items)" {
		t.Fatalf("undo %+v", undo.Items)
	}
	if code := f.do("POST", "/api/undo", nil, nil); code != 200 {
		t.Fatalf("undo %d", code)
	}
	if !f.exists("in/a.pdf") || !f.exists("in/b.pdf") || f.exists("out") {
		t.Fatal("undo didn't restore (or left created folders)")
	}
	if tags, _ := finder.ReadTags(a); len(tags) != 0 {
		t.Fatalf("tags not restored: %+v", tags)
	}
	if code := f.do("POST", "/api/rules/run", map[string]any{"id": "nope"}, nil); code != 404 {
		t.Errorf("unknown id: %d", code)
	}
}

func TestRulesConflictPolicies(t *testing.T) {
	f := newRulesFix(t)
	f.write("in/a.txt", "new")
	f.write("out/a.txt", "old")
	run := func(conflict string) ruleRunResp {
		rules := f.saveRules(map[string]any{"id": "c", "name": "C", "folder": filepath.Join(f.root, "in"),
			"conditions": []any{cond("name", "is", "a.txt")},
			"actions":    []any{map[string]any{"type": "copy", "to": "~/out", "conflict": conflict}}})
		var out ruleRunResp
		f.do("POST", "/api/rules/run", map[string]any{"id": rules[0].ID}, &out)
		return out
	}
	if out := run("skip"); out.Processed != 0 || len(out.Results) != 1 || !strings.HasPrefix(out.Results[0].Error, "Skipped") {
		t.Fatalf("skip %+v", out)
	}
	if out := run("keepboth"); out.Processed != 1 || !f.exists("out/a 2.txt") {
		t.Fatalf("keepboth %+v", out)
	}
	if out := run("replace"); out.Processed != 1 || f.read("out/a.txt") != "new" {
		t.Fatalf("replace %+v", out)
	}
	// undo of the replace puts the old file back
	if code := f.do("POST", "/api/undo", nil, nil); code != 200 || f.read("out/a.txt") != "old" {
		t.Fatalf("undo replace %d", code)
	}
}

func rulesZip(t *testing.T, p string, files map[string]string) {
	t.Helper()
	zf, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(zf)
	for name, body := range files {
		w, _ := zw.Create(name)
		w.Write([]byte(body))
	}
	zw.Close()
	zf.Close()
}

func TestRulesExtractCompressTrash(t *testing.T) {
	f := newRulesFix(t)
	in := f.mkdirB("in")
	rulesZip(t, filepath.Join(in, "pack.zip"), map[string]string{"x.txt": "x", "d/y.txt": "y"})
	f.write("in/report.csv", "1,2")
	rules := f.saveRules(
		map[string]any{"id": "x", "name": "Extract", "folder": in,
			"conditions": []any{cond("kind", "is", "archive")},
			"actions":    []any{map[string]any{"type": "extract"}, map[string]any{"type": "trash"}}},
		map[string]any{"id": "z", "name": "Zip", "folder": in,
			"conditions": []any{cond("ext", "is", "csv")},
			"actions":    []any{map[string]any{"type": "compress", "to": "~/zips"}}})
	var out ruleRunResp
	if f.do("POST", "/api/rules/run", map[string]any{"id": rules[0].ID}, &out); out.Processed != 1 {
		t.Fatalf("extract %+v", out)
	}
	if f.read("in/pack/x.txt") != "x" || f.read("in/pack/d/y.txt") != "y" || f.exists("in/pack.zip") {
		t.Fatal("extract+trash")
	}
	if f.do("POST", "/api/rules/run", map[string]any{"id": rules[1].ID}, &out); out.Processed != 1 || !f.exists("zips/report.csv.zip") || !f.exists("in/report.csv") {
		t.Fatalf("compress %+v", out)
	}
	// undo compress (trash the zip), then undo extract (restore archive, trash folder)
	if code := f.do("POST", "/api/undo", nil, nil); code != 200 || f.exists("zips/report.csv.zip") {
		t.Fatalf("undo compress %d", code)
	}
	if code := f.do("POST", "/api/undo", nil, nil); code != 200 || !f.exists("in/pack.zip") || f.exists("in/pack") {
		t.Fatalf("undo extract %d", code)
	}
	// extract on a non-archive reports an error
	f.write("in/fake.zip.txt", "")
	r := Rule{ID: "e", Name: "E", Folder: in, Match: "all", Conditions: []RuleCondition{{"ext", "is", "txt"}}, Actions: []RuleAction{{Type: "extract"}}}
	res := f.api.rulesEngine().runRule(r, runManual)
	if res.processed != 0 || len(res.results) != 1 || !strings.Contains(res.results[0].Error, "Not an archive") {
		t.Fatalf("non-archive %+v", res)
	}
}

func TestRulesScriptAndShortcut(t *testing.T) {
	var mu sync.Mutex
	var calls []string
	f := newRulesFix(t)
	rulesShortcutHook = func(ctx context.Context, name string, paths []string, cwd string) actRun {
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, name+"|"+strings.Join(paths, ",")+"|"+cwd)
		return actRun{OK: true}
	}
	f = newRulesFixIn(t, f.root, f.cfg) // picks up the hook
	in := f.mkdirB("in")
	p := f.write("in/doc.md", "x")
	f.script("mark.sh", "#!/bin/sh\necho \"$1\" > \"$1.seen\"\necho \"dir=$STROM_DIR\" >> \"$1.seen\"\n", 0o700)
	os.Chmod(filepath.Join(f.cfg, "actions"), 0o700)
	rules := f.saveRules(map[string]any{"id": "s", "name": "S", "folder": in,
		"conditions": []any{cond("ext", "is", "md")},
		"actions": []any{
			map[string]any{"type": "shortcut", "shortcut": "Notify"},
			map[string]any{"type": "script", "script": "mark.sh"},
		}})
	var out ruleRunResp
	f.do("POST", "/api/rules/run", map[string]any{"id": rules[0].ID}, &out)
	if out.Processed != 1 || len(out.Results) != 2 || out.Results[1].Error != "" {
		t.Fatalf("run %+v", out)
	}
	if got := f.read("in/doc.md.seen"); got != p+"\ndir="+in+"\n" {
		t.Fatalf("script output %q", got)
	}
	mu.Lock()
	if len(calls) != 1 || calls[0] != "Notify|"+p+"|"+in {
		t.Fatalf("shortcut calls %v", calls)
	}
	mu.Unlock()
	// a blocked script (writable by others) is not run
	os.Remove(filepath.Join(in, "doc.md.seen"))
	os.Chmod(filepath.Join(f.cfg, "actions", "mark.sh"), 0o777)
	f.do("POST", "/api/rules/run", map[string]any{"id": rules[0].ID}, &out)
	if len(out.Results) != 2 || !strings.Contains(out.Results[1].Error, "was not run") || f.exists("in/doc.md.seen") {
		t.Fatalf("blocked %+v", out)
	}
}

func TestRulesEngineNewFiles(t *testing.T) {
	f := newRulesFix(t)
	in := f.mkdirB("in")
	f.write("in/old.pdf", "old")
	f.saveRules(map[string]any{"id": "n", "name": "New PDFs", "enabled": true, "folder": in,
		"conditions": []any{cond("ext", "is", "pdf")},
		"actions":    []any{map[string]any{"type": "move", "to": "~/done"}}})
	// existing items are left alone (applyTo new)
	time.Sleep(200 * time.Millisecond)
	if !f.exists("in/old.pdf") {
		t.Fatal("existing item was processed")
	}
	f.write("in/new.pdf", "new")
	f.write("in/partial.pdf.part", "…")
	f.write("in/.hidden.pdf", "h")
	waitFor(t, 3*time.Second, "new.pdf moved", func() bool { return f.exists("done/new.pdf") })
	time.Sleep(150 * time.Millisecond)
	if !f.exists("in/old.pdf") || !f.exists("in/partial.pdf.part") || !f.exists("in/.hidden.pdf") {
		t.Fatal("skipped items were touched")
	}
	evs := f.ruleEvents(200 * time.Millisecond)
	if len(evs) == 0 || evs[0]["rule"] != "New PDFs" || evs[0]["count"] != float64(1) {
		t.Fatalf("events %+v", evs)
	}
	// a removed baseline item that comes back is new
	os.Remove(filepath.Join(in, "old.pdf"))
	time.Sleep(150 * time.Millisecond)
	f.write("in/old.pdf", "again")
	waitFor(t, 3*time.Second, "old.pdf moved", func() bool { return f.exists("done/old.pdf") })
}

func TestRulesEngineApplyAllAndMemo(t *testing.T) {
	f := newRulesFix(t)
	requireXattrs(t, f.root)
	in := f.mkdirB("in")
	f.write("in/a.txt", "a")
	f.saveRules(map[string]any{"id": "all", "name": "Tag all", "enabled": true, "folder": in, "applyTo": "all",
		"conditions": []any{cond("ext", "is", "txt")},
		"actions":    []any{map[string]any{"type": "tag", "tags": []string{"Green"}}}})
	waitFor(t, 3*time.Second, "a.txt tagged", func() bool {
		tags, _ := finder.ReadTags(filepath.Join(in, "a.txt"))
		return len(tags) == 1
	})
	e := f.api.rulesEngine()
	// further scans don't handle it again (memo), even after the loop guard expired
	e.mu.Lock()
	e.guard = map[string]time.Time{}
	e.mu.Unlock()
	e.mu.Lock()
	e.scheduleLocked(in, 0)
	e.mu.Unlock()
	time.Sleep(200 * time.Millisecond)
	var lg struct {
		Entries []RuleLogEntry `json:"entries"`
	}
	f.do("GET", "/api/rules/log", nil, &lg)
	if len(lg.Entries) != 1 {
		t.Fatalf("log %+v", lg.Entries)
	}
	if got := e.ruleFolders(); len(got) != 1 || got[0] != in {
		t.Fatalf("folders %v", got)
	}
}

func TestRulesSizeStability(t *testing.T) {
	f := newRulesFix(t)
	in := f.mkdirB("in")
	p := f.write("in/growing.bin", "x")
	e := f.api.rulesEngine()
	e.stableWait = 300 * time.Millisecond
	r := Rule{ID: "g", Name: "G", Folder: in, Match: "all", Conditions: []RuleCondition{{"ext", "is", "bin"}},
		Actions: []RuleAction{{Type: "move", To: filepath.Join(f.root, "out"), Conflict: "keepboth"}}}
	done := make(chan ruleRunOut)
	go func() { done <- e.runRule(r, runAuto) }()
	time.Sleep(100 * time.Millisecond)
	fh, _ := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0)
	fh.WriteString("more")
	fh.Close()
	out := <-done
	if out.processed != 0 || !out.again || !f.exists("in/growing.bin") {
		t.Fatalf("growing file handled: %+v", out)
	}
	e.stableWait = 10 * time.Millisecond
	if out := e.runRule(r, runAuto); out.processed != 1 {
		t.Fatalf("stable file not handled: %+v", out)
	}
}

func TestRulesLoopGuard(t *testing.T) {
	f := newRulesFix(t)
	in := f.mkdirB("in")
	f.write("in/a.log", "a")
	e := f.api.rulesEngine()
	r := Rule{ID: "l", Name: "L", Folder: in, Match: "all", ApplyTo: "all", Conditions: []RuleCondition{{"ext", "is", "log"}},
		Actions: []RuleAction{{Type: "rename", Mask: "x[N]", Conflict: "keepboth"}}}
	if out := e.runRule(r, runAuto); out.processed != 1 || !f.exists("in/xa.log") {
		t.Fatalf("first run %+v", out)
	}
	// the renamed item matches again but is protected by the loop guard / memo
	if out := e.runRule(r, runAuto); out.processed != 0 {
		t.Fatalf("second run %+v", out)
	}
	// manual runs ignore both
	if out := e.runRule(r, runManual); out.processed != 1 || !f.exists("in/xxa.log") {
		t.Fatalf("manual run %+v", out)
	}
}

func TestRulesMaxFiles(t *testing.T) {
	f := newRulesFix(t)
	in := f.mkdirB("in")
	for i := 0; i < rulesMaxFiles+5; i++ {
		os.WriteFile(filepath.Join(in, "f"+strconv.Itoa(i)+".txt"), nil, 0o644)
	}
	var out ruleTestResp
	rule := map[string]any{"folder": in, "conditions": []any{cond("ext", "is", "txt")}, "actions": []any{map[string]any{"type": "tag", "tags": []string{"A"}}}}
	f.do("POST", "/api/rules/test", map[string]any{"rule": rule}, &out)
	if len(out.Matches) != rulesMaxFiles || !out.Truncated {
		t.Fatalf("matches %d truncated %v", len(out.Matches), out.Truncated)
	}
}

func TestRulesRecursiveAndClose(t *testing.T) {
	f := newRulesFix(t)
	in := f.mkdirB("in")
	f.mkdirB("in/sub")
	f.saveRules(map[string]any{"id": "rec", "name": "Rec", "enabled": true, "folder": in, "recursive": true,
		"conditions": []any{cond("name", "matches", "*.jpg")},
		"actions":    []any{map[string]any{"type": "move", "to": "~/pics"}}})
	time.Sleep(100 * time.Millisecond)
	f.write("in/sub/p.jpg", "p")
	waitFor(t, 3*time.Second, "sub/p.jpg moved", func() bool { return f.exists("pics/p.jpg") })
	// the watcher hub got the folders through the internal subscription,
	// without SSE "changed" for them
	h := f.api.watchHub()
	h.mu.Lock()
	watched := h.intDirs[in] && h.intDirs[filepath.Join(in, "sub")]
	h.mu.Unlock()
	if !watched {
		t.Fatal("rule folders not watched")
	}
	// Close stops the engine: new files are not handled any more
	f.api.Close()
	f.write("in/q.jpg", "q")
	time.Sleep(300 * time.Millisecond)
	if !f.exists("in/q.jpg") {
		t.Fatal("engine still running after Close")
	}
	// disabling all rules unsubscribes
	g := newRulesFix(t)
	gin := g.mkdirB("in")
	g.saveRules(map[string]any{"id": "x", "name": "X", "enabled": true, "folder": gin,
		"conditions": []any{cond("ext", "is", "jpg")}, "actions": []any{map[string]any{"type": "trash"}}})
	g.saveRules()
	gh := g.api.watchHub()
	gh.mu.Lock()
	n := len(gh.intDirs)
	gh.mu.Unlock()
	if n != 0 {
		t.Fatalf("still subscribed: %d", n)
	}
}
