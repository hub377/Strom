package fsapi

import (
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"strom/internal/mind"
)

// Learned working folders (1.1.2, §19.18) through the HTTP API.

type rootsResp struct {
	Settings mind.Settings     `json:"settings"`
	Sources  map[string]string `json:"sources"`
}

func (f *mindFix) watchProposals(mcp bool) []mind.Proposal {
	f.t.Helper()
	var out struct {
		Proposals []mind.Proposal `json:"proposals"`
	}
	if mcp {
		f.mcp("GET", "/api/mind/proposals", nil, &out)
	} else {
		f.do("GET", "/api/mind/proposals", nil, &out)
	}
	var ps []mind.Proposal
	for _, p := range out.Proposals {
		if p.Kind == mind.PropWatchFolder {
			ps = append(ps, p)
		}
	}
	return ps
}

func TestLearnedFoldersAPI(t *testing.T) {
	f := newMindFix(t)
	atlas := filepath.Join(f.root, "Projects", "Atlas")
	beacon := filepath.Join(f.root, "Projects", "Beacon")
	f.write("Projects/Atlas/Launch plan.txt", "The Atlas launch codename is Bluebird.")
	f.write("Projects/Beacon/Notes.txt", "beacon")
	list := func(p string, visit bool) {
		q := url.Values{"path": {p}}
		if visit {
			q.Set("visit", "1")
		}
		if code := f.do("GET", "/api/list?"+q.Encode(), nil, nil); code != 200 {
			t.Fatalf("list %s: %d", p, code)
		}
	}
	advance := func() {
		var r map[string]any
		if code := f.do("POST", "/api/mind/test/learn", map[string]any{"advance": "24h"}, &r); code != 200 {
			t.Fatalf("test/learn: %d %v", code, r)
		}
	}
	for i := 0; i < 3; i++ {
		list(atlas, true)
		list(beacon, false) // refreshes / non-navigation listings don't count
		advance()
	}
	if code := f.do("POST", "/api/mind/proposals/run", map[string]any{}, nil); code != 200 {
		t.Fatalf("run: %d", code)
	}
	ps := f.watchProposals(false)
	if len(ps) != 1 || ps[0].Folder != atlas {
		t.Fatalf("watch-folder proposals: %+v", ps)
	}
	p := ps[0]
	if !strings.HasPrefix(p.Detail, "Visited on 3 days") || p.PrivacyLabel != "Local — local models only" || len(p.Paths) != 1 {
		t.Fatalf("proposal %+v", p)
	}

	// agents: invisible, can't read, accept or move the clock
	if got := f.watchProposals(true); len(got) != 0 {
		t.Fatalf("agents see watch-folder proposals: %+v", got)
	}
	if code := f.mcp("GET", "/api/mind/proposals/"+p.ID, nil, nil); code != 404 {
		t.Fatalf("agent GET proposal: %d", code)
	}
	if code := f.mcp("POST", "/api/mind/proposals/"+p.ID+"/accept", map[string]any{}, nil); code != 403 {
		t.Fatalf("agent accept: %d", code)
	}
	if code := f.mcp("POST", "/api/mind/test/learn", map[string]any{"advance": "24h"}, nil); code != 403 { // not an agent route
		t.Fatalf("agent test/learn: %d", code)
	}
	if code := f.mcp("POST", "/api/mind/proposals", map[string]any{"proposals": []map[string]any{{"kind": "watch-folder", "folder": atlas, "title": "x"}}}, nil); code == 200 {
		t.Fatal("agents can propose watch-folder")
	}

	// user accepts → learned root, indexed in the background
	var acc map[string]any
	if code := f.do("POST", "/api/mind/proposals/"+p.ID+"/accept", map[string]any{}, &acc); code != 200 {
		t.Fatalf("accept: %d %v", code, acc)
	}
	if !strings.Contains(acc["result"].(string), "now watches ~/Projects/Atlas") {
		t.Fatalf("result %v", acc["result"])
	}
	var rr rootsResp
	f.do("GET", "/api/mind/roots", nil, &rr)
	if !has(rr.Settings.Roots, atlas) || !has(rr.Settings.Learned, atlas) || rr.Sources[atlas] != "learned" || !rr.Settings.SuggestFolders {
		t.Fatalf("roots %+v sources %v", rr.Settings, rr.Sources)
	}
	if rr.Sources[filepath.Join(f.root, "Documents")] != "default" {
		t.Fatalf("sources %v", rr.Sources)
	}

	// never list and the switch through POST /api/mind/roots (~ expanded); agents don't see the list
	off := false
	f.do("POST", "/api/mind/roots", map[string]any{"never": []string{"~/Projects/Beacon"}, "suggestFolders": off}, &rr)
	if !has(rr.Settings.Never, beacon) || rr.Settings.SuggestFolders {
		t.Fatalf("after POST: %+v", rr.Settings)
	}
	var mr rootsResp
	f.mcp("GET", "/api/mind/roots", nil, &mr)
	if len(mr.Settings.Never) != 0 {
		t.Fatalf("agents see the never list: %v", mr.Settings.Never)
	}
	if code := f.mcp("POST", "/api/mind/roots", map[string]any{"suggestFolders": true}, nil); code != 403 {
		t.Fatalf("agent POST roots: %d", code)
	}
	on := true
	f.do("POST", "/api/mind/roots", map[string]any{"suggestFolders": on}, &rr)

	// Strom's own ops count as file actions (create, rename, copy)
	cove := filepath.Join(f.root, "Cove")
	f.write("Cove/a.txt", "a")
	var cr map[string]string
	f.do("POST", "/api/newfile", map[string]any{"path": cove, "name": "b.txt"}, &cr)
	f.do("POST", "/api/rename", map[string]any{"path": filepath.Join(cove, "a.txt"), "newName": "c.txt"}, nil)
	f.do("POST", "/api/copy", map[string]any{"sources": []string{filepath.Join(f.root, "Projects/Beacon/Notes.txt")}, "dest": cove}, nil)
	f.do("POST", "/api/mind/proposals/run", map[string]any{}, nil)
	ps = f.watchProposals(false)
	if len(ps) != 1 || ps[0].Folder != cove || !strings.HasPrefix(ps[0].Detail, "Created 2 items, renamed or moved 1 item") {
		t.Fatalf("op-driven proposal: %+v", ps)
	}
	// Never for this folder → roots.json
	if code := f.do("POST", "/api/mind/proposals/"+ps[0].ID+"/reject", map[string]any{"never": "folder"}, nil); code != 200 {
		t.Fatalf("reject: %d", code)
	}
	f.do("GET", "/api/mind/roots", nil, &rr)
	if !has(rr.Settings.Never, cove) {
		t.Fatalf("never %v", rr.Settings.Never)
	}
}
