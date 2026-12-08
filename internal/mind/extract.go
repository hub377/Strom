package mind

// Full-text extraction for "Chat with your files" (DESIGN §20.1). Pure Go,
// stdlib only: plain text formats, HTML/XML, RTF, e-mail (.eml), the
// zip+XML office formats (extract_office.go) and a best-effort PDF reader
// (extract_pdf.go). On macOS the native shell's PDFKit bridge is preferred
// for PDFs (NativePDF) and textutil / Spotlight's kMDItemTextContent are
// fallbacks when Go extraction yields nothing (OSText).
//
// Extraction produces Segments: runs of text with a location ("page:4",
// "sheet:Budget", "slide:3", "heading:…", ""). The chunker (passages.go)
// never lets a passage span two segments with different locations.

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

// Extraction limits (§20.1); variables so tests and settings can change them.
var (
	MaxExtractText = 2 << 20  // bytes of text kept per file
	MaxExtractFile = 50 << 20 // larger files are not extracted
	ExtractTimeout = 10 * time.Second
	NativePDFWait  = 20 * time.Second
	MaxNativePages = 2000
)

// Segment is a run of extracted text with one location.
type Segment struct {
	Loc  string `json:"loc"`
	Text string `json:"text"`
}

// Extracted is the result of extracting one file.
type Extracted struct {
	Segments []Segment
	Method   string // go | native | textutil | mdls
	// Truncated: the native bridge returned only part of the document.
	Truncated bool
}

// Len is the number of text bytes.
func (x Extracted) Len() int {
	n := 0
	for _, s := range x.Segments {
		n += len(s.Text)
	}
	return n
}

// ErrNotSupported: the format has no extractor (not a failure).
var ErrNotSupported = errors.New("format not supported")

// NativePDF is the native shell's PDFKit bridge (fsapi implements it).
type NativePDF interface {
	// Available reports whether a shell is registered and polling.
	Available() bool
	// ExtractPDF returns the pages' text as segments ("page:N", or one
	// segment without loc); an empty result or an error makes Mind use the
	// Go extractor. truncated = the shell stopped early (page limit/time);
	// what came back is indexed.
	ExtractPDF(ctx context.Context, path string, maxPages int) (segs []Segment, truncated bool, err error)
}

// OSText provides the macOS command-line fallbacks.
type OSText interface {
	// Textutil converts rtf/doc/docx/odt/webarchive… to plain text.
	Textutil(ctx context.Context, path string) (string, error)
	// Spotlight returns kMDItemTextContent.
	Spotlight(ctx context.Context, path string) (string, error)
}

type execOSText struct{ run runner }

func (x execOSText) Textutil(ctx context.Context, path string) (string, error) {
	b, err := x.run(ctx, "/usr/bin/textutil", "-convert", "txt", "-stdout", "--", path)
	if err != nil && len(b) == 0 {
		return "", err
	}
	return string(b), nil
}

func (x execOSText) Spotlight(ctx context.Context, path string) (string, error) {
	b, err := x.run(ctx, "/usr/bin/mdls", "-raw", "-name", "kMDItemTextContent", "--", path)
	if err != nil && len(b) == 0 {
		return "", err
	}
	s := strings.TrimSpace(string(b))
	if s == "(null)" {
		s = ""
	}
	return s, nil
}

// SetNativePDF installs the PDFKit bridge (nil = none).
func (m *Mind) SetNativePDF(n NativePDF) {
	m.cfgMu.Lock()
	m.nativePDF = n
	m.cfgMu.Unlock()
}

// SetOSText installs the macOS fallbacks (nil = none; default on darwin).
func (m *Mind) SetOSText(o OSText) {
	m.cfgMu.Lock()
	m.osText = o
	m.osTextSet = true
	m.cfgMu.Unlock()
}

func (m *Mind) getExtractors() (NativePDF, OSText) {
	m.cfgMu.RLock()
	defer m.cfgMu.RUnlock()
	if !m.osTextSet && richText {
		return m.nativePDF, execOSText{run: execRunner}
	}
	return m.nativePDF, m.osText
}

// textExts are formats with a Go extractor (§20.1).
var textExts = map[string]string{
	"txt": "text", "text": "text", "md": "md", "markdown": "md", "csv": "text", "tsv": "text", "json": "text",
	"xml": "xml", "html": "html", "htm": "html", "xhtml": "html", "log": "text", "yaml": "text", "yml": "text",
	"ini": "text", "toml": "text", "rtf": "rtf", "eml": "eml",
	"docx": "docx", "docm": "docx", "dotx": "docx", "xlsx": "xlsx", "xlsm": "xlsx", "pptx": "pptx", "pptm": "pptx",
	"odt": "odt", "ods": "ods", "odp": "odp", "pdf": "pdf",
	"msg": "msg", "ics": "ics", "vcf": "vcf", "vtt": "vtt", // local connections (conn_parse.go)
}

// osOnlyExts are extracted only with the macOS fallbacks.
var osOnlyExts = map[string]bool{"doc": true, "rtfd": true, "webarchive": true, "pages": true, "wordml": true}

// PassageExtractable reports whether ext can be indexed for chat.
func PassageExtractable(ext string, osText bool) bool {
	if _, ok := textExts[ext]; ok {
		return true
	}
	return osText && osOnlyExts[ext]
}

// ExtractFile extracts the text of path (Go extractors, native PDF bridge
// and OS fallbacks as configured). It enforces the size, text and time
// limits.
func (m *Mind) ExtractFile(ctx context.Context, path string) (Extracted, error) {
	native, ost := m.getExtractors()
	return extractWith(ctx, path, native, ost)
}

func extractWith(ctx context.Context, path string, native NativePDF, ost OSText) (Extracted, error) {
	ext := extOf(path)
	kind, ok := textExts[ext]
	if !ok && !(ost != nil && osOnlyExts[ext]) {
		return Extracted{}, ErrNotSupported
	}
	// the one read gate: nothing below may read, or ask a tool to read, a
	// cloud-only placeholder or a FIFO/device/socket (AD-6)
	fi, err := checkReadable(path)
	if err != nil {
		var u *UnreadableError
		if fi != nil && fi.IsDir() && errors.As(err, &u) {
			return Extracted{}, ErrNotSupported
		}
		return Extracted{}, err
	}
	if fi.Size() > int64(MaxExtractFile) {
		return Extracted{}, fmt.Errorf("file is larger than %d MB", MaxExtractFile>>20)
	}
	ctx, cancel := context.WithTimeout(ctx, ExtractTimeout+NativePDFWait)
	defer cancel()
	var x Extracted
	var goErr error
	if kind == "pdf" && native != nil && native.Available() {
		nctx, ncancel := context.WithTimeout(ctx, NativePDFWait)
		segs, trunc, err := native.ExtractPDF(nctx, path, MaxNativePages)
		ncancel()
		if err == nil && segsLen(segs) > 0 {
			x = Extracted{Segments: segs, Method: "native", Truncated: trunc}
		}
	}
	if x.Segments == nil && ok {
		gctx, gcancel := context.WithTimeout(ctx, ExtractTimeout)
		x, goErr = runGoExtractor(gctx, path, kind)
		gcancel()
		x.Method = "go"
	}
	if segsLen(x.Segments) == 0 && ost != nil {
		switch ext {
		case "rtf", "doc", "docx", "odt", "rtfd", "webarchive", "wordml", "html", "htm", "pages":
			if s, err := ost.Textutil(ctx, path); err == nil && strings.TrimSpace(s) != "" {
				x = Extracted{Segments: []Segment{{Text: s}}, Method: "textutil"}
			}
		}
		if segsLen(x.Segments) == 0 {
			if s, err := ost.Spotlight(ctx, path); err == nil && strings.TrimSpace(s) != "" {
				x = Extracted{Segments: []Segment{{Text: s}}, Method: "mdls"}
			}
		}
	}
	x.Segments = normalizeSegments(x.Segments, MaxExtractText)
	if len(x.Segments) == 0 {
		if goErr != nil {
			return x, goErr
		}
		if ctx.Err() != nil {
			return x, errors.New("extraction timed out")
		}
		return x, errors.New("no text found")
	}
	return x, nil
}

func segsLen(s []Segment) int {
	n := 0
	for _, x := range s {
		n += len(strings.TrimSpace(x.Text))
	}
	return n
}

// runGoExtractor runs the pure-Go extractor for kind in a goroutine so a
// pathological file cannot exceed the timeout (the goroutine's result is
// dropped then).
func runGoExtractor(ctx context.Context, path, kind string) (Extracted, error) {
	type res struct {
		segs []Segment
		err  error
	}
	ch := make(chan res, 1)
	select { // a free extractor slot (WP G: timed-out work cannot pile up)
	case goExtractSlots <- struct{}{}:
	case <-ctx.Done():
		return Extracted{}, errors.New("extraction timed out")
	}
	go func() {
		defer func() { <-goExtractSlots }()
		defer func() {
			if r := recover(); r != nil {
				ch <- res{err: fmt.Errorf("extractor failed: %v", r)}
			}
		}()
		segs, err := extractKind(ctx, path, kind)
		ch <- res{segs, err}
	}()
	select {
	case r := <-ch:
		return Extracted{Segments: r.segs}, r.err
	case <-ctx.Done():
		return Extracted{}, errors.New("extraction timed out")
	}
}

func extractKind(ctx context.Context, path, kind string) ([]Segment, error) {
	switch kind {
	case "docx", "xlsx", "pptx", "odt", "ods", "odp":
		return extractOffice(ctx, path, kind)
	case "pdf":
		b, err := readLimited(path, MaxExtractFile)
		if err != nil {
			return nil, err
		}
		return ExtractPDFBytes(ctx, b)
	case "eml":
		b, err := readLimited(path, MaxExtractFile)
		if err != nil {
			return nil, err
		}
		return extractEML(b)
	case "msg", "ics", "vcf", "vtt":
		return extractConn(path, kind)
	}
	b, err := readLimited(path, min(MaxExtractFile, 4*MaxExtractText))
	if err != nil {
		return nil, err
	}
	switch kind {
	case "rtf":
		return []Segment{{Text: RTFText(b)}}, nil
	case "html":
		return htmlSegments(decodeText(b)), nil
	case "xml":
		return []Segment{{Text: stripXML(decodeText(b))}}, nil
	case "md":
		return markdownSegments(decodeText(b)), nil
	}
	s := decodeText(b)
	if strings.IndexByte(s, 0) >= 0 {
		return nil, errors.New("binary content")
	}
	return []Segment{{Text: s}}, nil
}

func readLimited(path string, max int) ([]byte, error) {
	if _, err := checkReadable(path); err != nil {
		return nil, err
	}
	f, err := openRegular(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, int64(max)))
}

// ------------------------------------------------------------- encodings

// decodeText turns bytes of unknown encoding into UTF-8: BOMs (UTF-8,
// UTF-16 LE/BE), valid UTF-8, else Windows-1252.
func decodeText(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}):
		return string(b[3:])
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}):
		return decodeUTF16(b[2:], false)
	case bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
		return decodeUTF16(b[2:], true)
	}
	if utf8.Valid(b) {
		return string(b)
	}
	// a rune cut at the end of a limited read
	for i := 1; i <= 3 && i < len(b); i++ {
		if utf8.Valid(b[:len(b)-i]) {
			return string(b[:len(b)-i])
		}
	}
	return decodeCP1252(b)
}

func decodeUTF16(b []byte, be bool) string {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		if be {
			u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
		} else {
			u = append(u, uint16(b[i+1])<<8|uint16(b[i]))
		}
	}
	return string(utf16.Decode(u))
}

// cp1252 maps 0x80–0x9F (the rest equals Latin-1).
var cp1252 = [32]rune{0x20AC, 0xFFFD, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021, 0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0xFFFD, 0x017D, 0xFFFD,
	0xFFFD, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014, 0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0xFFFD, 0x017E, 0x0178}

func cp1252Rune(c byte) rune {
	if c >= 0x80 && c < 0xA0 {
		return cp1252[c-0x80]
	}
	return rune(c)
}

func decodeCP1252(b []byte) string {
	var sb strings.Builder
	sb.Grow(len(b))
	for _, c := range b {
		sb.WriteRune(cp1252Rune(c))
	}
	return sb.String()
}

// iso88592 maps 0xA0–0xFF of ISO-8859-2 (Central European; Czech mail).
var iso88592 = []rune(" Ą˘Ł¤ĽŚ§¨ŠŞŤŹ­ŽŻ°ą˛ł´ľśˇ¸šşťź˝žżŔÁÂĂÄĹĆÇČÉĘËĚÍÎĎĐŃŇÓÔŐÖ×ŘŮÚŰÜÝŢßŕáâăäĺćçčéęëěíîďđńňóôőö÷řůúűüýţ˙")

// decodeCharset converts b from a MIME charset to UTF-8 (unknown charsets:
// UTF-8 if valid, else Windows-1252).
func decodeCharset(b []byte, charset string) string {
	switch strings.ToLower(strings.TrimSpace(charset)) {
	case "", "utf-8", "utf8", "us-ascii", "ascii":
		return decodeText(b)
	case "iso-8859-1", "latin1", "windows-1252", "cp1252", "iso-8859-15":
		return decodeCP1252(b)
	case "iso-8859-2", "latin2":
		var sb strings.Builder
		for _, c := range b {
			if c >= 0xA0 {
				sb.WriteRune(iso88592[c-0xA0])
			} else {
				sb.WriteByte(c)
			}
		}
		return sb.String()
	case "utf-16", "utf-16le":
		return decodeUTF16(b, false)
	case "utf-16be":
		return decodeUTF16(b, true)
	}
	return decodeText(b)
}

func charsetReader(charset string, input io.Reader) (io.Reader, error) {
	b, err := io.ReadAll(io.LimitReader(input, 1<<20))
	if err != nil {
		return nil, err
	}
	return strings.NewReader(decodeCharset(b, charset)), nil
}

// ------------------------------------------------------------- HTML / XML / markdown

var (
	htmlDropRe    = regexp.MustCompile(`(?is)<(script|style|head|noscript|template)\b.*?</(script|style|head|noscript|template)\s*>|<!--.*?-->`)
	htmlHeadingRe = regexp.MustCompile(`(?is)<h([1-6])\b[^>]*>(.*?)</h[1-6]\s*>`)
	htmlBlockRe   = regexp.MustCompile(`(?i)<\s*(br|/p|/div|/li|/tr|/h[1-6]|/table|/ul|/ol|/blockquote|/pre|/section|/article|hr)\b[^>]*>`)
	htmlCellRe    = regexp.MustCompile(`(?i)<\s*/t[dh]\s*>`)
	anyTagRe      = regexp.MustCompile(`(?s)<[^>]*>`)
	cdataRe       = regexp.MustCompile(`(?s)<!\[CDATA\[(.*?)\]\]>`)
)

func htmlToText(s string) string {
	s = htmlBlockRe.ReplaceAllString(s, "\n")
	s = htmlCellRe.ReplaceAllString(s, "\t")
	s = anyTagRe.ReplaceAllString(s, "")
	return html.UnescapeString(s)
}

// htmlSegments splits an HTML page at its headings.
func htmlSegments(s string) []Segment {
	s = htmlDropRe.ReplaceAllString(s, " ")
	var out []Segment
	loc := ""
	last := 0
	for _, m := range htmlHeadingRe.FindAllStringSubmatchIndex(s, -1) {
		if t := htmlToText(s[last:m[0]]); strings.TrimSpace(t) != "" {
			out = append(out, Segment{Loc: loc, Text: t})
		}
		h := collapseSpace(htmlToText(s[m[4]:m[5]]))
		if h != "" {
			loc = headingLoc(h)
			out = append(out, Segment{Loc: loc, Text: h})
		}
		last = m[1]
	}
	if t := htmlToText(s[last:]); strings.TrimSpace(t) != "" {
		out = append(out, Segment{Loc: loc, Text: t})
	}
	return out
}

func stripXML(s string) string {
	s = cdataRe.ReplaceAllString(s, " $1 ")
	s = htmlDropRe.ReplaceAllString(s, " ")
	s = anyTagRe.ReplaceAllString(s, " ")
	return html.UnescapeString(s)
}

var mdHeadingRe = regexp.MustCompile(`^#{1,6}\s+(.+?)\s*#*\s*$`)

// markdownSegments splits markdown at ATX headings ("# Title"), outside
// fenced code blocks.
func markdownSegments(s string) []Segment {
	var out []Segment
	loc := ""
	var cur strings.Builder
	flush := func() {
		if strings.TrimSpace(cur.String()) != "" {
			out = append(out, Segment{Loc: loc, Text: cur.String()})
		}
		cur.Reset()
	}
	fence := false
	for _, line := range strings.Split(s, "\n") {
		t := strings.TrimRight(line, "\r")
		if strings.HasPrefix(strings.TrimSpace(t), "```") {
			fence = !fence
		}
		if !fence {
			if m := mdHeadingRe.FindStringSubmatch(t); m != nil {
				flush()
				loc = headingLoc(m[1])
				cur.WriteString(m[1])
				cur.WriteString("\n")
				continue
			}
		}
		cur.WriteString(t)
		cur.WriteString("\n")
	}
	flush()
	return out
}

func headingLoc(h string) string {
	h = collapseSpace(h)
	if r := []rune(h); len(r) > 80 {
		h = string(r[:80])
	}
	if h == "" {
		return ""
	}
	return "heading:" + h
}

func collapseSpace(s string) string { return strings.Join(strings.Fields(s), " ") }

// ------------------------------------------------------------- RTF

// rtfSkipDest are destinations whose content is not document text.
var rtfSkipDest = map[string]bool{"fonttbl": true, "colortbl": true, "stylesheet": true, "info": true, "pict": true,
	"object": true, "header": false, "footer": false, "themedata": true, "colorschememapping": true, "latentstyles": true,
	"datastore": true, "xmlnstbl": true, "listtable": true, "listoverridetable": true, "rsidtbl": true, "generator": true,
	"filetbl": true, "revtbl": true, "fldinst": true, "bkmkstart": true, "bkmkend": true, "pgdsctbl": true}

// RTFText strips RTF control words and groups, keeping the text
// (\'hh as Windows-1252, \uN with its fallback skipped).
func RTFText(b []byte) string {
	var out strings.Builder
	type state struct {
		skip bool
		uc   int
	}
	stack := []state{{uc: 1}}
	cur := &stack[0]
	skipChars := 0
	n := len(b)
	for i := 0; i < n; i++ {
		c := b[i]
		switch c {
		case '{':
			stack = append(stack, *cur)
			cur = &stack[len(stack)-1]
			// {\*\dest …} — ignorable destination
			if i+2 < n && b[i+1] == '\\' && b[i+2] == '*' {
				cur.skip = true
			}
			continue
		case '}':
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
				cur = &stack[len(stack)-1]
			}
			continue
		case '\r', '\n':
			continue
		case '\\':
			if i+1 >= n {
				continue
			}
			d := b[i+1]
			switch {
			case d == '\\' || d == '{' || d == '}':
				i++
				if !cur.skip && !consume(&skipChars) {
					out.WriteByte(d)
				}
				continue
			case d == '\'':
				if i+3 < n {
					v, err := strconv.ParseUint(string(b[i+2:i+4]), 16, 8)
					i += 3
					if err == nil && !cur.skip && !consume(&skipChars) {
						out.WriteRune(cp1252Rune(byte(v)))
					}
				}
				continue
			case d == '~':
				i++
				if !cur.skip {
					out.WriteByte(' ')
				}
				continue
			case d == '-' || d == '_':
				i++
				continue
			case d == '*':
				i++
				cur.skip = true
				continue
			case d == '\n' || d == '\r':
				i++
				if !cur.skip {
					out.WriteByte('\n')
				}
				continue
			}
			// control word
			j := i + 1
			for j < n && (b[j] >= 'a' && b[j] <= 'z' || b[j] >= 'A' && b[j] <= 'Z') {
				j++
			}
			word := string(b[i+1 : j])
			k := j
			if k < n && (b[k] == '-' || b[k] >= '0' && b[k] <= '9') {
				k++
				for k < n && b[k] >= '0' && b[k] <= '9' {
					k++
				}
			}
			param := string(b[j:k])
			if k < n && b[k] == ' ' {
				k++
			}
			i = k - 1
			if word == "" {
				continue
			}
			if rtfSkipDest[word] {
				cur.skip = true
				continue
			}
			if cur.skip {
				continue
			}
			switch word {
			case "par", "line", "sect", "page", "row":
				out.WriteByte('\n')
			case "tab", "cell":
				out.WriteByte('\t')
			case "emdash":
				out.WriteRune('—')
			case "endash":
				out.WriteRune('–')
			case "lquote":
				out.WriteRune('‘')
			case "rquote":
				out.WriteRune('’')
			case "ldblquote":
				out.WriteRune('“')
			case "rdblquote":
				out.WriteRune('”')
			case "bullet":
				out.WriteRune('•')
			case "uc":
				if v, err := strconv.Atoi(param); err == nil {
					cur.uc = v
				}
			case "u":
				if v, err := strconv.Atoi(param); err == nil {
					if v < 0 {
						v += 65536
					}
					out.WriteRune(rune(v))
					skipChars = cur.uc
				}
			}
			continue
		}
		if cur.skip {
			continue
		}
		if consume(&skipChars) {
			continue
		}
		out.WriteByte(c)
	}
	return out.String()
}

func consume(n *int) bool {
	if *n > 0 {
		*n--
		return true
	}
	return false
}

// ------------------------------------------------------------- e-mail

func extractEML(b []byte) ([]Segment, error) {
	msg, err := mail.ReadMessage(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("not an e-mail message: %v", err)
	}
	dec := &mime.WordDecoder{CharsetReader: charsetReader}
	var head strings.Builder
	for _, k := range []string{"Subject", "From", "To", "Cc", "Date"} {
		v := msg.Header.Get(k)
		if v == "" {
			continue
		}
		if d, err := dec.DecodeHeader(v); err == nil {
			v = d
		}
		head.WriteString(k + ": " + v + "\n")
	}
	body := emlBody(textproto(msg.Header), msg.Body, 0)
	return []Segment{{Text: head.String() + "\n" + body}}, nil
}

type headerGetter interface{ Get(string) string }

func textproto(h mail.Header) headerGetter { return h }

// emlBody returns the text of a MIME part: text/plain preferred over
// text/html inside multipart/alternative; attachments skipped.
func emlBody(h headerGetter, r io.Reader, depth int) string {
	ct := h.Get("Content-Type")
	if ct == "" {
		ct = "text/plain"
	}
	mt, params, err := mime.ParseMediaType(ct)
	if err != nil {
		mt, params = "text/plain", map[string]string{}
	}
	if disp := strings.ToLower(h.Get("Content-Disposition")); strings.HasPrefix(disp, "attachment") {
		return ""
	}
	if strings.HasPrefix(mt, "multipart/") && depth < 8 {
		mr := multipart.NewReader(r, params["boundary"])
		var plain, htm, mixed []string
		for {
			p, err := mr.NextRawPart()
			if err != nil {
				break
			}
			t := emlBody(p.Header, p, depth+1)
			pct, _, _ := mime.ParseMediaType(p.Header.Get("Content-Type"))
			switch {
			case strings.TrimSpace(t) == "":
			case mt == "multipart/alternative" && pct == "text/plain":
				plain = append(plain, t)
			case mt == "multipart/alternative" && pct == "text/html":
				htm = append(htm, t)
			default:
				mixed = append(mixed, t)
			}
		}
		if len(plain) > 0 {
			return strings.Join(append(plain, mixed...), "\n\n")
		}
		return strings.Join(append(htm, mixed...), "\n\n")
	}
	if !strings.HasPrefix(mt, "text/") {
		return ""
	}
	var rd io.Reader = r
	switch strings.ToLower(strings.TrimSpace(h.Get("Content-Transfer-Encoding"))) {
	case "quoted-printable":
		rd = quotedprintable.NewReader(r)
	case "base64":
		rd = base64.NewDecoder(base64.StdEncoding, &stripNL{r: r})
	}
	b, _ := io.ReadAll(io.LimitReader(rd, int64(4*MaxExtractText)))
	s := decodeCharset(b, params["charset"])
	if mt == "text/html" {
		s = htmlToText(htmlDropRe.ReplaceAllString(s, " "))
	}
	return s
}

// stripNL drops CR/LF (base64 bodies are wrapped).
type stripNL struct{ r io.Reader }

func (s *stripNL) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	j := 0
	for i := 0; i < n; i++ {
		if p[i] != '\r' && p[i] != '\n' && p[i] != ' ' && p[i] != '\t' {
			p[j] = p[i]
			j++
		}
	}
	if j == 0 && n > 0 && err == nil {
		return s.Read(p)
	}
	return j, err
}

// ------------------------------------------------------------- normalize

// normalizeSegments cleans whitespace (keeping paragraph breaks), drops
// empty segments, merges neighbours with the same loc and caps the total
// at max bytes.
func normalizeSegments(in []Segment, max int) []Segment {
	var out []Segment
	total := 0
	for _, s := range in {
		t := normalizeText(s.Text)
		if t == "" {
			continue
		}
		if total+len(t) > max {
			t = truncateUTF8(t, max-total)
			if t == "" {
				break
			}
		}
		total += len(t)
		if n := len(out); n > 0 && out[n-1].Loc == s.Loc {
			out[n-1].Text += "\n\n" + t
		} else {
			out = append(out, Segment{Loc: s.Loc, Text: t})
		}
		if total >= max {
			break
		}
	}
	return out
}

// normalizeText collapses runs of spaces/tabs inside lines, trims lines,
// and keeps at most one empty line between paragraphs. Control
// characters and invalid UTF-8 are removed.
func normalizeText(s string) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "")
	}
	var b strings.Builder
	b.Grow(len(s))
	blank := 0
	wrote := false
	for _, line := range strings.Split(s, "\n") {
		line = strings.Map(func(r rune) rune {
			switch {
			case r == '\t' || r == ' ' || r == '\r' || r == '\f' || r == '\v':
				return ' '
			case r < 0x20 || r == 0x7f || r == 0xFFFD || r == 0xFEFF:
				return -1
			}
			return r
		}, line)
		line = strings.Join(strings.Fields(line), " ")
		if line == "" {
			blank++
			continue
		}
		if wrote {
			if blank > 0 {
				b.WriteString("\n\n")
			} else {
				b.WriteByte('\n')
			}
		}
		b.WriteString(line)
		wrote = true
		blank = 0
	}
	return b.String()
}

func truncateUTF8(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
