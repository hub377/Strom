package mind

// Extraction bounds against small crafted files: however a PDF or an Office
// file is built, the nesting the PDF lexer follows, the text an extractor
// gathers and the ToUnicode maps it builds stay bounded, so one file cannot
// crash the engine or make it use gigabytes of memory.

import (
	"bytes"
	"compress/zlib"
	"context"
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
)

// buildPDF numbers objs from 1 and points the trailer at object 1.
func buildPDF(objs ...string) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	for i, o := range objs {
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	b.WriteString("trailer\n<< /Root 1 0 R >>\n%%EOF\n")
	return b.Bytes()
}

func pdfStream(dict string, data []byte) string {
	return fmt.Sprintf("<< %s /Length %d >>\nstream\n%s\nendstream", dict, len(data), data)
}

func zlibBytes(s string) []byte {
	var b bytes.Buffer
	w := zlib.NewWriter(&b)
	w.Write([]byte(s))
	w.Close()
	return b.Bytes()
}

func rawLen(segs []Segment) int {
	n := 0
	for _, s := range segs {
		n += len(s.Text)
	}
	return n
}

// allocated is the memory f allocates (all goroutines; the bounds below
// leave a wide margin).
func allocated(f func()) uint64 {
	var a, b runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&a)
	f()
	runtime.ReadMemStats(&b)
	return b.TotalAlloc - a.TotalAlloc
}

func lowerTextLimit(t *testing.T, n int) {
	old := MaxExtractText
	MaxExtractText = n
	t.Cleanup(func() { MaxExtractText = old })
}

func TestPDFDeepArraysDoNotOverflowTheStack(t *testing.T) {
	// A stack overflow is fatal (recover cannot catch it) and would end the
	// whole engine; a lower limit makes unbounded recursion fail fast here.
	defer debug.SetMaxStack(debug.SetMaxStack(32 << 20))
	page := func(content string) []byte {
		return buildPDF("<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
			"<< /Type /Page /Parent 2 0 R /Contents 4 0 R >>", pdfStream("/Filter /FlateDecode", zlibBytes(content)))
	}
	if _, err := ExtractPDFBytes(context.Background(), page("BT "+strings.Repeat("[", 1<<20)+" ET")); err == nil {
		t.Error("a page of open brackets gave text")
	}
	// text after a deep but closed array is still read
	segs, err := ExtractPDFBytes(context.Background(), page("BT "+strings.Repeat("[", 200)+"(inner)"+strings.Repeat("]", 200)+
		" TJ (after the array) Tj [(kept )-300(in TJ)] TJ ET"))
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, "deep array", segs[0].Text, "after the array", "kept in TJ")
}

func TestPDFRepeatedContentIsBounded(t *testing.T) {
	lowerTextLimit(t, 4<<10)
	content := []byte("BT (" + strings.Repeat("word ", 400) + ") Tj ET")
	stream := pdfStream("", content)
	// one page that lists the same unfiltered stream 400 times
	refs := strings.Repeat("4 0 R ", 400)
	pdf := buildPDF("<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /Contents ["+refs+"] >>", stream)
	segs, err := ExtractPDFBytes(context.Background(), pdf)
	if err != nil {
		t.Fatal(err)
	}
	if n := rawLen(segs); n > len(content)+64 {
		t.Errorf("one stream listed 400 times gave %d bytes of text, want it read once (%d)", n, len(content))
	}
	// 300 pages that all show the same stream: the text gathered stops
	// soon after what is kept
	kids := ""
	objs := []string{"<< /Type /Catalog /Pages 2 0 R >>", "", stream}
	for i := 0; i < 300; i++ {
		kids += fmt.Sprintf("%d 0 R ", 4+i)
		objs = append(objs, "<< /Type /Page /Parent 2 0 R /Contents 3 0 R >>")
	}
	objs[1] = "<< /Type /Pages /Kids [" + kids + "] /Count 300 >>"
	segs, err = ExtractPDFBytes(context.Background(), buildPDF(objs...))
	if err != nil {
		t.Fatal(err)
	}
	if n := rawLen(segs); n > 8*MaxExtractText {
		t.Errorf("300 pages of one stream gave %d bytes of text, limit %d", n, MaxExtractText)
	}
	if !strings.Contains(segs[0].Text, "word word") {
		t.Errorf("first page lost: %q", segs[0].Text)
	}
}

func TestPDFObjectStreamOffsetsDoNotOverlap(t *testing.T) {
	// 400 entries whose offsets alternate 0, X, 0, X… over a 1 MB body:
	// each object used to get its own copy of half the body
	body := "<< /Type /Page >>" + strings.Repeat(" ", 1<<20)
	var hdr strings.Builder
	for i := 0; i < 400; i++ {
		off := 0
		if i%2 == 1 {
			off = len(body) / 2
		}
		fmt.Fprintf(&hdr, "%d %d ", 10+i, off)
	}
	data := hdr.String() + body
	pdf := buildPDF("<< /Type /Catalog /Pages 3 0 R >>",
		pdfStream(fmt.Sprintf("/Type /ObjStm /N 400 /First %d /Filter /FlateDecode", hdr.Len()), zlibBytes(data)),
		"<< /Type /Pages /Kids [4 0 R] /Count 1 >>", "<< /Type /Page /Parent 3 0 R /Contents 5 0 R >>",
		pdfStream("", []byte("BT (object stream page) Tj ET")))
	var segs []Segment
	n := allocated(func() { segs, _ = ExtractPDFBytes(context.Background(), pdf) })
	if n > 32<<20 {
		t.Errorf("a %d-byte PDF allocated %d MB", len(pdf), n>>20)
	}
	if len(segs) == 0 || !strings.Contains(segs[0].Text, "object stream page") {
		t.Errorf("segs = %v", segs)
	}
}

// cmapPDF is a one-page PDF whose font's ToUnicode CMap holds the given
// bfrange lines; the page shows code 0x0041 with that font.
func cmapPDF(code string, ranges []string) []byte {
	cmap := "begincmap\n" + fmt.Sprintf("%d beginbfrange\n%s\nendbfrange\nendcmap", len(ranges), strings.Join(ranges, "\n"))
	return buildPDF("<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		pdfStream("", []byte("BT /F1 12 Tf <"+code+"> Tj ET")),
		"<< /Type /Font /Subtype /Type0 /Encoding /Identity-H /ToUnicode 6 0 R >>",
		pdfStream("", []byte(cmap)))
}

func TestPDFCMapIsBounded(t *testing.T) {
	// 32 lines of 65 536 four-byte codes each (2 million map entries) in a
	// PDF of about 2 KB
	var ranges []string
	for i := 0; i < 32; i++ {
		ranges = append(ranges, fmt.Sprintf("<%02X000000> <%02X00FFFF> <0041>", i, i))
	}
	pdf := cmapPDF("00000000", ranges)
	var segs []Segment
	n := allocated(func() { segs, _ = ExtractPDFBytes(context.Background(), pdf) })
	if n > 128<<20 {
		t.Errorf("a %d-byte PDF allocated %d MB for its CMap", len(pdf), n>>20)
	}
	if len(segs) == 0 || strings.TrimSpace(segs[0].Text) != "A" {
		t.Errorf("segs = %v", segs)
	}
	// a one-byte destination (written by some tools) maps the range
	// instead of failing the whole PDF
	segs, err := ExtractPDFBytes(context.Background(), cmapPDF("0042", []string{"<0041> <0043> <61>"}))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(segs[0].Text); got != "b" {
		t.Errorf("one-byte destination: %q", got)
	}
}

func TestPDFLongCMapValueIsBounded(t *testing.T) {
	lowerTextLimit(t, 4<<10)
	// one code maps to 2 KB of text; one string shows it 50 000 times
	value := strings.Repeat("0078", 2048)
	cmap := "begincmap\n1 beginbfchar\n<0041> <" + value + ">\nendbfchar\nendcmap"
	pdf := buildPDF("<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		pdfStream("", []byte("BT /F1 12 Tf <"+strings.Repeat("0041", 50000)+"> Tj ET")),
		"<< /Type /Font /Subtype /Type0 /Encoding /Identity-H /ToUnicode 6 0 R >>",
		pdfStream("", []byte(cmap)))
	var segs []Segment
	n := allocated(func() { segs, _ = ExtractPDFBytes(context.Background(), pdf) })
	if n > 16<<20 {
		t.Errorf("a %d-byte PDF allocated %d MB", len(pdf), n>>20)
	}
	if l := rawLen(segs); l > 8*MaxExtractText || l < MaxExtractText {
		t.Errorf("%d bytes of text", l)
	}
}
