package fsapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"strom/internal/mind"
)

type mindFix struct {
	*rulesFix
	m *mind.Mind
}

func newMindFix(t *testing.T) *mindFix {
	t.Helper()
	f := &mindFix{rulesFix: newRulesFix(t)}
	// create the watcher hub now (like the rules tests) so its sweeper
	// never starts late, after the next test changed the tunables
	f.api.watchHub()
	for _, n := range []string{"Kickoff", "Budget", "Plan", "Minutes"} {
		f.write("Documents/Work/PYCH-12 "+n+".txt", "examplecorp payroll "+n)
	}
	f.write("Documents/Work/Offer v1.txt", "offer")
	f.setMtime("Documents/Work/Offer v1.txt", time.Now().Add(-48*time.Hour))
	f.write("Documents/Work/Offer v2.txt", "offer")
	f.write("Downloads/PYCH-12 Contract.pdf", "contract")
	var st mind.Status
	if code := f.do("GET", "/api/mind/status", nil, &st); code != 200 {
		t.Fatalf("status %d", code)
	}
	f.m = f.api.Mind()
	f.m.SetModels(mind.Lexical{}) // no model servers in tests
	f.m.SetLoadPolicy(nil)
	f.m.Scan()
	f.m.ProcessAll()
	deadline := time.Now().Add(5 * time.Second)
	for st := f.m.Status(); st.Indexed < st.Files && time.Now().Before(deadline); st = f.m.Status() {
		time.Sleep(10 * time.Millisecond) // the background worker may hold the last item
	}
	return f
}

// drainPassages finishes the background passage indexing (§20.2).
func (f *mindFix) drainPassages() {
	f.m.IndexPassagesNow(context.Background())
	deadline := time.Now().Add(5 * time.Second)
	for st := f.m.IndexStatus(); (st.Running || st.Pending > 0) && time.Now().Before(deadline); st = f.m.IndexStatus() {
		time.Sleep(10 * time.Millisecond)
	}
}

func (f *mindFix) mcp(method, path string, body any, out any) int {
	f.t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rd)
	req.Header.Set(MCPClientHeader, MCPClientValue)
	rec := httptest.NewRecorder()
	f.api.ServeHTTP(rec, req)
	if out != nil {
		json.Unmarshal(rec.Body.Bytes(), out)
	}
	return rec.Code
}

func TestMindAPIBasics(t *testing.T) {
	f := newMindFix(t)
	docs := filepath.Join(f.root, "Documents")
	kick := filepath.Join(docs, "Work", "PYCH-12 Kickoff.txt")

	var st mind.Status
	f.do("GET", "/api/mind/status", nil, &st)
	if st.Files < 7 || st.Indexed != st.Files || len(st.Roots) != 3 {
		t.Errorf("status %+v", st)
	}
	// roots
	var roots struct {
		Settings mind.Settings `json:"settings"`
		Defaults mind.Settings `json:"defaults"`
		Error    string        `json:"error"`
	}
	if code := f.do("POST", "/api/mind/roots", map[string]any{"customerRoots": []string{"~/Documents/Customers"}}, &roots); code != 200 {
		t.Fatalf("roots %d %s", code, roots.Error)
	}
	if len(roots.Settings.CustomerRoots) != 1 || roots.Settings.CustomerRoots[0] != filepath.Join(docs, "Customers") || roots.Defaults.PackMode != "none" {
		t.Errorf("roots %+v", roots)
	}
	if code := f.do("POST", "/api/mind/roots", map[string]any{"packMode": "zip"}, nil); code != 400 {
		t.Errorf("bad packMode %d", code)
	}
	if b, err := os.ReadFile(filepath.Join(f.cfg, "mind", "roots.json")); err != nil || !strings.Contains(string(b), "customerRoots") {
		t.Error("roots.json not written", err)
	}
	// entities, entity page, virtual list
	var ents struct {
		Entities []mind.EntityInfo `json:"entities"`
	}
	f.do("GET", "/api/mind/entities?q=pych", nil, &ents)
	if len(ents.Entities) != 1 || ents.Entities[0].ID != "e:project:pych-12" || ents.Entities[0].Count != 5 {
		t.Fatalf("entities %+v", ents)
	}
	var page struct {
		Entity  mind.EntityInfo `json:"entity"`
		Listing struct {
			Path    string       `json:"path"`
			Virtual bool         `json:"virtual"`
			Entries []Entry      `json:"entries"`
			Groups  []mind.Group `json:"groups"`
		} `json:"listing"`
	}
	if code := f.do("GET", "/api/mind/entity?name=PYCH-12", nil, &page); code != 200 {
		t.Fatalf("entity %d", code)
	}
	if !page.Listing.Virtual || page.Listing.Path != "mind:e:project:pych-12" || len(page.Listing.Entries) != 5 || page.Listing.Entries[0].Kind == "" {
		t.Errorf("entity page %+v", page)
	}
	if code := f.do("GET", "/api/mind/entity?name=nobody", nil, nil); code != 404 {
		t.Errorf("unknown entity %d", code)
	}
	var vl listResp
	if code := f.do("GET", "/api/mind/list?id=e:project:pych-12", nil, &vl); code != 200 || len(vl.Entries) != 5 || vl.Parent != nil {
		t.Errorf("list %d %+v", code, vl)
	}
	// node / related / why
	var node struct {
		Node  mind.Node       `json:"node"`
		Why   string          `json:"why"`
		Edges []mind.EdgeView `json:"edges"`
		Entry *Entry          `json:"entry"`
	}
	if code := f.do("GET", "/api/mind/node?"+url.Values{"path": {kick}}.Encode(), nil, &node); code != 200 {
		t.Fatalf("node %d", code)
	}
	if node.Node.Path != kick || node.Entry == nil || node.Entry.Path != kick || len(node.Edges) == 0 || !strings.Contains(node.Why, "PYCH-12") {
		t.Errorf("node %+v", node)
	}
	if code := f.do("GET", "/api/mind/node?path=/nope", nil, nil); code != 404 {
		t.Errorf("unknown node %d", code)
	}
	if code := f.do("GET", "/api/mind/node", nil, nil); code != 400 {
		t.Errorf("missing id %d", code)
	}
	var rel mind.Related
	v1 := filepath.Join(docs, "Work", "Offer v1.txt")
	if code := f.do("GET", "/api/mind/related?"+url.Values{"path": {v1}}.Encode(), nil, &rel); code != 200 {
		t.Fatalf("related %d", code)
	}
	if len(rel.Versions) != 1 || rel.Versions[0].Entry == nil || rel.Versions[0].Why == "" {
		t.Errorf("related %+v", rel)
	}
	var why struct {
		Why string `json:"why"`
	}
	f.do("GET", "/api/mind/why?"+url.Values{"path": {kick}, "context": {"PYCH-12"}}.Encode(), nil, &why)
	if !strings.Contains(why.Why, "project code PYCH-12") {
		t.Errorf("why %q", why.Why)
	}
	// link / unlink
	var lk struct {
		OK   bool          `json:"ok"`
		Edge mind.EdgeView `json:"edge"`
	}
	if code := f.do("POST", "/api/mind/link", map[string]any{"from": kick, "to": "Examplecorp", "type": "customer"}, &lk); code != 200 || lk.Edge.Kind != "about" || lk.Edge.Source != "user" {
		t.Fatalf("link %d %+v", code, lk)
	}
	if code := f.do("POST", "/api/mind/link", map[string]any{"from": kick, "to": "nobody"}, nil); code != 400 {
		t.Errorf("bad link %d", code)
	}
	var ul struct {
		Removed int `json:"removed"`
	}
	if code := f.do("DELETE", "/api/mind/link", map[string]any{"from": kick, "to": "Examplecorp"}, &ul); code != 200 || ul.Removed != 1 {
		t.Errorf("unlink %d %+v", code, ul)
	}
	// tree, recluster, pin, hide, rename
	f.m.Recluster() // the route /api/mind/recluster is gone (PLAN §3): clustering runs hourly
	var tree struct {
		Nodes []mind.TreeNode `json:"nodes"`
	}
	if code := f.do("GET", "/api/mind/tree", nil, &tree); code != 200 || len(tree.Nodes) == 0 {
		t.Fatalf("tree %d %+v", code, tree)
	}
	var cl struct {
		Clusters []mind.ClusterInfo `json:"clusters"`
	}
	f.do("GET", "/api/mind/clusters", nil, &cl)
	if len(cl.Clusters) == 0 {
		t.Fatal("no clusters")
	}
	cid := cl.Clusters[0].ID
	var pin struct {
		Node mind.TreeNode `json:"node"`
	}
	if code := f.do("POST", "/api/mind/pin", map[string]any{"cluster": cid, "pinned": true}, &pin); code != 200 || !pin.Node.Pinned {
		t.Errorf("pin %d %+v", code, pin)
	}
	if code := f.do("POST", "/api/mind/rename", map[string]any{"id": cid, "name": "Examplecorp Payroll"}, &pin); code != 200 || pin.Node.Label != "Examplecorp Payroll" {
		t.Errorf("rename %d %+v", code, pin)
	}
	if code := f.do("POST", "/api/mind/hide", map[string]any{"id": cid, "hidden": true}, &pin); code != 200 || !pin.Node.Hidden {
		t.Errorf("hide %d", code)
	}
	if code := f.do("POST", "/api/mind/pin", map[string]any{"cluster": cid}, nil); code != 400 {
		t.Errorf("pin without pinned %d", code)
	}
	var sub struct {
		Nodes []mind.TreeNode `json:"nodes"`
	}
	if code := f.do("GET", "/api/mind/tree?id=e:project:pych-12", nil, &sub); code != 200 || len(sub.Nodes) == 0 || sub.Nodes[len(sub.Nodes)-1].Kind != "file" {
		t.Errorf("subtree %d %+v", code, sub)
	}
	// ask / query
	var ask struct {
		Converter string        `json:"converter"`
		Results   []mind.Result `json:"results"`
		Virtual   bool          `json:"virtual"`
	}
	if code := f.do("POST", "/api/mind/ask", map[string]any{"q": "PYCH-12 budget"}, &ask); code != 200 || ask.Converter != "keyword" || len(ask.Results) == 0 {
		t.Fatalf("ask %d %+v", code, ask)
	}
	if ask.Results[0].Entry == nil || !strings.Contains(ask.Results[0].Path, "Budget") {
		t.Errorf("ask results %+v", ask.Results[0])
	}
	if code := f.do("POST", "/api/mind/ask", map[string]any{"q": ""}, nil); code != 400 {
		t.Errorf("empty ask %d", code)
	}
	var qr struct {
		Results []mind.Result `json:"results"`
	}
	if code := f.do("POST", "/api/mind/query", map[string]any{"entities": []string{"PYCH-12"}, "text": "minutes"}, &qr); code != 200 || len(qr.Results) != 1 {
		t.Errorf("query %d %+v", code, qr)
	}
	if code := f.do("POST", "/api/mind/query", map[string]any{"from": "yesterday-ish"}, nil); code != 400 {
		t.Errorf("bad query %d", code)
	}
	// packs
	var pk mind.PackResult
	if code := f.do("POST", "/api/mind/pack", map[string]any{"entity": "PYCH-12", "mode": "symlinks"}, &pk); code != 200 || pk.Files != 5 || pk.Path == "" {
		t.Fatalf("pack %d %+v", code, pk)
	}
	packs := f.m.Packs() // no route lists packs any more (PLAN §3); agents see them in /api/mcp/scope
	if len(packs) != 1 {
		t.Fatalf("packs %+v", packs)
	}
	var md struct {
		Markdown string `json:"markdown"`
	}
	if code := f.do("GET", "/api/mind/pack?"+url.Values{"name": {packs[0].Name}}.Encode(), nil, &md); code != 200 || !strings.HasPrefix(md.Markdown, "# Context: PYCH-12") {
		t.Errorf("pack get %d", code)
	}
	if code := f.do("POST", "/api/mind/pack", map[string]any{"dryRun": true}, nil); code != 400 {
		t.Errorf("pack without source %d", code)
	}
	// reindex, changes, digest
	var ri struct {
		Queued int `json:"queued"`
	}
	f.do("POST", "/api/mind/reindex", map[string]any{"path": "~/Documents/Work"}, &ri)
	if ri.Queued != 6 {
		t.Errorf("reindex %+v", ri)
	}
	var ch struct {
		Changes []mind.Change `json:"changes"`
	}
	f.do("GET", "/api/mind/changes?since=0", nil, &ch)
	if len(ch.Changes) < 7 {
		t.Errorf("changes %d", len(ch.Changes))
	}
	if dg := f.m.Digest(5); dg.Counts["file"] < 7 { // the gardener's digest is built in-process; no route (PLAN §3)
		t.Errorf("digest %+v", dg.Counts)
	}
	if code := f.do("GET", "/api/mind/nope", nil, nil); code != 404 {
		t.Errorf("unknown %d", code)
	}
	if code := f.do("PUT", "/api/mind/roots", nil, nil); code != 405 {
		t.Errorf("method %d", code)
	}
}

func TestMindAPIProposals(t *testing.T) {
	f := newMindFix(t)
	docs := filepath.Join(f.root, "Documents")
	var run struct {
		Added int `json:"added"`
	}
	f.do("POST", "/api/mind/proposals/run", nil, &run)
	var list struct {
		Proposals []mind.Proposal `json:"proposals"`
		Open      int             `json:"open"`
	}
	f.do("GET", "/api/mind/proposals", nil, &list)
	var ver, place *mind.Proposal
	for i, p := range list.Proposals {
		switch p.Kind {
		case "version":
			ver = &list.Proposals[i]
		case "place":
			place = &list.Proposals[i]
		}
	}
	if ver == nil || place == nil || list.Open != len(list.Proposals) {
		t.Fatalf("proposals %+v", list)
	}
	// accept place → real move with an undo entry
	var acc struct {
		OK       bool          `json:"ok"`
		Proposal mind.Proposal `json:"proposal"`
		Paths    []string      `json:"paths"`
		Result   string        `json:"result"`
	}
	if code := f.do("POST", "/api/mind/proposals/"+place.ID+"/accept", nil, &acc); code != 200 || !acc.OK {
		t.Fatalf("accept %d %+v", code, acc)
	}
	moved := filepath.Join(docs, "Work", "PYCH-12 Contract.pdf")
	if len(acc.Paths) != 1 || acc.Paths[0] != moved || !f.exists("Documents/Work/PYCH-12 Contract.pdf") {
		t.Fatalf("not moved %+v", acc)
	}
	var undo struct {
		Items []UndoEntry `json:"items"`
	}
	f.do("GET", "/api/undo", nil, &undo)
	if len(undo.Items) == 0 || !strings.HasPrefix(undo.Items[0].Label, "Move") {
		t.Fatalf("undo %+v", undo)
	}
	if code := f.do("POST", "/api/undo", nil, nil); code != 200 || !f.exists("Downloads/PYCH-12 Contract.pdf") {
		t.Error("undo of accepted move failed")
	}
	if code := f.do("POST", "/api/mind/proposals/"+place.ID+"/accept", nil, nil); code != 400 {
		t.Errorf("double accept %d", code)
	}
	// reject with never
	var rej struct {
		Proposal mind.Proposal `json:"proposal"`
	}
	if code := f.do("POST", "/api/mind/proposals/"+ver.ID+"/reject", map[string]any{"never": "folder"}, &rej); code != 200 || rej.Proposal.Status != "rejected" {
		t.Errorf("reject %d %+v", code, rej)
	}
	if code := f.do("POST", "/api/mind/proposals/p999/reject", nil, nil); code != 404 {
		t.Errorf("unknown %d", code)
	}
	var one mind.Proposal
	if code := f.do("GET", "/api/mind/proposals/"+ver.ID, nil, &one); code != 200 || one.ID != ver.ID {
		t.Errorf("get one %d", code)
	}
	// submit (agent)
	var added struct {
		Added []mind.Proposal `json:"added"`
		Error string          `json:"error"`
	}
	kick := filepath.Join(docs, "Work", "PYCH-12 Kickoff.txt")
	body := map[string]any{"createdBy": "claude", "proposals": []any{
		map[string]any{"kind": "link", "targets": []string{kick}, "entity": map[string]any{"name": "Examplecorp", "type": "customer"}}}}
	if code := f.do("POST", "/api/mind/proposals", body, &added); code != 200 || len(added.Added) != 1 || added.Added[0].CreatedBy != "claude" {
		t.Fatalf("submit %d %+v", code, added)
	}
	if code := f.do("POST", "/api/mind/proposals", map[string]any{"proposals": []any{map[string]any{"kind": "x"}}}, &added); code != 400 {
		t.Errorf("invalid submit %d", code)
	}
	if code := f.do("GET", "/api/mind/proposals?status=all&limit=2", nil, &list); code != 200 || len(list.Proposals) != 2 {
		t.Errorf("all/limit %d %d", code, len(list.Proposals))
	}
}

func TestMindAPIAgentsLimited(t *testing.T) {
	f := newMindFix(t)
	kick := filepath.Join(f.root, "Documents", "Work", "PYCH-12 Kickoff.txt")
	// default policy: level "local", local not allowed → nothing visible
	var ask struct {
		Results []mind.Result `json:"results"`
	}
	if code := f.mcp("POST", "/api/mind/ask", map[string]any{"q": "PYCH-12"}, &ask); code != 200 || len(ask.Results) != 0 {
		t.Errorf("agent saw results %d %+v", code, ask.Results)
	}
	for _, c := range []struct{ method, path string }{
		{"POST", "/api/mind/link"}, {"POST", "/api/mind/pin"}, {"POST", "/api/mind/rename"}, {"POST", "/api/mind/roots"},
		{"GET", "/api/mind/digest"}, {"POST", "/api/mind/recluster"},
	} {
		if code := f.mcp(c.method, c.path, map[string]any{"from": kick, "to": "x", "id": "x", "name": "y", "pinned": true}, nil); code != 403 {
			t.Errorf("%s %s by agent: %d", c.method, c.path, code)
		}
	}
	f.do("POST", "/api/mind/proposals/run", nil, nil)
	var list struct {
		Proposals []mind.Proposal `json:"proposals"`
	}
	f.do("GET", "/api/mind/proposals", nil, &list)
	if len(list.Proposals) == 0 {
		t.Fatal("no proposals")
	}
	if code := f.mcp("POST", "/api/mind/proposals/"+list.Proposals[0].ID+"/accept", nil, nil); code != 403 {
		t.Errorf("agent accept %d", code)
	}
}

func TestMindObservesStromOps(t *testing.T) {
	f := newMindFix(t)
	a := filepath.Join(f.root, "Documents", "Work", "PYCH-12 Plan.txt")
	b := filepath.Join(f.root, "Documents", "Work", "PYCH-12 Budget.txt")
	f.do("POST", "/api/open", map[string]any{"path": a}, nil)
	f.do("POST", "/api/open", map[string]any{"path": b}, nil)
	var rel mind.Related
	f.do("GET", "/api/mind/related?"+url.Values{"path": {a}}.Encode(), nil, &rel)
	if len(rel.CoUsed) != 1 || rel.CoUsed[0].Path != b {
		t.Errorf("co-used via /api/open: %+v", rel.CoUsed)
	}
	// a rename through the API keeps the node (NotifyChanged → rescan)
	var rn map[string]string
	f.do("POST", "/api/rename", map[string]any{"path": a, "newName": "PYCH-12 Plan final.txt"}, &rn)
	np := filepath.Join(f.root, "Documents", "Work", "PYCH-12 Plan final.txt")
	deadline := time.Now().Add(3 * time.Second)
	for {
		var node struct {
			Node mind.Node `json:"node"`
		}
		code := f.do("GET", "/api/mind/node?"+url.Values{"path": {np}}.Encode(), nil, &node)
		if code == 200 && node.Node.UseCount == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("renamed node not found with its history (%d %+v)", code, node.Node)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestRuleProposePlace(t *testing.T) {
	f := newMindFix(t)
	contract := filepath.Join(f.root, "Downloads", "PYCH-12 Contract.pdf")
	rule := map[string]any{"name": "iPhone Inbox", "folder": "~/Downloads",
		"conditions": []any{cond("ext", "is", "pdf")},
		"actions":    []any{map[string]any{"type": "propose-place"}}}
	var out ruleTestResp
	if code := f.do("POST", "/api/rules/test", map[string]any{"rule": rule}, &out); code != 200 {
		t.Fatalf("test %d %s", code, out.Error)
	}
	work := filepath.Join(f.root, "Documents", "Work")
	if len(out.Matches) != 1 || out.Matches[0].Actions[0].Type != "propose-place" || out.Matches[0].Actions[0].Target != work {
		t.Fatalf("dry run %+v", out)
	}
	for _, p := range f.m.Proposals("all", 0) {
		if p.CreatedBy == "rule" {
			t.Error("dry run added a proposal")
		}
	}
	bad := map[string]any{"name": "x", "folder": "~/Downloads", "conditions": []any{cond("ext", "is", "pdf")},
		"actions": []any{map[string]any{"type": "propose-place", "minConfidence": 2}}}
	if code := f.do("POST", "/api/rules/test", map[string]any{"rule": bad}, nil); code != 400 {
		t.Errorf("bad minConfidence %d", code)
	}
	// run: proposal only
	rules := f.saveRules(rule)
	if rules[0].Actions[0].MinConfidence != 0.9 {
		t.Errorf("default minConfidence %+v", rules[0].Actions[0])
	}
	f.do("POST", "/api/rules/run", map[string]any{"id": rules[0].ID}, nil)
	var place *mind.Proposal
	for _, p := range f.m.Proposals("open", 0) {
		if p.Kind == "place" {
			x := p
			place = &x
		}
	}
	if place == nil || place.Dest != work || !strings.HasPrefix(place.CreatedBy, "rule") || !f.exists("Downloads/PYCH-12 Contract.pdf") {
		t.Fatalf("proposal %+v", place)
	}
	// autoFile with a low bar: accepted and moved, undoable
	rule2 := map[string]any{"name": "Auto", "folder": "~/Downloads", "conditions": []any{cond("ext", "is", "pdf")},
		"actions": []any{map[string]any{"type": "propose-place", "autoFile": true, "minConfidence": 0.1}}}
	rules = f.saveRules(rule2)
	var res struct {
		Results []RuleResult `json:"results"`
	}
	f.do("POST", "/api/rules/run", map[string]any{"id": rules[0].ID}, &res)
	moved := filepath.Join(work, "PYCH-12 Contract.pdf")
	if !f.exists("Documents/Work/PYCH-12 Contract.pdf") || f.exists("Downloads/PYCH-12 Contract.pdf") {
		t.Fatalf("not auto-filed: %+v", res)
	}
	if p, _ := f.m.GetProposal(place.ID); p.Status != "accepted" {
		t.Errorf("proposal status %s", p.Status)
	}
	if len(res.Results) != 1 || res.Results[0].Target != moved {
		t.Errorf("rule results %+v", res.Results)
	}
	_ = contract
	_ = http.MethodGet
}

// recModels records which paths reach the model layer.
type recModels struct {
	mu    sync.Mutex
	paths []string
}

func (x *recModels) Embed(ctx context.Context, path string, texts []string) ([][]float32, string, error) {
	x.mu.Lock()
	x.paths = append(x.paths, "embed:"+path)
	x.mu.Unlock()
	return mind.Lexical{}.Embed(ctx, path, texts)
}
func (x *recModels) ExtractJSON(_ context.Context, path, task, _, _ string, _ map[string]any, _ any) error {
	x.mu.Lock()
	x.paths = append(x.paths, task+":"+path)
	x.mu.Unlock()
	return mind.ErrNoModel
}
func (x *recModels) Allowed(string) (bool, bool) { return true, false }

func TestMindMCPScope(t *testing.T) {
	f := newMindFix(t)
	for _, n := range []string{"plan", "budget", "risks"} {
		f.write("Downloads/SECRET-1 "+n+".txt", "secret merger "+n)
	}
	f.m.Scan()
	f.m.ProcessAll()
	f.m.Recluster()
	work := filepath.Join(f.root, "Documents", "Work")
	SetMCPPolicyFunc(func(a *API) MCPPolicy {
		return MCPPolicy{Roots: []string{filepath.Join(f.root, "Documents"), filepath.Join(f.root, "Downloads")},
			Level: func(p string) string {
				if pathWithin(p, work) {
					return PrivacyCloud
				}
				return PrivacyOff
			}}
	})
	defer SetMCPPolicyFunc(nil)

	// (b) entities / clusters / tree count only visible files
	var ents struct {
		Entities []mind.EntityInfo `json:"entities"`
	}
	f.mcp("GET", "/api/mind/entities", nil, &ents)
	byID := map[string]mind.EntityInfo{}
	for _, e := range ents.Entities {
		byID[e.ID] = e
	}
	if byID["e:project:pych-12"].Count != 4 {
		t.Errorf("agent count of PYCH-12 = %d, want 4 (the Downloads contract is hidden)", byID["e:project:pych-12"].Count)
	}
	if _, ok := byID["e:project:secret-1"]; ok {
		t.Error("entity with only hidden files shown to agents")
	}
	f.do("GET", "/api/mind/entities", nil, &ents)
	uiSecret := false
	for _, e := range ents.Entities {
		uiSecret = uiSecret || e.ID == "e:project:secret-1"
	}
	if !uiSecret {
		t.Fatal("UI must still see SECRET-1")
	}
	var cl struct {
		Clusters []mind.ClusterInfo `json:"clusters"`
	}
	f.do("GET", "/api/mind/clusters", nil, &cl)
	uiClusters := len(cl.Clusters)
	f.mcp("GET", "/api/mind/clusters", nil, &cl)
	for _, c := range cl.Clusters {
		if strings.Contains(c.Label, "SECRET") || has(c.Entities, "SECRET-1") || c.Size == 0 {
			t.Errorf("agent sees hidden cluster %+v", c)
		}
	}
	if len(cl.Clusters) >= uiClusters {
		t.Errorf("hidden-only cluster not omitted (%d vs %d)", len(cl.Clusters), uiClusters)
	}
	// the meaning tree is for the user only (P1: not an agent route)
	if code := f.mcp("GET", "/api/mind/tree", nil, nil); code != 403 {
		t.Errorf("agent tree %d", code)
	}
	if code := f.mcp("GET", "/api/mind/tree?id=e:project:secret-1", nil, nil); code != 403 {
		t.Errorf("hidden subtree %d", code)
	}
	if code := f.mcp("GET", "/api/mind/entity?name=SECRET-1", nil, nil); code != 404 {
		t.Errorf("hidden entity page %d", code)
	}

	// (c) ask searches only visible files; no hidden path reaches a model
	// (the user's own passage indexing (§20.2) must be finished first: it
	// legitimately embeds every non-off file). The background indexer may
	// have taken a file off the queue just before the drain and index it a
	// moment later, so wait until the hidden files' passages are stored.
	f.drainPassages()
	for _, n := range []string{"plan", "budget", "risks"} {
		p := filepath.Join(f.root, "Downloads", "SECRET-1 "+n+".txt")
		for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			if _, err := f.m.PassageAt(p, 0, "", ""); err == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("passages of %s were never indexed", p)
			}
		}
	}
	rec := &recModels{}
	f.m.SetModels(rec)
	var ask struct {
		Results []mind.Result `json:"results"`
	}
	if code := f.mcp("POST", "/api/mind/ask", map[string]any{"q": "secret merger plan"}, &ask); code != 200 || len(ask.Results) != 0 {
		t.Errorf("agent ask found hidden files: %d %+v", code, ask.Results)
	}
	f.mcp("POST", "/api/mind/ask", map[string]any{"q": "PYCH-12 contract"}, &ask)
	for _, r := range ask.Results {
		if !strings.HasPrefix(r.Path, work) {
			t.Errorf("agent result outside scope: %s", r.Path)
		}
	}
	rec.mu.Lock()
	for _, p := range rec.paths {
		if strings.Contains(p, "Downloads") {
			t.Errorf("hidden path reached a model: %s", p)
		}
	}
	rec.mu.Unlock()
	f.m.SetModels(mind.Lexical{})

	// (a) reading a pack that contains hidden files is refused
	var pk mind.PackResult
	f.do("POST", "/api/mind/pack", map[string]any{"entity": "PYCH-12", "name": "Full"}, &pk)
	if pk.Files != 5 {
		t.Fatalf("UI pack %+v", pk)
	}
	full := filepath.Base(pk.Path)
	if code := f.mcp("GET", "/api/mind/pack?"+url.Values{"name": {full}}.Encode(), nil, nil); code != 404 {
		t.Errorf("agent read a pack with hidden files: %d (a hidden pack answers like a missing one)", code)
	}
	f.do("POST", "/api/mind/pack", map[string]any{"paths": []string{filepath.Join(work, "Offer v2.txt")}, "name": "Visible"}, &pk)
	var md struct {
		Markdown string `json:"markdown"`
	}
	if code := f.mcp("GET", "/api/mind/pack?"+url.Values{"name": {filepath.Base(pk.Path)}}.Encode(), nil, &md); code != 200 || !strings.Contains(md.Markdown, "Offer v2.txt") {
		t.Errorf("agent pack read %d", code)
	}

	// (d) agent pack: only visible files; folder outside scope → text without path
	var apk map[string]any
	if code := f.mcp("POST", "/api/mind/pack", map[string]any{"entity": "PYCH-12", "name": "Agent"}, &apk); code != 200 {
		t.Fatalf("agent pack %d %v", code, apk)
	}
	if _, ok := apk["path"]; ok {
		t.Errorf("path returned for an out-of-scope pack folder: %v", apk["path"])
	}
	if apk["files"].(float64) != 4 || strings.Contains(apk["markdown"].(string), "Contract") || !strings.Contains(apk["markdown"].(string), "# Context: Agent") {
		t.Errorf("agent pack content %v", apk)
	}
}

func has(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Undo of a graph-only accept: the user can undo once, agents never.
func TestMindAPIUndoAccept(t *testing.T) {
	f := newMindFix(t)
	kick := filepath.Join(f.root, "Documents", "Work", "PYCH-12 Kickoff.txt")
	var add struct {
		Added []mind.Proposal `json:"added"`
	}
	body := map[string]any{"proposals": []map[string]any{{"kind": "link", "targets": []string{kick}, "entity": map[string]any{"name": "Examplecorp", "type": "customer"}}}}
	if code := f.do("POST", "/api/mind/proposals", body, &add); code != 200 || len(add.Added) != 1 {
		t.Fatalf("propose %d %+v", code, add)
	}
	id := add.Added[0].ID
	var acc struct {
		OK       bool          `json:"ok"`
		Proposal mind.Proposal `json:"proposal"`
	}
	if code := f.do("POST", "/api/mind/proposals/"+id+"/accept", nil, &acc); code != 200 || acc.Proposal.Undo == nil {
		t.Fatalf("accept %d %+v", code, acc)
	}
	var ents struct {
		Entities []mind.EntityInfo `json:"entities"`
	}
	if f.do("GET", "/api/mind/entities?q=Examplecorp", nil, &ents); len(ents.Entities) != 1 {
		t.Fatalf("entity after accept: %+v", ents)
	}
	if code := f.mcp("POST", "/api/mind/proposals/"+id+"/undo", nil, nil); code != 403 {
		t.Errorf("agent undo %d", code)
	}
	var und struct {
		OK       bool          `json:"ok"`
		Proposal mind.Proposal `json:"proposal"`
	}
	if code := f.do("POST", "/api/mind/proposals/"+id+"/undo", nil, &und); code != 200 || und.Proposal.Undo == nil || und.Proposal.Undo.Undone == 0 {
		t.Fatalf("undo %d %+v", code, und)
	}
	ents.Entities = nil
	f.do("GET", "/api/mind/entities?q=Examplecorp", nil, &ents)
	for _, e := range ents.Entities {
		if e.Name == "Examplecorp" {
			t.Errorf("entity left after undo: %+v", e)
		}
	}
	if code := f.do("POST", "/api/mind/proposals/"+id+"/undo", nil, nil); code != 400 {
		t.Errorf("second undo %d", code)
	}
}

// TestRuleAutoFileUndoNotRedone: a file a rule's propose-place auto-filed
// and that ⌘Z (the move's own undo entry) put back is not filed again by the
// same rule: Strom Mind does not add a place proposal equal to the one that
// was accepted, so the rule finds no suggestion for it.
func TestRuleAutoFileUndoNotRedone(t *testing.T) {
	f := newMindFix(t)
	rules := f.saveRules(map[string]any{"name": "Auto", "folder": "~/Downloads", "conditions": []any{cond("ext", "is", "pdf")},
		"actions": []any{map[string]any{"type": "propose-place", "autoFile": true, "minConfidence": 0.1}}})
	e := f.api.rulesEngine()
	if out := e.runRule(rules[0], runAuto); out.processed != 1 || !f.exists("Documents/Work/PYCH-12 Contract.pdf") {
		t.Fatalf("not auto-filed: %+v", out)
	}
	if code := f.do("POST", "/api/undo", nil, nil); code != 200 || !f.exists("Downloads/PYCH-12 Contract.pdf") {
		t.Fatalf("undo %d", code)
	}
	e.mu.Lock()
	e.guard = map[string]time.Time{}
	e.mu.Unlock()
	if out := e.runRule(rules[0], runAuto); out.processed != 0 || !f.exists("Downloads/PYCH-12 Contract.pdf") {
		t.Fatalf("restored file filed again: %+v", out)
	}
}
