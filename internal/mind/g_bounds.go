package mind

// Bounded extraction (WP G, AD-6): besides the time limit, the work of one
// extraction is bounded in memory. Archives (docx/xlsx/pptx/odt…) are checked
// before anything is decompressed: the XML parts together may expand to at
// most MaxDecompressed bytes (archive/zip enforces the declared sizes while
// reading), and a PDF may inflate at most MaxDecompressed bytes over all its
// streams. At most maxGoExtractors pure-Go extractions run at once, also
// counting ones that were abandoned at their timeout and have not stopped
// yet, so timed-out work cannot pile up.
//
// What an extractor builds from that input is bounded too, because a small
// file can multiply its text or its bookkeeping without expanding much: one
// shared string in thousands of spreadsheet cells, a cell repeated 50 times,
// a sheet, slide or PDF content stream listed thousands of times, one array
// shared by thousands of PDF pages, a CMap line that stands for 65 536
// entries, an object stream header that claims millions of objects. Every
// extraction gathers at most extractTextFactor times MaxExtractText bytes of
// text (textBudget) and then stops reading; parts listed again are read
// once; the limits below cap what is kept per page, object stream, CMap and
// workbook; and long lists in the input are read one entry at a time, never
// collected in full first.

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Extraction memory limits (variables so tests can lower them).
var (
	MaxDecompressed  int64 = 256 << 20 // bytes one file may expand to
	maxZipEntries          = 20000
	maxInflateStream       = 64 << 20 // one PDF stream
	maxGoExtractors        = 2
	maxCMapBytes           = 64 << 20 // ToUnicode maps of one PDF (keys, values and cmapEntryCost per entry or line read)
	maxCMapFontBytes       = 8 << 20  // one ToUnicode map: more than a full 65 536-code font needs, so one map cannot starve the others
	maxObjStmEntries       = 1 << 16  // objects read from one object stream (writers put about 100-200 in one)
	maxObjStmTotal         = 1 << 20  // objects read from all object streams of one PDF
	maxPageContents        = 4096     // content streams of one PDF page
	maxPageFonts           = 4096     // font entries read from one page's resources
	maxPageKids            = 1 << 16  // entries read from one /Kids array of the page tree
	maxSharedStrings       = 1 << 21  // shared strings kept from one workbook
)

// cmapEntryCost is roughly what one map entry costs beyond its key and value
// (measured: a Go map of short strings keeps about 90 bytes per entry).
const cmapEntryCost = 96

// extractTextFactor: an extraction stops gathering text at this many times
// MaxExtractText. normalizeSegments keeps MaxExtractText bytes after it has
// collapsed white space, so the margin leaves what it keeps unchanged.
const extractTextFactor = 4

// textBudget is the text one extraction may still gather.
type textBudget struct{ left int }

func newTextBudget() *textBudget { return &textBudget{left: extractTextFactor * MaxExtractText} }

// fit counts n more bytes and returns how many of them fit. The caller
// keeps that many; once fewer than n fit, the budget is spent.
func (b *textBudget) fit(n int) int {
	k := max(min(n, b.left), 0)
	b.left -= k
	return k
}

// full reports whether nothing more fits.
func (b *textBudget) full() bool { return b.left <= 0 }

// room is how many bytes still fit.
func (b *textBudget) room() int { return max(b.left, 0) }

// goExtractSlots bounds the pure-Go extractions that run at once.
var goExtractSlots = make(chan struct{}, maxGoExtractors)

// errExpandsTooMuch: an archive or PDF would expand beyond MaxDecompressed.
var errExpandsTooMuch = errors.New("the file expands too much to be read safely")

// zipWithinCaps checks an archive's directory before anything is read.
func zipWithinCaps(zr *zip.Reader) error {
	if len(zr.File) > maxZipEntries {
		return fmt.Errorf("the archive has more than %d entries", maxZipEntries)
	}
	var total uint64
	for _, f := range zr.File {
		n := strings.ToLower(f.Name)
		if !strings.HasSuffix(n, ".xml") && !strings.HasSuffix(n, ".rels") {
			continue // media and other parts are never decompressed
		}
		total += f.UncompressedSize64
		if total > uint64(MaxDecompressed) {
			return errExpandsTooMuch
		}
	}
	return nil
}

// inflateBudget inflates one PDF stream within what is left of the
// document's budget.
func (d *pdfDoc) inflateBudget(b []byte) ([]byte, error) {
	left := MaxDecompressed - d.inflated
	if left <= 0 {
		return nil, errExpandsTooMuch
	}
	out, err := inflateLimit(b, min(int64(maxInflateStream), left))
	d.inflated += int64(len(out))
	return out, err
}

// inflateLimit decodes zlib data (tolerating truncated streams and raw
// deflate) up to limit bytes.
func inflateLimit(b []byte, limit int64) ([]byte, error) {
	r, err := zlib.NewReader(bytes.NewReader(b))
	if err != nil {
		fr := flate.NewReader(bytes.NewReader(b))
		return io.ReadAll(io.LimitReader(fr, limit))
	}
	out, err := io.ReadAll(io.LimitReader(r, limit))
	if err != nil && len(out) > 0 {
		return out, nil
	}
	return out, err
}
