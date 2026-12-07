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
// file can multiply its text without expanding much: one shared string in
// thousands of spreadsheet cells, a cell repeated 50 times, a slide or a
// PDF content stream listed thousands of times, a CMap line that stands for
// 65 536 entries. Every extraction gathers at most extractTextFactor times
// MaxExtractText bytes of text (textBudget) and then stops reading, and the
// ToUnicode maps of one PDF hold at most maxCMapBytes.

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
	maxCMapBytes           = 16 << 20 // ToUnicode map entries of one PDF (keys, values and cmapEntryCost each)
)

// cmapEntryCost is roughly what one map entry costs beyond its key and value.
const cmapEntryCost = 64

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
