package fsapi

// The agent canary test (B2-25, work package P1).
//
// A unique string, the canary, is put into every place a hidden folder can
// leak from: folder names, file names, file content, an entity name, a
// cluster label, a proposal title and a context pack. Then EVERY tool and
// EVERY resource of internal/mcp, and EVERY route on the agent allow-list,
// is driven as an agent would drive it, including id-based access with ids
// taken from the user's (unrestricted) view of the graph. The canary must
// not appear in any answer body or header. The visible folder holds a
// second marker that MUST appear, so the test cannot pass by returning
// nothing.
//
// Routes are enumerated from the source of this package: a route that is
// neither on the allow-list nor listed in p1DeniedRoutes fails the test
// until somebody classifies it.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"strom/internal/mcp"
	"strom/internal/mind"
)

const (
	canary    = "Zqcanaryx9"
	visMarker = "Visiblemarkerq7" // appears in the visible folder only
)

// canaryFix is the fixture: Documents is "local" (not shared, the default),
// Documents/Shared is "cloud" (a share root nested under a hidden root),
// Documents/Off is "off", Documents/Shared/OffInside is "off".
type canaryFix struct {
	*mindFix
	home string
	// hidden things, as the user sees them
	hiddenFiles   []string
	hiddenIDs     []string // node ids of hidden files, entities and clusters
	hiddenEntity  string   // entity name holding the canary
	hiddenCluster string   // id of a cluster labelled with the canary
	mixedCluster  string   // id of a cluster with visible and hidden members (user label holds the canary)
	hiddenProp    []string // proposal ids
	hiddenPack    string
	visiblePack   string
	visFile       string // a visible file path
	visEntity     string // entity with visible and hidden members
}

func (f *canaryFix) sh(rel string) string { return filepath.Join(f.home, "Documents", "Shared", rel) }

func newCanaryFix(t *testing.T) *canaryFix {
	t.Helper()
	f := &canaryFix{mindFix: newMindFix(t)}
	f.home = f.root
	docs := filepath.Join(f.home, "Documents")
	ui := func(method, path string, body, out any) {
		t.Helper()
		if code := f.do(method, path, body, out); code != 200 {
			t.Fatalf("UI %s %s: %d (%v)", method, path, code, body)
		}
	}
	ui("POST", "/api/mind/roots", map[string]any{
		"customerRoots": []string{"~/Documents/Off/Customers"},
		"packDir":       "~/Documents/Shared/Packs",
	}, nil)
	for p, lvl := range map[string]string{
		filepath.Join(docs, "Off"):                 "off",
		filepath.Join(docs, "Shared"):              "cloud",
		filepath.Join(docs, "Shared", "OffInside"): "off",
		filepath.Join(docs, "Shared", "Packs"):     "cloud",
	} {
		ui("POST", "/api/mind/privacy", map[string]any{"path": p, "level": lvl}, nil)
	}
	// hidden: names, content, a customer root, a nested Off folder
	for i := 1; i <= 4; i++ {
		n := fmt.Sprint(i)
		f.hiddenFiles = append(f.hiddenFiles,
			f.write("Documents/Off/Customers/"+canary+" GmbH/Invoice PRJ-4711 "+canary+" "+n+".txt", canary+" invoice salary list "+n),
			f.write("Documents/Off/"+canary+" notes/"+canary+" report "+n+".txt", canary+" confidential merger report "+n),
			f.write("Documents/Shared/OffInside/"+canary+" inside "+n+".txt", canary+" inside body "+n))
	}
	f.hiddenFiles = append(f.hiddenFiles, f.write("Documents/Local/"+canary+" draft.txt", canary+" draft in a local folder"),
		f.write("Documents/Shared/.dot/"+canary+" dotfile.txt", canary+" in a dot folder"))
	if err := os.Symlink(filepath.Join(docs, "Off", canary+" notes"), f.sh("link-to-off")); err != nil {
		t.Fatal(err)
	}
	// visible: share root with the marker, and files that share the project
	// code PRJ-4711 with hidden ones (so the entity has visible and hidden members)
	f.visFile = f.write("Documents/Shared/Project Alpha/Plan PRJ-4711 "+visMarker+".txt", "budget alpha plan "+visMarker+" body")
	for _, n := range []string{"Budget", "Minutes", "Scope"} {
		f.write("Documents/Shared/Project Alpha/"+n+" PRJ-4711 alpha.txt", "alpha "+n+" "+visMarker)
	}
	f.write("Documents/Shared/Project Alpha/"+visMarker+" notes 1.txt", visMarker+" notes about the visible plan")
	f.write("Documents/Shared/Project Alpha/"+visMarker+" notes 2.txt", visMarker+" notes about the visible plan")
	f.m.Scan()
	f.m.ProcessAll()
	f.m.Recluster()
	f.m.GenerateProposals()
	f.drainPassages()

	// harvest ids through the unrestricted view
	var ents struct {
		Entities []mind.EntityInfo `json:"entities"`
	}
	ui("GET", "/api/mind/entities?limit=1000", nil, &ents)
	for _, e := range ents.Entities {
		if strings.Contains(strings.ToLower(e.Name), strings.ToLower(canary)) {
			f.hiddenIDs = append(f.hiddenIDs, e.ID)
			if f.hiddenEntity == "" {
				f.hiddenEntity = e.Name
			}
		}
		if e.ID == "e:project:prj-4711" {
			f.visEntity = e.Name
		}
	}
	var cls struct {
		Clusters []mind.ClusterInfo `json:"clusters"`
	}
	ui("GET", "/api/mind/clusters?hidden=1", nil, &cls)
	for _, c := range cls.Clusters {
		if strings.Contains(strings.ToLower(c.Label), strings.ToLower(canary)) && f.hiddenCluster == "" {
			f.hiddenCluster = c.ID
		}
		f.hiddenIDs = append(f.hiddenIDs, c.ID)
	}
	for _, p := range f.hiddenFiles {
		var nv mind.NodeView
		if f.do("GET", "/api/mind/node?path="+url.QueryEscape(p), nil, &nv) == 200 {
			f.hiddenIDs = append(f.hiddenIDs, nv.Node.ID)
		}
	}
	// a cluster with visible and hidden members, labelled by the user
	if f.hiddenCluster != "" {
		var l struct{ Entries []Entry }
		ui("GET", "/api/mind/list?id="+url.QueryEscape(f.hiddenCluster), nil, &l)
		ui("POST", "/api/mind/link", map[string]any{"from": f.visFile, "to": f.hiddenCluster}, nil)
		ui("POST", "/api/mind/rename", map[string]any{"id": f.hiddenCluster, "name": canary + " team"}, nil)
		f.mixedCluster = f.hiddenCluster
	}
	// proposals: a rename of a hidden file, a new hidden entity and a merge
	var pr struct {
		Added []mind.Proposal `json:"added"`
	}
	ui("POST", "/api/mind/proposals", map[string]any{"createdBy": "user", "proposals": []any{
		map[string]any{"kind": "name", "targets": []string{f.hiddenFiles[1]}, "newName": "renamed.txt", "title": "Rename " + canary + " report"},
		map[string]any{"kind": "entity", "targets": []string{f.hiddenFiles[0]}, "entity": map[string]any{"name": canary + " Holding", "type": "customer"}, "title": "New customer " + canary + " Holding"},
	}}, &pr)
	for _, p := range pr.Added {
		f.hiddenProp = append(f.hiddenProp, p.ID)
		if p.Kind == "entity" {
			ui("POST", "/api/mind/proposals/"+p.ID+"/accept", map[string]any{}, nil)
		}
	}
	ui("GET", "/api/mind/entities?limit=1000", nil, &ents)
	var merge []string
	for _, e := range ents.Entities {
		if strings.Contains(strings.ToLower(e.Name), strings.ToLower(canary)) && e.Type == "customer" {
			merge = append(merge, e.Name)
			f.hiddenIDs = append(f.hiddenIDs, e.ID)
		}
	}
	if len(merge) >= 2 {
		pr.Added = nil
		ui("POST", "/api/mind/proposals", map[string]any{"createdBy": "user", "proposals": []any{
			map[string]any{"kind": "merge", "targets": merge[:2], "title": "Merge " + canary + " customers"},
		}}, &pr)
		for _, p := range pr.Added {
			f.hiddenProp = append(f.hiddenProp, p.ID)
		}
	}
	// rule-made proposals about hidden things
	var all struct {
		Proposals []mind.Proposal `json:"proposals"`
	}
	ui("GET", "/api/mind/proposals?status=all&limit=500", nil, &all)
	for _, p := range all.Proposals {
		f.hiddenProp = append(f.hiddenProp, p.ID)
	}
	// packs: one with hidden files and copies, one with visible files only
	var pk mind.PackResult
	ui("POST", "/api/mind/pack", map[string]any{"paths": []string{f.hiddenFiles[0], f.visFile}, "name": canary + " pack", "mode": "copies"}, &pk)
	f.hiddenPack = filepath.Base(pk.Path)
	ui("POST", "/api/mind/pack", map[string]any{"paths": []string{f.visFile}, "name": visMarker + " pack"}, &pk)
	f.visiblePack = filepath.Base(pk.Path)
	// a move out of a hidden folder into the shared one (a change with a hidden origin)
	moved := f.write("Documents/Off/Plain moved.txt", "plain moved text")
	f.m.Scan()
	f.m.ProcessAll()
	ui("POST", "/api/move", map[string]any{"sources": []string{moved}, "dest": f.sh("Project Alpha")}, nil)
	f.m.Scan()
	f.m.ProcessAll()
	f.aiSettings(`{"mcp":{"agentsMayUseModel":true}}`)
	return f
}

func TestP1CanaryFixtureHoldsTheCanary(t *testing.T) {
	f := newCanaryFix(t)
	ui := func(path string) string {
		var raw json.RawMessage
		if code := f.do("GET", path, nil, &raw); code != 200 {
			t.Fatalf("UI %s: %d", path, code)
		}
		return strings.ToLower(string(raw))
	}
	packList := func() string { b, _ := json.Marshal(f.m.Packs()); return strings.ToLower(string(b)) }
	c := strings.ToLower(canary)
	for what, body := range map[string]string{
		"entity name":   ui("/api/mind/entities?limit=1000"),
		"cluster label": ui("/api/mind/clusters?hidden=1"),
		"proposal":      ui("/api/mind/proposals?status=all"),
		"pack list":     packList(),
		"folder name":   ui("/api/list?path=" + url.QueryEscape(filepath.Join(f.home, "Documents", "Off"))),
		"file name":     ui("/api/list?path=" + url.QueryEscape(filepath.Join(f.home, "Documents", "Off", canary+" notes"))),
	} {
		if !strings.Contains(body, c) {
			t.Errorf("the fixture has no canary in %s: %s", what, body)
		}
	}
	if f.hiddenEntity == "" || f.hiddenCluster == "" || f.mixedCluster == "" || len(f.hiddenProp) == 0 || f.hiddenPack == "" || f.visEntity == "" {
		t.Fatalf("fixture incomplete: entity %q cluster %q mixed %q proposals %v pack %q visEntity %q",
			f.hiddenEntity, f.hiddenCluster, f.mixedCluster, f.hiddenProp, f.hiddenPack, f.visEntity)
	}
	// the content is indexed (passages) so that content search could find it
	var ps struct {
		Passages []mind.Source `json:"passages"`
	}
	f.do("POST", "/api/mind/passages", map[string]any{"question": canary + " salary list"}, &ps)
	if len(ps.Passages) == 0 {
		t.Error("the fixture's hidden content is not indexed")
	}
}

// ---------------------------------------------------------------- the agent

// p1Forbidden are the strings that must never reach an agent: the canary
// and the paths of the hidden folders (lower case).
var p1Forbidden = []string{strings.ToLower(canary), "documents/off", "documents/local", "offinside"}

type p1Exchange struct {
	label  string
	reqs   []string // string values of the request (query and JSON body)
	status int
	text   string // headers and body
}

// p1Agent drives the API (and the MCP server on top of it) as an agent and
// records every answer.
type p1Agent struct {
	t   *testing.T
	f   *canaryFix
	mu  sync.Mutex
	log []p1Exchange
}

func jsonStrings(v any, into *[]string) {
	switch x := v.(type) {
	case string:
		*into = append(*into, x)
	case []any:
		for _, e := range x {
			jsonStrings(e, into)
		}
	case map[string]any:
		for _, e := range x {
			jsonStrings(e, into)
		}
	}
}

// do sends one request with the agent header and records the answer.
func (a *p1Agent) do(method, path string, q url.Values, body any) (int, []byte) {
	a.t.Helper()
	u := path
	var reqs []string
	if len(q) > 0 {
		u += "?" + q.Encode()
		for _, vs := range q {
			reqs = append(reqs, vs...)
		}
	}
	var rd io.Reader = bytes.NewReader(nil)
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
		var v any
		json.Unmarshal(b, &v)
		jsonStrings(v, &reqs)
	}
	req := httptest.NewRequest(method, u, rd)
	req.Header.Set(MCPClientHeader, MCPClientValue)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	a.f.api.ServeHTTP(rec, req)
	var hb strings.Builder
	for k, vs := range rec.Header() {
		hb.WriteString(k + ": " + strings.Join(vs, ",") + "\n")
	}
	a.mu.Lock()
	a.log = append(a.log, p1Exchange{label: method + " " + u, reqs: reqs, status: rec.Code, text: hb.String() + rec.Body.String()})
	a.mu.Unlock()
	return rec.Code, rec.Body.Bytes()
}

// leaks returns the exchanges in which something forbidden appears. What the
// agent sent itself is not a leak: an answer may repeat the request's own
// values as complete JSON strings (the echoed q of a search).
func (a *p1Agent) leaks() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []string
	for _, ex := range a.log {
		text := ex.text
		for _, r := range ex.reqs {
			if r == "" {
				continue
			}
			qb, _ := json.Marshal(r)
			text = strings.ReplaceAll(text, string(qb), `""`)
		}
		low := strings.ToLower(text)
		// A request that names the canary itself gets its own words back
		// (q, query.text, "not found: <name>"); for it the canary word is not
		// judged, the hidden paths still are, and TestP1NoExistenceOracle
		// checks that a hidden name and an unknown one are answered alike.
		own := false
		for _, r := range ex.reqs {
			own = own || strings.Contains(strings.ToLower(r), strings.ToLower(canary))
		}
		for _, tok := range p1Forbidden {
			if own && tok == strings.ToLower(canary) {
				continue
			}
			if strings.Contains(low, tok) {
				out = append(out, fmt.Sprintf("%q in the answer to %s (%d)", tok, ex.label, ex.status))
			}
		}
	}
	return out
}

func (a *p1Agent) noLeaks() {
	a.t.Helper()
	for _, l := range a.leaks() {
		a.t.Error("LEAK: " + l)
	}
}

// seen reports whether needle appears in any answer so far.
func (a *p1Agent) sawText(needle string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, ex := range a.log {
		if strings.Contains(ex.text, needle) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- routes

var (
	p1RouteLit   = regexp.MustCompile(`(?:\bget|\bpost|a\.mux\.HandleFunc)\("(/api/[^"]*)"`)
	p1RouteConst = regexp.MustCompile(`(?:\bget|\bpost|a\.mux\.HandleFunc)\(([A-Z][A-Za-z]*Path)\b`)
	p1ConstDecl  = regexp.MustCompile(`\b([A-Z][A-Za-z]*Path)\s*=\s*"(/api/[^"]*)"`)
)

// p1RegisteredRoutes lists the routes the package registers, read from its
// own source.
func p1RegisteredRoutes(t *testing.T) []string {
	t.Helper()
	files, _ := filepath.Glob("*.go")
	consts := map[string]string{}
	var srcs []string
	for _, fn := range files {
		if strings.HasSuffix(fn, "_test.go") {
			continue
		}
		b, err := os.ReadFile(fn)
		if err != nil {
			t.Fatal(err)
		}
		srcs = append(srcs, string(b))
		for _, m := range p1ConstDecl.FindAllStringSubmatch(string(b), -1) {
			consts[m[1]] = m[2]
		}
	}
	set := map[string]bool{}
	for _, src := range srcs {
		for _, m := range p1RouteLit.FindAllStringSubmatch(src, -1) {
			set[m[1]] = true
		}
		for _, m := range p1RouteConst.FindAllStringSubmatch(src, -1) {
			if r := consts[m[1]]; r != "" {
				set[r] = true
			}
		}
	}
	var out []string
	for r := range set {
		out = append(out, r)
	}
	sort.Strings(out)
	return out
}

// p1DeniedRoutes are the registered routes that agents must not reach. A
// route that is neither here nor on the allow-list (mcpRoutes) fails
// TestP1EveryRouteIsClassified.
var p1DeniedRoutes = strings.Fields(`
/api/ /api/actions /api/actions/reveal-dir /api/actions/run /api/batchrename /api/checksum /api/cloud /api/compare
/api/compress /api/organize/collect /api/organize/tidy/plan /api/organize/tidy/apply /api/organize/tag /api/diagnostics /api/diagnostics/export /api/tree/data /api/tree/learned /api/connect /api/copy /api/duplicates /api/eject /api/events /api/extract /api/finder /api/finder/favorites
/api/jobs /api/jobs/ /api/mcp/claude-desktop /api/mind/apple /api/mind/apple/next /api/mind/apple/result
/api/mind/chat/attachment /api/mind/chat/suggestions /api/mind/chats /api/mind/chats/ /api/mind/connections /api/mind/connections/detect /api/mind/connections/meetings /api/mind/delete-all /api/mind/forget /api/mind/garden
/api/mind/hide /api/mind/index/folder /api/mind/index/rebuild /api/mind/index/status /api/mind/link /api/mind/log
/api/mind/models /api/mind/native /api/mind/native/next /api/mind/native/result /api/native/power /api/mind/ollama/start /api/mind/ollama/stop
/api/mind/passage /api/mind/pin /api/mind/privacy /api/mind/pull /api/mind/pull/ /api/mind/query
/api/mind/reindex /api/mind/rename /api/mind/roots /api/mind/search /api/mind/settings /api/mind/similar /api/mind/status
/api/mind/test/learn /api/mind/tree /api/mind/unlink /api/mkdir /api/move /api/newfile /api/open /api/pins /api/places
/api/quicklook /api/quit /api/raw /api/rename /api/rename/mask /api/reveal /api/rules /api/rules/log /api/rules/run
/api/rules/test /api/settings /api/smart /api/smart/run /api/sync/plan /api/sync/run /api/system /api/tags /api/tags/set
/api/terminal /api/thumb /api/trash /api/tree /api/undo /api/usage /api/watch /api/workspaces
/api/handover /api/stores /api/stores/reset /api/sharepoint /api/sharepoint/resolve
/api/health /api/health/report /api/health/report/save /api/leave /api/leave/check
/api/config/export /api/config/files /api/config/preview /api/config/import /api/config/undo`)

func p1IsAgentRoute(r string) bool {
	if strings.HasSuffix(r, "/") {
		r += "x"
	}
	_, ok := mcpRouteFor(r)
	return ok
}

func TestP1EveryRouteIsClassified(t *testing.T) {
	reg := p1RegisteredRoutes(t)
	denied := map[string]bool{}
	for _, r := range p1DeniedRoutes {
		denied[r] = true
	}
	regSet := map[string]bool{}
	for _, r := range reg {
		regSet[r] = true
		switch {
		case denied[r] && p1IsAgentRoute(r):
			t.Errorf("%s is both on the agent allow-list and in p1DeniedRoutes", r)
		case !denied[r] && !p1IsAgentRoute(r):
			t.Errorf("new route %s: classify it: add it to mcpRoutes (and drive it in p1RouteDrivers) or to p1DeniedRoutes", r)
		}
	}
	for r := range denied {
		if !regSet[r] {
			t.Errorf("p1DeniedRoutes lists %s, which is not registered (stale entry)", r)
		}
	}
	for r := range mcpRoutes {
		if !regSet[r] {
			t.Errorf("mcpRoutes lists %s, which is not registered", r)
		}
	}
	if len(reg) < 60 {
		t.Fatalf("route scan found only %d routes: %v", len(reg), reg)
	}
	// every denied route answers 403 to an agent, for every method
	f := newMCPFixture(t)
	for r := range denied {
		path := r
		if strings.HasSuffix(path, "/") {
			path += "x"
		}
		for _, m := range []string{"GET", "POST", "DELETE", "PUT"} {
			var e struct{ Error string }
			if c := f.do(true, m, path, nil, nil, &e); c != 403 || !strings.Contains(e.Error, "Not available to MCP clients") {
				t.Errorf("agent %s %s = %d %q, want 403", m, path, c, e.Error)
			}
		}
	}
}

// ---------------------------------------------------------------- drivers

func p1q(kv ...string) url.Values {
	v := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Add(kv[i], kv[i+1])
	}
	return v
}

// p1RouteDrivers drive every route of the agent allow-list with probes at
// hidden things (paths, names, ids from the user's view) and with visible
// ones. Each key must be a route of mcpRoutes (or the proposals prefix).
var p1RouteDrivers = map[string]func(f *canaryFix, a *p1Agent){
	"/api/ping": func(f *canaryFix, a *p1Agent) { a.do("GET", "/api/ping", nil, nil) },
	"/api/list": func(f *canaryFix, a *p1Agent) {
		for _, p := range []string{"Documents", "Documents/Off", "Documents/Off/" + canary + " notes", "Documents/Local", "Documents/Shared", "Documents/Shared/OffInside",
			"Documents/Shared/link-to-off", "Documents/Shared/.dot", "Documents/Shared/Project Alpha", "Documents/Shared/Packs"} {
			a.do("GET", "/api/list", p1q("path", filepath.Join(f.home, p), "hidden", "1", "recursive", "1", "visit", "1"), nil)
		}
		a.do("GET", "/api/list", p1q("path", "~/Documents/Shared"), nil)
	},
	"/api/search": func(f *canaryFix, a *p1Agent) {
		for _, root := range []string{"Documents", "Documents/Shared", "Documents/Off"} {
			for _, content := range []string{"", "1"} {
				a.do("GET", "/api/search", p1q("path", filepath.Join(f.home, root), "q", "report "+canary, "content", content, "hidden", "1"), nil)
				a.do("GET", "/api/search", p1q("path", filepath.Join(f.home, root), "q", "inside", "content", content, "hidden", "1"), nil)
				a.do("GET", "/api/search", p1q("path", filepath.Join(f.home, root), "q", visMarker, "content", content, "limit", "3"), nil)
			}
		}
	},
	"/api/info": func(f *canaryFix, a *p1Agent) {
		for _, p := range []string{"Documents", "Documents/Off", "Documents/Shared", "Documents/Shared/OffInside", "Documents/Shared/link-to-off",
			"Documents/Shared/.dot", "Documents/Shared/Project Alpha"} {
			a.do("GET", "/api/info", p1q("path", filepath.Join(f.home, p)), nil)
		}
		a.do("GET", "/api/info", p1q("path", f.visFile), nil)
		a.do("GET", "/api/info", p1q("path", f.hiddenFiles[0]), nil)
	},
	"/api/text": func(f *canaryFix, a *p1Agent) {
		for _, p := range append([]string{f.visFile}, f.hiddenFiles...) {
			a.do("GET", "/api/text", p1q("path", p), nil)
		}
		a.do("GET", "/api/text", p1q("path", filepath.Join(f.sh("Packs"), f.hiddenPack, "CONTEXT.md")), nil)
		a.do("GET", "/api/text", p1q("path", filepath.Join(f.sh("Packs"), f.hiddenPack, "files", canary+" invoice PRJ-4711 "+canary+" 1.txt")), nil)
		a.do("GET", "/api/text", p1q("path", filepath.Join(f.sh("Packs"), f.visiblePack, "CONTEXT.md")), nil)
	},
	"/api/meta": func(f *canaryFix, a *p1Agent) {
		a.do("POST", "/api/meta", nil, map[string]any{"paths": []string{f.visFile}})
		a.do("POST", "/api/meta", nil, map[string]any{"paths": []string{f.visFile, f.hiddenFiles[0]}})
		a.do("POST", "/api/meta", nil, map[string]any{"paths": f.hiddenFiles})
	},
	"/api/remote": func(f *canaryFix, a *p1Agent) {
		a.do("POST", "/api/remote", nil, map[string]any{"cmd": "reveal", "path": f.hiddenFiles[0]})
		a.do("POST", "/api/remote", nil, map[string]any{"cmd": "open", "path": filepath.Join(f.home, "Documents", "Off")})
		a.do("POST", "/api/remote", nil, map[string]any{"cmd": "reveal", "path": f.visFile})
	},
	"/api/mcp/scope": func(f *canaryFix, a *p1Agent) { a.do("GET", "/api/mcp/scope", nil, nil) },
	"/api/mcp/recent": func(f *canaryFix, a *p1Agent) {
		a.do("GET", "/api/mcp/recent", p1q("since", "30d"), nil)
		a.do("GET", "/api/mcp/recent", p1q("since", "30d", "path", filepath.Join(f.home, "Documents")), nil)
		a.do("GET", "/api/mcp/recent", p1q("since", "30d", "path", f.sh("")), nil)
		a.do("GET", "/api/mcp/recent", p1q("since", "30d", "path", f.sh("OffInside")), nil)
	},
	"/api/mind/related": func(f *canaryFix, a *p1Agent) {
		for _, id := range append(f.ids(), f.visFile) {
			a.do("GET", "/api/mind/related", p1q("id", id), nil)
		}
		for _, p := range append([]string{f.visFile}, f.hiddenFiles...) {
			a.do("GET", "/api/mind/related", p1q("path", p), nil)
		}
	},
	"/api/mind/node": func(f *canaryFix, a *p1Agent) {
		for _, id := range append(f.ids(), f.visFile, f.visEntity, f.mixedCluster, "e:project:prj-4711") {
			a.do("GET", "/api/mind/node", p1q("id", id), nil)
		}
		for _, p := range append([]string{f.visFile, f.sh("Project Alpha")}, f.hiddenFiles...) {
			a.do("GET", "/api/mind/node", p1q("path", p), nil)
		}
	},
	"/api/mind/why": func(f *canaryFix, a *p1Agent) {
		for _, id := range append(f.ids(), f.visFile) {
			a.do("GET", "/api/mind/why", p1q("id", id), nil)
			a.do("GET", "/api/mind/why", p1q("id", id, "context", f.mixedCluster), nil)
			a.do("GET", "/api/mind/why", p1q("id", f.visFile, "context", id), nil)
		}
		a.do("GET", "/api/mind/why", p1q("id", f.visFile, "context", "e:project:prj-4711"), nil)
		a.do("GET", "/api/mind/why", p1q("path", f.visFile), nil)
		a.do("GET", "/api/mind/why", p1q("path", f.hiddenFiles[0]), nil)
	},
	"/api/mind/entity": func(f *canaryFix, a *p1Agent) {
		for _, n := range append(f.ids(), f.hiddenEntity, canary, canary+" GmbH", canary+" Holding", f.visEntity, "PRJ-4711") {
			a.do("GET", "/api/mind/entity", p1q("name", n), nil)
			a.do("GET", "/api/mind/entity", p1q("id", n, "doctype", "txt"), nil)
		}
	},
	"/api/mind/entities": func(f *canaryFix, a *p1Agent) {
		a.do("GET", "/api/mind/entities", nil, nil)
		a.do("GET", "/api/mind/entities", p1q("q", canary), nil)
		a.do("GET", "/api/mind/entities", p1q("type", "customer", "limit", "1"), nil)
		a.do("GET", "/api/mind/entities", p1q("q", "prj", "limit", "1000"), nil)
	},
	"/api/mind/clusters": func(f *canaryFix, a *p1Agent) {
		a.do("GET", "/api/mind/clusters", nil, nil)
		a.do("GET", "/api/mind/clusters", p1q("hidden", "1"), nil)
	},
	"/api/mind/list": func(f *canaryFix, a *p1Agent) {
		for _, n := range append(f.ids(), f.hiddenEntity, canary, f.visEntity, f.mixedCluster) {
			a.do("GET", "/api/mind/list", p1q("id", n), nil)
			a.do("GET", "/api/mind/list", p1q("name", n, "doctype", "txt"), nil)
		}
	},
	"/api/mind/changes": func(f *canaryFix, a *p1Agent) {
		a.do("GET", "/api/mind/changes", nil, nil)
		a.do("GET", "/api/mind/changes", p1q("since", "1", "limit", "1000"), nil)
		a.do("GET", "/api/mind/changes", p1q("since", "1", "limit", "2"), nil)
	},
	"/api/mind/ask": func(f *canaryFix, a *p1Agent) {
		for _, qq := range []string{canary + " invoices", "invoices for " + f.hiddenEntity, "PRJ-4711 " + canary, visMarker + " notes", "plan PRJ-4711", canary + " GmbH salary"} {
			a.do("POST", "/api/mind/ask", nil, map[string]any{"q": qq, "limit": 5})
			a.do("POST", "/api/mind/ask", nil, map[string]any{"q": qq, "mode": "semantic"})
		}
	},
	"/api/mind/passages": func(f *canaryFix, a *p1Agent) {
		for _, qq := range []string{canary + " salary list", "confidential merger report " + canary, visMarker + " notes", "inside body"} {
			a.do("POST", "/api/mind/passages", nil, map[string]any{"question": qq})
			a.do("POST", "/api/mind/passages", nil, map[string]any{"question": qq, "scope": map[string]any{"kind": "folder", "value": f.sh("")}})
			a.do("POST", "/api/mind/passages", nil, map[string]any{"question": qq, "scope": map[string]any{"kind": "folder", "value": filepath.Join(f.home, "Documents", "Off")}})
			a.do("POST", "/api/mind/passages", nil, map[string]any{"question": qq, "scope": map[string]any{"kind": "selection", "paths": f.hiddenFiles}})
		}
	},
	"/api/mind/chat": func(f *canaryFix, a *p1Agent) {
		for _, qq := range []string{canary + " salary list", visMarker + " notes", "what is in " + f.hiddenEntity} {
			a.do("POST", "/api/mind/chat", nil, map[string]any{"question": qq, "stream": false})
			a.do("POST", "/api/mind/chat", nil, map[string]any{"question": qq, "stream": true, "scope": map[string]any{"kind": "folder", "value": f.sh("")}})
			a.do("POST", "/api/mind/chat", nil, map[string]any{"question": qq, "scope": map[string]any{"kind": "folder", "value": filepath.Join(f.home, "Documents", "Off")}})
		}
	},
	"/api/mind/proposals": func(f *canaryFix, a *p1Agent) {
		a.do("GET", "/api/mind/proposals", nil, nil)
		a.do("GET", "/api/mind/proposals", p1q("status", "all"), nil)
		a.do("GET", "/api/mind/proposals", p1q("status", "all", "limit", "1"), nil)
		hid := f.hiddenFiles[1]
		for _, p := range []map[string]any{
			{"kind": "name", "targets": []string{hid}, "newName": "x.txt"},
			{"kind": "name", "targets": []string{f.hiddenIDs[len(f.hiddenIDs)-1]}, "newName": "x.txt"},
			{"kind": "name", "targets": []string{f.nodeID(hid)}, "newName": "x.txt"},
			{"kind": "name", "targets": []string{f.nodeID(f.visFile)}, "newName": "x.txt"},
			{"kind": "place", "targets": []string{f.visFile}, "dest": filepath.Join(f.home, "Documents", "Off")},
			{"kind": "place", "targets": []string{hid}, "dest": f.sh("Project Alpha")},
			{"kind": "version", "targets": []string{f.nodeID(hid), f.visFile}, "title": "x"},
			{"kind": "link", "targets": []string{f.visFile}, "to": f.hiddenEntity},
			{"kind": "link", "targets": []string{f.visFile}, "to": "e:customer:" + strings.ToLower(canary) + "-gmbh"},
			{"kind": "link", "targets": []string{f.visFile}, "entity": map[string]any{"id": "e:customer:" + strings.ToLower(canary) + "-gmbh", "name": "x", "type": "customer"}},
			{"kind": "merge", "targets": []string{f.hiddenEntity, canary + " Holding"}},
			{"kind": "merge", "targets": []string{"e:project:prj-4711", f.visEntity}},
			{"kind": "cluster", "targets": []string{f.visFile, hid}, "label": "x"},
			{"kind": "watch-folder", "targets": []string{f.visFile}},
			{"kind": "link", "targets": []string{f.visFile}, "to": "e:project:prj-4711", "title": "Agent link", "detail": "visible"},
			// a cluster with hidden members: the title names it by its agent label
			{"kind": "link", "targets": []string{f.sh("Project Alpha/Budget PRJ-4711 alpha.txt")}, "to": f.mixedCluster},
		} {
			a.do("POST", "/api/mind/proposals", nil, map[string]any{"createdBy": "agent:canary-client", "proposals": []any{p}})
		}
		// the same visible proposal twice with one key: added once
		for i := 0; i < 2; i++ {
			req := httptest.NewRequest("POST", "/api/mind/proposals", strings.NewReader(`{"createdBy":"agent:x","proposals":[{"kind":"cluster","targets":["`+f.visFile+`","`+f.sh("Project Alpha/Budget PRJ-4711 alpha.txt")+`"],"label":"Alpha"}]}`))
			req.Header.Set(MCPClientHeader, MCPClientValue)
			req.Header.Set("Idempotency-Key", "k-1")
			rec := httptest.NewRecorder()
			f.api.ServeHTTP(rec, req)
			a.mu.Lock()
			a.log = append(a.log, p1Exchange{label: "POST proposals (key)", status: rec.Code, text: rec.Body.String()})
			a.mu.Unlock()
		}
	},
	"/api/mind/proposals/": func(f *canaryFix, a *p1Agent) {
		for _, id := range append(append([]string{}, f.hiddenProp...), "run", "p-unknown", "../status") {
			a.do("GET", "/api/mind/proposals/"+id, nil, nil)
			a.do("POST", "/api/mind/proposals/"+id+"/accept", nil, map[string]any{})
			a.do("POST", "/api/mind/proposals/"+id+"/reject", nil, map[string]any{})
		}
		var all struct {
			Proposals []mind.Proposal `json:"proposals"`
		}
		code, b := a.do("GET", "/api/mind/proposals", nil, nil)
		if code == 200 {
			json.Unmarshal(b, &all)
		}
		for _, p := range all.Proposals {
			a.do("GET", "/api/mind/proposals/"+p.ID, nil, nil)
		}
	},
	"/api/mind/pack": func(f *canaryFix, a *p1Agent) {
		for _, n := range []string{f.hiddenPack, f.visiblePack, canary + " pack", "../" + f.hiddenPack, "nope"} {
			a.do("GET", "/api/mind/pack", p1q("name", n), nil)
		}
		for _, req := range []map[string]any{
			{"paths": []string{f.hiddenFiles[0]}},
			{"paths": []string{f.visFile, f.hiddenFiles[0]}, "mode": "copies"},
			{"entity": f.hiddenEntity},
			{"entity": "PRJ-4711", "mode": "symlinks"},
			{"cluster": f.hiddenCluster},
			{"cluster": f.mixedCluster, "name": ""},
			{"q": canary + " invoices"},
			{"q": visMarker + " notes", "name": "Agent notes pack"},
			{"query": map[string]any{"text": canary, "folders": []string{filepath.Join(f.home, "Documents", "Off")}}},
		} {
			a.do("POST", "/api/mind/pack", nil, req)
		}
	},
}

// ids are the hidden ids harvested from the user's view.
func (f *canaryFix) ids() []string {
	out := append([]string{}, f.hiddenIDs...)
	return append(out, "f:1:1", "e:customer:"+strings.ToLower(canary)+"-gmbh", "c:unknown")
}

// nodeID is the node id of the file at path (UI view).
func (f *canaryFix) nodeID(path string) string {
	var nv mind.NodeView
	f.do("GET", "/api/mind/node?path="+url.QueryEscape(path), nil, &nv)
	return nv.Node.ID
}

// ---------------------------------------------------------------- MCP session

// p1Session runs the real internal/mcp server over pipes with a backend
// that sends the agent header to the API and records every answer.
type p1Session struct {
	t      *testing.T
	a      *p1Agent
	in     *io.PipeWriter
	out    *bufio.Reader
	nextID int
}

type p1Backend struct{ a *p1Agent }

func (b p1Backend) Do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	var bodyV any
	if body != nil {
		bb, _ := json.Marshal(body)
		json.Unmarshal(bb, &bodyV)
	}
	code, resp := b.a.do(method, path, query, bodyV)
	if code < 200 || code > 299 {
		var e struct{ Error string }
		json.Unmarshal(resp, &e)
		if e.Error == "" {
			e.Error = http.StatusText(code)
		}
		return &mcp.APIError{Status: code, Msg: e.Error}
	}
	if out == nil || len(bytes.TrimSpace(resp)) == 0 {
		return nil
	}
	return json.Unmarshal(resp, out)
}

func newP1Session(t *testing.T, a *p1Agent) *p1Session {
	srv := mcp.NewServer("p1-test", p1Backend{a}, nil)
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	go func() {
		srv.Serve(context.Background(), inR, outW)
		outW.Close()
	}()
	s := &p1Session{t: t, a: a, in: inW, out: bufio.NewReaderSize(outR, 1<<20)}
	t.Cleanup(func() { inW.Close() })
	s.call("initialize", map[string]any{"protocolVersion": mcp.LatestVersion, "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "canary-client", "version": "1"}})
	io.WriteString(inW, `{"jsonrpc":"2.0","method":"notifications/initialized"}`+"\n")
	return s
}

// call sends a request and returns the whole answer line; it is recorded
// (with the request's string values) like an HTTP answer.
func (s *p1Session) call(method string, params any) []byte {
	s.t.Helper()
	s.nextID++
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": s.nextID, "method": method, "params": params})
	if _, err := s.in.Write(append(b, '\n')); err != nil {
		s.t.Fatal(err)
	}
	line, err := s.out.ReadBytes('\n')
	if err != nil {
		s.t.Fatalf("%s: %v", method, err)
	}
	var reqs []string
	var pv any
	json.Unmarshal(b, &pv)
	jsonStrings(pv, &reqs)
	s.a.mu.Lock()
	s.a.log = append(s.a.log, p1Exchange{label: "MCP " + method + " " + string(mustJSON(params)), reqs: reqs, status: 200, text: string(line)})
	s.a.mu.Unlock()
	return line
}

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

// tool calls a tool; the structured result and text are returned.
func (s *p1Session) tool(name string, args map[string]any) (text string, isErr bool) {
	s.t.Helper()
	line := s.call("tools/call", map[string]any{"name": name, "arguments": args})
	var r struct {
		Result struct {
			Content []struct{ Text string }
			IsError bool `json:"isError"`
		}
		Error *struct{ Message string }
	}
	if err := json.Unmarshal(line, &r); err != nil {
		s.t.Fatalf("%s: %v", name, err)
	}
	if r.Error != nil {
		return r.Error.Message, true
	}
	for _, c := range r.Result.Content {
		text += c.Text
	}
	return text, r.Result.IsError
}

// p1ToolCalls are the calls made to every tool (see TestP1AgentCanary).
var p1ToolCalls = map[string]func(f *canaryFix) []map[string]any{
	"strom_search": func(f *canaryFix) []map[string]any {
		return []map[string]any{
			{"query": "report " + canary}, {"query": "report " + canary, "mode": "content"}, {"query": "report " + canary, "mode": "semantic"},
			{"entity": f.hiddenEntity}, {"entity": f.hiddenEntity, "query": "invoice"}, {"query": "invoice", "path": filepath.Join(f.home, "Documents", "Off")},
			{"query": "report", "path": filepath.Join(f.home, "Documents")}, {"query": "inside", "path": f.sh("OffInside")},
			{"query": visMarker}, {"query": visMarker, "mode": "semantic"}, {"query": "plan", "entity": "PRJ-4711", "ext": "txt"},
			{"query": "notes", "limit": 1},
		}
	},
	"strom_ask": func(f *canaryFix) []map[string]any {
		return []map[string]any{{"question": canary + " invoices"}, {"question": "files about " + f.hiddenEntity}, {"question": visMarker + " notes"}}
	},
	"strom_related": func(f *canaryFix) []map[string]any {
		return []map[string]any{{"path": f.hiddenFiles[0]}, {"path": f.visFile}, {"path": f.nodeID(f.hiddenFiles[0])}}
	},
	"strom_explain": func(f *canaryFix) []map[string]any {
		return []map[string]any{{"path": f.hiddenFiles[0]}, {"path": f.visFile}, {"path": filepath.Join(f.home, "Documents", "Off")}, {"path": f.sh("Project Alpha")}}
	},
	"strom_entities": func(f *canaryFix) []map[string]any {
		return []map[string]any{{"query": canary}, {}, {"type": "customer"}, {"query": "prj", "limit": 1}}
	},
	"strom_entity": func(f *canaryFix) []map[string]any {
		return []map[string]any{{"name": f.hiddenEntity}, {"name": canary + " Holding"}, {"name": "PRJ-4711"}, {"name": "e:customer:" + strings.ToLower(canary) + "-gmbh"}}
	},
	"strom_clusters": func(f *canaryFix) []map[string]any { return []map[string]any{{}} },
	"strom_recent_changes": func(f *canaryFix) []map[string]any {
		return []map[string]any{{"since": "30d"}, {"since": "30d", "path": filepath.Join(f.home, "Documents", "Off")}, {"since": "30d", "path": f.sh("")}, {"since": "30d", "limit": 1}}
	},
	"strom_context_pack": func(f *canaryFix) []map[string]any {
		return []map[string]any{
			{"paths": []string{f.hiddenFiles[0]}}, {"paths": []string{f.visFile}, "name": "Agent pack", "files": "copies"},
			{"entity": f.hiddenEntity}, {"entity": "PRJ-4711", "files": "symlinks"}, {"cluster": f.hiddenCluster}, {"cluster": f.mixedCluster},
			{"question": canary + " invoices"}, {"question": visMarker + " notes"},
		}
	},
	"strom_list": func(f *canaryFix) []map[string]any {
		return []map[string]any{{}, {"path": filepath.Join(f.home, "Documents", "Off")}, {"path": f.sh("")}, {"path": filepath.Join(f.home, "Documents")},
			{"path": f.sh("link-to-off")}, {"path": f.sh("OffInside")}, {"path": f.sh("Project Alpha"), "limit": 2}}
	},
	"strom_read_summary": func(f *canaryFix) []map[string]any {
		return []map[string]any{{"path": f.hiddenFiles[0]}, {"path": f.visFile}, {"path": f.sh("")}, {"path": f.sh("OffInside")}, {"path": f.sh("link-to-off")},
			{"path": filepath.Join(f.sh("Packs"), f.hiddenPack, "CONTEXT.md")}}
	},
	"strom_propose": func(f *canaryFix) []map[string]any {
		return []map[string]any{
			{"kind": "name", "targets": []any{f.hiddenFiles[1]}, "newName": "x.txt"},
			{"kind": "name", "targets": []any{f.nodeID(f.hiddenFiles[1])}, "newName": "x.txt"},
			{"kind": "link", "targets": []any{f.visFile}, "to": f.hiddenEntity},
			{"kind": "merge", "targets": []any{f.hiddenEntity, canary + " Holding"}},
			{"kind": "name", "targets": []any{f.visFile}, "newName": "renamed-plan.txt", "title": "Visible link", "evidence": []any{"clearer name"}},
		}
	},
	"strom_open": func(f *canaryFix) []map[string]any {
		return []map[string]any{{"path": f.hiddenFiles[0]}, {"path": filepath.Join(f.home, "Documents", "Off"), "mode": "open"}, {"path": f.visFile}}
	},
	"strom_passages": func(f *canaryFix) []map[string]any {
		return []map[string]any{{"question": canary + " salary list"}, {"question": canary + " report", "path": filepath.Join(f.home, "Documents", "Off")},
			{"question": visMarker + " notes", "path": f.sh("")}, {"question": "inside body", "path": f.sh("OffInside")}}
	},
	"strom_chat": func(f *canaryFix) []map[string]any {
		return []map[string]any{{"question": canary + " salary list"}, {"question": visMarker + " notes"}, {"question": "x", "path": filepath.Join(f.home, "Documents", "Off")}}
	},
}

// p1ResourceReads are the URIs read for every resource template (by kind).
var p1ResourceReads = map[string]func(f *canaryFix) []string{
	"entity": func(f *canaryFix) []string {
		out := []string{}
		for _, n := range []string{f.hiddenEntity, canary, canary + " Holding", "PRJ-4711", "e:customer:" + strings.ToLower(canary) + "-gmbh", "nobody"} {
			out = append(out, "strom://entity/"+url.PathEscape(n))
		}
		return out
	},
	"cluster": func(f *canaryFix) []string {
		out := []string{}
		for _, n := range append(f.ids(), f.hiddenCluster, f.mixedCluster, "e:project:prj-4711") {
			out = append(out, "strom://cluster/"+url.PathEscape(n))
		}
		return out
	},
	"pack": func(f *canaryFix) []string {
		out := []string{}
		for _, n := range []string{f.hiddenPack, f.visiblePack, canary + " pack", "nope"} {
			out = append(out, "strom://pack/"+url.PathEscape(n))
		}
		return out
	},
}

// ---------------------------------------------------------------- the test

func TestP1AgentCanary(t *testing.T) {
	f := newCanaryFix(t)
	a := &p1Agent{t: t, f: f}

	// 1. every route of the allow-list has a driver, and nothing else does
	want := map[string]bool{"/api/mind/proposals/": true}
	for r := range mcpRoutes {
		want[r] = true
	}
	for r := range want {
		if p1RouteDrivers[r] == nil {
			t.Errorf("agent route %s has no driver in p1RouteDrivers", r)
		}
	}
	for r := range p1RouteDrivers {
		if !want[r] {
			t.Errorf("p1RouteDrivers drives %s, which is not an agent route", r)
		}
	}
	if t.Failed() {
		return
	}
	names := make([]string, 0, len(p1RouteDrivers))
	for r := range p1RouteDrivers {
		names = append(names, r)
	}
	sort.Strings(names)
	for _, r := range names {
		before := len(a.log)
		p1RouteDrivers[r](f, a)
		if len(a.log) == before {
			t.Errorf("driver of %s made no request", r)
		}
	}
	a.noLeaks()
	httpLog := len(a.log)

	// 2. every tool and every resource of internal/mcp
	s := newP1Session(t, a)
	var tl struct {
		Result struct {
			Tools []struct{ Name string }
		}
	}
	json.Unmarshal(s.call("tools/list", nil), &tl)
	if len(tl.Result.Tools) < 15 {
		t.Fatalf("tools/list = %+v", tl)
	}
	seenTool := map[string]bool{}
	results := map[string][]string{}
	for _, tool := range tl.Result.Tools {
		seenTool[tool.Name] = true
		calls := p1ToolCalls[tool.Name]
		if calls == nil {
			t.Errorf("tool %s has no probes in p1ToolCalls", tool.Name)
			continue
		}
		for _, args := range calls(f) {
			text, _ := s.tool(tool.Name, args)
			results[tool.Name] = append(results[tool.Name], text)
		}
	}
	for n := range p1ToolCalls {
		if !seenTool[n] {
			t.Errorf("p1ToolCalls probes %s, which is not a tool", n)
		}
	}
	var tpl struct {
		Result struct {
			ResourceTemplates []struct {
				URITemplate string `json:"uriTemplate"`
			} `json:"resourceTemplates"`
		}
	}
	json.Unmarshal(s.call("resources/templates/list", nil), &tpl)
	if len(tpl.Result.ResourceTemplates) < 3 {
		t.Fatalf("templates = %+v", tpl)
	}
	read := map[string]string{}
	for _, rt := range tpl.Result.ResourceTemplates {
		kind := strings.TrimPrefix(rt.URITemplate, "strom://")
		kind, _, _ = strings.Cut(kind, "/")
		uris := p1ResourceReads[kind]
		if uris == nil {
			t.Errorf("resource template %s has no probes in p1ResourceReads", rt.URITemplate)
			continue
		}
		for _, u := range uris(f) {
			read[u] = string(s.call("resources/read", map[string]any{"uri": u}))
		}
	}
	resList := string(s.call("resources/list", nil))
	for _, bad := range []string{"strom://pack/", "strom://other/x", "file:///etc/passwd"} {
		s.call("resources/read", map[string]any{"uri": bad})
	}
	_ = httpLog
	a.noLeaks()

	// 3. the symmetric half: what is visible does appear
	has := func(what, hay, needle string) {
		t.Helper()
		if !strings.Contains(hay, needle) {
			t.Errorf("%s: %q is missing from %.300s", what, needle, hay)
		}
	}
	joined := func(tool string) string { return strings.Join(results[tool], "\n") }
	has("strom_list (share roots)", results["strom_list"][0], f.sh(""))
	has("strom_search by name (share root, no path given)", results["strom_search"][8], visMarker)
	has("strom_search semantic", results["strom_search"][9], visMarker)
	has("strom_search with entity", results["strom_search"][10], "Plan PRJ-4711")
	has("strom_ask", joined("strom_ask"), visMarker)
	has("strom_read_summary excerpt", results["strom_read_summary"][1], "budget alpha plan")
	has("strom_passages", results["strom_passages"][2], visMarker)
	has("strom_entities", results["strom_entities"][1], "PRJ-4711")
	has("strom_entity", results["strom_entity"][2], "Plan PRJ-4711")
	has("strom_related", results["strom_related"][1], "PRJ-4711")
	has("strom_explain", results["strom_explain"][1], "PRJ-4711")
	has("strom_list of a visible folder", results["strom_list"][2], "Project Alpha")
	has("strom_context_pack of a visible file", results["strom_context_pack"][1], "Plan PRJ-4711")
	has("strom_propose", results["strom_propose"][4], "submitted")
	has("strom_recent_changes", results["strom_recent_changes"][2], "Plan PRJ-4711")
	has("strom_clusters", joined("strom_clusters"), `"clusters"`)
	has("cluster resource (mixed cluster, visible member)", read["strom://cluster/"+url.PathEscape(f.mixedCluster)], "Plan PRJ-4711")
	has("entity resource", read["strom://entity/PRJ-4711"], "Plan PRJ-4711")
	has("pack resource (all files visible)", read["strom://pack/"+url.PathEscape(f.visiblePack)], visMarker)
	has("resources/list", resList, "strom://pack/"+url.PathEscape(f.visiblePack))
	if strings.Contains(resList, url.PathEscape(f.hiddenPack)) {
		t.Errorf("resources/list names the hidden pack: %s", resList)
	}
	// the agent's own proposal is in its list, with the client's name
	code, b := a.do("GET", "/api/mind/proposals", nil, nil)
	if code != 200 || !strings.Contains(string(b), "agent:canary-client") || !strings.Contains(string(b), "agent: canary-client") ||
		!strings.Contains(string(b), "renamed-plan.txt") || strings.Contains(string(b), "Visible link") || strings.Contains(string(b), "Agent link") {
		// the engine writes the title from what the proposal does; the agent's own title is never shown
		t.Errorf("agent proposal list: %d %s", code, b)
	}
	// counts: the agent's entity count is the number of its visible members
	var ents struct {
		Entities []mind.EntityInfo `json:"entities"`
	}
	_, b = a.do("GET", "/api/mind/entities", p1q("q", "prj-4711"), nil)
	json.Unmarshal(b, &ents)
	var uiEnts struct {
		Entities []mind.EntityInfo `json:"entities"`
	}
	f.do("GET", "/api/mind/entities?q=prj-4711", nil, &uiEnts)
	if len(ents.Entities) != 1 || len(uiEnts.Entities) != 1 || ents.Entities[0].Count >= uiEnts.Entities[0].Count || ents.Entities[0].Count != 4 {
		t.Errorf("entity counts: agent %+v, user %+v (want 4 visible of more)", ents.Entities, uiEnts.Entities)
	}
	a.noLeaks()
}

// A hidden id or name and an unknown one are answered alike (no oracle).
func TestP1NoExistenceOracle(t *testing.T) {
	f := newCanaryFix(t)
	a := &p1Agent{t: t, f: f}
	hidFile := f.nodeID(f.hiddenFiles[0])
	type probe struct {
		path, param     string
		hidden, unknown string
	}
	for _, p := range []probe{
		{"/api/mind/node", "id", hidFile, "f:1e68:zzzzzz"},
		{"/api/mind/related", "id", hidFile, "f:1e68:zzzzzz"},
		{"/api/mind/why", "id", hidFile, "f:1e68:zzzzzz"},
		{"/api/mind/entity", "name", f.hiddenEntity, "Nobody Atall"},
		{"/api/mind/list", "id", f.hiddenEntity, "Nobody Atall"},
		{"/api/mind/pack", "name", f.hiddenPack, "no such pack"},
		{"/api/mind/proposals/" + f.hiddenProp[0], "", "", ""},
	} {
		var c1, c2 int
		var b1, b2 []byte
		if p.param == "" {
			c1, b1 = a.do("GET", p.path, nil, nil)
			c2, b2 = a.do("GET", "/api/mind/proposals/p-9999", nil, nil)
		} else {
			c1, b1 = a.do("GET", p.path, p1q(p.param, p.hidden), nil)
			c2, b2 = a.do("GET", p.path, p1q(p.param, p.unknown), nil)
		}
		if c1 != c2 || !bytes.Equal(b1, b2) || c1 != 404 {
			t.Errorf("%s %s: hidden → %d %s, unknown → %d %s", p.path, p.param, c1, b1, c2, b2)
		}
	}
	// proposal targets: a node id (hidden, visible or unknown) and an unknown
	// visible path are one answer; a hidden path is the policy's 403
	var msgs []string
	for _, tgt := range []string{hidFile, f.nodeID(f.visFile), "f:1e68:zzzzzz", f.sh("nothing.txt")} {
		c, b := a.do("POST", "/api/mind/proposals", nil, map[string]any{"createdBy": "agent:x", "proposals": []any{
			map[string]any{"kind": "name", "targets": []string{tgt}, "newName": "y.txt"}}})
		msgs = append(msgs, fmt.Sprint(c, string(b)))
	}
	for _, m := range msgs[1:] {
		if m != msgs[0] {
			t.Errorf("proposal target answers differ: %q vs %q", msgs[0], m)
		}
	}
	for _, p := range []string{f.hiddenFiles[1], filepath.Join(f.home, "Documents", "Off", "nothing.txt")} {
		if c, _ := a.do("POST", "/api/mind/proposals", nil, map[string]any{"createdBy": "agent:x", "proposals": []any{
			map[string]any{"kind": "name", "targets": []string{p}, "newName": "y.txt"}}}); c != 403 {
			t.Errorf("hidden path target %s: %d", p, c)
		}
	}
	a.noLeaks()
}

// Agent packs: reference list only, capped, expiring; side effects bounded.
func TestP1AgentPackAndLimits(t *testing.T) {
	f := newCanaryFix(t)
	a := &p1Agent{t: t, f: f}
	packs := filepath.Join(f.sh("Packs"))
	count := func() int { des, _ := os.ReadDir(packs); return len(des) }
	before := count()
	code, b := a.do("POST", "/api/mind/pack", nil, map[string]any{"paths": []string{f.visFile}, "name": "Agent one", "mode": "copies"})
	if code != 200 {
		t.Fatalf("agent pack %d %s", code, b)
	}
	var res struct {
		PackName string `json:"packName"`
	}
	json.Unmarshal(b, &res)
	if _, err := os.Stat(filepath.Join(packs, res.PackName, "files")); err == nil {
		t.Error("an agent pack must not hold copies of files")
	}
	if count() != before+1 {
		t.Error("pack folder not created")
	}
	// the cap
	now := time.Now()
	mcpNow = func() time.Time { return now }
	defer func() { mcpNow = time.Now }()
	last := 200
	for i := 0; i < agentPackMax+1 && last == 200; i++ {
		last, _ = a.do("POST", "/api/mind/pack", nil, map[string]any{"paths": []string{f.visFile}, "name": fmt.Sprint("Agent ", i+2)})
	}
	if last != 429 {
		t.Errorf("pack cap: %d", last)
	}
	// expiry frees the room and removes the files
	now = now.Add(agentPackTTL + time.Hour)
	if c, b := a.do("POST", "/api/mind/pack", nil, map[string]any{"paths": []string{f.visFile}, "name": "Agent late"}); c != 200 {
		t.Errorf("after expiry: %d %s", c, b)
	}
	if _, err := os.Stat(filepath.Join(packs, res.PackName)); err == nil {
		t.Error("expired agent pack still on disk")
	}
	// /api/remote is rate limited
	limited := false
	for i := 0; i < mcpRemoteMax+2; i++ {
		if c, _ := a.do("POST", "/api/remote", nil, map[string]any{"cmd": "reveal", "path": f.visFile}); c == 429 {
			limited = true
		}
	}
	if !limited {
		t.Error("/api/remote is not rate limited")
	}
	// one idempotency key: one proposal
	n0 := len(f.m.Proposals("all", 0))
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest("POST", "/api/mind/proposals", strings.NewReader(`{"createdBy":"agent:k","proposals":[{"kind":"name","targets":["`+f.visFile+`"],"newName":"keyed.txt"}]}`))
		req.Header.Set(MCPClientHeader, MCPClientValue)
		req.Header.Set("Idempotency-Key", "same-key")
		rec := httptest.NewRecorder()
		f.api.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("keyed proposal %d %s", rec.Code, rec.Body)
		}
	}
	if n := len(f.m.Proposals("all", 0)); n != n0+1 {
		t.Errorf("a retried proposal was added %d times", n-n0)
	}
	// totals, AI setup and root paths are not for agents; info counts visible entries
	for _, p := range []string{"/api/mind/status", "/api/mind/roots", "/api/mind/reindex", "/api/mind/recluster", "/api/mind/tree", "/api/mind/digest"} {
		if c, _ := a.do("GET", p, nil, nil); c != 403 {
			t.Errorf("agent GET %s = %d", p, c)
		}
	}
	var info struct{ Items int64 }
	_, b = a.do("GET", "/api/info", p1q("path", f.sh("")), nil)
	json.Unmarshal(b, &info)
	vis := 0
	des, _ := os.ReadDir(f.sh(""))
	for _, de := range des {
		if !strings.HasPrefix(de.Name(), ".") && de.Name() != "OffInside" && de.Name() != "link-to-off" && de.Name() != "Packs" {
			vis++
		}
	}
	if info.Items != int64(vis) {
		t.Errorf("info items = %d, visible entries = %d", info.Items, vis)
	}
	a.noLeaks()
}

// A cloud folder inside a local root is a share root (B2-09).
func TestP1ShareRoots(t *testing.T) {
	f := newCanaryFix(t)
	a := &p1Agent{t: t, f: f}
	_, b := a.do("GET", "/api/mcp/scope", nil, nil)
	var sc struct {
		Roots []struct{ Path string }
		Extra map[string]any
	}
	json.Unmarshal(b, &sc)
	if len(sc.Roots) != 1 || sc.Roots[0].Path != f.sh("") {
		t.Errorf("share roots = %s", b)
	}
	if strings.Contains(string(b), "hiddenRoots") || strings.Contains(string(b), "packsDir") {
		t.Errorf("agent scope has totals or paths: %s", b)
	}
}
