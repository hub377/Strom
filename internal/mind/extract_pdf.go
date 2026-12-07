package mind

// Best-effort PDF text extraction in pure Go (§20.1). No xref parsing: the
// file is scanned for "N G obj … endobj" (plus objects inside /ObjStm
// object streams), streams are decoded (FlateDecode, ASCIIHex, ASCII85),
// the page tree is followed from the catalog to get per-page content
// streams and fonts, and text-showing operators (Tj TJ ' ") are decoded
// with the font's /ToUnicode CMap or a simple encoding (WinAnsi,
// MacRoman, Standard/PDFDoc + /Differences). When the page tree cannot be
// followed, every content-like stream is read as one text without pages.
// Encrypted PDFs are refused. Anything unexpected → skip, never fatal.

import (
	"bytes"
	"context"
	"encoding/ascii85"
	"encoding/hex"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
)

type pdfObj struct {
	dict   string // the object's text before "stream" (dict or value)
	stream []byte // raw (undecoded) stream data, nil if none
}

type pdfDoc struct {
	objs     map[int]*pdfObj
	fonts    map[int]*pdfFont
	ctx      context.Context
	inflated int64       // bytes inflated so far (bounded by MaxDecompressed, g_bounds.go)
	text     *textBudget // text still to gather (g_bounds.go)
	cmapLeft int         // what the ToUnicode maps may still hold (maxCMapBytes)
}

var (
	xrefEncryptRe = regexp.MustCompile(`/Type\s*/XRef[^>]*/Encrypt|/Encrypt[^>]*/Type\s*/XRef`)
	objStmRe      = regexp.MustCompile(`/Type\s*/ObjStm`)
	pagesTypeRe   = regexp.MustCompile(`/Type\s*/Pages\b`)
	fontEntryRe   = regexp.MustCompile(`/([^\s/<>\[\]()]+)\s*(\d+\s+\d+\s+R|<<)`)
	bfrangeLineRe = regexp.MustCompile(`<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>\s*(<[0-9A-Fa-f]*>|\[[^\]]*\])`)
	diffTokRe     = regexp.MustCompile(`\d+|/[^\s/\[\]]+`)
	pdfObjRe      = regexp.MustCompile(`(\d+)\s+(\d+)\s+obj\b`)
	pdfRefRe      = regexp.MustCompile(`^\s*(\d+)\s+(\d+)\s+R`)
	pdfRefAllRe   = regexp.MustCompile(`(\d+)\s+(\d+)\s+R\b`)
)

// ExtractPDFBytes extracts text from a PDF file's bytes: one segment per
// page ("page:N") when the page tree can be followed, else one segment.
func ExtractPDFBytes(ctx context.Context, b []byte) ([]Segment, error) {
	if !bytes.HasPrefix(bytes.TrimLeft(b[:min(len(b), 1024)], "\x00\r\n\t "), []byte("%PDF")) && !bytes.Contains(b[:min(len(b), 1024)], []byte("%PDF-")) {
		return nil, errors.New("not a PDF file")
	}
	d := &pdfDoc{objs: map[int]*pdfObj{}, fonts: map[int]*pdfFont{}, ctx: ctx, text: newTextBudget(), cmapLeft: maxCMapBytes}
	d.scan(b)
	if len(d.objs) == 0 {
		return nil, errors.New("no PDF objects found")
	}
	if bytes.Contains(b, []byte("/Encrypt")) && trailerHas(b, "/Encrypt") {
		return nil, errors.New("encrypted PDF")
	}
	d.expandObjStreams()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	pages := d.pages(b)
	var segs []Segment
	if len(pages) > 0 {
		for i, pg := range pages {
			if ctx.Err() != nil {
				return segs, ctx.Err()
			}
			if d.text.full() {
				break // enough text gathered; the rest would not be kept
			}
			t := d.pageText(pg)
			segs = append(segs, Segment{Loc: "page:" + strconv.Itoa(i+1), Text: t})
		}
		if segsLen(segs) > 0 {
			return segs, nil
		}
	}
	// fallback: every stream that looks like page content
	var sb strings.Builder
	for _, num := range sortedInts(d.objs) {
		o := d.objs[num]
		if o.stream == nil || strings.Contains(o.dict, "/Subtype/Image") || strings.Contains(o.dict, "/Subtype /Image") ||
			strings.Contains(o.dict, "/Type/XRef") || strings.Contains(o.dict, "/Type /XRef") {
			continue
		}
		data := d.decodeStream(o)
		if data == nil || !bytes.Contains(data, []byte("BT")) || !bytes.Contains(data, []byte("ET")) {
			continue
		}
		sb.WriteString(d.contentText(data, nil))
		sb.WriteString("\n\n")
		if ctx.Err() != nil || d.text.full() {
			break
		}
	}
	if strings.TrimSpace(sb.String()) == "" {
		return nil, errors.New("no text in PDF (scanned or unsupported encoding)")
	}
	return []Segment{{Text: sb.String()}}, nil
}

func trailerHas(b []byte, key string) bool {
	i := bytes.LastIndex(b, []byte("trailer"))
	if i >= 0 && bytes.Contains(b[i:min(len(b), i+2048)], []byte(key)) {
		return true
	}
	// xref streams carry the trailer keys in their dict
	return xrefEncryptRe.Match(b)
}

func sortedInts[V any](m map[int]V) []int {
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}

// scan finds all top-level objects (later definitions win, like
// incremental updates). Matches inside a stream whose /Length is known
// are skipped.
func (d *pdfDoc) scan(b []byte) {
	locs := pdfObjRe.FindAllSubmatchIndex(b, -1)
	minStart := 0
	for i, l := range locs {
		if l[0] < minStart {
			continue
		}
		if l[0] > 0 && !isDelim(b[l[0]-1]) {
			continue
		}
		num, _ := strconv.Atoi(string(b[l[2]:l[3]]))
		start := l[1]
		end := len(b)
		for j := i + 1; j < len(locs); j++ {
			if locs[j][0] >= start {
				end = locs[j][0]
				break
			}
		}
		body := b[start:end]
		o := &pdfObj{}
		si := streamStart(body)
		if si >= 0 {
			o.dict = string(body[:si])
			if n := pdfLength(o.dict); n > 0 && start+si+n <= len(b) && bytes.HasPrefix(bytes.TrimLeft(b[start+si+n:min(len(b), start+si+n+32)], "\r\n \t"), []byte("endstream")) {
				o.stream = b[start+si : start+si+n]
				minStart = start + si + n
			} else {
				data := body[si:]
				if e := bytes.LastIndex(data, []byte("endstream")); e >= 0 {
					data = bytes.TrimRight(data[:e], "\r\n")
				}
				o.stream = data
			}
		} else {
			if e := bytes.Index(body, []byte("endobj")); e >= 0 {
				body = body[:e]
			}
			o.dict = string(body)
		}
		d.objs[num] = o
	}
}

// streamStart returns the offset of stream data inside an object body, or -1.
func streamStart(body []byte) int {
	i := bytes.Index(body, []byte("stream"))
	if i < 0 {
		return -1
	}
	if e := bytes.Index(body, []byte("endobj")); e >= 0 && e < i {
		return -1
	}
	if i >= 3 && string(body[i-3:i]) == "end" {
		return -1
	}
	j := i + len("stream")
	if j < len(body) && body[j] == '\r' {
		j++
	}
	if j < len(body) && body[j] == '\n' {
		j++
	}
	return j
}

var pdfLengthRe = regexp.MustCompile(`/Length\s+(\d+)(\s+\d+\s+R)?`)

func pdfLength(dict string) int {
	m := pdfLengthRe.FindStringSubmatch(dict)
	if m == nil || m[2] != "" {
		return -1
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// expandObjStreams adds the objects stored in /ObjStm streams (PDF 1.5+:
// page and font dictionaries usually live there).
func (d *pdfDoc) expandObjStreams() {
	for _, num := range sortedInts(d.objs) {
		o := d.objs[num]
		if o.stream == nil || !objStmRe.MatchString(o.dict) {
			continue
		}
		data := d.decodeStream(o)
		if data == nil {
			continue
		}
		n := dictInt(o.dict, "N")
		first := dictInt(o.dict, "First")
		if n <= 0 || first <= 0 || first > len(data) {
			continue
		}
		hdr := strings.Fields(string(data[:first]))
		type ent struct{ num, off int }
		var ents []ent
		for i := 0; i+1 < len(hdr) && len(ents) < n; i += 2 {
			a, e1 := strconv.Atoi(hdr[i])
			b, e2 := strconv.Atoi(hdr[i+1])
			if e1 != nil || e2 != nil {
				break
			}
			ents = append(ents, ent{a, b})
		}
		// Each object runs to the next offset. Offsets increase in a valid
		// stream; sorted, the objects never overlap, so together they copy
		// the stream at most once however the offsets repeat or alternate.
		sort.SliceStable(ents, func(i, j int) bool { return ents[i].off < ents[j].off })
		for i, e := range ents {
			s := first + e.off
			end := len(data)
			if i+1 < len(ents) {
				end = first + ents[i+1].off
			}
			if s < 0 || s > end || end > len(data) {
				continue
			}
			if _, exists := d.objs[e.num]; !exists {
				d.objs[e.num] = &pdfObj{dict: string(data[s:end])}
			}
		}
	}
}

var dictIntRes = map[string]*regexp.Regexp{}

func dictInt(dict, key string) int {
	re, ok := dictIntRes[key]
	if !ok {
		re = regexp.MustCompile(`/` + key + `\s+(\d+)\b(\s+\d+\s+R)?`)
	}
	m := re.FindStringSubmatch(dict)
	if m == nil || m[2] != "" {
		return 0
	}
	v, _ := strconv.Atoi(m[1])
	return v
}

func init() {
	for _, k := range []string{"N", "First", "Predictor", "Columns"} {
		dictIntRes[k] = regexp.MustCompile(`/` + k + `\s+(\d+)\b(\s+\d+\s+R)?`)
	}
}

// decodeStream applies the stream's filters; nil when unsupported/broken.
func (d *pdfDoc) decodeStream(o *pdfObj) []byte {
	data := o.stream
	filters := pdfFilters(o.dict)
	for _, f := range filters {
		var err error
		switch f {
		case "FlateDecode", "Fl":
			data, err = d.inflateBudget(data)
			if err == nil {
				if p := dictInt(o.dict, "Predictor"); p >= 10 {
					data = pngUnpredict(data, max(dictInt(o.dict, "Columns"), 1))
				}
			}
		case "ASCIIHexDecode", "AHx":
			data, err = asciiHex(data)
		case "ASCII85Decode", "A85":
			data, err = ascii85Decode(data)
		default:
			return nil // LZW, DCT, JBIG2, Crypt…: not text we can read
		}
		if err != nil && len(data) == 0 {
			return nil
		}
	}
	return data
}

var pdfFilterRe = regexp.MustCompile(`/Filter\s*(\[[^\]]*\]|/[A-Za-z0-9]+)`)

func pdfFilters(dict string) []string {
	m := pdfFilterRe.FindStringSubmatch(dict)
	if m == nil {
		return nil
	}
	var out []string
	for _, f := range strings.Split(m[1], "/")[1:] {
		f = strings.Trim(f, " []\r\n\t")
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}

func pngUnpredict(b []byte, cols int) []byte {
	row := cols + 1
	if row <= 1 || len(b)%row != 0 {
		return b
	}
	out := make([]byte, 0, len(b)/row*cols)
	prev := make([]byte, cols)
	for i := 0; i+row <= len(b); i += row {
		ft, cur := b[i], append([]byte(nil), b[i+1:i+row]...)
		for j := range cur {
			var a, c byte
			if j > 0 {
				a = cur[j-1]
				c = prev[j-1]
			}
			up := prev[j]
			switch ft {
			case 1:
				cur[j] += a
			case 2:
				cur[j] += up
			case 3:
				cur[j] += byte((int(a) + int(up)) / 2)
			case 4:
				p := int(a) + int(up) - int(c)
				pa, pb, pc := abs(p-int(a)), abs(p-int(up)), abs(p-int(c))
				if pa <= pb && pa <= pc {
					cur[j] += a
				} else if pb <= pc {
					cur[j] += up
				} else {
					cur[j] += c
				}
			}
		}
		out = append(out, cur...)
		prev = cur
	}
	return out
}

func asciiHex(b []byte) ([]byte, error) {
	var clean []byte
	for _, c := range b {
		if c == '>' {
			break
		}
		if isHex(c) {
			clean = append(clean, c)
		}
	}
	if len(clean)%2 == 1 {
		clean = append(clean, '0')
	}
	return hex.DecodeString(string(clean))
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func ascii85Decode(b []byte) ([]byte, error) {
	b = bytes.TrimPrefix(bytes.TrimSpace(b), []byte("<~"))
	if i := bytes.Index(b, []byte("~>")); i >= 0 {
		b = b[:i]
	}
	out := make([]byte, len(b)*4/5+4)
	n, _, err := ascii85.Decode(out, b, true)
	return out[:n], err
}

// ------------------------------------------------------------- object helpers

// resolve follows "N G R" to the referenced object's dict text.
func (d *pdfDoc) resolve(v string) (string, *pdfObj) {
	for i := 0; i < 8; i++ {
		m := pdfRefRe.FindStringSubmatch(v)
		if m == nil {
			return v, nil
		}
		num, _ := strconv.Atoi(m[1])
		o := d.objs[num]
		if o == nil {
			return "", nil
		}
		if o.stream != nil {
			return o.dict, o
		}
		v = o.dict
	}
	return v, nil
}

// dictValue returns the raw value of /key in dict (a ref, a name, a
// number, an array or a nested dict).
func dictValue(dict, key string) string {
	k := "/" + key
	i := 0
	depth := 0
	for i < len(dict) {
		c := dict[i]
		switch {
		case c == '(':
			i = skipString(dict, i)
			continue
		case c == '<' && i+1 < len(dict) && dict[i+1] == '<':
			depth++
			i += 2
			continue
		case c == '>' && i+1 < len(dict) && dict[i+1] == '>':
			depth--
			i += 2
			continue
		case c == '/' && depth == 1 && strings.HasPrefix(dict[i:], k) && (i+len(k) == len(dict) || isDelim(dict[i+len(k)])):
			return readValue(dict[i+len(k):])
		}
		i++
	}
	return ""
}

func isDelim(c byte) bool {
	return strings.IndexByte(" \t\r\n\f/<>[]()%", c) >= 0
}

func skipString(s string, i int) int {
	depth := 0
	for i < len(s) {
		switch s[i] {
		case '\\':
			i++
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
		i++
	}
	return i
}

// readValue reads one PDF value from the start of s.
func readValue(s string) string {
	s = strings.TrimLeft(s, " \t\r\n\f")
	if s == "" {
		return ""
	}
	switch {
	case strings.HasPrefix(s, "<<"):
		depth := 0
		for i := 0; i+1 < len(s); i++ {
			if s[i] == '(' {
				i = skipString(s, i) - 1
				continue
			}
			if s[i] == '<' && s[i+1] == '<' {
				depth++
				i++
			} else if s[i] == '>' && s[i+1] == '>' {
				depth--
				i++
				if depth == 0 {
					return s[:i+1]
				}
			}
		}
		return s
	case s[0] == '[':
		depth := 0
		for i := 0; i < len(s); i++ {
			switch s[i] {
			case '(':
				i = skipString(s, i) - 1
			case '[':
				depth++
			case ']':
				depth--
				if depth == 0 {
					return s[:i+1]
				}
			}
		}
		return s
	case s[0] == '/':
		j := 1
		for j < len(s) && !isDelim(s[j]) {
			j++
		}
		return s[:j]
	}
	if m := pdfRefRe.FindString(s); m != "" {
		return strings.TrimSpace(m)
	}
	j := 0
	for j < len(s) && !isDelim(s[j]) {
		j++
	}
	return s[:j]
}

func refNums(v string) []int {
	var out []int
	for _, m := range pdfRefAllRe.FindAllStringSubmatch(v, -1) {
		n, _ := strconv.Atoi(m[1])
		out = append(out, n)
	}
	return out
}

// ------------------------------------------------------------- page tree

type pdfPage struct {
	contents  []int
	resources string // dict text (resolved)
}

var catalogRe = regexp.MustCompile(`/Type\s*/Catalog\b`)

func (d *pdfDoc) pages(b []byte) []pdfPage {
	root := -1
	if i := bytes.LastIndex(b, []byte("/Root")); i >= 0 {
		if m := pdfRefRe.FindSubmatch(b[i+5:]); m != nil {
			root, _ = strconv.Atoi(string(m[1]))
		}
	}
	if o := d.objs[root]; o == nil || !catalogRe.MatchString(o.dict) {
		root = -1
		for _, n := range sortedInts(d.objs) {
			if catalogRe.MatchString(d.objs[n].dict) {
				root = n
			}
		}
	}
	if root < 0 {
		return nil
	}
	ps := refNums(dictValue(d.objs[root].dict, "Pages"))
	if len(ps) == 0 {
		return nil
	}
	var out []pdfPage
	seen := map[int]bool{}
	var walk func(num int, inherited string, depth int)
	walk = func(num int, inherited string, depth int) {
		if seen[num] || depth > 64 || len(out) >= MaxNativePages || d.ctx.Err() != nil {
			return
		}
		seen[num] = true
		o := d.objs[num]
		if o == nil {
			return
		}
		res := dictValue(o.dict, "Resources")
		if res != "" {
			res, _ = d.resolve(res)
		} else {
			res = inherited
		}
		kids := dictValue(o.dict, "Kids")
		if kids != "" || pagesTypeRe.MatchString(o.dict) {
			if strings.HasPrefix(strings.TrimSpace(kids), "[") {
				for _, k := range refNums(kids) {
					walk(k, res, depth+1)
				}
			} else if v, _ := d.resolve(kids); v != "" {
				for _, k := range refNums(v) {
					walk(k, res, depth+1)
				}
			}
			return
		}
		pg := pdfPage{resources: res}
		c := dictValue(o.dict, "Contents")
		if strings.HasPrefix(strings.TrimSpace(c), "[") {
			pg.contents = refNums(c)
		} else if ns := refNums(c); len(ns) == 1 {
			// a ref to a stream, or to an array of refs
			if t := d.objs[ns[0]]; t != nil && t.stream == nil && strings.HasPrefix(strings.TrimSpace(t.dict), "[") {
				pg.contents = refNums(t.dict)
			} else {
				pg.contents = ns
			}
		}
		out = append(out, pg)
	}
	walk(ps[0], "", 0)
	return out
}

func (d *pdfDoc) pageText(pg pdfPage) string {
	fonts := d.fontsOf(pg.resources)
	var all []byte
	seen := map[int]bool{}
	for _, n := range pg.contents {
		if d.ctx.Err() != nil {
			break
		}
		// a stream listed again on the same page is read once: a crafted
		// /Contents can repeat one stream thousands of times
		if seen[n] {
			continue
		}
		seen[n] = true
		o := d.objs[n]
		if o == nil || o.stream == nil {
			continue
		}
		if data := d.decodeStream(o); data != nil {
			all = append(all, data...)
			all = append(all, '\n')
		}
	}
	return d.contentText(all, fonts)
}

// fontsOf maps resource font names (F1) to decoded fonts.
func (d *pdfDoc) fontsOf(res string) map[string]*pdfFont {
	out := map[string]*pdfFont{}
	fv := dictValue(res, "Font")
	if fv == "" {
		return out
	}
	fd, _ := d.resolve(fv)
	// entries "/F1 5 0 R" or inline dicts
	for _, m := range fontEntryRe.FindAllStringSubmatchIndex(fd, -1) {
		name := fd[m[2]:m[3]]
		val := readValue(fd[m[4]:])
		if strings.HasPrefix(val, "<<") {
			out[name] = d.buildFont(val)
			continue
		}
		ns := refNums(val)
		if len(ns) == 0 {
			continue
		}
		f, ok := d.fonts[ns[0]]
		if !ok {
			txt, _ := d.resolve(val)
			f = d.buildFont(txt)
			d.fonts[ns[0]] = f
		}
		out[name] = f
	}
	return out
}

// ------------------------------------------------------------- fonts

type pdfFont struct {
	cmap    map[string]string // code bytes → unicode text
	codeLen int               // bytes per code for CMap lookups (1 or 2); 0 = mixed
	lens    map[int]bool      // code lengths present in the CMap
	enc     *[256]rune        // simple encoding
	twoByte bool              // Type0 / Identity without a usable CMap
}

func (d *pdfDoc) buildFont(dict string) *pdfFont {
	f := &pdfFont{}
	if tu := dictValue(dict, "ToUnicode"); tu != "" {
		if _, o := d.resolve(tu); o != nil {
			if data := d.decodeStream(o); data != nil {
				f.cmap, f.lens = d.parseCMap(data)
			}
		}
	}
	sub := dictValue(dict, "Subtype")
	if sub == "/Type0" {
		f.twoByte = true
	}
	encv := dictValue(dict, "Encoding")
	base := &winAnsi
	if strings.HasPrefix(encv, "/") {
		switch encv {
		case "/MacRomanEncoding":
			base = &macRoman
		case "/Identity-H", "/Identity-V":
			f.twoByte = true
		}
	} else if encv != "" {
		ed, _ := d.resolve(encv)
		switch dictValue(ed, "BaseEncoding") {
		case "/MacRomanEncoding":
			base = &macRoman
		}
		if diff := dictValue(ed, "Differences"); diff != "" {
			enc := *base
			applyDifferences(&enc, diff)
			f.enc = &enc
		}
	}
	if f.enc == nil {
		f.enc = base
	}
	return f
}

var (
	cmapBfcharRe  = regexp.MustCompile(`(?s)beginbfchar(.*?)endbfchar`)
	cmapBfrangeRe = regexp.MustCompile(`(?s)beginbfrange(.*?)endbfrange`)
	cmapHexRe     = regexp.MustCompile(`<([0-9A-Fa-f\s]*)>`)
)

// parseCMap reads bfchar/bfrange mappings of a ToUnicode CMap. One
// bfrange line stands for up to 65 536 entries, so the maps of one document
// share d.cmapLeft (maxCMapBytes): a few KB of crafted ranges, or many
// fonts, cannot build millions of entries. Reading stops when it is spent
// or the extraction's time is up.
func (d *pdfDoc) parseCMap(b []byte) (map[string]string, map[int]bool) {
	s := string(b)
	m := map[string]string{}
	lens := map[int]bool{}
	hexb := func(h string) []byte {
		h = strings.Join(strings.Fields(h), "")
		if len(h)%2 == 1 {
			h += "0"
		}
		v, _ := hex.DecodeString(h)
		return v
	}
	n := 0
	add := func(code []byte, text string) bool {
		cost := len(code) + len(text) + cmapEntryCost
		if n++; d.cmapLeft < cost || n%4096 == 0 && d.ctx.Err() != nil {
			d.cmapLeft = 0
			return false
		}
		d.cmapLeft -= cost
		m[string(code)] = text
		return true
	}
	for _, blk := range cmapBfcharRe.FindAllStringSubmatch(s, -1) {
		hs := cmapHexRe.FindAllStringSubmatch(blk[1], -1)
		for i := 0; i+1 < len(hs); i += 2 {
			src := hexb(hs[i][1])
			if !add(src, utf16BE(hexb(hs[i+1][1]))) {
				return m, lens
			}
			lens[len(src)] = true
		}
	}
	for _, blk := range cmapBfrangeRe.FindAllStringSubmatch(s, -1) {
		body := blk[1]
		// lines: <lo> <hi> <dst>  or  <lo> <hi> [<d1> <d2> …]
		for _, x := range bfrangeLineRe.FindAllStringSubmatch(body, -1) {
			lo, hi := hexb(x[1]), hexb(x[2])
			if len(lo) == 0 || len(lo) != len(hi) || len(lo) > 4 {
				continue
			}
			lens[len(lo)] = true
			l, h := beInt(lo), beInt(hi)
			if h < l || h-l > 65535 {
				continue
			}
			if strings.HasPrefix(x[3], "[") {
				ds := cmapHexRe.FindAllStringSubmatch(x[3], -1)
				for i, dd := range ds {
					if l+i > h {
						break
					}
					if !add(intBE(l+i, len(lo)), utf16BE(hexb(dd[1]))) {
						return m, lens
					}
				}
				continue
			}
			dst := hexb(strings.Trim(x[3], "<>"))
			if len(dst) == 0 {
				continue
			}
			for c := l; c <= h; c++ {
				dd := append([]byte(nil), dst...)
				// increment the last byte(s) by the offset (some tools
				// write a one-byte destination)
				off := c - l
				if len(dd) >= 2 {
					copy(dd[len(dd)-2:], intBE(beInt(dd[len(dd)-2:])+off, 2))
				} else {
					dd[0] += byte(off)
				}
				if !add(intBE(c, len(lo)), utf16BE(dd)) {
					return m, lens
				}
			}
		}
	}
	return m, lens
}

func beInt(b []byte) int {
	v := 0
	for _, c := range b {
		v = v<<8 | int(c)
	}
	return v
}

func intBE(v, n int) []byte {
	out := make([]byte, n)
	for i := n - 1; i >= 0; i-- {
		out[i] = byte(v)
		v >>= 8
	}
	return out
}

func utf16BE(b []byte) string {
	if len(b) == 1 {
		return string(rune(b[0]))
	}
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
	}
	return string(utf16.Decode(u))
}

func applyDifferences(enc *[256]rune, diff string) {
	code := -1
	for _, tok := range diffTokRe.FindAllString(diff, -1) {
		if tok[0] == '/' {
			if code >= 0 && code < 256 {
				if r, ok := glyphRune(tok[1:]); ok {
					enc[code] = r
				}
				code++
			}
			continue
		}
		code, _ = strconv.Atoi(tok)
	}
}

var glyphNames = map[string]rune{
	"space": ' ', "exclam": '!', "quotedbl": '"', "numbersign": '#', "dollar": '$', "percent": '%', "ampersand": '&',
	"quotesingle": '\'', "parenleft": '(', "parenright": ')', "asterisk": '*', "plus": '+', "comma": ',', "hyphen": '-',
	"period": '.', "slash": '/', "colon": ':', "semicolon": ';', "less": '<', "equal": '=', "greater": '>', "question": '?',
	"at": '@', "bracketleft": '[', "backslash": '\\', "bracketright": ']', "asciicircum": '^', "underscore": '_',
	"grave": '`', "braceleft": '{', "bar": '|', "braceright": '}', "asciitilde": '~', "quoteleft": '‘', "quoteright": '’',
	"quotedblleft": '“', "quotedblright": '”', "endash": '–', "emdash": '—', "bullet": '•', "ellipsis": '…', "Euro": '€',
	"zero": '0', "one": '1', "two": '2', "three": '3', "four": '4', "five": '5', "six": '6', "seven": '7', "eight": '8', "nine": '9',
	"fi": 'ﬁ', "fl": 'ﬂ', "germandbls": 'ß', "section": '§', "degree": '°', "copyright": '©', "registered": '®',
	"adieresis": 'ä', "odieresis": 'ö', "udieresis": 'ü', "Adieresis": 'Ä', "Odieresis": 'Ö', "Udieresis": 'Ü',
	"eacute": 'é', "egrave": 'è', "aacute": 'á', "iacute": 'í', "oacute": 'ó', "uacute": 'ú', "yacute": 'ý',
	"ccaron": 'č', "Ccaron": 'Č', "scaron": 'š', "Scaron": 'Š', "zcaron": 'ž', "Zcaron": 'Ž', "rcaron": 'ř', "Rcaron": 'Ř',
	"ecaron": 'ě', "Ecaron": 'Ě', "ncaron": 'ň', "dcaron": 'ď', "tcaron": 'ť', "uring": 'ů', "Uring": 'Ů', "nbspace": ' ',
}

func glyphRune(name string) (rune, bool) {
	if r, ok := glyphNames[name]; ok {
		return r, true
	}
	if len(name) == 1 {
		return rune(name[0]), true
	}
	if strings.HasPrefix(name, "uni") && len(name) >= 7 {
		if v, err := strconv.ParseUint(name[3:7], 16, 32); err == nil {
			return rune(v), true
		}
	}
	if strings.HasPrefix(name, "u") && len(name) >= 5 && len(name) <= 7 {
		if v, err := strconv.ParseUint(name[1:], 16, 32); err == nil {
			return rune(v), true
		}
	}
	return 0, false
}

var winAnsi, macRoman [256]rune

func init() {
	for i := 0; i < 256; i++ {
		winAnsi[i] = cp1252Rune(byte(i))
		macRoman[i] = rune(i)
	}
	mr := []rune("ÄÅÇÉÑÖÜáàâäãåçéèêëíìîïñóòôöõúùûü†°¢£§•¶ß®©™´¨≠ÆØ∞±≤≥¥µ∂∑∏π∫ªºΩæø¿¡¬√ƒ≈∆«»… ÀÃÕŒœ–—“”‘’÷◊ÿŸ⁄€‹›ﬁﬂ‡·‚„‰ÂÊÁËÈÍÎÏÌÓÔÒÚÛÙıˆ˜¯˘˙˚¸˝˛ˇ")
	for i, r := range mr {
		if 128+i < 256 {
			macRoman[128+i] = r
		}
	}
}

// decode converts a shown string's bytes to at most about limit bytes of
// text (a CMap can map each code to a long text, so one string could
// otherwise stand for gigabytes).
func (f *pdfFont) decode(b []byte, limit int) string {
	if f == nil {
		if len(b) >= 2 && b[0] == 0xFE && b[1] == 0xFF {
			return utf16BE(b[2:])
		}
		var sb strings.Builder
		for _, c := range b {
			sb.WriteRune(winAnsi[c])
		}
		return sb.String()
	}
	var sb strings.Builder
	if len(f.cmap) > 0 {
		for i := 0; i < len(b) && sb.Len() < limit; {
			matched := false
			for _, n := range []int{1, 2, 3, 4} {
				if !f.lens[n] || i+n > len(b) {
					continue
				}
				if f.twoByte && n == 1 && f.lens[2] {
					continue
				}
				if u, ok := f.cmap[string(b[i:i+n])]; ok {
					sb.WriteString(u)
					i += n
					matched = true
					break
				}
			}
			if !matched {
				if f.twoByte {
					i += 2
				} else {
					sb.WriteRune(f.enc[b[i]])
					i++
				}
			}
		}
		return sb.String()
	}
	if f.twoByte { // Identity without ToUnicode: glyph ids, unreadable
		return ""
	}
	for _, c := range b {
		sb.WriteRune(f.enc[c])
	}
	return sb.String()
}

// ------------------------------------------------------------- content streams

type pdfTok struct {
	kind byte // 'n' number, 's' string, 'a' array, '/' name, 'o' operator
	num  float64
	str  []byte
	arr  []pdfTok
	op   string
}

// contentText interprets text operators of a content stream.
func (d *pdfDoc) contentText(data []byte, fonts map[string]*pdfFont) string {
	var out strings.Builder
	var stack []pdfTok
	var font *pdfFont
	lastY, haveY := 0.0, false
	lineStart := true
	lastSpace := false
	write := func(s string) {
		s = s[:d.text.fit(len(s))] // a cut rune is dropped by normalizeText
		if s == "" {
			return
		}
		out.WriteString(s)
		lineStart = false
		lastSpace = strings.HasSuffix(s, " ")
	}
	space := func() {
		if !lineStart && !lastSpace {
			out.WriteByte(' ')
			lastSpace = true
		}
	}
	newline := func() {
		if !lineStart {
			out.WriteByte('\n')
			lineStart = true
		}
	}
	lx := pdfLexer{b: data, ctx: d.ctx}
	count := 0
	for !d.text.full() { // the document's text budget
		if count++; count%8192 == 0 && d.ctx.Err() != nil {
			break
		}
		t, ok := lx.next()
		if !ok {
			break
		}
		if t.kind != 'o' {
			stack = append(stack, t)
			if len(stack) > 64 {
				stack = stack[len(stack)-64:]
			}
			continue
		}
		switch t.op {
		case "BI": // inline image: skip to EI
			lx.skipInlineImage()
		case "Tf":
			if len(stack) >= 2 && stack[len(stack)-2].kind == '/' {
				font = fonts[string(stack[len(stack)-2].str)]
			}
		case "Tj":
			if len(stack) >= 1 && stack[len(stack)-1].kind == 's' {
				write(font.decode(stack[len(stack)-1].str, d.text.room()))
			}
		case "'", "\"":
			newline()
			if len(stack) >= 1 && stack[len(stack)-1].kind == 's' {
				write(font.decode(stack[len(stack)-1].str, d.text.room()))
			}
		case "TJ":
			if len(stack) >= 1 && stack[len(stack)-1].kind == 'a' {
				for _, e := range stack[len(stack)-1].arr {
					if e.kind == 's' {
						write(font.decode(e.str, d.text.room()))
					} else if e.kind == 'n' && e.num < -180 {
						space()
					}
				}
			}
		case "Td", "TD":
			if len(stack) >= 2 {
				if ty := stack[len(stack)-1].num; ty != 0 {
					newline()
				} else if tx := stack[len(stack)-2].num; tx > 0 {
					space()
				}
			}
		case "T*":
			newline()
		case "Tm":
			if len(stack) >= 6 {
				y := stack[len(stack)-1].num
				if haveY && abs(int(y-lastY)) >= 1 {
					newline()
				} else if haveY {
					space()
				}
				lastY, haveY = y, true
			}
		case "ET":
			space()
		}
		stack = stack[:0]
	}
	return out.String()
}

type pdfLexer struct {
	b   []byte
	i   int
	ctx context.Context // nil: no deadline
	n   int             // array elements read (the deadline is checked every 8192)
}

// maxPDFArrayDepth bounds arrays inside arrays in a content stream. The
// array operands of content operators (TJ, d) are flat, so an array inside
// an array is skipped without being read: a stream of millions of "[" cannot
// recurse until the stack overflows, which is fatal for the whole engine
// (recover cannot catch it), and nested arrays cannot multiply the elements
// kept (4096 per array) into millions of tokens.
const maxPDFArrayDepth = 1

func (l *pdfLexer) skipWS() {
	for l.i < len(l.b) {
		c := l.b[l.i]
		if c == '%' {
			for l.i < len(l.b) && l.b[l.i] != '\n' && l.b[l.i] != '\r' {
				l.i++
			}
			continue
		}
		if c == ' ' || c == '\n' || c == '\r' || c == '\t' || c == '\f' || c == 0 {
			l.i++
			continue
		}
		return
	}
}

func (l *pdfLexer) skipInlineImage() {
	for l.i+2 < len(l.b) {
		if l.b[l.i] == 'E' && l.b[l.i+1] == 'I' && isDelim(l.b[l.i+2]) && l.i > 0 && isDelim(l.b[l.i-1]) {
			l.i += 2
			return
		}
		l.i++
	}
	l.i = len(l.b)
}

func (l *pdfLexer) next() (pdfTok, bool) { return l.nextIn(0) }

// nextIn reads one token inside depth enclosing arrays.
func (l *pdfLexer) nextIn(depth int) (pdfTok, bool) {
	l.skipWS()
	if l.i >= len(l.b) {
		return pdfTok{}, false
	}
	c := l.b[l.i]
	switch {
	case c == '(':
		return pdfTok{kind: 's', str: l.literal()}, true
	case c == '<' && l.i+1 < len(l.b) && l.b[l.i+1] == '<':
		// inline dict (e.g. BDC properties): skip
		depth := 0
		for l.i+1 < len(l.b) {
			if l.b[l.i] == '<' && l.b[l.i+1] == '<' {
				depth++
				l.i += 2
				continue
			}
			if l.b[l.i] == '>' && l.b[l.i+1] == '>' {
				depth--
				l.i += 2
				if depth == 0 {
					break
				}
				continue
			}
			l.i++
		}
		return pdfTok{kind: 'd'}, true
	case c == '<':
		l.i++
		start := l.i
		for l.i < len(l.b) && l.b[l.i] != '>' {
			l.i++
		}
		b, _ := asciiHex(l.b[start:l.i])
		l.i++
		return pdfTok{kind: 's', str: b}, true
	case c == '[':
		l.i++
		if depth >= maxPDFArrayDepth {
			l.skipArray()
			return pdfTok{kind: 'a'}, true
		}
		var arr []pdfTok
		for {
			l.skipWS()
			if l.i >= len(l.b) {
				break
			}
			if l.b[l.i] == ']' {
				l.i++
				break
			}
			if l.n++; l.n%8192 == 0 && l.ctx != nil && l.ctx.Err() != nil {
				l.i = len(l.b) // time is up: end the stream
				break
			}
			t, ok := l.nextIn(depth + 1)
			if !ok {
				break
			}
			if t.kind == 'o' && t.op == "" {
				continue
			}
			if len(arr) < 4096 {
				arr = append(arr, t)
			}
		}
		return pdfTok{kind: 'a', arr: arr}, true
	case c == '/':
		l.i++
		start := l.i
		for l.i < len(l.b) && !isDelim(l.b[l.i]) {
			l.i++
		}
		return pdfTok{kind: '/', str: l.b[start:l.i]}, true
	case c == '+' || c == '-' || c == '.' || (c >= '0' && c <= '9'):
		start := l.i
		l.i++
		for l.i < len(l.b) && (l.b[l.i] >= '0' && l.b[l.i] <= '9' || l.b[l.i] == '.') {
			l.i++
		}
		v, _ := strconv.ParseFloat(string(l.b[start:l.i]), 64)
		return pdfTok{kind: 'n', num: v}, true
	case c == ')' || c == '>' || c == ']' || c == '{' || c == '}':
		l.i++
		return pdfTok{kind: 'o', op: ""}, true
	}
	start := l.i
	for l.i < len(l.b) && !isDelim(l.b[l.i]) {
		l.i++
	}
	if l.i == start {
		l.i++
	}
	return pdfTok{kind: 'o', op: string(l.b[start:l.i])}, true
}

// skipArray moves past the "]" that closes an array whose "[" was just
// read, without recursion.
func (l *pdfLexer) skipArray() {
	depth := 1
	for l.i < len(l.b) {
		switch l.b[l.i] {
		case '(': // a string may hold brackets
			l.literal()
			continue
		case '%': // so may a comment
			l.skipWS()
			continue
		case '[':
			depth++
		case ']':
			if depth--; depth == 0 {
				l.i++
				return
			}
		}
		l.i++
	}
}

// literal reads a (string) with escapes and balanced parentheses.
func (l *pdfLexer) literal() []byte {
	l.i++ // (
	var out []byte
	depth := 1
	for l.i < len(l.b) {
		c := l.b[l.i]
		l.i++
		switch c {
		case '\\':
			if l.i >= len(l.b) {
				return out
			}
			e := l.b[l.i]
			l.i++
			switch e {
			case 'n':
				out = append(out, '\n')
			case 'r':
				out = append(out, '\r')
			case 't':
				out = append(out, '\t')
			case 'b':
				out = append(out, '\b')
			case 'f':
				out = append(out, '\f')
			case '\r':
				if l.i < len(l.b) && l.b[l.i] == '\n' {
					l.i++
				}
			case '\n':
			default:
				if e >= '0' && e <= '7' {
					v := int(e - '0')
					for k := 0; k < 2 && l.i < len(l.b) && l.b[l.i] >= '0' && l.b[l.i] <= '7'; k++ {
						v = v*8 + int(l.b[l.i]-'0')
						l.i++
					}
					out = append(out, byte(v))
				} else {
					out = append(out, e)
				}
			}
		case '(':
			depth++
			out = append(out, c)
		case ')':
			depth--
			if depth == 0 {
				return out
			}
			out = append(out, c)
		default:
			out = append(out, c)
		}
	}
	return out
}
