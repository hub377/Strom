package fsapi

import (
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

type smartRunResp struct {
	Entries []Entry `json:"entries"`
	Engine  string  `json:"engine"`
	Error   string  `json:"error"`
}

func entryNames(es []Entry) string {
	var out []string
	for _, e := range es {
		out = append(out, e.Name)
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

// A narrowed tree (a branch and typed words) is kept as a Smart Folder and
// shows what the tree showed, live.
func TestSmartFolderFromTree(t *testing.T) {
	f := bxNew(t)
	f.write("Documents/Payroll/Wage types.xlsx", "a")
	f.write("Documents/Payroll/Plan.docx", "b")
	f.write("Documents/Payroll/Plan old.pdf", "b")
	f.write("Documents/Legal/Rules.pdf", "c")
	f.write("Documents/Legal/Plan.pdf", "c")
	list := []map[string]any{
		{"name": "Payroll plans", "tree": map[string]any{"by": "folder", "branch": "Payroll", "words": "plan"}},
		{"name": "PDFs", "tree": map[string]any{"by": "kind", "branch": "pdf"}},
		{"name": "Plan everywhere", "tree": map[string]any{"by": "folder", "words": "PLAN"}},
	}
	var saved struct {
		Smart []SmartFolder `json:"smart"`
		Error string        `json:"error"`
	}
	if code := f.do("POST", "/api/smart", map[string]any{"smart": list}, &saved); code != 200 {
		t.Fatalf("save %d %s", code, saved.Error)
	}
	want := []string{"Plan old.pdf,Plan.docx", "Plan old.pdf,Plan.pdf,Rules.pdf", "Plan old.pdf,Plan.docx,Plan.pdf"}
	for i, sf := range saved.Smart {
		if sf.Tree == nil || sf.Query != "" {
			t.Fatalf("saved %+v", sf)
		}
		var r smartRunResp
		if code := f.do("GET", "/api/smart/run?"+url.Values{"id": {sf.ID}}.Encode(), nil, &r); code != 200 || r.Engine != "tree" {
			t.Fatalf("run %s: %d %+v", sf.Name, code, r)
		}
		if got := entryNames(r.Entries); got != want[i] {
			t.Errorf("%s: %s, want %s", sf.Name, got, want[i])
		}
	}
	// the tree's own files only: a new file shows up the next time
	f.write("Documents/Payroll/Plan 2027.docx", "n")
	var r smartRunResp
	f.do("GET", "/api/smart/run?id="+saved.Smart[0].ID, nil, &r)
	if !strings.Contains(entryNames(r.Entries), "Plan 2027.docx") {
		t.Fatalf("not live: %s", entryNames(r.Entries))
	}
	for _, bad := range []map[string]any{
		{"name": "x", "tree": map[string]any{"by": "folder"}},
		{"name": "x", "tree": map[string]any{"by": "colour", "branch": "a"}},
		{"name": "x", "tree": map[string]any{"by": "kind", "branch": "Movies"}},
		{"name": "x", "meaning": map[string]any{}},
		{"name": "x", "meaning": map[string]any{"q": "a", "entity": "b"}},
		{"name": "x", "meaning": map[string]any{"q": "a"}, "tree": map[string]any{"by": "folder", "words": "a"}},
	} {
		if code := f.do("POST", "/api/smart", map[string]any{"smart": []any{bad}}, nil); code != 400 {
			t.Errorf("%v: %d", bad, code)
		}
	}
}

// A meaning search, an entity and a cluster of Strom Mind as Smart Folders.
func TestSmartFolderFromMeaning(t *testing.T) {
	f := newMindFix(t)
	list := []map[string]any{
		{"name": "PYCH", "meaning": map[string]any{"entity": "e:project:pych-12"}},
		{"name": "Payroll", "meaning": map[string]any{"q": "payroll"}},
		{"name": "Gone", "meaning": map[string]any{"entity": "e:project:none"}},
	}
	var saved struct {
		Smart []SmartFolder `json:"smart"`
		Error string        `json:"error"`
	}
	if code := f.do("POST", "/api/smart", map[string]any{"smart": list}, &saved); code != 200 {
		t.Fatalf("save %d %s", code, saved.Error)
	}
	var r smartRunResp
	if code := f.do("GET", "/api/smart/run?id="+saved.Smart[0].ID, nil, &r); code != 200 || len(r.Entries) != 5 || r.Engine != "meaning" {
		t.Fatalf("entity %d %+v", code, r)
	}
	r = smartRunResp{}
	if code := f.do("GET", "/api/smart/run?id="+saved.Smart[1].ID, nil, &r); code != 200 || len(r.Entries) < 4 {
		t.Fatalf("search %d %+v", code, r)
	}
	for _, e := range r.Entries {
		if !strings.HasPrefix(e.Path, filepath.Join(f.root, "Documents")) {
			t.Fatalf("odd result %s", e.Path)
		}
	}
	if code := f.do("GET", "/api/smart/run?id="+saved.Smart[2].ID, nil, nil); code != 404 {
		t.Fatalf("missing entity: %d", code)
	}
	// set to Off: the folder's files are never shown
	if code := f.do("POST", "/api/mind/privacy", map[string]string{"path": filepath.Join(f.root, "Documents", "Work"), "level": "off"}, nil); code != 200 {
		t.Fatalf("privacy %d", code)
	}
	r = smartRunResp{}
	f.do("GET", "/api/smart/run?id="+saved.Smart[0].ID, nil, &r)
	for _, e := range r.Entries {
		if strings.Contains(e.Path, "Work") {
			t.Fatalf("an Off file is shown: %s", e.Path)
		}
	}
}

// A search by meaning saved as a Smart Folder runs search by meaning again
// (with the text of documents), not Ask: it shows what the search showed.
func TestSmartFolderFromMeaningSearch(t *testing.T) {
	f := newMindFix(t)
	var filler strings.Builder
	for _, a := range "bcdfghjk" {
		for _, c := range "lmnpr" {
			w := "harb" + string(a) + "o" + string(c) + "ur "
			filler.WriteString(strings.Repeat(w, 8))
		}
	}
	notes := f.write("Documents/Notes/Trip 4.txt", filler.String()+" the lighthouse keeper "+filler.String())
	f.m.Scan()
	f.m.ProcessAll()
	f.drainPassages()

	var search struct {
		Results []struct {
			Path string `json:"path"`
		} `json:"results"`
	}
	if code := f.do("POST", "/api/mind/search", map[string]any{"q": "lighthouse", "limit": 100}, &search); code != 200 || len(search.Results) != 1 || search.Results[0].Path != notes {
		t.Fatalf("search %d %+v", code, search)
	}
	var saved struct {
		Smart []SmartFolder `json:"smart"`
		Error string        `json:"error"`
	}
	list := []map[string]any{{"name": "Lighthouse", "meaning": map[string]any{"q": "lighthouse", "by": "search"}}}
	if code := f.do("POST", "/api/smart", map[string]any{"smart": list}, &saved); code != 200 || saved.Smart[0].Meaning == nil || saved.Smart[0].Meaning.By != "search" {
		t.Fatalf("save %d %+v", code, saved)
	}
	var r smartRunResp
	if code := f.do("GET", "/api/smart/run?id="+saved.Smart[0].ID, nil, &r); code != 200 || len(r.Entries) != 1 || r.Entries[0].Path != notes {
		t.Fatalf("run %d %+v", code, r)
	}
	for _, bad := range []map[string]any{
		{"name": "x", "meaning": map[string]any{"q": "a", "by": "magic"}},
		{"name": "x", "meaning": map[string]any{"entity": "e:project:pych-12", "by": "search"}},
	} {
		if code := f.do("POST", "/api/smart", map[string]any{"smart": []any{bad}}, nil); code != 400 {
			t.Errorf("%v: %d", bad, code)
		}
	}
}
