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
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
	"time"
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

func TestPDFNestedArraysAreBounded(t *testing.T) {
	// a TJ array of 512 arrays of 4096 numbers each (a 4 MB stream that
	// compresses to a few KB): every nesting level used to multiply the
	// 4096 elements an array keeps
	inner := "[" + strings.Repeat("1 ", 4096) + "]"
	content := "BT [" + strings.Repeat(inner, 512) + "(after nested) ] TJ [(flat )-300(array)] TJ ET"
	pdf := buildPDF("<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /Contents 4 0 R >>", pdfStream("/Filter /FlateDecode", zlibBytes(content)))
	var segs []Segment
	var err error
	n := allocated(func() { segs, err = ExtractPDFBytes(context.Background(), pdf) })
	if n > 48<<20 {
		t.Errorf("a %d-byte PDF allocated %d MB", len(pdf), n>>20)
	}
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, "nested arrays", segs[0].Text, "after nested", "flat array")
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

// onePagePDF is a one-page PDF whose page shows content with the fonts of
// fontDict; more objects follow from number 5 on.
func onePagePDF(content, fontDict string, more ...string) []byte {
	objs := []string{"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /Contents 4 0 R /Resources << /Font " + fontDict + " >> >>",
		pdfStream("", []byte(content))}
	return buildPDF(append(objs, more...)...)
}

func TestPDFCMapScanIsBounded(t *testing.T) {
	// A ToUnicode stream of millions of empty or invalid entries maps
	// nothing, yet every entry used to be collected in memory before any
	// was charged (and kept running past the timeout).
	font := "<< /Type /Font /Subtype /Type0 /Encoding /Identity-H /ToUnicode 6 0 R >>"
	for _, c := range []struct{ name, cmap string }{
		{"empty bfchar pairs", "beginbfchar\n" + strings.Repeat("<>", 2<<20) + "\nendbfchar"},
		{"invalid bfrange lines", "beginbfrange\n" + strings.Repeat("<0><0><>", 1<<20) + "\nendbfrange"},
		{"bfrange array of empty entries", "beginbfrange\n<0000> <FFFF> [" + strings.Repeat("<>", 2<<20) + "]\nendbfrange"},
	} {
		pdf := onePagePDF("BT /F1 12 Tf <0041> Tj ET", "<< /F1 5 0 R >>", font, pdfStream("", []byte(c.cmap)))
		if n := allocated(func() { ExtractPDFBytes(context.Background(), pdf) }); n > 32<<20 {
			t.Errorf("%s: a %d KB CMap allocated %d MB", c.name, len(c.cmap)>>10, n>>20)
		}
	}
	// lines that map nothing still leave room for the ones that do
	cmap := "beginbfrange\n" + strings.Repeat("<0><0><>\n", 1000) + "<0041> <0041> <0062>\nendbfrange"
	segs, err := ExtractPDFBytes(context.Background(), onePagePDF("BT /F1 12 Tf <0041> Tj ET", "<< /F1 5 0 R >>", font, pdfStream("", []byte(cmap))))
	if err != nil || strings.TrimSpace(segs[0].Text) != "b" {
		t.Errorf("segs = %v, err = %v", segs, err)
	}
}

func TestPDFCMapAllowanceIsFair(t *testing.T) {
	// Font A's crafted CMap stands for 2 million codes; twelve fonts share
	// one full 65 536-code map; font C has a small map of its own. A may not
	// use up what the others need, and the shared map is read once.
	var huge []string
	for i := 0; i < 32; i++ {
		huge = append(huge, fmt.Sprintf("<%02X000000> <%02X00FFFF> <0041>", i, i))
	}
	fonts := "<< /A 5 0 R "
	more := []string{
		"<< /Type /Font /Subtype /Type0 /Encoding /Identity-H /ToUnicode 6 0 R >>",
		pdfStream("", []byte("begincmap\n32 beginbfrange\n"+strings.Join(huge, "\n")+"\nendbfrange\nendcmap")),
		pdfStream("", []byte("begincmap\n1 beginbfrange\n<0000> <FFFF> <0000>\nendbfrange\nendcmap")),
		"<< /Type /Font /Subtype /Type0 /Encoding /Identity-H /ToUnicode 9 0 R >>",
		pdfStream("", []byte("begincmap\n1 beginbfchar\n<0042> <007A007A>\nendbfchar\nendcmap")),
	}
	for i := 0; i < 12; i++ {
		fonts += fmt.Sprintf("/B%d %d 0 R ", i, 10+i)
		more = append(more, "<< /Type /Font /Subtype /Type0 /Encoding /Identity-H /ToUnicode 7 0 R >>")
	}
	fonts += "/C 8 0 R >>"
	pdf := onePagePDF("BT /A 12 Tf <00000000> Tj /B11 12 Tf <0051> Tj /C 12 Tf <0042> Tj ET", fonts, more...)
	var segs []Segment
	var err error
	if n := allocated(func() { segs, err = ExtractPDFBytes(context.Background(), pdf) }); n > 128<<20 {
		t.Errorf("a %d KB PDF allocated %d MB for its CMaps", len(pdf)>>10, n>>20)
	}
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, "fonts after a huge CMap", segs[0].Text, "Q", "zz")
}

func TestPDFObjectStreamHeaderIsBounded(t *testing.T) {
	// /N says a million objects and the header lists them (5 MB): the
	// whole header used to be split into strings and every entry kept
	// (the page, object 5, is the stream's first object)
	page := "<< /Type /Page /Parent 3 0 R /Contents 4 0 R >>"
	hdr := "5 0 " + strings.Repeat(fmt.Sprintf("1 %d ", len(page)), 1<<20)
	pdf := buildPDF("<< /Type /Catalog /Pages 3 0 R >>",
		pdfStream(fmt.Sprintf("/Type /ObjStm /N %d /First %d", 1<<20+1, len(hdr)), []byte(hdr+page)),
		"<< /Type /Pages /Kids [5 0 R] /Count 1 >>",
		pdfStream("", []byte("BT (object stream page) Tj ET")))
	var segs []Segment
	n := allocated(func() { segs, _ = ExtractPDFBytes(context.Background(), pdf) })
	if n > 32<<20 {
		t.Errorf("a %d KB object stream header allocated %d MB", len(hdr)>>10, n>>20)
	}
	if len(segs) == 0 || segs[0].Loc != "page:1" || !strings.Contains(segs[0].Text, "object stream page") {
		t.Errorf("segs = %v", segs)
	}
}

func TestPDFSharedArraysAreReadOnce(t *testing.T) {
	// 100 pages point at one /Contents array of 50 000 references: each
	// page used to keep its own copy of all of them
	refs := "[" + strings.Repeat("4 0 R ", 50000) + "]"
	objs := []string{"<< /Type /Catalog /Pages 2 0 R >>", "", refs, pdfStream("", []byte("BT (shared content) Tj ET"))}
	kids := ""
	for i := 0; i < 100; i++ {
		kids += fmt.Sprintf("%d 0 R ", 5+i)
		objs = append(objs, "<< /Type /Page /Parent 2 0 R /Contents 3 0 R >>")
	}
	objs[1] = "<< /Type /Pages /Kids [" + kids + "] /Count 100 >>"
	pdf := buildPDF(objs...)
	var segs []Segment
	if n := allocated(func() { segs, _ = ExtractPDFBytes(context.Background(), pdf) }); n > 32<<20 {
		t.Errorf("shared /Contents: a %d KB PDF allocated %d MB", len(pdf)>>10, n>>20)
	}
	if len(segs) != 100 || !strings.Contains(segs[99].Text, "shared content") {
		t.Errorf("%d pages", len(segs))
	}
	// 100 page-tree nodes share one /Kids array of 4096 references
	objs = []string{"<< /Type /Catalog /Pages 2 0 R >>", "", "[" + strings.Repeat("4 0 R ", 4096) + "]",
		"<< /Type /Page /Contents 5 0 R >>", pdfStream("", []byte("BT (one page) Tj ET"))}
	kids = ""
	for i := 0; i < 100; i++ {
		kids += fmt.Sprintf("%d 0 R ", 6+i)
		objs = append(objs, "<< /Type /Pages /Kids 3 0 R >>")
	}
	objs[1] = "<< /Type /Pages /Kids [" + kids + "] >>"
	pdf = buildPDF(objs...)
	if n := allocated(func() { segs, _ = ExtractPDFBytes(context.Background(), pdf) }); n > 32<<20 {
		t.Errorf("shared /Kids: a %d KB PDF allocated %d MB", len(pdf)>>10, n>>20)
	}
	if len(segs) != 1 || !strings.Contains(segs[0].Text, "one page") {
		t.Errorf("segs = %v", segs)
	}
}

func TestPDFLongDifferencesAreBounded(t *testing.T) {
	// a /Differences array of 4 million names (12 MB that compress to a
	// few KB) used to be split into strings first
	enc := "<< /Differences [65 /B " + strings.Repeat("/a ", 4<<20) + "] >>"
	pdf := onePagePDF("BT /F1 12 Tf (A) Tj ET", "<< /F1 5 0 R >>", "<< /Type /Font /Subtype /Type1 /Encoding "+enc+" >>")
	var segs []Segment
	var err error
	if n := allocated(func() { segs, err = ExtractPDFBytes(context.Background(), pdf) }); n > 48<<20 {
		t.Errorf("a %d MB /Differences array allocated %d MB", len(enc)>>20, n>>20)
	}
	if err != nil || strings.TrimSpace(segs[0].Text) != "B" {
		t.Errorf("segs = %v, err = %v", segs, err)
	}
}

func TestPDFUnbalancedFontDictHonoursTheDeadline(t *testing.T) {
	// A font dict of 65 536 unclosed "<<" (under 1 KB compressed) made every
	// entry re-read the rest of the dict: quadratic work that ignored the
	// deadline and kept one of the two extractor slots busy for minutes.
	page := "<< /Type /Page /Parent 3 0 R /Contents 4 0 R /Resources << /Font << " + strings.Repeat("/a<< ", 65536) + " >>"
	data := "5 0 " + page
	pdf := buildPDF("<< /Type /Catalog /Pages 3 0 R >>",
		pdfStream("/Type /ObjStm /N 1 /First 4 /Filter /FlateDecode", zlibBytes(data)),
		"<< /Type /Pages /Kids [5 0 R] /Count 1 >>", pdfStream("", []byte("BT (page text) Tj ET")))
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	done := make(chan struct{})
	var segs []Segment
	go func() {
		defer close(done)
		segs, _ = ExtractPDFBytes(ctx, pdf)
	}()
	select {
	case <-done:
	case <-time.After(6 * time.Second):
		t.Fatalf("a %d-byte PDF still runs 4 s after its deadline", len(pdf))
	}
	if len(segs) == 0 || segs[0].Loc != "page:1" || !strings.Contains(segs[0].Text, "page text") {
		t.Errorf("segs = %v", segs)
	}
}

func TestOfficePartsListedAgainAreReadOnce(t *testing.T) {
	dir := t.TempDir()
	// a workbook that lists one sheet 1000 times
	xlsx := filepath.Join(dir, "a.xlsx")
	writeZip(t, xlsx, map[string]string{
		"xl/workbook.xml":            `<workbook><sheets>` + strings.Repeat(`<sheet name="S" r:id="rId1"/>`, 1000) + `</sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="rId1" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/worksheets/sheet1.xml":   `<worksheet><sheetData><row><c t="inlineStr"><is><t>cell</t></is></c></row></sheetData></worksheet>`,
	})
	segs, err := extractOffice(context.Background(), xlsx, "xlsx")
	if err != nil || len(segs) != 1 {
		t.Errorf("xlsx: %d segments (%v), want the sheet once", len(segs), err)
	}
	// the sheet loop honours the deadline
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := extractOffice(ctx, xlsx, "xlsx"); err == nil {
		t.Error("xlsx: a cancelled extraction went on")
	}
	// a presentation that lists one slide 1000 times, and the slide's
	// notes 1000 times
	a := `xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"`
	var ids, notes strings.Builder
	for i := 0; i < 1000; i++ {
		fmt.Fprintf(&ids, `<p:sldId id="%d" r:id="rId1"/>`, 256+i)
		fmt.Fprintf(&notes, `<Relationship Id="rId%d" Target="../notesSlides/notesSlide1.xml"/>`, i)
	}
	pptx := filepath.Join(dir, "a.pptx")
	writeZip(t, pptx, map[string]string{
		"ppt/presentation.xml": `<p:presentation ` + a + ` xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><p:sldIdLst>` +
			ids.String() + `</p:sldIdLst></p:presentation>`,
		"ppt/_rels/presentation.xml.rels":  `<Relationships><Relationship Id="rId1" Target="slides/slide1.xml"/></Relationships>`,
		"ppt/slides/slide1.xml":            `<p:sld ` + a + `><a:p><a:r><a:t>slide text</a:t></a:r></a:p></p:sld>`,
		"ppt/slides/_rels/slide1.xml.rels": `<Relationships>` + notes.String() + `</Relationships>`,
		"ppt/notesSlides/notesSlide1.xml":  `<p:notes ` + a + `><a:p><a:r><a:t>speaker note</a:t></a:r></a:p></p:notes>`,
	})
	segs, err = extractOffice(context.Background(), pptx, "pptx")
	if err != nil || len(segs) != 1 || strings.Count(segs[0].Text, "speaker note") != 1 {
		t.Errorf("pptx: %d segments (%v), want the slide and its notes once: %.200q", len(segs), err, segs)
	}
}

func TestXlsxSharedStringsAreCapped(t *testing.T) {
	// 2.2 million empty shared strings (an 11 MB part that compresses to a
	// few KB) used to be kept in full; at most 1<<21 are kept now, so a
	// cell that refers past them is empty
	dir := t.TempDir()
	xlsx := filepath.Join(dir, "a.xlsx")
	writeZip(t, xlsx, map[string]string{
		"xl/sharedStrings.xml":     `<sst>` + strings.Repeat(`<si/>`, 2200000) + `<si><t>late</t></si></sst>`,
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row><c t="s"><v>2200000</v></c><c t="inlineStr"><is><t>inline</t></is></c></row></sheetData></worksheet>`,
	})
	segs, err := extractOffice(context.Background(), xlsx, "xlsx")
	if err != nil || len(segs) != 1 {
		t.Fatalf("segs = %v, err = %v", segs, err)
	}
	if strings.Contains(segs[0].Text, "late") || !strings.Contains(segs[0].Text, "inline") {
		t.Errorf("text = %q", segs[0].Text)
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

func TestOfficeTextIsBounded(t *testing.T) {
	lowerTextLimit(t, 4<<10)
	dir := t.TempDir()
	big := strings.Repeat("shared text ", 64<<10/12) // ~64 KB
	// xlsx: one large shared string in 300 cells
	cells := strings.Repeat(`<c t="s"><v>0</v></c>`, 300)
	xlsx := filepath.Join(dir, "a.xlsx")
	writeZip(t, xlsx, map[string]string{
		"xl/sharedStrings.xml":     `<sst><si><t>` + big + `</t></si></sst>`,
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row>` + cells + `</row><row>` + cells + `</row></sheetData></worksheet>`,
	})
	// ods: cells of 64 KB repeated 50 times each
	ods := filepath.Join(dir, "a.ods")
	odfFixture(t, ods, `<office:spreadsheet><table:table table:name="S"><table:table-row>`+
		strings.Repeat(`<table:table-cell table:number-columns-repeated="50"><text:p>`+big+`</text:p></table:table-cell>`, 10)+
		`</table:table-row></table:table></office:spreadsheet>`)
	// pptx: the same slide listed 40 times, with its notes listed 40 times
	a := `xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"`
	var ids, notes strings.Builder
	for i := 0; i < 40; i++ {
		fmt.Fprintf(&ids, `<p:sldId id="%d" r:id="rId1"/>`, 256+i)
		fmt.Fprintf(&notes, `<Relationship Id="rId%d" Target="../notesSlides/notesSlide1.xml"/>`, i)
	}
	pptx := filepath.Join(dir, "a.pptx")
	writeZip(t, pptx, map[string]string{
		"ppt/presentation.xml": `<p:presentation ` + a + ` xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><p:sldIdLst>` +
			ids.String() + `</p:sldIdLst></p:presentation>`,
		"ppt/_rels/presentation.xml.rels":  `<Relationships><Relationship Id="rId1" Target="slides/slide1.xml"/></Relationships>`,
		"ppt/slides/slide1.xml":            `<p:sld ` + a + `><a:p><a:r><a:t>` + big + `</a:t></a:r></a:p></p:sld>`,
		"ppt/slides/_rels/slide1.xml.rels": `<Relationships>` + notes.String() + `</Relationships>`,
		"ppt/notesSlides/notesSlide1.xml":  `<p:notes ` + a + `><a:p><a:r><a:t>` + big + `</a:t></a:r></a:p></p:notes>`,
	})
	// docx: a long document (no expansion, but the same limit applies)
	docx := filepath.Join(dir, "a.docx")
	writeZip(t, docx, map[string]string{
		"word/document.xml": `<w:document ` + wNS + `><w:body>` + strings.Repeat(`<w:p><w:r><w:t>`+big[:4096]+`</w:t></w:r></w:p>`, 64) + `</w:body></w:document>`,
	})
	for _, c := range []struct{ path, kind string }{{xlsx, "xlsx"}, {ods, "ods"}, {pptx, "pptx"}, {docx, "docx"}} {
		var segs []Segment
		var err error
		alloc := allocated(func() { segs, err = extractOffice(context.Background(), c.path, c.kind) })
		if err != nil {
			t.Errorf("%s: %v", c.kind, err)
			continue
		}
		if n := rawLen(segs); n > 8*MaxExtractText || n < MaxExtractText {
			t.Errorf("%s: %d bytes of text gathered, want between %d and %d", c.kind, n, MaxExtractText, 8*MaxExtractText)
		}
		if alloc > 64<<20 {
			t.Errorf("%s: %d MB allocated", c.kind, alloc>>20)
		}
		if !strings.Contains(segs[0].Text, "shared text shared text") {
			t.Errorf("%s: the start of the text is lost", c.kind)
		}
		// what the index keeps is unchanged: the first MaxExtractText bytes
		if x, err := extractWith(context.Background(), c.path, nil, nil); err != nil || x.Len() > MaxExtractText+64 {
			t.Errorf("%s: kept %d bytes (%v)", c.kind, x.Len(), err)
		}
	}
}
