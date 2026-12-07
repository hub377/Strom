package fsapi

// Tests for the v0.8 backend (DESIGN §17.3–§17.8).

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

// ---------------------------------------------------------------- §17.3 undo

type undoListResp struct {
	Items []struct {
		ID     int64    `json:"id"`
		Label  string   `json:"label"`
		Source string   `json:"source"`
		Paths  []string `json:"paths"`
	} `json:"items"`
}

type undoToResp struct {
	OK     bool     `json:"ok"`
	Undone []string `json:"undone"`
	Label  string   `json:"label"`
	Error  string   `json:"error"`
}

func TestUndoHistorySourcesAndPaths(t *testing.T) {
	f := newFixture(t)
	f.api.RecordUndo("plain", func() error { return nil })
	many := []string{"/a", "/b", "", "/c", "/d", "/e", "/f"}
	f.api.RecordUndoEx("rule step", UndoSourceRule, many, func() error { return nil })
	f.api.RecordUndoEx("odd", "bogus", nil, func() error { return nil })
	var r undoListResp
	if c := f.get("/api/undo", nil, &r); c != 200 || len(r.Items) != 3 {
		t.Fatalf("%d %+v", c, r)
	}
	if r.Items[0].Label != "odd" || r.Items[0].Source != "user" || r.Items[0].Paths == nil {
		t.Errorf("newest first / default source / paths []: %+v", r.Items[0])
	}
	if got := r.Items[1]; got.Source != "rule" || !reflect.DeepEqual(got.Paths, []string{"/a", "/b", "/c", "/d", "/e"}) {
		t.Errorf("rule entry: %+v", got)
	}
	if r.Items[2].Source != "user" {
		t.Errorf("RecordUndo source: %+v", r.Items[2])
	}
}

func TestUndoToID(t *testing.T) {
	type step struct {
		label string
		err   error
	}
	cases := []struct {
		name       string
		steps      []step
		target     int // index into steps (oldest first)
		wantCode   int
		wantUndone []string
		wantLeft   int
		wantRan    []string
	}{
		{"three newest", []step{{"a", nil}, {"b", nil}, {"c", nil}, {"d", nil}}, 1, 200, []string{"d", "c", "b"}, 1, []string{"d", "c", "b"}},
		{"only last", []step{{"a", nil}, {"b", nil}}, 1, 200, []string{"b"}, 1, []string{"b"}},
		{"stop at error", []step{{"a", nil}, {"b", errors.New("boom")}, {"c", nil}}, 0, 409, []string{"c"}, 1, []string{"c", "b"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			var ran []string
			for _, s := range tc.steps {
				s := s
				f.api.RecordUndo(s.label, func() error { ran = append(ran, s.label); return s.err })
			}
			var list undoListResp
			f.get("/api/undo", nil, &list)
			id := list.Items[len(list.Items)-1-tc.target].ID
			var r undoToResp
			c := f.post("/api/undo", map[string]any{"id": id}, &r)
			if c != tc.wantCode || !reflect.DeepEqual(r.Undone, tc.wantUndone) || r.OK != (c == 200) {
				t.Fatalf("code %d resp %+v", c, r)
			}
			if c != 200 && !strings.Contains(r.Error, "boom") {
				t.Errorf("error text: %q", r.Error)
			}
			if !reflect.DeepEqual(ran, tc.wantRan) {
				t.Errorf("ran %v", ran)
			}
			f.get("/api/undo", nil, &list)
			if len(list.Items) != tc.wantLeft {
				t.Errorf("left %d", len(list.Items))
			}
		})
	}
}

func TestUndoPlainAndErrors(t *testing.T) {
	f := newFixture(t)
	var r undoToResp
	if c := f.post("/api/undo", map[string]any{"id": 99}, &r); c != 404 {
		t.Errorf("unknown id: %d", c)
	}
	f.api.RecordUndo("x", func() error { return nil })
	// no body at all: unchanged behaviour (last entry)
	req := httptest.NewRequest(http.MethodPost, "/api/undo", nil)
	rec := httptest.NewRecorder()
	f.api.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"label":"x"`) {
		t.Errorf("plain undo: %d %s", rec.Code, rec.Body.String())
	}
	if c := f.post("/api/undo", map[string]any{}, &r); c != 409 {
		t.Errorf("nothing to undo: %d", c)
	}
}

func TestRuleUndoSource(t *testing.T) {
	f := newFixture(t)
	f.api.recordRuleUndo("x", "Rule “x”", []ruleUndoStep{{kind: "mkdir", to: "/tmp/x"}, {kind: "move", from: "/a/1", to: "/b/1"}})
	var r undoListResp
	f.get("/api/undo", nil, &r)
	if len(r.Items) != 1 || r.Items[0].Source != "rule" || !reflect.DeepEqual(r.Items[0].Paths, []string{"/a/1"}) {
		t.Errorf("%+v", r.Items)
	}
}

// ---------------------------------------------------------------- §17.4 workspaces

type wsResp struct {
	OK         bool        `json:"ok"`
	Workspaces []Workspace `json:"workspaces"`
	Error      string      `json:"error"`
}

func wsOne(name string, dual bool, paths ...string) map[string]any {
	tabs := []any{}
	for _, p := range paths {
		tabs = append(tabs, map[string]any{"path": p})
	}
	panes := []any{map[string]any{"tabs": tabs, "active": 5}}
	if dual {
		panes = append(panes, map[string]any{"tabs": []any{map[string]any{"path": "/tmp", "view": "icons"}}, "active": 0})
	}
	return map[string]any{"name": name, "dual": dual, "panes": panes}
}

func TestWorkspacesValidation(t *testing.T) {
	f := newFixture(t)
	many := []any{}
	for i := 0; i < wsMax+1; i++ {
		many = append(many, wsOne("w"+strconv.Itoa(i), false, "/"))
	}
	tooManyTabs := []string{}
	for i := 0; i <= wsMaxTabs; i++ {
		tooManyTabs = append(tooManyTabs, "/tmp")
	}
	dup1, dup2 := wsOne("a", false, "/"), wsOne("b", false, "/")
	dup1["id"], dup2["id"] = "same", "same"
	dualOne := wsOne("d", false, "/")
	dualOne["dual"] = true
	cases := []struct {
		name string
		body any
	}{
		{"missing", map[string]any{}},
		{"empty name", map[string]any{"workspaces": []any{wsOne("  ", false, "/")}}},
		{"long name", map[string]any{"workspaces": []any{wsOne(strings.Repeat("x", 81), false, "/")}}},
		{"relative path", map[string]any{"workspaces": []any{wsOne("a", false, "rel/x")}}},
		{"no tabs", map[string]any{"workspaces": []any{wsOne("a", false)}}},
		{"too many", map[string]any{"workspaces": many}},
		{"too many tabs", map[string]any{"workspaces": []any{wsOne("a", false, tooManyTabs...)}}},
		{"duplicate ids", map[string]any{"workspaces": []any{dup1, dup2}}},
		{"dual with one pane", map[string]any{"workspaces": []any{dualOne}}},
		{"wrong type", map[string]any{"workspaces": "x"}},
	}
	for _, tc := range cases {
		var r wsResp
		if c := f.post("/api/workspaces", tc.body, &r); c != 400 || r.Error == "" {
			t.Errorf("%s: %d %+v", tc.name, c, r)
		}
	}
}

func TestWorkspacesSaveAndLoad(t *testing.T) {
	f := newFixture(t)
	var r wsResp
	if c := f.get("/api/workspaces", nil, &r); c != 200 || r.Workspaces == nil || len(r.Workspaces) != 0 {
		t.Fatalf("empty: %d %+v", c, r)
	}
	body := map[string]any{"workspaces": []any{wsOne(" Work ", true, "/a/../b", "~/x"), wsOne("Two", false, "/")}}
	if c := f.post("/api/workspaces", body, &r); c != 200 || !r.OK || len(r.Workspaces) != 2 {
		t.Fatalf("save: %d %+v", c, r)
	}
	w := r.Workspaces[0]
	if w.ID == "" || w.Created == 0 || w.Name != "Work" || !w.Dual || len(w.Panes) != 2 ||
		w.Panes[0].Tabs[0].Path != "/b" || w.Panes[0].Tabs[1].Path != "~/x" || w.Panes[0].Active != 1 ||
		w.Panes[1].Tabs[0].View != "icons" {
		t.Errorf("normalized: %+v", w)
	}
	if r.Workspaces[1].ID == w.ID {
		t.Error("ids not unique")
	}
	var g wsResp
	f.get("/api/workspaces", nil, &g)
	if !reflect.DeepEqual(g.Workspaces, r.Workspaces) {
		t.Errorf("reload differs:\n%+v\n%+v", g.Workspaces, r.Workspaces)
	}
	// ids are kept on update; the settings endpoint validates the same key
	body = map[string]any{"workspaces": []any{map[string]any{"id": w.ID, "name": "Renamed", "created": w.Created,
		"panes": []any{map[string]any{"tabs": []any{map[string]any{"path": "/"}}}}}}}
	if c := f.post("/api/workspaces", body, &r); c != 200 || r.Workspaces[0].ID != w.ID || r.Workspaces[0].Created != w.Created {
		t.Errorf("update: %d %+v", c, r)
	}
	var s struct {
		Settings map[string]any `json:"settings"`
		Error    string         `json:"error"`
	}
	f.get("/api/settings", nil, &s)
	if l, ok := s.Settings["workspaces"].([]any); !ok || len(l) != 1 {
		t.Errorf("settings view: %#v", s.Settings["workspaces"])
	}
	if c := f.post("/api/settings", map[string]any{"settings": map[string]any{"workspaces": []any{map[string]any{"name": ""}}}}, &s); c != 400 {
		t.Errorf("settings validation: %d", c)
	}
	if c := f.post("/api/settings", map[string]any{"settings": map[string]any{"smartFolders": "nope"}}, &s); c != 400 {
		t.Errorf("smartFolders settings validation: %d", c)
	}
}

func TestWorkspacesFitInSettings(t *testing.T) {
	// 50 workspaces × 2 panes × 20 long tabs must be storable
	f := newFixture(t)
	list := []any{}
	long := "/" + strings.Repeat("d", 60)
	for i := 0; i < wsMax; i++ {
		paths := make([]string, wsMaxTabs)
		for k := range paths {
			paths[k] = long + strconv.Itoa(k)
		}
		w := wsOne("w"+strconv.Itoa(i), false, paths...)
		w["panes"] = append(w["panes"].([]any), w["panes"].([]any)[0])
		list = append(list, w)
	}
	var r wsResp
	if c := f.post("/api/workspaces", map[string]any{"workspaces": list}, &r); c != 200 || len(r.Workspaces) != wsMax {
		t.Errorf("large: %d %s", c, r.Error)
	}
}

// ---------------------------------------------------------------- §17.5 smart folders

type smartResp struct {
	OK     bool                `json:"ok"`
	Smart  []SmartFolder       `json:"smart"`
	Finder []FinderSavedSearch `json:"finder"`
	Error  string              `json:"error"`
}

func TestSmartValidation(t *testing.T) {
	f := newFixture(t)
	neg := int64(-1)
	cases := []struct {
		name string
		sf   map[string]any
	}{
		{"no name", map[string]any{"name": "", "query": "x"}},
		{"relative scope", map[string]any{"name": "a", "scope": "rel", "query": "x"}},
		{"no criteria", map[string]any{"name": "a", "scope": "/"}},
		{"contents without query", map[string]any{"name": "a", "scope": "/", "contents": true, "kinds": []string{"image"}}},
		{"unknown kind", map[string]any{"name": "a", "scope": "/", "kinds": []string{"spaceship"}}},
		{"negative size", map[string]any{"name": "a", "scope": "/", "sizeMin": neg}},
		{"bad days", map[string]any{"name": "a", "scope": "/", "modifiedWithinDays": 99999}},
		{"archive scope", map[string]any{"name": "a", "scope": "/x.zip!/in", "query": "x"}},
	}
	for _, tc := range cases {
		var r smartResp
		if c := f.post("/api/smart", map[string]any{"smart": []any{tc.sf}}, &r); c != 400 || r.Error == "" {
			t.Errorf("%s: %d %+v", tc.name, c, r)
		}
	}
}

func TestSmartSaveListAndWalkRun(t *testing.T) {
	f := newFixture(t)
	f.write("Pics/holiday.jpg", "x")
	f.write("Pics/deep/beach.PNG", strings.Repeat("y", 2000))
	f.write("Pics/notes.txt", "holiday notes")
	f.write("Pics/.hidden.jpg", "x")
	f.write("Pics/App.app/inner.jpg", "x")
	old := f.write("Pics/old.jpg", "x")
	past := time.Now().AddDate(0, 0, -40)
	os.Chtimes(old, past, past)
	ss := filepath.Join(f.root, "Library", "Saved Searches")
	os.MkdirAll(ss, 0o755)
	os.WriteFile(filepath.Join(ss, "Recent PDFs.savedSearch"), []byte(savedSearchXML), 0o644)
	os.WriteFile(filepath.Join(ss, "other.txt"), nil, 0o644)

	size := int64(1000)
	days := int64(7)
	body := map[string]any{"smart": []any{
		map[string]any{"name": "Images", "scope": filepath.Join(f.root, "Pics"), "kinds": []string{"image", "IMAGE"}},
		map[string]any{"name": "Holiday", "scope": filepath.Join(f.root, "Pics"), "query": "HOLIDAY"},
		map[string]any{"name": "Big recent", "scope": filepath.Join(f.root, "Pics"), "sizeMin": size, "modifiedWithinDays": days},
		map[string]any{"name": "Contents", "scope": "~", "query": "notes", "contents": true},
		map[string]any{"name": "Gone", "scope": filepath.Join(f.root, "missing"), "query": "x"},
	}}
	var r smartResp
	if c := f.post("/api/smart", body, &r); c != 200 || len(r.Smart) != 5 {
		t.Fatalf("save: %d %+v", c, r)
	}
	if r.Smart[0].ID == "" || !reflect.DeepEqual(r.Smart[0].Kinds, []string{"image"}) || r.Smart[0].Tags == nil || r.Smart[0].SizeMin != nil {
		t.Errorf("normalized: %+v", r.Smart[0])
	}
	var g smartResp
	f.get("/api/smart", nil, &g)
	if !reflect.DeepEqual(g.Smart, r.Smart) || len(g.Finder) != 1 || g.Finder[0].Name != "Recent PDFs" {
		t.Errorf("list: %+v", g)
	}
	// the null fields really are JSON nulls
	rec := httptest.NewRecorder()
	f.api.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/smart", nil))
	if !strings.Contains(rec.Body.String(), `"sizeMin":null`) {
		t.Errorf("null fields: %s", rec.Body.String())
	}

	t.Setenv("STROM_MDFIND", "")
	run := func(q url.Values) (int, searchResp) {
		var s searchResp
		c := f.get("/api/smart/run", q, &s)
		return c, s
	}
	pics := filepath.Join(f.root, "Pics")
	cases := []struct {
		id   string
		want string
	}{
		{r.Smart[0].ID, "deep/beach.PNG,holiday.jpg,old.jpg"},
		{r.Smart[1].ID, "holiday.jpg"},
		{r.Smart[2].ID, "deep/beach.PNG"},
	}
	for _, tc := range cases {
		c, s := run(url.Values{"id": {tc.id}})
		if c != 200 || s.Engine != "walk" || relNames(pics, s.Entries) != tc.want || s.Path != pics {
			t.Errorf("run %s: %d %+v (%s)", tc.id, c, s, relNames(pics, s.Entries))
		}
	}
	if c, s := run(url.Values{"id": {r.Smart[0].ID}, "hidden": {"1"}}); c != 200 || !strings.Contains(relNames(pics, s.Entries), ".hidden.jpg") {
		t.Errorf("hidden: %d %+v", c, s)
	}
	if c, s := run(url.Values{"id": {r.Smart[0].ID}, "limit": {"1"}}); c != 200 || len(s.Entries) != 1 || !s.Truncated {
		t.Errorf("limit: %d %+v", c, s)
	}
	if c, _ := run(url.Values{"id": {r.Smart[3].ID}}); c != 501 {
		t.Errorf("contents without Spotlight: %d", c)
	}
	if c, _ := run(url.Values{"id": {r.Smart[4].ID}}); c != 404 {
		t.Errorf("missing scope: %d", c)
	}
	if c, _ := run(url.Values{"id": {"nope"}}); c != 404 {
		t.Errorf("unknown id: %d", c)
	}
	if c, _ := run(url.Values{}); c != 400 {
		t.Errorf("no id: %d", c)
	}
	if c, _ := run(url.Values{"file": {g.Finder[0].Path}}); c != 501 {
		t.Errorf("savedSearch without Spotlight: %d", c)
	}
	if c, _ := run(url.Values{"file": {filepath.Join(ss, "other.txt")}}); c != 400 {
		t.Errorf("not a savedSearch: %d", c)
	}
}

const savedSearchXML = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CompatibleVersion</key><integer>1</integer>
	<key>RawQuery</key><string>(kMDItemContentTypeTree = "com.adobe.pdf")</string>
	<key>RawQueryDict</key>
	<dict>
		<key>RawQuery</key><string>(kMDItemContentTypeTree = "com.adobe.pdf")</string>
		<key>SearchScopes</key><array><string>kMDQueryScopeComputer</string></array>
	</dict>
	<key>SearchCriteria</key>
	<dict>
		<key>FXScopeArrayOfPaths</key>
		<array><string>kMDQueryScopeHome</string><string>/Volumes/Data</string><string>kMDQueryScopeNetwork</string></array>
	</dict>
</dict>
</plist>`

func TestParseSavedSearch(t *testing.T) {
	ss, err := parseSavedSearch([]byte(savedSearchXML), "/Users/me")
	if err != nil || ss.rawQuery != `(kMDItemContentTypeTree = "com.adobe.pdf")` || !reflect.DeepEqual(ss.scopes, []string{"/Users/me", "/Volumes/Data"}) {
		t.Errorf("%+v %v", ss, err)
	}
	noScope := strings.Replace(savedSearchXML, "<key>SearchCriteria</key>", "<key>X</key>", 1)
	if ss, _ := parseSavedSearch([]byte(noScope), "/h"); !reflect.DeepEqual(ss.scopes, []string{"/"}) {
		t.Errorf("RawQueryDict scopes: %+v", ss)
	}
	if _, err := parseSavedSearch([]byte(`<plist><dict></dict></plist>`), "/h"); err == nil {
		t.Error("empty query accepted")
	}
}

func TestSmartSpotlight(t *testing.T) {
	f := newFixture(t)
	a := f.write("Docs/a report.pdf", "x")
	b := f.write("Docs/.hid/b.pdf", "x")
	argsFile := fakeMdfind(t, []string{a, b, "/elsewhere/c.pdf"}, "")
	days, size := int64(3), int64(10)
	body := map[string]any{"smart": []any{map[string]any{"name": "R", "scope": filepath.Join(f.root, "Docs"),
		"query": `re"p*`, "kinds": []string{"pdf", "document"}, "tags": []string{"Red"}, "modifiedWithinDays": days, "sizeMin": size}}}
	var r smartResp
	if c := f.post("/api/smart", body, &r); c != 200 {
		t.Fatalf("%d %+v", c, r)
	}
	var s searchResp
	if c := f.get("/api/smart/run", url.Values{"id": {r.Smart[0].ID}}, &s); c != 200 || s.Engine != "spotlight" || len(s.Entries) != 1 || s.Entries[0].Path != a {
		t.Fatalf("run: %d %+v", c, s)
	}
	args := readArgs(t, argsFile)
	if len(args) != 3 || args[0] != "-onlyin" || args[1] != filepath.Join(f.root, "Docs") {
		t.Fatalf("args %q", args)
	}
	q := args[2]
	for _, want := range []string{`kMDItemFSName == "*re\"p\**"cd`, `kMDItemContentTypeTree == "com.adobe.pdf"`,
		`kMDItemFSName == "*.docx"c`, `kMDItemUserTags == "Red"cd`, `kMDItemFSContentChangeDate >= $time.today(-3)`, `kMDItemFSSize >= 10`} {
		if !strings.Contains(q, want) {
			t.Errorf("query %q lacks %q", q, want)
		}
	}
	// saved search file
	second := f.mkdir("Second")
	ssPath := f.write("Library/Saved Searches/S.savedSearch", strings.Replace(savedSearchXML, "/Volumes/Data", second, 1))
	if c := f.get("/api/smart/run", url.Values{"file": {ssPath}, "hidden": {"1"}}, &s); c != 200 || s.Engine != "spotlight" || len(s.Entries) != 2 {
		t.Fatalf("file run: %d %+v", c, s)
	}
	args = readArgs(t, argsFile)
	if !reflect.DeepEqual(args, []string{"-onlyin", f.root, "-onlyin", second, `(kMDItemContentTypeTree = "com.adobe.pdf")`}) {
		t.Errorf("file args %q", args)
	}
	// Spotlight finds nothing → walk (names only)
	fakeMdfind(t, nil, "")
	if c := f.get("/api/smart/run", url.Values{"id": {r.Smart[0].ID}}, &s); c != 200 || s.Engine != "walk" {
		t.Errorf("fallback: %d %+v", c, s)
	}
	// mdfind failing for a contents search → 502
	fakeMdfind(t, nil, "echo bad >&2; exit 3")
	body = map[string]any{"smart": []any{map[string]any{"id": "c", "name": "C", "scope": f.root, "query": "x", "contents": true}}}
	f.post("/api/smart", body, &r)
	if c := f.get("/api/smart/run", url.Values{"id": {"c"}}, &s); c != 502 {
		t.Errorf("contents failure: %d", c)
	}
}

// ---------------------------------------------------------------- §17.6 sync

type syncPlanResp struct {
	Items     []SyncItem  `json:"items"`
	Summary   SyncSummary `json:"summary"`
	Truncated bool        `json:"truncated"`
	Error     string      `json:"error"`
}

func syncTree(t *testing.T, f *fixture) (left, right string) {
	t.Helper()
	left, right = f.mkdir("L"), f.mkdir("R")
	old := time.Now().Add(-time.Hour)
	set := func(p string, tm time.Time) { os.Chtimes(p, tm, tm) }
	f.write("L/only-left.txt", "OL")
	f.write("L/dir/new.txt", "N")
	f.write("R/only-right.txt", "OR")
	set(f.write("L/newer-left.txt", "left wins"), time.Now())
	set(f.write("R/newer-left.txt", "old"), old)
	set(f.write("L/newer-right.txt", "old"), old)
	set(f.write("R/newer-right.txt", "right wins"), time.Now())
	same := time.Now().Add(-2 * time.Hour)
	set(f.write("L/differ.txt", "aaaa"), same)
	set(f.write("R/differ.txt", "bb"), same)
	set(f.write("L/same.txt", "s"), same)
	set(f.write("R/same.txt", "s"), same)
	f.mkdir("L/dir")
	return left, right
}

func TestSyncPlanModes(t *testing.T) {
	f := newFixture(t)
	left, right := syncTree(t, f)
	ops := func(items []SyncItem) map[string]string {
		m := map[string]string{}
		for _, it := range items {
			m[it.Rel] = it.Op
		}
		return m
	}
	cases := []struct {
		mode        string
		deleteExtra bool
		want        map[string]string
		sum         SyncSummary
	}{
		{"mirror", false, map[string]string{"only-left.txt": "copy-right", "dir": "copy-right", "only-right.txt": "skip",
			"newer-left.txt": "copy-right", "newer-right.txt": "copy-right", "differ.txt": "copy-right"}, SyncSummary{Copy: 5}},
		{"mirror", true, map[string]string{"only-left.txt": "copy-right", "dir": "copy-right", "only-right.txt": "delete-right",
			"newer-left.txt": "copy-right", "newer-right.txt": "copy-right", "differ.txt": "copy-right"}, SyncSummary{Copy: 5, Delete: 1}},
		{"update", true, map[string]string{"only-left.txt": "copy-right", "dir": "copy-right", "only-right.txt": "skip",
			"newer-left.txt": "copy-right", "newer-right.txt": "skip", "differ.txt": "skip"}, SyncSummary{Copy: 3}},
		{"two-way", true, map[string]string{"only-left.txt": "copy-right", "dir": "copy-right", "only-right.txt": "copy-left",
			"newer-left.txt": "copy-right", "newer-right.txt": "copy-left", "differ.txt": "conflict"}, SyncSummary{Copy: 5, Conflicts: 1}},
	}
	for _, tc := range cases {
		var r syncPlanResp
		c := f.post("/api/sync/plan", map[string]any{"left": left, "right": right, "mode": tc.mode, "deleteExtra": tc.deleteExtra}, &r)
		if c != 200 {
			t.Fatalf("%s: %d %s", tc.mode, c, r.Error)
		}
		if got := ops(r.Items); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s/%v: %v", tc.mode, tc.deleteExtra, got)
		}
		r.Summary.Bytes = 0
		if r.Summary != tc.sum {
			t.Errorf("%s summary %+v", tc.mode, r.Summary)
		}
	}
	var r syncPlanResp
	f.post("/api/sync/plan", map[string]any{"left": left, "right": right}, &r)
	for _, it := range r.Items {
		if it.Rel == "dir" && (it.Size != 1 || it.Left == nil || it.Right != nil || it.Reason == "") {
			t.Errorf("dir item %+v", it)
		}
	}
	if r.Summary.Bytes != 2+1+9+3+4 {
		t.Errorf("bytes %d", r.Summary.Bytes)
	}
	bad := []map[string]any{
		{"left": left, "right": left},
		{"left": left, "right": filepath.Join(left, "dir")},
		{"left": left, "right": right, "mode": "sideways"},
		{"left": left, "right": filepath.Join(f.root, "missing")},
		{"left": "rel", "right": right},
	}
	for _, b := range bad {
		if c := f.post("/api/sync/plan", b, &r); c != 400 && c != 404 {
			t.Errorf("%v: %d", b, c)
		}
	}
}

func TestSyncRunMirrorAndUndo(t *testing.T) {
	f := newFixture(t)
	left, right := syncTree(t, f)
	var plan syncPlanResp
	f.post("/api/sync/plan", map[string]any{"left": left, "right": right, "mode": "mirror", "deleteExtra": true}, &plan)
	items := []map[string]string{}
	for _, it := range plan.Items {
		items = append(items, map[string]string{"rel": it.Rel, "op": it.Op})
	}
	var st jobStart
	if c := f.post("/api/sync/run", map[string]any{"left": left, "right": right, "items": items}, &st); c != 202 || st.ID == "" {
		t.Fatalf("run: %d %+v", c, st)
	}
	v := f.waitJob(st.ID, finished)
	if v.State != jobDone || v.Kind != "sync" || len(v.Results) != 6 {
		t.Fatalf("job %+v", v)
	}
	for _, r := range v.Results {
		if r.Error != "" {
			t.Errorf("result %+v", r)
		}
	}
	for rel, want := range map[string]string{"only-left.txt": "OL", "dir/new.txt": "N", "newer-left.txt": "left wins",
		"newer-right.txt": "old", "differ.txt": "aaaa", "same.txt": "s"} {
		if got := readFile(t, filepath.Join(right, rel)); got != want {
			t.Errorf("%s = %q", rel, got)
		}
	}
	if exists(filepath.Join(right, "only-right.txt")) {
		t.Error("extra item not deleted")
	}
	des, _ := os.ReadDir(f.trash)
	if len(des) != 4 { // only-right + 3 replaced files
		t.Errorf("trash has %d items", len(des))
	}
	// the next plan is empty (mtimes kept)
	f.post("/api/sync/plan", map[string]any{"left": left, "right": right, "mode": "mirror", "deleteExtra": true}, &plan)
	if len(plan.Items) != 0 {
		t.Errorf("second plan %+v", plan.Items)
	}
	var u undoListResp
	f.get("/api/undo", nil, &u)
	if len(u.Items) != 1 || u.Items[0].Label != "Sync" {
		t.Fatalf("undo %+v", u)
	}
	var ur undoToResp
	if c := f.post("/api/undo", map[string]any{"id": u.Items[0].ID}, &ur); c != 200 {
		t.Fatalf("undo: %d %+v", c, ur)
	}
	for rel, want := range map[string]string{"only-right.txt": "OR", "newer-left.txt": "old", "newer-right.txt": "right wins", "differ.txt": "bb"} {
		if got := readFile(t, filepath.Join(right, rel)); got != want {
			t.Errorf("after undo %s = %q", rel, got)
		}
	}
	if exists(filepath.Join(right, "only-left.txt")) || exists(filepath.Join(right, "dir")) {
		t.Error("copies not removed by undo")
	}
}

func TestSyncRunCopyLeftAndParents(t *testing.T) {
	f := newFixture(t)
	left, right := f.mkdir("L"), f.mkdir("R")
	f.write("R/a/b/c.txt", "deep")
	f.write("L/x.txt", "x")
	var st jobStart
	items := []map[string]string{{"rel": "a/b/c.txt", "op": "copy-left"}, {"rel": "x.txt", "op": "conflict"}, {"rel": "x.txt2", "op": "skip"}}
	if c := f.post("/api/sync/run", map[string]any{"left": left, "right": right, "items": items}, &st); c != 202 {
		t.Fatalf("%d", c)
	}
	v := f.waitJob(st.ID, finished)
	if v.State != jobDone || readFile(t, filepath.Join(left, "a/b/c.txt")) != "deep" {
		t.Fatalf("%+v", v)
	}
	var u undoListResp
	f.get("/api/undo", nil, &u)
	if len(u.Items) != 1 || !reflect.DeepEqual(u.Items[0].Paths, []string{filepath.Join(left, "a")}) {
		t.Errorf("undo paths %+v", u.Items)
	}
	f.post("/api/undo", map[string]any{}, nil)
	if exists(filepath.Join(left, "a")) {
		t.Error("created parent not undone")
	}
}

func TestSyncRunValidation(t *testing.T) {
	f := newFixture(t)
	left, right := f.mkdir("L"), f.mkdir("R")
	outside := f.mkdir("outside")
	os.Symlink(outside, filepath.Join(right, "link"))
	f.write("L/link/evil.txt", "x")
	zip := filepath.Join(f.root, "a.zip")
	rulesZip(t, zip, map[string]string{"in.txt": "x"})
	cases := []struct {
		name string
		body map[string]any
	}{
		{"no items", map[string]any{"left": left, "right": right, "items": []any{}}},
		{"dotdot", map[string]any{"left": left, "right": right, "items": []any{map[string]string{"rel": "../x", "op": "copy-right"}}}},
		{"absolute", map[string]any{"left": left, "right": right, "items": []any{map[string]string{"rel": "/etc/x", "op": "copy-right"}}}},
		{"unclean", map[string]any{"left": left, "right": right, "items": []any{map[string]string{"rel": "a//b", "op": "copy-right"}}}},
		{"bad op", map[string]any{"left": left, "right": right, "items": []any{map[string]string{"rel": "a", "op": "explode"}}}},
		{"symlink parent", map[string]any{"left": left, "right": right, "items": []any{map[string]string{"rel": "link/evil.txt", "op": "copy-right"}}}},
		{"duplicate", map[string]any{"left": left, "right": right, "items": []any{map[string]string{"rel": "a", "op": "skip"}, map[string]string{"rel": "a", "op": "skip"}}}},
		{"archive root", map[string]any{"left": left, "right": zip + "!/", "items": []any{map[string]string{"rel": "in.txt", "op": "delete-right"}}}},
		{"nested", map[string]any{"left": left, "right": f.root, "items": []any{map[string]string{"rel": "a", "op": "skip"}}}},
	}
	for _, tc := range cases {
		var r opResp
		if c := f.post("/api/sync/run", tc.body, &r); c != 400 && c != 404 {
			t.Errorf("%s: %d %+v", tc.name, c, r)
		}
	}
	if exists(filepath.Join(outside, "evil.txt")) {
		t.Error("wrote through a symlink")
	}
}

func TestSyncRunCancel(t *testing.T) {
	f := newFixture(t)
	withJobDelay(t, 30*time.Millisecond)
	left, right := f.mkdir("L"), f.mkdir("R")
	var items []map[string]string
	for i := 0; i < 30; i++ {
		n := "f" + strconv.Itoa(i)
		f.write("L/"+n, n)
		items = append(items, map[string]string{"rel": n, "op": "copy-right"})
	}
	var st jobStart
	f.post("/api/sync/run", map[string]any{"left": left, "right": right, "items": items}, &st)
	f.waitJob(st.ID, func(v JobView) bool { return v.State == jobRunning })
	f.jobAction(st.ID, "cancel", nil)
	v := f.waitJob(st.ID, finished)
	if v.State != jobCancelled {
		t.Errorf("state %s", v.State)
	}
	des, _ := os.ReadDir(right)
	if len(des) == 30 {
		t.Error("cancel had no effect")
	}
}

// ---------------------------------------------------------------- §17.7 usage

type usageResp struct {
	Path      string       `json:"path"`
	Size      int64        `json:"size"`
	Items     int64        `json:"items"`
	Dir       bool         `json:"dir"`
	Children  []*UsageNode `json:"children"`
	Truncated bool         `json:"truncated"`
	ElapsedMs *int64       `json:"elapsedMs"`
	Cached    bool         `json:"cached"`
	Error     string       `json:"error"`
}

func findNode(nodes []*UsageNode, name string) *UsageNode {
	for _, n := range nodes {
		if n.Name == name {
			return n
		}
	}
	return nil
}

func TestUsage(t *testing.T) {
	f := newFixture(t)
	root := f.mkdir("U")
	f.write("U/big.bin", strings.Repeat("x", 100_000))
	f.write("U/a/b/c/deep.bin", strings.Repeat("y", 50_000))
	f.write("U/a/small.txt", "s")
	f.write("U/.hidden", strings.Repeat("h", 9000))
	f.write("U/Thing.app/Contents/bin", strings.Repeat("z", 20_000))
	os.Symlink(filepath.Join(f.root, "elsewhere"), filepath.Join(root, "link"))
	f.write("elsewhere/huge.bin", strings.Repeat("e", 300_000))
	os.Link(filepath.Join(root, "big.bin"), filepath.Join(root, "hardlink.bin"))

	var r usageResp
	if c := f.get("/api/usage", url.Values{"path": {root}, "depth": {"2"}}, &r); c != 200 {
		t.Fatalf("%d %+v", c, r)
	}
	if !r.Dir || r.Path != root || r.Truncated || r.ElapsedMs == nil || r.Cached {
		t.Errorf("header %+v", r)
	}
	big, a, app, hid, link := findNode(r.Children, "big.bin"), findNode(r.Children, "a"), findNode(r.Children, "Thing.app"), findNode(r.Children, ".hidden"), findNode(r.Children, "link")
	if big == nil || a == nil || app == nil || hid == nil || link == nil {
		t.Fatalf("children %+v", r.Children)
	}
	hl := findNode(r.Children, "hardlink.bin")
	if hl == nil || min(big.Size, hl.Size) != 0 || max(big.Size, hl.Size) < 100_000 || r.Children[0].Size != max(big.Size, hl.Size) {
		t.Errorf("hard link counted once / order: %+v %+v first=%+v", big, hl, r.Children[0])
	}
	if app.Dir || !app.Package || app.Children != nil || app.Items != 1 || app.Size < 20_000 {
		t.Errorf("package %+v", app)
	}
	if link.Size >= 300_000 || link.Dir {
		t.Errorf("symlink followed: %+v", link)
	}
	if !a.Dir || len(a.Children) != 2 || a.Size < 50_000 || a.Items != 4 {
		t.Errorf("a: %+v", a)
	}
	b := findNode(a.Children, "b")
	if b == nil || b.Children != nil || b.Size < 50_000 {
		t.Errorf("depth limit: %+v", b)
	}
	var sum int64
	for _, c := range r.Children {
		sum += c.Size
	}
	if sum > r.Size {
		t.Errorf("sizes: children %d > total %d", sum, r.Size)
	}
	// cache, refresh, invalidation on change
	os.WriteFile(filepath.Join(root, "new.bin"), make([]byte, 40_000), 0o644)
	var r2 usageResp
	f.get("/api/usage", url.Values{"path": {root}, "depth": {"2"}}, &r2)
	if !r2.Cached || findNode(r2.Children, "new.bin") != nil {
		t.Errorf("not cached: %+v", r2.Cached)
	}
	f.get("/api/usage", url.Values{"path": {root}, "depth": {"2"}, "refresh": {"1"}}, &r2)
	if r2.Cached || findNode(r2.Children, "new.bin") == nil {
		t.Errorf("refresh ignored")
	}
	f.api.NotifyChanged(filepath.Join(root, "a"))
	f.get("/api/usage", url.Values{"path": {root}, "depth": {"2"}}, &r2)
	if r2.Cached {
		t.Error("NotifyChanged did not invalidate")
	}
	// file, errors
	if c := f.get("/api/usage", url.Values{"path": {filepath.Join(root, "big.bin")}}, &r2); c != 200 || r2.Dir || r2.Items != 1 || len(r2.Children) != 0 {
		t.Errorf("file: %d %+v", c, r2)
	}
	for _, q := range []url.Values{{"path": {root}, "depth": {"0"}}, {"path": {root}, "depth": {"x"}}, {"path": {"rel"}}} {
		if c := f.get("/api/usage", q, &r2); c != 400 {
			t.Errorf("%v: %d", q, c)
		}
	}
	if c := f.get("/api/usage", url.Values{"path": {filepath.Join(root, "missing")}}, &r2); c != 404 {
		t.Errorf("missing: %d", c)
	}
}

func TestUsageBudgetAndChildCap(t *testing.T) {
	f := newFixture(t)
	root := f.mkdir("many")
	for i := 0; i < usageMaxChildren+5; i++ {
		os.WriteFile(filepath.Join(root, "f"+strconv.Itoa(i)), nil, 0o644)
	}
	var r usageResp
	f.get("/api/usage", url.Values{"path": {root}}, &r)
	if len(r.Children) != usageMaxChildren+1 || !r.Children[usageMaxChildren].Other || r.Children[usageMaxChildren].Items != 5 || r.Items != int64(usageMaxChildren+5) {
		t.Errorf("cap: %d %+v", len(r.Children), r.Children[len(r.Children)-1])
	}
	old := usageMaxEntries
	usageMaxEntries = 10
	t.Cleanup(func() { usageMaxEntries = old })
	f.get("/api/usage", url.Values{"path": {root}, "refresh": {"1"}}, &r)
	if !r.Truncated || r.Items > 10 {
		t.Errorf("budget: %+v items=%d", r.Truncated, r.Items)
	}
}

// ---------------------------------------------------------------- §17.8 metadata

// tiffBuilder writes a minimal TIFF/EXIF structure.
type tiffBO interface {
	binary.ByteOrder
	binary.AppendByteOrder
}

type tiffBuilder struct {
	bo   tiffBO
	data []byte
}

type tiffTag struct {
	tag, typ uint16
	val      any // uint32 (inline LONG/SHORT) or string (ASCII)
}

// buildTIFF returns a TIFF with IFD0 (ifd0 tags + Exif pointer) and an Exif
// IFD (exif tags).
func buildTIFF(bo tiffBO, ifd0, exif []tiffTag) []byte {
	b := &tiffBuilder{bo: bo}
	if bo.String() == binary.LittleEndian.String() {
		b.data = append(b.data, 'I', 'I')
	} else {
		b.data = append(b.data, 'M', 'M')
	}
	b.data = bo.AppendUint16(b.data, 42)
	b.data = bo.AppendUint32(b.data, 8)
	// layout: IFD0 at 8, Exif IFD after it, string data after both
	ifd0Len := 2 + 12*(len(ifd0)+1) + 4
	exifOff := 8 + ifd0Len
	exifLen := 2 + 12*len(exif) + 4
	strOff := exifOff + exifLen
	var strs []byte
	entry := func(t tiffTag) []byte {
		e := bo.AppendUint16(nil, t.tag)
		e = bo.AppendUint16(e, t.typ)
		switch v := t.val.(type) {
		case string:
			s := append([]byte(v), 0)
			e = bo.AppendUint32(e, uint32(len(s)))
			if len(s) <= 4 {
				var pad [4]byte
				copy(pad[:], s)
				e = append(e, pad[:]...)
			} else {
				e = bo.AppendUint32(e, uint32(strOff+len(strs)))
				strs = append(strs, s...)
			}
		case uint32:
			e = bo.AppendUint32(e, 1)
			if t.typ == 3 {
				e = bo.AppendUint16(e, uint16(v))
				e = append(e, 0, 0)
			} else {
				e = bo.AppendUint32(e, v)
			}
		}
		return e
	}
	all0 := append(append([]tiffTag(nil), ifd0...), tiffTag{0x8769, 4, uint32(exifOff)})
	b.data = bo.AppendUint16(b.data, uint16(len(all0)))
	for _, t := range all0 {
		b.data = append(b.data, entry(t)...)
	}
	b.data = bo.AppendUint32(b.data, 0)
	b.data = bo.AppendUint16(b.data, uint16(len(exif)))
	for _, t := range exif {
		b.data = append(b.data, entry(t)...)
	}
	b.data = bo.AppendUint32(b.data, 0)
	return append(b.data, strs...)
}

// exifJPEG encodes a w×h JPEG and inserts an EXIF APP1 segment.
func exifJPEG(t *testing.T, w, h int, tiff []byte) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	app1 := append([]byte("Exif\x00\x00"), tiff...)
	seg := []byte{0xFF, 0xE1, byte((len(app1) + 2) >> 8), byte(len(app1) + 2)}
	out := append([]byte{}, raw[:2]...)
	out = append(out, 0xFF, 0xE0, 0, 4, 'J', 'F') // a dummy APP0 first
	out = append(out, seg...)
	out = append(out, app1...)
	return append(out, raw[2:]...)
}

func TestExifReader(t *testing.T) {
	tiffLE := buildTIFF(binary.LittleEndian,
		[]tiffTag{{0x0110, 2, "Canon EOS R6"}, {0x013B, 2, "Ann"}, {0x0132, 2, "2020:01:01 00:00:00"}},
		[]tiffTag{{0x9003, 2, "2024:07:01 12:34:56"}})
	ex, err := readJPEGExif(bytes.NewReader(exifJPEG(t, 3, 2, tiffLE)))
	want := time.Date(2024, 7, 1, 12, 34, 56, 0, time.Local)
	if err != nil || ex.model != "Canon EOS R6" || ex.artist != "Ann" || !ex.taken.Equal(want) {
		t.Errorf("jpeg: %+v %v", ex, err)
	}
	tiffBE := buildTIFF(binary.BigEndian,
		[]tiffTag{{0x0100, 3, uint32(640)}, {0x0101, 4, uint32(480)}, {0x0110, 2, "X1"}, {0x0132, 2, "2019:02:03 04:05:06"}}, nil)
	ex, err = parseTIFFExif(bytes.NewReader(tiffBE), int64(len(tiffBE)))
	if err != nil || ex.width != 640 || ex.height != 480 || ex.model != "X1" || ex.taken.Year() != 2019 {
		t.Errorf("tiff: %+v %v", ex, err)
	}
	// corrupt / truncated input never panics
	for _, bad := range [][]byte{nil, {0xFF, 0xD8}, {0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x01}, tiffLE[:12], []byte("MM\x00\x2a\xff\xff\xff\xff")} {
		readJPEGExif(bytes.NewReader(bad))
		parseTIFFExif(bytes.NewReader(bad), int64(len(bad)))
	}
	for i := range tiffLE {
		parseTIFFExif(bytes.NewReader(tiffLE[:i]), int64(i))
	}
	if _, err := readJPEGExif(bytes.NewReader([]byte("not a jpeg"))); err == nil {
		t.Error("non-JPEG accepted")
	}
}

type metaResp struct {
	Items []MetaItem `json:"items"`
	Error string     `json:"error"`
}

func metaFixtures(t *testing.T, f *fixture) (jpg, tif, pngp, txt string) {
	tiffLE := buildTIFF(binary.LittleEndian, []tiffTag{{0x0110, 2, "Pixel/7"}}, []tiffTag{{0x9003, 2, "2024:07:01 12:34:56"}})
	jpg = filepath.Join(f.root, "photo.jpg")
	os.WriteFile(jpg, exifJPEG(t, 3, 2, tiffLE), 0o644)
	tif = filepath.Join(f.root, "scan.tiff")
	os.WriteFile(tif, buildTIFF(binary.BigEndian, []tiffTag{{0x0100, 3, uint32(64)}, {0x0101, 3, uint32(48)}}, nil), 0o644)
	var buf bytes.Buffer
	img := image.NewNRGBA(image.Rect(0, 0, 5, 4))
	img.Set(0, 0, color.White)
	png.Encode(&buf, img)
	pngp = filepath.Join(f.root, "pic.png")
	os.WriteFile(pngp, buf.Bytes(), 0o644)
	txt = f.write("notes.txt", "x")
	return
}

func TestMetaEndpointFallback(t *testing.T) {
	f := newFixture(t)
	t.Setenv("STROM_MDLS", "")
	jpg, tif, pngp, txt := metaFixtures(t, f)
	var r metaResp
	paths := []string{jpg, tif, pngp, txt, filepath.Join(f.root, "missing.jpg"), jpg}
	if c := f.post("/api/meta", map[string]any{"paths": paths}, &r); c != 200 || len(r.Items) != len(paths) {
		t.Fatalf("%d %+v", c, r)
	}
	want := []MetaItem{
		{Path: jpg, Taken: "2024-07-01T12:34:56", Width: 3, Height: 2, Camera: "Pixel/7"},
		{Path: tif, Width: 64, Height: 48},
		{Path: pngp, Width: 5, Height: 4},
		{Path: txt},
		{Path: paths[4]},
		{Path: jpg, Taken: "2024-07-01T12:34:56", Width: 3, Height: 2, Camera: "Pixel/7"},
	}
	if !reflect.DeepEqual(r.Items, want) {
		t.Errorf("items\n%+v\nwant\n%+v", r.Items, want)
	}
	tooMany := make([]string, metaMaxPaths+1)
	for i := range tooMany {
		tooMany[i] = txt
	}
	if c := f.post("/api/meta", map[string]any{"paths": tooMany}, &r); c != 400 {
		t.Errorf("limit: %d", c)
	}
	if c := f.post("/api/meta", map[string]any{"paths": []string{"rel"}}, &r); c != 400 {
		t.Errorf("relative: %d", c)
	}
}

const mdlsPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>kMDItemAlbum</key><string>Blue</string>
	<key>kMDItemAuthors</key><array><string>Joni</string><string>Band</string></array>
	<key>kMDItemDurationSeconds</key><real>3725.4</real>
	<key>kMDItemTitle</key><string>River</string>
	<key>kMDItemNumberOfPages</key><integer>12</integer>
	<key>kMDItemContentCreationDate</key><date>2023-05-06T07:08:09Z</date>
</dict>
</plist>
`

func TestMetaMdls(t *testing.T) {
	f := newFixture(t)
	jpg, _, _, txt := metaFixtures(t, f)
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	args := filepath.Join(dir, "args")
	os.WriteFile(out, []byte(mdlsPlist+mdlsPlist), 0o644)
	bin := filepath.Join(dir, "mdls")
	os.WriteFile(bin, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" >> '"+args+"'\ncat '"+out+"'\n"), 0o755)
	t.Setenv("STROM_MDLS", bin)
	var r metaResp
	if c := f.post("/api/meta", map[string]any{"paths": []string{txt, jpg}}, &r); c != 200 {
		t.Fatalf("%d", c)
	}
	d := 3725.4
	taken := time.Date(2023, 5, 6, 7, 8, 9, 0, time.UTC).Local().Format(metaTimeFmt)
	want := MetaItem{Path: txt, Taken: taken, Duration: &d, Artist: "Joni, Band", Title: "River", Album: "Blue", Pages: 12}
	if !reflect.DeepEqual(r.Items[0], want) {
		t.Errorf("mdls item %+v", r.Items[0])
	}
	// Spotlight's date wins, the stdlib fills what it lacks
	if it := r.Items[1]; it.Taken != taken || it.Width != 3 || it.Camera != "Pixel/7" {
		t.Errorf("merged item %+v", it)
	}
	a, _ := os.ReadFile(args)
	if !strings.HasPrefix(string(a), "-plist\n-\n-name\nkMDItemContentCreationDate\n") || !strings.Contains(string(a), txt+"\n"+jpg+"\n") {
		t.Errorf("args %q", a)
	}
	// output that doesn't match the batch → one run per file
	os.WriteFile(out, []byte(mdlsPlist), 0o644)
	os.Remove(args)
	f.post("/api/meta", map[string]any{"paths": []string{txt, jpg}}, &r)
	if r.Items[0].Album != "Blue" || r.Items[1].Album != "Blue" {
		t.Errorf("per-file fallback %+v", r.Items)
	}
	if a, _ := os.ReadFile(args); strings.Count(string(a), "-plist") != 3 {
		t.Errorf("runs: %q", a)
	}
}

func TestFormatAndParseDuration(t *testing.T) {
	for in, want := range map[float64]string{0: "", 5: "00-05", 65.4: "01-05", 3599.6: "1-00-00", 3725: "1-02-05"} {
		if got := formatDuration(in); got != want {
			t.Errorf("formatDuration(%v) = %q", in, got)
		}
	}
	for in, want := range map[string]float64{"90": 90, "1:30": 90, "1:02:03": 3723, " 2.5 ": 2.5} {
		if got, err := parseDurationValue(in); err != nil || got != want {
			t.Errorf("parse %q = %v %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "x", "1:60", "-1", "1:2:3:4"} {
		if _, err := parseDurationValue(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestRenameMaskMetaTokens(t *testing.T) {
	f := newFixture(t)
	t.Setenv("STROM_MDLS", "")
	jpg, _, pngp, txt := metaFixtures(t, f)
	mt := time.Date(2021, 3, 4, 5, 6, 7, 0, time.Local)
	os.Chtimes(txt, mt, mt)
	cases := []struct {
		path, mask, want string
	}{
		{jpg, "[W]x[H]", "3x2.jpg"},
		{jpg, "[T]_[Th][Tm][Ts]", "2024-07-01_123456.jpg"},
		{jpg, "[TY]/[TM]", ""}, // "/" is a conflict, checked below
		{jpg, "[Cam]-[N]", "Pixel-7-photo.jpg"},
		{pngp, "[W]x[H]-[Cam][Dur][Artist][Title][Album]", "5x4-.png"},
		{txt, "[T] [TD]", "2021-03-04 04.txt"},
	}
	for _, tc := range cases {
		var r struct {
			Items []MaskRow `json:"items"`
		}
		if c := f.post("/api/rename/mask", map[string]any{"paths": []string{tc.path}, "mask": tc.mask}, &r); c != 200 || len(r.Items) != 1 {
			t.Fatalf("%s: %d", tc.mask, c)
		}
		if tc.want == "" {
			if r.Items[0].Conflict == "" {
				t.Errorf("%s: expected a conflict, got %+v", tc.mask, r.Items[0])
			}
			continue
		}
		if r.Items[0].NewName != tc.want {
			t.Errorf("%s → %q, want %q", tc.mask, r.Items[0].NewName, tc.want)
		}
	}
	// the engine without metadata: [T] uses the modification time, the rest is empty
	m := "[T]-[W]-[Dur]"
	got, err := maskRenameEntry(maskEntry{Path: "/x/a.txt", Name: "a.txt", Mtime: mt}, &MaskOptions{Mask: &m})
	if err != nil || got != "2021-03-04--.txt" {
		t.Errorf("no meta: %q %v", got, err)
	}
	d := metaData{duration: 61}
	m = "[Dur]"
	if got, _ := maskRenameEntry(maskEntry{Path: "/x/a.mp3", Name: "a.mp3", Meta: &d}, &MaskOptions{Mask: &m}); got != "01-01.mp3" {
		t.Errorf("dur: %q", got)
	}
}

func TestRuleMetaConditionsAndTokens(t *testing.T) {
	f := newFixture(t)
	t.Setenv("STROM_MDLS", "")
	jpg, _, _, txt := metaFixtures(t, f)
	item := func(p string, d *metaData) *ruleItem {
		fi, _ := os.Lstat(p)
		it := &ruleItem{path: p, name: filepath.Base(p), fi: fi}
		if d != nil {
			it.meta, it.metaOK = *d, true
		}
		return it
	}
	now := time.Now()
	vid := &metaData{duration: 125, width: 1920, height: 1080, taken: startOfDay(now).Add(time.Hour)}
	cases := []struct {
		c    RuleCondition
		it   *ruleItem
		want bool
	}{
		{RuleCondition{"taken", "is", "2024-07-01"}, item(jpg, nil), true},
		{RuleCondition{"taken", "gt", "2024-06-30"}, item(jpg, nil), true},
		{RuleCondition{"taken", "lt", "2024-07-01"}, item(jpg, nil), false},
		{RuleCondition{"taken", "isNot", "2024-07-01"}, item(txt, nil), true}, // no date taken
		{RuleCondition{"taken", "is", "2024-07-01"}, item(txt, nil), false},
		{RuleCondition{"taken", "is", "today"}, item(txt, vid), true},
		{RuleCondition{"width", "gt", 2}, item(jpg, nil), true},
		{RuleCondition{"height", "lt", "2"}, item(jpg, nil), false},
		{RuleCondition{"width", "gt", 0}, item(txt, nil), false}, // unknown
		{RuleCondition{"duration", "gt", "2:00"}, item(txt, vid), true},
		{RuleCondition{"duration", "lt", 120}, item(txt, vid), false},
	}
	for _, tc := range cases {
		rc, err := compileCondition(tc.c)
		if err != nil {
			t.Fatalf("%+v: %v", tc.c, err)
		}
		if got := rc.eval(tc.it, now); got != tc.want {
			t.Errorf("%+v on %s = %v", tc.c, tc.it.name, got)
		}
	}
	for _, bad := range []RuleCondition{{"duration", "gt", "1:99"}, {"width", "gt", "wide"}, {"taken", "is", "July"}} {
		if _, err := compileCondition(bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	// validation: ops and tokens
	r := Rule{Name: "x", Folder: f.root, Conditions: []RuleCondition{{"width", "is", 3}}, Actions: []RuleAction{{Type: "trash"}}}
	if err := f.api.validateRule(&r, 0, false); err == nil {
		t.Error("width is accepted")
	}
	r = Rule{Name: "x", Folder: f.root, Conditions: []RuleCondition{{"taken", "is", "today"}},
		Actions: []RuleAction{{Type: "move", To: "~/Pictures/{TY}/{TY}-{TM}"}}}
	if err := f.api.validateRule(&r, 0, false); err != nil {
		t.Errorf("taken tokens rejected: %v", err)
	}
	fi, _ := os.Lstat(jpg)
	if got := expandRuleTokens("/P/{TY}/{TY}-{TM}-{TD}/{T}", jpg, fi); got != "/P/2024/2024-07-01/2024-07-01" {
		t.Errorf("tokens: %q", got)
	}
	mt := time.Date(2022, 11, 12, 10, 0, 0, 0, time.Local)
	os.Chtimes(txt, mt, mt)
	fi, _ = os.Lstat(txt)
	if got := expandRuleTokens("{T}|{TM}", txt, fi); got != "2022-11-12|11" {
		t.Errorf("fallback: %q", got)
	}
}

func TestSmartAndWorkspaceJSONStable(t *testing.T) {
	// a stored list without ids (hand edit) gets the same ids on every read
	v := []any{map[string]any{"name": "A", "panes": []any{map[string]any{"tabs": []any{map[string]any{"path": "/"}}}}}}
	g1, err1 := validateWorkspacesSetting(v)
	g2, err2 := validateWorkspacesSetting(v)
	j1, _ := json.Marshal(g1)
	j2, _ := json.Marshal(g2)
	if err1 != nil || err2 != nil || string(j1) != string(j2) || !strings.Contains(string(j1), `"id":"w`) {
		t.Errorf("%s %s %v %v", j1, j2, err1, err2)
	}
}
