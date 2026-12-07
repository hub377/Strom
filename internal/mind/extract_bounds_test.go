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
