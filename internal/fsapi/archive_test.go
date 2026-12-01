package fsapi

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// ---------------------------------------------------------------- helpers

type arcEnt struct {
	name    string
	body    string
	mode    fs.FileMode // 0 = default
	mtime   time.Time   // zero = fixed default
	store   bool        // zip: store instead of deflate
	symlink string      // non-empty: symlink with this target
	rawName bool        // zip: write name verbatim with no UTF-8 flag (CP437 tests)
}

var arcTime = time.Date(2024, 5, 6, 7, 8, 10, 0, time.UTC)

func makeZip(t testing.TB, p string, ents []arcEnt) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for _, e := range ents {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate, Modified: e.mtime}
		if h.Modified.IsZero() {
			h.Modified = arcTime
		}
		if e.store || strings.HasSuffix(e.name, "/") {
			h.Method = zip.Store
		}
		mode := e.mode
		switch {
		case e.symlink != "":
			mode = fs.ModeSymlink | 0o777
		case strings.HasSuffix(e.name, "/"):
			if mode == 0 {
				mode = fs.ModeDir | 0o755
			}
		case mode == 0:
			mode = 0o644
		}
		h.SetMode(mode)
		if e.rawName {
			h.NonUTF8 = true
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		body := e.body
		if e.symlink != "" {
			body = e.symlink
		}
		io.WriteString(w, body)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	return p
}

func makeTar(t testing.TB, p string, gz bool, ents []arcEnt) string {
	t.Helper()
	var buf bytes.Buffer
	var w io.Writer = &buf
	var gzw *gzip.Writer
	if gz {
		gzw = gzip.NewWriter(&buf)
		w = gzw
	}
	tw := tar.NewWriter(w)
	for _, e := range ents {
		h := &tar.Header{Name: e.name, Mode: 0o644, ModTime: e.mtime, Size: int64(len(e.body)), Typeflag: tar.TypeReg}
		if h.ModTime.IsZero() {
			h.ModTime = arcTime
		}
		if e.mode != 0 {
			h.Mode = int64(e.mode.Perm())
		}
		switch {
		case strings.HasSuffix(e.name, "/"):
			h.Typeflag, h.Size, h.Mode = tar.TypeDir, 0, 0o755
		case e.symlink != "":
			h.Typeflag, h.Size, h.Linkname = tar.TypeSymlink, 0, e.symlink
		case strings.HasPrefix(e.body, "hardlink:"):
			h.Typeflag, h.Size, h.Linkname = tar.TypeLink, 0, strings.TrimPrefix(e.body, "hardlink:")
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			io.WriteString(tw, e.body)
		}
	}
	tw.Close()
	if gzw != nil {
		gzw.Close()
	}
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// change hook recorder (shared by all tests)
var (
	hookMu    sync.Mutex
	hookCalls = map[*API][][]string{}
)

func init() {
	RegisterChangeHook(func(a *API, dirs []string) {
		hookMu.Lock()
		hookCalls[a] = append(hookCalls[a], append([]string(nil), dirs...))
		hookMu.Unlock()
	})
}

// changes returns the NotifyChanged calls since the last call (flattened, in order).
func (f *fixture) changes() []string {
	hookMu.Lock()
	defer hookMu.Unlock()
	var out []string
	for _, c := range hookCalls[f.api] {
		out = append(out, c...)
	}
	delete(hookCalls, f.api)
	return out
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	m := map[string]int{}
	for _, s := range a {
		m[s]++
	}
	for _, s := range b {
		m[s]--
	}
	for _, v := range m {
		if v != 0 {
			return false
		}
	}
	return true
}

func names(es []Entry) []string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.Name
	}
	return out
}

func q(kv ...string) url.Values {
	v := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Set(kv[i], kv[i+1])
	}
	return v
}

type errResp struct {
	Error string `json:"error"`
}

func sampleZip(t *testing.T, f *fixture) string {
	return makeZip(t, filepath.Join(f.root, "x.zip"), []arcEnt{
		{name: "readme.txt", body: "hello zip"},
		{name: "docs/"},
		{name: "docs/a.md", body: "# A\n", store: true},
		{name: "deep/er/c.txt", body: "synth parents"},
		{name: ".hidden", body: "h"},
		{name: "__MACOSX/._readme.txt", body: "fork"},
		{name: "bin.dat", body: "a\x00b"},
		{name: "link", symlink: "readme.txt"},
	})
}

// ---------------------------------------------------------------- tests

func TestArchiveListZip(t *testing.T) {
	f := newFixture(t)
	zp := sampleZip(t, f)
	f.write("plain.txt", "x")

	var lr listResp
	if c := f.get("/api/list", q("path", f.root), &lr); c != 200 {
		t.Fatal(c)
	}
	for _, e := range lr.Entries {
		if e.Name == "x.zip" && !e.Archive {
			t.Error("x.zip not flagged archive")
		}
		if e.Name == "plain.txt" && e.Archive {
			t.Error("plain.txt flagged archive")
		}
	}

	for _, p := range []string{zp + "!/", zp + "!"} {
		lr = listResp{}
		if c := f.get("/api/list", q("path", p), &lr); c != 200 {
			t.Fatalf("%s: %d", p, c)
		}
		if lr.Path != zp+"!/" || lr.Parent == nil || *lr.Parent != f.root {
			t.Errorf("path/parent: %q %v", lr.Path, lr.Parent)
		}
		got := strings.Join(names(lr.Entries), ",")
		if got != "deep,docs,bin.dat,link,readme.txt" {
			t.Errorf("entries: %s", got)
		}
	}
	for _, e := range lr.Entries {
		switch e.Name {
		case "docs":
			if !e.IsDir || e.Path != zp+"!/docs" || e.Kind != "Folder" {
				t.Errorf("docs: %+v", e)
			}
		case "readme.txt":
			if e.Size != 9 || e.Kind != "Plain text" || e.Mtime != arcTime.UnixMilli() {
				t.Errorf("readme: %+v", e)
			}
		case "link":
			if !e.IsSymlink {
				t.Errorf("link: %+v", e)
			}
		}
	}
	lr = listResp{}
	f.get("/api/list", q("path", zp+"!/", "hidden", "1"), &lr)
	if got := strings.Join(names(lr.Entries), ","); got != "__MACOSX,deep,docs,.hidden,bin.dat,link,readme.txt" {
		t.Errorf("hidden entries: %s", got)
	}
	// synthesized intermediate dirs
	lr = listResp{}
	if c := f.get("/api/list", q("path", zp+"!/deep/er"), &lr); c != 200 || len(lr.Entries) != 1 || lr.Entries[0].Name != "c.txt" {
		t.Fatalf("deep/er: %d %+v", c, lr)
	}
	if *lr.Parent != zp+"!/deep" {
		t.Errorf("parent %q", *lr.Parent)
	}
	// errors
	var er errResp
	if c := f.get("/api/list", q("path", zp+"!/nope"), &er); c != 404 {
		t.Errorf("missing inner: %d", c)
	}
	if c := f.get("/api/list", q("path", zp+"!/readme.txt"), &er); c != 400 {
		t.Errorf("list file: %d", c)
	}
}

func TestArchiveTreeTextRawInfoSearch(t *testing.T) {
	f := newFixture(t)
	zp := sampleZip(t, f)

	var tr struct {
		Children []treeNode `json:"children"`
	}
	if c := f.get("/api/tree", q("path", zp+"!/"), &tr); c != 200 {
		t.Fatal(c)
	}
	if len(tr.Children) != 2 || tr.Children[0].Name != "deep" || !tr.Children[0].HasChildren ||
		tr.Children[1].Name != "docs" || tr.Children[1].HasChildren {
		t.Errorf("tree: %+v", tr.Children)
	}

	txt, c := f.text(zp+"!/readme.txt", "")
	if c != 200 || txt.Text != "hello zip" || txt.Binary {
		t.Errorf("text: %d %+v", c, txt)
	}
	txt, _ = f.text(zp+"!/bin.dat", "")
	if !txt.Binary {
		t.Error("bin.dat not binary")
	}
	if _, c := f.text(zp+"!/docs", ""); c != 400 {
		t.Errorf("text dir: %d", c)
	}

	for _, inner := range []string{"docs/a.md", "readme.txt"} { // stored + deflated
		rec := f.do("GET", "/api/raw", q("path", zp+"!/"+inner), map[string]string{"Range": "bytes=1-3"})
		if rec.Code != http.StatusPartialContent {
			t.Fatalf("%s raw: %d %s", inner, rec.Code, rec.Body.String())
		}
		want := map[string]string{"docs/a.md": " A\n", "readme.txt": "ell"}[inner]
		if rec.Body.String() != want {
			t.Errorf("%s range: %q", inner, rec.Body.String())
		}
	}
	rec := f.do("GET", "/api/raw", q("path", zp+"!/readme.txt"), nil)
	if rec.Body.String() != "hello zip" || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain") ||
		rec.Header().Get("Content-Security-Policy") == "" {
		t.Errorf("raw: %q %v", rec.Body.String(), rec.Header())
	}
	if rec := f.do("GET", "/api/raw", q("path", zp+"!/link"), nil); rec.Code != 400 {
		t.Errorf("raw symlink: %d", rec.Code)
	}

	var info infoResp
	if c := f.get("/api/info", q("path", zp+"!/"), &info); c != 200 {
		t.Fatal(c)
	}
	// readme, docs, docs/a.md, deep, deep/er, deep/er/c.txt, .hidden, __MACOSX, __MACOSX/._readme, bin.dat, link
	if info.Items != 11 || info.Size != int64(9+4+13+1+4+3) || !info.Entry.IsDir || info.Entry.Name != "x.zip" {
		t.Errorf("info root: %+v", info)
	}
	info = infoResp{}
	f.get("/api/info", q("path", zp+"!/docs/a.md"), &info)
	if info.Items != 1 || info.Size != 4 || info.Entry.Path != zp+"!/docs/a.md" {
		t.Errorf("info file: %+v", info)
	}

	var sr struct {
		Entries []Entry `json:"entries"`
	}
	if c := f.get("/api/search", q("path", zp+"!/", "q", "TXT"), &sr); c != 200 {
		t.Fatal(c)
	}
	if got := strings.Join(names(sr.Entries), ","); !sameSet(strings.Split(got, ","), []string{"readme.txt", "c.txt"}) {
		t.Errorf("search: %s", got)
	}
}

func TestArchiveTarAndTgz(t *testing.T) {
	f := newFixture(t)
	ents := []arcEnt{
		{name: "./"},
		{name: "./top.txt", body: "top"},
		{name: "./dir/"},
		{name: "./dir/n.txt", body: "nested", mode: 0o600},
		{name: "./dir/dup.txt", body: "old"},
		{name: "./dir/dup.txt", body: "new"}, // later member wins
		{name: "./dir/hl.txt", body: "hardlink:dir/n.txt"},
		{name: "./sym", symlink: "top.txt"},
	}
	for _, name := range []string{"a.tar", "a.tgz", "b.tar.gz"} {
		p := makeTar(t, filepath.Join(f.root, name), name != "a.tar", ents)
		var lr listResp
		if c := f.get("/api/list", q("path", p+"!/dir"), &lr); c != 200 {
			t.Fatalf("%s: %d", name, c)
		}
		if got := strings.Join(names(lr.Entries), ","); got != "dup.txt,hl.txt,n.txt" {
			t.Errorf("%s: %s", name, got)
		}
		for path, want := range map[string]string{"top.txt": "top", "dir/n.txt": "nested", "dir/dup.txt": "new", "dir/hl.txt": "nested"} {
			txt, c := f.text(p+"!/"+path, "")
			if c != 200 || txt.Text != want {
				t.Errorf("%s %s: %d %q", name, path, c, txt.Text)
			}
		}
		// copy the whole dir out; tar stream extraction in one pass
		out := f.mkdir("out-" + name)
		var or opResp
		f.post("/api/copy", map[string]any{"sources": []string{p + "!/dir"}, "dest": out}, &or)
		if len(or.Results) != 1 || or.Results[0].Error != "" {
			t.Fatalf("copy: %+v", or)
		}
		for rel, want := range map[string]string{"dir/n.txt": "nested", "dir/dup.txt": "new", "dir/hl.txt": "nested"} {
			b, err := os.ReadFile(filepath.Join(out, rel))
			if err != nil || string(b) != want {
				t.Errorf("%s extracted %s: %q %v", name, rel, b, err)
			}
		}
		fi, _ := os.Stat(filepath.Join(out, "dir/n.txt"))
		if fi.Mode().Perm() != 0o600 || !fi.ModTime().Equal(arcTime) {
			t.Errorf("mode/mtime: %v %v", fi.Mode(), fi.ModTime())
		}
	}
	// a .tar that is actually gzip-compressed is sniffed
	gzAsTar := makeTar(t, filepath.Join(f.root, "fake.tar"), true, ents)
	if txt, c := f.text(gzAsTar+"!/top.txt", ""); c != 200 || txt.Text != "top" {
		t.Errorf("sniff: %d %+v", c, txt)
	}
}

func TestArchiveZipSlip(t *testing.T) {
	f := newFixture(t)
	inner := f.mkdir("work")
	zp := makeZip(t, filepath.Join(inner, "evil.zip"), []arcEnt{
		{name: "../evil.txt", body: "x"},
		{name: "/abs.txt", body: "x"},
		{name: "ok/../../up.txt", body: "x"},
		{name: "..\\win.txt", body: "x"},
		{name: "good.txt", body: "fine"},
		{name: "sub/link", symlink: "/etc"},
		{name: "sub/link/passwd", body: "pwned"}, // must not be written through the symlink
	})
	var lr listResp
	f.get("/api/list", q("path", zp+"!/", "hidden", "1"), &lr)
	if got := strings.Join(names(lr.Entries), ","); got != "sub,good.txt" {
		t.Errorf("entries: %s", got)
	}
	out := f.mkdir("work/out")
	var res struct {
		Path  string `json:"path"`
		Count int    `json:"count"`
	}
	if c := f.post("/api/extract", map[string]any{"archive": zp, "dest": out, "mode": "folder"}, &res); c != 200 {
		t.Fatalf("extract: %d", c)
	}
	for _, p := range []string{filepath.Join(inner, "evil.txt"), filepath.Join(f.root, "evil.txt"), "/abs.txt",
		filepath.Join(inner, "up.txt"), filepath.Join(out, "up.txt"), filepath.Join(inner, "win.txt")} {
		if exists(p) {
			t.Errorf("zip-slip wrote %s", p)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(res.Path, "good.txt")); string(b) != "fine" {
		t.Error("good.txt missing")
	}
	// "sub/link/passwd" conflicts with the symlink member and is dropped;
	// the symlink is created last, so nothing was written through it.
	if fi, err := os.Lstat(filepath.Join(res.Path, "sub", "link")); err != nil || fi.Mode()&fs.ModeSymlink == 0 {
		t.Errorf("symlink: %v %v", fi, err)
	}
	if b, _ := os.ReadFile("/etc/passwd"); strings.Contains(string(b), "pwned") {
		t.Error("wrote through symlink")
	}
}

func TestNormalizeMemberName(t *testing.T) {
	cases := []struct {
		in           string
		clean        string
		ok, unsafe   bool
		allowBackslh bool
	}{
		{"a/b.txt", "a/b.txt", true, false, false},
		{"./a//b/", "a/b", true, false, false},
		{"./", "", false, false, false},
		{"../x", "", false, true, false},
		{"a/../../x", "", false, true, false},
		{"/etc/passwd", "", false, true, false},
		{"a\x00b", "", false, true, false},
		{"..\\x", "", false, true, true},
		{"C:/x", "", false, true, false},
		{"a\\b", "a\\b", true, false, false},
		{"a\\b", "a/b", true, false, true},
	}
	for _, c := range cases {
		clean, ok, unsafe := normalizeMemberName(c.in, c.allowBackslh)
		if clean != c.clean || ok != c.ok || unsafe != c.unsafe {
			t.Errorf("%q: %q %v %v", c.in, clean, ok, unsafe)
		}
	}
}

func TestArchiveReadOnlyGuard(t *testing.T) {
	f := newFixture(t)
	zp := sampleZip(t, f)
	real := f.write("real.txt", "r")
	vdir := zp + "!/docs"
	vfile := zp + "!/readme.txt"
	cases := []struct {
		path string
		body any
	}{
		{"/api/mkdir", map[string]any{"path": vdir, "name": "x"}},
		{"/api/newfile", map[string]any{"path": zp + "!/", "name": "x.txt"}},
		{"/api/rename", map[string]any{"path": vfile, "newName": "y.txt"}},
		{"/api/copy", map[string]any{"sources": []string{real}, "dest": vdir}},
		{"/api/move", map[string]any{"sources": []string{real}, "dest": vdir}},
		{"/api/compress", map[string]any{"sources": []string{real}, "dest": vdir}},
		{"/api/extract", map[string]any{"archive": zp, "dest": vdir}},
		{"/api/terminal", map[string]any{"path": vdir}},
	}
	for _, c := range cases {
		var er errResp
		if code := f.post(c.path, c.body, &er); code != 400 || er.Error != ReadOnlyMsg {
			t.Errorf("%s: %d %q", c.path, code, er.Error)
		}
	}
	// per-item errors
	var or opResp
	f.post("/api/trash", map[string]any{"paths": []string{vfile}}, &or)
	if or.Results[0].Error != ReadOnlyMsg {
		t.Errorf("trash: %+v", or)
	}
	f.post("/api/move", map[string]any{"sources": []string{vfile}, "dest": f.root}, &or)
	if or.Results[0].Error != ReadOnlyMsg {
		t.Errorf("move out: %+v", or)
	}
	// the archive itself is still a normal file
	if !exists(zp) || f.changes() != nil {
		t.Error("archive touched or change notified")
	}
	// open on a file inside the archive extracts to temp; reveal targets the archive
	if c := f.post("/api/open", map[string]any{"path": vfile}, nil); c != 200 {
		t.Errorf("open inner: %d", c)
	}
	if c := f.post("/api/reveal", map[string]any{"path": vfile}, nil); c != 200 {
		t.Errorf("reveal inner: %d", c)
	}
}

func TestArchiveCopyOutAndConflicts(t *testing.T) {
	f := newFixture(t)
	zp := sampleZip(t, f)
	dest := f.mkdir("dest")
	f.write("dest/readme.txt", "existing")
	f.changes()
	var or opResp
	f.post("/api/copy", map[string]any{"sources": []string{zp + "!/readme.txt", zp + "!/docs", zp + "!/"}, "dest": dest}, &or)
	if len(or.Results) != 3 {
		t.Fatalf("%+v", or)
	}
	want := []string{filepath.Join(dest, "readme 2.txt"), filepath.Join(dest, "docs"), filepath.Join(dest, "x")}
	for i, r := range or.Results {
		if r.Error != "" || r.Target != want[i] {
			t.Errorf("result %d: %+v", i, r)
		}
	}
	if b, _ := os.ReadFile(want[0]); string(b) != "hello zip" {
		t.Errorf("content %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(want[1], "a.md")); string(b) != "# A\n" {
		t.Errorf("docs/a.md %q", b)
	}
	if fi, _ := os.Stat(want[0]); !fi.ModTime().Equal(arcTime) {
		t.Errorf("mtime %v", fi.ModTime())
	}
	// whole archive: __MACOSX dropped, deep/er synthesized, symlink recreated
	if exists(filepath.Join(want[2], "__MACOSX")) || !exists(filepath.Join(want[2], "deep/er/c.txt")) {
		t.Error("whole archive copy layout")
	}
	if l, err := os.Readlink(filepath.Join(want[2], "link")); err != nil || l != "readme.txt" {
		t.Errorf("symlink %q %v", l, err)
	}
	if ch := f.changes(); !sameSet(ch, []string{dest}) {
		t.Errorf("changes %v", ch)
	}
	// undo trashes the three copies
	var ur struct {
		Label string `json:"label"`
	}
	if c := f.post("/api/undo", map[string]any{}, &ur); c != 200 || ur.Label != "Copy 3 items" {
		t.Fatalf("undo: %d %+v", c, ur)
	}
	for _, p := range want {
		if exists(p) {
			t.Errorf("not undone: %s", p)
		}
	}
}

func TestArchiveUnsupportedAndResolver(t *testing.T) {
	f := newFixture(t)
	restore := setBsdtarPath("")
	defer restore()
	txt := f.write("a.txt", "x")
	sz := f.write("s.7z", "not really")
	var er errResp
	if c := f.get("/api/list", q("path", txt+"!/"), &er); c != 415 {
		t.Errorf("txt: %d", c)
	}
	if c := f.get("/api/list", q("path", sz+"!/"), &er); c != 415 {
		t.Errorf("7z without bsdtar: %d", c)
	}
	var lr listResp
	f.get("/api/list", q("path", f.root), &lr)
	for _, e := range lr.Entries {
		if e.Name == "s.7z" && e.Archive {
			t.Error("7z flagged without bsdtar")
		}
	}
	// a real folder whose name contains "!" is not an archive path
	d := f.mkdir("wow!/sub")
	f.write("wow!/sub/f.txt", "y")
	if c := f.get("/api/list", q("path", d), &lr); c != 200 || len(lr.Entries) != 1 {
		t.Errorf("bang dir: %d %+v", c, lr)
	}
	// "!" inside a real path before the archive
	zp := makeZip(t, filepath.Join(f.root, "wow!", "in.zip"), []arcEnt{{name: "k.txt", body: "k"}})
	if txt, c := f.text(zp+"!/k.txt", ""); c != 200 || txt.Text != "k" {
		t.Errorf("zip under bang dir: %d", c)
	}
	// corrupt zip → 400
	bad := f.write("bad.zip", "garbage")
	if c := f.get("/api/list", q("path", bad+"!/"), &er); c != 400 || !strings.Contains(er.Error, "Can't read the archive") {
		t.Errorf("corrupt: %d %q", c, er.Error)
	}
}

func TestArchiveCacheInvalidationAndLimits(t *testing.T) {
	f := newFixture(t)
	zp := makeZip(t, filepath.Join(f.root, "c.zip"), []arcEnt{{name: "one.txt", body: "1"}})
	if txt, _ := f.text(zp+"!/one.txt", ""); txt.Text != "1" {
		t.Fatal(txt)
	}
	makeZip(t, zp, []arcEnt{{name: "two.txt", body: "22"}})
	later := time.Now().Add(5 * time.Second)
	os.Chtimes(zp, later, later)
	var lr listResp
	f.get("/api/list", q("path", zp+"!/"), &lr)
	if got := strings.Join(names(lr.Entries), ","); got != "two.txt" {
		t.Errorf("stale cache: %s", got)
	}
	// LRU bound
	for i := 0; i < archCacheSize+3; i++ {
		p := makeZip(t, filepath.Join(f.root, "lru", string(rune('a'+i))+".zip"), []arcEnt{{name: "f", body: "x"}})
		f.get("/api/list", q("path", p+"!/"), &lr)
	}
	if n := len(f.api.archives().list); n != archCacheSize {
		t.Errorf("cache size %d", n)
	}
	// entry cap
	old := archMaxEntries
	archMaxEntries = 3
	defer func() { archMaxEntries = old }()
	many := makeZip(t, filepath.Join(f.root, "many.zip"), []arcEnt{{name: "1"}, {name: "2"}, {name: "3"}, {name: "4"}})
	var er errResp
	if c := f.get("/api/list", q("path", many+"!/"), &er); c != 400 || !strings.Contains(er.Error, "too many items") {
		t.Errorf("cap: %d %q", c, er.Error)
	}
}

func TestCP437Names(t *testing.T) {
	f := newFixture(t)
	// "Přehled.txt" is not representable in CP437; use "Gr\x81\xe1e.txt" = "Grüße.txt"
	zp := makeZip(t, filepath.Join(f.root, "dos.zip"), []arcEnt{{name: "Gr\x81\xe1e.txt", body: "x", rawName: true}})
	var lr listResp
	f.get("/api/list", q("path", zp+"!/"), &lr)
	if len(lr.Entries) != 1 || lr.Entries[0].Name != "Grüße.txt" {
		t.Errorf("cp437: %+v", lr.Entries)
	}
	if decodeCP437("a\x84\x9a") != "aäÜ" {
		t.Error("decodeCP437")
	}
}

func TestArchiveBranchView(t *testing.T) {
	f := newFixture(t)
	zp := sampleZip(t, f)
	var br struct {
		Entries   []branchEntry `json:"entries"`
		Truncated bool          `json:"truncated"`
	}
	if c := f.get("/api/list", q("path", zp+"!/", "recursive", "1"), &br); c != 200 {
		t.Fatal(c)
	}
	got := []string{}
	for _, e := range br.Entries {
		got = append(got, e.Dir+"|"+e.Name)
	}
	if strings.Join(got, ",") != "|bin.dat,|link,|readme.txt,deep/er|c.txt,docs|a.md" {
		t.Errorf("branch: %v", got)
	}
}
