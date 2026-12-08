package mind

// Built-in lexical engine (§19.3 step 2 fallback): hashed TF-IDF, 512 dims,
// deterministic and corpus-independent (the "IDF" part is a static token
// weight: stop words are dropped, digits-only and very short tokens are
// down-weighted), so the same text always gives the same vector.

import (
	"hash/fnv"
	"math"
	"strings"
	"unicode"
)

// LexicalDims is the dimension of lexical vectors.
const LexicalDims = 512

var stopWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`a an and are as at be by for from has have in is it its of on or that the to was were will with this these those not but if then than so we you your our they their he she his her i me my
	der die das und oder ein eine einer eines dem den des ist sind mit von zu im am für auf aus bei nicht auch als
	a i v ve na do se je jsou pro od ze z k ke o s u po za
	copy kopie final new neu doc file files document untitled draft version`) {
		stopWords[w] = true
	}
}

// Fold lowercases s and strips diacritics (NFC and NFD spellings agree).
func Fold(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r >= 0x300 && r <= 0x36F:
			continue
		case r >= 0xC0 && r <= 0x17F:
			if c := foldBase[r-0xC0]; c != '_' {
				r = rune(c)
			}
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// foldBase maps U+00C0–U+017F to unaccented base letters ('_' = keep).
const foldBase = "AAAAAA_CEEEEIIII" + "DNOOOOO_OUUUUY__" + "aaaaaa_ceeeeiiii" + "dnooooo_ouuuuy_y" +
	"AaAaAaCcCcCcCcDd" + "DdEeEeEeEeEeGgGg" + "GgGgHhHhIiIiIiIi" + "Ii__JjKk_LlLlLlL" +
	"lLlNnNnNn___OoOo" + "Oo__RrRrRrSsSsSs" + "SsTtTtTtUuUuUuUu" + "UuUuWwYyYZzZzZz_"

// Tokens splits s into folded word tokens (letters/digits), splitting
// camelCase and letter/digit boundaries are kept together ("v2" stays).
func Tokens(s string) []string {
	var out []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			out = append(out, Fold(string(cur)))
			cur = cur[:0]
		}
	}
	rs := []rune(s)
	for i, r := range rs {
		if unicode.Is(unicode.Mn, r) && len(cur) > 0 {
			cur = append(cur, r) // combining mark (NFD): part of the word
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			// camelCase boundary: "invoiceDraft" → invoice, draft
			if len(cur) > 0 && unicode.IsUpper(r) && i > 0 && unicode.IsLower(rs[i-1]) {
				flush()
			}
			cur = append(cur, r)
			continue
		}
		flush()
	}
	flush()
	return out
}

// ContentTokens are Tokens without stop words and 1-char tokens.
func ContentTokens(s string) []string {
	var out []string
	for _, t := range Tokens(s) {
		if len([]rune(t)) < 2 || stopWords[t] {
			continue
		}
		out = append(out, t)
	}
	return out
}

func tokenWeight(t string) float64 {
	digits := true
	for _, r := range t {
		if !unicode.IsDigit(r) {
			digits = false
			break
		}
	}
	n := len([]rune(t))
	w := 1.0
	switch {
	case digits && n == 4:
		w = 0.35 // years: shared by too many files
	case digits:
		w = 0.2
	case n <= 2:
		w = 0.5
	case n >= 6:
		w = 1.3
	}
	return w
}

func hash32(s string) uint32 {
	h := fnv.New32a()
	h.Write([]byte(s))
	return h.Sum32()
}

// LexicalVector embeds text into a unit-length 512-dim vector (zero vector
// for text without content tokens). Words count by their key in the text's
// language (E4: "contracts" and "contract", "smlouvy" and "smlouva" are one
// dimension); when the language does not tell (a short question), each of
// a word's keys in the three languages counts, weighted so that the word
// as a whole weighs as much as any other.
func LexicalVector(text string) []float32 {
	sample := text
	if len(sample) > detectLangSample {
		sample = truncateUTF8(sample, detectLangSample)
	}
	all := Tokens(text)
	lang := detectLang(sample, all)
	type kw struct {
		keys []string
	}
	var toks []kw
	for _, t := range all {
		if len([]rune(t)) < 2 || stopWords[t] {
			continue
		}
		if lang != LangUnknown {
			toks = append(toks, kw{[]string{stemWord(t, lang)}})
		} else {
			toks = append(toks, kw{wordKeys(t, stemMin)})
		}
	}
	tf := map[string]float64{}
	share := map[string]float64{} // < 1: a key of a word whose language is not known
	for _, t := range toks {
		for _, k := range t.keys {
			tf[k]++
			if len(t.keys) > 1 {
				share[k] = 1 / math.Sqrt(float64(len(t.keys))) // the word keeps its weight in all
			}
		}
	}
	// word bigrams add a little phrase sensitivity
	for i := 0; i+1 < len(toks); i++ {
		tf[toks[i].keys[0]+" "+toks[i+1].keys[0]] += 0.5
	}
	v := make([]float64, LexicalDims)
	for t, n := range tf {
		w := (1 + math.Log(n)) * tokenWeight(t)
		if strings.Contains(t, " ") {
			w *= 0.6
		}
		if sh, ok := share[t]; ok {
			w *= sh
		}
		h := hash32(t)
		idx := int(h % LexicalDims)
		if h&(1<<31) != 0 {
			w = -w
		}
		v[idx] += w
	}
	var norm float64
	for _, x := range v {
		norm += x * x
	}
	out := make([]float32, LexicalDims)
	if norm == 0 {
		return out
	}
	norm = math.Sqrt(norm)
	for i, x := range v {
		out[i] = float32(x / norm)
	}
	return out
}

// Cosine returns the cosine similarity of a and b (0 for mismatched dims).
func Cosine(a, b []float32) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		x, y := float64(a[i]), float64(b[i])
		dot += x * y
		na += x * x
		nb += y * y
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / math.Sqrt(na*nb)
}
