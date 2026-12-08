package mind

// Local connections (DESIGN §19.20): parsers for mail (.eml, .msg),
// calendars (.ics), contacts (.vcf) and meeting transcripts (.vtt). They
// read local files only (no account, no network) and are bounded like the
// other extractors: the input is limited before parsing, lines, values,
// lists and nesting are capped, and a malformed file yields what could be
// read or an error, never a panic that reaches the engine (the callers run
// them through runConnParse / runGoExtractor, which recover).

import (
	"bytes"
	"errors"
	"mime"
	"net/mail"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Bounds of the connection parsers (variables so tests can lower them).
var (
	maxConnHeader   = 256 << 10 // bytes of mail header read
	maxConnPeople   = 200       // addresses kept per mail or event
	maxConnRefs     = 12        // message ids kept from References (root + newest)
	maxConnEvents   = 500       // events read from one calendar file
	maxConnCards    = 2000      // contacts read from one vCard file
	maxConnLine     = 64 << 10  // bytes kept of one unfolded calendar/vCard line
	maxConnDepth    = 16        // BEGIN/END nesting followed in a calendar or vCard
	maxConnSpeakers = 100
)

// connPerson is one address seen in a connection item.
type connPerson struct {
	Email string // normalised (normEmail)
	Name  string
	Role  string // from|to|cc|organizer|attendee|contact
}

// connMail is a parsed message (.eml or .msg).
type connMail struct {
	MsgID     string
	Refs      []string // In-Reply-To and References, root first
	Subject   string
	Date      time.Time
	People    []connPerson
	FromName  string
	DisplayTo string
	DisplayCc string
	Attach    []string
	Body      string // .msg only (the .eml body comes from extractEML)
}

// connEvent is one calendar event.
type connEvent struct {
	UID, Recur, Summary, Location, Desc string
	Start, End                          time.Time
	AllDay                              bool
	People                              []connPerson
}

// connCard is one contact.
type connCard struct {
	Name   string
	Emails []string
	Org    string
	Title  string
}

// connTranscript is a meeting transcript (.vtt).
type connTranscript struct {
	Title    string
	Date     time.Time
	Speakers []string
	Segments []Segment
}

// ------------------------------------------------------------- addresses

var emailRe = regexp.MustCompile(`[A-Za-z0-9._%+\-'=!#$&*/?^{|}~]{1,64}@[A-Za-z0-9](?:[A-Za-z0-9\-]{0,62}[A-Za-z0-9])?(?:\.[A-Za-z0-9](?:[A-Za-z0-9\-]{0,62}[A-Za-z0-9])?)+`)

// normEmail returns the comparable form of an e-mail address (lower case,
// no "mailto:", no angle brackets), or "" when s is not one address.
// People are linked across sources by this form only, never by a name.
func normEmail(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 7 && strings.EqualFold(s[:7], "mailto:") {
		s = s[7:]
	}
	s = strings.Trim(strings.TrimSpace(s), "<>\"' ")
	if len(s) < 3 || len(s) > 254 {
		return ""
	}
	at := strings.LastIndexByte(s, '@')
	if at <= 0 || at == len(s)-1 || strings.Count(s, "@") != 1 {
		return ""
	}
	if loc := emailRe.FindStringIndex(s); loc == nil || loc[0] != 0 || loc[1] != len(s) {
		return ""
	}
	return strings.ToLower(s)
}

// cleanName is a display name for an address ("" when it only repeats the
// address).
func cleanName(name, email string) string {
	name = strings.TrimSpace(strings.Trim(strings.TrimSpace(name), "\"'"))
	if name == "" || strings.EqualFold(name, email) || normEmail(name) != "" || len(name) > 120 {
		return ""
	}
	if strings.ContainsAny(name, "\x00\r\n") {
		return ""
	}
	return name
}

var addrDecoder = &mime.WordDecoder{CharsetReader: charsetReader}

// parseAddrList reads an address header; a list net/mail rejects is read
// address by address with a pattern.
func parseAddrList(v, role string) []connPerson {
	if v = strings.TrimSpace(v); v == "" {
		return nil
	}
	if len(v) > 64<<10 {
		v = v[:64<<10]
	}
	var out []connPerson
	p := mail.AddressParser{WordDecoder: addrDecoder}
	if list, err := p.ParseList(v); err == nil {
		for _, a := range list {
			if e := normEmail(a.Address); e != "" {
				out = append(out, connPerson{Email: e, Name: cleanName(a.Name, e), Role: role})
			}
			if len(out) >= maxConnPeople {
				break
			}
		}
		return out
	}
	if d, err := addrDecoder.DecodeHeader(v); err == nil {
		v = d
	}
	for _, m := range emailRe.FindAllString(v, maxConnPeople) {
		if e := normEmail(m); e != "" {
			out = append(out, connPerson{Email: e, Role: role})
		}
	}
	return out
}

func hasRole(ps []connPerson, role string) bool {
	for _, p := range ps {
		if p.Role == role {
			return true
		}
	}
	return false
}

// dedupPeople keeps the first (strongest) role of each address and the
// first name seen for it; at most maxConnPeople.
func dedupPeople(ps []connPerson) []connPerson {
	idx := map[string]int{}
	var out []connPerson
	for _, p := range ps {
		if p.Email == "" {
			continue
		}
		if i, ok := idx[p.Email]; ok {
			if out[i].Name == "" {
				out[i].Name = p.Name
			}
			continue
		}
		if len(out) >= maxConnPeople {
			break
		}
		idx[p.Email] = len(out)
		out = append(out, p)
	}
	return out
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	return ""
}

// ------------------------------------------------------------- mail

var msgIDRe = regexp.MustCompile(`<[^<>\s]{1,250}>`)

// normMsgID returns "<id>" lower-cased, or "".
func normMsgID(s string) string {
	s = strings.TrimSpace(s)
	if m := msgIDRe.FindString(s); m != "" {
		return strings.ToLower(m)
	}
	if s != "" && len(s) <= 250 && !strings.ContainsAny(s, " \t\r\n<>") && strings.Contains(s, "@") {
		return "<" + strings.ToLower(s) + ">"
	}
	return ""
}

// msgRefs merges References and In-Reply-To (root first, then the newest
// ones; at most maxConnRefs).
func msgRefs(references, inReplyTo string) []string {
	var ids []string
	seen := map[string]bool{}
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			ids = append(ids, s)
		}
	}
	if len(references) > 64<<10 {
		references = references[:64<<10]
	}
	for _, m := range msgIDRe.FindAllString(references, 4096) {
		add(strings.ToLower(m))
	}
	add(normMsgID(inReplyTo))
	if len(ids) > maxConnRefs {
		ids = append(ids[:1], ids[len(ids)-(maxConnRefs-1):]...)
	}
	return ids
}

// parseMailHeaders reads the header of an RFC 5322 message (at most
// maxConnHeader bytes of it).
func parseMailHeaders(b []byte) (*connMail, error) {
	if len(b) > maxConnHeader {
		b = b[:maxConnHeader]
	}
	// the header ends at the first empty line; a cut header still parses
	end := bytes.Index(b, []byte("\r\n\r\n"))
	if e2 := bytes.Index(b, []byte("\n\n")); e2 >= 0 && (end < 0 || e2 < end) {
		end = e2
	}
	head := b
	if end >= 0 {
		head = b[:end]
	}
	head = append(append([]byte{}, head...), "\r\n\r\n"...)
	msg, err := mail.ReadMessage(bytes.NewReader(head))
	if err != nil {
		return nil, errors.New("not an e-mail message")
	}
	h := msg.Header
	m := &connMail{}
	dec := func(k string) string {
		v := h.Get(k)
		if len(v) > 4096 {
			v = v[:4096]
		}
		if d, err := addrDecoder.DecodeHeader(v); err == nil {
			v = d
		}
		return strings.TrimSpace(strings.ToValidUTF8(v, "�"))
	}
	m.Subject = dec("Subject")
	m.MsgID = normMsgID(h.Get("Message-Id"))
	m.Refs = msgRefs(h.Get("References"), h.Get("In-Reply-To"))
	if t, err := mail.ParseDate(h.Get("Date")); err == nil && t.Year() > 1970 && t.Year() < 2200 {
		m.Date = t
	}
	from := parseAddrList(h.Get("From"), "from")
	if len(from) > 1 {
		from = from[:1]
	}
	if len(from) == 1 {
		m.FromName = from[0].Name
	}
	m.People = append(m.People, from...)
	m.People = append(m.People, parseAddrList(h.Get("To"), "to")...)
	m.People = append(m.People, parseAddrList(h.Get("Cc"), "cc")...)
	m.People = dedupPeople(m.People)
	if m.MsgID == "" && m.Subject == "" && len(m.People) == 0 {
		return nil, errors.New("not an e-mail message")
	}
	return m, nil
}

// subjectPrefixRe: reply and forward markers in the languages Strom
// speaks, and list tags such as "[Project Alpha]" in front of them.
var subjectPrefixRe = regexp.MustCompile(`(?i)^\s*(?:(?:re|fw|fwd|aw|wg|sv|vs|antw|odp|tr|rif|r|enc|vb|ynt|res|ref|přeposlat|fwd?)\s*(?:\[\d{1,4}\]|\(\d{1,4}\))?\s*[:：]\s*|\[[^\]]{1,60}\]\s*)`)

// normSubject strips reply/forward markers and list tags and collapses
// white space: the subject a thread is known by.
func normSubject(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	for i := 0; i < 20; i++ {
		t := subjectPrefixRe.ReplaceAllString(s, "")
		if t == s {
			break
		}
		s = t
	}
	s = strings.TrimSpace(s)
	return truncateUTF8(s, 200)
}

// ------------------------------------------------------------- calendars and vCards

// icsProp is one content line: NAME;PARAM=V:VALUE.
type icsProp struct {
	Name   string
	Params map[string]string
	Value  string
}

// unfoldLines splits b into content lines (RFC 5545 §3.1 folding: a line
// that starts with a space or tab continues the previous one). A logical
// line is kept up to maxConnLine bytes.
func unfoldLines(b []byte, each func(line string) bool) {
	var cur []byte
	flush := func() bool {
		if len(cur) == 0 {
			return true
		}
		s := string(cur)
		cur = cur[:0]
		return each(s)
	}
	for len(b) > 0 {
		i := bytes.IndexByte(b, '\n')
		var ln []byte
		if i < 0 {
			ln, b = b, nil
		} else {
			ln, b = b[:i], b[i+1:]
		}
		ln = bytes.TrimSuffix(ln, []byte("\r"))
		if len(ln) > 0 && (ln[0] == ' ' || ln[0] == '\t') {
			if room := maxConnLine - len(cur); room > 0 {
				cur = append(cur, ln[1:min(len(ln), room+1)]...)
			}
			continue
		}
		if !flush() {
			return
		}
		cur = append(cur, ln[:min(len(ln), maxConnLine)]...)
	}
	flush()
}

// parseContentLine splits a content line into name, parameters and value.
func parseContentLine(s string) (icsProp, bool) {
	inQ := false
	colon := -1
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"':
			inQ = !inQ
		case ':':
			if !inQ {
				colon = i
			}
		}
		if colon >= 0 {
			break
		}
	}
	if colon <= 0 {
		return icsProp{}, false
	}
	head, val := s[:colon], s[colon+1:]
	parts := splitParams(head)
	p := icsProp{Name: strings.ToUpper(strings.TrimSpace(parts[0])), Value: val}
	if i := strings.LastIndexByte(p.Name, '.'); i >= 0 { // vCard groups: item1.EMAIL
		p.Name = p.Name[i+1:]
	}
	for _, kv := range parts[1:] {
		if len(p.Params) >= 32 {
			break
		}
		k, v, ok := strings.Cut(kv, "=")
		if p.Params == nil {
			p.Params = map[string]string{}
		}
		if !ok { // vCard 2.1: TYPE values without a name (EMAIL;INTERNET;PREF)
			p.Params["TYPE"] += "," + strings.ToUpper(kv)
			continue
		}
		p.Params[strings.ToUpper(strings.TrimSpace(k))] = strings.Trim(v, "\"")
	}
	return p, true
}

func splitParams(s string) []string {
	var out []string
	inQ := false
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"':
			inQ = !inQ
		case ';':
			if !inQ {
				out = append(out, s[start:i])
				start = i + 1
				if len(out) > 40 {
					return append(out, s[start:])
				}
			}
		}
	}
	return append(out, s[start:])
}

// icsText unescapes a TEXT value (\n \, \; \\).
func icsText(s string) string {
	if !strings.Contains(s, `\`) {
		return strings.TrimSpace(s)
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			switch s[i] {
			case 'n', 'N':
				b.WriteByte('\n')
			default:
				b.WriteByte(s[i])
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return strings.TrimSpace(b.String())
}

// icsTime parses DATE or DATE-TIME values (UTC "Z", TZID or floating).
func icsTime(p icsProp) (time.Time, bool) {
	v := strings.TrimSpace(p.Value)
	if len(v) == 8 || strings.EqualFold(p.Params["VALUE"], "DATE") {
		if len(v) < 8 {
			return time.Time{}, false
		}
		t, err := time.ParseInLocation("20060102", v[:8], time.Local)
		return t, err == nil
	}
	loc := time.Local
	if tz := p.Params["TZID"]; tz != "" && len(tz) < 64 {
		if l, err := time.LoadLocation(strings.Trim(tz, "/")); err == nil {
			loc = l
		}
	}
	if strings.HasSuffix(v, "Z") {
		t, err := time.Parse("20060102T150405Z", v)
		return t, err == nil
	}
	t, err := time.ParseInLocation("20060102T150405", v, loc)
	if err != nil {
		t, err = time.ParseInLocation("20060102T1504", v, loc)
	}
	return t, err == nil
}

func calPerson(p icsProp, role string) (connPerson, bool) {
	e := normEmail(p.Value)
	if e == "" {
		e = normEmail(p.Params["EMAIL"])
	}
	if e == "" {
		return connPerson{}, false
	}
	return connPerson{Email: e, Name: cleanName(p.Params["CN"], e), Role: role}, true
}

// parseICS reads the events of a calendar file. Nested components deeper
// than maxConnDepth are skipped; at most maxConnEvents events are kept.
func parseICS(b []byte) ([]connEvent, error) {
	var evs []connEvent
	var stack []string
	extra := 0 // components nested deeper than maxConnDepth (skipped)
	var cur *connEvent
	sawCal := false
	unfoldLines(b, func(line string) bool {
		p, ok := parseContentLine(line)
		if !ok {
			return true
		}
		switch p.Name {
		case "BEGIN":
			comp := strings.ToUpper(strings.TrimSpace(p.Value))
			if len(stack) >= maxConnDepth {
				extra++
				return true
			}
			stack = append(stack, comp)
			if comp == "VCALENDAR" {
				sawCal = true
			}
			if comp == "VEVENT" && cur == nil && len(evs) < maxConnEvents {
				cur = &connEvent{}
			}
			return true
		case "END":
			comp := strings.ToUpper(strings.TrimSpace(p.Value))
			if extra > 0 {
				extra--
				return true
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			if comp == "VEVENT" && cur != nil && !inStack(stack, "VEVENT") {
				cur.People = dedupPeople(cur.People)
				if !cur.Start.IsZero() || cur.Summary != "" {
					evs = append(evs, *cur)
				}
				cur = nil
			}
			return true
		}
		// properties of the event itself (not of an alarm inside it)
		if cur == nil || extra > 0 || len(stack) == 0 || stack[len(stack)-1] != "VEVENT" {
			return true
		}
		switch p.Name {
		case "UID":
			cur.UID = truncateUTF8(strings.TrimSpace(p.Value), 300)
		case "RECURRENCE-ID":
			cur.Recur = truncateUTF8(strings.TrimSpace(p.Value), 40)
		case "SUMMARY":
			cur.Summary = truncateUTF8(icsText(p.Value), 300)
		case "LOCATION":
			cur.Location = truncateUTF8(icsText(p.Value), 300)
		case "DESCRIPTION":
			cur.Desc = truncateUTF8(icsText(p.Value), 32<<10)
		case "DTSTART":
			if t, ok := icsTime(p); ok {
				cur.Start = t
				cur.AllDay = len(strings.TrimSpace(p.Value)) == 8
			}
		case "DTEND":
			if t, ok := icsTime(p); ok {
				cur.End = t
			}
		case "ORGANIZER":
			if x, ok := calPerson(p, "organizer"); ok && len(cur.People) < maxConnPeople {
				cur.People = append([]connPerson{x}, cur.People...)
			}
		case "ATTENDEE":
			if x, ok := calPerson(p, "attendee"); ok && len(cur.People) < maxConnPeople {
				cur.People = append(cur.People, x)
			}
		}
		return true
	})
	if !sawCal && len(evs) == 0 {
		return nil, errors.New("not a calendar file")
	}
	return evs, nil
}

func inStack(stack []string, s string) bool {
	for _, x := range stack {
		if x == s {
			return true
		}
	}
	return false
}

// parseVCF reads the contacts of a vCard file (2.1, 3.0, 4.0).
func parseVCF(b []byte) ([]connCard, error) {
	var cards []connCard
	var cur *connCard
	depth := 0
	saw := false
	unfoldLines(b, func(line string) bool {
		p, ok := parseContentLine(line)
		if !ok {
			return true
		}
		switch p.Name {
		case "BEGIN":
			if strings.EqualFold(strings.TrimSpace(p.Value), "VCARD") {
				saw = true
				depth++
				if depth == 1 && len(cards) < maxConnCards {
					cur = &connCard{}
				}
			}
			return depth <= maxConnDepth*64
		case "END":
			if strings.EqualFold(strings.TrimSpace(p.Value), "VCARD") && depth > 0 {
				depth--
				if depth == 0 && cur != nil {
					if cur.Name != "" || len(cur.Emails) > 0 {
						cards = append(cards, *cur)
					}
					cur = nil
				}
			}
			return true
		}
		if cur == nil || depth != 1 {
			return true
		}
		val := vcardValue(p)
		switch p.Name {
		case "FN":
			cur.Name = truncateUTF8(strings.TrimSpace(val), 120)
		case "N":
			if cur.Name == "" {
				parts := strings.Split(val, ";")
				var nm []string
				for _, i := range []int{3, 1, 2, 0, 4} { // prefix, given, middle, family, suffix
					if i < len(parts) && strings.TrimSpace(parts[i]) != "" {
						nm = append(nm, strings.TrimSpace(parts[i]))
					}
				}
				cur.Name = truncateUTF8(strings.Join(nm, " "), 120)
			}
		case "EMAIL":
			if e := normEmail(val); e != "" && len(cur.Emails) < 10 && !containsStr(cur.Emails, e) {
				cur.Emails = append(cur.Emails, e)
			}
		case "ORG":
			cur.Org = truncateUTF8(strings.TrimSpace(strings.ReplaceAll(val, ";", " ")), 120)
		case "TITLE":
			cur.Title = truncateUTF8(strings.TrimSpace(val), 120)
		}
		return true
	})
	if !saw {
		return nil, errors.New("not a vCard file")
	}
	return cards, nil
}

// vcardValue decodes a vCard value (quoted-printable and charset of 2.1,
// escapes of 3.0/4.0).
func vcardValue(p icsProp) string {
	v := p.Value
	if strings.EqualFold(p.Params["ENCODING"], "QUOTED-PRINTABLE") || strings.Contains(p.Params["TYPE"], "QUOTED-PRINTABLE") {
		v = decodeCharset(qpDecode(v), p.Params["CHARSET"])
	} else if cs := p.Params["CHARSET"]; cs != "" {
		v = decodeCharset([]byte(v), cs)
	}
	return icsText(strings.ToValidUTF8(v, "�"))
}

func qpDecode(s string) []byte {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '=' && i+2 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
				out = append(out, byte(n))
				i += 2
				continue
			}
		}
		if s[i] == '=' && i == len(s)-1 {
			continue
		}
		out = append(out, s[i])
	}
	return out
}

// ------------------------------------------------------------- transcripts

var (
	vttVoiceRe = regexp.MustCompile(`<v(?:\.[^ >]*)?\s+([^>]{1,80})>`)
	vttDateRe  = regexp.MustCompile(`((?:19|20)\d{2})[-_.]?(0[1-9]|1[0-2])[-_.]?(0[1-9]|[12]\d|3[01])`)
	vttTimeRe  = regexp.MustCompile(`^\s*(?:(\d{1,3}):)?(\d{2}):(\d{2})[.,](\d{3})\s+-->`)
	vttSpeakRe = regexp.MustCompile(`^([\p{L}][\p{L}\p{M} .'\-]{0,60}):\s+\S`)
)

// parseVTT reads a WebVTT transcript: its text (grouped every five minutes,
// loc "at:H:MM:SS"), its speakers and its date (from the file name, else a
// NOTE line; the caller falls back to the file's date).
func parseVTT(b []byte, name string) (*connTranscript, error) {
	s := decodeText(b)
	if !strings.HasPrefix(strings.TrimLeft(s, "\ufeff \t\r\n"), "WEBVTT") {
		return nil, errors.New("not a WebVTT file")
	}
	tr := &connTranscript{}
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	if m := vttDateRe.FindStringSubmatch(stem); m != nil {
		tr.Date = parseYMD(m[1], m[2], m[3])
		stem = strings.Replace(stem, m[0], " ", 1)
	}
	tr.Title = strings.Join(strings.FieldsFunc(stem, func(r rune) bool { return r == '_' || r == '-' || r == ' ' || r == '.' }), " ")
	speakers := map[string]bool{}
	var seg strings.Builder
	segAt := -1
	cur := 0
	inCue, inNote := false, false
	flush := func() {
		if seg.Len() > 0 {
			tr.Segments = append(tr.Segments, Segment{Loc: "at:" + hms(segAt), Text: seg.String()})
			seg.Reset()
		}
	}
	budget := newTextBudget()
	for _, ln := range strings.Split(s, "\n") {
		ln = strings.TrimRight(ln, "\r")
		if len(ln) > 4096 { // a cue line is short; a crafted one is cut
			ln = truncateUTF8(ln, 4096)
		}
		if strings.TrimSpace(ln) == "" {
			inCue, inNote = false, false
			continue
		}
		if strings.HasPrefix(ln, "NOTE") {
			inNote = true
			if tr.Date.IsZero() {
				if m := vttDateRe.FindStringSubmatch(ln); m != nil {
					tr.Date = parseYMD(m[1], m[2], m[3])
				}
			}
			continue
		}
		if inNote {
			if tr.Date.IsZero() {
				if m := vttDateRe.FindStringSubmatch(ln); m != nil {
					tr.Date = parseYMD(m[1], m[2], m[3])
				}
			}
			continue
		}
		if m := vttTimeRe.FindStringSubmatch(ln); m != nil {
			h, _ := strconv.Atoi(m[1])
			mi, _ := strconv.Atoi(m[2])
			se, _ := strconv.Atoi(m[3])
			cur = h*3600 + mi*60 + se
			if segAt < 0 || cur-segAt >= 300 {
				flush()
				segAt = cur
			}
			inCue = true
			continue
		}
		if !inCue || budget.full() {
			continue
		}
		speaker := ""
		if m := vttVoiceRe.FindStringSubmatch(ln); m != nil {
			speaker = strings.TrimSpace(m[1])
		}
		text := html2text(stripCueTags(ln))
		if speaker == "" {
			if m := vttSpeakRe.FindStringSubmatch(text); m != nil {
				speaker = strings.TrimSpace(m[1])
				text = strings.TrimSpace(text[len(m[1])+1:])
			}
		}
		if speaker != "" && len(speakers) < maxConnSpeakers && !speakers[speaker] {
			speakers[speaker] = true
			tr.Speakers = append(tr.Speakers, speaker)
		}
		if speaker != "" {
			text = speaker + ": " + text
		}
		text = text[:budget.fit(len(text))]
		seg.WriteString(text)
		seg.WriteByte('\n')
	}
	flush()
	sort.Strings(tr.Speakers)
	return tr, nil
}

// stripCueTags removes WebVTT cue tags (<v Name>, <b>, </i>, <00:01.000>)
// in one pass: a "<" starts a tag when a letter, "/" or digit follows and a
// ">" closes it within 200 bytes.
func stripCueTags(s string) string {
	if !strings.Contains(s, "<") {
		return s
	}
	next := make([]int, len(s)+1) // position of the next '>' at or after i
	next[len(s)] = -1
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == '>' {
			next[i] = i
		} else {
			next[i] = next[i+1]
		}
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '<' && i+1 < len(s) {
			c := s[i+1]
			if j := next[i+1]; j > 0 && j-i <= 201 && (c == '/' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
				i = j
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func html2text(s string) string {
	r := strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&nbsp;", " ", "&lrm;", "", "&rlm;", "", "&quot;", "\"", "&#39;", "'")
	return strings.TrimSpace(r.Replace(s))
}

func hms(sec int) string {
	if sec < 0 {
		sec = 0
	}
	return sprintf("%d:%02d:%02d", sec/3600, sec/60%60, sec%60)
}

func parseYMD(y, m, d string) time.Time {
	t, err := time.ParseInLocation("2006-01-02", y+"-"+m+"-"+d, time.Local)
	if err != nil {
		return time.Time{}
	}
	return t
}

// ------------------------------------------------------------- text for the passage index

func personText(p connPerson) string {
	if p.Name != "" {
		return p.Name + " <" + p.Email + ">"
	}
	return p.Email
}

func peopleText(ps []connPerson, role string) string {
	var out []string
	for _, p := range ps {
		if p.Role == role {
			out = append(out, personText(p))
		}
	}
	return strings.Join(out, ", ")
}

// msgSegments is the indexed text of an Outlook message.
func msgSegments(m *connMail) []Segment {
	var head strings.Builder
	line := func(k, v string) {
		if v = strings.TrimSpace(v); v != "" {
			head.WriteString(k + ": " + v + "\n")
		}
	}
	line("Subject", m.Subject)
	line("From", peopleText(m.People, "from"))
	line("To", firstNonEmpty(peopleText(m.People, "to"), m.DisplayTo))
	line("Cc", firstNonEmpty(peopleText(m.People, "cc"), m.DisplayCc))
	if !m.Date.IsZero() {
		line("Date", m.Date.Format(time.RFC1123Z))
	}
	if len(m.Attach) > 0 {
		line("Attachments", strings.Join(m.Attach, ", "))
	}
	return []Segment{{Text: head.String() + "\n" + m.Body}}
}

// icsSegments is the indexed text of a calendar: one segment per event.
func icsSegments(evs []connEvent) []Segment {
	var out []Segment
	for _, e := range evs {
		var b strings.Builder
		b.WriteString(firstNonEmpty(e.Summary, "Event") + "\n")
		if !e.Start.IsZero() {
			if e.AllDay {
				b.WriteString("When: " + e.Start.Format("Monday 2 January 2006") + "\n")
			} else {
				b.WriteString("When: " + e.Start.Format("Monday 2 January 2006 15:04") + "\n")
			}
		}
		if e.Location != "" {
			b.WriteString("Where: " + e.Location + "\n")
		}
		if t := peopleText(e.People, "organizer"); t != "" {
			b.WriteString("Organizer: " + t + "\n")
		}
		if t := peopleText(e.People, "attendee"); t != "" {
			b.WriteString("Attendees: " + t + "\n")
		}
		if e.Desc != "" {
			b.WriteString("\n" + e.Desc + "\n")
		}
		loc := ""
		if !e.Start.IsZero() {
			loc = "event:" + e.Start.Format("2006-01-02")
		}
		out = append(out, Segment{Loc: loc, Text: b.String()})
	}
	return out
}

// vcfSegments is the indexed text of a vCard file.
func vcfSegments(cards []connCard) []Segment {
	var b strings.Builder
	for _, c := range cards {
		parts := []string{c.Name}
		if c.Title != "" {
			parts = append(parts, c.Title)
		}
		if c.Org != "" {
			parts = append(parts, c.Org)
		}
		parts = append(parts, c.Emails...)
		b.WriteString(strings.Join(parts, " · ") + "\n")
	}
	return []Segment{{Text: b.String()}}
}
