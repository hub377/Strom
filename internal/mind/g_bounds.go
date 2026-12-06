package mind

// Bounded extraction (WP G, AD-6): besides the time limit, the work of one
// extraction is bounded in memory. Archives (docx/xlsx/pptx/odt…) are checked
// before anything is decompressed: the XML parts together may expand to at
// most MaxDecompressed bytes (archive/zip enforces the declared sizes while
// reading), and a PDF may inflate at most MaxDecompressed bytes over all its
// streams. At most maxGoExtractors pure-Go extractions run at once, also
// counting ones that were abandoned at their timeout and have not stopped
// yet, so timed-out work cannot pile up.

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
)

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
