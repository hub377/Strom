package fsapi

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestMindConnectionsRoutes(t *testing.T) {
	f := bxNew(t)
	f.write("Documents/Mail/1.eml", "Message-ID: <m1@example.com>\r\nFrom: Alice Example <alice@example.com>\r\nTo: bob@example.com\r\nSubject: Project Alpha\r\nDate: Mon, 02 Mar 2026 09:00:00 +0000\r\n\r\nHello\r\n")
	f.write("Documents/Cal/a.ics", "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:1@example.com\r\nSUMMARY:Project Alpha kickoff\r\nDTSTART:20260304T090000Z\r\nATTENDEE;CN=Bob:mailto:bob@example.com\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n")
	m := f.api.Mind()
	m.Scan()
	m.ProcessAll()

	var d struct {
		Kinds    map[string]bool `json:"kinds"`
		Counts   map[string]int  `json:"counts"`
		People   int             `json:"people"`
		Threads  int             `json:"threads"`
		Meetings int             `json:"meetings"`
	}
	// the background worker may hold a file for a moment
	for i := 0; i < 100; i++ {
		f.do("GET", "/api/mind/connections", nil, &d)
		if d.People == 2 && d.Threads == 1 {
			break
		}
		m.ProcessAll()
		time.Sleep(50 * time.Millisecond)
	}
	if code := f.do("GET", "/api/mind/connections", nil, &d); code != 200 || d.Counts["eml"] != 1 || d.People != 2 || d.Threads != 1 || d.Meetings != 1 || !d.Kinds["msg"] {
		t.Fatalf("%d %+v", code, d)
	}
	if code := f.do("POST", "/api/mind/connections", map[string]any{"kinds": map[string]bool{"ics": false}}, &d); code != 200 || d.Kinds["ics"] || d.Meetings != 0 {
		t.Fatalf("off: %d %+v", code, d)
	}
	if code := f.do("POST", "/api/mind/connections", map[string]any{"kinds": map[string]bool{"pst": true}}, nil); code != 400 {
		t.Fatalf("unknown kind: %d", code)
	}
	var det struct {
		Counts map[string]int `json:"counts"`
		Folder string         `json:"folder"`
	}
	if code := f.do("POST", "/api/mind/connections/detect", map[string]any{"folder": f.root + "/Documents"}, &det); code != 200 || det.Counts["eml"] != 1 || det.Folder == "" {
		t.Fatalf("detect: %d %+v", code, det)
	}
	f.do("POST", "/api/mind/connections", map[string]any{"kinds": map[string]bool{"ics": true}}, nil)
	for i := 0; i < 100 && len(m.Meetings(time.Time{}, time.Time{}, 0)) == 0; i++ {
		m.ProcessAll()
		time.Sleep(50 * time.Millisecond)
	}
	var ms struct {
		Meetings []struct {
			Name  string   `json:"name"`
			Paths []string `json:"paths"`
		} `json:"meetings"`
	}
	if code := f.do("GET", "/api/mind/connections/meetings?from=2026-03&to=2026-03", nil, &ms); code != 200 || len(ms.Meetings) != 1 || ms.Meetings[0].Name != "Project Alpha kickoff" {
		t.Fatalf("meetings: %d %+v", code, ms)
	}
	if code := f.do("GET", "/api/mind/connections/meetings?from=2027", nil, &ms); code != 200 || len(ms.Meetings) != 0 {
		t.Fatalf("meetings 2027: %d %+v", code, ms)
	}
	// agents: closed
	for _, c := range []struct{ method, path string }{{"GET", "/api/mind/connections"}, {"POST", "/api/mind/connections/detect"}, {"GET", "/api/mind/connections/meetings"}} {
		req := httptest.NewRequest(c.method, c.path, nil)
		req.Header.Set(MCPClientHeader, MCPClientValue)
		if code, e := doErr(t, f.api, req); code != 403 || e.Code != CodeScope {
			t.Errorf("agent %s %s: %d %+v", c.method, c.path, code, e)
		}
	}
	// the entity page has the connection part for the owner only
	var pg struct {
		Conn *struct {
			Kind   string   `json:"kind"`
			Emails []string `json:"emails"`
		} `json:"conn"`
	}
	if code := f.do("GET", "/api/mind/entity?id=e:person:@alice@example.com", nil, &pg); code != 200 || pg.Conn == nil || pg.Conn.Kind != "person" {
		t.Fatalf("entity: %d %+v", code, pg.Conn)
	}
}
