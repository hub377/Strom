package fsapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"strom/internal/platform"
)

type fixture struct {
	t     *testing.T
	root  string
	trash string
	api   *API
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	root := t.TempDir()
	trash := t.TempDir()
	p := platform.NewTest(nil)
	p.Dir = trash
	f := &fixture{t: t, root: root, trash: trash, api: New(Options{Platform: p, Home: root, ConfigDir: t.TempDir()})}
	// stop background work (Strom Mind, passage indexing, watchers) before the
	// temp dirs are removed — cleanups run in reverse order of registration
	t.Cleanup(f.api.Close)
	return f
}

func (f *fixture) write(rel, content string) string {
	f.t.Helper()
	p := filepath.Join(f.root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
	return p
}

func (f *fixture) mkdir(rel string) string {
	f.t.Helper()
	p := filepath.Join(f.root, rel)
	if err := os.MkdirAll(p, 0o755); err != nil {
		f.t.Fatal(err)
	}
	return p
}

func (f *fixture) get(path string, q url.Values, out any) int {
	f.t.Helper()
	req := httptest.NewRequest(http.MethodGet, path+"?"+q.Encode(), nil)
	rec := httptest.NewRecorder()
	f.api.ServeHTTP(rec, req)
	if out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			f.t.Fatalf("%s: bad json %q: %v", path, rec.Body.String(), err)
		}
	}
	return rec.Code
}

func (f *fixture) post(path string, body any, out any) int {
	f.t.Helper()
	if r, ok := out.(*opResp); ok {
		*r = opResp{}
	}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
	rec := httptest.NewRecorder()
	f.api.ServeHTTP(rec, req)
	if out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			f.t.Fatalf("%s: bad json %q: %v", path, rec.Body.String(), err)
		}
	}
	return rec.Code
}

type listResp struct {
	Path    string  `json:"path"`
	Parent  *string `json:"parent"`
	Entries []Entry `json:"entries"`
}

type opResp struct {
	Results []opResult `json:"results"`
	Error   string     `json:"error"`
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

func TestList(t *testing.T) {
	f := newFixture(t)
	f.write("Report.pdf", "12345")
	f.write("notes.txt", "x")
	f.write(".hidden", "x")
	f.write("weird.xyz", "x")
	f.write("Makefile", "x")
	f.mkdir("Folder")
	f.mkdir("Safari.app/Contents")
	os.Symlink(filepath.Join(f.root, "Folder"), filepath.Join(f.root, "link-to-dir"))
	os.Symlink(filepath.Join(f.root, "nope"), filepath.Join(f.root, "broken"))

	var r listResp
	if code := f.get("/api/list", url.Values{"path": {f.root}}, &r); code != 200 {
		t.Fatalf("status %d", code)
	}
	if r.Parent == nil || *r.Parent != filepath.Dir(f.root) {
		t.Errorf("parent = %v", r.Parent)
	}
	by := map[string]Entry{}
	for _, e := range r.Entries {
		by[e.Name] = e
	}
	if _, ok := by[".hidden"]; ok {
		t.Error("hidden file listed with hidden=0")
	}
	if e := by["Report.pdf"]; e.Kind != "PDF document" || e.Size != 5 || e.Ext != "pdf" || e.IsDir || e.Mtime == 0 {
		t.Errorf("Report.pdf = %+v", e)
	}
	if e := by["notes.txt"]; e.Kind != "Plain text" {
		t.Errorf("notes.txt kind = %q", e.Kind)
	}
	if e := by["weird.xyz"]; e.Kind != "XYZ file" {
		t.Errorf("weird.xyz kind = %q", e.Kind)
	}
	if e := by["Makefile"]; e.Kind != "Document" {
		t.Errorf("Makefile kind = %q", e.Kind)
	}
	if e := by["Folder"]; !e.IsDir || e.Kind != "Folder" || e.Size != 0 {
		t.Errorf("Folder = %+v", e)
	}
	if e := by["Safari.app"]; e.IsDir || !e.IsPackage || e.Kind != "Application" {
		t.Errorf("Safari.app = %+v", e)
	}
	if e := by["link-to-dir"]; !e.IsDir || !e.IsSymlink {
		t.Errorf("link-to-dir = %+v", e)
	}
	if e := by["broken"]; e.IsDir || !e.IsSymlink {
		t.Errorf("broken = %+v", e)
	}
	// folders first
	if !r.Entries[0].IsDir {
		t.Errorf("first entry is not a folder: %+v", r.Entries[0])
	}

	f.get("/api/list", url.Values{"path": {f.root}, "hidden": {"1"}}, &r)
	found := false
	for _, e := range r.Entries {
		if e.Name == ".hidden" && e.Hidden {
			found = true
		}
	}
	if !found {
		t.Error("hidden file missing with hidden=1")
	}

	if code := f.get("/api/list", url.Values{"path": {filepath.Join(f.root, "missing")}}, nil); code != 404 {
		t.Errorf("missing dir status %d", code)
	}
	if code := f.get("/api/list", url.Values{"path": {"relative/path"}}, nil); code != 400 {
		t.Errorf("relative path status %d", code)
	}
	if code := f.get("/api/list", url.Values{"path": {filepath.Join(f.root, "notes.txt")}}, nil); code != 400 {
		t.Errorf("file path status %d", code)
	}
	var rr listResp
	f.get("/api/list", url.Values{"path": {"/"}}, &rr)
	if rr.Parent != nil {
		t.Errorf("parent of / = %v", *rr.Parent)
	}
	// ~ expansion uses Home
	f.get("/api/list", url.Values{"path": {"~"}}, &rr)
	if rr.Path != f.root {
		t.Errorf("~ expanded to %q", rr.Path)
	}
}

func TestTreeHasChildren(t *testing.T) {
	f := newFixture(t)
	f.mkdir("a/sub")
	f.mkdir("B")              // empty
	f.write("c/file.txt", "") // only files
	f.mkdir("d/X.app/Contents")
	f.mkdir("e/.hiddendir")
	f.mkdir("Tool.app/Contents")
	f.mkdir(".secret/inner")
	f.write("plain.txt", "")
	f.mkdir("f")
	os.Symlink(filepath.Join(f.root, "a"), filepath.Join(f.root, "f", "linkdir"))

	var r struct {
		Children []treeNode `json:"children"`
	}
	if code := f.get("/api/tree", url.Values{"path": {f.root}}, &r); code != 200 {
		t.Fatalf("status %d", code)
	}
	got := map[string]bool{}
	var names []string
	for _, c := range r.Children {
		got[c.Name] = c.HasChildren
		names = append(names, c.Name)
	}
	want := []string{"a", "B", "c", "d", "e", "f"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("children = %v, want %v", names, want)
	}
	exp := map[string]bool{"a": true, "B": false, "c": false, "d": false, "e": false, "f": true}
	for k, v := range exp {
		if got[k] != v {
			t.Errorf("%s hasChildren = %v, want %v", k, got[k], v)
		}
	}
	f.get("/api/tree", url.Values{"path": {f.root}, "hidden": {"1"}}, &r)
	got = map[string]bool{}
	for _, c := range r.Children {
		got[c.Name] = c.HasChildren
	}
	if !got["e"] || !got[".secret"] {
		t.Errorf("with hidden=1: %v", got)
	}
}

func TestTreeScanLimit(t *testing.T) {
	f := newFixture(t)
	for i := 0; i < treeScanLimit+10; i++ {
		f.write(filepath.Join("many", "f"+strconv.Itoa(i)), "")
	}
	if !hasSubdirs(filepath.Join(f.root, "many"), false) {
		t.Error("expected assumed true after scan limit")
	}
}

func TestSearch(t *testing.T) {
	f := newFixture(t)
	f.write("Report-2024.pdf", "")
	f.write("deep/er/old_report.txt", "")
	f.write(".hid/report.md", "")
	f.write("App.app/Contents/report.plist", "")
	f.mkdir("Reports")
	f.write("other.txt", "")

	var r struct {
		Entries   []Entry `json:"entries"`
		Truncated bool    `json:"truncated"`
		Q         string  `json:"q"`
	}
	if code := f.get("/api/search", url.Values{"path": {f.root}, "q": {"REPORT"}}, &r); code != 200 {
		t.Fatalf("status %d", code)
	}
	var names []string
	for _, e := range r.Entries {
		names = append(names, e.Name)
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "Report-2024.pdf,Reports,old_report.txt" {
		t.Errorf("results = %v", names)
	}
	if r.Truncated || r.Q != "REPORT" {
		t.Errorf("truncated=%v q=%q", r.Truncated, r.Q)
	}

	f.get("/api/search", url.Values{"path": {f.root}, "q": {"report"}, "hidden": {"1"}}, &r)
	if len(r.Entries) != 4 {
		t.Errorf("hidden=1 results = %d", len(r.Entries))
	}

	f.get("/api/search", url.Values{"path": {f.root}, "q": {"report"}, "limit": {"2"}}, &r)
	if len(r.Entries) != 2 || !r.Truncated {
		t.Errorf("limit: n=%d truncated=%v", len(r.Entries), r.Truncated)
	}

	if code := f.get("/api/search", url.Values{"path": {f.root}, "q": {""}}, nil); code != 400 {
		t.Errorf("empty q status %d", code)
	}

	// time budget
	f2 := newFixture(t)
	f2.api.opts.SearchBudget = time.Nanosecond
	f2.write("a/b/c/x.txt", "")
	f2.get("/api/search", url.Values{"path": {f2.root}, "q": {"x"}}, &r)
	if !r.Truncated {
		t.Error("expected truncated with tiny budget")
	}
}

func TestMkdirAndNewFileSuffixing(t *testing.T) {
	f := newFixture(t)
	var r struct {
		Path string `json:"path"`
	}
	for i, want := range []string{"New folder", "New folder 2", "New folder 3"} {
		if code := f.post("/api/mkdir", createReq{f.root, "New folder"}, &r); code != 200 {
			t.Fatalf("mkdir %d status %d", i, code)
		}
		if r.Path != filepath.Join(f.root, want) {
			t.Errorf("mkdir %d = %q", i, r.Path)
		}
		if fi, err := os.Stat(r.Path); err != nil || !fi.IsDir() {
			t.Errorf("not created: %v", err)
		}
	}
	for i, want := range []string{"New text document.txt", "New text document 2.txt", "New text document 3.txt"} {
		f.post("/api/newfile", createReq{f.root, "New text document.txt"}, &r)
		if r.Path != filepath.Join(f.root, want) {
			t.Errorf("newfile %d = %q", i, r.Path)
		}
	}
	if code := f.post("/api/mkdir", createReq{f.root, "a/b"}, nil); code != 400 {
		t.Errorf("slash name status %d", code)
	}
	if code := f.post("/api/mkdir", createReq{filepath.Join(f.root, "missing"), "x"}, nil); code != 404 {
		t.Errorf("missing parent status %d", code)
	}
}

func TestRename(t *testing.T) {
	f := newFixture(t)
	a := f.write("a.txt", "a")
	f.write("b.txt", "b")
	var r struct {
		Path  string `json:"path"`
		Error string `json:"error"`
	}
	if code := f.post("/api/rename", map[string]string{"path": a, "newName": "b.txt"}, &r); code != 409 || r.Error == "" {
		t.Errorf("conflict status %d err %q", code, r.Error)
	}
	if code := f.post("/api/rename", map[string]string{"path": a, "newName": ""}, nil); code != 400 {
		t.Errorf("empty status %d", code)
	}
	if code := f.post("/api/rename", map[string]string{"path": a, "newName": "x/y"}, nil); code != 400 {
		t.Errorf("slash status %d", code)
	}
	if code := f.post("/api/rename", map[string]string{"path": a, "newName": "c.txt"}, &r); code != 200 || r.Path != filepath.Join(f.root, "c.txt") {
		t.Errorf("rename status %d path %q", code, r.Path)
	}
	if exists(a) || !exists(filepath.Join(f.root, "c.txt")) {
		t.Error("rename did not happen")
	}
	if code := f.post("/api/rename", map[string]string{"path": a, "newName": "d.txt"}, nil); code != 404 {
		t.Errorf("missing status %d", code)
	}
}

func TestCopy(t *testing.T) {
	f := newFixture(t)
	src := f.write("src/doc.txt", "hello")
	old := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	os.Chtimes(src, old, old)
	os.Chmod(src, 0o600)
	f.write("src/tree/inner/x.md", "x")
	dst := f.mkdir("dst")
	f.write("dst/doc.txt", "existing")

	var r opResp
	f.post("/api/copy", transferReq{[]string{src, filepath.Join(f.root, "src", "tree")}, dst}, &r)
	if len(r.Results) != 2 {
		t.Fatalf("results %+v", r)
	}
	if r.Results[0].Error != "" || r.Results[0].Target != filepath.Join(dst, "doc 2.txt") {
		t.Errorf("result0 %+v", r.Results[0])
	}
	b, _ := os.ReadFile(filepath.Join(dst, "doc 2.txt"))
	if string(b) != "hello" {
		t.Errorf("content %q", b)
	}
	fi, _ := os.Stat(filepath.Join(dst, "doc 2.txt"))
	if !fi.ModTime().Equal(old) || fi.Mode().Perm() != 0o600 {
		t.Errorf("mtime %v mode %v", fi.ModTime(), fi.Mode())
	}
	if !exists(filepath.Join(dst, "tree", "inner", "x.md")) {
		t.Error("recursive copy missing")
	}
	// copy again -> "doc 3.txt", "tree 2"
	f.post("/api/copy", transferReq{[]string{src, filepath.Join(f.root, "src", "tree")}, dst}, &r)
	if r.Results[0].Target != filepath.Join(dst, "doc 3.txt") || r.Results[1].Target != filepath.Join(dst, "tree 2") {
		t.Errorf("second copy %+v", r.Results)
	}
	// copy into same folder -> "doc 2.txt" next to it
	f.post("/api/copy", transferReq{[]string{src}, filepath.Join(f.root, "src")}, &r)
	if r.Results[0].Target != filepath.Join(f.root, "src", "doc 2.txt") {
		t.Errorf("same-dir copy %+v", r.Results)
	}
	// into itself
	srcDir := filepath.Join(f.root, "src")
	f.post("/api/copy", transferReq{[]string{srcDir}, filepath.Join(srcDir, "tree", "inner")}, &r)
	if r.Results[0].Error == "" {
		t.Errorf("copy into descendant allowed: %+v", r.Results)
	}
	f.post("/api/copy", transferReq{[]string{srcDir}, srcDir}, &r)
	if r.Results[0].Error == "" {
		t.Errorf("copy into itself allowed: %+v", r.Results)
	}
	// missing source reported per item
	f.post("/api/copy", transferReq{[]string{filepath.Join(f.root, "nope")}, dst}, &r)
	if r.Results[0].Error == "" {
		t.Error("missing source not reported")
	}
	if code := f.post("/api/copy", transferReq{[]string{src}, filepath.Join(f.root, "nodest")}, nil); code != 404 {
		t.Errorf("missing dest status %d", code)
	}
}

func TestMove(t *testing.T) {
	f := newFixture(t)
	a := f.write("a.txt", "a")
	dir := f.mkdir("folder/sub")
	folder := filepath.Join(f.root, "folder")
	f.write("folder/a.txt", "other")

	var r opResp
	f.post("/api/move", transferReq{[]string{a}, folder}, &r)
	if r.Results[0].Error != "" || r.Results[0].Target != filepath.Join(folder, "a 2.txt") || exists(a) {
		t.Errorf("move conflict %+v", r.Results)
	}
	// same dir no-op
	b := filepath.Join(folder, "a.txt")
	f.post("/api/move", transferReq{[]string{b}, folder}, &r)
	if r.Results[0].Error != "" || r.Results[0].Target != b || !exists(b) {
		t.Errorf("no-op move %+v", r.Results)
	}
	// into itself / descendant
	f.post("/api/move", transferReq{[]string{folder}, dir}, &r)
	if r.Results[0].Error == "" || !exists(dir) {
		t.Errorf("move into descendant allowed %+v", r.Results)
	}
	f.post("/api/move", transferReq{[]string{folder}, folder}, &r)
	if r.Results[0].Error == "" {
		t.Errorf("move into itself %+v", r.Results)
	}
	// move a folder somewhere valid
	other := f.mkdir("other")
	f.post("/api/move", transferReq{[]string{folder}, other}, &r)
	if r.Results[0].Error != "" || !exists(filepath.Join(other, "folder", "sub")) {
		t.Errorf("folder move %+v", r.Results)
	}
}

func TestTrashTestMode(t *testing.T) {
	f := newFixture(t)
	a := f.write("x.txt", "1")
	var r opResp
	f.post("/api/trash", map[string][]string{"paths": {a}}, &r)
	if r.Results[0].Error != "" || exists(a) || !exists(filepath.Join(f.trash, "x.txt")) {
		t.Errorf("trash %+v", r.Results)
	}
	a = f.write("x.txt", "2")
	f.post("/api/trash", map[string][]string{"paths": {a, filepath.Join(f.root, "missing")}}, &r)
	if r.Results[0].Target != filepath.Join(f.trash, "x 2.txt") || !exists(r.Results[0].Target) {
		t.Errorf("unique trash name %+v", r.Results)
	}
	if r.Results[1].Error == "" {
		t.Error("missing path not reported")
	}
}

func TestOpenRevealTerminal(t *testing.T) {
	f := newFixture(t)
	a := f.write("x.txt", "1")
	var r map[string]any
	if code := f.post("/api/open", map[string]string{"path": a}, &r); code != 200 || r["ok"] != true {
		t.Errorf("open %d %v", code, r)
	}
	if code := f.post("/api/reveal", map[string]string{"path": a}, nil); code != 200 {
		t.Errorf("reveal %d", code)
	}
	if code := f.post("/api/terminal", map[string]string{"path": f.root}, nil); code != 200 {
		t.Errorf("terminal %d", code)
	}
	if code := f.post("/api/open", map[string]string{"path": filepath.Join(f.root, "nope")}, nil); code != 404 {
		t.Errorf("open missing %d", code)
	}
	if code := f.get("/api/open", nil, nil); code != 405 {
		t.Errorf("GET open %d", code)
	}
}

func TestPlacesAndPing(t *testing.T) {
	f := newFixture(t)
	f.mkdir("Desktop")
	f.mkdir("Documents")
	pinged := false
	f.api.opts.OnPing = func() { pinged = true }
	var p map[string]any
	if code := f.get("/api/ping", nil, &p); code != 200 || p["ok"] != true || !pinged {
		t.Errorf("ping %d %v %v", code, p, pinged)
	}
	var r struct {
		Home     string    `json:"home"`
		Sections []section `json:"sections"`
	}
	f.get("/api/places", nil, &r)
	if r.Home != f.root || len(r.Sections) != 4 {
		t.Fatalf("places %+v", r)
	}
	q := r.Sections[0]
	if q.ID != "quick" || len(q.Items) < 2 || q.Items[0].Name != "Desktop" || q.Items[0].Icon != "desktop" || q.Items[1].Name != "Documents" {
		t.Errorf("quick %+v", q)
	}
	if c := r.Sections[1]; c.ID != "cloud" || c.Items == nil || len(c.Items) != 0 {
		t.Errorf("cloud %+v", c)
	}
	m := r.Sections[2]
	if m.ID != "mac" || m.Items[0].Path != "/" || m.Items[1].Path != f.root || m.Items[1].Icon != "home" {
		t.Errorf("mac %+v", m)
	}
	if r.Sections[3].ID != "volumes" || r.Sections[3].Items == nil {
		t.Errorf("volumes %+v", r.Sections[3])
	}
}

func TestListVolumesSkipsRootLink(t *testing.T) {
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "USB"), 0o755)
	os.Symlink("/", filepath.Join(dir, "Macintosh HD"))
	v := listVolumes(dir)
	if len(v) != 1 || v[0].Name != "USB" || v[0].Icon != "volume" {
		t.Errorf("volumes %+v", v)
	}
}

func TestGuard(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	h := Guard("secret", 4321, ok)
	cases := []struct {
		host, path, token string
		want              int
	}{
		{"127.0.0.1:4321", "/api/ping", "secret", 200},
		{"localhost:4321", "/api/ping", "secret", 200},
		{"127.0.0.1:4321", "/api/ping", "", 403},
		{"127.0.0.1:4321", "/api/ping", "wrong", 403},
		{"evil.com:4321", "/api/ping", "secret", 403},
		{"127.0.0.1:9999", "/api/ping", "secret", 403},
		{"evil.com", "/", "", 403},
		{"127.0.0.1:4321", "/", "", 200},
		{"127.0.0.1:4321", "/app.js", "", 200},
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodGet, c.path, nil)
		req.Host = c.host
		if c.token != "" {
			req.Header.Set("X-Strom-Token", c.token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s %s token=%q: %d, want %d", c.host, c.path, c.token, rec.Code, c.want)
		}
		if c.want == 403 && !strings.Contains(rec.Body.String(), `"error"`) {
			t.Errorf("403 body %q", rec.Body.String())
		}
	}
}

func TestKinds(t *testing.T) {
	cases := map[string]string{
		"a.JPG": "JPEG image", "a.docx": "Word document", "a.go": "Go source", "a.png": "PNG image",
		"a.yml": "YAML document", "a.tar": "TAR archive", "a.dmg": "Disk image", "a.mov": "QuickTime movie",
		"a.md": "Markdown document", "a.xlsx": "Excel spreadsheet", "a.zip": "ZIP archive", "a.pdf": "PDF document",
	}
	for name, want := range cases {
		if got := kindFor(extOf(name), false, false); got != want {
			t.Errorf("%s: %q want %q", name, got, want)
		}
	}
}
