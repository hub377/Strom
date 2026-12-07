package mind

import (
	"path/filepath"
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
	link, clus, name := words, words, words
	link.Kind, link.Targets, link.To = PropLink, []string{b}, "c:900"
	clus.Kind, clus.Targets, clus.Label = PropCluster, []string{a, b}, "Hiddenword set"
	name.Kind, name.Targets, name.NewName = PropName, []string{b}, "2026-11-20 Alpha budget.txt"
	for _, by := range []string{"gardener", "model:test", "user"} {
		added, err := f.m.AddProposals([]Proposal{link, clus, name}, by)
		if err != nil || len(added) != 3 {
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
	h1 := f.write("Documents/Local/HR/Bonus user A PRJ-4711.txt", "bonus", 0)
	h2 := f.write("Documents/Local/HR/Bonus user B PRJ-4711.txt", "bonus", 0)
	f.index()
	f.locked(func(g *Graph) {
		for _, o := range []string{h1, h2, v} {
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
	if !strings.Contains(strings.Join(link.Evidence, " "), "Bonus user A") {
		t.Fatalf("the user's evidence does not name the hidden files, the test proves nothing: %+v", link)
	}
	ap, ok := f.m.AgentProposal(link, f.sharedOnly())
	if !ok || len(ap.Evidence) != 1 || ap.Evidence[0] != "related file “Plan PRJ-4711.txt” is about PRJ-4711" {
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
// nothing (like an unknown id), and AgentIDs writes the agent id into
// answers, inside longer texts too.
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
	ids := f.m.AgentIDs()
	if !ids.Empty() || ids.Out(engine) != engine {
		t.Fatalf("before the rename the agent id is the engine id: %q", ids.Out(engine))
	}
	if _, err := f.m.Rename(engine, "Client A"); err != nil {
		t.Fatal(err)
	}
	const agent = "e:project:client-a"
	ids = f.m.AgentIDs()
	if got := ids.Out(engine); got != agent {
		t.Fatalf("agent id of the renamed entity = %q, want %q", got, agent)
	}
	for in, want := range map[string]string{
		"mind:" + engine:                 "mind:" + agent,
		"no entity " + engine + ".":      "no entity " + agent + ".",
		engine + "-":                     agent + "-",
		engine + "-x":                    engine + "-x", // another id
		"type:" + engine:                 "type:" + agent,
		"e:project:prj-2001":             "e:project:prj-2001",
		"fe:project:zqx-9137":            "fe:project:zqx-9137",
		"a " + engine + " and " + engine: "a " + agent + " and " + agent,
		"Type: invoice":                  "Type: invoice",
	} {
		if got := ids.Out(in); got != want {
			t.Errorf("Out(%q) = %q, want %q", in, got, want)
		}
	}
	// the agent id resolves everywhere an agent names an entity
	if ref, ok := f.m.P1Lookup(agent); !ok || ref.ID != engine || !ref.ByID {
		t.Errorf("P1Lookup(agent id) = %+v %v", ref, ok)
	}
	if pg, err := f.m.Entity(agent, "", vis); err != nil || pg.Entity.ID != engine {
		t.Errorf("agent entity page by the agent id: %v %+v", err, pg.Entity)
	}
	if _, err := f.m.List(agent, "", vis); err != nil {
		t.Errorf("agent list by the agent id: %v", err)
	}
	if _, err := f.m.AgentNode(agent, vis); err != nil {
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
	ids = f.m.AgentIDs()
	if got := ids.Out(engine); got != "e:project:client-b~2" {
		t.Errorf("agent id next to a taken id = %q", got)
	}
	if got := ids.Out("e:project:client-b"); got != "e:project:client-old" {
		t.Errorf("agent id of the other renamed entity = %q", got)
	}
	if ref, ok := f.m.P1Lookup("e:project:client-b~2"); !ok || ref.ID != engine {
		t.Errorf("P1Lookup of the suffixed agent id: %+v %v", ref, ok)
	}
	if _, ok := f.m.P1Lookup("e:project:client-b"); ok {
		t.Error("P1Lookup resolves the engine id of the other renamed entity")
	}
}
