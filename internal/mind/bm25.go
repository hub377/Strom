package mind

// Incremental BM25 over passages (§20.2). Documents are passages; a file's
// passages are added/removed together. Removed documents become tombstones
// that are compacted when they outnumber the live ones, and at once after an
// Off or Forget purge (a tombstone keeps the path and every word). The index
// is persisted (gob) by the passage store.

import (
	"math"
	"sort"
)

// BM25 parameters.
const (
	bm25K1 = 1.2
	bm25B  = 0.75
)

// BM25Doc is one indexed passage.
type BM25Doc struct {
	File string // path
	Idx  int32  // passage index in the file
	Len  int32  // tokens
	Live bool
	Lang Lang // guessed language of the passage (E4; 0 = unknown)
}

// BM25Post is one posting.
type BM25Post struct {
	Doc int32
	TF  uint16
}

// BM25 is the inverted index (exported fields for gob).
type BM25 struct {
	Docs     []BM25Doc
	Post     map[string][]BM25Post
	ByFile   map[string][]int32
	LiveN    int
	TotalLen int64
}

// NewBM25 returns an empty index.
func NewBM25() *BM25 {
	return &BM25{Post: map[string][]BM25Post{}, ByFile: map[string][]int32{}}
}

// bm25Tokens are the folded content tokens of a text.
func bm25Tokens(s string) []string { return ContentTokens(s) }

// stemPrefix marks the index term of a word's key (E4): a passage with
// "Rechnungen" has the terms "rechnungen" and "~rechnung". A key equal to
// the word gets no second term (the word's own term stands for it).
const stemPrefix = "~"

// passageTerm holds a passage's folded content tokens, language and the
// key terms indexed with them.
type passageTerm struct {
	toks []string
	lang Lang
	keys []string
}

// indexTerms splits the passages of a file into index terms (E4). A
// passage whose words do not tell its language takes the file's (the
// evidence of all its passages); with neither, every language's keys are
// indexed, so a question in any language finds it.
func indexTerms(texts []string) []passageTerm {
	out := make([]passageTerm, len(texts))
	scores := make([]langScore, len(texts))
	var file langScore
	all := make([][]string, len(texts))
	for i, t := range texts {
		all[i] = Tokens(t)
		scores[i] = langScores(t, all[i])
		file.add(scores[i])
	}
	fl := file.lang()
	var memo [4]map[string][]string // per language: token → its key terms
	for i := range texts {
		lang := scores[i].lang()
		if lang == LangUnknown {
			lang = fl
		}
		pt := passageTerm{lang: lang}
		for _, t := range all[i] {
			if len(t) < 2 || stopWords[t] {
				continue
			}
			pt.toks = append(pt.toks, t)
			if memo[lang] == nil {
				memo[lang] = map[string][]string{}
			}
			ks, ok := memo[lang][t]
			if !ok {
				if lang != LangUnknown {
					if k := stemWord(t, lang); k != t {
						ks = []string{stemPrefix + k}
					}
				} else {
					for _, k := range wordKeys(t, stemMin) {
						if k != t {
							ks = append(ks, stemPrefix+k)
						}
					}
				}
				memo[lang][t] = ks
			}
			pt.keys = append(pt.keys, ks...)
		}
		out[i] = pt
	}
	return out
}

// Add indexes the passages of file (replacing earlier ones).
func (x *BM25) Add(file string, texts []string) {
	x.Remove(file)
	ids := make([]int32, 0, len(texts))
	for i, pt := range indexTerms(texts) {
		toks, keys := pt.toks, pt.keys
		id := int32(len(x.Docs))
		x.Docs = append(x.Docs, BM25Doc{File: file, Idx: int32(i), Len: int32(len(toks)), Live: true, Lang: pt.lang})
		tf := map[string]int{}
		for _, tk := range toks {
			tf[tk]++
		}
		for _, k := range keys {
			tf[k]++
		}
		for _, tk := range sortedKeys(tf) {
			c := tf[tk]
			if c > 65535 {
				c = 65535
			}
			x.Post[tk] = append(x.Post[tk], BM25Post{Doc: id, TF: uint16(c)})
		}
		x.LiveN++
		x.TotalLen += int64(len(toks))
		ids = append(ids, id)
	}
	if len(ids) > 0 {
		x.ByFile[file] = ids
	}
}

// Remove drops file's passages.
func (x *BM25) Remove(file string) {
	ids, ok := x.ByFile[file]
	if !ok {
		return
	}
	for _, id := range ids {
		d := &x.Docs[id]
		if d.Live {
			d.Live = false
			x.LiveN--
			x.TotalLen -= int64(d.Len)
		}
	}
	delete(x.ByFile, file)
	if dead := len(x.Docs) - x.LiveN; dead > 1000 && dead > x.LiveN {
		x.compact()
	}
}

// compact renumbers live documents and drops tombstones.
func (x *BM25) compact() {
	remap := make([]int32, len(x.Docs))
	var docs []BM25Doc
	for i, d := range x.Docs {
		if d.Live {
			remap[i] = int32(len(docs))
			docs = append(docs, d)
		} else {
			remap[i] = -1
		}
	}
	post := make(map[string][]BM25Post, len(x.Post))
	for t, ps := range x.Post {
		var np []BM25Post
		for _, p := range ps {
			if r := remap[p.Doc]; r >= 0 {
				np = append(np, BM25Post{Doc: r, TF: p.TF})
			}
		}
		if len(np) > 0 {
			post[t] = np
		}
	}
	byFile := make(map[string][]int32, len(x.ByFile))
	for f, ids := range x.ByFile {
		var n []int32
		for _, id := range ids {
			if r := remap[id]; r >= 0 {
				n = append(n, r)
			}
		}
		byFile[f] = n
	}
	x.Docs, x.Post, x.ByFile = docs, post, byFile
}

// BM25Hit is one scored passage.
type BM25Hit struct {
	File  string
	Idx   int
	Score float64
}

// Search returns the top k passages for the query terms among documents
// accepted by keep (nil = all), best first; ties by file, then index. Each
// term counts on its own (see SearchGroups for word forms).
func (x *BM25) Search(terms []string, k int, keep func(file string) bool) []BM25Hit {
	groups := make([]queryGroup, 0, len(terms))
	seen := map[string]bool{}
	for _, t := range terms {
		if !seen[t] {
			seen[t] = true
			groups = append(groups, queryGroup{{t, 1}})
		}
	}
	return x.SearchGroups(groups, k, keep)
}

// SearchGroups is Search for word groups: a document scores the best of a
// group's weighted terms (the word as asked, its forms, compound parts and
// wholes), and the groups add up.
func (x *BM25) SearchGroups(groups []queryGroup, k int, keep func(file string) bool) []BM25Hit {
	if x.LiveN == 0 || len(groups) == 0 {
		return nil
	}
	avg := float64(x.TotalLen) / float64(x.LiveN)
	if avg <= 0 {
		avg = 1
	}
	scores := map[int32]float64{}
	allowed := map[string]bool{}
	ok := func(f string) bool {
		if keep == nil {
			return true
		}
		v, done := allowed[f]
		if !done {
			v = keep(f)
			allowed[f] = v
		}
		return v
	}
	for _, g := range groups {
		best := map[int32]float64{}
		seen := map[string]bool{}
		for _, qt := range g {
			if seen[qt.term] || qt.w <= 0 {
				continue
			}
			seen[qt.term] = true
			ps := x.Post[qt.term]
			df := 0
			for _, p := range ps {
				if x.Docs[p.Doc].Live {
					df++
				}
			}
			if df == 0 {
				continue
			}
			idf := math.Log(1 + (float64(x.LiveN)-float64(df)+0.5)/(float64(df)+0.5))
			for _, p := range ps {
				d := x.Docs[p.Doc]
				if !d.Live || !ok(d.File) {
					continue
				}
				tf := float64(p.TF)
				s := qt.w * idf * tf * (bm25K1 + 1) / (tf + bm25K1*(1-bm25B+bm25B*float64(d.Len)/avg))
				if s > best[p.Doc] {
					best[p.Doc] = s
				}
			}
		}
		for id, s := range best {
			scores[id] += s
		}
	}
	hits := make([]BM25Hit, 0, len(scores))
	for id, s := range scores {
		d := x.Docs[id]
		hits = append(hits, BM25Hit{File: d.File, Idx: int(d.Idx), Score: s})
	}
	sortHits(hits)
	if k > 0 && len(hits) > k {
		hits = hits[:k]
	}
	return hits
}

func sortHits(h []BM25Hit) {
	sort.Slice(h, func(i, j int) bool {
		if h[i].Score != h[j].Score {
			return h[i].Score > h[j].Score
		}
		if h[i].File != h[j].File {
			return h[i].File < h[j].File
		}
		return h[i].Idx < h[j].Idx
	})
}
