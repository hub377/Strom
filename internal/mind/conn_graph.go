package mind

// Local connections (DESIGN §19.20): mail (.eml, .msg), calendars (.ics),
// contacts (.vcf) and meeting transcripts (.vtt) in the folders Strom Mind
// reads become people, threads and meetings in the graph. No account, no
// network: only files on this Mac, under the same privacy levels as every
// other file (an Off folder is never read; its items are purged with it).
//
//   - A person is one e-mail address (normEmail). People are linked across
//     sources by address only, never by a name: two "Alice" with different
//     addresses stay two people, and a person's display name never links a
//     file by name (Graph.indexNode). A contact card with several addresses
//     joins them.
//   - A thread follows Message-ID, In-Reply-To and References; a reply that
//     lost its references joins the thread with the same subject (reply and
//     forward markers stripped) when it shares a participant.
//   - A meeting is a calendar event (UID and recurrence) or a transcript; a
//     transcript joins the event of the same day whose title it shares.
//
// Everything is kept in the graph itself: the file node's Conn and the
// entity nodes, linked by "about" edges from the files (never entity to
// entity), so the purge of a folder (p2b_purge.go) forgets them like every
// other derived fact. The message-id index is rebuilt in memory.

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"strom/internal/store"
)

// OriginConnection marks entities made from local connections.
const OriginConnection = "connection"

// EvConn is the evidence kind of links made from local connections.
const EvConn = "connection"

// ConnKinds are the file kinds of local connections (extensions).
var ConnKinds = []string{"eml", "msg", "ics", "vcf", "vtt"}

func isConnKind(ext string) bool { return containsStr(ConnKinds, ext) }

// ConnMeta is what a connection file holds, kept on its file node.
type ConnMeta struct {
	Kind    string   `json:"k"`              // mail|calendar|contact|transcript
	MsgID   string   `json:"mid,omitempty"`  // mail
	Refs    []string `json:"refs,omitempty"` // mail: root first
	Subject string   `json:"subj,omitempty"` // mail subject, transcript title
	From    string   `json:"from,omitempty"` // mail sender's address
	Name    string   `json:"name,omitempty"` // sender's display name
	Date    int64    `json:"date,omitempty"` // unix ms: sent, meeting day
	N       int      `json:"n,omitempty"`    // events or contacts in the file
}

// fileWhen is the date a file is listed by: a mail's sent date, a
// transcript's meeting day, else its modification time.
func fileWhen(n *Node) int64 {
	if n.Conn != nil && n.Conn.Date > 0 {
		return n.Conn.Date
	}
	return n.Mtime
}

// ------------------------------------------------------------- settings

var connSpec = store.Spec{Name: "Strom Mind connections", Version: 1, Indent: true}

type connSettings struct {
	// Off lists the kinds the owner turned off (all are on by default).
	Off []string `json:"off"`
}

type connState struct {
	mu       sync.Mutex
	loaded   bool
	settings connSettings
}

func (m *Mind) conn() *connState {
	cs := &m.connSt
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if !cs.loaded {
		cs.loaded = true
		_, err := store.Load(filepath.Join(m.dir, "connections.json"), connSpec, func(b []byte) error {
			var s connSettings
			if err := json.Unmarshal(b, &s); err != nil {
				return err
			}
			cs.settings = s
			return nil
		})
		if err != nil {
			logf("mind: connections.json: %v", err)
		}
	}
	return cs
}

// ConnKindOn reports whether connections are made from files of ext.
func (m *Mind) ConnKindOn(ext string) bool {
	if !isConnKind(ext) {
		return false
	}
	cs := m.conn()
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return !containsStr(cs.settings.Off, ext)
}

// ConnKindsOn returns kind → on.
func (m *Mind) ConnKindsOn() map[string]bool {
	out := map[string]bool{}
	for _, k := range ConnKinds {
		out[k] = m.ConnKindOn(k)
	}
	return out
}

// SetConnKinds turns kinds on or off (unknown kinds are an error). Turning
// a kind off removes the people, threads and meetings made from its files
// at once; turning it on reads its files again in the background.
func (m *Mind) SetConnKinds(kinds map[string]bool) (map[string]bool, error) {
	for k := range kinds {
		if !isConnKind(k) {
			return nil, errBad("unknown connection kind %q", k)
		}
	}
	cs := m.conn()
	cs.mu.Lock()
	prev := append([]string{}, cs.settings.Off...)
	off := []string{}
	for _, k := range ConnKinds {
		on, given := kinds[k]
		if (given && !on) || (!given && containsStr(prev, k)) {
			off = append(off, k)
		}
	}
	cs.settings.Off = off
	err := store.SaveJSON(filepath.Join(m.dir, "connections.json"), connSpec, cs.settings)
	if err != nil {
		cs.settings.Off = prev
	}
	cs.mu.Unlock()
	if err != nil {
		return nil, err
	}
	var turnedOn, turnedOff []string
	for _, k := range ConnKinds {
		was, is := !containsStr(prev, k), !containsStr(off, k)
		switch {
		case is && !was:
			turnedOn = append(turnedOn, k)
		case was && !is:
			turnedOff = append(turnedOff, k)
		}
	}
	if len(turnedOff) > 0 {
		m.mu.Lock()
		for _, n := range m.g.Nodes {
			if n.Kind == KindFile && containsStr(turnedOff, extOf(n.Name)) {
				m.connClearLocked(n)
			}
		}
		// a file saved from a mail links to its sender and thread only
		// while mail connections are on
		if containsStr(turnedOff, "eml") || containsStr(turnedOff, "msg") {
			for _, n := range m.g.Nodes {
				if n.Kind == KindFile && n.Conn == nil && len(n.WhereFroms) > 0 {
					m.connClearLocked(n)
				}
			}
		}
		m.dirty = true
		m.mu.Unlock()
	}
	if len(turnedOn) > 0 {
		m.mu.Lock()
		var ids []string
		for _, n := range m.g.Nodes {
			if n.Kind == KindFile && n.Gone == 0 && (containsStr(turnedOn, extOf(n.Name)) || len(n.WhereFroms) > 0) {
				n.IdxAt = 0
				ids = append(ids, n.ID)
			}
		}
		m.mu.Unlock()
		sort.Strings(ids)
		for _, id := range ids {
			m.q.push(id, PriorityNew)
		}
	}
	if len(turnedOn)+len(turnedOff) > 0 {
		m.emit("graph", nil)
	}
	return m.ConnKindsOn(), nil
}

// ------------------------------------------------------------- reading a file

// connResult is what one connection file yielded.
type connResult struct {
	Kind   string
	Mail   *connMail
	Events []connEvent
	Cards  []connCard
	Tr     *connTranscript
}

// connParseFile reads path (ext one of ConnKinds) for its connections. It
// runs like the Go extractors: in an extractor slot, under the extraction
// timeout, with a panic turned into an error.
func connParseFile(ctx context.Context, path, ext string, mtime int64) (*connResult, error) {
	ctx, cancel := context.WithTimeout(ctx, ExtractTimeout)
	defer cancel()
	type res struct {
		r   *connResult
		err error
	}
	ch := make(chan res, 1)
	select {
	case goExtractSlots <- struct{}{}:
	case <-ctx.Done():
		return nil, errors.New("reading timed out")
	}
	go func() {
		defer func() { <-goExtractSlots }()
		defer func() {
			if r := recover(); r != nil {
				ch <- res{err: fmt.Errorf("reader failed: %v", r)}
			}
		}()
		r, err := connParse(path, ext, mtime)
		ch <- res{r, err}
	}()
	select {
	case r := <-ch:
		return r.r, r.err
	case <-ctx.Done():
		return nil, errors.New("reading timed out")
	}
}

func connParse(path, ext string, mtime int64) (*connResult, error) {
	limit := min(MaxExtractFile, 4*MaxExtractText)
	switch ext {
	case "eml":
		limit = maxConnHeader
	case "msg":
		limit = MaxExtractFile
	}
	b, err := readLimited(path, limit)
	if err != nil {
		return nil, err
	}
	return connParseBytes(b, ext, filepath.Base(path), mtime)
}

// connParseBytes parses the content of a connection file.
func connParseBytes(b []byte, ext, name string, mtime int64) (*connResult, error) {
	switch ext {
	case "eml":
		m, err := parseMailHeaders(b)
		if err != nil {
			return nil, err
		}
		return &connResult{Kind: "mail", Mail: m}, nil
	case "msg":
		m, err := parseMSG(b)
		if err != nil {
			return nil, err
		}
		return &connResult{Kind: "mail", Mail: m}, nil
	case "ics":
		evs, err := parseICS(b)
		if err != nil {
			return nil, err
		}
		return &connResult{Kind: "calendar", Events: evs}, nil
	case "vcf":
		cards, err := parseVCF(b)
		if err != nil {
			return nil, err
		}
		return &connResult{Kind: "contact", Cards: cards}, nil
	case "vtt":
		tr, err := parseVTT(b, name)
		if err != nil {
			return nil, err
		}
		if tr.Date.IsZero() && mtime > 0 {
			t := time.UnixMilli(mtime)
			tr.Date = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
		}
		return &connResult{Kind: "transcript", Tr: tr}, nil
	}
	return nil, ErrNotSupported
}

// extractConn is the text extractor of .msg, .ics, .vcf and .vtt (the
// passage index; .eml has its own).
func extractConn(path, kind string) ([]Segment, error) {
	limit := min(MaxExtractFile, 4*MaxExtractText)
	if kind == "msg" {
		limit = MaxExtractFile
	}
	b, err := readLimited(path, limit)
	if err != nil {
		return nil, err
	}
	r, err := connParseBytes(b, kind, filepath.Base(path), 0)
	if err != nil {
		return nil, err
	}
	switch kind {
	case "msg":
		return msgSegments(r.Mail), nil
	case "ics":
		return icsSegments(r.Events), nil
	case "vcf":
		return vcfSegments(r.Cards), nil
	case "vtt":
		return r.Tr.Segments, nil
	}
	return nil, ErrNotSupported
}

// ------------------------------------------------------------- the graph

// connIndex is the in-memory index of the connection entities, rebuilt from
// the graph when it is first needed after a load.
type connIndex struct {
	g       *Graph
	msg     map[string]string   // message id → thread id
	subject map[string][]string // folded thread subject → thread ids
	email   map[string]string   // address → person id
	day     map[string][]string // local day "2006-01-02" → meeting ids
}

func meetingDay(ms int64) string { return time.UnixMilli(ms).Format("2006-01-02") }

func (ix *connIndex) addDay(n *Node) {
	if n.When == 0 {
		return
	}
	d := meetingDay(n.When)
	if !containsStr(ix.day[d], n.ID) {
		ix.day[d] = append(ix.day[d], n.ID)
	}
}

// connIdxLocked returns the index (m.mu held for writing, or for reading
// together with connIxMu).
func (m *Mind) connIdxLocked() *connIndex {
	if ix := m.connIx; ix != nil && ix.g == m.g {
		return ix
	}
	ix := &connIndex{g: m.g, msg: map[string]string{}, subject: map[string][]string{}, email: map[string]string{}, day: map[string][]string{}}
	ix.rebuildPeople()
	for _, n := range m.g.Nodes {
		if n.Kind == KindEntity && n.Type == TypeMeeting && n.Origin == OriginConnection {
			ix.addDay(n)
		}
		if n.Kind == KindEntity && n.Type == TypeThread && n.Origin == OriginConnection {
			k := Fold(n.Name)
			ix.subject[k] = append(ix.subject[k], n.ID)
		}
		if n.Kind != KindFile || n.Conn == nil || n.Conn.Kind != "mail" {
			continue
		}
		for _, e := range m.g.edgesOf(n.ID, EdgeAbout) {
			if t := m.g.Nodes[e.To]; e.From == n.ID && t != nil && t.Type == TypeThread {
				for _, id := range append([]string{n.Conn.MsgID}, n.Conn.Refs...) {
					if id != "" {
						ix.msg[id] = t.ID
					}
				}
			}
		}
	}
	m.connIx = ix
	return ix
}

func (ix *connIndex) rebuildPeople() {
	ix.email = map[string]string{}
	for _, n := range ix.g.Nodes {
		if n.Kind != KindEntity || n.Type != TypePerson {
			continue
		}
		for _, a := range n.Aliases {
			if e := normEmail(a); e != "" {
				if cur, ok := ix.email[e]; !ok || (n.Origin == OriginConnection && cur > n.ID) {
					ix.email[e] = n.ID
				}
			}
		}
	}
}

// person returns the person entity of an address, or nil.
func (ix *connIndex) person(email string) *Node {
	id, ok := ix.email[email]
	if !ok {
		if n := ix.g.Nodes[personID(email)]; n != nil && n.Kind == KindEntity {
			ix.email[email] = n.ID
			return n
		}
		return nil
	}
	n := ix.g.Nodes[id]
	if n == nil || !containsFold(n.Aliases, email) {
		// a merge or a purge moved it: look again
		ix.rebuildPeople()
		if n = ix.g.Nodes[ix.email[email]]; n == nil {
			delete(ix.email, email)
			return nil
		}
	}
	return n
}

func personID(email string) string { return "e:person:@" + email }

func shortHash(s string) string {
	h := sha1.Sum([]byte(s))
	return hex.EncodeToString(h[:8])
}

// connClearLocked removes what local connections linked to file n: its
// connection links (the owner's own links stay) and the connection
// entities that no other file keeps.
func (m *Mind) connClearLocked(n *Node) {
	n.Conn = nil
	var targets []string
	for _, e := range m.g.edgesOf(n.ID, EdgeAbout) {
		t := m.g.Nodes[e.To]
		if e.From != n.ID || t == nil || e.Source == SrcUser {
			continue
		}
		if t.Origin == OriginConnection || hasEvidence(e, EvConn) {
			m.g.removeEdgeKey(edgeKey(e.Kind, e.From, e.To))
			targets = append(targets, t.ID)
		}
	}
	m.connDropOrphansLocked(targets)
}

func hasEvidence(e *Edge, kind string) bool {
	for _, ev := range e.Evidence {
		if ev.Kind == kind {
			return true
		}
	}
	return false
}

// connDropOrphansLocked removes connection entities left without links.
func (m *Mind) connDropOrphansLocked(ids []string) {
	for _, id := range ids {
		if t := m.g.Nodes[id]; t != nil && t.Origin == OriginConnection && !t.Confirmed && len(m.g.edgesOf(id)) == 0 {
			m.g.remove(id)
		}
	}
}

// connApplyLocked links file n to the people, thread and meetings of r
// (nil: a file that is no connection item, or one whose kind is off). A
// file saved from a mail (its "where from" names a sender or a message)
// is linked to that sender and thread when they are known.
func (m *Mind) connApplyLocked(n *Node, r *connResult, now int64) {
	m.connClearLocked(n)
	ix := m.connIdxLocked()
	link := func(e *Node, w float64, text string) {
		if e == nil || m.never["block|"+n.ID+"|"+e.ID] {
			return
		}
		m.g.setEdge(EdgeAbout, n.ID, e.ID, w, SrcInferred, now, Evidence{Kind: EvConn, Text: text, Time: now})
	}
	if r == nil {
		if (m.ConnKindOn("eml") || m.ConnKindOn("msg")) && len(n.WhereFroms) > 0 {
			m.connWhereFromLocked(n, ix, link)
		}
		return
	}
	switch r.Kind {
	case "mail":
		ml := r.Mail
		meta := &ConnMeta{Kind: "mail", MsgID: ml.MsgID, Refs: ml.Refs, Subject: truncateUTF8(ml.Subject, 300)}
		if !ml.Date.IsZero() {
			meta.Date = ml.Date.UnixMilli()
		}
		for _, p := range ml.People {
			if p.Role == "from" {
				meta.From, meta.Name = p.Email, p.Name
			}
		}
		n.Conn = meta
		for _, p := range ml.People {
			w, how := 0.8, "To"
			switch p.Role {
			case "from":
				w, how = 0.9, "From"
			case "cc":
				w, how = 0.6, "Cc"
			}
			link(m.connPersonLocked(ix, []string{p.Email}, p.Name, false, now), w, how+": "+personText(p))
		}
		if t := m.connThreadLocked(ix, n, ml, now); t != nil {
			link(t, 0.9, "message in the thread “"+t.Name+"”")
		}
	case "calendar":
		n.Conn = &ConnMeta{Kind: "calendar", N: len(r.Events)}
		seen := map[string]bool{}
		for _, ev := range r.Events {
			mt := m.connMeetingLocked(ix, ev, now)
			link(mt, 0.9, "event “"+mt.Name+"”"+whenText(mt.When))
			for _, p := range ev.People {
				if seen[p.Email] {
					continue
				}
				seen[p.Email] = true
				how := "Attendee"
				if p.Role == "organizer" {
					how = "Organizer"
				}
				link(m.connPersonLocked(ix, []string{p.Email}, p.Name, false, now), 0.8, how+": "+personText(p))
			}
		}
	case "contact":
		n.Conn = &ConnMeta{Kind: "contact", N: len(r.Cards)}
		for _, c := range r.Cards {
			if len(c.Emails) == 0 {
				continue // a card without an address links to nobody
			}
			link(m.connPersonLocked(ix, c.Emails, c.Name, true, now), 1, "contact card "+firstNonEmpty(c.Name, c.Emails[0]))
		}
	case "transcript":
		tr := r.Tr
		n.Conn = &ConnMeta{Kind: "transcript", Subject: truncateUTF8(tr.Title, 300), Date: tr.Date.UnixMilli()}
		mt := m.connTranscriptMeetingLocked(ix, tr, now)
		link(mt, 0.9, "transcript of “"+mt.Name+"”"+whenText(mt.When))
	}
}

func whenText(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return " on " + time.UnixMilli(ms).Format("2 Jan 2006")
}

// connPersonLocked returns the person of emails (the first address names a
// new one), creating it when needed. A contact card's name is preferred to
// a name from a mail; a name the owner gave stays.
func (m *Mind) connPersonLocked(ix *connIndex, emails []string, name string, card bool, now int64) *Node {
	var p *Node
	for _, e := range emails {
		if p = ix.person(e); p != nil {
			break
		}
	}
	if p == nil {
		if len(emails) == 0 {
			return nil
		}
		p = &Node{ID: personID(emails[0]), Kind: KindEntity, Type: TypePerson, Name: firstNonEmpty(name, emails[0]),
			Aliases: []string{emails[0]}, Origin: OriginConnection, Created: now}
		m.g.put(p)
		ix.email[emails[0]] = p.ID
	}
	for _, e := range emails {
		if other, ok := ix.email[e]; ok && other != p.ID && m.g.Nodes[other] != nil {
			continue // another person already has this address: never merged silently
		}
		if !containsFold(p.Aliases, e) {
			p.Aliases = append(p.Aliases, e)
			m.g.indexNode(p)
		}
		ix.email[e] = p.ID
	}
	if name != "" && !p.Confirmed && p.Origin == OriginConnection {
		if normEmail(p.Name) != "" || (card && p.Name != name) {
			p.Name = name
			m.g.indexNode(p)
		}
	}
	return p
}

// connThreadLocked returns the thread of mail ml (file n), creating it or
// joining threads that this mail shows to be one.
func (m *Mind) connThreadLocked(ix *connIndex, n *Node, ml *connMail, now int64) *Node {
	subj := normSubject(ml.Subject)
	ids := append([]string{}, ml.Refs...)
	if ml.MsgID != "" {
		ids = append(ids, ml.MsgID)
	}
	var found []string
	for _, id := range ids {
		if t := ix.msg[id]; t != "" && m.g.Nodes[t] != nil && !containsStr(found, t) {
			found = append(found, t)
		}
	}
	// a reply without references (or whose references are unknown): the
	// thread with the same subject that shares a participant
	if len(found) == 0 && subj != "" && (len(ml.Refs) == 0 || normSubject(ml.Subject) != strings.TrimSpace(ml.Subject)) {
		for _, tid := range ix.subject[Fold(subj)] {
			if t := m.g.Nodes[tid]; t != nil && m.connSharesPersonLocked(tid, ml.People) {
				found = append(found, tid)
				break
			}
		}
	}
	var t *Node
	if len(found) > 0 {
		sort.Strings(found)
		t = m.g.Nodes[found[0]]
		for _, other := range found[1:] {
			m.connMergeThreadLocked(ix, t, m.g.Nodes[other], now)
		}
	} else {
		key := ""
		switch {
		case len(ml.Refs) > 0:
			key = ml.Refs[0]
		case ml.MsgID != "":
			key = ml.MsgID
		case subj != "":
			key = "subject:" + Fold(subj)
		default:
			return nil
		}
		id := "e:thread:" + shortHash(key)
		if t = m.g.Nodes[id]; t == nil {
			t = &Node{ID: id, Kind: KindEntity, Type: TypeThread, Name: firstNonEmpty(subj, "(no subject)"), Origin: OriginConnection, Created: now}
			m.g.put(t)
			k := Fold(t.Name)
			ix.subject[k] = append(ix.subject[k], t.ID)
		}
	}
	for _, id := range ids {
		ix.msg[id] = t.ID
	}
	if d := ml.Date.UnixMilli(); !ml.Date.IsZero() && d > t.When {
		t.When = d
	}
	return t
}

// connSharesPersonLocked reports whether a mail of thread tid has one of
// ps among its people.
func (m *Mind) connSharesPersonLocked(tid string, ps []connPerson) bool {
	want := map[string]bool{}
	for _, p := range ps {
		want[p.Email] = true
	}
	for _, e := range m.g.edgesOf(tid, EdgeAbout) {
		for _, pe := range m.g.edgesOf(e.From, EdgeAbout) {
			if p := m.g.Nodes[pe.To]; pe.From == e.From && p != nil && p.Type == TypePerson {
				for _, a := range p.Aliases {
					if want[strings.ToLower(a)] {
						return true
					}
				}
			}
		}
	}
	return false
}

// connMergeThreadLocked moves the mails of thread b to thread a.
func (m *Mind) connMergeThreadLocked(ix *connIndex, a, b *Node, now int64) {
	if a == nil || b == nil || a.ID == b.ID {
		return
	}
	for _, e := range m.g.edgesOf(b.ID) {
		if e.Kind == EdgeAbout && e.To == b.ID {
			m.g.setEdge(EdgeAbout, e.From, a.ID, e.Weight, e.Source, now, e.Evidence...)
		}
	}
	if b.When > a.When {
		a.When = b.When
	}
	for k, v := range ix.msg {
		if v == b.ID {
			ix.msg[k] = a.ID
		}
	}
	m.g.remove(b.ID)
}

// connMeetingLocked returns the meeting of a calendar event.
func (m *Mind) connMeetingLocked(ix *connIndex, ev connEvent, now int64) *Node {
	key := ev.UID
	if key == "" {
		key = "summary:" + Fold(ev.Summary)
	}
	if ev.Recur != "" {
		key += "|" + ev.Recur
	} else if ev.UID == "" || !ev.Start.IsZero() {
		key += "|" + ev.Start.UTC().Format("20060102T1504")
	}
	id := "e:meeting:" + shortHash(key)
	mt := m.g.Nodes[id]
	if mt == nil {
		mt = &Node{ID: id, Kind: KindEntity, Type: TypeMeeting, Origin: OriginConnection, Created: now}
		m.g.put(mt)
	}
	if !mt.Confirmed {
		mt.Name = firstNonEmpty(ev.Summary, "Meeting")
	}
	if !ev.Start.IsZero() {
		mt.When = ev.Start.UnixMilli()
	}
	if !ev.End.IsZero() {
		mt.Until = ev.End.UnixMilli()
	}
	mt.Place = ev.Location
	mt.People = mt.People[:0]
	for _, p := range ev.People {
		mt.People = append(mt.People, p.Email)
	}
	ix.addDay(mt)
	// a transcript read before its event had a meeting of its own: it
	// joins the event now
	if mt.When != 0 {
		tt := Tokens(mt.Name)
		for _, id := range ix.day[meetingDay(mt.When)] {
			o := m.g.Nodes[id]
			if o == nil || o.ID == mt.ID || !strings.HasPrefix(o.ID, transcriptMeetingPrefix) || titleOverlap(Tokens(o.Name), tt) < 0.5 {
				continue
			}
			for _, e := range m.g.edgesOf(o.ID) {
				if e.Kind == EdgeAbout && e.To == o.ID {
					m.g.setEdge(EdgeAbout, e.From, mt.ID, e.Weight, e.Source, now, e.Evidence...)
				}
			}
			m.g.remove(o.ID)
		}
	}
	return mt
}

// transcriptMeetingPrefix starts the id of a meeting known only from a
// transcript.
const transcriptMeetingPrefix = "e:meeting:t"

// connTranscriptMeetingLocked returns the meeting of a transcript: the
// calendar event of the same day that shares its title, else a meeting of
// its own (title and day).
func (m *Mind) connTranscriptMeetingLocked(ix *connIndex, tr *connTranscript, now int64) *Node {
	day := meetingDay(tr.Date.UnixMilli())
	tt := Tokens(tr.Title)
	var best *Node
	bestScore := 0.0
	for _, id := range ix.day[day] {
		n := m.g.Nodes[id]
		if n == nil || strings.HasPrefix(n.ID, transcriptMeetingPrefix) {
			continue
		}
		if s := titleOverlap(tt, Tokens(n.Name)); s > bestScore || (s == bestScore && best != nil && n.ID < best.ID) {
			best, bestScore = n, s
		}
	}
	if best != nil && bestScore >= 0.5 {
		return best
	}
	title := firstNonEmpty(tr.Title, "Meeting")
	id := transcriptMeetingPrefix + shortHash(day+"|"+Fold(title))
	mt := m.g.Nodes[id]
	if mt == nil {
		mt = &Node{ID: id, Kind: KindEntity, Type: TypeMeeting, Name: title, Origin: OriginConnection, Created: now, When: tr.Date.UnixMilli()}
		m.g.put(mt)
		ix.addDay(mt)
	}
	return mt
}

// titleOverlap: the share of the shorter title's words found in the other.
func titleOverlap(a, b []string) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	set := map[string]bool{}
	for _, t := range b {
		set[t] = true
	}
	hit := 0
	for _, t := range a {
		if set[t] {
			hit++
		}
	}
	return float64(hit) / float64(len(a))
}

// connWhereFromLocked links a file saved from a mail (macOS keeps the
// sender and a message: link in its "where from") to the sender and the
// thread, when Strom Mind knows them from a mail; it creates nobody.
func (m *Mind) connWhereFromLocked(n *Node, ix *connIndex, link func(*Node, float64, string)) {
	for _, wf := range n.WhereFroms {
		if len(wf) > 2048 {
			continue
		}
		if strings.HasPrefix(strings.ToLower(wf), "message:") {
			raw, err := url.PathUnescape(wf[len("message:"):])
			if err != nil {
				continue
			}
			if id := normMsgID(raw); id != "" {
				if t := m.g.Nodes[ix.msg[id]]; t != nil {
					link(t, 0.7, "saved from a mail in the thread “"+t.Name+"”")
				}
			}
			continue
		}
		for _, a := range emailRe.FindAllString(wf, 4) {
			if e := normEmail(a); e != "" {
				if p := ix.person(e); p != nil {
					link(p, 0.7, "saved from a mail from "+e)
				}
			}
		}
	}
}

// ------------------------------------------------------------- views

// ConnRef names a person, thread or meeting.
type ConnRef struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
	When  int64  `json:"when,omitempty"`
	Count int    `json:"count,omitempty"`
}

// ConnMessage is one mail of a thread.
type ConnMessage struct {
	Path     string `json:"path"`
	Subject  string `json:"subject,omitempty"`
	From     string `json:"from,omitempty"`
	FromName string `json:"fromName,omitempty"`
	Date     int64  `json:"date,omitempty"`
}

// ConnInfo is the connection part of an entity page.
type ConnInfo struct {
	Kind     string        `json:"kind"` // person|thread|meeting
	Emails   []string      `json:"emails,omitempty"`
	Mails    int           `json:"mails"`
	Meetings []ConnRef     `json:"meetings"`
	Threads  []ConnRef     `json:"threads"`
	Sent     int           `json:"sent"`     // files saved from their mails
	Contacts int           `json:"contacts"` // contact cards
	Messages []ConnMessage `json:"messages"` // thread
	People   []ConnRef     `json:"people"`   // thread participants, meeting attendees
	When     int64         `json:"when,omitempty"`
	Until    int64         `json:"until,omitempty"`
	Place    string        `json:"place,omitempty"`
}

const connListMax = 200

// connInfoLocked returns the connection part of entity n's page (nil for
// other entities).
func (m *Mind) connInfoLocked(n *Node) *ConnInfo {
	if n == nil || n.Kind != KindEntity {
		return nil
	}
	// a reader (m.mu held for reading): the index is built and looked up
	// under its own lock
	m.connIxMu.Lock()
	defer m.connIxMu.Unlock()
	ix := m.connIdxLocked()
	switch {
	case n.Type == TypePerson:
		var emails []string
		for _, a := range n.Aliases {
			if e := normEmail(a); e != "" {
				emails = append(emails, e)
			}
		}
		if len(emails) == 0 {
			return nil
		}
		ci := &ConnInfo{Kind: "person", Emails: emails, Meetings: []ConnRef{}, Threads: []ConnRef{}, Messages: []ConnMessage{}, People: []ConnRef{}}
		threads := map[string]int{}
		for _, e := range m.g.edgesOf(n.ID, EdgeAbout) {
			f := m.g.Nodes[e.From]
			if e.To != n.ID || f == nil || f.Kind != KindFile || f.Gone != 0 {
				continue
			}
			switch {
			case f.Conn == nil:
				if hasEvidence(e, EvConn) {
					ci.Sent++
				}
			case f.Conn.Kind == "mail":
				ci.Mails++
				for _, te := range m.g.edgesOf(f.ID, EdgeAbout) {
					if t := m.g.Nodes[te.To]; te.From == f.ID && t != nil && t.Type == TypeThread {
						threads[t.ID]++
					}
				}
			case f.Conn.Kind == "contact":
				ci.Contacts++
			}
		}
		for id, c := range threads {
			t := m.g.Nodes[id]
			ci.Threads = append(ci.Threads, ConnRef{ID: id, Name: t.Name, When: t.When, Count: c})
		}
		ci.Threads = sortRefs(ci.Threads)
		for _, mt := range m.g.Nodes {
			if mt.Kind == KindEntity && mt.Type == TypeMeeting && len(m.g.filesOf(mt.ID, 0)) > 0 {
				for _, e := range emails {
					if containsStr(mt.People, e) {
						ci.Meetings = append(ci.Meetings, ConnRef{ID: mt.ID, Name: mt.Name, When: mt.When})
						break
					}
				}
			}
		}
		ci.Meetings = sortRefs(ci.Meetings)
		return ci
	case n.Type == TypeThread && n.Origin == OriginConnection:
		ci := &ConnInfo{Kind: "thread", Meetings: []ConnRef{}, Threads: []ConnRef{}, Messages: []ConnMessage{}, People: []ConnRef{}, When: n.When}
		seen := map[string]bool{}
		for _, fid := range m.g.filesOf(n.ID, 0) {
			f := m.g.Nodes[fid]
			if f.Conn == nil || f.Conn.Kind != "mail" {
				continue
			}
			ci.Mails++
			ci.Messages = append(ci.Messages, ConnMessage{Path: f.Path, Subject: f.Conn.Subject, From: f.Conn.From, FromName: f.Conn.Name, Date: fileWhen(f)})
			for _, pe := range m.g.edgesOf(f.ID, EdgeAbout) {
				if p := m.g.Nodes[pe.To]; pe.From == f.ID && p != nil && p.Type == TypePerson && !seen[p.ID] {
					seen[p.ID] = true
					ci.People = append(ci.People, ConnRef{ID: p.ID, Name: p.Name, Email: firstEmail(p)})
				}
			}
		}
		sort.SliceStable(ci.Messages, func(i, j int) bool { return ci.Messages[i].Date < ci.Messages[j].Date })
		if len(ci.Messages) > connListMax {
			ci.Messages = ci.Messages[len(ci.Messages)-connListMax:]
		}
		sortPeople(ci.People)
		return ci
	case n.Type == TypeMeeting && n.Origin == OriginConnection:
		ci := &ConnInfo{Kind: "meeting", Meetings: []ConnRef{}, Threads: []ConnRef{}, Messages: []ConnMessage{}, People: []ConnRef{},
			When: n.When, Until: n.Until, Place: n.Place}
		for _, e := range n.People {
			r := ConnRef{Name: e, Email: e}
			if p := ix.person(e); p != nil {
				r.ID, r.Name = p.ID, p.Name
			}
			ci.People = append(ci.People, r)
		}
		return ci
	}
	return nil
}

func firstEmail(p *Node) string {
	for _, a := range p.Aliases {
		if e := normEmail(a); e != "" {
			return e
		}
	}
	return ""
}

func sortRefs(rs []ConnRef) []ConnRef {
	sort.SliceStable(rs, func(i, j int) bool {
		if rs[i].When != rs[j].When {
			return rs[i].When > rs[j].When
		}
		return rs[i].ID < rs[j].ID
	})
	if len(rs) > connListMax {
		rs = rs[:connListMax]
	}
	return rs
}

func sortPeople(rs []ConnRef) {
	sort.SliceStable(rs, func(i, j int) bool { return strings.ToLower(rs[i].Name) < strings.ToLower(rs[j].Name) })
}

// MeetingInfo is one meeting of GET /api/mind/connections/meetings.
type MeetingInfo struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	When   int64    `json:"when,omitempty"`
	Until  int64    `json:"until,omitempty"`
	Place  string   `json:"place,omitempty"`
	People int      `json:"people"`
	Paths  []string `json:"paths"`
}

// Meetings lists the meetings with a start between from and to (zero:
// open), newest first, each with the files it is known from.
func (m *Mind) Meetings(from, to time.Time, limit int) []MeetingInfo {
	if limit <= 0 || limit > 2000 {
		limit = 500
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := []MeetingInfo{}
	for _, n := range m.g.Nodes {
		if n.Kind != KindEntity || n.Type != TypeMeeting || n.Origin != OriginConnection || n.Hidden {
			continue
		}
		if (!from.IsZero() && n.When < from.UnixMilli()) || (!to.IsZero() && n.When > to.UnixMilli()) {
			continue
		}
		fs := m.g.filesOf(n.ID, 0)
		if len(fs) == 0 {
			continue
		}
		mi := MeetingInfo{ID: n.ID, Name: n.Name, When: n.When, Until: n.Until, Place: n.Place, People: len(n.People), Paths: []string{}}
		for _, f := range fs {
			mi.Paths = append(mi.Paths, m.g.Nodes[f].Path)
		}
		sort.Strings(mi.Paths)
		out = append(out, mi)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].When != out[j].When {
			return out[i].When > out[j].When
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// ------------------------------------------------------------- detect

// ConnPlace is a folder with connection files.
type ConnPlace struct {
	Path   string         `json:"path"`
	Counts map[string]int `json:"counts"`
	Total  int            `json:"total"`
}

// ConnDetect is the answer of Detect.
type ConnDetect struct {
	Kinds     map[string]bool `json:"kinds"`
	Counts    map[string]int  `json:"counts"`
	Places    []ConnPlace     `json:"places"`
	People    int             `json:"people"`
	Threads   int             `json:"threads"`
	Meetings  int             `json:"meetings"`
	Folder    string          `json:"folder,omitempty"`
	Watched   bool            `json:"watched,omitempty"`   // Folder is read by Strom Mind already
	Truncated bool            `json:"truncated,omitempty"` // the walk of Folder stopped at its limit
}

// ConnSummary is what Settings › Health shows of local connections: which
// kinds are on and how many people, threads and meetings have live files.
// Counts only: no names, addresses or paths.
type ConnSummary struct {
	Kinds    map[string]bool `json:"kinds"`
	People   int             `json:"people"`
	Threads  int             `json:"threads"`
	Meetings int             `json:"meetings"`
}

// ConnSummary counts the people, threads and meetings (as Detect does,
// without listing files).
func (m *Mind) ConnSummary() ConnSummary {
	cs := ConnSummary{Kinds: m.ConnKindsOn()}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, n := range m.g.Nodes {
		if n.Kind != KindEntity || n.Origin != OriginConnection || len(m.g.filesOf(n.ID, 0)) == 0 {
			continue
		}
		switch n.Type {
		case TypePerson:
			cs.People++
		case TypeThread:
			cs.Threads++
		case TypeMeeting:
			cs.Meetings++
		}
	}
	return cs
}

// Bounds of a Detect walk of a picked folder.
var (
	connDetectMaxEntries = 50000
	connDetectMaxDepth   = 8
)

// Detect counts the connection files Strom Mind knows in the folders it
// reads (never an Off folder: those are not in the graph), with the
// folders that hold the most. With folder set (a folder the owner picked),
// it lists that folder instead, by name only (nothing is opened), skipping
// Off folders, ignored names and hidden folders.
func (m *Mind) Detect(folder string) (ConnDetect, error) {
	d := ConnDetect{Kinds: m.ConnKindsOn(), Counts: map[string]int{}, Places: []ConnPlace{}}
	for _, k := range ConnKinds {
		d.Counts[k] = 0
	}
	places := map[string]map[string]int{}
	add := func(p string) {
		ext := extOf(p)
		if !isConnKind(ext) {
			return
		}
		d.Counts[ext]++
		dir := filepath.Dir(p)
		if places[dir] == nil {
			places[dir] = map[string]int{}
		}
		places[dir][ext]++
	}
	models := m.getModels()
	if folder == "" {
		m.mu.RLock()
		for _, n := range m.g.Nodes {
			switch {
			case n.Kind == KindFile && n.Gone == 0:
				add(n.Path)
			case n.Kind == KindEntity && n.Origin == OriginConnection && len(m.g.filesOf(n.ID, 0)) > 0:
				switch n.Type {
				case TypePerson:
					d.People++
				case TypeThread:
					d.Threads++
				case TypeMeeting:
					d.Meetings++
				}
			}
		}
		m.mu.RUnlock()
	} else {
		folder = filepath.Clean(folder)
		if !filepath.IsAbs(folder) {
			return d, errBad("folder must be an absolute path")
		}
		fi, err := os.Stat(folder)
		if err != nil || !fi.IsDir() {
			return d, errBad("not a folder: %s", folder)
		}
		if ai, _ := models.Allowed(folder); !ai {
			return d, errBad("this folder is set to Off in Privacy")
		}
		d.Folder = folder
		s := m.GetSettings()
		for _, r := range s.Roots {
			if within(folder, r) {
				d.Watched = true
			}
		}
		seen := 0
		var walk func(dir string, depth int)
		walk = func(dir string, depth int) {
			if seen >= connDetectMaxEntries {
				d.Truncated = true
				return
			}
			des, err := os.ReadDir(dir)
			if err != nil {
				return
			}
			for _, de := range des {
				if seen >= connDetectMaxEntries {
					d.Truncated = true
					return
				}
				seen++
				name := de.Name()
				p := filepath.Join(dir, name)
				if strings.HasPrefix(name, ".") || ignored(s, p) {
					continue
				}
				if de.IsDir() {
					if depth < connDetectMaxDepth && !isPackageName(name) {
						if ai, _ := models.Allowed(p); ai {
							walk(p, depth+1)
						}
					}
					continue
				}
				if de.Type().IsRegular() {
					add(p)
				}
			}
		}
		walk(folder, 0)
	}
	for dir, c := range places {
		t := 0
		for _, v := range c {
			t += v
		}
		d.Places = append(d.Places, ConnPlace{Path: dir, Counts: c, Total: t})
	}
	sort.Slice(d.Places, func(i, j int) bool {
		if d.Places[i].Total != d.Places[j].Total {
			return d.Places[i].Total > d.Places[j].Total
		}
		return d.Places[i].Path < d.Places[j].Path
	})
	if len(d.Places) > 12 {
		d.Places = d.Places[:12]
	}
	return d, nil
}

// ParseDate reads "2026", "2026-03" or "2026-03-04" as the start (end:
// the last moment) of that period, in local time.
func ParseDate(s string, end bool) (time.Time, error) { return parseDate(s, end) }
