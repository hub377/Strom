package fsapi

// Server-side multi-rename mask engine (DESIGN §16.6).
//
//   POST /api/rename/mask {"paths":[...],"mask":"[N]","ext":"[E]","find":"","replace":"",
//                          "regex":false,"matchCase":false,"case":"keep",
//                          "start":1,"step":1,"digits":1,"apply":false}
//   → {"items":[{"path","name","newName","changed",bool,"conflict"?}],
//      "changed":n,"conflicts":n,"reError"?:"..."}
//   with "apply":true → batch rename (atomic, one undo entry); the response
//   adds "results" (as /api/batchrename) and "paths" (the final path of
//   every requested item, in request order).
//
// The semantics are a port of computeRename/applyMask/substrSpec in
// web/static/tools.js (the UI, folder rules and Shortcuts share it):
//
//   [N] name without extension, [E] extension, [P] enclosing folder name;
//   all three accept TC-style substring specs: [N2], [N1-3], [N2-], [N-3],
//   [N-3-], [N-8--5], [N2,4] (1-based, negative = from the end, in code
//   points); an invalid spec leaves the token unchanged.
//   [C] counter: start + index*step, zero-padded to digits (1–10). Empty or
//   invalid start/step fall back to 1; digits that don't parse fall back to 1.
//   [YMD] [Y] [M] [D] [hms] [h] [m] [s] from the modification time (local
//   time zone); without a modification time they expand to "".
//   Metadata (§17.8, looked up server-side via /api/meta's sources when the
//   mask uses one): [T] date taken YYYY-MM-DD and its parts [TY] [TM] [TD]
//   [Th] [Tm] [Ts] (all fall back to the modification time), [W] [H] pixel
//   size, [Dur] duration mm-ss (h-mm-ss from 1 h), [Cam] camera model,
//   [Artist] [Title] [Album] ("/" becomes "-"). Missing values → "".
//   [[] → "[" . "[]]" behaves exactly as in tools.js: "[]" is matched first
//   as an (unknown, empty) token and stays "[]", so "[]]" yields "[]]".
//   Unknown tokens stay as written.
//   The extension mask is joined with "." when it isn't empty.
//   Find/replace runs on the whole new name: plain text (all occurrences,
//   replacement taken literally) or a regular expression with JS-style
//   replacement patterns ($1…$99, $&, $`, $', $<name>, $$); "matchCase"
//   false = case-insensitive. Case conversion (keep|upper|lower|title) runs
//   last.
//
// Differences from the JS implementation (documented, intentional):
//   * Regular expressions use Go's RE2 syntax: no lookaround and no
//     backreferences inside the pattern (those report reError). After a
//     non-empty match, an empty match at the same position is skipped (JS
//     would replace it too) — only matters for patterns like "b*".
//   * No Unicode normalisation (Go's stdlib has no NFC): names are kept as
//     given. The JS version rewrites NFD names to NFC, so an NFD name the
//     mask leaves untouched counts as "changed" there but not here.
//   * Case mapping is locale-independent: JS toUpperCase/toLowerCase
//     without a locale (one-to-many mappings such as ß → SS, ﬁ → FI,
//     İ → i̇ and the final sigma are mirrored). The UI uses the browser
//     locale, which only differs for Turkish, Azeri and Lithuanian.
//
// web/jstest/mask-vectors.json holds the parity vectors both engines are
// tested against (rename_mask_vectors_test.go, web/jstest/mask.test.js).
//   * Conflicts compare names case-insensitively on macOS (like
//     /api/batchrename); on other systems exactly. tools.js always folds.
//   * A name is never built beyond maskNameMax bytes (file names have at
//     most 255): the mask, find/replace and the stored name stop there, and
//     the row reports "Name is too long". /api/rename/mask refuses a mask,
//     extension, find or replace text longer than maskFieldMax bytes.

import (
	"encoding/json"
	"math"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		post("/api/rename/mask", a.renameMaskHandler)
	})
}

// maskFoldCase: conflict detection folds case (tests may toggle it).
var maskFoldCase = brFoldCase

// maskNameMax bounds every name the engine builds. Without it a short
// request could make it build names of hundreds of megabytes (each "[N]"
// repeats the whole name; a regex that matches the empty string inserts the
// replacement between every two characters) and run Strom out of memory.
// Any name this long is "Name is too long" anyway.
const maskNameMax = 1024

// maskFieldMax is the longest mask, extension mask, find or replace text
// /api/rename/mask accepts.
const maskFieldMax = 4096

// maskClip cuts s to at most maskNameMax bytes, at a character boundary.
func maskClip(s string) string {
	if len(s) <= maskNameMax {
		return s
	}
	i := maskNameMax
	for i > 0 && !utf8.RuneStart(s[i]) {
		i--
	}
	return s[:i]
}

// jsNum carries a JSON number or string the way the JS form fields do
// (their raw text); null/absent = "".
type jsNum struct {
	text  string
	isNum bool
	num   float64
}

func (n *jsNum) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "null" {
		*n = jsNum{}
		return nil
	}
	if strings.HasPrefix(s, `"`) {
		var str string
		if err := json.Unmarshal(b, &str); err != nil {
			return err
		}
		*n = jsNum{text: str}
		return nil
	}
	var f float64
	if err := json.Unmarshal(b, &f); err != nil {
		return err
	}
	*n = jsNum{text: s, isNum: true, num: f}
	return nil
}

// numOr mirrors tools.js numOr: empty → d; Number(t) if finite, else d.
// Number accepts the integer prefixes 0x, 0o and 0b (no sign) besides
// decimal literals.
func (n jsNum) numOr(d float64) float64 {
	if n.isNum {
		if math.IsInf(n.num, 0) || math.IsNaN(n.num) {
			return d
		}
		return n.num
	}
	t := strings.TrimFunc(n.text, jsIsSpace)
	if t == "" {
		return d
	}
	if len(t) > 2 && t[0] == '0' {
		base := 0
		switch t[1] {
		case 'x', 'X':
			base = 16
		case 'o', 'O':
			base = 8
		case 'b', 'B':
			base = 2
		}
		if base != 0 {
			i, ok := new(big.Int).SetString(t[2:], base)
			if !ok {
				return d
			}
			f, _ := new(big.Float).SetInt(i).Float64()
			if math.IsInf(f, 0) {
				return d
			}
			return f
		}
	}
	f, err := strconv.ParseFloat(t, 64)
	if err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
		return d
	}
	return f
}

// parseIntJS mirrors parseInt(v, 10) (NaN → ok=false).
func (n jsNum) parseIntJS() (int, bool) {
	t := n.text
	if n.isNum {
		t = jsNumberString(n.num) // parseInt(1e21) reads "1e+21"
	}
	t = strings.TrimLeftFunc(t, jsIsSpace)
	neg := false
	if t != "" && (t[0] == '+' || t[0] == '-') {
		neg = t[0] == '-'
		t = t[1:]
	}
	i := 0
	for i < len(t) && t[i] >= '0' && t[i] <= '9' {
		i++
	}
	if i == 0 {
		return 0, false
	}
	v, err := strconv.Atoi(t[:i])
	if err != nil {
		v = math.MaxInt32
	}
	if neg {
		v = -v
	}
	return v, true
}

// MaskOptions are the multi-rename settings.
type MaskOptions struct {
	Mask      *string `json:"mask"`
	Ext       *string `json:"ext"`
	Find      string  `json:"find"`
	Search    string  `json:"search"` // tools.js name for Find
	Replace   string  `json:"replace"`
	Regex     bool    `json:"regex"`
	MatchCase bool    `json:"matchCase"`
	Case      string  `json:"case"`
	CaseMode  string  `json:"caseMode"` // tools.js name for Case
	Start     jsNum   `json:"start"`
	Step      jsNum   `json:"step"`
	Digits    jsNum   `json:"digits"`
}

// maskEntry is one item to rename.
type maskEntry struct {
	Path  string
	Name  string
	IsDir bool
	Mtime time.Time // zero = unknown
	Meta  *metaData // §17.8 metadata (nil = not looked up / none)
}

// MaskRow is one preview row.
type MaskRow struct {
	Path     string `json:"path"`
	Name     string `json:"name"`
	NewName  string `json:"newName"`
	Changed  bool   `json:"changed"`
	Conflict string `json:"conflict,omitempty"`
}

// maskResult is the computed preview.
type maskResult struct {
	Rows      []MaskRow
	Changed   int
	Conflicts int
	ReError   string
}

// maskSplitName mirrors splitName.
func maskSplitName(name string, isDir bool) (base, ext string) {
	if isDir {
		return name, ""
	}
	i := strings.LastIndex(name, ".")
	if i <= 0 || i == len(name)-1 {
		return name, ""
	}
	return name[:i], name[i+1:]
}

var substrRe = regexp.MustCompile(`^(-?\d+)(?:(-)(-?\d+)?|,(\d+))?$`)

// substrSpec mirrors the JS function; ok=false where JS returns null.
func substrSpec(str, spec string) (string, bool) {
	if spec == "" {
		return str, true
	}
	m := substrRe.FindStringSubmatchIndex(spec)
	if m == nil {
		return "", false
	}
	group := func(i int) (string, bool) {
		if m[2*i] < 0 {
			return "", false
		}
		return spec[m[2*i]:m[2*i+1]], true
	}
	chars := []rune(str)
	L := len(chars)
	atoi := func(s string) int {
		v, err := strconv.Atoi(s)
		if err != nil { // out of range: saturate like JS doubles do in effect
			if strings.HasPrefix(s, "-") {
				return -math.MaxInt32
			}
			return math.MaxInt32
		}
		return v
	}
	pos := func(v string) int {
		n := atoi(v)
		if n < 0 {
			return L + n + 1
		}
		return n
	}
	g1, _ := group(1)
	s := pos(g1)
	var e int
	if g4, ok := group(4); ok {
		e = s + atoi(g4) - 1
	} else if _, ok := group(2); ok {
		if g3, ok := group(3); ok {
			e = pos(g3)
		} else {
			e = L
		}
	} else {
		e = s
	}
	s = max(1, s)
	e = min(L, e)
	if e < s {
		return "", true
	}
	return string(chars[s-1 : e]), true
}

type maskCtx struct {
	base, ext, parent, counter string
	date                       time.Time // zero = none
	meta                       *metaData
}

// maskMetaRe finds the metadata tokens (§17.8).
var maskMetaRe = regexp.MustCompile(`\[(?:T|TY|TM|TD|Th|Tm|Ts|W|H|Dur|Cam|Artist|Title|Album)\]`)

// maskNeedsMeta reports whether a name or extension mask uses metadata.
func maskNeedsMeta(o *MaskOptions) bool {
	return (o.Mask != nil && maskMetaRe.MatchString(*o.Mask)) || (o.Ext != nil && maskMetaRe.MatchString(*o.Ext))
}

// maskMetaValue makes a metadata string usable in a file name.
func maskMetaValue(s string) string {
	return strings.TrimFunc(strings.NewReplacer("/", "-", "\x00", "").Replace(s), jsIsSpace) // String.prototype.trim
}

// maskMetaToken expands [T] [TY] [TM] [TD] [Th] [Tm] [Ts] (date taken,
// falling back to the modification time), [W] [H] [Dur] [Cam] [Artist]
// [Title] [Album]; missing values are "". ok=false: not a metadata token.
func maskMetaToken(t string, c *maskCtx) (string, bool) {
	m := c.meta
	if m == nil {
		m = &metaData{}
	}
	switch t {
	case "T", "TY", "TM", "TD", "Th", "Tm", "Ts":
		d := m.taken
		if d.IsZero() {
			d = c.date
		}
		if d.IsZero() {
			return "", true
		}
		d = d.Local()
		switch t {
		case "T":
			return strconv.Itoa(d.Year()) + "-" + pad2(int(d.Month())) + "-" + pad2(d.Day()), true
		case "TY":
			return strconv.Itoa(d.Year()), true
		case "TM":
			return pad2(int(d.Month())), true
		case "TD":
			return pad2(d.Day()), true
		case "Th":
			return pad2(d.Hour()), true
		case "Tm":
			return pad2(d.Minute()), true
		default:
			return pad2(d.Second()), true
		}
	case "W", "H":
		v := m.width
		if t == "H" {
			v = m.height
		}
		if v <= 0 {
			return "", true
		}
		return strconv.Itoa(v), true
	case "Dur":
		return formatDuration(m.duration), true
	case "Cam":
		return maskMetaValue(m.camera), true
	case "Artist":
		return maskMetaValue(m.artist), true
	case "Title":
		return maskMetaValue(m.title), true
	case "Album":
		return maskMetaValue(m.album), true
	}
	return "", false
}

func pad2(v int) string {
	if v < 10 {
		return "0" + strconv.Itoa(v)
	}
	return strconv.Itoa(v)
}

// maskToken expands the token text t (between the brackets); ok=false
// leaves the whole "[t]" in place.
func maskToken(t string, c *maskCtx) (string, bool) {
	if t != "" && (t[0] == 'N' || t[0] == 'E' || t[0] == 'P') {
		src := c.base
		switch t[0] {
		case 'E':
			src = c.ext
		case 'P':
			src = c.parent
		}
		return substrSpec(src, t[1:])
	}
	if t == "C" {
		return c.counter, true
	}
	if v, ok := maskMetaToken(t, c); ok {
		return v, true
	}
	d := c.date
	if d.IsZero() {
		switch t {
		case "YMD", "Y", "M", "D", "hms", "h", "m", "s":
			return "", true
		}
		return "", false
	}
	switch t {
	case "YMD":
		return strconv.Itoa(d.Year()) + "-" + pad2(int(d.Month())) + "-" + pad2(d.Day()), true
	case "Y":
		return strconv.Itoa(d.Year()), true
	case "M":
		return pad2(int(d.Month())), true
	case "D":
		return pad2(d.Day()), true
	case "hms":
		return pad2(d.Hour()) + "." + pad2(d.Minute()) + "." + pad2(d.Second()), true
	case "h":
		return pad2(d.Hour()), true
	case "m":
		return pad2(d.Minute()), true
	case "s":
		return pad2(d.Second()), true
	}
	return "", false
}

// applyMask mirrors mask.replace(/\[([^\[\]]*)\]|\[(\[)\]|\[(\])\]/g, …).
func applyMask(mask string, c *maskCtx) string {
	var b strings.Builder
	b.Grow(min(len(mask), maskNameMax))
	for i := 0; i < len(mask) && b.Len() <= maskNameMax; {
		if mask[i] != '[' {
			b.WriteByte(mask[i])
			i++
			continue
		}
		// alternative 1: [ token-without-brackets ]
		j := i + 1
		for j < len(mask) && mask[j] != '[' && mask[j] != ']' {
			j++
		}
		if j < len(mask) && mask[j] == ']' {
			all := mask[i : j+1]
			if v, ok := maskToken(mask[i+1:j], c); ok {
				b.WriteString(v)
			} else {
				b.WriteString(all)
			}
			i = j + 1
			continue
		}
		// alternative 2: [[]  (alternative 3, []], is unreachable: alternative 1 matches "[]" first)
		if i+2 < len(mask) && mask[i+1] == '[' && mask[i+2] == ']' {
			b.WriteByte('[')
			i += 3
			continue
		}
		b.WriteByte('[')
		i++
	}
	return b.String()
}

// jsIsSpace is JavaScript's \s.
func jsIsSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xA0, 0x1680, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000, 0xFEFF:
		return true
	}
	return r >= 0x2000 && r <= 0x200A
}

// jsUpperSpecial are the unconditional one-to-many upper-case mappings of
// Unicode's SpecialCasing.txt that JS toUpperCase applies and Go's
// one-rune tables cannot (the Latin, Armenian and basic Greek ones; the
// Greek Extended iota forms are left out).
var jsUpperSpecial = map[rune]string{
	0x00DF: "SS", 0x0149: "\u02BCN", 0x01F0: "J\u030C", 0x0390: "\u0399\u0308\u0301", 0x03B0: "\u03A5\u0308\u0301",
	0x0587: "\u0535\u0552", 0x1E96: "H\u0331", 0x1E97: "T\u0308", 0x1E98: "W\u030A", 0x1E99: "Y\u030A", 0x1E9A: "A\u02BE",
	0xFB00: "FF", 0xFB01: "FI", 0xFB02: "FL", 0xFB03: "FFI", 0xFB04: "FFL", 0xFB05: "ST", 0xFB06: "ST",
	0xFB13: "\u0544\u0546", 0xFB14: "\u0544\u0535", 0xFB15: "\u0544\u053B", 0xFB16: "\u054E\u0546", 0xFB17: "\u0544\u053D",
}

// jsUpper mirrors String.prototype.toUpperCase (no locale).
func jsUpper(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if m, ok := jsUpperSpecial[r]; ok {
			b.WriteString(m)
		} else {
			b.WriteRune(unicode.ToUpper(r))
		}
	}
	return b.String()
}

// jsLower mirrors String.prototype.toLowerCase (no locale): "İ" becomes
// "i̇" (i + U+0307) and a capital sigma at the end of a word becomes "ς"
// (SpecialCasing's Final_Sigma: after a cased letter, not before one,
// case-ignorable characters such as "’" or "." skipped).
func jsLower(s string) string {
	if !strings.ContainsAny(s, "\u0130\u03A3") {
		return strings.ToLower(s)
	}
	rs := []rune(s)
	var b strings.Builder
	b.Grow(len(s) + 2)
	for i, r := range rs {
		switch r {
		case 0x0130:
			b.WriteString("i\u0307")
		case 0x03A3:
			if jsFinalSigma(rs, i) {
				b.WriteRune(0x03C2)
			} else {
				b.WriteRune(0x03C3)
			}
		default:
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

func jsFinalSigma(rs []rune, i int) bool {
	j := i - 1
	for j >= 0 && jsCaseIgnorable(rs[j]) {
		j--
	}
	if j < 0 || !jsCased(rs[j]) {
		return false
	}
	j = i + 1
	for j < len(rs) && jsCaseIgnorable(rs[j]) {
		j++
	}
	return j == len(rs) || !jsCased(rs[j])
}

func jsCased(r rune) bool {
	return unicode.IsUpper(r) || unicode.IsLower(r) || unicode.IsTitle(r) ||
		unicode.Is(unicode.Other_Lowercase, r) || unicode.Is(unicode.Other_Uppercase, r)
}

func jsCaseIgnorable(r rune) bool {
	switch r {
	case '\'', '.', ':', 0x00B7, 0x0387, 0x05F4, 0x2018, 0x2019, 0x2024, 0x2027, 0xFE13, 0xFE52, 0xFE55, 0xFF07, 0xFF0E, 0xFF1A:
		return true
	}
	return unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf, unicode.Lm, unicode.Sk)
}

// titleCase mirrors s.toLocaleLowerCase().replace(/(^|[\s_\-.(\[{])(\p{L})/gu, upper).
func titleCase(s string) string {
	s = jsLower(s)
	var b strings.Builder
	b.Grow(len(s))
	prevSep := true // ^
	for _, r := range s {
		if prevSep && unicode.IsLetter(r) {
			b.WriteString(jsUpper(string(r)))
			prevSep = false
			continue
		}
		b.WriteRune(r)
		prevSep = jsIsSpace(r) || strings.ContainsRune("_-.([{", r)
	}
	return b.String()
}

// jsExpand appends repl with JS String.prototype.replace patterns expanded.
func jsExpand(b *strings.Builder, repl, s string, m []int, re *regexp.Regexp) {
	ng := len(m)/2 - 1
	group := func(k int) string {
		if m[2*k] < 0 {
			return ""
		}
		return s[m[2*k]:m[2*k+1]]
	}
	hasNames := false
	for _, n := range re.SubexpNames() {
		if n != "" {
			hasNames = true
			break
		}
	}
	for i := 0; i < len(repl) && b.Len() <= maskNameMax; i++ {
		c := repl[i]
		if c != '$' || i+1 >= len(repl) {
			b.WriteByte(c)
			continue
		}
		n := repl[i+1]
		switch {
		case n == '$':
			b.WriteByte('$')
			i++
		case n == '&':
			b.WriteString(group(0))
			i++
		case n == '`':
			b.WriteString(s[:m[0]])
			i++
		case n == '\'':
			b.WriteString(s[m[1]:])
			i++
		case n >= '0' && n <= '9':
			if i+2 < len(repl) && repl[i+2] >= '0' && repl[i+2] <= '9' {
				if k := int(n-'0')*10 + int(repl[i+2]-'0'); k >= 1 && k <= ng {
					b.WriteString(group(k))
					i += 2
					continue
				}
			}
			if k := int(n - '0'); k >= 1 && k <= ng {
				b.WriteString(group(k))
				i++
				continue
			}
			b.WriteByte('$')
		case n == '<' && hasNames:
			end := strings.IndexByte(repl[i+2:], '>')
			if end < 0 {
				b.WriteByte('$')
				continue
			}
			name := repl[i+2 : i+2+end]
			if k := re.SubexpIndex(name); k > 0 {
				b.WriteString(group(k))
			}
			i += 2 + end
		default:
			b.WriteByte('$')
		}
	}
}

// replaceAll replaces every match of re in s: JS-style patterns when
// patterns is true, else repl literally.
func replaceAll(re *regexp.Regexp, s, repl string, patterns bool) string {
	ms := re.FindAllStringSubmatchIndex(s, -1)
	if ms == nil {
		return s
	}
	var b strings.Builder
	last := 0
	for _, m := range ms {
		if b.Len() > maskNameMax {
			return b.String() // too long already: the rest can't make it a valid name
		}
		b.WriteString(s[last:m[0]])
		if patterns {
			jsExpand(&b, repl, s, m, re)
		} else {
			b.WriteString(repl)
		}
		last = m[1]
	}
	b.WriteString(s[last:])
	return b.String()
}

// compileFind builds the find regexp; reError is set for invalid patterns.
func compileFind(o *MaskOptions) (re *regexp.Regexp, reError string) {
	search := o.Find
	if search == "" {
		search = o.Search
	}
	if search == "" {
		return nil, ""
	}
	src := search
	if !o.Regex {
		src = regexp.QuoteMeta(search)
	}
	if !o.MatchCase {
		src = "(?i)" + src
	}
	re, err := regexp.Compile(src)
	if err != nil {
		msg := err.Error()
		msg = strings.TrimPrefix(msg, "error parsing regexp: ")
		return nil, msg
	}
	return re, ""
}

// jsNumberString mirrors String(n) for a finite number (Number::toString:
// plain digits from 1e-6 up to 1e21, exponent form outside, e.g. "1e+21",
// "1e-7").
func jsNumberString(v float64) string {
	if v == 0 {
		return "0"
	}
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	e := strconv.FormatFloat(v, 'e', -1, 64) // shortest digits: "d.ddde±XX"
	mant, exp, _ := strings.Cut(e, "e")
	digits := strings.Replace(mant, ".", "", 1)
	x, _ := strconv.Atoi(exp)
	k, n := len(digits), x+1
	switch {
	case k <= n && n <= 21:
		return sign + digits + strings.Repeat("0", n-k)
	case 0 < n && n <= 21:
		return sign + digits[:n] + "." + digits[n:]
	case -6 < n && n <= 0:
		return sign + "0." + strings.Repeat("0", -n) + digits
	}
	es, x := "+", n-1 // the exponent
	if x < 0 {
		es, x = "-", -x
	}
	m := digits[:1]
	if k > 1 {
		m += "." + digits[1:]
	}
	return sign + m + "e" + es + strconv.Itoa(x)
}

func maskKey(dir, name string) string {
	if maskFoldCase {
		return dir + "\x00" + jsLower(name)
	}
	return dir + "\x00" + name
}

// computeMask mirrors computeRename. others are the other items of the
// involved folders (path → name) used for "already exists" conflicts.
func computeMask(list []maskEntry, o *MaskOptions, others []maskEntry) maskResult {
	re, reError := compileFind(o)
	start := o.Start.numOr(1)
	step := o.Step.numOr(1)
	digits := 1
	if d, ok := o.Digits.parseIntJS(); ok && d != 0 {
		digits = d
	}
	digits = max(1, min(10, digits))
	mask := "[N]"
	if o.Mask != nil {
		mask = *o.Mask
	}
	extMask := "[E]"
	if o.Ext != nil {
		extMask = *o.Ext
	}
	caseMode := o.Case
	if caseMode == "" {
		caseMode = o.CaseMode
	}
	res := maskResult{Rows: make([]MaskRow, len(list)), ReError: reError}
	for i, e := range list {
		base, ext := maskSplitName(e.Name, e.IsDir)
		n := start + float64(i)*step
		counter := jsNumberString(math.Abs(n))
		if len(counter) < digits {
			counter = strings.Repeat("0", digits-len(counter)) + counter
		}
		if n < 0 {
			counter = "-" + counter
		}
		parent := filepath.Base(filepath.Dir(e.Path))
		if filepath.Dir(e.Path) == "/" {
			parent = ""
		}
		c := &maskCtx{base: base, ext: ext, parent: parent, counter: counter, date: e.Mtime, meta: e.Meta}
		nb := applyMask(mask, c)
		ne := applyMask(extMask, c)
		name := nb
		if ne != "" {
			name = nb + "." + ne
		}
		if re != nil {
			name = replaceAll(re, name, o.Replace, o.Regex)
		}
		switch caseMode {
		case "upper":
			name = jsUpper(name)
		case "lower":
			name = jsLower(name)
		case "title":
			name = titleCase(name)
		}
		name = maskClip(name)
		res.Rows[i] = MaskRow{Path: e.Path, Name: e.Name, NewName: name, Changed: name != e.Name}
	}
	counts := map[string]int{}
	for _, r := range res.Rows {
		counts[maskKey(filepath.Dir(r.Path), r.NewName)]++
	}
	participants := map[string]bool{}
	for _, r := range res.Rows {
		participants[r.Path] = true
	}
	occupied := map[string]bool{}
	for _, e := range others {
		if !participants[e.Path] {
			occupied[maskKey(filepath.Dir(e.Path), e.Name)] = true
		}
	}
	for i := range res.Rows {
		r := &res.Rows[i]
		n := r.NewName
		dir := filepath.Dir(r.Path)
		problem := ""
		sameAsOld := n == r.Name
		if maskFoldCase {
			sameAsOld = jsLower(n) == jsLower(r.Name)
		}
		switch {
		case strings.TrimFunc(n, jsIsSpace) == "":
			problem = "Name is empty"
		case strings.Contains(n, "/"):
			problem = `Name can't contain "/"`
		case strings.ContainsRune(n, 0):
			problem = "Invalid character"
		case n == "." || n == "..":
			problem = "Invalid name"
		case len(n) > 255:
			problem = "Name is too long"
		case r.Changed && counts[maskKey(dir, n)] > 1:
			problem = "Two items would get the same name"
		case r.Changed && !sameAsOld && occupied[maskKey(dir, n)]:
			problem = "An item with this name already exists"
		}
		if problem != "" && r.Changed {
			r.Conflict = problem
			res.Conflicts++
		}
		if r.Changed {
			res.Changed++
		}
	}
	return res
}

// maskEntryFor stats p for the engine (directories don't split off an
// extension; packages do, like the UI's entries).
func maskEntryFor(p string) (maskEntry, error) {
	if _, err := os.Lstat(p); err != nil {
		return maskEntry{}, err
	}
	e := makeEntry(filepath.Dir(p), filepath.Base(p))
	me := maskEntry{Path: p, Name: e.Name, IsDir: e.IsDir}
	if e.Mtime != 0 {
		me.Mtime = time.UnixMilli(e.Mtime)
	}
	return me, nil
}

// maskOthers lists the items of the given folders (unreadable folders are
// skipped).
func maskOthers(dirs []string) []maskEntry {
	var out []maskEntry
	seen := map[string]bool{}
	for _, d := range dirs {
		if seen[d] {
			continue
		}
		seen[d] = true
		des, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, de := range des {
			out = append(out, maskEntry{Path: filepath.Join(d, de.Name()), Name: de.Name()})
		}
	}
	return out
}

// MaskRename is the name the mask produces for a single path (used by
// folder rules). It doesn't check conflicts.
func MaskRename(p string, o *MaskOptions) (string, error) {
	e, err := maskEntryFor(p)
	if err != nil {
		return "", err
	}
	return maskRenameEntry(e, o)
}

// maskRenameEntry is MaskRename for an already stat'ed item.
func maskRenameEntry(e maskEntry, o *MaskOptions) (string, error) {
	res := computeMask([]maskEntry{e}, o, nil)
	if res.ReError != "" {
		return "", badRequest("Invalid regular expression: %s", res.ReError)
	}
	n := res.Rows[0].NewName
	if err := validName(n); err != nil {
		return "", err
	}
	return n, nil
}

func (a *API) renameMaskHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MaskOptions
		Paths []string `json:"paths"`
		Apply bool     `json:"apply"`
	}
	if err := decodeBulk(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	for _, f := range []struct {
		label string
		text  *string
	}{{"mask", req.Mask}, {"extension mask", req.Ext}, {"find text", &req.Find}, {"find text", &req.Search}, {"replace text", &req.Replace}} {
		if f.text != nil && len(*f.text) > maskFieldMax {
			fail(w, badRequest("The %s is too long (at most %d bytes)", f.label, maskFieldMax))
			return
		}
	}
	if len(req.Paths) == 0 {
		fail(w, badRequest("No items to rename"))
		return
	}
	if len(req.Paths) > 100000 {
		fail(w, badRequest("Too many items"))
		return
	}
	list := make([]maskEntry, 0, len(req.Paths))
	var dirs []string
	for _, raw := range req.Paths {
		p, err := a.cleanPath(raw)
		if err != nil {
			fail(w, err)
			return
		}
		if toolsInArchive(p) {
			fail(w, errReadOnly())
			return
		}
		e, err := maskEntryFor(p)
		if err != nil {
			fail(w, err)
			return
		}
		list = append(list, e)
		dirs = append(dirs, filepath.Dir(p))
	}
	if maskNeedsMeta(&req.MaskOptions) {
		paths := make([]string, len(list))
		for i, e := range list {
			paths[i] = e.Path
		}
		metas := a.metaFor(r.Context(), paths)
		for i := range list {
			if m, ok := metas[list[i].Path]; ok {
				list[i].Meta = &m
			}
		}
	}
	res := computeMask(list, &req.MaskOptions, maskOthers(dirs))
	resp := map[string]any{"items": res.Rows, "changed": res.Changed, "conflicts": res.Conflicts}
	if res.ReError != "" {
		resp["reError"] = res.ReError
	}
	if !req.Apply {
		writeJSON(w, http.StatusOK, resp)
		return
	}
	if res.ReError != "" {
		resp["error"] = "Invalid regular expression: " + res.ReError
		writeJSON(w, http.StatusBadRequest, resp)
		return
	}
	if res.Conflicts > 0 {
		for _, row := range res.Rows {
			if row.Conflict != "" {
				resp["error"] = row.Name + ": " + row.Conflict
				if row.Conflict == "An item with this name already exists" {
					resp["code"] = CodeExists
				}
				break
			}
		}
		writeJSON(w, http.StatusConflict, resp)
		return
	}
	paths := make([]string, len(res.Rows))
	var items []brItem
	for i, row := range res.Rows {
		paths[i] = row.Path
		if row.Changed {
			items = append(items, brItem{Path: row.Path, NewName: row.NewName})
			paths[i] = filepath.Join(filepath.Dir(row.Path), row.NewName)
		}
	}
	if len(items) == 0 {
		resp["results"] = []brResult{}
		resp["paths"] = paths
		writeJSON(w, http.StatusOK, resp)
		return
	}
	results, err := a.runBatchRename(items, true)
	resp["results"] = results
	if err != nil {
		resp["error"], resp["code"] = errMessage(err), errCode(err)
		writeJSON(w, statusOf(err), resp)
		return
	}
	resp["paths"] = paths
	writeJSON(w, http.StatusOK, resp)
}
