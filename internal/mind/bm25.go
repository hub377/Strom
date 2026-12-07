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

// bm25Tokens are the index terms of a text (folded content tokens).
func bm25Tokens(s string) []string { return ContentTokens(s) }

// Add indexes the passages of file (replacing earlier ones).
func (x *BM25) Add(file string, texts []string) {
	x.Remove(file)
	ids := make([]int32, 0, len(texts))
	for i, t := range texts {
		toks := bm25Tokens(t)
		id := int32(len(x.Docs))
		x.Docs = append(x.Docs, BM25Doc{File: file, Idx: int32(i), Len: int32(len(toks)), Live: true})
		tf := map[string]int{}
		for _, tk := range toks {
			tf[tk]++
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
// accepted by keep (nil = all), best first; ties by file, then index.
func (x *BM25) Search(terms []string, k int, keep func(file string) bool) []BM25Hit {
	if x.LiveN == 0 || len(terms) == 0 {
		return nil
	}
	avg := float64(x.TotalLen) / float64(x.LiveN)
	if avg <= 0 {
		avg = 1
	}
	seen := map[string]bool{}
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
	for _, t := range terms {
		if seen[t] {
			continue
		}
		seen[t] = true
		ps := x.Post[t]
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
			scores[p.Doc] += idf * tf * (bm25K1 + 1) / (tf + bm25K1*(1-bm25B+bm25B*float64(d.Len)/avg))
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
