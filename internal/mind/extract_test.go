package mind

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// ------------------------------------------------------------- fixtures

func writeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range sortedKeys(files) {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(files[n]))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

const wNS = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"`

func docxFixture(t *testing.T, path string) {
	writeZip(t, path, map[string]string{
		"[Content_Types].xml": `<Types/>`,
		"word/document.xml": `<?xml version="1.0" encoding="UTF-8"?><w:document ` + wNS + `><w:body>
<w:p><w:r><w:t>Intro paragraph about payroll.</w:t></w:r></w:p>
<w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>Go-live</w:t></w:r></w:p>
<w:p><w:r><w:t xml:space="preserve">The go-live with </w:t></w:r><w:r><w:t>Examplecorp is 1 March 2027.</w:t></w:r></w:p>
<w:p><w:pPr><w:pStyle w:val="berschrift2"/></w:pPr><w:r><w:t>Risiken</w:t></w:r></w:p>
<w:p><w:r><w:t>Parallel run in February.</w:t><w:tab/><w:t>Tab here</w:t></w:r></w:p>
<w:tbl><w:tr><w:tc><w:p><w:r><w:t>Cell A</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>Cell B</w:t></w:r></w:p></w:tc></w:tr></w:tbl>
</w:body></w:document>`,
		"word/header1.xml": `<w:hdr ` + wNS + `><w:p><w:r><w:t>Confidential header</w:t></w:r></w:p></w:hdr>`,
		"word/footer1.xml": `<w:ftr ` + wNS + `><w:p><w:r><w:t>Page footer text</w:t></w:r></w:p></w:ftr>`,
	})
}

func xlsxFixture(t *testing.T, path string) {
	writeZip(t, path, map[string]string{
		"xl/workbook.xml": `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>
<sheet name="Budget" sheetId="1" r:id="rId1"/><sheet name="Plan 2027" sheetId="2" r:id="rId2"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Type="worksheet" Target="/xl/worksheets/sheet2.xml"/></Relationships>`,
		"xl/sharedStrings.xml": `<sst><si><t>Item</t></si><si><t>Amount</t></si><si><r><t>Licen</t></r><r><t>ses</t></r></si></sst>`,
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData>
<row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c></row>
<row r="2"><c r="A2" t="s"><v>2</v></c><c r="B2"><v>12500</v></c></row>
<row r="3"><c r="A3" t="inlineStr"><is><t>Consulting</t></is></c><c r="B3" t="b"><v>1</v></c></row>
</sheetData></worksheet>`,
		"xl/worksheets/sheet2.xml": `<worksheet><sheetData><row r="1"><c t="inlineStr"><is><t>Go-live March</t></is></c></row></sheetData></worksheet>`,
	})
}

func pptxFixture(t *testing.T, path string) {
	a := `xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"`
	writeZip(t, path, map[string]string{
		"ppt/presentation.xml": `<p:presentation ` + a + ` xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><p:sldIdLst>
<p:sldId id="256" r:id="rId3"/><p:sldId id="257" r:id="rId2"/></p:sldIdLst></p:presentation>`,
		"ppt/_rels/presentation.xml.rels":  `<Relationships><Relationship Id="rId2" Target="slides/slide1.xml"/><Relationship Id="rId3" Target="slides/slide2.xml"/></Relationships>`,
		"ppt/slides/slide1.xml":            `<p:sld ` + a + `><a:p><a:r><a:t>Second slide title</a:t></a:r></a:p></p:sld>`,
		"ppt/slides/slide2.xml":            `<p:sld ` + a + `><a:p><a:r><a:t>Kickoff agenda</a:t></a:r></a:p><a:p><a:r><a:t>Budget review</a:t></a:r></a:p></p:sld>`,
		"ppt/slides/_rels/slide2.xml.rels": `<Relationships><Relationship Id="rId1" Target="../notesSlides/notesSlide1.xml"/></Relationships>`,
		"ppt/notesSlides/notesSlide1.xml":  `<p:notes ` + a + `><a:p><a:r><a:t>Speaker note about risks</a:t></a:r></a:p></p:notes>`,
	})
}

const odfNS = `xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"`

func odfFixture(t *testing.T, path, body string) {
	writeZip(t, path, map[string]string{
		"mimetype":    "application/vnd.oasis.opendocument",
		"content.xml": `<?xml version="1.0"?><office:document-content ` + odfNS + `><office:body>` + body + `</office:body></office:document-content>`,
	})
}

// pdfFixture writes a minimal PDF: the catalog, a page tree with two pages
// whose content streams are FlateDecode-compressed, a WinAnsi font and a
// font with a ToUnicode CMap (2-byte codes).
func pdfFixture(t *testing.T, path string) {
	t.Helper()
	flate := func(s string) []byte {
		var b bytes.Buffer
		w := zlib.NewWriter(&b)
		w.Write([]byte(s))
		w.Close()
		return b.Bytes()
	}
	page1 := "BT /F1 12 Tf 72 720 Td (Payroll go-live agreement) Tj 0 -14 Td [(Examplecorp )-250(agreed on 1 March 2027.)] TJ T* (Caf\\351 \\(Prague\\)) Tj ET"
	page2 := "BT /F2 11 Tf 72 700 Td <00010002000300030005> Tj ET\nBT /F1 11 Tf 1 0 0 1 72 680 Tm (Second page text) Tj ET"
	cmap := "/CIDInit /ProcSet findresource begin 12 dict begin begincmap\n1 begincodespacerange <0000> <FFFF> endcodespacerange\n" +
		"3 beginbfchar <0001> <0048> <0002> <0065> <0005> <006F> endbfchar\n1 beginbfrange <0003> <0004> <006C> endbfrange\nendcmap end end"
	var objs [][]byte
	add := func(s string) { objs = append(objs, []byte(s)) }
	stream := func(dict string, data []byte) {
		objs = append(objs, append(append([]byte(fmt.Sprintf("<< %s /Length %d >>\nstream\n", dict, len(data))), data...), []byte("\nendstream")...))
	}
	add("<< /Type /Catalog /Pages 2 0 R >>")                                                                // 1
	add("<< /Type /Pages /Kids [3 0 R 6 0 R] /Count 2 /Resources << /Font << /F1 5 0 R /F2 7 0 R >> >> >>") // 2
	add("<< /Type /Page /Parent 2 0 R /Contents 4 0 R >>")                                                  // 3 (inherits resources)
	stream("/Filter /FlateDecode", flate(page1))                                                            // 4
	add("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")                // 5
	add("<< /Type /Page /Parent 2 0 R /Contents [8 0 R] >>")                                                // 6
	add("<< /Type /Font /Subtype /Type0 /BaseFont /X /Encoding /Identity-H /ToUnicode 9 0 R >>")            // 7
	stream("/Filter [/FlateDecode]", flate(page2))                                                          // 8
	stream("/Filter /FlateDecode", flate(cmap))                                                             // 9
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	for i, o := range objs {
		fmt.Fprintf(&b, "%d 0 obj\n", i+1)
		b.Write(o)
		b.WriteString("\nendobj\n")
	}
	b.WriteString("trailer\n<< /Root 1 0 R /Size 10 >>\n%%EOF\n")
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func extractT(t *testing.T, path string) Extracted {
	t.Helper()
	x, err := extractWith(context.Background(), path, nil, nil)
	if err != nil {
		t.Fatalf("%s: %v", filepath.Base(path), err)
	}
	return x
}

func segText(x Extracted) string {
	var parts []string
	for _, s := range x.Segments {
		parts = append(parts, "["+s.Loc+"] "+s.Text)
	}
	return strings.Join(parts, "\n")
}

func mustContain(t *testing.T, what, s string, subs ...string) {
	t.Helper()
	for _, x := range subs {
		if !strings.Contains(s, x) {
			t.Errorf("%s: missing %q in:\n%s", what, x, s)
		}
	}
}

// ------------------------------------------------------------- tests

func TestExtractPlainFormats(t *testing.T) {
	dir := t.TempDir()
	w := func(n, s string) string {
		p := filepath.Join(dir, n)
		os.WriteFile(p, []byte(s), 0o644)
		return p
	}
	x := extractT(t, w("a.txt", "Hello\n\n\n  world   again\r\n"))
	if len(x.Segments) != 1 || x.Segments[0].Text != "Hello\n\nworld again" || x.Method != "go" {
		t.Errorf("txt = %q", segText(x))
	}
	x = extractT(t, w("n.md", "Intro\n# Budget 2027\nNumbers\n```\n# not a heading\n```\n## Risks ##\nMany"))
	if len(x.Segments) != 3 || x.Segments[1].Loc != "heading:Budget 2027" || x.Segments[2].Loc != "heading:Risks" ||
		!strings.Contains(x.Segments[1].Text, "# not a heading") {
		t.Errorf("md = %s", segText(x))
	}
	x = extractT(t, w("p.html", `<html><head><title>T</title><style>p{}</style></head><body><p>Hi &amp; bye</p><script>var x</script><h2>Contract terms</h2><p>Pay in 30 days</p></body></html>`))
	if s := segText(x); !strings.Contains(s, "Hi & bye") || strings.Contains(s, "var x") || strings.Contains(s, "p{}") ||
		x.Segments[len(x.Segments)-1].Loc != "heading:Contract terms" {
		t.Errorf("html = %s", s)
	}
	x = extractT(t, w("d.xml", `<?xml version="1.0"?><r><a>Alpha</a><![CDATA[Beta <x>]]></r>`))
	mustContain(t, "xml", segText(x), "Alpha", "Beta")
	x = extractT(t, w("c.csv", "name;amount\nExamplecorp;100\n"))
	mustContain(t, "csv", segText(x), "Examplecorp;100")
	x = extractT(t, w("j.json", `{"customer":"Examplecorp"}`))
	mustContain(t, "json", segText(x), `"Examplecorp"`)
	// encodings: Windows-1252 and UTF-16 LE with BOM
	x = extractT(t, w("l.txt", "Caf\xe9 \x80 5"))
	mustContain(t, "cp1252", segText(x), "Café € 5")
	x = extractT(t, w("u.txt", "\xff\xfeH\x00i\x00 \x00\x0d\x01"))
	mustContain(t, "utf16", segText(x), "Hi č")
	// rtf
	x = extractT(t, w("r.rtf", `{\rtf1\ansi{\fonttbl{\f0 Helvetica;}}{\colortbl;\red0;}{\*\generator Me;}\f0 Smlouva s \'e8\u345?editelem\par Second {\b bold} line\tab end}`))
	if s := segText(x); !strings.Contains(s, "Smlouva s èředitelem") || !strings.Contains(s, "Second bold line end") || strings.Contains(s, "Helvetica") || strings.Contains(s, "Me;") {
		t.Errorf("rtf = %q", s)
	}
	// binary .txt → failure, not garbage
	if _, err := extractWith(context.Background(), w("bin.txt", "a\x00b\x00c"), nil, nil); err == nil {
		t.Error("binary txt should fail")
	}
	// unsupported
	if _, err := extractWith(context.Background(), w("x.bin", "zz"), nil, nil); !errors.Is(err, ErrNotSupported) {
		t.Errorf("bin: %v", err)
	}
}

func TestExtractEML(t *testing.T) {
	p := filepath.Join(t.TempDir(), "m.eml")
	msg := "From: =?UTF-8?Q?Person_Test=C3=A1k?= <p@example.com>\r\nTo: a@example.com\r\nSubject: =?ISO-8859-2?Q?Smlouva_=E8._5?=\r\n" +
		"Date: Mon, 2 Nov 2026 10:00:00 +0100\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=XX\r\n\r\n" +
		"--XX\r\nContent-Type: multipart/alternative; boundary=YY\r\n\r\n" +
		"--YY\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\nGo-live je 1. b=C5=99ezna.\r\n" +
		"--YY\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<p>HTML version</p>\r\n--YY--\r\n" +
		"--XX\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\nUMWZw61sb2hhIHRleHQ=\r\n" +
		"--XX\r\nContent-Type: application/pdf\r\nContent-Disposition: attachment; filename=a.pdf\r\n\r\nPDFDATA\r\n--XX--\r\n"
	os.WriteFile(p, []byte(msg), 0o644)
	s := segText(extractT(t, p))
	mustContain(t, "eml", s, "Subject: Smlouva č. 5", "From: Person Testák", "Go-live je 1. března.", "Příloha text")
	if strings.Contains(s, "HTML version") || strings.Contains(s, "PDFDATA") {
		t.Errorf("eml must prefer text/plain and skip attachments: %s", s)
	}
}

func TestExtractOffice(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.docx")
	docxFixture(t, p)
	x := extractT(t, p)
	s := segText(x)
	mustContain(t, "docx", s, "Intro paragraph", "[heading:Go-live] Go-live", "The go-live with Examplecorp is 1 March 2027.",
		"[heading:Risiken]", "Parallel run in February. Tab here", "Cell A\nCell B", "Confidential header", "Page footer text")
	if x.Segments[0].Loc != "" {
		t.Errorf("first docx segment loc %q", x.Segments[0].Loc)
	}

	p = filepath.Join(dir, "b.xlsx")
	xlsxFixture(t, p)
	x = extractT(t, p)
	if len(x.Segments) != 2 || x.Segments[0].Loc != "sheet:Budget" || x.Segments[1].Loc != "sheet:Plan 2027" {
		t.Fatalf("xlsx = %s", segText(x))
	}
	mustContain(t, "xlsx", x.Segments[0].Text, "Item Amount", "Licenses 12500", "Consulting TRUE")
	mustContain(t, "xlsx", x.Segments[1].Text, "Go-live March")

	p = filepath.Join(dir, "c.pptx")
	pptxFixture(t, p)
	x = extractT(t, p)
	if len(x.Segments) != 2 || x.Segments[0].Loc != "slide:1" || !strings.Contains(x.Segments[0].Text, "Kickoff agenda") ||
		!strings.Contains(x.Segments[0].Text, "Speaker note about risks") || !strings.Contains(x.Segments[1].Text, "Second slide title") {
		t.Errorf("pptx (presentation order + notes) = %s", segText(x))
	}

	p = filepath.Join(dir, "d.odt")
	odfFixture(t, p, `<office:text><text:p>Opening <text:span>words</text:span><text:s text:c="2"/>here</text:p>
<text:h text:outline-level="1">Terms</text:h><text:p>Payment in<text:tab/>30 days<text:note-citation>1</text:note-citation></text:p></office:text>`)
	x = extractT(t, p)
	if s := segText(x); !strings.Contains(s, "Opening words here") || !strings.Contains(s, "[heading:Terms] Terms") || !strings.Contains(s, "Payment in 30 days") || strings.Contains(s, "days1") {
		t.Errorf("odt = %s", s)
	}
	p = filepath.Join(dir, "e.ods")
	odfFixture(t, p, `<office:spreadsheet><table:table table:name="Costs"><table:table-row><table:table-cell><text:p>Rent</text:p></table:table-cell>
<table:table-cell table:number-columns-repeated="2"><text:p>900</text:p></table:table-cell></table:table-row></table:table>
<table:table table:name="Other"><table:table-row><table:table-cell><text:p>Misc</text:p></table:table-cell></table:table-row></table:table></office:spreadsheet>`)
	x = extractT(t, p)
	if len(x.Segments) != 2 || x.Segments[0].Loc != "sheet:Costs" || x.Segments[0].Text != "Rent 900 900" || x.Segments[1].Loc != "sheet:Other" {
		t.Errorf("ods = %s", segText(x))
	}
	p = filepath.Join(dir, "f.odp")
	odfFixture(t, p, `<office:presentation><draw:page draw:name="p1"><draw:frame><draw:text-box><text:p>First slide</text:p></draw:text-box></draw:frame></draw:page>
<draw:page draw:name="p2"><draw:frame><draw:text-box><text:p>Second slide</text:p></draw:text-box></draw:frame></draw:page></office:presentation>`)
	x = extractT(t, p)
	if len(x.Segments) != 2 || x.Segments[1].Loc != "slide:2" || x.Segments[1].Text != "Second slide" {
		t.Errorf("odp = %s", segText(x))
	}
	// broken zip → error with a reason
	bad := filepath.Join(dir, "broken.docx")
	os.WriteFile(bad, []byte("PK\x03\x04 not really"), 0o644)
	if _, err := extractWith(context.Background(), bad, nil, nil); err == nil || !strings.Contains(err.Error(), "docx") {
		t.Errorf("broken docx: %v", err)
	}
}

func TestExtractPDF(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.pdf")
	pdfFixture(t, p)
	x := extractT(t, p)
	if len(x.Segments) != 2 || x.Segments[0].Loc != "page:1" || x.Segments[1].Loc != "page:2" {
		t.Fatalf("pdf pages = %s", segText(x))
	}
	mustContain(t, "pdf p1", x.Segments[0].Text, "Payroll go-live agreement", "Examplecorp agreed on 1 March 2027.", "Café (Prague)")
	if !strings.Contains(x.Segments[0].Text, "agreement\nExamplecorp") {
		t.Errorf("Td with a y move must start a new line: %q", x.Segments[0].Text)
	}
	mustContain(t, "pdf p2 (ToUnicode)", x.Segments[1].Text, "Hello", "Second page text")

	// object stream variant: page tree inside /ObjStm, content via direct stream
	var b bytes.Buffer
	o3, o4 := "<< /Type /Pages /Kids [4 0 R] /Count 1 >> ", "<< /Type /Page /Parent 3 0 R /Contents 5 0 R >>"
	hdr := fmt.Sprintf("3 0 4 %d ", len(o3))
	objstm := hdr + o3 + o4
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	zw.Write([]byte(objstm))
	zw.Close()
	content := "BT (Inside object stream) Tj ET"
	b.WriteString("%PDF-1.5\n")
	b.WriteString("1 0 obj\n<< /Type /Catalog /Pages 3 0 R >>\nendobj\n")
	fmt.Fprintf(&b, "2 0 obj\n<< /Type /ObjStm /N 2 /First %d /Filter /FlateDecode /Length %d >>\nstream\n", len(hdr), z.Len())
	b.Write(z.Bytes())
	b.WriteString("\nendstream\nendobj\n")
	fmt.Fprintf(&b, "5 0 obj\n<< /Length %d >>\nstream\n%s\nendstream\nendobj\ntrailer << /Root 1 0 R >>\n", len(content), content)
	segs, err := ExtractPDFBytes(context.Background(), b.Bytes())
	if err != nil || len(segs) != 1 || segs[0].Loc != "page:1" || !strings.Contains(segs[0].Text, "Inside object stream") {
		t.Errorf("objstm pdf = %+v %v", segs, err)
	}
	// not a PDF / no text
	if _, err := ExtractPDFBytes(context.Background(), []byte("hello")); err == nil {
		t.Error("non-PDF must fail")
	}
	if _, err := ExtractPDFBytes(context.Background(), []byte("%PDF-1.4\n1 0 obj << /Type /Catalog >> endobj\n")); err == nil {
		t.Error("PDF without text must fail")
	}
}

// fakeNative is a NativePDF for tests.
type fakeNative struct {
	avail bool
	segs  []Segment
	trunc bool
	err   error
	delay time.Duration
	calls int
}

func (f *fakeNative) Available() bool { return f.avail }
func (f *fakeNative) ExtractPDF(ctx context.Context, path string, max int) ([]Segment, bool, error) {
	f.calls++
	if f.delay > 0 {
		select {
		case <-ctx.Done():
			return nil, false, ctx.Err()
		case <-time.After(f.delay):
		}
	}
	return f.segs, f.trunc, f.err
}

type fakeOS struct{ textutil, spotlight string }

func (f fakeOS) Textutil(context.Context, string) (string, error)  { return f.textutil, nil }
func (f fakeOS) Spotlight(context.Context, string) (string, error) { return f.spotlight, nil }

func TestExtractNativeAndFallbacks(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "c.pdf")
	pdfFixture(t, p)
	n := &fakeNative{avail: true, segs: []Segment{{Loc: "page:1", Text: "Native page one"}}, trunc: true}
	x, err := extractWith(context.Background(), p, n, nil)
	if err != nil || x.Method != "native" || !x.Truncated || x.Segments[0].Text != "Native page one" {
		t.Errorf("native preferred: %+v %v", x, err)
	}
	// native unavailable / error / empty / timeout → Go extractor
	for _, nn := range []*fakeNative{{avail: false}, {avail: true, err: errors.New("boom")}, {avail: true}, {avail: true, delay: time.Second}} {
		old := NativePDFWait
		NativePDFWait = 50 * time.Millisecond
		x, err := extractWith(context.Background(), p, nn, nil)
		NativePDFWait = old
		if err != nil || x.Method != "go" || len(x.Segments) != 2 {
			t.Errorf("fallback to Go (%+v): %+v %v", nn, x, err)
		}
	}
	// OS fallbacks: .doc only via textutil; empty Go result → Spotlight
	doc := filepath.Join(dir, "old.doc")
	os.WriteFile(doc, []byte{0xD0, 0xCF, 0x11, 0xE0}, 0o644)
	if _, err := extractWith(context.Background(), doc, nil, nil); !errors.Is(err, ErrNotSupported) {
		t.Errorf("doc without OS tools: %v", err)
	}
	x, err = extractWith(context.Background(), doc, nil, fakeOS{textutil: "Legacy Word text"})
	if err != nil || x.Method != "textutil" || x.Segments[0].Text != "Legacy Word text" {
		t.Errorf("textutil: %+v %v", x, err)
	}
	scan := filepath.Join(dir, "scan.pdf")
	os.WriteFile(scan, []byte("%PDF-1.4\n1 0 obj << /Type /Catalog >> endobj\n"), 0o644)
	x, err = extractWith(context.Background(), scan, nil, fakeOS{spotlight: "OCR text from Spotlight"})
	if err != nil || x.Method != "mdls" {
		t.Errorf("spotlight: %+v %v", x, err)
	}
	// limits: too big file, text cap
	oldF, oldT := MaxExtractFile, MaxExtractText
	MaxExtractFile, MaxExtractText = 100, 20
	defer func() { MaxExtractFile, MaxExtractText = oldF, oldT }()
	big := filepath.Join(dir, "big.txt")
	os.WriteFile(big, bytes.Repeat([]byte("a"), 200), 0o644)
	if _, err := extractWith(context.Background(), big, nil, nil); err == nil || !strings.Contains(err.Error(), "larger") {
		t.Errorf("size limit: %v", err)
	}
	small := filepath.Join(dir, "s.txt")
	os.WriteFile(small, []byte("word word word word word word word"), 0o644)
	if x, _ := extractWith(context.Background(), small, nil, nil); x.Len() > 20 {
		t.Errorf("text cap: %d", x.Len())
	}
}
