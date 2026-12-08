package mind

// Entity rules (§19.3 step 1, always on, no model): path segments, name
// tokens, dates, project codes, customer roots, the known entity dictionary
// and doctype keywords. Produce `about` edges with source "inferred".

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Evidence kinds produced by rules.
const (
	EvYear     = "year"
	EvCode     = "code"
	EvCustomer = "customer_root"
	EvDict     = "dictionary"
	EvDoctype  = "doctype"
	EvLLM      = "model"
	EvUser     = "user"
	EvAccepted = "accepted"
)

var ruleEvidence = map[string]bool{EvYear: true, EvCode: true, EvCustomer: true, EvDict: true, EvDoctype: true}

type ruleHit struct {
	Type, Name string
	Weight     float64
	Ev         Evidence
	EntityID   string // resolved existing entity (dictionary)
}

var (
	yearRe  = regexp.MustCompile(`(?:^|[^0-9])((?:19|20)\d{2})(?:[-_.]?(?:0[1-9]|1[0-2]))?(?:[^0-9]|$)`)
	ymdRe   = regexp.MustCompile(`(?:^|[^0-9])((?:19|20)\d{2})(?:0[1-9]|1[0-2])(?:0[1-9]|[12]\d|3[01])(?:[^0-9]|$)`)
	codeRe  = regexp.MustCompile(`(?:^|[^A-Za-z0-9])([A-Z][A-Z0-9]{1,9}-\d{1,6})(?:[^0-9]|$)`)
	codeBad = map[string]bool{"UTF": true, "ISO": true, "SHA": true, "MD": true, "RFC": true, "COVID": true, "IMG": true,
		"DSC": true, "DCIM": true, "PXL": true, "MP": true, "CD": true, "DVD": true, "USB": true, "TV": true, "WIN": true,
		// standards, paper, media and codecs
		"DIN": true, "EN": true, "PDF": true, "IEEE": true, "HEVC": true, "AAC": true, "AVC": true, "AV": true,
		"FLAC": true, "OGG": true, "WAV": true, "MKV": true, "MOV": true, "JPEG": true, "PNG": true, "RAW": true,
		"HD": true, "UHD": true, "FHD": true, "VP": true, "CR": true,
		// security ids, versions, weeks
		"CVE": true, "CWE": true, "CVSS": true, "KW": true, "CW": true, "WK": true, "VERSION": true, "VER": true,
		"REV": true, "REL": true, "RELEASE": true, "BUILD": true, "DRAFT": true, "FY": true, "QTR": true}
	// codeBadRe: Q1, H2, FY24, A4, B5, C6, MP3, MP4, H264, V2, W12, 4K, 1080P …
	codeBadRe = regexp.MustCompile(`^(Q[1-4]|H[12]|FY\d{0,4}|[A-C]\d{1,2}|MP\d|M4[AV]|[HX]\d{3}|V\d{1,3}|R\d{1,3}|W\d{1,2}|\d+[KP]|\d+FPS|UTF\d*|SHA\d*|MD\d|AV\d|VP\d|CR\d|KW\d*|CW\d*)$`)
	// autoNameFirst: first word of names that devices and apps give files.
	autoNameFirst = map[string]bool{"screenshot": true, "bildschirmfoto": true, "bildschirmaufnahme": true,
		"snimek": true, "scan": true, "scanned": true, "scannen": true, "sken": true, "skenovani": true,
		"img": true, "dsc": true, "dscn": true, "pxl": true, "mvimg": true, "dcim": true, "vid": true}
	// autoNameRest: words that may follow in such a name without making it a real one.
	autoNameRest = map[string]bool{"at": true, "um": true, "v": true, "am": true, "pm": true, "de": true, "copy": true,
		"kopie": true, "nr": true, "no": true, "cislo": true, "page": true, "seite": true, "strana": true, "s": true,
		"obrazovky": true, "screen": true, "shot": true, "recording": true, "aufnahme": true, "of": true, "von": true}
)

func codeIsBad(prefix string) bool { return codeBad[prefix] || codeBadRe.MatchString(prefix) }

// isAutoName reports whether a file name (without extension) is one that a
// device or app generated: Screenshot 2025-01-02 at 10.11.12, Bildschirmfoto,
// Snímek obrazovky, Scan 3, IMG_1234, DSC_0001 …. No entity comes from it.
func isAutoName(stem string) bool {
	toks := Tokens(stem)
	if len(toks) == 0 {
		return false
	}
	first := toks[0]
	if first == "screen" && len(toks) > 1 && (toks[1] == "shot" || toks[1] == "recording") {
		first, toks = "screenshot", toks[1:]
	}
	if !autoNameFirst[first] {
		return false
	}
	camera := first == "img" || first == "dsc" || first == "dscn" || first == "pxl" || first == "mvimg" || first == "dcim" || first == "vid"
	for _, t := range toks[1:] {
		if isDigits(t) || autoNameRest[t] {
			continue
		}
		if camera && strings.ContainsAny(t, "0123456789") {
			continue // IMG_E1234
		}
		return false
	}
	return len(toks) > 1 || !camera
}

// doctypeWords maps folded keywords to doctype names.
var doctypeWords = map[string]string{
	"invoice": "Invoice", "invoices": "Invoice", "rechnung": "Invoice", "faktura": "Invoice", "fakturu": "Invoice", "faktury": "Invoice", "bill": "Invoice",
	"contract": "Contract", "vertrag": "Contract", "smlouva": "Contract", "smlouvy": "Contract", "agreement": "Contract", "nda": "Contract",
	"offer": "Offer", "angebot": "Offer", "nabidka": "Offer", "quote": "Offer", "quotation": "Offer", "proposal": "Offer",
	"sow":     "Statement of work",
	"minutes": "Minutes", "protokoll": "Minutes", "zapis": "Minutes",
	"report": "Report", "bericht": "Report", "zprava": "Report",
	"slides": "Presentation", "deck": "Presentation", "presentation": "Presentation", "prasentation": "Presentation", "prezentace": "Presentation",
	"cv": "CV", "resume": "CV", "lebenslauf": "CV", "zivotopis": "CV",
	"receipt": "Receipt", "quittung": "Receipt", "uctenka": "Receipt", "beleg": "Receipt",
	"scan": "Scan",
	"spec": "Specification", "specification": "Specification", "spezifikation": "Specification", "konzept": "Specification", "concept": "Specification",
	"timesheet": "Timesheet", "stundenzettel": "Timesheet",
	"payslip": "Payslip", "gehaltsabrechnung": "Payslip", "vyplatnice": "Payslip",
}

var doctypeExts = map[string]string{
	"ppt": "Presentation", "pptx": "Presentation", "key": "Presentation", "odp": "Presentation",
	"xls": "Spreadsheet", "xlsx": "Spreadsheet", "numbers": "Spreadsheet", "ods": "Spreadsheet", "csv": "Spreadsheet",
	"jpg": "Image", "jpeg": "Image", "png": "Image", "heic": "Image", "gif": "Image", "webp": "Image", "tif": "Image", "tiff": "Image",
	"mp4": "Video", "mov": "Video", "m4v": "Video", "mkv": "Video",
	"mp3": "Audio", "m4a": "Audio", "wav": "Audio",
	"zip": "Archive", "7z": "Archive", "rar": "Archive", "tar": "Archive", "gz": "Archive",
	"eml": "Email", "msg": "Email", "ics": "Calendar", "vcf": "Contact", "vtt": "Transcript",
}

// doctypeWord maps a folded token (singular or English plural) to a doctype.
func doctypeWord(t string) (string, bool) {
	if d, ok := doctypeWords[t]; ok {
		return d, true
	}
	if len(t) > 4 && strings.HasSuffix(t, "s") {
		d, ok := doctypeWords[t[:len(t)-1]]
		return d, ok
	}
	return "", false
}

// DoctypeOf returns the doctype of a file name by keywords, then extension.
func DoctypeOf(name string) string {
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	for _, t := range Tokens(stem) {
		if d, ok := doctypeWord(t); ok {
			return d
		}
	}
	if strings.Contains(Fold(stem), "statement of work") {
		return "Statement of work"
	}
	return doctypeExts[extOf(name)]
}

// segmentsOf returns the folder names between root and the file's folder.
func segmentsOf(root, p string) []string {
	rel := strings.TrimPrefix(strings.TrimPrefix(filepath.Dir(p), root), "/")
	if rel == "" || rel == "." {
		return nil
	}
	return strings.Split(rel, "/")
}

// ruleHits computes the rule-based entities of a file.
func (m *Mind) ruleHitsLocked(n *Node, s Settings, now time.Time) []ruleHit {
	var hits []ruleHit
	seen := map[string]bool{}
	add := func(h ruleHit) {
		k := h.Type + "|" + Fold(h.Name)
		if h.EntityID != "" {
			k = h.EntityID
		}
		if seen[k] {
			return
		}
		seen[k] = true
		hits = append(hits, h)
	}
	root := m.rootOf(s, n.Path)
	segs := segmentsOf(root, n.Path)
	stem := strings.TrimSuffix(n.Name, filepath.Ext(n.Name))
	if n.Kind == KindFolder {
		stem = n.Name
	}
	maxYear := now.Year() + 1
	// customer roots: the first folder below a customer root names the customer
	for _, cr := range s.CustomerRoots {
		if within(n.Path, cr) && n.Path != cr {
			rel := strings.TrimPrefix(n.Path, cr+"/")
			first, _, _ := strings.Cut(rel, "/")
			if first != "" && (first != n.Name || n.Kind == KindFolder) && !isBareYear(first) { // a year folder is no customer
				add(ruleHit{Type: TypeCustomer, Name: first, Weight: 0.9,
					Ev: Evidence{Kind: EvCustomer, Text: sprintf("folder “%s” under customer root %s", first, displayPath(cr, m.opts.Home))}})
			}
		}
	}
	type src struct {
		text   string
		inName bool
	}
	// names that a device or app generated give no entities (B3-11)
	auto := n.Kind == KindFile && isAutoName(stem)
	var srcs []src
	if !auto {
		srcs = append(srcs, src{stem, true})
	}
	for _, sg := range segs {
		srcs = append(srcs, src{sg, false})
	}
	for _, sc := range srcs {
		w := 0.7
		where := "folder “" + sc.text + "”"
		if sc.inName {
			w, where = 0.85, "the name"
		}
		for _, mm := range codeRe.FindAllStringSubmatch(sc.text, -1) {
			code := mm[1]
			prefix, _, _ := strings.Cut(code, "-")
			if codeIsBad(prefix) {
				continue
			}
			h := ruleHit{Type: TypeProject, Name: code, Weight: w + 0.05, Ev: Evidence{Kind: EvCode, Text: sprintf("project code %s in %s", code, where)}}
			if e := m.g.lookupEntity(code); e != nil {
				h.EntityID = e.ID
			}
			add(h)
		}
		for _, re := range []*regexp.Regexp{yearRe, ymdRe} {
			for _, mm := range re.FindAllStringSubmatch(sc.text, -1) {
				y, _ := strconv.Atoi(mm[1])
				if y < 1990 || y > maxYear {
					continue
				}
				add(ruleHit{Type: TypeYear, Name: mm[1], Weight: w * 0.8, Ev: Evidence{Kind: EvYear, Text: sprintf("year %s in %s", mm[1], where)}})
			}
		}
		// dictionary: n-grams (≤ 4 tokens) of known entity names/aliases
		// (as written, or another form of each word: "Vzoráka" for Vzorák, E4)
		toks := Tokens(sc.text)
		for i := range toks {
			plen := -1
			for j := i; j < len(toks) && j < i+4; j++ {
				plen += len(toks[j]) + 1
				if plen < 3 {
					continue
				}
				id, exact, ok := m.g.entityByForm(toks[i:j+1], false)
				if !ok {
					continue
				}
				e := m.g.Nodes[id]
				if e == nil || e.Type == TypeYear || e.Type == TypeDoctype {
					continue
				}
				h := ruleHit{Type: e.Type, Name: e.Name, EntityID: e.ID, Weight: w * 0.9,
					Ev: Evidence{Kind: EvDict, Text: sprintf("“%s” in %s", e.Name, where)}}
				if !exact {
					h.Weight = w * 0.85
					h.Ev.Text = sprintf("“%s” (as “%s”) in %s", e.Name, formAsWritten(sc.text, toks[i:j+1]), where)
				}
				add(h)
			}
		}
	}
	if n.Kind == KindFile {
		d := DoctypeOf(n.Name)
		if auto {
			d = doctypeExts[extOf(n.Name)]
		}
		if d != "" {
			add(ruleHit{Type: TypeDoctype, Name: d, Weight: 0.6, Ev: Evidence{Kind: EvDoctype, Text: "document type " + d + " from the name"}})
		}
	}
	return hits
}

// applyRulesLocked links n to its rule entities and drops inferred rule
// edges that no longer hold (e.g. after a move).
func (m *Mind) applyRulesLocked(n *Node, s Settings) {
	now := m.now()
	ms := now.UnixMilli()
	hits := m.ruleHitsLocked(n, s, now)
	keep := map[string]bool{}
	for _, h := range hits {
		var e *Node
		if h.EntityID != "" {
			e = m.g.Nodes[h.EntityID]
		} else {
			e = m.g.ensureEntity(h.Type, h.Name, "rules", ms)
		}
		if e == nil || m.never["block|"+n.ID+"|"+e.ID] {
			continue
		}
		if e.Type == TypeDoctype && n.Doctype == "" {
			n.Doctype = e.Name
		}
		h.Ev.Time = ms
		m.g.setEdge(EdgeAbout, n.ID, e.ID, h.Weight, SrcInferred, ms, h.Ev)
		keep[e.ID] = true
	}
	for _, e := range m.g.edgesOf(n.ID, EdgeAbout) {
		if e.From != n.ID || e.Source != SrcInferred || keep[e.To] {
			continue
		}
		onlyRules := true
		for _, ev := range e.Evidence {
			if !ruleEvidence[ev.Kind] {
				onlyRules = false
			}
		}
		if onlyRules {
			m.g.removeEdgeKey(edgeKey(e.Kind, e.From, e.To))
		}
	}
	m.dirty = true
}

func displayPath(p, home string) string {
	if home != "" && within(p, home) {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}
