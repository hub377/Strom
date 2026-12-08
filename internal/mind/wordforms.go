package mind

// Word forms (E4, B2-12): Czech, German and English inflections and German
// compounds in the model-free engine. Standard library only, no
// dictionaries: a light suffix stemmer per language works on folded tokens
// (lower case, diacritics stripped, see Fold), so "smlouvě", "smlouvy" and
// "smlouvami" share the key "smlouv", "Verträgen" and "Vertrag" the key
// "vertrag", "invoices" and "invoicing" the key "invoic". A key is only a
// lookup value: the original words are kept for display, highlighting and
// the "why".
//
// Language is guessed per text from function words and letters only one of
// the languages uses (ě ř ů → Czech, ä ö ü ß → German). A passage is
// indexed under its own language's key (the file's language when the
// passage alone does not tell); a question is looked up under the keys of
// every language, so a question without telling words still finds the
// forms in Czech, German and English documents. German compounds are split
// at question time against the index's own vocabulary (see bm25.go).

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Lang is a guessed text language.
type Lang uint8

// Languages with word-form rules.
const (
	LangUnknown Lang = iota
	LangEN
	LangDE
	LangCS
)

var stemLangs = [...]Lang{LangEN, LangDE, LangCS}

func (l Lang) String() string {
	switch l {
	case LangEN:
		return "en"
	case LangDE:
		return "de"
	case LangCS:
		return "cs"
	}
	return ""
}

// Function words that tell the languages apart (folded). Words two of the
// languages share ("die", "an", "was", "to", "on", "by", "so", "in") are
// left out.
var langWords = map[string]Lang{}

func init() {
	for l, ws := range map[Lang]string{
		LangEN: "the and of is that for with are this be from it as have not which you will has were been would their there what when can more about also into than its should could our such these",
		LangDE: "der das und ist nicht mit von zu den dem des ein eine einer eines auf fur sich auch wird werden wir sie bei nach oder aus dass wie sind ich nur noch uber unter wurde vom zum zur sowie bitte ihre ihr",
		LangCS: "je se na ze pro jsou jako ale tak ktery ktera ktere kteri nebo jsem byl bylo byla podle pri jeho jejich take uz jen mezi aby kdyz jsme bude budou tento tato toto tyto jak muze lze dle nebyl jiz",
	} {
		for _, w := range strings.Fields(ws) {
			langWords[w] = l
		}
	}
}

// detectLangSample bounds the bytes of a text that DetectLang looks at.
const detectLangSample = 16 << 10

// DetectLang guesses the language of text (LangUnknown when it does not tell).
func DetectLang(text string) Lang {
	if len(text) > detectLangSample {
		text = truncateUTF8(text, detectLangSample)
	}
	return detectLang(text, Tokens(text))
}

// detectLang is DetectLang for a text already split into folded tokens.
func detectLang(raw string, toks []string) Lang { return langScores(raw, toks).lang() }

// langScore weighs the evidence for each language in a text.
type langScore [4]float64

// langScores counts the telling words and letters of a text (the first
// detectLangSample bytes of raw; tokens as given).
func langScores(raw string, toks []string) langScore {
	var score langScore
	for _, t := range toks {
		if l, ok := langWords[t]; ok {
			score[l]++
		}
	}
	if len(raw) > detectLangSample {
		raw = raw[:detectLangSample]
	}
	for _, r := range raw {
		if r < 0xC0 {
			continue
		}
		switch unicode.ToLower(r) {
		case 'ě', 'ř', 'ů', 'ň', 'ť', 'ď':
			score[LangCS] += 1.5
		case 'č', 'š', 'ž', 'ý':
			score[LangCS] += 0.5
		case 'ä', 'ö', 'ü', 'ß':
			score[LangDE] += 1.5
		}
	}
	return score
}

func (s *langScore) add(o langScore) {
	for i := range s {
		s[i] += o[i]
	}
}

// lang is the language the evidence points to: at least two points and
// half as much again as any other language; else LangUnknown.
func (s langScore) lang() Lang {
	best, second := LangUnknown, 0.0
	for _, l := range stemLangs {
		if s[l] > s[best] || best == LangUnknown && s[l] > 0 {
			best = l
		}
	}
	for _, l := range stemLangs {
		if l != best && s[l] > second {
			second = s[l]
		}
	}
	if best == LangUnknown || s[best] < 2 || s[best] < 1.5*second {
		return LangUnknown
	}
	return best
}

// stemMin is the shortest key a stemmer may leave.
const stemMin = 3

// stemWord returns the key of a folded token in language l (the token
// itself when no rule applies). Tokens with digits, shorter than four
// letters or in another script are kept as they are.
func stemWord(t string, l Lang) string {
	if len(t) < 4 || len(t) > 64 {
		return t
	}
	for _, r := range t {
		if (r < 'a' || r > 'z') && r != 'ß' {
			return t // digits, another script: kept as they are
		}
	}
	var s string
	switch l {
	case LangEN:
		s = stemEN(t)
	case LangDE:
		s = stemDE(t)
	case LangCS:
		s = stemCS(t)
	default:
		return t
	}
	if len(s) < stemMin {
		return t
	}
	return s
}

// ------------------------------------------------------------- English

// keepEN are words an -s or -ing rule would turn into another word.
var keepEN = map[string]bool{"news": true, "always": true, "series": true, "species": true, "physics": true, "mathematics": true,
	"economics": true, "politics": true, "lens": true, "bias": true, "thing": true, "during": true, "nothing": true,
	"something": true, "anything": true, "everything": true, "morning": true, "evening": true, "spring": true, "string": true,
	"king": true, "ring": true, "bring": true, "sing": true, "wing": true, "ceiling": true, "sometimes": true}

func isVowelEN(c byte) bool { return c == 'a' || c == 'e' || c == 'i' || c == 'o' || c == 'u' }

func hasVowelEN(s string) bool {
	for i := 0; i < len(s); i++ {
		if isVowelEN(s[i]) || i > 0 && s[i] == 'y' {
			return true
		}
	}
	return false
}

// stemEN: plurals, -ing, -ed and a final -e (a light English suffix step).
func stemEN(t string) string {
	if keepEN[t] {
		return t
	}
	s := t
	switch {
	case strings.HasSuffix(s, "sses"):
		s = s[:len(s)-2]
	case strings.HasSuffix(s, "ies") && len(s) > 4:
		s = s[:len(s)-3] + "y"
	case strings.HasSuffix(s, "ss") || strings.HasSuffix(s, "us") || strings.HasSuffix(s, "is"):
	case strings.HasSuffix(s, "xes") || strings.HasSuffix(s, "ches") || strings.HasSuffix(s, "shes") || strings.HasSuffix(s, "zes"):
		s = s[:len(s)-2]
	case strings.HasSuffix(s, "s") && len(s) > 3:
		s = s[:len(s)-1]
	}
	if keepEN[s] {
		return s
	}
	switch {
	case strings.HasSuffix(s, "eed"):
		if len(s) > 4 {
			s = s[:len(s)-1]
		}
	case strings.HasSuffix(s, "ied") && len(s) > 4:
		s = s[:len(s)-3] + "y"
	case strings.HasSuffix(s, "ing") && len(s) >= 6 && hasVowelEN(s[:len(s)-3]):
		s = fixStemEN(s[:len(s)-3])
	case strings.HasSuffix(s, "ed") && len(s) >= 5 && hasVowelEN(s[:len(s)-2]):
		s = fixStemEN(s[:len(s)-2])
	}
	if strings.HasSuffix(s, "e") && len(s) > 4 {
		s = s[:len(s)-1]
	}
	return s
}

// fixStemEN undoubles a final consonant ("running" → run) and restores the
// "e" of a short stem ("making" → make).
func fixStemEN(s string) string {
	n := len(s)
	if n >= 2 && s[n-1] == s[n-2] && !isVowelEN(s[n-1]) && !strings.ContainsRune("lsz", rune(s[n-1])) {
		return s[:n-1]
	}
	if n == 3 && !isVowelEN(s[0]) && isVowelEN(s[1]) && !isVowelEN(s[2]) && !strings.ContainsRune("wxy", rune(s[2])) {
		return s + "e"
	}
	return s
}

// ------------------------------------------------------------- German

// foldDE spells umlauts the long way round the same as folded ones
// (Fold already makes ä → a): "ae", "oe", "ue" → a, o, u; ß → ss.
func foldDE(t string) string {
	t = strings.ReplaceAll(t, "ß", "ss")
	if !strings.Contains(t, "e") {
		return t
	}
	var b strings.Builder
	for i := 0; i < len(t); i++ {
		c := t[i]
		if i+1 < len(t) && t[i+1] == 'e' && (c == 'a' || c == 'o' || c == 'u') && i > 0 && !(c == 'u' && t[i-1] == 'q') && !(i >= 1 && isVowelEN(t[i-1])) {
			b.WriteByte(c)
			i++
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

func validSEndingDE(c byte) bool { return strings.IndexByte("bdfghklmnrt", c) >= 0 }

// stemDE: plural and case endings (a light Snowball step 1).
func stemDE(t string) string {
	s := foldDE(t)
	// genitive / plural -s after a consonant that takes it
	if len(s) >= 6 && s[len(s)-1] == 's' && validSEndingDE(s[len(s)-2]) {
		s = s[:len(s)-1]
	}
	for _, suf := range []string{"ern", "em", "er", "en", "es", "e"} {
		if strings.HasSuffix(s, suf) && len(s)-len(suf) >= 4 {
			s = s[:len(s)-len(suf)]
			break
		}
	}
	if strings.HasSuffix(s, "inn") && len(s) >= 7 { // Kundinnen → kundinn → kundin
		s = s[:len(s)-1]
	}
	return s
}

// ------------------------------------------------------------- Czech

// stemCS: case endings, possessives and a final consonant change after
// a published light stemmer for Czech, on folded tokens (so a word typed
// without háčky and čárky gets the same key).
func stemCS(t string) string {
	s := t
	n := len(s)
	has := func(suf ...string) bool {
		for _, x := range suf {
			if strings.HasSuffix(s, x) {
				return true
			}
		}
		return false
	}
	switch {
	case n > 7 && has("atech"):
		s = s[:n-5]
	case n > 6 && has("etem", "atum"):
		s = s[:n-4]
	case n > 5 && has("ech", "ich", "eho", "emi", "emu", "ete", "eti", "iho", "imi", "imu", "ach", "ata", "aty", "ych", "ama", "ami", "ove", "ovi", "ymi"):
		s = s[:n-3]
	case n > 4 && has("em", "es", "im", "um", "at", "am", "os", "us", "ym", "mi", "ou"):
		s = s[:n-2]
	case n > 3 && strings.IndexByte("aeiouy", s[n-1]) >= 0:
		s = s[:n-1]
	}
	if n := len(s); n > 5 && (strings.HasSuffix(s, "ov") || strings.HasSuffix(s, "in")) {
		s = s[:n-2]
	}
	n = len(s)
	switch {
	case n == 0:
		return t
	case strings.HasSuffix(s, "ct") && n > 3: // čt → ck
		s = s[:n-1] + "k"
	case s[n-1] == 'c':
		s = s[:n-1] + "k"
	case s[n-1] == 'z':
		s = s[:n-1] + "h"
	}
	// a movable e before the last consonant: domek / domku, účet / účtu
	if n := len(s); n > 3 && s[n-2] == 'e' && strings.IndexByte("aeiouy", s[n-1]) < 0 && strings.IndexByte("aeiouy", s[n-3]) < 0 {
		s = s[:n-2] + s[n-1:]
	}
	return s
}

// ------------------------------------------------------------- keys

// wordKeys are the keys of a folded token in every language (distinct,
// the token itself when a language leaves it unchanged); keys shorter than
// min are dropped unless they are the token.
func wordKeys(t string, min int) []string {
	out := make([]string, 0, 3)
	for _, l := range stemLangs {
		k := stemWord(t, l)
		if k != t && len(k) < min {
			continue
		}
		dup := false
		for _, o := range out {
			dup = dup || o == k
		}
		if !dup {
			out = append(out, k)
		}
	}
	return out
}

// matchKeyMin is the shortest key that may join two different words
// outside the passage index (file names, entity names, query words).
const matchKeyMin = 4

// sameWordForm reports whether two folded tokens are forms of one word:
// equal, or sharing a key of at least matchKeyMin letters.
func sameWordForm(a, b string) bool {
	if a == b {
		return true
	}
	if len(a) < 4 || len(b) < 4 {
		return false
	}
	for _, x := range wordKeys(a, matchKeyMin) {
		for _, y := range wordKeys(b, matchKeyMin) {
			if x == y {
				return true
			}
		}
	}
	return false
}

// keyPhrases returns the phrases made of each token's word keys (at most
// limit; the plain phrase first). Used for entity names in other forms
// ("Vzoráka" for "Vzorák", "Rechnungen" for the doctype "Rechnung").
func keyPhrases(toks []string, limit int) []string {
	out := []string{""}
	for i, t := range toks {
		ks := wordKeys(t, matchKeyMin)
		var next []string
		for _, p := range out {
			for _, k := range ks {
				if len(next) >= limit {
					break
				}
				if i > 0 {
					next = append(next, p+" "+k)
				} else {
					next = append(next, k)
				}
			}
		}
		out = next
	}
	return out
}

// ------------------------------------------------------------- display

// surfaceWords returns the words of s (lower case, diacritics kept, NFD
// combining marks kept with their letter), each once, in order.
func surfaceWords(s string, max int) []string {
	var out []string
	seen := map[string]bool{}
	start := -1
	flush := func(end int) {
		if start < 0 {
			return
		}
		w := strings.ToLower(s[start:end])
		start = -1
		if utf8.RuneCountInString(w) < 2 || seen[w] || len(out) >= max {
			return
		}
		seen[w] = true
		out = append(out, w)
	}
	for i, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || (unicode.Is(unicode.Mn, r) && start >= 0) {
			if start < 0 {
				start = i
			}
			continue
		}
		flush(i)
	}
	flush(len(s))
	return out
}

// termMatcher tells whether a word of a passage is one of the words a
// question asked about: the same folded token, or a form of it (a shared
// key, a part or a whole of a German compound found in the index).
type termMatcher struct {
	exact map[string]bool // folded tokens (question words, compound parts and wholes)
	keys  map[string]bool // their keys
	words []string        // the question's own words as typed (lower case)
}

func newTermMatcher(question string, extra []string) *termMatcher {
	tm := &termMatcher{exact: map[string]bool{}, keys: map[string]bool{}}
	for _, w := range surfaceWords(question, 64) {
		ct := ContentTokens(w)
		if len(ct) == 0 {
			continue
		}
		tm.words = append(tm.words, w)
		for _, t := range ct {
			tm.add(t)
		}
	}
	for _, t := range extra {
		tm.add(t)
	}
	return tm
}

func (tm *termMatcher) add(t string) {
	if tm.exact[t] {
		return
	}
	tm.exact[t] = true
	for _, k := range wordKeys(t, stemMin) {
		tm.keys[k] = true
	}
}

func (tm *termMatcher) match(tok string) bool {
	if tm.exact[tok] {
		return true
	}
	if len(tok) < 4 {
		return false
	}
	for _, k := range wordKeys(tok, stemMin) {
		if tm.keys[k] {
			return true
		}
	}
	return false
}

// found returns the words of text (as written, lower case) that match.
func (tm *termMatcher) found(text string, max int) []string {
	var out []string
	for _, w := range surfaceWords(text, 4096) {
		if len(out) >= max {
			break
		}
		ct := Tokens(w)
		if len(ct) != 1 || len(ct[0]) < 2 || stopWords[ct[0]] {
			continue
		}
		if tm.match(ct[0]) {
			out = append(out, w)
		}
	}
	return out
}

// mergeTerms appends the words of add not yet in list (at most max in all).
func mergeTerms(list []string, max int, add ...string) []string {
	for _, a := range add {
		if len(list) >= max {
			break
		}
		dup := false
		for _, x := range list {
			dup = dup || x == a
		}
		if !dup {
			list = append(list, a)
		}
	}
	return list
}
