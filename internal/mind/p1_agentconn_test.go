package mind

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// The connection canary (B1 of the 1.3.0 review): an agent scoped to a
// folder that holds none of the mail, calendar and contact files must not
// get an address, a display name, a subject, an attendee, a place or a
// thread or meeting name that comes from those files, through any agent
// view. Everything that comes from the hidden files carries "qzhid".
const connCanary = "qzhid"

type connCanaryFix struct {
	*fix
	vis                   Visible
	budget, visMail, tvtt string
	hiddenMail            string
}

func newConnCanaryFix(t *testing.T) *connCanaryFix {
	f := &connCanaryFix{fix: newFix(t)}
	// hidden (outside the agent's folder): a mail, a calendar, a contact card
	f.hiddenMail = f.write("Documents/Mail/1.eml", testMail("<root1@example.net>", "", "Alice Qzhidname <alice@qzhid.example.com>",
		"frank@qzhid.example.org, bob@vis.example.com", "Qzhidsubj budget", "Mon, 02 Mar 2026 09:00:00 +0000"), 0)
	f.write("Documents/Mail/meet.ics", "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:evt-q@example.net\r\n"+
		"SUMMARY:Qzhidmeet sync\r\nDTSTART:20260304T100000Z\r\nDTEND:20260304T110000Z\r\nLOCATION:Qzhidplace room\r\n"+
		"ORGANIZER;CN=Alice Qzhidname:mailto:alice@qzhid.example.com\r\n"+
		"ATTENDEE;CN=Carol Qzhidatt:mailto:carol@qzhid.example.com\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n", 0)
	f.write("Documents/Mail/bob.vcf", "BEGIN:VCARD\nVERSION:3.0\nFN:Bob Qzhidcard\nEMAIL:bob@vis.example.com\nEND:VCARD\n", 0)
	// visible: a reply in the hidden thread (by its references), a
	// transcript of the hidden meeting, and a file saved from the hidden mail
	f.visMail = f.write("Documents/Shared/Mail/2.eml", testMail("<v2@example.net>", "<root1@example.net>", "bob@vis.example.com",
		"erin@vis.example.com", "Re: Visthread plan", "Tue, 03 Mar 2026 09:00:00 +0000"), 0)
	f.tvtt = f.write("Documents/Shared/Vismeet sync 2026-03-04.vtt", "WEBVTT\n\n00:00:01.000 --> 00:00:02.000\nHello all\n", 0)
	f.budget = f.write("Documents/Shared/Budget.xlsx", "budget numbers", 0)
	f.write("Documents/Shared/Notes.txt", "visible notes", 0)
	f.meta.attrs[f.budget] = FileMeta{WhereFroms: []string{"Alice Qzhidname <alice@qzhid.example.com>", "message:%3Croot1@example.net%3E"}}
	f.meta.recent = []string{f.budget}
	f.index()
	f.m.syncMetadata(time.Time{})
	f.m.Recluster()
	f.m.GenerateProposals()
	f.vis = f.sharedOnly()
	return f
}

// engineEntities are the ids and names of every entity, as the user sees them.
func (f *connCanaryFix) engineEntities() (ids, names []string) {
	f.m.mu.RLock()
	defer f.m.mu.RUnlock()
	for _, n := range f.m.g.Nodes {
		if n.Kind == KindEntity || n.Kind == KindCluster {
			ids = append(ids, n.ID)
			names = append(names, n.Name)
			names = append(names, n.Aliases...)
		}
	}
	sort.Strings(ids)
	return ids, names
}

func TestConnCanaryFixture(t *testing.T) {
	f := newConnCanaryFix(t)
	// the user's view holds the canary: the agent views must not
	b, _ := json.Marshal(f.m.Entities("", "", 1000))
	for _, want := range []string{"Alice Qzhidname", "frank@qzhid.example.org", "Qzhidsubj budget", "Qzhidmeet sync", "Bob Qzhidcard"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("the user's entities lack %q: %s", want, b)
		}
	}
	nv, err := f.m.NodeInfo(f.budget)
	if err != nil || !strings.Contains(nv.Why, "alice@qzhid.example.com") {
		t.Errorf("the file saved from the mail is not linked to its sender for the user: %v %q", err, nv.Why)
	}
}

func TestConnCanaryAgentViews(t *testing.T) {
	f := newConnCanaryFix(t)
	vis := f.vis
	ids, names := f.engineEntities()
	var out []string
	// what the agent sent is not judged: only what it gets back (the
	// part after the first tab)
	rec := func(what string, v any) string {
		b, _ := json.Marshal(v)
		s := strings.ReplaceAll(what, "\t", " ") + "\t" + string(b)
		out = append(out, s)
		return s
	}
	// agent ids as the agent learns them
	ents := f.m.Entities("", "", 1000, vis)
	rec("entities", ents)
	for _, e := range ents {
		ids = append(ids, e.ID)
	}
	for _, typ := range []string{TypePerson, TypeThread, TypeMeeting} {
		rec("entities "+typ, f.m.Entities("", typ, 1000, vis))
	}
	for _, q := range []string{"qzhid", "alice", "frank", "example", "budget", "sync", "@", "person"} {
		rec("entities q="+q, f.m.Entities(q, "", 1000, vis))
	}
	probes := append(append([]string{}, ids...), names...)
	probes = append(probes, "Alice Qzhidname", "frank@qzhid.example.org", "alice@qzhid.example.com", "bob@vis.example.com", "Qzhidsubj budget")
	for _, p := range probes {
		if nv, err := f.m.AgentNode(p, vis); err == nil {
			rec("node "+p, nv)
		}
		if ex, err := f.m.AgentExplain(p, vis); err == nil {
			rec("explain "+p, ex)
		}
		if pg, err := f.m.Entity(p, "", vis); err == nil {
			rec("entity "+p, pg)
		}
		if vl, err := f.m.List(p, "", vis); err == nil {
			rec("list "+p, vl)
		}
		if tr, err := f.m.Tree(p, true, vis); err == nil {
			rec("tree "+p, tr)
		}
		if l, ok := f.m.AgentLabel(p, vis); ok {
			rec("label "+p, l)
		}
		for _, file := range []string{f.budget, f.visMail, f.tvtt} {
			if w, err := f.m.AgentWhyIn(file, p, vis); err == nil {
				rec("whyin "+p, w)
			}
		}
	}
	for _, file := range []string{f.budget, f.visMail, f.tvtt} {
		for _, call := range []func() (any, error){
			func() (any, error) { return f.m.AgentNode(file, vis) },
			func() (any, error) { return f.m.AgentExplain(file, vis) },
			func() (any, error) { return f.m.AgentRelated(file, vis) },
			func() (any, error) { return f.m.Similar(file, 20, vis) },
		} {
			if v, err := call(); err == nil {
				rec("file "+file, v)
			} else {
				t.Errorf("%s: %v", file, err)
			}
		}
	}
	tr, _ := f.m.Tree("", true, vis)
	rec("tree", tr)
	for _, g := range []string{"group:person", "group:thread", "group:meeting", "group:clusters"} {
		x, _ := f.m.Tree(g, true, vis)
		rec("tree "+g, x)
	}
	cs := f.m.Clusters(true, vis)
	rec("clusters", cs)
	for _, c := range cs {
		l, _ := f.m.AgentLabel(c.ID, vis)
		rec("cluster label", l)
	}
	for _, q := range []string{"Alice Qzhidname", "frank@qzhid.example.org", "qzhidsubj", "budget", "visthread plan", "files from alice", "sync meeting"} {
		res, _ := f.m.Ask(context.Background(), q, 50, vis)
		rec("ask "+q, map[string]any{"results": res.Results, "entities": res.Query.Entities})
		mr, _ := f.m.SearchMeaning(q, MeaningOptions{}, vis)
		rec("meaning "+q, mr.Results)
	}
	for _, p := range f.m.Proposals("all", 0) {
		if ap, ok := f.m.AgentProposal(p, vis); ok {
			rec("proposal", ap)
		}
	}
	for _, req := range []PackRequest{{Paths: []string{f.budget, f.visMail}, DryRun: true, Mode: "none"}, {Q: "budget", DryRun: true, Mode: "none"}} {
		if pr, err := f.m.MakePack(req, vis); err == nil {
			rec("pack", pr)
		}
	}
	for _, id := range ids {
		if rr, err := f.m.Retrieve(context.Background(), "budget plan", ChatScope{Kind: "entity", Value: id}, 8, vis); err == nil {
			rec("retrieve "+id, rr.Sources)
		}
	}
	for _, s := range out {
		_, answer, _ := strings.Cut(s, "\t")
		low := strings.ToLower(answer)
		if strings.Contains(low, connCanary) {
			t.Errorf("LEAK %.600s", s)
		}
		// no address, from any file, in what the graph says about people,
		// threads and meetings (file summaries and passages are the
		// visible files' own text)
		if strings.HasPrefix(s, "entities") || strings.HasPrefix(s, "tree") || strings.HasPrefix(s, "label") || strings.HasPrefix(s, "whyin") ||
			strings.HasPrefix(s, "explain") || strings.HasPrefix(s, "clusters") || strings.HasPrefix(s, "cluster label") {
			if strings.Contains(low, "@vis.example.com") || strings.Contains(low, "vis-example-com") {
				t.Errorf("ADDRESS %.600s", s)
			}
		}
	}
	// the symmetric half: what the visible files say is shown
	all := strings.Join(out, "\n")
	for _, want := range []string{"Visthread plan", "Vismeet sync", "Unnamed person"} {
		if !strings.Contains(all, want) {
			t.Errorf("the agent views lack %q", want)
		}
	}
}

// What an agent gets for a file saved from a hidden mail: nothing about the
// mail; for its own visible mail: people and thread without addresses.
func TestConnAgentEdgesWithoutAddresses(t *testing.T) {
	f := newConnCanaryFix(t)
	nv, err := f.m.AgentNode(f.budget, f.vis)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range nv.Edges {
		if e.Other.Type == TypePerson || e.Other.Type == TypeThread {
			t.Errorf("a link from the file's where-from reaches the agent: %+v", e)
		}
	}
	if strings.Contains(nv.Why, "mail") {
		t.Errorf("why %q", nv.Why)
	}
	nv, err = f.m.AgentNode(f.visMail, f.vis)
	if err != nil {
		t.Fatal(err)
	}
	roles := map[string]bool{}
	for _, e := range nv.Edges {
		for _, ev := range e.Evidence {
			if ev.Kind == EvConn {
				t.Errorf("connection evidence reaches the agent: %+v", ev)
			}
		}
		if strings.Contains(e.Why, "@") || strings.Contains(e.Other.Name, "@") {
			t.Errorf("address in %+v", e)
		}
		if e.Other.Type == TypePerson {
			roles[strings.SplitN(e.Why, ":", 2)[0]] = true
		}
		if e.Other.Type == TypeThread && e.Why != "message in the thread “Visthread plan”" {
			t.Errorf("thread why %q", e.Why)
		}
	}
	if !roles["From"] || !roles["To"] {
		t.Errorf("roles %v in %+v", roles, nv.Edges)
	}
	// a person, thread or meeting is never found by a name, only by its id
	for _, n := range []string{"Visthread plan", "Unnamed person", "bob@vis.example.com", "erin@vis.example.com"} {
		if _, err := f.m.Entity(n, "", f.vis); err == nil {
			t.Errorf("entity %q found by name", n)
		}
	}
	// the owner's view is unchanged
	uv, _ := f.m.NodeInfo(f.visMail)
	found := false
	for _, e := range uv.Edges {
		found = found || strings.Contains(e.Why, "bob@vis.example.com")
	}
	if !found {
		t.Errorf("the owner lost the addresses: %+v", uv.Edges)
	}
}

// A pack the owner made (in the owner's view) is read back by an agent:
// the entities of each file are those the agent sees, by the names it
// knows them by (B1-a of the final review).
func TestConnCanaryOwnerPackForAgent(t *testing.T) {
	f := newConnCanaryFix(t)
	packs := t.TempDir()
	if _, err := f.m.UpdateSettings(SettingsPatch{PackDir: &packs}); err != nil {
		t.Fatal(err)
	}
	res, err := f.m.MakePack(PackRequest{Paths: []string{f.budget, f.visMail}, Name: "Alpha pack", Mode: "none"})
	if err != nil {
		t.Fatal(err)
	}
	own, _ := os.ReadFile(filepath.Join(res.Path, "context.json"))
	if !strings.Contains(string(own), "Qzhid") {
		t.Fatalf("the owner's pack lacks the hidden names, the probe proves nothing: %s", own)
	}
	md, err := f.m.AgentPackMarkdown(filepath.Base(res.Path), f.vis)
	if err != nil {
		t.Fatal(err)
	}
	low := strings.ToLower(md)
	if strings.Contains(low, connCanary) || strings.Contains(low, "@vis.example.com") {
		t.Errorf("agent pack leaks:\n%s", md)
	}
	if !strings.Contains(md, "Visthread plan") || !strings.Contains(md, "Unnamed person") {
		t.Errorf("agent pack lacks what the visible mail says:\n%s", md)
	}
}

// What a model's converter answers for a scoped client is given back only
// as far as it comes from the agent's own question and folders (B1-b).
func TestConnAgentAskEchoesOnlyTheQuestion(t *testing.T) {
	f := newConnCanaryFix(t)
	hidden := filepath.Join(f.docs, "Mail")
	var gotVis []bool
	f.m.SetAskConverter(func(ctx context.Context, q string, vis Visible) (StructuredQuery, error) {
		gotVis = append(gotVis, vis != nil)
		return StructuredQuery{Text: q + " qzhidsubj Alice", Folders: []string{hidden, filepath.Join(f.docs, "Shared")}, Doctypes: []string{"Qzhiddoc"}}, nil
	})
	defer f.m.SetAskConverter(nil)
	res, err := f.m.Ask(context.Background(), "budget numbers", 10, f.vis)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(res)
	if low := strings.ToLower(string(b)); strings.Contains(low, connCanary) || strings.Contains(low, "alice") || strings.Contains(string(b), hidden) {
		t.Errorf("the converter's words reach the agent: %s", b)
	}
	if res.Converter != "model" || len(res.Results) == 0 {
		t.Errorf("the agent's own question still runs through the converter: %s", b)
	}
	// the converter is told who asks: the agent's scope, none for the owner
	f.m.Ask(context.Background(), "budget numbers", 10)
	if len(gotVis) != 2 || !gotVis[0] || gotVis[1] {
		t.Errorf("scopes given to the converter: %v", gotVis)
	}
}
