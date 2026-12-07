package fsapi

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"strom/internal/platform"
)

func thumbGet(t *testing.T, api *API, p string, size string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	q := url.Values{"path": {p}}
	if size != "" {
		q.Set("size", size)
	}
	req := httptest.NewRequest("GET", "/api/thumb?"+q.Encode(), nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	return rec
}

func gradient(w, h int, alpha bool) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			a := uint8(255)
			if alpha && x < w/2 {
				a = 0
			}
			img.SetNRGBA(x, y, color.NRGBA{uint8(x * 255 / w), uint8(y * 255 / h), 100, a})
		}
	}
	return img
}

func writeImage(t *testing.T, p string, img image.Image, format string) string {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	var buf bytes.Buffer
	switch format {
	case "png":
		png.Encode(&buf, img)
	case "jpeg":
		jpeg.Encode(&buf, img, nil)
	case "gif":
		gif.Encode(&buf, img, nil)
	}
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func decodeResp(t *testing.T, rec *httptest.ResponseRecorder) (image.Image, string) {
	t.Helper()
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	img, format, err := image.Decode(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	return img, format
}

func TestThumbStdlib(t *testing.T) {
	f := bxNew(t)
	jp := writeImage(t, filepath.Join(f.root, "a.jpg"), gradient(1000, 500, false), "jpeg")
	rec := thumbGet(t, f.api, jp, "128", nil)
	img, format := decodeResp(t, rec)
	if format != "jpeg" || img.Bounds().Dx() != 128 || img.Bounds().Dy() != 64 || rec.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("jpeg thumb %s %v %v", format, img.Bounds(), rec.Header())
	}
	// colours survive the area average (left-top dark red→ right brighter)
	if r, _, _, _ := img.At(120, 32).RGBA(); r>>8 < 200 {
		t.Errorf("right edge red %d", r>>8)
	}
	pg := writeImage(t, filepath.Join(f.root, "b.png"), gradient(300, 600, true), "png")
	img, format = decodeResp(t, thumbGet(t, f.api, pg, "256", nil))
	if format != "png" || img.Bounds().Dx() != 128 || img.Bounds().Dy() != 256 {
		t.Fatalf("png thumb %s %v", format, img.Bounds())
	}
	if _, _, _, a := img.At(10, 10).RGBA(); a != 0 {
		t.Errorf("alpha lost: %d", a)
	}
	gf := writeImage(t, filepath.Join(f.root, "c.gif"), gradient(40, 30, false), "gif")
	img, _ = decodeResp(t, thumbGet(t, f.api, gf, "", nil))
	if img.Bounds().Dx() != 40 || img.Bounds().Dy() != 30 {
		t.Errorf("small image upscaled: %v", img.Bounds())
	}

	// cached on disk (0600 in a 0700 folder), ETag revalidation
	thumbs := filepath.Join(f.cfg, "Caches", "thumbs")
	files, _ := filepath.Glob(filepath.Join(thumbs, "*"))
	if len(files) != 3 {
		t.Fatalf("cache files %v", files)
	}
	if fi, _ := os.Stat(thumbs); fi.Mode().Perm() != 0o700 {
		t.Errorf("cache dir mode %v", fi.Mode())
	}
	rec = thumbGet(t, f.api, jp, "128", nil)
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("no etag")
	}
	if rec := thumbGet(t, f.api, jp, "128", map[string]string{"If-None-Match": etag}); rec.Code != http.StatusNotModified {
		t.Errorf("revalidation %d", rec.Code)
	}
	// a changed file gets a new key
	time.Sleep(10 * time.Millisecond)
	writeImage(t, jp, gradient(200, 200, false), "jpeg")
	os.Chtimes(jp, time.Now().Add(time.Hour), time.Now().Add(time.Hour))
	img, _ = decodeResp(t, thumbGet(t, f.api, jp, "128", nil))
	if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
		t.Errorf("stale thumb %v", img.Bounds())
	}
}

func TestThumbErrors(t *testing.T) {
	f := bxNew(t)
	txt := f.write("x.txt", "hello")
	fake := f.write("broken.png", "not a png")
	dir := filepath.Join(f.root, "folder")
	os.Mkdir(dir, 0o755)
	for _, p := range []string{txt, fake} {
		rec := thumbGet(t, f.api, p, "128", nil)
		if rec.Code != 204 || rec.Body.Len() != 0 {
			t.Errorf("%s: %d %q", p, rec.Code, rec.Body.String())
		}
	}
	if rec := thumbGet(t, f.api, dir, "128", nil); rec.Code != 404 {
		t.Errorf("plain folder %d", rec.Code)
	}
	if rec := thumbGet(t, f.api, filepath.Join(f.root, "missing.png"), "", nil); rec.Code != 404 {
		t.Errorf("missing %d", rec.Code)
	}
	if rec := thumbGet(t, f.api, txt, "abc", nil); rec.Code != 400 {
		t.Errorf("bad size %d", rec.Code)
	}
	if rec := thumbGet(t, f.api, "relative.png", "", nil); rec.Code != 400 {
		t.Errorf("relative %d", rec.Code)
	}
	// 80 MP guard: header claims 10000×9000 → refused without decoding
	var buf bytes.Buffer
	buf.Write([]byte("\x89PNG\r\n\x1a\n"))
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], 10000)
	binary.BigEndian.PutUint32(ihdr[4:], 9000)
	ihdr[8], ihdr[9] = 8, 6
	binary.BigEndian.PutUint32(make([]byte, 4), 13)
	chunk := append([]byte{0, 0, 0, 13, 'I', 'H', 'D', 'R'}, ihdr...)
	chunk = append(chunk, 0, 0, 0, 0) // CRC (unchecked by DecodeConfig)
	buf.Write(chunk)
	huge := filepath.Join(f.root, "huge.png")
	os.WriteFile(huge, buf.Bytes(), 0o644)
	if rec := thumbGet(t, f.api, huge, "", nil); rec.Code != 204 {
		t.Errorf("huge %d %s", rec.Code, rec.Body.String())
	}
	if thumbSizeOK := func(s string, want int) bool { n, err := thumbSize(s); return err == nil && n == want }; !thumbSizeOK("100", 128) || !thumbSizeOK("64", 64) || !thumbSizeOK("1000", 512) || !thumbSizeOK("", 256) {
		t.Error("size steps")
	}
}

func TestThumbArchive(t *testing.T) {
	f := bxNew(t)
	var buf bytes.Buffer
	png.Encode(&buf, gradient(64, 32, false))
	zp := makeZip(t, filepath.Join(f.root, "pics.zip"), []arcEnt{{name: "img/p.png", body: buf.String()}, {name: "note.txt", body: "x"}})
	img, format := decodeResp(t, thumbGet(t, f.api, zp+"!/img/p.png", "128", nil))
	if format != "jpeg" || img.Bounds().Dx() != 64 {
		t.Fatalf("%s %v", format, img.Bounds())
	}
	if rec := thumbGet(t, f.api, zp+"!/note.txt", "", nil); rec.Code != 204 {
		t.Errorf("txt in zip %d", rec.Code)
	}
	if rec := thumbGet(t, f.api, zp+"!/nope.png", "", nil); rec.Code != 404 {
		t.Errorf("missing member %d", rec.Code)
	}
}

func TestThumbQuickLookAndSingleflight(t *testing.T) {
	// fake qlmanage: writes a PNG named after the input into -o DIR
	src := t.TempDir()
	var pngBuf bytes.Buffer
	png.Encode(&pngBuf, gradient(300, 150, false))
	pngFile := filepath.Join(src, "out.png")
	os.WriteFile(pngFile, pngBuf.Bytes(), 0o644)
	logf := filepath.Join(src, "calls")
	bin := filepath.Join(src, "qlmanage")
	os.WriteFile(bin, []byte(`#!/bin/sh
echo "$*" >> `+logf+`
sleep 0.2
case "$6" in *.none) exit 1;; esac
cp `+pngFile+` "$5/$(basename "$6").png"
`), 0o755)
	oldBin, oldOS := thumbQLBin, thumbGOOS
	thumbQLBin, thumbGOOS = bin, "darwin"
	defer func() { thumbQLBin, thumbGOOS = oldBin, oldOS }()

	root, cfg := t.TempDir(), t.TempDir()
	api := New(Options{Platform: &fakePlatform{}, Home: root, ConfigDir: cfg})
	doc := filepath.Join(root, "doc.pdf")
	os.WriteFile(doc, []byte("%PDF"), 0o644)
	var wg sync.WaitGroup
	codes := make([]int, 6)
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i] = thumbGet(t, api, doc, "128", nil).Code
		}(i)
	}
	wg.Wait()
	for _, c := range codes {
		if c != 200 {
			t.Fatalf("codes %v", codes)
		}
	}
	calls, _ := os.ReadFile(logf)
	if n := strings.Count(string(calls), "\n"); n != 1 || !strings.HasPrefix(string(calls), "-t -s 128 -o ") {
		t.Fatalf("qlmanage calls %q", calls)
	}
	img, _ := decodeResp(t, thumbGet(t, api, doc, "128", nil))
	if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 64 {
		t.Errorf("ql thumb %v", img.Bounds())
	}
	// failures are remembered (qlmanage runs once)
	none := filepath.Join(root, "x.none")
	os.WriteFile(none, nil, 0o644)
	for i := 0; i < 2; i++ {
		if rec := thumbGet(t, api, none, "", nil); rec.Code != 204 {
			t.Fatalf("none %d", rec.Code)
		}
	}
	calls, _ = os.ReadFile(logf)
	if n := strings.Count(string(calls), "x.none"); n != 1 {
		t.Errorf("failed qlmanage ran %d times", n)
	}
	// an .app bundle (directory package) is sent to qlmanage too
	app := filepath.Join(root, "Tool.app")
	os.MkdirAll(app, 0o755)
	if rec := thumbGet(t, api, app, "", nil); rec.Code != 200 {
		t.Errorf("app %d", rec.Code)
	}
}

// TestThumbCloudOnlyPackage: a package (Keynote, Pages, …) is a folder,
// and when iCloud has evicted it the folder itself is cloud-only. Making
// its thumbnail would have qlmanage open it and start a download in the
// background (A-01), so it gets 204 like a cloud-only file.
func TestThumbCloudOnlyPackage(t *testing.T) {
	src := t.TempDir()
	logf := filepath.Join(src, "calls")
	bin := filepath.Join(src, "qlmanage")
	os.WriteFile(bin, []byte("#!/bin/sh\necho \"$*\" >> "+logf+"\nexit 1\n"), 0o755)
	oldBin, oldOS := thumbQLBin, thumbGOOS
	thumbQLBin, thumbGOOS = bin, "darwin"
	defer func() { thumbQLBin, thumbGOOS = oldBin, oldOS }()
	t.Cleanup(platform.SetTestDatalessInfo(func(fi os.FileInfo) bool {
		return strings.HasPrefix(fi.Name(), "Evicted")
	}))

	root := t.TempDir()
	api := New(Options{Platform: &fakePlatform{}, Home: root, ConfigDir: t.TempDir()})
	for _, name := range []string{"Evicted Deck.key", "Evicted Notes.rtfd", "Evicted Doc.pdf"} {
		p := filepath.Join(root, name)
		if strings.HasSuffix(name, ".pdf") {
			os.WriteFile(p, []byte("%PDF"), 0o644)
		} else {
			os.MkdirAll(p, 0o755)
		}
		if rec := thumbGet(t, api, p, "128", nil); rec.Code != http.StatusNoContent {
			t.Errorf("%s: %d", name, rec.Code)
		}
	}
	if calls, _ := os.ReadFile(logf); len(calls) > 0 {
		t.Fatalf("qlmanage was run on cloud-only items: %q", calls)
	}
	// a downloaded package still goes to qlmanage
	local := filepath.Join(root, "Local Deck.key")
	os.MkdirAll(local, 0o755)
	thumbGet(t, api, local, "128", nil)
	if calls, _ := os.ReadFile(logf); !strings.Contains(string(calls), local) {
		t.Errorf("downloaded package not sent to qlmanage: %q", calls)
	}
}

func TestThumbLRUEviction(t *testing.T) {
	old := thumbCacheCap
	defer func() { thumbCacheCap = old }()
	f := bxNew(t)
	var paths []string
	for i := 0; i < 4; i++ {
		paths = append(paths, writeImage(t, filepath.Join(f.root, "n"+string(rune('a'+i))+".png"), gradient(100+i, 100, true), "png"))
	}
	decodeResp(t, thumbGet(t, f.api, paths[0], "128", nil))
	files, _ := filepath.Glob(filepath.Join(f.cfg, "Caches", "thumbs", "*.png"))
	fi, _ := os.Stat(files[0])
	thumbCacheCap = fi.Size()*2 + fi.Size()/2 // room for two
	for _, p := range paths[1:] {
		time.Sleep(5 * time.Millisecond)
		decodeResp(t, thumbGet(t, f.api, p, "128", nil))
	}
	files, _ = filepath.Glob(filepath.Join(f.cfg, "Caches", "thumbs", "*.png"))
	if len(files) != 2 {
		t.Fatalf("cache holds %d files", len(files))
	}
	st := f.api.thumbs()
	if st.total > thumbCacheCap {
		t.Errorf("total %d > cap %d", st.total, thumbCacheCap)
	}
}

func TestJPEGOrientation(t *testing.T) {
	// minimal EXIF APP1 with Orientation=6 (big endian)
	tiff := []byte{'M', 'M', 0, 42, 0, 0, 0, 8, 0, 1, 0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, 6, 0, 0, 0, 0, 0, 0, 0, 0}
	app1 := append([]byte("Exif\x00\x00"), tiff...)
	var src bytes.Buffer
	jpeg.Encode(&src, gradient(80, 40, false), nil)
	b := src.Bytes()
	seg := []byte{0xFF, 0xE1, byte((len(app1) + 2) >> 8), byte(len(app1) + 2)}
	withExif := append(append(append([]byte{}, b[:2]...), append(seg, app1...)...), b[2:]...)
	if o := jpegOrientation(withExif); o != 6 {
		t.Fatalf("orientation %d", o)
	}
	if jpegOrientation(b) != 1 || jpegOrientation([]byte("junk")) != 1 {
		t.Error("default orientation")
	}
	f := bxNew(t)
	p := filepath.Join(f.root, "rot.jpg")
	os.WriteFile(p, withExif, 0o644)
	img, _ := decodeResp(t, thumbGet(t, f.api, p, "", nil))
	if img.Bounds().Dx() != 40 || img.Bounds().Dy() != 80 {
		t.Errorf("not rotated: %v", img.Bounds())
	}
	// orient() mapping: a 2×1 image [A B] rotated 90° CW becomes a column A over B
	src2 := image.NewRGBA(image.Rect(0, 0, 2, 1))
	src2.Set(0, 0, color.RGBA{255, 0, 0, 255})
	src2.Set(1, 0, color.RGBA{0, 0, 255, 255})
	r := orient(src2, 6)
	if r.Bounds().Dx() != 1 || r.RGBAAt(0, 0).R != 255 || r.RGBAAt(0, 1).B != 255 {
		t.Errorf("rotate CW wrong: %v %v", r.RGBAAt(0, 0), r.RGBAAt(0, 1))
	}
	r = orient(src2, 8)
	if r.RGBAAt(0, 0).B != 255 || r.RGBAAt(0, 1).R != 255 {
		t.Errorf("rotate CCW wrong")
	}
}

func TestThumbGuardToken(t *testing.T) {
	f := bxNew(t)
	p := writeImage(t, filepath.Join(f.root, "a.png"), gradient(10, 10, false), "png")
	h := Guard("tok", 80, f.api)
	for _, c := range []struct {
		url  string
		want int
	}{
		{"/api/thumb?t=tok&path=" + url.QueryEscape(p), 200},
		{"/api/thumb?t=bad&path=" + url.QueryEscape(p), 403},
		{"/api/text?t=tok&path=" + url.QueryEscape(p), 403}, // only thumb/raw/events accept t
	} {
		req := httptest.NewRequest("GET", c.url, nil)
		req.Host = "127.0.0.1:80"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: %d", c.url, rec.Code)
		}
	}
}
