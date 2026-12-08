package mind

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// sharedOnly is the agent's view in these tests: Documents/Shared and below.
func (f *fix) sharedOnly() Visible {
	shared := filepath.Join(f.docs, "Shared")
	return func(p string) bool { return p == shared || strings.HasPrefix(p, shared+string(filepath.Separator)) }
}

// mixedCluster makes cluster c:900 with a machine label taken from a hidden
// file and one visible and one hidden member.
func (f *fix) mixedCluster(visible, hidden string) {
	f.locked(func(g *Graph) {
		g.put(&Node{ID: "c:900", Kind: KindCluster, Name: "Hiddenword group", Label: "Hiddenword group", Created: 1})
		for _, p := range []string{visible, hidden} {
			g.setEdge(EdgeBelongs, g.byPathNode(p).ID, "c:900", 1, SrcInferred, 1)
		}
	})
}

func TestAgentProposalNamesClustersByVisibleMembers(t *testing.T) {
	f := newFix(t)
	a := f.write("Documents/Shared/Alpha plan.txt", "plan", 0)
	b := f.write("Documents/Shared/Alpha budget.txt", "budget", 0)
	h := f.write("Documents/Hidden/Hiddenword memo.txt", "memo", 0)
	f.index()
	f.mixedCluster(a, h)
	vis := f.sharedOnly()
	added, err := f.m.AddProposals([]Proposal{{Kind: PropLink, Targets: []string{b}, To: "c:900"}}, "agent:test")
	if err != nil || len(added) != 1 {
		t.Fatalf("agent link: %v %+v", err, added)
	}
	ap, ok := f.m.AgentProposal(added[0], vis)
	label, _ := f.m.AgentLabel("c:900", vis)
	if !ok || label == "" || strings.Contains(label, "Hiddenword") || ap.Title != "Link “Alpha budget.txt” to "+label {
		t.Fatalf("new proposal for the agent: %v %q (label %q)", ok, ap.Title, label)
	}
	f.accept(added[0].ID)
	p, _ := f.m.GetProposal(added[0].ID)
	if p.Undo == nil || !strings.Contains(p.Result, "Hiddenword") {
		t.Fatalf("the user's view changed: %+v", p)
	}
	ap, ok = f.m.AgentProposal(p, vis)
	label, _ = f.m.AgentLabel("c:900", vis)
	if !ok || ap.Undo != nil || ap.Verify != nil || ap.Features != nil || ap.Sig != "" ||
		ap.Result != "Linked 1 file(s) to "+label || strings.Contains(ap.Title+ap.Result, "Hiddenword") {
		t.Fatalf("accepted proposal for the agent: %+v (label %q)", ap, label)
	}
	// a user label is not shown while a member is hidden, either
	if _, err := f.m.Rename("c:900", "Hiddenword team"); err != nil {
		t.Fatal(err)
	}
	ap, _ = f.m.AgentProposal(p, vis)
	if strings.Contains(ap.Title+ap.Result, "Hiddenword") {
		t.Fatalf("user label given to the agent: %+v", ap)
	}
	// with every member visible, the label is the cluster's own
	ap, _ = f.m.AgentProposal(p, func(string) bool { return true })
	if !strings.HasSuffix(ap.Title, " to Hiddenword team") {
		t.Fatalf("title with every member visible: %q", ap.Title)
	}
}

func TestAgentProposalLeavesOutTextOthersWrote(t *testing.T) {
	f := newFix(t)
	a := f.write("Documents/Shared/Alpha plan.txt", "plan", 0)
	b := f.write("Documents/Shared/Alpha budget.txt", "budget", 0)
	h := f.write("Documents/Hidden/Hiddenword memo.txt", "memo", 0)
	f.index()
	f.mixedCluster(a, h)
	vis := f.sharedOnly()
	words := Proposal{Title: "Hiddenword title", Detail: "Hiddenword detail", Evidence: []string{"Hiddenword evidence"}}
	link, clus := words, words
	link.Kind, link.Targets, link.To = PropLink, []string{b}, "c:900"
	clus.Kind, clus.Targets, clus.Label = PropCluster, []string{a, b}, "Hiddenword set"
	for _, by := range []string{"gardener", "model:test", "user"} {
		added, err := f.m.AddProposals([]Proposal{link, clus}, by)
		if err != nil || len(added) != 2 {
			t.Fatalf("%s: %v %+v", by, err, added)
		}
		for _, p := range added {
			ap, ok := f.m.AgentProposal(p, vis)
			if !ok || ap.Detail != "" || len(ap.Evidence) != 0 || ap.Title == "" ||
				strings.Contains(ap.Title+ap.Label, "Hiddenword") || (p.Kind == PropCluster && ap.Label == "") {
				t.Errorf("%s %s for the agent: %v %+v", by, p.Kind, ok, ap)
			}
		}
		for _, p := range added {
			f.m.Reject(p.ID, RejectOptions{})
		}
		f.m.mu.Lock()
		f.m.rejected = map[string]int64{}
		f.m.stats = map[string]*Stat{}
		f.m.mu.Unlock()
	}
	// an agent's own words stay (they cannot come from hidden files)
	link.Detail, link.Evidence = "visible detail", []string{"visible evidence"}
	added, err := f.m.AddProposals([]Proposal{link}, "agent:test")
	if err != nil || len(added) != 1 {
		t.Fatalf("agent: %v %+v", err, added)
	}
	if ap, _ := f.m.AgentProposal(added[0], vis); ap.Detail != "visible detail" || len(ap.Evidence) != 1 {
		t.Errorf("agent proposal for the agent: %+v", ap)
	}
}

// A rule-made link names related files as evidence: an agent reads only the
// ones it can see.
func TestAgentProposalLinkEvidenceNamesVisibleFiles(t *testing.T) {
	f := newFix(t)
	q := f.write("Documents/Shared/Inbox/Quarterly figures.txt", "figures", 0)
	v := f.write("Documents/Shared/Project/Plan PRJ-4711.txt", "plan", 0)
	v2 := f.write("Documents/Shared/Project/Budget PRJ-4711.txt", "budget", 0)
	h1 := f.write("Documents/Local/HR/Bonus user A PRJ-4711.txt", "bonus", 0)
	h2 := f.write("Documents/Local/HR/Bonus user B PRJ-4711.txt", "bonus", 0)
	f.index()
	f.locked(func(g *Graph) {
		for _, o := range []string{h1, h2, v, v2} {
			g.setEdge(EdgeLinked, g.byPathNode(q).ID, g.byPathNode(o).ID, 1, SrcUser, 1)
		}
	})
	f.m.GenerateProposals()
	var link Proposal
	for _, p := range f.m.Proposals("open", 0) {
		if p.Kind == PropLink && p.To == "e:project:prj-4711" && len(p.Paths) == 1 && p.Paths[0] == q {
			link = p
		}
	}
	// it names 3 of the 4 related files, in no fixed order: one of the two
	// hidden ones at least
	if !strings.Contains(strings.Join(link.Evidence, " "), "Bonus user") {
		t.Fatalf("the user's evidence does not name the hidden files, the test proves nothing: %+v", link)
	}
	ap, ok := f.m.AgentProposal(link, f.sharedOnly())
	ev := strings.Join(ap.Evidence, "\n")
	if !ok || len(ap.Evidence) != 2 || !strings.Contains(ev, "related file “Plan PRJ-4711.txt” is about PRJ-4711") ||
		!strings.Contains(ev, "related file “Budget PRJ-4711.txt” is about PRJ-4711") {
		t.Fatalf("evidence for the agent: %v %q", ok, ap.Evidence)
	}
}

// A rule-made topic counts and groups only what the agent can see.
func TestAgentProposalTopicEvidenceFromVisibleFiles(t *testing.T) {
	f := newFix(t)
	var vis []string
	for i, dir := range []string{"Shared/North", "Shared/South", "Shared/North", "Shared/South", "Shared/North"} {
		vis = append(vis, f.write(sprintf("Documents/%s/Harbour notes %c.txt", dir, 'a'+i), "notes", 0))
	}
	h := f.write("Documents/Hidden/Harbour notes x.txt", "notes", 0)
	f.index()
	// most of the files belong to a cluster whose label came from a hidden file
	f.locked(func(g *Graph) {
		g.put(&Node{ID: "c:900", Kind: KindCluster, Name: "Hiddenword group", Label: "Hiddenword group", Created: 1})
		for _, p := range append(vis, h) {
			g.setEdge(EdgeBelongs, g.byPathNode(p).ID, "c:900", 1, SrcInferred, 1)
		}
	})
	var topic Proposal
	f.locked(func(g *Graph) {
		for _, c := range f.m.genEntitiesLocked() {
			if c.Entity != nil && c.Entity.Name == "Harbour" {
				c.CreatedBy = "rules"
				topic = cloneProposal(c)
			}
		}
	})
	if len(topic.Targets) != 6 || !strings.Contains(strings.Join(topic.Evidence, " "), "Hiddenword") {
		t.Fatalf("the user's topic does not count or name the hidden file, the test proves nothing: %+v", topic)
	}
	// the agent sees the proposal only when every target is visible: here
	// the hidden file is no target (as when a word is in more than 200 names)
	f.locked(func(g *Graph) {
		topic.Targets = nil
		for _, p := range vis {
			topic.Targets = append(topic.Targets, g.byPathNode(p).ID)
		}
	})
	ap, ok := f.m.AgentProposal(topic, f.sharedOnly())
	ev := strings.Join(ap.Evidence, " · ")
	if !ok || !strings.Contains(ev, "appears in 5 file names in 2 folders") || strings.Contains(ev, "Hiddenword") || !strings.Contains(ev, "5 of these files are also about") {
		t.Fatalf("topic evidence for the agent: %v %q", ok, ev)
	}
}

// A pack made from a folder lists no file; agents do not see it, whatever
// the folder.
func TestAgentPackWithoutFilesIsNotShown(t *testing.T) {
	f := newFix(t)
	f.write("Documents/Hiddenword notes/a.txt", "a", 0)
	v := f.write("Documents/Shared/b.txt", "b", 0)
	f.index()
	all := func(string) bool { return true }
	empty, err := f.m.MakePack(PackRequest{Paths: []string{filepath.Join(f.docs, "Hiddenword notes")}, Name: "Hiddenword notes"})
	if err != nil || empty.Files != 0 || empty.Path == "" {
		t.Fatalf("pack of a folder: %v %+v", err, empty)
	}
	full, err := f.m.MakePack(PackRequest{Paths: []string{v}, Name: "Visible"})
	if err != nil || full.Files != 1 {
		t.Fatalf("pack of a file: %v %+v", err, full)
	}
	names := f.m.AgentPackNames(all)
	if len(names) != 1 || names[0] != filepath.Base(full.Path) {
		t.Fatalf("packs an agent sees: %v", names)
	}
	if _, err := f.m.AgentPackMarkdown(filepath.Base(empty.Path), all); err != ErrNotFound {
		t.Fatalf("empty pack markdown: %v", err)
	}
}

// An entity's aliases (earlier names, names merged into it) may come from
// files an agent cannot see: they are never given out, so an agent cannot
// look an entity up by one or find it with part of one either.
func TestAgentCannotFindEntityByAlias(t *testing.T) {
	f := newFix(t)
	f.write("Documents/Hidden/ZQX-9137 contract.txt", "contract", 0)
	v := f.write("Documents/Shared/notes.txt", "notes", 0)
	f.index()
	ent := f.entityByName("ZQX-9137")
	if ent == nil {
		t.Fatal("no entity from the hidden file")
	}
	if _, err := f.m.Link(v, ent.ID, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.Rename(ent.ID, "Client A"); err != nil {
		t.Fatal(err)
	}
	vis := f.sharedOnly()
	names := func(es []EntityInfo) (out []string) {
		for _, e := range es {
			out = append(out, e.Name)
		}
		return out
	}
	// the user finds it by the old name; an agent only by the name it sees
	if got := names(f.m.Entities("zqx", "", 0)); len(got) != 1 {
		t.Fatalf("user search by alias: %v", got)
	}
	if got := names(f.m.Entities("zqx", "", 0, vis)); len(got) != 0 {
		t.Errorf("agent search by part of an alias: %v", got)
	}
	if got := names(f.m.Entities("client", "", 0, vis)); len(got) != 1 {
		t.Errorf("agent search by name: %v", got)
	}
	if _, err := f.m.Entity("ZQX-9137", "", vis); err != ErrNotFound {
		t.Errorf("agent entity page by alias: %v", err)
	}
	if _, err := f.m.List("ZQX-9137", "", vis); err != ErrNotFound {
		t.Errorf("agent list by alias: %v", err)
	}
	for _, name := range []string{"Client A", "e:project:client-a"} {
		if _, err := f.m.Entity(name, "", vis); err != nil {
			t.Errorf("agent entity page by %q: %v", name, err)
		}
	}
	if _, err := f.m.Entity("ZQX-9137", ""); err != nil {
		t.Errorf("user entity page by alias: %v", err)
	}
	if _, ok := f.m.P1Lookup("ZQX-9137"); ok {
		t.Error("P1Lookup resolves an alias")
	}
	if _, err := f.m.AgentNode("ZQX-9137", vis); err != ErrNotFound {
		t.Errorf("AgentNode by alias: %v", err)
	}
	if _, err := f.m.AgentWhyIn(v, "ZQX-9137", vis); err != ErrNotFound {
		t.Errorf("AgentWhyIn by alias: %v", err)
	}
	if _, err := f.m.AgentWhyIn(v, "Client A", vis); err != nil {
		t.Errorf("AgentWhyIn by name: %v", err)
	}
	if rs, _ := f.m.Query(StructuredQuery{Entities: []string{"ZQX-9137"}}, vis); len(rs) != 0 {
		t.Errorf("agent query by alias: %+v", rs)
	}
	if rs, _ := f.m.Query(StructuredQuery{Entities: []string{"Client A"}}, vis); len(rs) != 1 {
		t.Errorf("agent query by name: %+v", rs)
	}
	if res, _ := f.m.Ask(bg(), "ZQX-9137", 10, vis); len(res.Results) != 0 || len(res.Query.Entities) != 0 {
		t.Errorf("agent ask by alias: %+v", res)
	}
	if res, _ := f.m.Ask(bg(), "ZQX-9137", 10); len(res.Query.Entities) != 1 {
		t.Errorf("user ask by alias: %+v", res.Query)
	}
	if _, _, err := f.m.scopeFilter(bg(), ChatScope{Kind: "entity", Value: "ZQX-9137"}, vis); err != ErrNotFound {
		t.Errorf("agent chat scope by alias: %v", err)
	}
	if ents, _ := f.m.graphBoostSets("ZQX-9137", vis); len(ents) != 0 {
		t.Errorf("agent chat boost by alias: %v", ents)
	}
}

// The engine id of an entity is made from its first name and stays when the
// entity is renamed. Agents know a renamed entity by an id made from its
// current name: every lookup takes that id, the engine id resolves to
// nothing (like an unknown id), and the agent views give the agent id in
// the id fields they fill from the graph.
func TestAgentIDsFollowTheCurrentName(t *testing.T) {
	f := newFix(t)
	f.write("Documents/Hidden/ZQX-9137 contract.txt", "contract", 0)
	v := f.write("Documents/Shared/notes.txt", "notes", 0)
	f.write("Documents/Shared/Project Beta/Beta plan PRJ-2001.txt", "plan", 0)
	f.index()
	ent := f.entityByName("ZQX-9137")
	if ent == nil || f.entityByName("PRJ-2001") == nil {
		t.Fatal("entities missing from the fixture")
	}
	engine := ent.ID
	if _, err := f.m.Link(v, engine, "", ""); err != nil {
		t.Fatal(err)
	}
	vis := f.sharedOnly()
	if got := f.m.AgentID(engine); got != engine {
		t.Fatalf("before the rename the agent id is the engine id: %q", got)
	}
	if _, err := f.m.Rename(engine, "Client A"); err != nil {
		t.Fatal(err)
	}
	const agent = "e:project:client-a"
	if got := f.m.AgentID(engine); got != agent {
		t.Fatalf("agent id of the renamed entity = %q, want %q", got, agent)
	}
	if got := f.m.AgentID("e:project:prj-2001"); got != "e:project:prj-2001" {
		t.Errorf("agent id of an entity never renamed = %q", got)
	}
	// the agent views give the agent id; the user's keep the engine id
	if es := f.m.Entities("client", "", 10, vis); len(es) != 1 || es[0].ID != agent {
		t.Errorf("agent entities: %+v", es)
	}
	if es := f.m.Entities("client", "", 10); len(es) != 1 || es[0].ID != engine {
		t.Errorf("user entities: %+v", es)
	}
	if nv, err := f.m.AgentNode(v, vis); err != nil || !strings.Contains(fmt.Sprint(nv.Edges), agent) || strings.Contains(fmt.Sprint(nv), engine) {
		t.Errorf("agent node of the linked file: %v %+v", err, nv)
	}
	// the agent id resolves everywhere an agent names an entity
	if ref, ok := f.m.P1Lookup(agent); !ok || ref.ID != engine || !ref.ByID {
		t.Errorf("P1Lookup(agent id) = %+v %v", ref, ok)
	}
	if pg, err := f.m.Entity(agent, "", vis); err != nil || pg.Entity.ID != agent || pg.List.ID != agent {
		t.Errorf("agent entity page by the agent id: %v %+v", err, pg.Entity)
	}
	if vl, err := f.m.List(agent, "", vis); err != nil || vl.ID != agent {
		t.Errorf("agent list by the agent id: %v %q", err, vl.ID)
	}
	if nv, err := f.m.AgentNode(agent, vis); err != nil || nv.Node.ID != agent {
		t.Errorf("AgentNode by the agent id: %v", err)
	}
	if _, err := f.m.AgentWhyIn(v, agent, vis); err != nil {
		t.Errorf("AgentWhyIn by the agent id: %v", err)
	}
	if _, _, err := f.m.scopeFilter(bg(), ChatScope{Kind: "entity", Value: agent}, vis); err != nil {
		t.Errorf("agent chat scope by the agent id: %v", err)
	}
	// the engine id answers like an id that does not exist
	if _, ok := f.m.P1Lookup(engine); ok {
		t.Error("P1Lookup resolves the engine id of a renamed entity")
	}
	if _, err := f.m.Entity(engine, "", vis); err != ErrNotFound {
		t.Errorf("agent entity page by the engine id: %v", err)
	}
	if _, err := f.m.List(engine, "", vis); err != ErrNotFound {
		t.Errorf("agent list by the engine id: %v", err)
	}
	if _, err := f.m.AgentNode(engine, vis); err != ErrNotFound {
		t.Errorf("AgentNode by the engine id: %v", err)
	}
	if _, err := f.m.AgentWhyIn(v, engine, vis); err != ErrNotFound {
		t.Errorf("AgentWhyIn by the engine id: %v", err)
	}
	if _, _, err := f.m.scopeFilter(bg(), ChatScope{Kind: "entity", Value: engine}, vis); err != ErrNotFound {
		t.Errorf("agent chat scope by the engine id: %v", err)
	}
	// the user and the engine keep the engine id
	if _, err := f.m.Entity(engine, ""); err != nil {
		t.Errorf("user entity page by the engine id: %v", err)
	}
	if res, _ := f.m.Ask(bg(), "client a", 10, vis); len(res.Results) != 1 {
		t.Errorf("agent ask by the current name: %+v", res)
	}
	// another entity already holds the id of the new name: the agent id
	// gets a suffix that no engine id has
	f.write("Documents/Shared/Delta memo.txt", "memo", 0)
	f.index()
	f.locked(func(g *Graph) {
		g.put(&Node{ID: "e:project:client-b", Kind: KindEntity, Type: TypeProject, Name: "Client Old", Created: 1})
	})
	if _, err := f.m.Rename(engine, "Client B"); err != nil {
		t.Fatal(err)
	}
	if got := f.m.AgentID(engine); got != "e:project:client-b~2" {
		t.Errorf("agent id next to a taken id = %q", got)
	}
	if got := f.m.AgentID("e:project:client-b"); got != "e:project:client-old" {
		t.Errorf("agent id of the other renamed entity = %q", got)
	}
	if ref, ok := f.m.P1Lookup("e:project:client-b~2"); !ok || ref.ID != engine {
		t.Errorf("P1Lookup of the suffixed agent id: %+v %v", ref, ok)
	}
	if _, ok := f.m.P1Lookup("e:project:client-b"); ok {
		t.Error("P1Lookup resolves the engine id of the other renamed entity")
	}
}

// A name the gardener, a model or the user wrote (a new file name or a new
// entity) is the proposal itself, and it may come from files agents cannot
// see: agents are not shown such proposals. The same proposals by the rules
// or an agent are shown.
func TestAgentProposalHidesNamesOthersWrote(t *testing.T) {
	f := newFix(t)
	a := f.write("Documents/Shared/Alpha plan.txt", "plan", 0)
	b := f.write("Documents/Shared/Alpha budget.txt", "budget", 0)
	f.index()
	vis := f.sharedOnly()
	name := Proposal{Kind: PropName, Targets: []string{b}, NewName: "2026-11-20 Alpha budget.txt"}
	topic := Proposal{Kind: PropEntity, Targets: []string{a, b}, Entity: &EntityRef{Name: "Hiddenword", Type: TypeTopic}}
	link := Proposal{Kind: PropLink, Targets: []string{b}, Entity: &EntityRef{Name: "Hiddenword Example Ltd", Type: TypeCustomer}}
	for _, by := range []string{"gardener", "model:test", "user", "agent:test"} {
		added, err := f.m.AddProposals([]Proposal{name, topic, link}, by)
		if err != nil || len(added) != 3 {
			t.Fatalf("%s: %v %+v", by, err, added)
		}
		for _, p := range added {
			if got, want := f.m.AgentProposalShown(p, vis), by == "agent:test"; got != want {
				t.Errorf("%s %s shown to the agent: %v, want %v", by, p.Kind, got, want)
			}
			if !f.m.AgentProposalShown(p, nil) {
				t.Errorf("%s %s is not shown to the user", by, p.Kind)
			}
			f.m.Reject(p.ID, RejectOptions{})
		}
		f.m.mu.Lock()
		f.m.rejected = map[string]int64{}
		f.m.stats = map[string]*Stat{}
		f.m.mu.Unlock()
	}
}

// ruleLinkFix makes a file in Shared/Inbox related to two visible files
// about PRJ-4711 and to one visible file that is not, plus (withHidden)
// the given hidden files. It returns the rule-made link of the inbox file.
func ruleLinkFix(t *testing.T, hidden map[string]string) (*fix, Proposal) {
	f := newFix(t)
	q := f.write("Documents/Shared/Inbox/Quarterly figures.txt", "figures", 0)
	rel := []string{
		f.write("Documents/Shared/Project/Plan PRJ-4711.txt", "plan", 0),
		f.write("Documents/Shared/Project/Budget PRJ-4711.txt", "budget", 0),
		f.write("Documents/Shared/Misc/Gamma notes.txt", "notes", 0),
	}
	for name, body := range hidden {
		rel = append(rel, f.write("Documents/Local/HR/"+name, body, 0))
	}
	f.index()
	f.locked(func(g *Graph) {
		for _, o := range rel {
			g.setEdge(EdgeLinked, g.byPathNode(q).ID, g.byPathNode(o).ID, 1, SrcUser, 1)
		}
	})
	f.m.GenerateProposals()
	for _, p := range f.m.Proposals("open", 0) {
		if p.Kind == PropLink && p.To == "e:project:prj-4711" && len(p.Paths) == 1 && p.Paths[0] == q {
			return f, p
		}
	}
	t.Fatalf("no rule-made link for %s: %+v", q, f.m.Proposals("open", 0))
	return nil, Proposal{}
}

// A rule-made link needs two related files about the entity. An agent is
// shown it only when two of them are files it can see, with the confidence
// the rules give from those files alone (the stored one counts the related
// files the agent cannot see).
func TestAgentRuleLinkFromVisibleFilesOnly(t *testing.T) {
	// related files the agent cannot see make the confidence lower
	_, alone := ruleLinkFix(t, nil)
	f, p := ruleLinkFix(t, map[string]string{"Salary list.txt": "salary", "Payroll memo.txt": "payroll"})
	if p.Confidence == alone.Confidence {
		t.Fatalf("hidden related files do not change the confidence (%v), the test proves nothing", p.Confidence)
	}
	ap, ok := f.m.AgentProposal(p, f.sharedOnly())
	if !ok || ap.Confidence != alone.Confidence {
		t.Errorf("confidence for the agent = %v (shown %v), want %v as without the hidden files (stored %v)", ap.Confidence, ok, alone.Confidence, p.Confidence)
	}
	// a link that only hidden files support is not shown at all
	f = newFix(t)
	q := f.write("Documents/Shared/Inbox/Quarterly figures.txt", "figures", 0)
	f.write("Documents/Shared/Project/Plan PRJ-4711.txt", "plan", 0)
	rel := []string{
		f.write("Documents/Shared/Misc/Gamma notes.txt", "notes", 0),
		f.write("Documents/Local/HR/Bonus user A PRJ-4711.txt", "bonus", 0),
		f.write("Documents/Local/HR/Bonus user B PRJ-4711.txt", "bonus", 0),
	}
	f.index()
	f.locked(func(g *Graph) {
		for _, o := range rel {
			g.setEdge(EdgeLinked, g.byPathNode(q).ID, g.byPathNode(o).ID, 1, SrcUser, 1)
		}
	})
	f.m.GenerateProposals()
	found := false
	for _, p := range f.m.Proposals("open", 0) {
		if p.Kind == PropLink && p.To == "e:project:prj-4711" && len(p.Paths) == 1 && p.Paths[0] == q {
			found = true
			if f.m.AgentProposalShown(p, f.sharedOnly()) {
				t.Errorf("a link only hidden files support is shown to the agent: %+v", p)
			}
		}
	}
	if !found {
		t.Fatal("no rule-made link from the hidden files, the test proves nothing")
	}
}

// harbourTopic is the rules' topic "Harbour" for five visible files in two
// folders, most of them in one cluster, plus (withHidden) one more in a
// folder agents cannot see; its confidence is the one GenerateProposals
// stores.
func harbourTopic(t *testing.T, withHidden bool) (*fix, Proposal, []string) {
	f := newFix(t)
	var vis []string
	for i, dir := range []string{"Shared/North", "Shared/South", "Shared/North", "Shared/South", "Shared/North"} {
		vis = append(vis, f.write(sprintf("Documents/%s/Harbour notes %c.txt", dir, 'a'+i), "notes", 0))
	}
	all := vis
	if withHidden {
		all = append(all, f.write("Documents/Hidden/Harbour notes x.txt", "notes", 0))
	}
	f.index()
	var topic Proposal
	f.locked(func(g *Graph) {
		g.put(&Node{ID: "c:900", Kind: KindCluster, Name: "Group one", Label: "Group one", Created: 1})
		for _, p := range all {
			g.setEdge(EdgeBelongs, g.byPathNode(p).ID, "c:900", 1, SrcInferred, 1)
		}
		for _, c := range f.m.genEntitiesLocked() {
			if c.Entity != nil && c.Entity.Name == "Harbour" {
				c.CreatedBy = "rules"
				c.Features = f.m.featuresLocked(c)
				c.Confidence = f.m.adjustLocked(c.Kind, c.Features, c.Confidence)
				if c.confCap > 0 && c.Confidence > c.confCap {
					c.Confidence = c.confCap
				}
				topic = cloneProposal(c)
			}
		}
	})
	if topic.Entity == nil {
		t.Fatal("no topic proposal for Harbour")
	}
	var ids []string
	f.locked(func(g *Graph) {
		for _, p := range vis {
			ids = append(ids, g.byPathNode(p).ID)
		}
	})
	return f, topic, ids
}

// A rule-made topic lists at most 200 files as targets, but its stored
// confidence counts every file with the word, in every folder. An agent
// gets the confidence the rules give for the targets it is shown.
func TestAgentRuleTopicConfidenceFromTargets(t *testing.T) {
	_, alone, _ := harbourTopic(t, false)
	f, topic, vis := harbourTopic(t, true)
	if topic.Confidence == alone.Confidence {
		t.Fatalf("the hidden file does not change the confidence (%v), the test proves nothing", topic.Confidence)
	}
	topic.Targets = vis // as when the word is in more than 200 names
	ap, ok := f.m.AgentProposal(topic, f.sharedOnly())
	if !ok || ap.Confidence != alone.Confidence {
		t.Errorf("confidence for the agent = %v (shown %v), want %v as without the hidden file (stored %v)", ap.Confidence, ok, alone.Confidence, topic.Confidence)
	}
}

// placeFix files an inbox file next to the two visible files it is used
// with, plus (withHidden) a hidden one in a folder agents cannot see.
func placeFix(t *testing.T, withHidden bool) (*fix, Proposal) {
	f := newFix(t)
	q := f.write("Documents/Shared/Inbox/Quarterly figures.txt", "figures", 0)
	rel := []string{
		f.write("Documents/Shared/Project/Plan.txt", "plan", 0),
		f.write("Documents/Shared/Project/Budget.txt", "budget", 0),
	}
	if withHidden {
		rel = append(rel, f.write("Documents/Local/HR/Salary list.txt", "salary", 0))
	}
	f.index()
	f.locked(func(g *Graph) {
		for _, o := range rel {
			g.setEdge(EdgeCoUsed, g.byPathNode(q).ID, g.byPathNode(o).ID, 1, SrcObserved, 1)
		}
	})
	f.m.GenerateProposals()
	for _, p := range f.m.Proposals("open", 0) {
		if p.Kind == PropPlace && len(p.Paths) == 1 && p.Paths[0] == q {
			return f, p
		}
	}
	t.Fatalf("no place proposal for %s: %+v", q, f.m.Proposals("open", 0))
	return nil, Proposal{}
}

// The rules' confidence that a file belongs in a folder is the share of the
// votes of its related files; an agent gets the share among the files it
// can see.
func TestAgentRulePlaceConfidenceFromVisibleFiles(t *testing.T) {
	_, alone := placeFix(t, false)
	f, p := placeFix(t, true)
	if p.Confidence == alone.Confidence {
		t.Fatalf("the hidden vote does not change the confidence (%v), the test proves nothing", p.Confidence)
	}
	ap, ok := f.m.AgentProposal(p, f.sharedOnly())
	// the "… lives there" lines follow the order of the edges, which comes
	// from node ids made from inode numbers: compare them as sets
	sorted := func(ev []string) string {
		ev = append([]string(nil), ev...)
		sort.Strings(ev)
		return strings.Join(ev, "|")
	}
	if !ok || ap.Confidence != alone.Confidence || sorted(ap.Evidence) != sorted(alone.Evidence) {
		t.Errorf("place for the agent: shown %v, confidence %v evidence %q; want %v %q as without the hidden file (stored %v)",
			ok, ap.Confidence, ap.Evidence, alone.Confidence, alone.Evidence, p.Confidence)
	}
}

// The rules write names as they are when a proposal is made: a merge's
// evidence names both entities. After the user renames one of them, an
// agent's copy of the open proposal does not spell the earlier name (it may
// come from files agents cannot see), in the detail and evidence either.
func TestAgentProposalLeavesOutEarlierNames(t *testing.T) {
	f := newFix(t)
	f.write("Documents/Hidden/ZQX-9137 contract.txt", "contract", 0)
	v := f.write("Documents/Shared/notes.txt", "notes", 0)
	f.write("Documents/Shared/Project Beta/Beta plan PRJ-2001.txt", "plan", 0)
	f.index()
	ent, other := f.entityByName("ZQX-9137"), f.entityByName("PRJ-2001")
	if ent == nil || other == nil {
		t.Fatal("entities missing from the fixture")
	}
	if _, err := f.m.Link(v, ent.ID, "", ""); err != nil {
		t.Fatal(err)
	}
	merge := Proposal{ID: "p900", Kind: PropMerge, Targets: []string{other.ID, ent.ID}, CreatedBy: "rules", Status: StatusOpen,
		Detail:   "Keeps “PRJ-2001”, folds in “ZQX-9137”.",
		Evidence: []string{"“PRJ-2001” and “ZQX-9137” are the same name written differently", "both are projects"}}
	vis := f.sharedOnly()
	if ap, ok := f.m.AgentProposal(merge, vis); !ok || ap.Detail != merge.Detail || len(ap.Evidence) != 2 {
		t.Fatalf("before the rename the agent reads the rules' texts as they are: %v %+v", ok, ap)
	}
	if _, err := f.m.Rename(ent.ID, "Client A"); err != nil {
		t.Fatal(err)
	}
	ap, ok := f.m.AgentProposal(merge, vis)
	if !ok {
		t.Fatal("the merge is not shown to the agent")
	}
	b, _ := json.Marshal(ap)
	if out := string(b); strings.Contains(strings.ToLower(out), "zqx") || !strings.Contains(out, "e:project:client-a") {
		t.Errorf("the agent's copy spells the earlier name: %s", out)
	}
	if len(ap.Evidence) != 1 || ap.Evidence[0] != "both are projects" {
		t.Errorf("evidence without the earlier name is left out too: %q", ap.Evidence)
	}
	if up, _ := f.m.AgentProposal(merge, nil); up.Detail != merge.Detail || len(up.Evidence) != 2 {
		t.Errorf("the user's view changed: %+v", up)
	}
}

// A machine-made cluster label is made from entity names when the clusters
// are made, so after the user renames an entity it spells the earlier name
// until the next reclustering, and so do the label and the evidence of the
// rules' proposal of that cluster. Agents get them worked out from the
// names of now; the user's view is unchanged.
func TestAgentClusterLabelUsesCurrentNames(t *testing.T) {
	f := newFix(t)
	for _, n := range []string{"a", "b", "c", "d", "e", "f"} {
		f.write("Documents/Shared/Work/ZQX-9137 notes "+n+".txt", "notes about the harbour project "+n, 0)
	}
	f.index()
	f.m.Recluster()
	vis := f.sharedOnly()
	cs := f.m.Clusters(false)
	if len(cs) != 1 || cs[0].Label != "ZQX-9137" {
		t.Fatalf("clusters of the fixture: %+v", cs)
	}
	id := cs[0].ID
	var prop Proposal
	f.locked(func(g *Graph) {
		for _, c := range f.m.genClustersLocked() {
			c.CreatedBy, c.Status = "rules", StatusOpen
			prop = cloneProposal(c)
		}
	})
	if prop.To != id || !strings.Contains(prop.Label+strings.Join(prop.Evidence, "|"), "ZQX-9137") {
		t.Fatalf("the rules' proposal of the cluster: %+v", prop)
	}
	if l, _ := f.m.AgentLabel(id, vis); l != "ZQX-9137" {
		t.Fatalf("agent label before the rename = %q", l)
	}
	if _, err := f.m.Rename(f.entityByName("ZQX-9137").ID, "Client A"); err != nil {
		t.Fatal(err)
	}
	if l, _ := f.m.AgentLabel(id, vis); l != "Client A" {
		t.Errorf("AgentLabel after the rename = %q", l)
	}
	if cs := f.m.Clusters(false, vis); len(cs) != 1 || cs[0].Label != "Client A" {
		t.Errorf("agent clusters after the rename: %+v", cs)
	}
	if vl, err := f.m.List(id, "", vis); err != nil || vl.Title != "Client A" {
		t.Errorf("agent list of the cluster: %v %q", err, vl.Title)
	}
	if nd, err := f.m.AgentNode(id, vis); err != nil || nd.Node.Label != "Client A" {
		t.Errorf("agent node of the cluster: %v %+v", err, nd.Node)
	}
	ap, ok := f.m.AgentProposal(prop, vis)
	b, _ := json.Marshal(ap)
	if out := string(b); !ok || strings.Contains(strings.ToLower(out), "zqx") ||
		ap.Label != "Client A" || ap.Title != "These 6 files form “Client A”" || len(ap.Evidence) != 2 || ap.Evidence[0] != "6 files are about Client A" {
		t.Errorf("the rules' proposal of the cluster for the agent: %v %s", ok, out)
	}
	if cs := f.m.Clusters(false); cs[0].Label != "ZQX-9137" {
		t.Errorf("the user's label changed before reclustering: %+v", cs)
	}
	if up, _ := f.m.AgentProposal(prop, nil); up.Label != "ZQX-9137" {
		t.Errorf("the user's proposal changed: %+v", up)
	}
}

// The entities a model turns an agent's question into come from the
// agent's words: for an agent they resolve like what it sent itself, so the
// engine id of a renamed entity in them finds nothing, like an unknown id.
func TestAgentAskModelEntitiesResolveLikeAgentInput(t *testing.T) {
	f := newFix(t)
	f.write("Documents/Hidden/ZQX-9137 contract.txt", "contract", 0)
	v := f.write("Documents/Shared/notes.txt", "notes", 0)
	f.index()
	ent := f.entityByName("ZQX-9137")
	if ent == nil {
		t.Fatal("entity missing from the fixture")
	}
	engine := ent.ID
	if _, err := f.m.Link(v, engine, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.Rename(engine, "Client A"); err != nil {
		t.Fatal(err)
	}
	vis := f.sharedOnly()
	// a converter that copies the question into the entities, as a model may
	f.m.SetAskConverter(func(ctx context.Context, q string, _ Visible) (StructuredQuery, error) {
		return StructuredQuery{Entities: []string{q}}, nil
	})
	defer f.m.SetAskConverter(nil)
	res := map[string]AskResult{}
	for _, q := range []string{engine, "e:project:nosuch-example-ltd", "e:project:client-a", "Client A"} {
		r, err := f.m.Ask(bg(), q, 10, vis)
		if err != nil {
			t.Fatalf("ask %q: %v", q, err)
		}
		res[q] = r
	}
	if r := res[engine]; r.Converter != res["e:project:nosuch-example-ltd"].Converter || len(r.Results) != len(res["e:project:nosuch-example-ltd"].Results) {
		t.Errorf("the engine id answers otherwise than an unknown id: %+v / %+v", r, res["e:project:nosuch-example-ltd"])
	}
	for _, q := range []string{"e:project:client-a", "Client A"} {
		if r := res[q]; r.Converter != "model" || len(r.Results) != 1 {
			t.Errorf("ask %q by the model: %+v", q, r)
		}
	}
	// the user's question still finds the entity by its engine id
	if r, _ := f.m.Ask(bg(), engine, 10); r.Converter != "model" || len(r.Results) == 0 {
		t.Errorf("user ask by the engine id: %+v", r)
	}
}

// The agent ids are worked out once per state of the graph (it walks every
// entity), not for every lookup, and again after anything that can change
// them: a rename, a new node that takes an agent id, a removed node.
func TestAgentIDsAreWorkedOutOncePerGraphState(t *testing.T) {
	f := newFix(t)
	v := f.write("Documents/Shared/notes.txt", "notes", 0)
	f.write("Documents/Shared/ZQX-9137 contract.txt", "contract", 0)
	f.index()
	engine := f.entityByName("ZQX-9137").ID
	if _, err := f.m.Link(v, engine, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.Rename(engine, "Client A"); err != nil {
		t.Fatal(err)
	}
	cached := func() string {
		f.m.agentIDMu.Lock()
		defer f.m.agentIDMu.Unlock()
		return fmt.Sprintf("%p", f.m.agentIDs.ids.out)
	}
	if got := f.m.AgentID(engine); got != "e:project:client-a" {
		t.Fatalf("agent id = %q", got)
	}
	first := cached()
	for i := 0; i < 3; i++ {
		f.m.AgentID(engine)
		f.m.P1Lookup("e:project:client-a")
		f.m.Entities("", "", 100, f.sharedOnly())
	}
	if cached() != first {
		t.Error("the agent ids were worked out again without a change of the graph")
	}
	// a node that takes the agent id: the renamed entity gets "~2"
	f.locked(func(g *Graph) {
		g.put(&Node{ID: "e:project:client-a", Kind: KindEntity, Type: TypeProject, Name: "Client A Two", Created: 1})
	})
	if got := f.m.AgentID(engine); got != "e:project:client-a~2" {
		t.Errorf("agent id after another node took it = %q", got)
	}
	// that node gone: the agent id is free again
	f.locked(func(g *Graph) { g.remove("e:project:client-a") })
	if got := f.m.AgentID(engine); got != "e:project:client-a" {
		t.Errorf("agent id after the other node is gone = %q", got)
	}
	// renamed again
	if _, err := f.m.Rename(engine, "Client B"); err != nil {
		t.Fatal(err)
	}
	if got := f.m.AgentID(engine); got != "e:project:client-b" {
		t.Errorf("agent id after the second rename = %q", got)
	}
	if ref, ok := f.m.P1Lookup("e:project:client-b"); !ok || ref.ID != engine {
		t.Errorf("P1Lookup after the second rename: %+v %v", ref, ok)
	}
	if _, ok := f.m.P1Lookup("e:project:client-a"); ok {
		t.Error("the agent id of the earlier name still resolves")
	}
	// back to its first name: the engine id again
	if _, err := f.m.Rename(engine, "ZQX-9137"); err != nil {
		t.Fatal(err)
	}
	if got := f.m.AgentID(engine); got != engine {
		t.Errorf("agent id after renaming back = %q", got)
	}
}
