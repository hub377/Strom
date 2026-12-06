package fsapi

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"unicode/utf8"

	"strom/internal/platform"
)

// rawTypes maps lowercase extensions to the Content-Type served by /api/raw.
// Anything else is served as application/octet-stream (never sniffed).
var rawTypes = map[string]string{
	"pdf":  "application/pdf",
	"png":  "image/png",
	"jpg":  "image/jpeg",
	"jpeg": "image/jpeg",
	"gif":  "image/gif",
	"webp": "image/webp",
	"avif": "image/avif",
	"bmp":  "image/bmp",
	"ico":  "image/x-icon",
	"tif":  "image/tiff",
	"tiff": "image/tiff",
	"heic": "image/heic",
	"heif": "image/heif",
	"svg":  "image/svg+xml",
	"mp4":  "video/mp4",
	"m4v":  "video/mp4",
	"mov":  "video/quicktime",
	"webm": "video/webm",
	"m4a":  "audio/mp4",
	"mp3":  "audio/mpeg",
	"wav":  "audio/wav",
	"aac":  "audio/aac",
	"flac": "audio/flac",
	"ogg":  "audio/ogg",
	"oga":  "audio/ogg",
	"opus": "audio/ogg",
	"aif":  "audio/aiff",
	"aiff": "audio/aiff",
	"txt":  "text/plain; charset=utf-8",
	"text": "text/plain; charset=utf-8",
	"log":  "text/plain; charset=utf-8",
	"md":   "text/plain; charset=utf-8",
	"csv":  "text/plain; charset=utf-8",
	"json": "application/json; charset=utf-8",
	"html": "text/html; charset=utf-8",
	"htm":  "text/html; charset=utf-8",
}

// sandboxCSP is applied to every /api/raw response except PDFs (Chromium's
// PDF viewer refuses to run in a CSP sandbox). It keeps a previewed HTML or
// SVG document from running script or reaching the API: the document gets an
// opaque origin and may only load same-origin/data images.
const sandboxCSP = "default-src 'none'; img-src 'self' data:; style-src 'unsafe-inline'; frame-ancestors 'self'; sandbox"

// RawContentType returns the Content-Type /api/raw uses for a file name.
func RawContentType(name string) string {
	if ct, ok := rawTypes[extOf(name)]; ok {
		return ct
	}
	return "application/octet-stream"
}

// openRegular opens p for reading after checking that it (following
// symlinks) is a regular file. Directories, packages, FIFOs, devices and
// sockets are rejected with 400 before opening, so a FIFO cannot block.
func openRegular(p string) (*os.File, os.FileInfo, error) {
	fi, err := os.Stat(p)
	if err != nil {
		return nil, nil, err
	}
	if fi.IsDir() {
		return nil, nil, badRequest("Is a folder: %s", p)
	}
	if !fi.Mode().IsRegular() {
		return nil, nil, badRequest("Not a regular file: %s", p)
	}
	if platform.IsDataless(fi) { // A-01: preview never downloads
		return nil, nil, errCloudOnly
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, nil, err
	}
	fi, err = f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	if !fi.Mode().IsRegular() {
		f.Close()
		return nil, nil, badRequest("Not a regular file: %s", p)
	}
	return f, fi, nil
}

// ---------------------------------------------------------------- raw

func (a *API) raw(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		writeErr(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	p, err := a.queryPath(r)
	if err != nil {
		fail(w, err)
		return
	}
	if a.archRaw(w, r, p) {
		return
	}
	f, fi, err := openRegular(p)
	if err != nil {
		fail(w, err)
		return
	}
	defer f.Close()
	name := fi.Name()
	ct := RawContentType(name)
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("Content-Disposition", "inline; filename*=UTF-8''"+url.PathEscape(name))
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	if ct != "application/pdf" {
		h.Set("Content-Security-Policy", sandboxCSP)
	}
	http.ServeContent(w, r, name, fi.ModTime(), f)
}

// ---------------------------------------------------------------- text

const (
	textDefaultMax = 64 << 10
	textMaxCap     = 1 << 20
	binarySniffLen = 8 << 10
)

type textResp struct {
	Path      string `json:"path"`
	Text      string `json:"text"`
	Truncated bool   `json:"truncated"`
	Binary    bool   `json:"binary"`
	Encoding  string `json:"encoding"`
	// CloudOnly: the file is not downloaded; nothing was read. The UI
	// offers the Download action (POST /api/cloud).
	CloudOnly bool `json:"cloudOnly,omitempty"`
}

func (a *API) text(w http.ResponseWriter, r *http.Request) {
	p, err := a.queryPath(r)
	if err != nil {
		fail(w, err)
		return
	}
	limit := textDefaultMax
	if s := r.URL.Query().Get("max"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n <= 0 {
			fail(w, badRequest("Invalid parameter max"))
			return
		}
		limit = min(n, textMaxCap)
	}
	if a.archText(w, p, limit) {
		return
	}
	if cloudOnlyPath(p) {
		writeJSON(w, http.StatusOK, textResp{Path: p, Encoding: "utf-8", CloudOnly: true})
		return
	}
	f, _, err := openRegular(p)
	if err != nil {
		fail(w, err)
		return
	}
	defer f.Close()
	// Read enough for both the binary sniff window and limit, plus one
	// byte to detect truncation.
	buf := make([]byte, max(limit, binarySniffLen)+1)
	n, err := io.ReadFull(f, buf)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		fail(w, err)
		return
	}
	data := buf[:n]
	resp := textResp{Path: p, Encoding: "utf-8"}
	if looksBinary(data, n == len(buf)) {
		resp.Binary = true
		writeJSON(w, http.StatusOK, resp)
		return
	}
	if len(data) > limit {
		data = trimPartialRune(data[:limit])
		resp.Truncated = true
	}
	resp.Text = string(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	writeJSON(w, http.StatusOK, resp)
}

// looksBinary reports whether the first 8 KiB of data contain a NUL byte or
// invalid UTF-8. more says data continues past what was read, in which case a
// multi-byte rune cut by the sniff window is not counted as invalid.
func looksBinary(data []byte, more bool) bool {
	win := data
	cut := len(data) > binarySniffLen
	if cut {
		win = data[:binarySniffLen]
	}
	if bytes.IndexByte(win, 0) >= 0 {
		return true
	}
	if cut || more {
		win = trimPartialRune(win)
	}
	return !utf8.Valid(win)
}

// trimPartialRune drops an incomplete multi-byte UTF-8 sequence at the end of
// b (at most 3 bytes), so truncation never splits a character.
func trimPartialRune(b []byte) []byte {
	for i := len(b) - 1; i >= 0 && i >= len(b)-utf8.UTFMax; i-- {
		if utf8.RuneStart(b[i]) {
			if !utf8.FullRune(b[i:]) {
				return b[:i]
			}
			return b
		}
	}
	return b
}
