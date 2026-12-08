package mind

// Question side of word forms (E4): a question word becomes a group of
// index terms (the word itself, its key in each language, the parts of a
// German compound and the compounds that contain it). Compounds are judged
// against the index's own vocabulary, so no dictionary is needed: a split
// counts only when both halves are words of German passages in the index.

import (
	"sort"
	"strings"
)

// queryTerm is one index term of a question with its weight.
type queryTerm struct {
	term string
	w    float64
}

// queryGroup is the terms that stand for one word of a question; a passage
// scores the best of them.
type queryGroup []queryTerm

// Weights of the forms of a word (the word as asked is 1).
const (
	wFormOwn   = 0.85 // key in the question's language (or any, when it does not tell)
	wFormOther = 0.75 // key in another language
	wWhole     = 0.7  // a German compound that contains the word ("Rechnung" → "Rechnungsnummer")
	wPart      = 0.7  // the parts of a German compound in the question together ("Rechnungsnummer" → "Rechnung", "Nummer"), shared among them
)

// Bounds of the compound heuristic.
const (
	compoundPartMin  = 4  // letters of each part
	compoundMinLen   = 8  // letters of a compound
	compoundMaxLen   = 40 // longer tokens are not split
	compoundWholeMax = 8  // compounds added per question word
	langScanMax      = 256
)

// German linking elements between the parts of a compound (Fugen).
var fugen = []string{"", "s", "es", "n", "en", "er", "e"}

// queryGroups turns a question into word groups and returns the extra
// folded tokens it looked up (compound parts and wholes), so that the words
// found through them can be shown. Caller holds the passage lock.
func (x *BM25) queryGroups(question string) ([]queryGroup, []string) {
	toks := bm25Tokens(question)
	qlang := DetectLang(question)
	var groups []queryGroup
	var extra []string
	seen := map[string]bool{}
	var words []string
	for _, t := range toks {
		if seen[t] {
			continue
		}
		seen[t] = true
		words = append(words, t)
	}
	de := x.anyLang(LangDE) // compounds only with German passages in the index
	var wholes map[string][]string
	if de {
		wholes = x.compoundWholes(words)
	}
	for _, t := range words {
		g := formGroup(t, qlang, 1)
		for _, w := range wholes[t] {
			g = append(g, queryTerm{w, wWhole})
			extra = append(extra, w)
		}
		groups = append(groups, g)
		// the parts share wPart, so a passage with the compound as written
		// ranks above one with its parts apart
		var parts []string
		if de {
			parts = x.splitCompound(t)
		}
		for _, p := range parts {
			if seen[p] {
				continue
			}
			seen[p] = true
			groups = append(groups, formGroup(p, LangDE, wPart/float64(len(parts))))
			extra = append(extra, p)
		}
	}
	return groups, extra
}

// formGroup is the group of a folded token: the token (weight w) and its
// keys in each language, as a key term and as a plain word.
func formGroup(t string, qlang Lang, w float64) queryGroup {
	g := queryGroup{{t, w}}
	for _, l := range stemLangs {
		k := stemWord(t, l)
		if k != t && len(k) < stemMin {
			continue
		}
		fw := wFormOther
		if qlang == LangUnknown || qlang == l {
			fw = wFormOwn
		}
		g = append(g, queryTerm{stemPrefix + k, w * fw})
		if k != t {
			g = append(g, queryTerm{k, w * fw})
		}
	}
	return g
}

// inLang reports whether term occurs in a live passage of language l.
func (x *BM25) inLang(term string, l Lang) bool {
	ps := x.Post[term]
	for i, p := range ps {
		if i >= langScanMax {
			break
		}
		if d := x.Docs[p.Doc]; d.Live && d.Lang == l {
			return true
		}
	}
	return false
}

// anyLang reports whether a live passage of language l is in the index.
func (x *BM25) anyLang(l Lang) bool {
	for i := range x.Docs {
		if x.Docs[i].Live && x.Docs[i].Lang == l {
			return true
		}
	}
	return false
}

// germanWord reports whether w (folded) is a word of a German passage in
// the index, as written or by its key.
func (x *BM25) germanWord(w string) bool {
	if len(w) < compoundPartMin {
		return false
	}
	return x.inLang(w, LangDE) || x.inLang(stemPrefix+stemWord(w, LangDE), LangDE)
}

func plainLetters(t string) bool {
	for _, r := range t {
		if (r < 'a' || r > 'z') && r != 'ß' {
			return false
		}
	}
	return true
}

// splitCompound splits a German compound of the question into parts that
// are words of German passages in the index ("rechnungsnummer" → rechnung,
// nummer); nil when it is no such compound. At most three parts; the split
// with the longest shortest part wins.
func (x *BM25) splitCompound(t string) []string {
	if len(t) < compoundMinLen || len(t) > compoundMaxLen || !plainLetters(t) {
		return nil
	}
	return x.split(t, 2)
}

func (x *BM25) split(t string, depth int) []string {
	var best []string
	bestScore := 0
	for i := compoundPartMin; i <= len(t)-compoundPartMin; i++ {
		a, rest := t[:i], t[i:]
		mod := ""
		switch {
		case x.germanWord(a):
			mod = a
		case x.germanWord(a + "e"): // Schulbuch: Schule
			mod = a + "e"
		default:
			continue
		}
		for _, f := range fugen {
			if !strings.HasPrefix(rest, f) {
				continue
			}
			b := rest[len(f):]
			if len(b) < compoundPartMin {
				continue
			}
			var parts []string
			if x.germanWord(b) {
				parts = []string{mod, b}
			} else if depth > 1 && len(b) >= compoundMinLen {
				if sub := x.split(b, depth-1); sub != nil {
					parts = append([]string{mod}, sub...)
				}
			}
			if parts == nil {
				continue
			}
			score := len(parts[0])
			for _, p := range parts {
				score = min(score, len(p))
			}
			if score > bestScore || score == bestScore && len(parts[len(parts)-1]) > len(best[len(best)-1]) {
				best, bestScore = parts, score
			}
		}
	}
	return best
}

// compoundWholes finds, for each question word, compounds of German
// passages that contain it as a part whose other part is a word of German
// passages too ("rechnung" → rechnungsnummer, stromrechnung; "nummern" →
// rechnungsnummer). One pass over the vocabulary; at most
// compoundWholeMax per word, the most frequent first.
func (x *BM25) compoundWholes(words []string) map[string][]string {
	type cand struct {
		t, f string // the word and the form looked for (word or its key)
	}
	var cs []cand
	for _, t := range words {
		if len(t) < compoundPartMin || len(t) > compoundMaxLen || !plainLetters(t) {
			continue
		}
		cs = append(cs, cand{t, t})
		if k := stemWord(t, LangDE); k != t && len(k) >= compoundPartMin {
			cs = append(cs, cand{t, k})
		}
	}
	if len(cs) == 0 {
		return nil
	}
	found := map[string]map[string]bool{}
	for w := range x.Post {
		if len(w) < compoundMinLen || len(w) > compoundMaxLen || strings.HasPrefix(w, stemPrefix) {
			continue
		}
		for _, c := range cs {
			if len(w) < len(c.f)+compoundPartMin || !strings.Contains(w, c.f) || w == c.t || found[c.t][w] {
				continue
			}
			if !plainLetters(w) || !x.compoundOf(w, c.f) || !x.inLang(w, LangDE) {
				continue
			}
			if found[c.t] == nil {
				found[c.t] = map[string]bool{}
			}
			found[c.t][w] = true
		}
	}
	out := map[string][]string{}
	for t, set := range found {
		list := make([]string, 0, len(set))
		for w := range set {
			list = append(list, w)
		}
		sort.Slice(list, func(i, j int) bool {
			if a, b := len(x.Post[list[i]]), len(x.Post[list[j]]); a != b {
				return a > b
			}
			return list[i] < list[j]
		})
		if len(list) > compoundWholeMax {
			list = list[:compoundWholeMax]
		}
		out[t] = list
	}
	return out
}

// compoundOf reports whether w is f plus a German word (f the modifier,
// with a linking element) or a German word plus f (f the head; also by the
// keys, so "nummern" finds "rechnungsnummer").
func (x *BM25) compoundOf(w, f string) bool {
	if rest, ok := strings.CutPrefix(w, f); ok {
		for _, fg := range fugen {
			if b, ok := strings.CutPrefix(rest, fg); ok && x.germanWord(b) {
				return true
			}
		}
	}
	heads := []string{w}
	if sw := stemWord(w, LangDE); sw != w {
		heads = append(heads, sw)
	}
	for _, h := range heads {
		mod, ok := strings.CutSuffix(h, f)
		if !ok {
			continue
		}
		for _, fg := range fugen {
			if a, ok := strings.CutSuffix(mod, fg); ok && (x.germanWord(a) || x.germanWord(a+"e")) {
				return true
			}
		}
	}
	return false
}
