package mind

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestNormEmailAndSubject(t *testing.T) {
	for in, want := range map[string]string{
		"Alice@Example.COM":             "alice@example.com",
		"mailto:bob@example.com":        "bob@example.com",
		"<carol@example.com>":           "carol@example.com",
		"Alice Example":                 "",
		"a@b":                           "",
		"two@example.com x@example.com": "",
		"weird@@example.com":            "",
		"dave+tag@mail.example.com":     "dave+tag@mail.example.com",
		strings.Repeat("a", 300):        "",
		"/O=EXCHANGELABS/CN=RECIPIE":    "",
	} {
		if got := normEmail(in); got != want {
			t.Errorf("normEmail(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"Re: Project Alpha":              "Project Alpha",
		"RE: Fwd: AW: WG: Project Alpha": "Project Alpha",
		"[Team] Re:  Project   Alpha":    "Project Alpha",
		"Re[2]: Budget":                  "Budget",
		"Odp: Rozpočet":                  "Rozpočet",
		"Reply all the things":           "Reply all the things",
	} {
		if got := normSubject(in); got != want {
			t.Errorf("normSubject(%q) = %q, want %q", in, got, want)
		}
	}
}

const sampleEML = "Message-ID: <m3@example.com>\r\n" +
	"In-Reply-To: <m2@example.com>\r\n" +
	"References: <m1@example.com>\r\n <m2@example.com>\r\n" +
	"From: =?UTF-8?Q?Bob_Exampl=C3=A9?= <Bob@example.com>\r\n" +
	"To: \"Alice Example\" <alice@example.com>, carol@example.com\r\n" +
	"Cc: broken <<<, dave@example.com\r\n" +
	"Subject: Re: Project Alpha budget\r\n" +
	"Date: Thu, 05 Mar 2026 08:00:00 +0100\r\n" +
	"\r\n" +
	"Sounds good.\r\n"

func TestParseMailHeaders(t *testing.T) {
	m, err := parseMailHeaders([]byte(sampleEML))
	if err != nil {
		t.Fatal(err)
	}
	if m.MsgID != "<m3@example.com>" || strings.Join(m.Refs, " ") != "<m1@example.com> <m2@example.com>" {
		t.Fatalf("ids %q %q", m.MsgID, m.Refs)
	}
	var got []string
	for _, p := range m.People {
		got = append(got, p.Role+":"+p.Email+":"+p.Name)
	}
	want := "from:bob@example.com:Bob Examplé|to:alice@example.com:Alice Example|to:carol@example.com:|cc:dave@example.com:"
	if strings.Join(got, "|") != want {
		t.Fatalf("people\n got %s\nwant %s", strings.Join(got, "|"), want)
	}
	if m.Date.IsZero() || m.Subject != "Re: Project Alpha budget" {
		t.Fatalf("%v %q", m.Date, m.Subject)
	}
	if _, err := parseMailHeaders([]byte("just some text\nwithout headers")); err == nil {
		t.Fatal("plain text parsed as mail")
	}
}

const sampleICS = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\n" +
	"BEGIN:VTIMEZONE\r\nTZID:Europe/Prague\r\nEND:VTIMEZONE\r\n" +
	"BEGIN:VEVENT\r\n" +
	"UID:evt-1@example.com\r\n" +
	"SUMMARY:Project Alpha kickoff\\, part 1\r\n" +
	"DTSTART;TZID=Europe/Prague:20260304T100000\r\n" +
	"DTEND;TZID=Europe/Prague:20260304T110000\r\n" +
	"LOCATION:Room 1\r\n" +
	"ORGANIZER;CN=Alice Example:mailto:alice@example.com\r\n" +
	"ATTENDEE;CN=\"Bob Example\";ROLE=REQ-PARTICIPANT:mailto:BOB@example.com\r\n" +
	"ATTENDEE;CN=Room:mailto:\r\n" +
	"DESCRIPTION:Agenda:\\n- budget\\n- plan, long line that is\r\n  folded here\r\n" +
	"BEGIN:VALARM\r\nSUMMARY:not the event\r\nTRIGGER:-PT15M\r\nEND:VALARM\r\n" +
	"END:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:evt-2@example.com\r\nSUMMARY:Holiday\r\nDTSTART;VALUE=DATE:20260401\r\nEND:VEVENT\r\n" +
	"END:VCALENDAR\r\n"

func TestParseICS(t *testing.T) {
	evs, err := parseICS([]byte(sampleICS))
	if err != nil || len(evs) != 2 {
		t.Fatalf("%v %+v", err, evs)
	}
	e := evs[0]
	if e.Summary != "Project Alpha kickoff, part 1" || e.Location != "Room 1" || e.UID != "evt-1@example.com" {
		t.Fatalf("%+v", e)
	}
	if !strings.Contains(e.Desc, "folded here") || !strings.Contains(e.Desc, "\n- budget") {
		t.Fatalf("desc %q", e.Desc)
	}
	if e.Start.UTC().Hour() != 9 || e.End.Sub(e.Start) != time.Hour {
		t.Fatalf("times %v %v", e.Start.UTC(), e.End)
	}
	if len(e.People) != 2 || e.People[0].Role != "organizer" || e.People[1].Email != "bob@example.com" || e.People[1].Name != "Bob Example" {
		t.Fatalf("people %+v", e.People)
	}
	if !evs[1].AllDay || evs[1].Start.Day() != 1 {
		t.Fatalf("all-day %+v", evs[1])
	}
	segs := icsSegments(evs)
	if len(segs) != 2 || segs[0].Loc != "event:2026-03-04" || !strings.Contains(segs[0].Text, "Attendees: Bob Example <bob@example.com>") {
		t.Fatalf("segments %+v", segs)
	}
}

func TestParseVCF(t *testing.T) {
	v := "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Alice Example\r\nN:Example;Alice;;;\r\nitem1.EMAIL;TYPE=INTERNET:alice@example.com\r\nEMAIL;TYPE=WORK:a.example@example.org\r\nORG:Example Ltd;Sales\r\nEND:VCARD\r\n" +
		"BEGIN:VCARD\r\nVERSION:2.1\r\nN;CHARSET=UTF-8;ENCODING=QUOTED-PRINTABLE:Vzor=C3=A1k;Ji=C5=99=C3=AD\r\nEMAIL;INTERNET;PREF:jiri@example.com\r\nEND:VCARD\r\n" +
		"BEGIN:VCARD\r\nVERSION:4.0\r\nFN:No Mail\r\nTEL:+1 555 0100\r\nEND:VCARD\r\n"
	cards, err := parseVCF([]byte(v))
	if err != nil || len(cards) != 3 {
		t.Fatalf("%v %+v", err, cards)
	}
	if cards[0].Name != "Alice Example" || strings.Join(cards[0].Emails, ",") != "alice@example.com,a.example@example.org" || cards[0].Org != "Example Ltd Sales" {
		t.Fatalf("%+v", cards[0])
	}
	if cards[1].Name != "Jiří Vzorák" || cards[1].Emails[0] != "jiri@example.com" {
		t.Fatalf("%+v", cards[1])
	}
}

func TestParseVTT(t *testing.T) {
	v := "WEBVTT\r\n\r\nNOTE recorded 2026-03-05\r\n\r\n1\r\n00:00:01.000 --> 00:00:04.000\r\n<v Alice Example>Welcome to the &amp; review</v>\r\n\r\n" +
		"00:06:00.000 --> 00:06:02.500 align:start\r\nBob Example: thanks <b>all</b>\r\n"
	tr, err := parseVTT([]byte(v), "Project Alpha review 2026-03-04.vtt")
	if err != nil {
		t.Fatal(err)
	}
	if tr.Title != "Project Alpha review" || tr.Date.Format("2006-01-02") != "2026-03-04" {
		t.Fatalf("%q %v", tr.Title, tr.Date)
	}
	if strings.Join(tr.Speakers, ",") != "Alice Example,Bob Example" {
		t.Fatalf("speakers %v", tr.Speakers)
	}
	if len(tr.Segments) != 2 || tr.Segments[1].Loc != "at:0:06:00" || !strings.Contains(tr.Segments[0].Text, "Alice Example: Welcome to the & review") {
		t.Fatalf("segments %+v", tr.Segments)
	}
	if tr2, _ := parseVTT([]byte(v), "standup.vtt"); tr2.Date.Format("2006-01-02") != "2026-03-05" {
		t.Fatalf("NOTE date: %v", tr2.Date)
	}
	if _, err := parseVTT([]byte("1\n00:00:01.000 --> x"), "a.vtt"); err == nil {
		t.Fatal("no WEBVTT header accepted")
	}
}

// ---------------------------------------------------------------- the graph

func connEntity(f *fix, typ, name string) *Node {
	f.t.Helper()
	f.m.mu.RLock()
	defer f.m.mu.RUnlock()
	for _, n := range f.m.g.Nodes {
		if n.Kind == KindEntity && n.Type == typ && n.Origin == OriginConnection && n.Name == name {
			c := *n
			return &c
		}
	}
	return nil
}

func connEntities(f *fix, typ string) []string {
	f.m.mu.RLock()
	defer f.m.mu.RUnlock()
	var out []string
	for _, n := range f.m.g.Nodes {
		if n.Kind == KindEntity && n.Type == typ && n.Origin == OriginConnection {
			out = append(out, n.Name)
		}
	}
	sort.Strings(out)
	return out
}

func testMail(id, refs, from, to, subj, date string) string {
	s := "Message-ID: " + id + "\r\n"
	if refs != "" {
		s += "References: " + refs + "\r\n"
	}
	return s + "From: " + from + "\r\nTo: " + to + "\r\nSubject: " + subj + "\r\nDate: " + date + "\r\n\r\nBody of " + subj + "\r\n"
}

func TestConnectionsGraph(t *testing.T) {
	f := newFix(t)
	m1 := f.write("Documents/Mail/1.eml", testMail("<m1@example.com>", "", "Alice Example <alice@example.com>", "Bob Example <bob@example.com>", "Project Alpha budget", "Mon, 02 Mar 2026 09:00:00 +0000"), 0)
	m2 := f.write("Documents/Mail/2.eml", testMail("<m2@example.com>", "<m1@example.com>", "Bob Example <BOB@example.com>", "alice@example.com", "Re: Project Alpha budget", "Tue, 03 Mar 2026 09:00:00 +0000"), 0)
	// a reply that lost its references joins by subject and participant
	m3 := f.write("Documents/Mail/3.eml", testMail("<m3@example.com>", "", "Alice Example <alice@example.com>", "bob@example.com", "AW: Project Alpha budget", "Wed, 04 Mar 2026 09:00:00 +0000"), 0)
	// the same subject among other people is another thread
	m4 := f.write("Documents/Other/4.eml", testMail("<m4@example.com>", "", "Erin <erin@example.org>", "frank@example.org", "Re: Project Alpha budget", "Wed, 04 Mar 2026 10:00:00 +0000"), 0)
	// another Alice (same name, other address) is another person
	m5 := f.write("Documents/Other/5.eml", testMail("<m5@example.com>", "", "Alice Example <alice@example.net>", "frank@example.org", "Lunch", "Thu, 05 Mar 2026 10:00:00 +0000"), 0)
	ics := f.write("Documents/Calendar/alpha.ics", sampleICS, 0)
	vtt := f.write("Documents/Calendar/Project Alpha kickoff 2026-03-04.vtt", "WEBVTT\n\n00:00:01.000 --> 00:00:02.000\n<v Alice Example>Hi\n", 0)
	vcf := f.write("Documents/Contacts/alice.vcf", "BEGIN:VCARD\nVERSION:3.0\nFN:Alice Q. Example\nEMAIL:alice@example.com\nEMAIL:alice.q@example.com\nEND:VCARD\n", 0)
	doc := f.write("Documents/Budget.xlsx", "x", 0)
	f.meta.attrs[doc] = FileMeta{WhereFroms: []string{"Alice Example <alice@example.com>", "message:%3Cm2@example.com%3E"}}
	f.meta.recent = []string{doc}
	f.index()
	f.m.syncMetadata(time.Time{})

	// people: one per address; the card's name wins and joins its second address
	people := connEntities(f, TypePerson)
	if strings.Join(people, "|") != "Alice Example|Alice Q. Example|Bob Example|Erin|frank@example.org" {
		t.Fatalf("people %q", people)
	}
	alice := connEntity(f, TypePerson, "Alice Q. Example")
	if alice.ID != "e:person:@alice@example.com" || !has(alice.Aliases, "alice.q@example.com") {
		t.Fatalf("alice %+v", alice)
	}
	// threads: m1-m3 one thread, m4 its own, m5 its own
	threads := connEntities(f, TypeThread)
	if strings.Join(threads, "|") != "Lunch|Project Alpha budget|Project Alpha budget" {
		t.Fatalf("threads %q", threads)
	}
	tid := func(p string) string {
		for _, a := range f.aboutNames(p) {
			if strings.HasPrefix(a, "thread:") {
				n := f.node(p)
				f.m.mu.RLock()
				defer f.m.mu.RUnlock()
				for _, e := range f.m.g.edgesOf(n.ID, EdgeAbout) {
					if t := f.m.g.Nodes[e.To]; t.Type == TypeThread {
						return t.ID
					}
				}
			}
		}
		return ""
	}
	if a, b, c, d := tid(m1), tid(m2), tid(m3), tid(m4); a == "" || a != b || b != c || d == a {
		t.Fatalf("thread ids %s %s %s %s", a, b, c, d)
	}
	_ = m5
	// meetings: the ics events, and the transcript joined the kickoff
	meetings := connEntities(f, TypeMeeting)
	if strings.Join(meetings, "|") != "Holiday|Project Alpha kickoff, part 1" {
		t.Fatalf("meetings %q", meetings)
	}
	if !has(f.aboutNames(vtt), "meeting:Project Alpha kickoff, part 1") || !has(f.aboutNames(ics), "person:Bob Example") {
		t.Fatalf("vtt %v ics %v", f.aboutNames(vtt), f.aboutNames(ics))
	}
	// a file saved from a mail links to its sender and the thread
	if a := f.aboutNames(doc); !has(a, "person:Alice Q. Example") || !has(a, "thread:Project Alpha budget") {
		t.Fatalf("saved attachment %v", a)
	}
	if !has(f.aboutNames(vcf), "person:Alice Q. Example") {
		t.Fatalf("vcf %v", f.aboutNames(vcf))
	}

	// person page
	pg, err := f.m.Entity(alice.ID, "")
	if err != nil || pg.Conn == nil || pg.Conn.Kind != "person" {
		t.Fatalf("%v %+v", err, pg.Conn)
	}
	if pg.Conn.Mails != 3 || pg.Conn.Sent != 1 || pg.Conn.Contacts != 1 || len(pg.Conn.Meetings) != 1 || len(pg.Conn.Threads) != 1 {
		t.Fatalf("person page %+v", pg.Conn)
	}
	// thread view: messages in date order
	th, _ := f.m.Entity(tid(m1), "")
	if th.Conn == nil || len(th.Conn.Messages) != 3 || th.Conn.Messages[0].Path != m1 || th.Conn.Messages[2].Path != m3 {
		t.Fatalf("thread page %+v", th.Conn)
	}
	if strings.Join(th.List.Paths, "|") != strings.Join([]string{doc, m3, m2, m1}, "|") { // by sent date, not mtime
		t.Fatalf("listing %v", th.List.Paths)
	}
	// meetings by date
	ms := f.m.Meetings(time.Time{}, time.Time{}, 0)
	if len(ms) != 2 || ms[0].Name != "Holiday" || len(ms[1].Paths) != 2 {
		t.Fatalf("meetings %+v", ms)
	}
	// agents never get the connection part
	ag, _ := f.m.Entity(alice.ID, "", func(string) bool { return true })
	if ag.Conn != nil {
		t.Fatal("agent got the connection part")
	}
	// names never link files by name: a file named after a person or a subject
	named := f.write("Documents/Alice Example Lunch notes.txt", "x", 0)
	f.index()
	for _, a := range f.aboutNames(named) {
		if strings.HasPrefix(a, "person:Alice") || strings.HasPrefix(a, "thread:") {
			t.Fatalf("linked by name: %v", f.aboutNames(named))
		}
	}

	// detect
	d, err := f.m.Detect("")
	if err != nil || d.Counts["eml"] != 5 || d.Counts["ics"] != 1 || d.People != 5 || d.Meetings != 2 || len(d.Places) == 0 {
		t.Fatalf("detect %+v %v", d, err)
	}
	pick := filepath.Join(t.TempDir(), "Export")
	os.MkdirAll(filepath.Join(pick, "Inbox"), 0o755)
	os.MkdirAll(filepath.Join(pick, ".hidden"), 0o755)
	os.WriteFile(filepath.Join(pick, "Inbox", "a.msg"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(pick, "Inbox", "b.eml"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(pick, ".hidden", "c.eml"), []byte("x"), 0o644)
	d, err = f.m.Detect(pick)
	if err != nil || d.Counts["msg"] != 1 || d.Counts["eml"] != 1 || d.Watched {
		t.Fatalf("detect folder %+v %v", d, err)
	}

	// turning mail off removes people, threads and the attachment links
	if _, err := f.m.SetConnKinds(map[string]bool{"eml": false}); err != nil {
		t.Fatal(err)
	}
	if th := connEntities(f, TypeThread); len(th) != 0 {
		t.Fatalf("threads after off: %v", th)
	}
	if a := f.aboutNames(doc); has(a, "person:Alice Q. Example") {
		t.Fatalf("attachment link after off: %v", a)
	}
	if !has(connEntities(f, TypePerson), "Alice Q. Example") { // still known from the card
		t.Fatalf("people after off: %v", connEntities(f, TypePerson))
	}
	// the setting survives a restart; on again rebuilds
	f.reopen()
	if f.m.ConnKindOn("eml") {
		t.Fatal("eml on after reopen")
	}
	if _, err := f.m.SetConnKinds(map[string]bool{"eml": true}); err != nil {
		t.Fatal(err)
	}
	f.m.ProcessAll()
	if th := connEntities(f, TypeThread); len(th) != 3 {
		t.Fatalf("threads after on: %v", th)
	}
	// the index survives a reopen: a new reply joins the known thread
	f.reopen()
	m6 := f.write("Documents/Mail/6.eml", testMail("<m6@example.com>", "<m1@example.com> <m3@example.com>", "bob@example.com", "alice@example.com", "Re: Project Alpha budget", "Fri, 06 Mar 2026 09:00:00 +0000"), 0)
	f.index()
	if tid(m6) != tid(m1) {
		t.Fatalf("reply after reopen: %s vs %s", tid(m6), tid(m1))
	}
	if _, err := f.m.SetConnKinds(map[string]bool{"pst": true}); err == nil {
		t.Fatal("unknown kind accepted")
	}
}

func TestConnectionsPurgeOnForget(t *testing.T) {
	f := newFix(t)
	f.write("Documents/Mail/1.eml", testMail("<m1@example.com>", "", "Alice Example <alice@example.com>", "bob@example.com", "Project Alpha", "Mon, 02 Mar 2026 09:00:00 +0000"), 0)
	f.write("Documents/Cal/a.ics", sampleICS, 0)
	f.index()
	if len(connEntities(f, TypePerson)) == 0 || len(connEntities(f, TypeMeeting)) == 0 {
		t.Fatal("nothing made")
	}
	f.m.purgeWith(func(p string) bool { return within(p, f.docs) }, func(p string) bool { return within(p, f.docs) }, f.m.newPurgeSel(f.docs, false), false)
	for _, typ := range []string{TypePerson, TypeThread, TypeMeeting} {
		if l := connEntities(f, typ); len(l) != 0 {
			t.Fatalf("%s left after purge: %v", typ, l)
		}
	}
}
