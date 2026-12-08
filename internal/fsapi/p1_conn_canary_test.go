package fsapi

// The connection canary (B1 of the 1.3.0 review), through the HTTP routes
// and the MCP server: an agent whose folder holds none of the mail,
// calendar and contact files gets no address, display name, subject,
// attendee, place, thread or meeting name that comes from them. Everything
// from the hidden files carries "qzhid"; the visible folder holds a reply
// in the hidden thread and a transcript of the hidden meeting, and the
// owner linked a visible file to a hidden person.

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"strom/internal/mind"
)

const connQ = "qzhid"

func newConnCanary(t *testing.T) (*canaryFix, string, string) {
	t.Helper()
	f := &canaryFix{mindFix: newMindFix(t)}
	f.home = f.root
	ui := func(method, path string, body, out any) {
		t.Helper()
		if code := f.do(method, path, body, out); code != 200 {
			t.Fatalf("UI %s %s: %d (%v)", method, path, code, body)
		}
	}
	ui("POST", "/api/mind/privacy", map[string]any{"path": f.root + "/Documents/Shared", "level": "cloud"}, nil)
	f.write("Documents/Mail/1.eml", "Message-ID: <root1@example.net>\r\nFrom: Alice Qzhidname <alice@qzhid.example.com>\r\n"+
		"To: frank@qzhid.example.org, bob@vis.example.com\r\nSubject: Qzhidsubj budget\r\nDate: Mon, 02 Mar 2026 09:00:00 +0000\r\n\r\nHello\r\n")
	f.write("Documents/Mail/meet.ics", "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:evt-q@example.net\r\nSUMMARY:Qzhidmeet sync\r\n"+
		"DTSTART:20260304T100000Z\r\nDTEND:20260304T110000Z\r\nLOCATION:Qzhidplace room\r\nORGANIZER;CN=Alice Qzhidname:mailto:alice@qzhid.example.com\r\n"+
		"ATTENDEE;CN=Carol Qzhidatt:mailto:carol@qzhid.example.com\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n")
	f.write("Documents/Mail/bob.vcf", "BEGIN:VCARD\nVERSION:3.0\nFN:Bob Qzhidcard\nEMAIL:bob@vis.example.com\nEND:VCARD\n")
	visMail := f.write("Documents/Shared/Mail/2.eml", "Message-ID: <v2@example.net>\r\nReferences: <root1@example.net>\r\nFrom: bob@vis.example.com\r\n"+
		"To: erin@vis.example.com\r\nSubject: Re: Visthread plan\r\nDate: Tue, 03 Mar 2026 09:00:00 +0000\r\n\r\nPlan attached\r\n")
	f.write("Documents/Shared/Vismeet sync 2026-03-04.vtt", "WEBVTT\n\n00:00:01.000 --> 00:00:02.000\nHello all\n")
	budget := f.write("Documents/Shared/Budget plan.txt", "budget plan numbers "+visMarker)
	f.visFile = budget
	f.m.Scan()
	f.m.ProcessAll()
	// the owner links the visible file to the hidden sender and the thread
	var ents struct {
		Entities []mind.EntityInfo `json:"entities"`
	}
	ui("GET", "/api/mind/entities?limit=1000", nil, &ents)
	for _, e := range ents.Entities {
		f.hiddenIDs = append(f.hiddenIDs, e.ID)
		if e.Name == "Alice Qzhidname" || e.Type == "thread" {
			ui("POST", "/api/mind/link", map[string]any{"from": budget, "to": e.ID}, nil)
		}
	}
	f.m.Recluster()
	f.m.GenerateProposals()
	f.drainPassages()
	var cls struct {
		Clusters []mind.ClusterInfo `json:"clusters"`
	}
	ui("GET", "/api/mind/clusters?hidden=1", nil, &cls)
	for _, c := range cls.Clusters {
		f.hiddenIDs = append(f.hiddenIDs, c.ID)
	}
	b, _ := json.Marshal(ents)
	for _, want := range []string{"Alice Qzhidname", "frank@qzhid.example.org", "Qzhidsubj budget", "Qzhidmeet sync", "Bob Qzhidcard"} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("fixture: the owner's entities lack %q: %s", want, b)
		}
	}
	return f, visMail, budget
}

func TestP1ConnCanary(t *testing.T) {
	f, visMail, budget := newConnCanary(t)
	a := &p1Agent{t: t, f: f}
	// the agent's own ids
	var ents struct {
		Entities []mind.EntityInfo `json:"entities"`
	}
	_, b := a.do("GET", "/api/mind/entities", p1q("limit", "1000"), nil)
	json.Unmarshal(b, &ents)
	ids := append([]string{}, f.hiddenIDs...)
	for _, e := range ents.Entities {
		ids = append(ids, e.ID)
	}
	names := []string{"Alice Qzhidname", "alice@qzhid.example.com", "frank@qzhid.example.org", "Qzhidsubj budget", "Qzhidmeet sync",
		"Bob Qzhidcard", "bob@vis.example.com", "erin@vis.example.com", "Visthread plan", "Unnamed person"}
	for _, typ := range []string{"person", "thread", "meeting"} {
		a.do("GET", "/api/mind/entities", p1q("type", typ), nil)
	}
	for _, q := range []string{"qzhid", "alice", "budget", "sync", "example", "@"} {
		a.do("GET", "/api/mind/entities", p1q("q", q), nil)
	}
	for _, id := range append(append([]string{}, ids...), names...) {
		a.do("GET", "/api/mind/node", p1q("id", id), nil)
		a.do("GET", "/api/mind/why", p1q("id", id), nil)
		a.do("GET", "/api/mind/entity", p1q("id", id), nil)
		a.do("GET", "/api/mind/entity", p1q("name", id), nil)
		a.do("GET", "/api/mind/list", p1q("id", id), nil)
		for _, p := range []string{budget, visMail} {
			a.do("GET", "/api/mind/why", p1q("path", p, "context", id), nil)
		}
	}
	for _, p := range []string{budget, visMail, f.sh("Vismeet sync 2026-03-04.vtt")} {
		a.do("GET", "/api/mind/node", p1q("path", p), nil)
		a.do("GET", "/api/mind/why", p1q("path", p), nil)
		a.do("GET", "/api/mind/related", p1q("path", p), nil)
	}
	a.do("GET", "/api/mind/clusters", p1q("hidden", "1"), nil)
	for _, q := range []string{"Alice Qzhidname", "frank@qzhid.example.org", "qzhidsubj budget", "budget plan", "visthread", "sync"} {
		a.do("POST", "/api/mind/ask", nil, map[string]any{"q": q, "limit": 20})
		a.do("POST", "/api/mind/passages", nil, map[string]any{"question": q})
		a.do("POST", "/api/mind/chat", nil, map[string]any{"question": q, "stream": false})
	}
	a.do("GET", "/api/mind/proposals", p1q("status", "all"), nil)
	a.do("POST", "/api/mind/pack", nil, map[string]any{"paths": []string{budget, visMail}})
	// a pack the owner made, in the owner's view, read back by the agent
	var pk mind.PackResult
	if code := f.do("POST", "/api/mind/pack", map[string]any{"paths": []string{budget, visMail}, "name": "Owner pack", "mode": "none"}, &pk); code != 200 || pk.Path == "" {
		t.Fatalf("owner pack: %d %+v", code, pk)
	}
	if own, _ := os.ReadFile(filepath.Join(pk.Path, "context.json")); !strings.Contains(string(own), "Qzhid") {
		t.Fatalf("the owner's pack holds no hidden name, the probe proves nothing: %s", own)
	}
	ownerPack := filepath.Base(pk.Path)
	if code, b := a.do("GET", "/api/mind/pack", p1q("name", ownerPack), nil); code != 200 || !strings.Contains(string(b), "Visthread plan") {
		t.Errorf("agent reading the owner's pack: %d %.300s", code, b)
	}
	for _, e := range ents.Entities {
		a.do("POST", "/api/mind/pack", nil, map[string]any{"entity": e.ID})
		a.do("POST", "/api/mind/chat", nil, map[string]any{"question": "plan", "stream": false, "scope": map[string]any{"kind": "entity", "value": e.ID}})
	}
	// the MCP server on top
	s := newP1Session(t, a)
	s.tool("strom_entities", map[string]any{})
	s.tool("strom_entities", map[string]any{"query": "qzhid"})
	for _, id := range append(append([]string{}, ids...), names...) {
		s.tool("strom_entity", map[string]any{"name": id})
		s.tool("strom_search", map[string]any{"entity": id})
		s.call("resources/read", map[string]any{"uri": "strom://entity/" + url.PathEscape(id)})
		s.call("resources/read", map[string]any{"uri": "strom://cluster/" + url.PathEscape(id)})
	}
	for _, p := range []string{budget, visMail} {
		s.tool("strom_related", map[string]any{"path": p})
		s.tool("strom_explain", map[string]any{"path": p})
		s.tool("strom_read_summary", map[string]any{"path": p})
		s.tool("strom_context_pack", map[string]any{"paths": []string{p}})
	}
	for _, q := range []string{"Alice Qzhidname budget", "budget plan", "Visthread plan"} {
		s.tool("strom_search", map[string]any{"query": q})
		s.tool("strom_search", map[string]any{"query": q, "mode": "semantic"})
		s.tool("strom_ask", map[string]any{"question": q})
	}
	s.tool("strom_clusters", map[string]any{})
	s.call("resources/read", map[string]any{"uri": "strom://pack/" + url.PathEscape(ownerPack)})

	a.mu.Lock()
	defer a.mu.Unlock()
	all := ""
	for _, ex := range a.log {
		// the agent's own words echoed back ("not found: <name>", the
		// question as understood) are not a leak: they are cut out, as
		// written and word by word
		low := strings.ToLower(ex.text)
		for _, r := range ex.reqs {
			if r = strings.ToLower(r); r == "" {
				continue
			}
			low = strings.ReplaceAll(low, r, " ")
			low = strings.ReplaceAll(low, strings.ToLower(url.PathEscape(r)), " ")
			for _, w := range mind.Tokens(r) {
				low = regexp.MustCompile(`\b`+regexp.QuoteMeta(w)+`\b`).ReplaceAllString(low, " ")
			}
		}
		text := low
		if strings.Contains(low, connQ) {
			t.Errorf("LEAK in %s (%d): %.500s", ex.label, ex.status, text)
		}
		// what Strom Mind says about people, threads and meetings holds no
		// address (the visible mail's own text and summary may)
		if strings.Contains(ex.label, "/api/mind/entit") || strings.Contains(ex.label, "/api/mind/why") || strings.Contains(ex.label, "strom_entit") {
			if strings.Contains(low, "@vis.example.com") || strings.Contains(low, "vis-example-com") {
				t.Errorf("ADDRESS in %s: %.500s", ex.label, text)
			}
		}
		all += ex.text
	}
	for _, want := range []string{"Visthread plan", "Vismeet sync", "Unnamed person", visMarker} {
		if !strings.Contains(all, want) {
			t.Errorf("the agent never saw %q", want)
		}
	}
}
