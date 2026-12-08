package fsapi

import (
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"strom/internal/ai"
	"strom/internal/mind"
)

type meaningHit struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Why   string `json:"why"`
	Entry *Entry `json:"entry"`
}

type meaningResp struct {
	Q       string               `json:"q"`
	Query   mind.StructuredQuery `json:"query"`
	Results []meaningHit         `json:"results"`
	Virtual bool                 `json:"virtual"`
	Error   string               `json:"error"`
}

func hitOf(rs []meaningHit, name string) *meaningHit {
	for i := range rs {
		if rs[i].Name == name {
			return &rs[i]
		}
	}
	return nil
}

// newMeaningFix adds documents whose names say nothing about what is in them.
func newMeaningFix(t *testing.T) *mindFix {
	f := newMindFix(t)
	f.write("Documents/Notes/Meeting 3.txt", "quarterly forecast for the harbour project of Example Ltd")
	f.write("Documents/Notes/Shopping.txt", "bread milk apples")
	f.write("Documents/Private/Harbour secret.txt", "harbour forecast nobody may see")
	f.m.Scan()
	f.m.ProcessAll()
	f.drainPassages()
	// privacy levels as in the app (newMindFix uses the bare lexical engine,
	// which knows no levels); search and Similar never ask a model
	f.m.SetModels(&ai.MindModels{S: ai.ForDir(f.m.Dir())})
	return f
}

// E1: search by meaning finds files by their text, says why, keeps to a
// folder when asked, never shows Off files and is closed to agents.
func TestMeaningSearch(t *testing.T) {
	f := newMeaningFix(t)
	var r meaningResp
	if code := f.do("POST", "/api/mind/search", map[string]any{"q": "harbour forecast"}, &r); code != 200 || !r.Virtual {
		t.Fatalf("search %d %+v", code, r)
	}
	h := hitOf(r.Results, "Meeting 3.txt")
	if h == nil || h.Entry == nil || h.Entry.Path != filepath.Join(f.root, "Documents/Notes/Meeting 3.txt") {
		t.Fatalf("the file whose text matches is missing: %+v", r.Results)
	}
	if !strings.Contains(h.Why, "“harbour”") || !strings.Contains(h.Why, "“forecast”") {
		t.Errorf("why %q does not name the matched terms", h.Why)
	}
	if hitOf(r.Results, "Shopping.txt") != nil {
		t.Errorf("unrelated file found: %+v", r.Results)
	}
	// entities are understood and named
	f.do("POST", "/api/mind/search", map[string]any{"q": "PYCH-12 budget"}, &r)
	if len(r.Results) == 0 || r.Results[0].Name != "PYCH-12 Budget.txt" || !strings.Contains(r.Results[0].Why, "about PYCH-12") {
		t.Fatalf("entity search %+v", r)
	}
	if len(r.Query.Entities) != 1 || r.Query.Entities[0] != "PYCH-12" {
		t.Errorf("understood as %+v", r.Query)
	}
	// a folder keeps the search inside it
	f.do("POST", "/api/mind/search", map[string]any{"q": "PYCH-12", "folder": "~/Downloads"}, &r)
	if len(r.Results) != 1 || r.Results[0].Name != "PYCH-12 Contract.pdf" {
		t.Errorf("folder search %+v", r.Results)
	}
	// Off: never found, not even by name
	if code := f.do("POST", "/api/mind/privacy", map[string]any{"path": filepath.Join(f.root, "Documents/Private"), "level": "off"}, nil); code != 200 {
		t.Fatalf("privacy %d", code)
	}
	for _, q := range []string{"harbour forecast", "secret"} {
		f.do("POST", "/api/mind/search", map[string]any{"q": q}, &r)
		for _, x := range r.Results {
			if strings.Contains(x.Path, "/Private/") {
				t.Errorf("%q found an Off file: %+v", q, x)
			}
		}
	}
	if code := f.do("POST", "/api/mind/search", map[string]any{"q": "  "}, &r); code != 400 {
		t.Errorf("empty search %d", code)
	}
	if code := f.mcp("POST", "/api/mind/search", map[string]any{"q": "harbour"}, &r); code != 403 {
		t.Errorf("agent search %d", code)
	}
}

// E2: Find Similar lists files like one file, with why, without the file
// itself; unknown files answer 404; agents are refused.
func TestMeaningSimilar(t *testing.T) {
	f := newMeaningFix(t)
	kick := filepath.Join(f.root, "Documents/Work/PYCH-12 Kickoff.txt")
	var r meaningResp
	if code := f.do("GET", "/api/mind/similar?"+url.Values{"path": {kick}}.Encode(), nil, &r); code != 200 {
		t.Fatalf("similar %d %+v", code, r)
	}
	if hitOf(r.Results, "PYCH-12 Kickoff.txt") != nil {
		t.Error("the file itself is listed")
	}
	h := hitOf(r.Results, "PYCH-12 Budget.txt")
	if h == nil || h.Entry == nil || !strings.Contains(h.Why, "about PYCH-12") {
		t.Fatalf("similar %+v", r.Results)
	}
	if hitOf(r.Results, "Shopping.txt") != nil {
		t.Errorf("unrelated file is similar: %+v", r.Results)
	}
	if code := f.do("GET", "/api/mind/similar?"+url.Values{"path": {filepath.Join(f.root, "nope.txt")}}.Encode(), nil, nil); code != 404 {
		t.Errorf("unknown file %d", code)
	}
	if code := f.mcp("GET", "/api/mind/similar?"+url.Values{"path": {kick}}.Encode(), nil, nil); code != 403 {
		t.Errorf("agent similar %d", code)
	}
}

// PLAN §3: links made by hand go on the undo journal and ⌘Z takes back
// exactly what they changed.
func TestMeaningLinkUndo(t *testing.T) {
	f := newMeaningFix(t)
	kick := filepath.Join(f.root, "Documents/Work/PYCH-12 Kickoff.txt")
	offer := filepath.Join(f.root, "Documents/Work/Offer v1.txt")
	linked := func() int {
		var rel mind.Related
		f.do("GET", "/api/mind/related?"+url.Values{"path": {kick}}.Encode(), nil, &rel)
		return len(rel.Linked)
	}
	var undo struct {
		Items []struct {
			Label string `json:"label"`
		} `json:"items"`
	}
	var ur struct {
		Label string `json:"label"`
		Error string `json:"error"`
	}
	// file → file
	if code := f.do("POST", "/api/mind/link", map[string]any{"from": kick, "to": offer}, nil); code != 200 || linked() != 1 {
		t.Fatalf("link %d, linked %d", code, linked())
	}
	f.do("GET", "/api/undo", nil, &undo)
	if len(undo.Items) == 0 || undo.Items[0].Label != "Link “PYCH-12 Kickoff.txt” to “Offer v1.txt”" {
		t.Fatalf("undo journal %+v", undo)
	}
	if code := f.do("POST", "/api/undo", map[string]any{}, &ur); code != 200 || linked() != 0 {
		t.Fatalf("undo %d %+v, linked %d", code, ur, linked())
	}
	// file → new entity: undo removes the entity again
	if code := f.do("POST", "/api/mind/link", map[string]any{"from": kick, "to": "Example Ltd", "type": "customer"}, nil); code != 200 {
		t.Fatalf("link entity %d", code)
	}
	var ents struct {
		Entities []mind.EntityInfo `json:"entities"`
	}
	f.do("GET", "/api/mind/entities?q=example", nil, &ents)
	if len(ents.Entities) != 1 {
		t.Fatalf("entity not created: %+v", ents)
	}
	if code := f.do("POST", "/api/undo", map[string]any{}, &ur); code != 200 {
		t.Fatalf("undo entity link %d %+v", code, ur)
	}
	f.do("GET", "/api/mind/entities?q=example", nil, &ents)
	if len(ents.Entities) != 0 {
		t.Errorf("entity kept after undo: %+v", ents)
	}
	// unlink a machine-made entity link: undo restores it and lifts the block
	about := func() bool {
		var nv struct {
			Edges []mind.EdgeView `json:"edges"`
		}
		f.do("GET", "/api/mind/node?"+url.Values{"path": {kick}}.Encode(), nil, &nv)
		for _, e := range nv.Edges {
			if e.Kind == "about" && e.Other.Name == "PYCH-12" {
				return true
			}
		}
		return false
	}
	if !about() {
		t.Fatal("fixture: Kickoff is not about PYCH-12")
	}
	var ul struct {
		Removed int `json:"removed"`
	}
	if code := f.do("POST", "/api/mind/unlink", map[string]any{"from": kick, "to": "PYCH-12"}, &ul); code != 200 || ul.Removed != 1 || about() {
		t.Fatalf("unlink %d %+v", code, ul)
	}
	f.do("GET", "/api/undo", nil, &undo)
	if len(undo.Items) == 0 || undo.Items[0].Label != "Unlink “PYCH-12 Kickoff.txt” from “PYCH-12”" {
		t.Fatalf("undo journal %+v", undo)
	}
	if code := f.do("POST", "/api/undo", map[string]any{}, &ur); code != 200 || !about() {
		t.Fatalf("undo unlink %d %+v", code, ur)
	}
	// the block is gone: the rules may link it again later (a new scan keeps it)
	f.m.Scan()
	f.m.ProcessAll()
	if !about() {
		t.Error("the link is gone again after a scan (block kept)")
	}
	// nothing removed: nothing to undo
	f.do("GET", "/api/undo", nil, &undo)
	n := len(undo.Items)
	f.do("POST", "/api/mind/unlink", map[string]any{"from": kick, "to": offer}, nil)
	f.do("GET", "/api/undo", nil, &undo)
	if len(undo.Items) != n {
		t.Errorf("an unlink that removed nothing was recorded: %+v", undo)
	}
}
