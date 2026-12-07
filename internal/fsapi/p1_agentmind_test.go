package fsapi

// What Strom Mind proposals, packs and entities show to agents: the canary
// fixture (p1_canary_test.go) driven through paths the route drivers do not
// take on their own.

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"strom/internal/mind"
)

// agentProposals is the agent's GET /api/mind/proposals?status=all.
func agentProposals(t *testing.T, a *p1Agent) []mind.Proposal {
	t.Helper()
	var out struct {
		Proposals []mind.Proposal `json:"proposals"`
	}
	code, b := a.do("GET", "/api/mind/proposals", p1q("status", "all", "limit", "500"), nil)
	if code != 200 || json.Unmarshal(b, &out) != nil {
		t.Fatalf("agent proposal list: %d %s", code, b)
	}
	return out.Proposals
}

// A link to a cluster with visible and hidden members names the cluster by
// the label the agent sees everywhere else, before and after the user
// accepts it, and the undo snapshot of the accept stays with the user.
func TestP1AgentProposalLinkToMixedCluster(t *testing.T) {
	f := newCanaryFix(t)
	a := &p1Agent{t: t, f: f}
	var cls struct {
		Clusters []mind.ClusterInfo `json:"clusters"`
	}
	a.do("GET", "/api/mind/clusters", nil, nil)
	f.mcp("GET", "/api/mind/clusters", nil, &cls)
	label := ""
	for _, c := range cls.Clusters {
		if c.ID == f.mixedCluster {
			label = c.Label
		}
	}
	if label == "" {
		t.Fatalf("the agent does not see the mixed cluster %s: %+v", f.mixedCluster, cls)
	}
	code, b := a.do("POST", "/api/mind/proposals", nil, map[string]any{"createdBy": "agent:canary-client", "proposals": []any{
		map[string]any{"kind": "link", "targets": []string{f.sh("Project Alpha/Budget PRJ-4711 alpha.txt")}, "to": f.mixedCluster},
	}})
	var added struct {
		Added []struct{ ID, Title string } `json:"added"`
	}
	if code != 200 || json.Unmarshal(b, &added) != nil || len(added.Added) != 1 {
		t.Fatalf("agent link proposal: %d %s", code, b)
	}
	id := added.Added[0].ID
	if want := "Link “Budget PRJ-4711 alpha.txt” to " + label; added.Added[0].Title != want {
		t.Errorf("title of the new proposal = %q, want %q", added.Added[0].Title, want)
	}
	// the gardener (a model that read Local folders) words its own proposals
	var gp struct {
		Added []mind.Proposal `json:"added"`
	}
	if c := f.do("POST", "/api/mind/proposals", map[string]any{"createdBy": "gardener", "proposals": []any{
		map[string]any{"kind": "link", "targets": []string{f.sh("Project Alpha/Minutes PRJ-4711 alpha.txt")}, "to": f.mixedCluster,
			"title": "Link to the " + canary + " work", "detail": "Like the " + canary + " invoices", "evidence": []string{canary + " report 1.txt is about it"}},
		map[string]any{"kind": "cluster", "targets": []string{f.sh("Project Alpha/Scope PRJ-4711 alpha.txt"), f.visFile}, "label": canary + " scope",
			"title": "Group as " + canary + " scope"},
	}}, &gp); c != 200 || len(gp.Added) != 2 {
		t.Fatalf("gardener proposals: %d %+v", c, gp)
	}
	if c := f.do("POST", "/api/mind/proposals/"+id+"/accept", map[string]any{}, nil); c != 200 {
		t.Fatalf("accept: %d", c)
	}
	code, b = a.do("GET", "/api/mind/proposals/"+id, nil, nil)
	var one mind.Proposal
	if code != 200 || json.Unmarshal(b, &one) != nil {
		t.Fatalf("agent GET proposal: %d %s", code, b)
	}
	if one.Undo != nil || one.Status != mind.StatusAccepted || !strings.HasSuffix(one.Result, " to "+label) || !strings.HasSuffix(one.Title, " to "+label) {
		t.Errorf("accepted proposal as the agent sees it: %s", b)
	}
	seen := 0
	for _, p := range agentProposals(t, a) {
		if p.Undo != nil || p.Features != nil || p.Sig != "" {
			t.Errorf("internal fields given to the agent: %+v", p)
		}
		switch p.ID {
		case id:
			seen++
		case gp.Added[0].ID:
			seen++
			if p.Detail != "" || len(p.Evidence) != 0 || p.Title != "Link “Minutes PRJ-4711 alpha.txt” to "+label {
				t.Errorf("gardener link as the agent sees it: %+v", p)
			}
		case gp.Added[1].ID:
			seen++
			if p.Label == "" || !strings.Contains(p.Title, p.Label) {
				t.Errorf("gardener cluster as the agent sees it: %+v", p)
			}
		}
	}
	if seen != 3 {
		t.Errorf("the agent sees %d of the 3 proposals about visible files", seen)
	}
	a.noLeaks()
}

// The evidence of a rule-made link names related files the agent can see,
// never the ones it cannot.
func TestP1AgentLinkEvidenceNamesVisibleFilesOnly(t *testing.T) {
	f := newCanaryFix(t)
	a := &p1Agent{t: t, f: f}
	q := f.write("Documents/Shared/Inbox/Quarterly figures.txt", "quarterly figures")
	f.m.Scan()
	f.m.ProcessAll()
	// two hidden invoices and two visible files, all about PRJ-4711
	for _, to := range []string{f.hiddenFiles[0], f.hiddenFiles[3], f.sh("Project Alpha/Budget PRJ-4711 alpha.txt"), f.sh("Project Alpha/Minutes PRJ-4711 alpha.txt")} {
		if c := f.do("POST", "/api/mind/link", map[string]any{"from": q, "to": to}, nil); c != 200 {
			t.Fatalf("link %s: %d", to, c)
		}
	}
	f.m.GenerateProposals()
	var uiAll struct {
		Proposals []mind.Proposal `json:"proposals"`
	}
	f.do("GET", "/api/mind/proposals?status=all&limit=500", nil, &uiAll)
	id := ""
	for _, p := range uiAll.Proposals {
		if p.Kind == mind.PropLink && p.CreatedBy == "rules" && len(p.Paths) == 1 && p.Paths[0] == q && p.To == "e:project:prj-4711" {
			id = p.ID
			if !strings.Contains(strings.ToLower(strings.Join(p.Evidence, " ")), strings.ToLower(canary)) {
				t.Fatalf("the user's evidence does not name the hidden files, the test proves nothing: %+v", p)
			}
		}
	}
	if id == "" {
		t.Fatalf("no rule-made link proposal for %s: %+v", q, uiAll.Proposals)
	}
	found := false
	for _, p := range agentProposals(t, a) {
		if p.ID == id {
			found = true
			ev := strings.Join(p.Evidence, "\n")
			if len(p.Evidence) != 2 || !strings.Contains(ev, "Budget PRJ-4711 alpha.txt") || !strings.Contains(ev, "Minutes PRJ-4711 alpha.txt") {
				t.Errorf("evidence the agent sees: %q", p.Evidence)
			}
		}
	}
	if !found {
		t.Fatal("the agent does not see the link proposal of a visible file")
	}
	if code, b := a.do("GET", "/api/mind/proposals/"+id, nil, nil); code != 200 || !strings.Contains(string(b), "Budget PRJ-4711 alpha.txt") {
		t.Errorf("agent GET proposal: %d %s", code, b)
	}
	a.noLeaks()
}

// A pack that lists no file at all (made from a folder) is not shown to
// agents: its name and purpose come from what the user selected, which may
// be a folder agents may not see.
func TestP1AgentEmptyPackIsHidden(t *testing.T) {
	f := newCanaryFix(t)
	a := &p1Agent{t: t, f: f}
	var pk mind.PackResult
	if c := f.do("POST", "/api/mind/pack", map[string]any{"paths": []string{filepath.Join(f.home, "Documents", "Off", canary+" notes")}, "name": canary + " notes"}, &pk); c != 200 || pk.Path == "" || pk.Files != 0 {
		t.Fatalf("user pack of a folder: %d %+v", c, pk)
	}
	empty := filepath.Base(pk.Path)
	var sc struct {
		Packs []string `json:"packs"`
	}
	_, b := a.do("GET", "/api/mcp/scope", nil, nil)
	json.Unmarshal(b, &sc)
	for _, n := range sc.Packs {
		if n == empty {
			t.Errorf("the empty pack is in the agent's scope: %v", sc.Packs)
		}
	}
	if c, _ := a.do("GET", "/api/mind/pack", p1q("name", empty), nil); c == 200 {
		t.Error("the agent reads the empty pack")
	}
	s := newP1Session(t, a)
	list := string(s.call("resources/list", nil))
	s.call("resources/read", map[string]any{"uri": "strom://pack/" + url.PathEscape(empty)})
	if !strings.Contains(list, url.PathEscape(f.visiblePack)) {
		t.Errorf("resources/list lost the visible pack: %s", list)
	}
	a.noLeaks()
}

// An entity renamed by the user keeps its old name as an alias, which may
// come from hidden files. An agent can neither find the entity by part of
// that name nor address it by it: the answer is the one for a name that
// does not exist.
func TestP1AgentCannotProbeEntityAliases(t *testing.T) {
	f := newCanaryFix(t)
	a := &p1Agent{t: t, f: f}
	old := f.hiddenEntity // made from the Off customer folder only
	var ents struct {
		Entities []mind.EntityInfo `json:"entities"`
	}
	f.do("GET", "/api/mind/entities?q="+url.QueryEscape(old), nil, &ents)
	if len(ents.Entities) != 1 {
		t.Fatalf("user view of %q: %+v", old, ents)
	}
	id := ents.Entities[0].ID
	if c := f.do("POST", "/api/mind/link", map[string]any{"from": f.visFile, "to": id}, nil); c != 200 {
		t.Fatalf("link: %d", c)
	}
	if c := f.do("POST", "/api/mind/rename", map[string]any{"id": id, "name": "Client A"}, nil); c != 200 {
		t.Fatalf("rename: %d", c)
	}
	sees := func(q string) bool {
		var out struct {
			Entities []mind.EntityInfo `json:"entities"`
		}
		_, b := a.do("GET", "/api/mind/entities", p1q("q", q), nil)
		json.Unmarshal(b, &out)
		return len(out.Entities) == 1 && out.Entities[0].Name == "Client A"
	}
	if !sees("client") {
		t.Fatal("the agent does not find the entity by its name")
	}
	for _, q := range []string{old[:3], old[2:7], strings.ToLower(old)} {
		if sees(q) {
			t.Errorf("the agent finds the entity by %q, part of an alias", q)
		}
	}
	same := func(what, path string, alias, unknown url.Values, body func(string) any) {
		t.Helper()
		var ca, cu int
		if body != nil {
			ca, _ = a.do("POST", path, nil, body(old))
			cu, _ = a.do("POST", path, nil, body("Nosuch Example Ltd"))
		} else {
			ca, _ = a.do("GET", path, alias, nil)
			cu, _ = a.do("GET", path, unknown, nil)
		}
		if ca != cu {
			t.Errorf("%s: alias answers %d, an unknown name %d", what, ca, cu)
		}
	}
	same("entity page", "/api/mind/entity", p1q("name", old), p1q("name", "Nosuch Example Ltd"), nil)
	same("list", "/api/mind/list", p1q("name", old), p1q("name", "Nosuch Example Ltd"), nil)
	same("why in context", "/api/mind/why", p1q("path", f.visFile, "context", old), p1q("path", f.visFile, "context", "Nosuch Example Ltd"), nil)
	same("link proposal", "/api/mind/proposals", nil, nil, func(to string) any {
		return map[string]any{"createdBy": "agent:x", "proposals": []any{map[string]any{"kind": "link", "targets": []string{f.sh("Project Alpha/Scope PRJ-4711 alpha.txt")}, "to": to}}}
	})
	same("pack of an entity", "/api/mind/pack", nil, nil, func(e string) any { return map[string]any{"entity": e} })
	var ask struct {
		Results []json.RawMessage `json:"results"`
	}
	_, b := a.do("POST", "/api/mind/ask", nil, map[string]any{"q": old})
	json.Unmarshal(b, &ask)
	if len(ask.Results) != 0 {
		t.Errorf("ask by an alias finds the entity's files: %s", b)
	}
	if code, b := a.do("GET", "/api/mind/entity", p1q("name", "Client A"), nil); code != 200 || !strings.Contains(string(b), "Plan PRJ-4711") {
		t.Errorf("entity page by name: %d %s", code, b)
	}
	a.noLeaks() // the entity's id does not spell the old name either
}

// renameHiddenEntity links a visible file to the entity made from the Off
// customer folder only and renames it "Client A" (as the user). It returns
// the engine id, which spells the old name.
func renameHiddenEntity(t *testing.T, f *canaryFix) string {
	t.Helper()
	var ents struct {
		Entities []mind.EntityInfo `json:"entities"`
	}
	f.do("GET", "/api/mind/entities?q="+url.QueryEscape(f.hiddenEntity), nil, &ents)
	if len(ents.Entities) != 1 || !strings.Contains(ents.Entities[0].ID, strings.ToLower(canary)) {
		t.Fatalf("user view of %q: %+v", f.hiddenEntity, ents)
	}
	id := ents.Entities[0].ID
	if c := f.do("POST", "/api/mind/link", map[string]any{"from": f.visFile, "to": id}, nil); c != 200 {
		t.Fatalf("link: %d", c)
	}
	if c := f.do("POST", "/api/mind/rename", map[string]any{"id": id, "name": "Client A"}, nil); c != 200 {
		t.Fatalf("rename: %d", c)
	}
	return id
}

// An entity's engine id is made from its first name and stays when the user
// renames it. Agents know the renamed entity by an id made from the name
// they see, in every answer (HTTP and MCP), and can use that id wherever an
// entity is named; the engine id is answered like an id that does not exist.
func TestP1AgentEntityIDFollowsTheName(t *testing.T) {
	f := newCanaryFix(t)
	a := &p1Agent{t: t, f: f}
	engine := renameHiddenEntity(t, f)
	const agentID = "e:customer:client-a"
	var ents struct {
		Entities []mind.EntityInfo `json:"entities"`
	}
	_, b := a.do("GET", "/api/mind/entities", p1q("q", "client"), nil)
	json.Unmarshal(b, &ents)
	if len(ents.Entities) != 1 || ents.Entities[0].ID != agentID || ents.Entities[0].Name != "Client A" {
		t.Fatalf("the agent's entity list: %s", b)
	}
	// the agent id works wherever an agent names an entity
	ok := func(what string, code int, b []byte) {
		t.Helper()
		if code != 200 {
			t.Errorf("%s by the agent id: %d %s", what, code, b)
		}
	}
	code, b := a.do("GET", "/api/mind/entity", p1q("id", agentID), nil)
	ok("entity page", code, b)
	if !strings.Contains(string(b), `"mind:`+agentID+`"`) {
		t.Errorf("the entity page's listing path does not use the agent id: %s", b)
	}
	code, b = a.do("GET", "/api/mind/list", p1q("id", agentID), nil)
	ok("list", code, b)
	code, b = a.do("GET", "/api/mind/node", p1q("id", agentID), nil)
	ok("node", code, b)
	code, b = a.do("GET", "/api/mind/node", p1q("path", f.visFile), nil)
	if code != 200 || !strings.Contains(string(b), agentID) {
		t.Errorf("the file's node does not name the entity by the agent id: %d %s", code, b)
	}
	code, b = a.do("GET", "/api/mind/why", p1q("path", f.visFile, "context", agentID), nil)
	ok("why in context", code, b)
	code, b = a.do("POST", "/api/mind/passages", nil, map[string]any{"question": "budget plan", "scope": map[string]any{"kind": "entity", "value": agentID}})
	ok("passages scope", code, b)
	code, b = a.do("POST", "/api/mind/proposals", nil, map[string]any{"createdBy": "agent:canary-client", "proposals": []any{
		map[string]any{"kind": "link", "targets": []string{f.sh("Project Alpha/Scope PRJ-4711 alpha.txt")}, "to": agentID},
	}})
	ok("link proposal", code, b)
	var added struct {
		Added []struct{ ID string } `json:"added"`
	}
	json.Unmarshal(b, &added)
	if len(added.Added) == 1 {
		var p mind.Proposal
		if f.do("GET", "/api/mind/proposals/"+added.Added[0].ID, nil, &p); p.To != engine {
			t.Errorf("the stored proposal points at %q, not the engine id %q", p.To, engine)
		}
		code, b = a.do("GET", "/api/mind/proposals/"+added.Added[0].ID, nil, nil)
		if code != 200 || !strings.Contains(string(b), `"to":"`+agentID+`"`) {
			t.Errorf("the agent's copy of its proposal: %d %s", code, b)
		}
	}
	code, b = a.do("POST", "/api/mind/pack", nil, map[string]any{"entity": agentID})
	ok("pack of an entity", code, b)
	// the engine id is answered like an id that does not exist
	const unknown = "e:customer:nosuch-example-ltd"
	same := func(what, method, path string, q func(string) url.Values, body func(string) any) {
		t.Helper()
		var qe, qu url.Values
		var be, bu any
		if q != nil {
			qe, qu = q(engine), q(unknown)
		}
		if body != nil {
			be, bu = body(engine), body(unknown)
		}
		ce, _ := a.do(method, path, qe, be)
		cu, _ := a.do(method, path, qu, bu)
		if ce != cu || ce == 200 {
			t.Errorf("%s: the engine id answers %d, an unknown id %d", what, ce, cu)
		}
	}
	same("entity page", "GET", "/api/mind/entity", func(id string) url.Values { return p1q("id", id) }, nil)
	same("list", "GET", "/api/mind/list", func(id string) url.Values { return p1q("id", id) }, nil)
	same("node", "GET", "/api/mind/node", func(id string) url.Values { return p1q("id", id) }, nil)
	same("why in context", "GET", "/api/mind/why", func(id string) url.Values { return p1q("path", f.visFile, "context", id) }, nil)
	same("passages scope", "POST", "/api/mind/passages", nil, func(id string) any {
		return map[string]any{"question": "budget plan", "scope": map[string]any{"kind": "entity", "value": id}}
	})
	same("link proposal", "POST", "/api/mind/proposals", nil, func(id string) any {
		return map[string]any{"createdBy": "agent:x", "proposals": []any{map[string]any{"kind": "link", "targets": []string{f.sh("Project Alpha/Minutes PRJ-4711 alpha.txt")}, "to": id}}}
	})
	same("pack of an entity", "POST", "/api/mind/pack", nil, func(id string) any { return map[string]any{"entity": id} })
	// an answer that repeats the request gives the engine id back as sent:
	// with the agent id written into it, it would tell whose id it is
	for _, body := range []map[string]any{{"q": engine}, {"q": "what is " + engine + "?"}} {
		_, b = a.do("POST", "/api/mind/ask", nil, body)
		if strings.Contains(string(b), agentID) || !strings.Contains(string(b), engine) {
			t.Errorf("ask %v: %s", body, b)
		}
	}
	_, b = a.do("POST", "/api/mind/passages", nil, map[string]any{"question": engine})
	if strings.Contains(string(b), agentID) || !strings.Contains(string(b), `"question":"`+engine+`"`) {
		t.Errorf("passages for the engine id: %s", b)
	}
	// nor does an engine id sent along keep the entity's own id from being
	// written as the agent's
	_, b = a.do("POST", "/api/mind/ask", nil, map[string]any{"q": "client a", "note": engine})
	if !strings.Contains(string(b), agentID) || strings.Contains(string(b), engine) {
		t.Errorf("ask with the engine id sent along: %s", b)
	}
	// the MCP tools relay the same answers
	s := newP1Session(t, a)
	line := string(s.call("tools/call", map[string]any{"name": "strom_entities", "arguments": map[string]any{"query": "client"}}))
	if !strings.Contains(line, agentID) {
		t.Errorf("strom_entities does not give the agent id: %s", line)
	}
	s.call("resources/read", map[string]any{"uri": "strom://entity/" + url.PathEscape("Client A")})
	line = string(s.call("tools/call", map[string]any{"name": "strom_entity", "arguments": map[string]any{"name": agentID}}))
	if !strings.Contains(line, "Plan PRJ-4711") {
		t.Errorf("strom_entity by the agent id: %s", line)
	}
	a.noLeaks()
}

// Proposals made from what agents cannot see are not listed to them, nor
// counted: a rule-made link that only hidden files support (its confidence
// counts them) and a new file name or entity the gardener wrote (it reads
// Local folders).
func TestP1AgentProposalsMadeFromHiddenFiles(t *testing.T) {
	f := newCanaryFix(t)
	a := &p1Agent{t: t, f: f}
	q := f.write("Documents/Shared/Inbox/Quarterly figures.txt", "quarterly figures")
	f.m.Scan()
	f.m.ProcessAll()
	for _, to := range []string{f.hiddenFiles[0], f.hiddenFiles[3], f.sh("Project Alpha/" + visMarker + " notes 1.txt")} {
		if c := f.do("POST", "/api/mind/link", map[string]any{"from": q, "to": to}, nil); c != 200 {
			t.Fatalf("link %s: %d", to, c)
		}
	}
	f.m.GenerateProposals()
	var gp struct {
		Added []mind.Proposal `json:"added"`
	}
	if c := f.do("POST", "/api/mind/proposals", map[string]any{"createdBy": "gardener", "proposals": []any{
		map[string]any{"kind": "name", "targets": []string{f.sh("Project Alpha/Budget PRJ-4711 alpha.txt")}, "newName": "Budget " + canary + ".txt"},
		map[string]any{"kind": "entity", "targets": []string{f.sh("Project Alpha/Minutes PRJ-4711 alpha.txt")}, "entity": map[string]any{"name": canary + " Board", "type": "topic"}},
	}}, &gp); c != 200 || len(gp.Added) != 2 {
		t.Fatalf("gardener proposals: %d %+v", c, gp)
	}
	var ui struct {
		Proposals []mind.Proposal `json:"proposals"`
	}
	f.do("GET", "/api/mind/proposals?status=open&limit=500", nil, &ui)
	hidden := map[string]bool{gp.Added[0].ID: true, gp.Added[1].ID: true}
	for _, p := range ui.Proposals {
		if p.Kind == mind.PropLink && p.CreatedBy == "rules" && len(p.Paths) == 1 && p.Paths[0] == q && p.To == "e:project:prj-4711" {
			hidden[p.ID] = true
		}
	}
	if len(hidden) != 3 {
		t.Fatalf("the user does not see the rule-made link of %s: %+v", q, ui.Proposals)
	}
	var list struct {
		Proposals []mind.Proposal `json:"proposals"`
		Open      int             `json:"open"`
	}
	_, b := a.do("GET", "/api/mind/proposals", p1q("status", "open", "limit", "500"), nil)
	if err := json.Unmarshal(b, &list); err != nil {
		t.Fatal(err)
	}
	for _, p := range list.Proposals {
		if hidden[p.ID] {
			t.Errorf("the agent sees %s %s: %+v", p.CreatedBy, p.Kind, p)
		}
	}
	if list.Open != len(list.Proposals) {
		t.Errorf("the agent's open count %d counts proposals it is not shown (%d listed)", list.Open, len(list.Proposals))
	}
	for id := range hidden {
		if c, _ := a.do("GET", "/api/mind/proposals/"+id, nil, nil); c != 404 {
			t.Errorf("agent GET proposal %s: %d", id, c)
		}
	}
	a.noLeaks()
}
