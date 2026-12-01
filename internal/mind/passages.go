package mind

// Chunking (§20.2): ~800 characters with 150 overlap, split on paragraph /
// sentence / word boundaries; a passage never spans two segments with
// different locations.

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// Chunking parameters (bytes of UTF-8 text; ≈ characters for Latin text).
var (
	ChunkSize    = 800
	ChunkOverlap = 150
	chunkMin     = 400 // a break is searched in [start+chunkMin, start+ChunkSize]
)

// Passage is one chunk of a file's text.
type Passage struct {
	Text   string `json:"text"`
	Loc    string `json:"loc"`
	Offset int    `json:"offset"` // UTF-8 byte offset in the joined extracted text
}

// ChunkSegments splits segments into passages. Segment texts are joined
// with "\n\n" for offsets.
func ChunkSegments(segs []Segment) []Passage {
	var out []Passage
	base := 0
	for i, s := range segs {
		if i > 0 {
			base += 2
		}
		for _, c := range chunkText(s.Text) {
			out = append(out, Passage{Text: s.Text[c[0]:c[1]], Loc: s.Loc, Offset: base + c[0]})
		}
		base += len(s.Text)
	}
	return out
}

// chunkText returns [start,end) byte ranges of t.
func chunkText(t string) [][2]int {
	var out [][2]int
	n := len(t)
	start := skipSpace(t, 0)
	for start < n {
		end := n
		if n-start > ChunkSize {
			end = breakPoint(t, start)
		}
		e := end
		for e > start && isSpaceByte(t[e-1]) {
			e--
		}
		if e > start {
			out = append(out, [2]int{start, e})
		}
		if end >= n {
			break
		}
		next := end - ChunkOverlap
		if next <= start {
			next = end
		} else {
			next = overlapStart(t, next, end)
		}
		start = skipSpace(t, next)
	}
	return out
}

// breakPoint picks the end of a chunk starting at start: the last
// paragraph break, else sentence end, else line break, else space in
// [start+chunkMin, start+ChunkSize]; else a rune boundary at ChunkSize.
func breakPoint(t string, start int) int {
	lo, hi := start+chunkMin, start+ChunkSize
	if hi > len(t) {
		return len(t)
	}
	win := t[lo:hi]
	if i := strings.LastIndex(win, "\n\n"); i >= 0 {
		return lo + i + 2
	}
	best := -1
	for _, sep := range []string{". ", "! ", "? ", ".\n", "!\n", "?\n", "… ", "; "} {
		if i := strings.LastIndex(win, sep); i >= 0 && lo+i+len(sep) > best {
			best = lo + i + len(sep)
		}
	}
	if best > 0 {
		return best
	}
	if i := strings.LastIndexByte(win, '\n'); i >= 0 {
		return lo + i + 1
	}
	if i := strings.LastIndexAny(win, " \t"); i >= 0 {
		return lo + i + 1
	}
	for hi > start && !utf8.RuneStart(t[hi]) {
		hi--
	}
	return hi
}

// overlapStart moves the overlap start forward to a sentence or word
// start (but not past end).
func overlapStart(t string, from, end int) int {
	win := t[from:end]
	for _, sep := range []string{"\n", ". ", "! ", "? "} {
		if i := strings.Index(win, sep); i >= 0 && i < len(win)/2 {
			return from + i + len(sep)
		}
	}
	if i := strings.IndexAny(win, " \t"); i >= 0 {
		return from + i + 1
	}
	for from < end && !utf8.RuneStart(t[from]) {
		from++
	}
	return from
}

func skipSpace(t string, i int) int {
	for i < len(t) && isSpaceByte(t[i]) {
		i++
	}
	return i
}

func isSpaceByte(c byte) bool { return c == ' ' || c == '\n' || c == '\t' || c == '\r' }

// LocLabel is the display text of a loc ("page:4" → "p. 4").
func LocLabel(loc string) string {
	k, v, ok := strings.Cut(loc, ":")
	if !ok {
		return ""
	}
	switch k {
	case "page":
		return "p. " + v
	case "sheet":
		return "Sheet " + v
	case "slide":
		return "Slide " + v
	case "heading":
		return "§ " + v
	}
	return v
}

func locSort(loc string) int {
	_, v, _ := strings.Cut(loc, ":")
	n, _ := strconv.Atoi(v)
	return n
}
