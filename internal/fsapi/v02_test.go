package fsapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"
)

func (f *fixture) do(method, path string, q url.Values, hdr map[string]string) *httptest.ResponseRecorder {
	f.t.Helper()
	req := httptest.NewRequest(method, path+"?"+q.Encode(), nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	f.api.ServeHTTP(rec, req)
	return rec
}

// ---------------------------------------------------------------- raw

func TestRaw(t *testing.T) {
	f := newFixture(t)
	body := "0123456789abcdefghij"
	pdf := f.write("doc.pdf", body)
	rec := f.do("GET", "/api/raw", url.Values{"path": {pdf}}, nil)
	h := rec.Header()
	if rec.Code != 200 || rec.Body.String() != body {
		t.Fatalf("full: %d %q", rec.Code, rec.Body.String())
	}
	if h.Get("Content-Type") != "application/pdf" || !strings.HasPrefix(h.Get("Content-Disposition"), "inline") ||
		h.Get("Cache-Control") != "no-store" || h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Accept-Ranges") != "bytes" {
		t.Errorf("headers %v", h)
	}
	if h.Get("Content-Security-Policy") != "" {
		t.Errorf("pdf must not be sandboxed: %q", h.Get("Content-Security-Policy"))
	}

	// Range request
	rec = f.do("GET", "/api/raw", url.Values{"path": {pdf}}, map[string]string{"Range": "bytes=5-9"})
	if rec.Code != http.StatusPartialContent || rec.Body.String() != "56789" || rec.Header().Get("Content-Range") != "bytes 5-9/20" {
		t.Errorf("range: %d %q %q", rec.Code, rec.Body.String(), rec.Header().Get("Content-Range"))
	}
	rec = f.do("GET", "/api/raw", url.Values{"path": {pdf}}, map[string]string{"Range": "bytes=-3"})
	if rec.Code != http.StatusPartialContent || rec.Body.String() != "hij" {
		t.Errorf("suffix range: %d %q", rec.Code, rec.Body.String())
	}
	rec = f.do("GET", "/api/raw", url.Values{"path": {pdf}}, map[string]string{"Range": "bytes=100-200"})
	if rec.Code != http.StatusRequestedRangeNotSatisfiable {
		t.Errorf("unsatisfiable range: %d", rec.Code)
	}
	// HEAD
	rec = f.do("HEAD", "/api/raw", url.Values{"path": {pdf}}, nil)
	if rec.Code != 200 || rec.Body.Len() != 0 || rec.Header().Get("Content-Length") != "20" {
		t.Errorf("head: %d %d %q", rec.Code, rec.Body.Len(), rec.Header().Get("Content-Length"))
	}
	if rec := f.do("POST", "/api/raw", url.Values{"path": {pdf}}, nil); rec.Code != 405 {
		t.Errorf("post: %d", rec.Code)
	}

	// Content types and sandbox CSP
	for name, want := range map[string]string{
		"a.png": "image/png", "a.JPG": "image/jpeg", "a.heic": "image/heic", "a.svg": "image/svg+xml",
		"a.mp4": "video/mp4", "a.mov": "video/quicktime", "a.m4a": "audio/mp4", "a.mp3": "audio/mpeg",
		"a.wav": "audio/wav", "a.txt": "text/plain; charset=utf-8", "a.md": "text/plain; charset=utf-8",
		"a.json": "application/json; charset=utf-8", "a.html": "text/html; charset=utf-8",
		"a.unknown": "application/octet-stream", "Makefile": "application/octet-stream",
	} {
		p := f.write(name, "<svg xmlns='http://www.w3.org/2000/svg'><script>alert(1)</script></svg>")
		rec := f.do("GET", "/api/raw", url.Values{"path": {p}}, nil)
		if rec.Code != 200 || rec.Header().Get("Content-Type") != want {
			t.Errorf("%s: %d %q want %q", name, rec.Code, rec.Header().Get("Content-Type"), want)
		}
		csp := rec.Header().Get("Content-Security-Policy")
		if !strings.Contains(csp, "sandbox") || !strings.Contains(csp, "default-src 'none'") {
			t.Errorf("%s: CSP %q", name, csp)
		}
	}

	// Non-ASCII file name in Content-Disposition
	p := f.write("Žluťoučký kůň.txt", "x")
	rec = f.do("GET", "/api/raw", url.Values{"path": {p}}, nil)
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "filename*=UTF-8''%C5%BD") {
		t.Errorf("disposition %q", cd)
	}

	// Errors
	dir := f.mkdir("folder")
	f.mkdir("X.app/Contents")
	for _, c := range []struct {
		path string
		want int
	}{
		{dir, 400}, {filepath.Join(f.root, "X.app"), 400}, {filepath.Join(f.root, "nope.png"), 404}, {"rel/a.png", 400}, {"", 400},
	} {
		rec := f.do("GET", "/api/raw", url.Values{"path": {c.path}}, nil)
		if rec.Code != c.want || !strings.Contains(rec.Body.String(), `"error"`) {
			t.Errorf("raw %q: %d %q, want %d", c.path, rec.Code, rec.Body.String(), c.want)
		}
	}
	// FIFO must be rejected without blocking.
	fifo := filepath.Join(f.root, "pipe")
	if err := syscall.Mkfifo(fifo, 0o644); err == nil {
		done := make(chan int, 1)
		go func() { done <- f.do("GET", "/api/raw", url.Values{"path": {fifo}}, nil).Code }()
		select {
		case code := <-done:
			if code != 400 {
				t.Errorf("fifo: %d", code)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("fifo request blocked")
		}
	}
}

func TestGuardRawTokenParam(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	h := Guard("secret", 4321, ok)
	cases := []struct {
		host, target, header string
		want                 int
	}{
		{"127.0.0.1:4321", "/api/raw?path=/x&t=secret", "", 200},
		{"localhost:4321", "/api/raw?path=/x&t=secret", "", 200},
		{"127.0.0.1:4321", "/api/raw?path=/x", "secret", 200},
		{"127.0.0.1:4321", "/api/raw?path=/x&t=wrong", "", 403},
		{"127.0.0.1:4321", "/api/raw?path=/x&t=", "", 403},
		{"127.0.0.1:4321", "/api/raw?path=/x", "", 403},
		{"127.0.0.1:4321", "/api/raw?path=/x&t=secretX", "", 403},
		{"evil.com:4321", "/api/raw?path=/x&t=secret", "", 403}, // Host check still applies
		// t is accepted only on /api/raw
		{"127.0.0.1:4321", "/api/text?path=/x&t=secret", "", 403},
		{"127.0.0.1:4321", "/api/list?path=/x&t=secret", "", 403},
		{"127.0.0.1:4321", "/api/pins?t=secret", "", 403},
		{"127.0.0.1:4321", "/api/raw/?path=/x&t=secret", "", 403},
		{"127.0.0.1:4321", "/api/rawx?path=/x&t=secret", "", 403},
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodGet, c.target, nil)
		req.Host = c.host
		if c.header != "" {
			req.Header.Set("X-Strom-Token", c.header)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s %s hdr=%q: %d, want %d", c.host, c.target, c.header, rec.Code, c.want)
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Referrer-Policy") != "no-referrer" {
			t.Errorf("%s: security headers missing: %v", c.target, rec.Header())
		}
	}
	// An empty server token never matches an empty t.
	h = Guard("", 4321, ok)
	req := httptest.NewRequest(http.MethodGet, "/api/raw?t=", nil)
	req.Host = "127.0.0.1:4321"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Errorf("empty token: %d", rec.Code)
	}
}

// ---------------------------------------------------------------- text

func (f *fixture) text(p string, max string) (textResp, int) {
	f.t.Helper()
	q := url.Values{"path": {p}}
	if max != "" {
		q.Set("max", max)
	}
	var r textResp
	rec := f.do("GET", "/api/text", q, nil)
	if rec.Code == 200 {
		if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
			f.t.Fatal(err)
		}
	}
	return r, rec.Code
}

func TestText(t *testing.T) {
	f := newFixture(t)
	p := f.write("a.txt", "Ahoj světe\n")
	r, code := f.text(p, "")
	if code != 200 || r.Text != "Ahoj světe\n" || r.Truncated || r.Binary || r.Encoding != "utf-8" || r.Path != p {
		t.Errorf("small: %d %+v", code, r)
	}
	// empty file
	r, code = f.text(f.write("empty.txt", ""), "")
	if code != 200 || r.Text != "" || r.Binary || r.Truncated {
		t.Errorf("empty: %d %+v", code, r)
	}
	// BOM stripped
	r, _ = f.text(f.write("bom.txt", "\xef\xbb\xbfx"), "")
	if r.Text != "x" {
		t.Errorf("bom: %q", r.Text)
	}
	// default max = 65536
	big := strings.Repeat("a", 70000)
	r, _ = f.text(f.write("big.txt", big), "")
	if len(r.Text) != 65536 || !r.Truncated {
		t.Errorf("default max: len %d truncated %v", len(r.Text), r.Truncated)
	}
	// exactly max is not truncated
	r, _ = f.text(f.write("exact.txt", strings.Repeat("b", 100)), "100")
	if len(r.Text) != 100 || r.Truncated {
		t.Errorf("exact: len %d truncated %v", len(r.Text), r.Truncated)
	}
	// cap at 1 MiB
	r, _ = f.text(f.write("huge.txt", strings.Repeat("c", 1<<20+500)), "999999999")
	if len(r.Text) != 1<<20 || !r.Truncated {
		t.Errorf("cap: len %d truncated %v", len(r.Text), r.Truncated)
	}
	// bad max / errors
	for _, m := range []string{"0", "-1", "abc"} {
		if _, code := f.text(p, m); code != 400 {
			t.Errorf("max=%s: %d", m, code)
		}
	}
	if _, code := f.text(f.mkdir("dir"), ""); code != 400 {
		t.Errorf("dir: %d", code)
	}
	if _, code := f.text(filepath.Join(f.root, "missing"), ""); code != 404 {
		t.Errorf("missing: %d", code)
	}
}

func TestTextRuneSafeTruncation(t *testing.T) {
	f := newFixture(t)
	// "ž" is 2 bytes, "€" is 3 bytes, "😀" is 4 bytes.
	for _, ch := range []string{"ž", "€", "😀"} {
		content := strings.Repeat(ch, 50)
		p := f.write("r.txt", content)
		for max := 1; max <= 20; max++ {
			r, code := f.text(p, fmt.Sprint(max))
			if code != 200 || r.Binary || !r.Truncated {
				t.Fatalf("%s max=%d: %d %+v", ch, max, code, r)
			}
			if !utf8.ValidString(r.Text) || len(r.Text) > max || len(r.Text) < max-len(ch)+1 || !strings.HasPrefix(content, r.Text) {
				t.Errorf("%s max=%d: %q (len %d)", ch, max, r.Text, len(r.Text))
			}
		}
	}
	// A multi-byte rune straddling the 8 KiB sniff window is not "binary".
	content := strings.Repeat("a", binarySniffLen-1) + "ž" + strings.Repeat("b", 100)
	r, _ := f.text(f.write("w.txt", content), "")
	if r.Binary || r.Text != content {
		t.Errorf("window straddle: binary=%v len=%d", r.Binary, len(r.Text))
	}
	content = strings.Repeat("a", binarySniffLen-2) + "😀" + strings.Repeat("b", 100)
	r, _ = f.text(f.write("w2.txt", content), "100")
	if r.Binary || r.Text != strings.Repeat("a", 100) {
		t.Errorf("window straddle small max: binary=%v", r.Binary)
	}
}

func TestTextBinaryDetection(t *testing.T) {
	f := newFixture(t)
	cases := map[string]struct {
		data   string
		binary bool
	}{
		"nul":           {"abc\x00def", true},
		"png-header":    {"\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR", true},
		"invalid-utf8":  {"abc\xff\xfedef", true},
		"latin1":        {"P\xf8\xedli\xb9 \xbelu\xbbou\xe8k\xfd", true},
		"truncated-end": {"abc\xc5", true}, // file really ends mid-rune
		"utf8":          {"Příliš žluťoučký kůň úpěl ďábelské ódy 😀", false},
		"nul-after-8k":  {strings.Repeat("x", binarySniffLen) + "\x00", false},
		"bad-after-8k":  {strings.Repeat("x", binarySniffLen+10) + "\xff", false},
		"nul-at-8k-1":   {strings.Repeat("x", binarySniffLen-1) + "\x00", true},
	}
	for name, c := range cases {
		r, code := f.text(f.write(name+".bin", c.data), "")
		if code != 200 || r.Binary != c.binary {
			t.Errorf("%s: %d binary=%v want %v", name, code, r.Binary, c.binary)
		}
		if r.Binary && r.Text != "" {
			t.Errorf("%s: binary but text %q", name, r.Text)
		}
	}
	// Binary detection uses 8 KiB even if max is smaller.
	r, _ := f.text(f.write("late-nul.bin", strings.Repeat("x", 4000)+"\x00"), "10")
	if !r.Binary {
		t.Errorf("late nul with small max not detected")
	}
}

func TestTrimPartialRune(t *testing.T) {
	cases := map[string]string{
		"":              "",
		"abc":           "abc",
		"ab\xc5":        "ab",
		"ab\xc5\xbe":    "ab\xc5\xbe",
		"a\xe2\x82":     "a",
		"a\xf0\x9f\x98": "a",
		"\xff":          "\xff", // invalid, not partial: left for the validator
	}
	for in, want := range cases {
		if got := string(trimPartialRune([]byte(in))); got != want {
			t.Errorf("%q: %q want %q", in, got, want)
		}
	}
}

// ---------------------------------------------------------------- info

func TestInfo(t *testing.T) {
	f := newFixture(t)
	f.write("d/a.txt", "12345")
	f.write("d/sub/b.txt", "123")
	f.write("d/sub/deeper/c.txt", "1")
	f.write("d/Tool.app/Contents/bin", "1234567890") // package contents count
	f.write("outside/huge.bin", strings.Repeat("x", 1000))
	os.Symlink(filepath.Join(f.root, "outside"), filepath.Join(f.root, "d", "link")) // not followed
	var r infoResp
	if code := f.get("/api/info", url.Values{"path": {filepath.Join(f.root, "d")}}, &r); code != 200 {
		t.Fatalf("status %d", code)
	}
	// items: a.txt sub b.txt deeper c.txt Tool.app Contents bin link = 9
	if r.Items != 9 || r.Size != 19 || r.Truncated || !r.Entry.IsDir || r.Entry.Name != "d" || r.Entry.Kind != "Folder" {
		t.Errorf("dir info %+v", r)
	}
	// file
	r = infoResp{}
	f.get("/api/info", url.Values{"path": {filepath.Join(f.root, "d", "a.txt")}}, &r)
	if r.Items != 1 || r.Size != 5 || r.Truncated || r.Entry.Size != 5 || r.Entry.Kind != "Plain text" {
		t.Errorf("file info %+v", r)
	}
	// symlink to a dir given directly: report the target's contents
	r = infoResp{}
	f.get("/api/info", url.Values{"path": {filepath.Join(f.root, "d", "link")}}, &r)
	if r.Items != 1 || r.Size != 1000 || !r.Entry.IsSymlink {
		t.Errorf("symlink info %+v", r)
	}
	// package reported as a package, contents counted
	r = infoResp{}
	f.get("/api/info", url.Values{"path": {filepath.Join(f.root, "d", "Tool.app")}}, &r)
	if !r.Entry.IsPackage || r.Items != 2 || r.Size != 10 {
		t.Errorf("package info %+v", r)
	}
	if code := f.get("/api/info", url.Values{"path": {filepath.Join(f.root, "missing")}}, nil); code != 404 {
		t.Errorf("missing %d", code)
	}
	if code := f.get("/api/info", url.Values{"path": {"x"}}, nil); code != 400 {
		t.Errorf("relative %d", code)
	}
}

func TestInfoTruncated(t *testing.T) {
	f := newFixture(t)
	for i := 0; i < 20; i++ {
		f.write(fmt.Sprintf("d/s%d/f.txt", i), "x")
	}
	f.api.opts.InfoBudget = time.Nanosecond
	var r infoResp
	f.get("/api/info", url.Values{"path": {filepath.Join(f.root, "d")}}, &r)
	if !r.Truncated || r.Items >= 40 {
		t.Errorf("expected truncation: %+v", r)
	}
	f.api.opts.InfoBudget = time.Minute
	f.get("/api/info", url.Values{"path": {filepath.Join(f.root, "d")}}, &r)
	if r.Truncated || r.Items != 40 || r.Size != 20 {
		t.Errorf("full: %+v", r)
	}
}

// ---------------------------------------------------------------- pins

type pinsResp struct {
	Pins  []Pin  `json:"pins"`
	Error string `json:"error"`
}

func TestPins(t *testing.T) {
	f := newFixture(t)
	cfg := filepath.Join(t.TempDir(), "nested", "Strom") // created on first save
	f.api.opts.ConfigDir = cfg
	var r pinsResp
	if code := f.get("/api/pins", nil, &r); code != 200 || r.Pins == nil || len(r.Pins) != 0 {
		t.Fatalf("initial: %d %+v", code, r)
	}
	proj := f.mkdir("Projekty")
	gone := filepath.Join(f.root, "Smazáno")
	in := []Pin{{"", proj}, {"  Moje  ", gone}, {"dup", proj + "/"}, {"Domů", "~"}}
	if code := f.post("/api/pins", map[string]any{"pins": in}, &r); code != 200 {
		t.Fatalf("post: %d %+v", code, r)
	}
	want := []Pin{{"Projekty", proj}, {"Moje", gone}, {"Domů", f.root}}
	if fmt.Sprint(r.Pins) != fmt.Sprint(want) {
		t.Errorf("normalized %+v want %+v", r.Pins, want)
	}
	// persisted, atomic (no temp files left), private
	data, err := os.ReadFile(filepath.Join(cfg, "pins.json"))
	if err != nil || !bytes.Contains(data, []byte("Projekty")) {
		t.Fatalf("pins.json: %v %s", err, data)
	}
	if fi, _ := os.Stat(filepath.Join(cfg, "pins.json")); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode())
	}
	if ents, _ := os.ReadDir(cfg); len(ents) != 1 {
		t.Errorf("leftover files: %v", ents)
	}
	// a fresh API instance reads the same file
	api2 := New(Options{Home: f.root, ConfigDir: cfg})
	rec := httptest.NewRecorder()
	api2.ServeHTTP(rec, httptest.NewRequest("GET", "/api/pins", nil))
	var r2 pinsResp
	json.Unmarshal(rec.Body.Bytes(), &r2)
	if fmt.Sprint(r2.Pins) != fmt.Sprint(want) {
		t.Errorf("reloaded %+v", r2.Pins)
	}

	// places: defaults + pins, pinned:true, icon folder, missing flag
	var pl struct {
		Sections []section `json:"sections"`
	}
	f.get("/api/places", nil, &pl)
	var pinned []place
	for _, it := range pl.Sections[0].Items {
		if it.Pinned {
			pinned = append(pinned, it)
		}
	}
	if len(pinned) != 3 || pinned[0].Path != proj || pinned[0].Icon != "folder" || pinned[0].Missing ||
		!pinned[1].Missing || pinned[1].Name != "Moje" || pinned[2].Missing {
		t.Errorf("places pins %+v", pinned)
	}
	var raw map[string]any
	f.get("/api/places", nil, &raw)
	if b, _ := json.Marshal(raw); !bytes.Contains(b, []byte(`"pinned":true`)) || !bytes.Contains(b, []byte(`"missing":true`)) {
		t.Errorf("places json %s", b)
	}

	// validation: nothing is saved on error
	bad := []any{
		map[string]any{"pins": []Pin{{"x", "relative/path"}}},
		map[string]any{"pins": []Pin{{"x", ""}}},
		map[string]any{"pins": []Pin{{strings.Repeat("n", 256), proj}}},
		map[string]any{"nope": 1},
		map[string]any{"pins": "x"},
	}
	many := make([]Pin, 51)
	for i := range many {
		many[i] = Pin{"", fmt.Sprintf("/p%d", i)}
	}
	bad = append(bad, map[string]any{"pins": many})
	for i, b := range bad {
		if code := f.post("/api/pins", b, &r); code != 400 || r.Error == "" {
			t.Errorf("bad %d: %d %+v", i, code, r)
		}
	}
	f.get("/api/pins", nil, &r)
	if len(r.Pins) != 3 {
		t.Errorf("pins changed by invalid post: %+v", r.Pins)
	}
	// exactly 50 is fine; empty list clears
	if code := f.post("/api/pins", map[string]any{"pins": many[:50]}, &r); code != 200 || len(r.Pins) != 50 || r.Pins[0].Name != "p0" {
		t.Errorf("50 pins: %d %d", code, len(r.Pins))
	}
	if code := f.post("/api/pins", map[string]any{"pins": []Pin{}}, &r); code != 200 || r.Pins == nil || len(r.Pins) != 0 {
		t.Errorf("clear: %d %+v", code, r)
	}
	// corrupt file → moved aside, the previous generation (pins.json.bak:
	// the 50 pins before the clear) is used (AD-3); no error
	os.WriteFile(filepath.Join(cfg, "pins.json"), []byte("{garbage"), 0o600)
	if code := f.get("/api/pins", nil, &r); code != 200 || len(r.Pins) != 50 {
		t.Errorf("corrupt: %d %+v", code, r)
	}
	if m, _ := filepath.Glob(filepath.Join(cfg, "pins.json.corrupt-*")); len(m) != 1 {
		t.Errorf("damaged file not kept: %v", m)
	}
	// no usable previous copy either → no pins, no error
	os.WriteFile(filepath.Join(cfg, "pins.json"), []byte("{garbage"), 0o600)
	os.WriteFile(filepath.Join(cfg, "pins.json.bak"), []byte("{garbage"), 0o600)
	if code := f.get("/api/pins", nil, &r); code != 200 || len(r.Pins) != 0 {
		t.Errorf("corrupt, no backup: %d %+v", code, r)
	}
	if rec := f.do("DELETE", "/api/pins", nil, nil); rec.Code != 405 {
		t.Errorf("delete: %d", rec.Code)
	}
}

// ---------------------------------------------------------------- hardening

func TestBodyLimit(t *testing.T) {
	f := newFixture(t)
	big := `{"path":"` + strings.Repeat("a", maxBody) + `"}`
	req := httptest.NewRequest("POST", "/api/mkdir", strings.NewReader(big))
	rec := httptest.NewRecorder()
	f.api.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("big body: %d %s", rec.Code, rec.Body.String())
	}
	b, _ := io.ReadAll(rec.Body)
	if !bytes.Contains(b, []byte(`"error"`)) {
		t.Errorf("body %s", b)
	}
}

// ---------------------------------------------------------------- performance

func makeBigDir(tb testing.TB, n int) string {
	tb.Helper()
	dir := tb.TempDir()
	exts := []string{"txt", "pdf", "jpg", "go", "md", "zzz", ""}
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("Soubor %05d", i)
		if e := exts[i%len(exts)]; e != "" {
			name += "." + e
		}
		if i%100 == 0 {
			if err := os.Mkdir(filepath.Join(dir, "Složka "+name), 0o755); err != nil {
				tb.Fatal(err)
			}
			continue
		}
		fh, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			tb.Fatal(err)
		}
		fh.Close()
	}
	for i := 0; i < 50; i++ {
		os.Symlink(filepath.Join(dir, fmt.Sprintf("Soubor %05d.pdf", i*7+1)), filepath.Join(dir, fmt.Sprintf("odkaz %d", i)))
	}
	return dir
}

func TestListLargeDirUnderOneSecond(t *testing.T) {
	if testing.Short() {
		t.Skip("short mode")
	}
	dir := makeBigDir(t, 20000)
	api := New(Options{Home: dir, ConfigDir: t.TempDir()})
	req := httptest.NewRequest("GET", "/api/list?path="+url.QueryEscape(dir), nil)
	start := time.Now()
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	elapsed := time.Since(start)
	var r listResp
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil || rec.Code != 200 {
		t.Fatalf("%d %v", rec.Code, err)
	}
	if len(r.Entries) != 20050 {
		t.Errorf("entries %d", len(r.Entries))
	}
	if !r.Entries[0].IsDir || r.Entries[200].IsDir {
		t.Errorf("folders not first")
	}
	t.Logf("/api/list 20 050 entries: %v (%d KiB JSON)", elapsed, rec.Body.Len()>>10)
	if elapsed > time.Second {
		t.Errorf("too slow: %v", elapsed)
	}
}

func BenchmarkList20k(b *testing.B) {
	dir := makeBigDir(b, 20000)
	api := New(Options{Home: dir, ConfigDir: b.TempDir()})
	target := "/api/list?path=" + url.QueryEscape(dir)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, httptest.NewRequest("GET", target, nil))
		if rec.Code != 200 {
			b.Fatal(rec.Code)
		}
	}
}

func BenchmarkListDir20k(b *testing.B) {
	dir := makeBigDir(b, 20000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := listDir(dir, false); err != nil {
			b.Fatal(err)
		}
	}
}
