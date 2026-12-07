package fsapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"strom/internal/platform"
)

// ---------------------------------------------------------------- helpers (prefixed bx to avoid clashes)

type bxFix struct {
	t    *testing.T
	root string
	cfg  string
	api  *API
}

func bxNew(t *testing.T) *bxFix {
	t.Helper()
	root := t.TempDir()
	cfg := t.TempDir()
	p := platform.NewTest(nil)
	p.Dir = t.TempDir()
	return &bxFix{t: t, root: root, cfg: cfg, api: New(Options{Platform: p, Home: root, ConfigDir: cfg})}
}

func (f *bxFix) write(rel, content string) string {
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

func (f *bxFix) read(rel string) string {
	f.t.Helper()
	b, err := os.ReadFile(filepath.Join(f.root, rel))
	if err != nil {
		f.t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

func (f *bxFix) exists(rel string) bool {
	_, err := os.Lstat(filepath.Join(f.root, rel))
	return err == nil
}

func (f *bxFix) do(method, path string, body any, out any) int {
	f.t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rd)
	rec := httptest.NewRecorder()
	f.api.ServeHTTP(rec, req)
	if out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			f.t.Fatalf("%s %s: bad json %q: %v", method, path, rec.Body.String(), err)
		}
	}
	return rec.Code
}

func (f *bxFix) setMtime(rel string, t time.Time) {
	f.t.Helper()
	if err := os.Chtimes(filepath.Join(f.root, rel), t, t); err != nil {
		f.t.Fatal(err)
	}
}

type bxBR struct {
	Error   string     `json:"error"`
	Results []brResult `json:"results"`
}

// ---------------------------------------------------------------- batchrename

func TestBatchRenameSwapAndUndo(t *testing.T) {
	f := bxNew(t)
	a := f.write("a.txt", "A")
	b := f.write("b.txt", "B")
	c := f.write("sub/c.txt", "C")
	var res bxBR
	code := f.do("POST", "/api/batchrename", map[string]any{"items": []map[string]string{
		{"path": a, "newName": "b.txt"},
		{"path": b, "newName": "a.txt"},
		{"path": c, "newName": "d.txt"},
	}}, &res)
	if code != 200 || res.Error != "" {
		t.Fatalf("code %d %+v", code, res)
	}
	if f.read("a.txt") != "B" || f.read("b.txt") != "A" || f.read("sub/d.txt") != "C" || f.exists("sub/c.txt") {
		t.Fatal("swap not performed")
	}
	if len(res.Results) != 3 || res.Results[0].Source != a || res.Results[0].Target != b || res.Results[2].Target != filepath.Join(f.root, "sub/d.txt") {
		t.Fatalf("results %+v", res.Results)
	}
	// no temp files left behind
	ents, _ := os.ReadDir(f.root)
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".strom-rename-") {
			t.Fatalf("temp left: %s", e.Name())
		}
	}
	// one undo entry restores everything
	var undo struct {
		Items []UndoEntry `json:"items"`
	}
	f.do("GET", "/api/undo", nil, &undo)
	if len(undo.Items) != 1 || !strings.Contains(undo.Items[0].Label, "3") {
		t.Fatalf("undo items %+v", undo.Items)
	}
	var ur map[string]any
	if code := f.do("POST", "/api/undo", map[string]any{}, &ur); code != 200 {
		t.Fatalf("undo %d %v", code, ur)
	}
	if f.read("a.txt") != "A" || f.read("b.txt") != "B" || f.read("sub/c.txt") != "C" || f.exists("sub/d.txt") {
		t.Fatal("undo did not restore")
	}
}

func TestBatchRenameUndoConflict(t *testing.T) {
	f := bxNew(t)
	a := f.write("a.txt", "A")
	f.do("POST", "/api/batchrename", map[string]any{"items": []map[string]string{{"path": a, "newName": "x.txt"}}}, nil)
	f.write("a.txt", "new") // occupies the original name
	var ur map[string]any
	if code := f.do("POST", "/api/undo", map[string]any{}, &ur); code != 409 {
		t.Fatalf("undo should conflict: %d %v", code, ur)
	}
	if f.read("x.txt") != "A" || f.read("a.txt") != "new" {
		t.Fatal("files changed by failed undo")
	}
}

func TestBatchRenameRollback(t *testing.T) {
	f := bxNew(t)
	paths := []string{f.write("1.txt", "1"), f.write("2.txt", "2"), f.write("3.txt", "3")}
	n := 0
	orig := brRename
	brRename = func(from, to string) error {
		n++
		if n == 3 { // the cycle 1→2→3→1 takes 1→temp, 3→1, 2→3, temp→2: fail at 2→3
			return errors.New("injected failure")
		}
		return orig(from, to)
	}
	defer func() { brRename = orig }()
	var res bxBR
	code := f.do("POST", "/api/batchrename", map[string]any{"items": []map[string]string{
		{"path": paths[0], "newName": "2.txt"},
		{"path": paths[1], "newName": "3.txt"},
		{"path": paths[2], "newName": "1.txt"},
	}}, &res)
	if code != 500 || !strings.Contains(res.Error, "injected") {
		t.Fatalf("code %d %+v", code, res)
	}
	for _, r := range res.Results {
		if r.Error == "" {
			t.Fatalf("missing per-item error %+v", res.Results)
		}
	}
	if f.read("1.txt") != "1" || f.read("2.txt") != "2" || f.read("3.txt") != "3" {
		t.Fatal("rollback failed")
	}
	ents, _ := os.ReadDir(f.root)
	if len(ents) != 3 {
		t.Fatalf("leftovers: %v", ents)
	}
	var undo struct {
		Items []UndoEntry `json:"items"`
	}
	f.do("GET", "/api/undo", nil, &undo)
	if len(undo.Items) != 0 {
		t.Fatal("failed batch recorded undo")
	}
}

func TestBatchRenameValidation(t *testing.T) {
	f := bxNew(t)
	a := f.write("a.txt", "A")
	b := f.write("b.txt", "B")
	f.write("other.txt", "O")
	cases := []struct {
		name  string
		items []map[string]string
		code  int
	}{
		{"empty", []map[string]string{{"path": a, "newName": ""}}, 400},
		{"slash", []map[string]string{{"path": a, "newName": "x/y"}}, 400},
		{"dot", []map[string]string{{"path": a, "newName": "."}}, 400},
		{"dotdot", []map[string]string{{"path": a, "newName": ".."}}, 400},
		{"relative", []map[string]string{{"path": "a.txt", "newName": "z"}}, 400},
		{"missing", []map[string]string{{"path": filepath.Join(f.root, "nope"), "newName": "z"}}, 404},
		{"dup target", []map[string]string{{"path": a, "newName": "z.txt"}, {"path": b, "newName": "z.txt"}}, 409},
		{"dup source", []map[string]string{{"path": a, "newName": "z.txt"}, {"path": a, "newName": "y.txt"}}, 400},
		{"existing", []map[string]string{{"path": a, "newName": "other.txt"}}, 409},
		{"target is noop item", []map[string]string{{"path": a, "newName": "b.txt"}, {"path": b, "newName": "b.txt"}}, 409},
		{"none", []map[string]string{}, 400},
	}
	for _, c := range cases {
		var res bxBR
		code := f.do("POST", "/api/batchrename", map[string]any{"items": c.items}, &res)
		if code != c.code || res.Error == "" {
			t.Errorf("%s: code %d (want %d) %+v", c.name, code, c.code, res)
		}
		if f.read("a.txt") != "A" || f.read("b.txt") != "B" || f.read("other.txt") != "O" {
			t.Fatalf("%s: files changed", c.name)
		}
	}
	// per-item error flags the offending items only for duplicates
	var res bxBR
	f.do("POST", "/api/batchrename", map[string]any{"items": []map[string]string{
		{"path": a, "newName": "z.txt"}, {"path": b, "newName": "z.txt"},
	}}, &res)
	if res.Results[0].Error == "" || res.Results[1].Error == "" {
		t.Fatalf("dup errors %+v", res.Results)
	}
}

func TestBatchRenameCaseInsensitive(t *testing.T) {
	f := bxNew(t)
	brFoldCase = true
	defer func() { brFoldCase = false }()
	a := f.write("a.txt", "A")
	b := f.write("b.txt", "B")
	var res bxBR
	if code := f.do("POST", "/api/batchrename", map[string]any{"items": []map[string]string{
		{"path": a, "newName": "X.txt"}, {"path": b, "newName": "x.TXT"},
	}}, &res); code != 409 {
		t.Fatalf("case-insensitive dup: %d %+v", code, res)
	}
	// case-only rename of the item itself is fine
	if code := f.do("POST", "/api/batchrename", map[string]any{"items": []map[string]string{
		{"path": a, "newName": "A.txt"},
	}}, &res); code != 200 {
		t.Fatalf("case-only: %d %+v", code, res)
	}
	if f.read("A.txt") != "A" {
		t.Fatal("case-only rename failed")
	}
}

func TestBatchRenameNoopAndArchive(t *testing.T) {
	f := bxNew(t)
	a := f.write("a.txt", "A")
	var res bxBR
	if code := f.do("POST", "/api/batchrename", map[string]any{"items": []map[string]string{{"path": a, "newName": "a.txt"}}}, &res); code != 200 {
		t.Fatalf("noop: %d %+v", code, res)
	}
	zip := f.write("x.zip", "PK")
	if code := f.do("POST", "/api/batchrename", map[string]any{"items": []map[string]string{{"path": zip + "!/in.txt", "newName": "b"}}}, &res); code != 400 || res.Error != toolsMsgArchiveRO {
		t.Fatalf("archive: %d %+v", code, res)
	}
}

func TestToolsInArchive(t *testing.T) {
	f := bxNew(t)
	zip := f.write("x.zip", "PK")
	d := f.write("dir!/f.txt", "x")
	for p, want := range map[string]bool{
		zip + "!/a/b":                     true,
		zip + "!/":                        true,
		zip + "!":                         true,
		zip:                               false,
		d:                                 false, // "dir!" is a folder
		filepath.Join(f.root, "no.zip!/"): false,
	} {
		if got := toolsInArchive(p); got != want {
			t.Errorf("%s: %v", p, got)
		}
	}
}

// ---------------------------------------------------------------- checksum

func TestChecksumVectors(t *testing.T) {
	f := bxNew(t)
	abc := f.write("abc.txt", "abc")
	empty := f.write("empty", "")
	dir := filepath.Join(f.root, "d")
	os.Mkdir(dir, 0o755)
	want := map[string][2]string{
		"md5":    {"900150983cd24fb0d6963f7d28e17f72", "d41d8cd98f00b204e9800998ecf8427e"},
		"sha1":   {"a9993e364706816aba3e25717850c26c9cd0d89d", "da39a3ee5e6b4b0d3255bfef95601890afd80709"},
		"sha256": {"ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
	}
	for algo, w := range want {
		var res struct {
			Results []ckResult `json:"results"`
		}
		code := f.do("POST", "/api/checksum", map[string]any{"paths": []string{abc, empty, dir, filepath.Join(f.root, "nope")}, "algo": algo}, &res)
		if code != 200 || len(res.Results) != 4 {
			t.Fatalf("%s: %d %+v", algo, code, res)
		}
		if res.Results[0].Hash != w[0] || res.Results[1].Hash != w[1] {
			t.Errorf("%s: %+v", algo, res.Results)
		}
		if res.Results[2].Error == "" || res.Results[3].Error == "" || res.Results[2].Hash != "" {
			t.Errorf("%s: dir/missing should error: %+v", algo, res.Results[2:])
		}
	}
	var e map[string]string
	if code := f.do("POST", "/api/checksum", map[string]any{"paths": []string{abc}, "algo": "crc"}, &e); code != 400 {
		t.Errorf("bad algo %d", code)
	}
	zip := f.write("x.zip", "PK")
	if code := f.do("POST", "/api/checksum", map[string]any{"paths": []string{zip + "!/a"}, "algo": "md5"}, &e); code != 400 || e["error"] != toolsMsgArchiveUnsupp {
		t.Errorf("archive %d %v", code, e)
	}
}

// ---------------------------------------------------------------- duplicates

type bxDup struct {
	Groups    []dupGroup `json:"groups"`
	Scanned   int        `json:"scanned"`
	Truncated bool       `json:"truncated"`
}

func TestDuplicates(t *testing.T) {
	f := bxNew(t)
	big := strings.Repeat("x", 70<<10)
	bigB := big[:len(big)-1] + "y" // same size + same first 64 KiB, different end
	f.write("a/one.txt", "hello")
	f.write("b/two.txt", "hello")
	f.write("c/three.txt", "hello")
	f.write("other.txt", "world") // same size, different content
	f.write("big1", big)
	f.write("sub/big2", big)
	f.write("big3", bigB)
	f.write(".hidden/dup.txt", "hello")
	f.write("App.app/Contents/dup.txt", "hello")
	f.write("e1", "")
	f.write("e2", "")
	os.Symlink(filepath.Join(f.root, "a/one.txt"), filepath.Join(f.root, "link.txt"))
	os.Link(filepath.Join(f.root, "a/one.txt"), filepath.Join(f.root, "hardlink.txt"))

	var res bxDup
	if code := f.do("POST", "/api/duplicates", map[string]any{"path": f.root}, &res); code != 200 {
		t.Fatalf("code %d", code)
	}
	if len(res.Groups) != 2 || res.Truncated {
		t.Fatalf("groups %+v", res)
	}
	g0, g1 := res.Groups[0], res.Groups[1]
	if g0.Size != int64(len(big)) || len(g0.Paths) != 2 || g0.Paths[0] != filepath.Join(f.root, "big1") {
		t.Errorf("big group %+v", g0)
	}
	if g1.Size != 5 || len(g1.Paths) != 3 || g1.Hash != "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824" {
		t.Errorf("hello group %+v", g1)
	}
	for _, p := range g1.Paths {
		// only the part inside the test folder: the temp folder's own path may contain "link" or ".app"
		rel, err := filepath.Rel(f.root, p)
		if err != nil || strings.Contains(rel, ".hidden") || strings.Contains(rel, ".app") || strings.Contains(rel, "link") {
			t.Errorf("should be skipped: %s", p)
		}
	}
	if res.Scanned < 9 {
		t.Errorf("scanned %d", res.Scanned)
	}
	// hidden included
	f.do("POST", "/api/duplicates", map[string]any{"path": f.root, "hidden": true}, &res)
	if len(res.Groups) != 2 || len(res.Groups[1].Paths) != 4 {
		t.Errorf("hidden: %+v", res.Groups)
	}
	// minSize filters the small group
	f.do("POST", "/api/duplicates", map[string]any{"path": f.root, "minSize": 100}, &res)
	if len(res.Groups) != 1 {
		t.Errorf("minSize: %+v", res.Groups)
	}
	// zero budget → truncated
	dupBudget = 0
	defer func() { dupBudget = 60 * time.Second }()
	f.do("POST", "/api/duplicates", map[string]any{"path": f.root}, &res)
	if !res.Truncated {
		t.Errorf("budget not applied")
	}
	var e map[string]string
	if code := f.do("POST", "/api/duplicates", map[string]any{"path": filepath.Join(f.root, "other.txt")}, &e); code != 400 {
		t.Errorf("file as dir: %d", code)
	}
}

// ---------------------------------------------------------------- compare

type bxCmp struct {
	Items     []cmpItem `json:"items"`
	Truncated bool      `json:"truncated"`
}

func TestCompare(t *testing.T) {
	f := bxNew(t)
	base := time.Now().Add(-time.Hour).Truncate(time.Second)
	set := func(rel, content string, mt time.Time) {
		f.write(rel, content)
		f.setMtime(rel, mt)
	}
	set("L/same.txt", "aaa", base)
	set("R/same.txt", "aaa", base.Add(1500*time.Millisecond)) // within tolerance
	set("L/newl.txt", "aaa", base.Add(time.Minute))
	set("R/newl.txt", "aaa", base)
	set("L/newr.txt", "aaa", base)
	set("R/newr.txt", "bbbb", base.Add(time.Minute))
	set("L/diff.txt", "aaa", base)
	set("R/diff.txt", "aaaa", base)
	set("L/onlyl.txt", "x", base)
	set("R/onlyr.txt", "x", base)
	set("L/sub/deep.txt", "1", base)
	set("R/sub/deep.txt", "1", base)
	set("L/sub/deep2.txt", "1", base)
	set("L/.hid", "1", base)
	set("L/content.txt", "abc", base)
	set("R/content.txt", "abd", base) // same size + time, different content
	set("L/ctime.txt", "abc", base.Add(time.Hour))
	set("R/ctime.txt", "abc", base) // same content, different time
	os.MkdirAll(filepath.Join(f.root, "L/onlydir/x"), 0o755)
	f.write("R/kind", "file")
	os.Mkdir(filepath.Join(f.root, "L/kind"), 0o755)

	run := func(body map[string]any) map[string]string {
		var res bxCmp
		body["left"] = filepath.Join(f.root, "L")
		body["right"] = filepath.Join(f.root, "R")
		if code := f.do("POST", "/api/compare", body, &res); code != 200 {
			t.Fatalf("code %d", code)
		}
		if !sort.SliceIsSorted(res.Items, func(i, j int) bool { return res.Items[i].Rel < res.Items[j].Rel }) {
			t.Error("not sorted")
		}
		m := map[string]string{}
		for _, it := range res.Items {
			m[it.Rel] = it.Status
			if (it.Left == nil) != (it.Status == "only-right") || (it.Right == nil) != (it.Status == "only-left") {
				t.Errorf("entries vs status: %+v", it)
			}
		}
		return m
	}
	m := run(map[string]any{"recursive": true})
	want := map[string]string{
		"same.txt": "same", "newl.txt": "newer-left", "newr.txt": "newer-right", "diff.txt": "differ",
		"onlyl.txt": "only-left", "onlyr.txt": "only-right", "sub/deep.txt": "same", "sub/deep2.txt": "only-left",
		"content.txt": "same", "ctime.txt": "newer-left", "onlydir": "only-left", "kind": "differ",
	}
	for k, v := range want {
		if m[k] != v {
			t.Errorf("%s: %q want %q", k, m[k], v)
		}
	}
	if _, ok := m[".hid"]; ok {
		t.Error("hidden listed")
	}
	if _, ok := m["sub"]; ok {
		t.Error("common dir listed in recursive mode")
	}
	if len(m) != len(want) {
		t.Errorf("extra items: %v", m)
	}
	// content mode
	m = run(map[string]any{"recursive": true, "content": true, "hidden": true})
	if m["content.txt"] != "differ" || m["ctime.txt"] != "same" || m["same.txt"] != "same" || m[".hid"] != "only-left" {
		t.Errorf("content mode: %v", m)
	}
	// non-recursive
	m = run(map[string]any{"recursive": false})
	if m["sub"] != "same" || m["sub/deep.txt"] != "" {
		t.Errorf("non-recursive: %v", m)
	}
	var e map[string]string
	if code := f.do("POST", "/api/compare", map[string]any{"left": filepath.Join(f.root, "L"), "right": filepath.Join(f.root, "missing")}, &e); code != 404 {
		t.Errorf("missing right: %d", code)
	}
	zip := f.write("x.zip", "PK")
	if code := f.do("POST", "/api/compare", map[string]any{"left": zip + "!/", "right": f.root}, &e); code != 400 || e["error"] != toolsMsgArchiveUnsupp {
		t.Errorf("archive: %d %v", code, e)
	}
}

func TestToolsMethods(t *testing.T) {
	f := bxNew(t)
	for _, p := range []string{"/api/batchrename", "/api/checksum", "/api/duplicates", "/api/compare", "/api/remote", "/api/actions/run", "/api/actions/reveal-dir"} {
		if code := f.do("GET", p, nil, nil); code != http.StatusMethodNotAllowed {
			t.Errorf("GET %s: %d", p, code)
		}
	}
}
