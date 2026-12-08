package fsapi

// SharePoint links (AD-10, E8): the parser behind "Open SharePoint link…".
// It only reads the text of the address: nothing is fetched, nothing leaves
// the Mac. The result names the site (its server-relative web, such as
// "/sites/ProjectAlpha") and the decoded path below it (library, folders,
// file), which sharepoint.go then looks up in the libraries OneDrive syncs.
//
// Forms understood (dummy tenant):
//   https://exampleorg.sharepoint.com/sites/ProjectAlpha/Shared Documents/Plans/Q3.docx
//   …/teams/<site>/…, …/personal/<user>/Documents/…, the root site (…/Shared Documents/…)
//   sharing links with the path in them: /:f:/r/sites/…, /:w:/r/…, /:x:/r/…, /:b:/r/… (any /:<letter>:/r/)
//   sharing links without it: /:f:/s/<site>/<token>, /:w:/g/personal/<user>/<token> → site only
//   list views: …/Forms/AllItems.aspx?id=/sites/…&viewid=…, ?RootFolder=/sites/…
//   _layouts pages: onedrive.aspx?id=…, download.aspx?SourceUrl=…, WopiFrame.aspx?sourcedoc=/sites/…,
//     AccessDenied.aspx?Source=<link>, Doc.aspx?sourcedoc={guid}&file=Q3.docx → site and file name only
//   Teams: teams.microsoft.com/l/file/…?objectUrl=<link>, …/_#/files/General?rootfolder=/sites/… (double-encoded)
//   the address without https://, in <angle brackets> or quotes, with spaces around it.

import (
	"errors"
	"net/url"
	"strings"
)

// spLink is a parsed SharePoint address.
type spLink struct {
	Host string `json:"host,omitempty"` // lower case; "" when the link does not say (Teams channel files)
	// Web is the server-relative site ("/sites/ProjectAlpha", "/teams/x",
	// "/personal/alice_example_com"); "" for the root site.
	Web string `json:"web"`
	// Segs are the decoded path segments below the site: library, folders, file.
	Segs []string `json:"segments"`
	// Form is how the address was written: path, sharing, view, layouts, teams.
	Form string `json:"form"`
	// Kind is the item kind a sharing link announces (folder, word, excel, …); "" when it does not.
	Kind string `json:"kind,omitempty"`
	// NoLocation is set when the link names no place (a sharing token, a
	// document id): only Web (and File) are known.
	NoLocation bool `json:"noLocation,omitempty"`
	// File is a file name the link carries without its folder (Doc.aspx?file=).
	File string `json:"file,omitempty"`
}

// Site is the last segment of the web ("ProjectAlpha"), "" for the root site.
func (l spLink) Site() string {
	if i := strings.LastIndex(l.Web, "/"); i >= 0 {
		return l.Web[i+1:]
	}
	return l.Web
}

var errNotSharePoint = errors.New("this isn’t a SharePoint or Teams address")

// spKinds are the item letters of sharing links (/:f:/…).
var spKinds = map[string]string{"f": "folder", "w": "word", "x": "excel", "p": "powerpoint", "b": "pdf",
	"o": "onenote", "t": "text", "v": "video", "i": "image", "u": "file", "s": "sway", "l": "list"}

// spWebRoots are the first path segments of a site that is not the root site.
var spWebRoots = map[string]bool{"sites": true, "teams": true, "personal": true, "portals": true}

// cleanLinkText trims what a paste brings along: spaces, line breaks,
// quotes, <angle brackets>, a trailing full stop.
func cleanLinkText(s string) string {
	s = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(s), ".,;"))
	for len(s) >= 2 {
		f, l := s[0], s[len(s)-1]
		if (f == '<' && l == '>') || (f == '"' && l == '"') || (f == '\'' && l == '\'') || (f == '(' && l == ')') {
			s = strings.TrimSpace(s[1 : len(s)-1])
			continue
		}
		break
	}
	s = strings.TrimRight(s, ".,;")
	// a link broken over lines by a mail program
	s = strings.NewReplacer("\r", "", "\n", "", "\t", "").Replace(s)
	return s
}

// isSharePointHost reports whether host is a SharePoint Online host
// (exampleorg.sharepoint.com, exampleorg-my.sharepoint.com and the national
// clouds' .sharepoint.us/.de/.cn) or another host with "sharepoint" in its
// first label (an on-premises farm such as sharepoint.example.com).
func isSharePointHost(host string) bool {
	for _, suf := range []string{".sharepoint.com", ".sharepoint.us", ".sharepoint.de", ".sharepoint.cn", ".sharepoint-df.com"} {
		if strings.HasSuffix(host, suf) && len(host) > len(suf) {
			return true
		}
	}
	first, _, _ := strings.Cut(host, ".")
	return strings.Contains(first, "sharepoint") && strings.Contains(host, ".")
}

func isTeamsHost(host string) bool {
	return host == "teams.microsoft.com" || host == "teams.cloud.microsoft" || host == "teams.live.com" ||
		strings.HasSuffix(host, ".teams.microsoft.com")
}

// parseSharePointLink parses a pasted SharePoint or Teams address.
func parseSharePointLink(raw string) (spLink, error) {
	return parseSPLink(cleanLinkText(raw), 0)
}

func parseSPLink(s string, depth int) (spLink, error) {
	if depth > 3 || s == "" {
		return spLink{}, errNotSharePoint
	}
	low := strings.ToLower(s)
	if !strings.HasPrefix(low, "https://") && !strings.HasPrefix(low, "http://") {
		if strings.Contains(low, "://") {
			return spLink{}, errNotSharePoint
		}
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return spLink{}, errNotSharePoint
	}
	host := strings.ToLower(u.Hostname())
	q := lowerQuery(u)
	if isTeamsHost(host) {
		return parseTeamsLink(u, q, depth)
	}
	if !isSharePointHost(host) {
		return spLink{}, errNotSharePoint
	}
	segs, ok := splitEscapedPath(u.EscapedPath())
	if !ok {
		return spLink{}, errors.New("the address has a path Strom can’t use")
	}
	l := spLink{Host: host, Form: "path"}
	// sharing link: /:f:/r/<path> or /:f:/s/<site>/<token>
	if len(segs) >= 2 && len(segs[0]) == 3 && segs[0][0] == ':' && segs[0][2] == ':' {
		l.Kind = spKinds[strings.ToLower(segs[0][1:2])]
		l.Form = "sharing"
		mode := strings.ToLower(segs[1])
		segs = segs[2:]
		switch mode {
		case "r":
			// the real path follows
		case "s", "t", "p":
			root := map[string]string{"s": "sites", "t": "teams", "p": "personal"}[mode]
			l.NoLocation = true
			if len(segs) > 0 {
				l.Web = "/" + root + "/" + segs[0]
			}
			return l, nil
		default: // "g" and anything newer: maybe a web, then the token
			l.NoLocation = true
			if len(segs) >= 2 && spWebRoots[strings.ToLower(segs[0])] {
				l.Web = "/" + strings.ToLower(segs[0]) + "/" + segs[1]
			}
			return l, nil
		}
	}
	l.Web, segs = splitWeb(segs)
	// a server-relative path in the query wins over the page's own path
	for _, key := range []string{"id", "rootfolder", "sourceurl"} {
		if v := q.Get(key); strings.HasPrefix(v, "/") {
			return fromServerRelative(l, v, "view")
		}
	}
	if len(segs) > 0 && strings.EqualFold(segs[0], "_layouts") {
		l.Form = "layouts"
		if v := q.Get("source"); v != "" { // AccessDenied.aspx?Source=<link>
			if inner, err := parseSPLink(v, depth+1); err == nil {
				return inner, nil
			}
		}
		if v := q.Get("sourcedoc"); strings.HasPrefix(v, "/") { // WopiFrame.aspx?sourcedoc=/sites/…
			return fromServerRelative(l, v, "layouts")
		}
		l.Segs = nil
		l.NoLocation = true
		if f := q.Get("file"); f != "" && !strings.ContainsAny(f, "/\\") {
			l.File = f
		}
		return l, nil
	}
	l.Segs = trimViewPage(segs)
	if len(l.Segs) < len(segs) {
		l.Form = "view"
	}
	return l, nil
}

// parseTeamsLink reads the SharePoint address a Teams file link carries.
func parseTeamsLink(u *url.URL, q url.Values, depth int) (spLink, error) {
	if v := q.Get("objecturl"); v != "" {
		l, err := parseSPLink(v, depth+1)
		if err == nil {
			l.Form = "teams"
		}
		return l, err
	}
	// files tab: /_#/files/General?…&rootfolder=%252Fsites%252F…; the fragment holds the query
	frag := u.Fragment
	if i := strings.Index(frag, "?"); i >= 0 {
		if fq, err := url.ParseQuery(frag[i+1:]); err == nil {
			for k, v := range fq {
				if q.Get(strings.ToLower(k)) == "" && len(v) > 0 {
					q.Set(strings.ToLower(k), v[0])
				}
			}
		}
	}
	rf := q.Get("rootfolder")
	for i := 0; i < 3 && strings.Contains(rf, "%"); i++ { // Teams encodes it twice
		d, err := url.PathUnescape(rf)
		if err != nil {
			break
		}
		rf = d
	}
	if strings.HasPrefix(rf, "/") {
		host := ""
		if b := q.Get("baseurl"); b != "" {
			if bu, err := url.Parse(b); err == nil && isSharePointHost(strings.ToLower(bu.Hostname())) {
				host = strings.ToLower(bu.Hostname())
			}
		}
		return fromServerRelative(spLink{Host: host}, rf, "teams")
	}
	return spLink{}, errors.New("this Teams link doesn’t contain the file’s location")
}

// fromServerRelative fills l from a decoded server-relative path such as
// "/sites/ProjectAlpha/Shared Documents/Plans".
func fromServerRelative(l spLink, p, form string) (spLink, error) {
	var segs []string
	for _, s := range strings.Split(p, "/") {
		if s == "" {
			continue
		}
		if !safeSegment(s) {
			return spLink{}, errors.New("the address has a path Strom can’t use")
		}
		segs = append(segs, s)
	}
	l.Web, segs = splitWeb(segs)
	l.Segs = trimViewPage(segs)
	l.Form = form
	l.NoLocation = false
	return l, nil
}

// splitWeb takes the site off the front of segs.
func splitWeb(segs []string) (string, []string) {
	if len(segs) >= 2 && spWebRoots[strings.ToLower(segs[0])] {
		return "/" + strings.ToLower(segs[0]) + "/" + segs[1], segs[2:]
	}
	return "", segs
}

// trimViewPage drops a list view page from the end: "Forms/AllItems.aspx",
// "Forms/Thumbnails.aspx" and the like.
func trimViewPage(segs []string) []string {
	if len(segs) == 0 {
		return nil
	}
	for i, s := range segs {
		if strings.EqualFold(s, "Forms") && i+1 < len(segs) && strings.HasSuffix(strings.ToLower(segs[len(segs)-1]), ".aspx") {
			return segs[:i]
		}
	}
	return segs
}

// splitEscapedPath splits an escaped URL path into decoded segments; a
// segment that decodes to ".", "..", or holds a slash or a control
// character makes the whole path unusable (it could leave the library).
func splitEscapedPath(p string) ([]string, bool) {
	var out []string
	for _, s := range strings.Split(p, "/") {
		if s == "" {
			continue
		}
		d, err := url.PathUnescape(s)
		if err != nil || !safeSegment(d) {
			return nil, false
		}
		out = append(out, d)
	}
	return out, true
}

func safeSegment(s string) bool {
	if s == "" || s == "." || s == ".." || strings.ContainsAny(s, "/\\") {
		return false
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// lowerQuery returns the query with lower-case keys (SharePoint writes id,
// ID, RootFolder and rootfolder alike).
func lowerQuery(u *url.URL) url.Values {
	out := url.Values{}
	for k, v := range u.Query() {
		if len(v) > 0 && out.Get(strings.ToLower(k)) == "" {
			out.Set(strings.ToLower(k), v[0])
		}
	}
	return out
}

// spLinkURL writes a canonical web address for host, web and segs (each
// segment escaped).
func spLinkURL(host, web string, segs []string) string {
	var b strings.Builder
	b.WriteString("https://")
	b.WriteString(host)
	for _, s := range strings.Split(web, "/") {
		if s != "" {
			b.WriteString("/")
			b.WriteString(url.PathEscape(s))
		}
	}
	for _, s := range segs {
		b.WriteString("/")
		b.WriteString(url.PathEscape(s))
	}
	return b.String()
}
