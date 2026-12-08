package mind

// Agents and local connections (DESIGN §19.20 "Agents", PRIVACY.md).
//
// People, threads and meetings come from mail, calendar, contact and
// transcript files; their names, addresses, places and attendee lists are
// what those files say. The one rule of the agent view (p1_agentview.go: a
// graph object is shown only through the files it derives from) is applied
// to them strictly:
//
//   - A connection entity (isConnEntity) is shown to a scoped client only
//     when the client can see at least one of its connection files: a live
//     mail, calendar, contact or transcript file linked to it by the
//     connection reader (connFileLink). A file the owner or the rules
//     linked to it, or a file saved from one of its mails, never makes it
//     shown.
//   - A link made from a file's "where from" (a file saved from a mail:
//     whereFromLink) is never shown to an agent, nor counted: it names a
//     sender or a thread from a mail the agent may not see.
//   - What the agent reads about a shown connection entity is made again
//     from the connection files it can see: a person's name is a display
//     name one of those files gives for it (never an address; "Unnamed
//     person" when none does), a thread is named by the subject of its
//     newest visible mail, a meeting by the event title of a visible
//     calendar file, else the title of a visible transcript. Addresses,
//     aliases, attendee lists and places are never given out; dates only
//     as the visible files have them.
//   - Its id is opaque (agentConnID): a keyed hash of the engine id, so it
//     spells no name, subject or address, and the same for every client.
//     Agents name these entities by that id only, never by a name (a name
//     lookup would tell which names the owner's other files hold).
//   - The reader's evidence ("From: Name <address>", "Attendee: …", "saved
//     from a mail from …") is never given to agents; the "why" of such a
//     link is written again from the role and the agent's name of the
//     entity ("From: Alice Example", "message in the thread “Plan”").

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// UnnamedPerson is the agent's name of a person whom no visible file names.
const UnnamedPerson = "Unnamed person"

// isConnEntity reports whether n is a person, thread or meeting from local
// connections: made by the connection reader, or a person who carries an
// address (an owner's merge can give one to a person the rules found).
func isConnEntity(n *Node) bool {
	if n == nil || n.Kind != KindEntity {
		return false
	}
	if n.Origin == OriginConnection || n.Type == TypeThread || n.Type == TypeMeeting {
		return true
	}
	if n.Type == TypePerson {
		for _, a := range n.Aliases {
			if normEmail(a) != "" {
				return true
			}
		}
	}
	return false
}

// whereFromLink reports whether e, a link of file f, was made from f's
// "where from" (f is no connection file; the owner's links are kept).
func whereFromLink(e *Edge, f *Node) bool {
	return f != nil && f.Conn == nil && e.Source != SrcUser && hasEvidence(e, EvConn)
}

// connFileLink reports whether e is the connection reader's link of the
// connection file f.
func connFileLink(e *Edge, f *Node) bool {
	return f != nil && f.Conn != nil && hasEvidence(e, EvConn)
}

// agentMembersLocked is filesV for a scoped client: the visible live files
// linked to aggregate t (weight ≥ minW), without links made from a "where
// from"; none for a connection entity whose connection files are all
// hidden from the client.
func (m *Mind) agentMembersLocked(t *Node, minW float64, vis Visible) []string {
	var out []string
	conn, seen := isConnEntity(t), false
	for _, e := range m.g.edgesOf(t.ID, EdgeAbout, EdgeBelongs) {
		if e.To != t.ID {
			continue
		}
		f := m.g.Nodes[e.From]
		if f == nil || f.Kind != KindFile || f.Gone != 0 || !vis(f.Path) || whereFromLink(e, f) {
			continue
		}
		if conn && !seen && connFileLink(e, f) {
			seen = true
		}
		if e.Weight >= minW {
			out = append(out, f.ID)
		}
	}
	if conn && !seen {
		return nil
	}
	sort.Strings(out)
	return out
}

// connAgentView is what a scoped client sees of a connection entity.
type connAgentView struct {
	shown       bool
	label       string
	when, until int64
}

// connAgentLocked works out the agent's view of connection entity n from
// the connection files vis shows.
func (m *Mind) connAgentLocked(n *Node, vis Visible) connAgentView {
	var v connAgentView
	var names, events, transcripts []string
	var newest *Node
	calendar := false
	for _, e := range m.g.edgesOf(n.ID, EdgeAbout) {
		if e.To != n.ID {
			continue
		}
		f := m.g.Nodes[e.From]
		if f == nil || f.Kind != KindFile || f.Gone != 0 || !vis(f.Path) || !connFileLink(e, f) {
			continue
		}
		v.shown = true
		for _, ev := range e.Evidence {
			if ev.Kind != EvConn {
				continue
			}
			if _, name := connPersonEvidence(ev.Text); name != "" {
				names = append(names, name)
			}
			if t, ok := connEventEvidence(ev.Text); ok && t != "" {
				events = append(events, t)
			}
		}
		switch f.Conn.Kind {
		case "mail":
			if newest == nil || f.Conn.Date > newest.Conn.Date || (f.Conn.Date == newest.Conn.Date && f.ID < newest.ID) {
				newest = f
			}
			if f.Conn.Date > v.when {
				v.when = f.Conn.Date
			}
		case "calendar":
			calendar = true
		case "transcript":
			if s := strings.TrimSpace(f.Conn.Subject); s != "" {
				transcripts = append(transcripts, s)
			}
			if v.when == 0 || (f.Conn.Date > 0 && f.Conn.Date < v.when) {
				v.when = f.Conn.Date
			}
		}
	}
	if !v.shown {
		return v
	}
	pick := func(cands []string) string {
		if containsFold(cands, n.Name) {
			return n.Name
		}
		sort.Strings(cands)
		if len(cands) > 0 {
			return cands[0]
		}
		return ""
	}
	switch n.Type {
	case TypeThread:
		if newest != nil {
			v.label = normSubject(newest.Conn.Subject)
		}
		v.label = firstNonEmpty(v.label, "(no subject)")
	case TypeMeeting:
		v.label = firstNonEmpty(pick(events), pick(transcripts), "Meeting")
		if calendar {
			v.when, v.until = n.When, n.Until
		}
	default: // a person
		v.label = firstNonEmpty(pick(names), UnnamedPerson)
		v.when = 0
	}
	return v
}

// connPersonEvidence reads the reader's evidence of a person link: the role
// ("From", "To", "Cc", "Attendee", "Organizer", "contact card") and the
// display name it gives (never an address; "" when it gives none).
func connPersonEvidence(text string) (role, name string) {
	for _, r := range []string{"From: ", "To: ", "Cc: ", "Attendee: ", "Organizer: ", "contact card "} {
		if strings.HasPrefix(text, r) {
			role, name = strings.TrimRight(r, ": "), strings.TrimSpace(text[len(r):])
			break
		}
	}
	if role == "" {
		return "", ""
	}
	if i := strings.LastIndex(name, " <"); i >= 0 && strings.HasSuffix(name, ">") {
		name = strings.TrimSpace(name[:i])
	}
	if emailRe.MatchString(name) || strings.ContainsAny(name, "<>") {
		name = "" // an address, or something that holds one
	}
	return role, name
}

// connEventEvidence reads the event title of a calendar link's evidence
// ("event “Title” on 4 Mar 2026").
func connEventEvidence(text string) (string, bool) {
	rest, ok := strings.CutPrefix(text, "event “")
	if !ok {
		return "", false
	}
	if i := strings.LastIndex(rest, "”"); i >= 0 {
		rest = rest[:i]
	}
	return strings.TrimSpace(rest), true
}

// agentEntityNameLocked is the name of entity n for a scoped client: the
// agent's name of a connection entity, else its name.
func (m *Mind) agentEntityNameLocked(n *Node, vis Visible) string {
	if vis != nil && isConnEntity(n) {
		return m.connAgentLocked(n, vis).label
	}
	return n.DisplayName()
}

// agentWhenLocked is the date a scoped client sees on entity n.
func (m *Mind) agentWhenLocked(n *Node, vis Visible) int64 {
	if vis != nil && isConnEntity(n) {
		return m.connAgentLocked(n, vis).when
	}
	return n.When
}

// agentLinkShownLocked reports whether the link e of file f to entity t is
// shown to a scoped client: never one made from a "where from", and to a
// connection entity only while the client sees one of its connection files.
func (m *Mind) agentLinkShownLocked(e *Edge, f, t *Node, vis Visible) bool {
	if vis == nil {
		return true
	}
	if whereFromLink(e, f) {
		return false
	}
	return !isConnEntity(t) || m.connAgentLocked(t, vis).shown
}

// agentConnWhyLocked explains to a scoped client the link e of file f to the
// connection entity t (shown), from the role the reader recorded and the
// agent's name of t; nothing of the reader's own text is given out.
func (m *Mind) agentConnWhyLocked(e *Edge, f, t *Node, vis Visible) string {
	if e.Source == SrcUser {
		return "you linked it"
	}
	label := m.connAgentLocked(t, vis).label
	var parts []string
	add := func(s string) {
		if !containsFold(parts, s) {
			parts = append(parts, s)
		}
	}
	for _, ev := range e.Evidence {
		if ev.Kind != EvConn || !connFileLink(e, f) {
			continue
		}
		switch {
		case t.Type == TypePerson:
			if role, _ := connPersonEvidence(ev.Text); role == "contact card" {
				add("contact card " + label)
			} else if role != "" {
				add(role + ": " + label)
			}
		case t.Type == TypeThread:
			add("message in the thread “" + label + "”")
		case t.Type == TypeMeeting && f.Conn.Kind == "transcript":
			add("transcript of “" + label + "”")
		case t.Type == TypeMeeting:
			add("event “" + label + "”")
		}
	}
	if len(parts) == 0 {
		return "about " + label
	}
	return strings.Join(parts, " · ")
}

// agentEvidence is the evidence of e a scoped client may read: none for a
// link to a connection entity (the reader's texts name addresses, and other
// texts may name the entity as the owner's other files do), else the
// stored evidence.
func agentEvidence(e *Edge, connEnd bool) []Evidence {
	if connEnd {
		return nil
	}
	return cloneEvidence(e.Evidence)
}

// topEntitiesV is topEntitiesLocked for a scoped client: links an agent may
// not see (agentLinkShownLocked) are not counted.
func (m *Mind) topEntitiesV(files []string, k int, vis Visible) []entCount {
	if vis == nil {
		return m.topEntitiesLocked(files, k)
	}
	shown := map[string]bool{}
	cnt := map[string]int{}
	for _, f := range files {
		fn := m.g.Nodes[f]
		for _, e := range m.g.edgesOf(f, EdgeAbout) {
			if e.From != f || e.Weight < 0.3 {
				continue
			}
			t := m.g.Nodes[e.To]
			if t == nil || whereFromLink(e, fn) {
				continue
			}
			if isConnEntity(t) {
				ok, done := shown[t.ID]
				if !done {
					ok = m.connAgentLocked(t, vis).shown
					shown[t.ID] = ok
				}
				if !ok {
					continue
				}
			}
			cnt[e.To]++
		}
	}
	out := make([]entCount, 0, len(cnt))
	for id, n := range cnt {
		out = append(out, entCount{id, n})
	}
	// an agent's order never follows engine ids (they spell names and
	// addresses): the agent's names, then the agent ids
	key := func(id string) string {
		n := m.g.Nodes[id]
		return Fold(m.agentEntityNameLocked(n, vis)) + "\x00" + m.agentIDLocked(id)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].n != out[j].n {
			return out[i].n > out[j].n
		}
		return key(out[i].id) < key(out[j].id)
	})
	if k > 0 && len(out) > k {
		out = out[:k]
	}
	return out
}

// agentConnID is the id agents know connection entity n by: its type and a
// keyed hash of its engine id (the engine id of a person holds an address,
// those of threads and meetings hash message ids and event titles that
// could be guessed and checked without the key).
func (m *Mind) agentConnID(n *Node) string {
	mac := hmac.New(sha256.New, m.agentIDKey())
	mac.Write([]byte(n.ID))
	return "e:" + n.Type + ":~" + hex.EncodeToString(mac.Sum(nil)[:9])
}

// agentIDKey is the key of agentConnID: 32 random bytes kept in the data
// folder (agent-ids.key), so the ids stay the same across restarts. When
// the file can be neither read nor written the key lasts until Strom quits.
func (m *Mind) agentIDKey() []byte {
	m.agentKeyOnce.Do(func() {
		p := filepath.Join(m.dir, "agent-ids.key")
		if b, err := os.ReadFile(p); err == nil && len(b) == 32 {
			m.agentKey = b
			return
		}
		k := make([]byte, 32)
		if _, err := rand.Read(k); err != nil {
			panic("mind: no random source: " + err.Error())
		}
		if err := os.WriteFile(p, k, 0o600); err != nil {
			logf("mind: agent-ids.key: %v", err)
		}
		m.agentKey = k
	})
	return m.agentKey
}

// agentAskQuery keeps of what a model's converter made of a scoped client's
// question q only what comes from the question and the client's folders:
// text words that are words of q, folders it can see and document types
// of files it can see (the entities go through agentQueryEntities). The
// converter's vocabulary is the client's (ai.MindAsk), but a model may
// still echo a name it was not given; nothing it adds is given back.
func (m *Mind) agentAskQuery(sq *StructuredQuery, q string, vis Visible) {
	if vis == nil {
		return
	}
	own := map[string]bool{}
	for _, t := range Tokens(q) {
		own[t] = true
	}
	var text []string
	for _, t := range Tokens(sq.Text) {
		if own[t] && !containsStr(text, t) {
			text = append(text, t)
		}
	}
	sq.Text = strings.Join(text, " ")
	folders := []string{}
	for _, f := range sq.Folders {
		if x, err := m.expand(f); err == nil && vis(x) {
			folders = append(folders, f)
		}
	}
	sq.Folders = folders
	seen := map[string]bool{}
	for _, d := range m.Entities("", TypeDoctype, 0, vis) {
		seen[Fold(d.Name)] = true
	}
	doctypes := []string{}
	for _, d := range sq.Doctypes {
		if seen[Fold(d)] {
			doctypes = append(doctypes, d)
		}
	}
	sq.Doctypes = doctypes
}

// AgentAskEntities is the entity vocabulary of a model's converter for a
// scoped client: the entities it sees, by the names it knows them by,
// through files that allow (the privacy gate of the request's destination)
// also passes. People, threads and meetings from local connections are
// left out: agents name them by id only. sources are the paths of the
// files behind them (they decide the request's privacy level).
func (m *Mind) AgentAskEntities(limit int, vis Visible, allow func(string) bool) (ents []EntityInfo, sources []string) {
	if limit <= 0 {
		limit = 200
	}
	all := m.Entities("", "", 1000, vis)
	m.mu.RLock()
	defer m.mu.RUnlock()
	src := map[string]bool{}
	for _, e := range all {
		n, _ := m.agentByIDLocked(e.ID)
		if n == nil || n.Hidden || isConnEntity(n) {
			continue
		}
		var through []string
		for _, f := range m.filesV(n.ID, 0, vis) {
			if fn := m.g.Nodes[f]; fn != nil && (allow == nil || allow(fn.Path)) {
				through = append(through, fn.Path)
			}
		}
		if len(through) == 0 {
			continue
		}
		for _, p := range through {
			src[p] = true
		}
		e.Count = len(through)
		ents = append(ents, e)
		if len(ents) >= limit {
			break
		}
	}
	return ents, sortedKeys(src)
}
