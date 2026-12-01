package fsapi

import (
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"strom/internal/platform"
)

type undoResp struct {
	OK    bool   `json:"ok"`
	Label string `json:"label"`
	Error string `json:"error"`
}

func (f *fixture) undo() (undoResp, int) {
	f.t.Helper()
	var u undoResp
	c := f.post("/api/undo", map[string]any{}, &u)
	return u, c
}

func (f *fixture) undoLabels() []string {
	f.t.Helper()
	var l struct {
		Items []UndoEntry `json:"items"`
	}
	f.get("/api/undo", nil, &l)
	out := []string{}
	for _, it := range l.Items {
		out = append(out, it.Label)
	}
	return out
}

func TestUndoRename(t *testing.T) {
	f := newFixture(t)
	a := f.write("a.txt", "a")
	f.changes()
	var pr pathResp
	f.post("/api/rename", map[string]any{"path": a, "newName": "b.txt"}, &pr)
	if ch := f.changes(); !sameSet(ch, []string{f.root}) {
		t.Errorf("changes %v", ch)
	}
	if l := f.undoLabels(); len(l) != 1 || l[0] != "Rename “a.txt”" {
		t.Fatalf("labels %v", l)
	}
	if u, c := f.undo(); c != 200 || !u.OK || u.Label != "Rename “a.txt”" {
		t.Fatalf("undo %d %+v", c, u)
	}
	if !exists(a) || exists(pr.Path) {
		t.Error("not renamed back")
	}
	if ch := f.changes(); !sameSet(ch, []string{f.root}) {
		t.Errorf("undo changes %v", ch)
	}
	// conflict: old name re-occupied
	f.post("/api/rename", map[string]any{"path": a, "newName": "b.txt"}, &pr)
	f.write("a.txt", "new a")
	if u, c := f.undo(); c != 409 || !strings.Contains(u.Error, "already taken") {
		t.Errorf("conflict %d %+v", c, u)
	}
	// conflict: renamed item gone
	os.Remove(a)
	f.post("/api/rename", map[string]any{"path": pr.Path, "newName": "c.txt"}, &pr)
	os.Remove(pr.Path)
	if u, c := f.undo(); c != 409 || !strings.Contains(u.Error, "no longer exists") {
		t.Errorf("gone %d %+v", c, u)
	}
	if _, c := f.undo(); c != 409 { // journal now empty
		t.Errorf("empty: %d", c)
	}
}

func TestUndoMove(t *testing.T) {
	f := newFixture(t)
	a := f.write("src/a.txt", "a")
	b := f.write("src/b.txt", "b")
	other := f.write("other/c.txt", "c")
	dst := f.mkdir("dst")
	f.changes()
	var or opResp
	f.post("/api/move", map[string]any{"sources": []string{a, b, other}, "dest": dst}, &or)
	if ch := f.changes(); !sameSet(ch, []string{dst, filepath.Dir(a), filepath.Dir(other)}) {
		t.Errorf("changes %v", ch)
	}
	if u, c := f.undo(); c != 200 || u.Label != "Move 3 items" {
		t.Fatalf("undo %d %+v", c, u)
	}
	if !exists(a) || !exists(b) || !exists(other) || exists(filepath.Join(dst, "a.txt")) {
		t.Error("not moved back")
	}
	if ch := f.changes(); !sameSet(ch, []string{filepath.Dir(a), filepath.Dir(other), dst}) {
		t.Errorf("undo changes %v", ch)
	}
	// conflict: source path re-created → nothing moved
	f.post("/api/move", map[string]any{"sources": []string{a, b}, "dest": dst}, &or)
	f.write("src/b.txt", "new b")
	if u, c := f.undo(); c != 409 || !strings.Contains(u.Error, "b.txt") {
		t.Errorf("conflict %d %+v", c, u)
	}
	if exists(a) || !exists(filepath.Join(dst, "a.txt")) {
		t.Error("partial undo happened")
	}
	// single item label; no-op move records nothing
	f.post("/api/move", map[string]any{"sources": []string{filepath.Join(dst, "a.txt")}, "dest": filepath.Dir(a)}, &or)
	f.post("/api/move", map[string]any{"sources": []string{a}, "dest": filepath.Dir(a)}, &or)
	if l := f.undoLabels(); l[0] != "Move “a.txt”" {
		t.Errorf("labels %v", l)
	}
}

func TestUndoCopy(t *testing.T) {
	f := newFixture(t)
	a := f.write("a.txt", "a")
	d := f.mkdir("dir")
	f.write("dir/x.txt", "x")
	dst := f.mkdir("dst")
	var or opResp
	f.post("/api/copy", map[string]any{"sources": []string{a, d}, "dest": dst}, &or)
	if u, c := f.undo(); c != 200 || u.Label != "Copy 2 items" {
		t.Fatalf("undo %d %+v", c, u)
	}
	if exists(filepath.Join(dst, "a.txt")) || exists(filepath.Join(dst, "dir")) || !exists(a) || !exists(d) {
		t.Error("copy undo wrong")
	}
	if !exists(filepath.Join(f.trash, "a.txt")) {
		t.Error("copy not in trash")
	}
	// modified copy (deep change inside the copied folder) → refuse
	f.post("/api/copy", map[string]any{"sources": []string{d}, "dest": dst}, &or)
	time.Sleep(10 * time.Millisecond)
	os.WriteFile(filepath.Join(dst, "dir", "x.txt"), []byte("changed!"), 0o644)
	if u, c := f.undo(); c != 409 || !strings.Contains(u.Error, "has changed") {
		t.Errorf("changed copy %d %+v", c, u)
	}
	if !exists(filepath.Join(dst, "dir", "x.txt")) {
		t.Error("changed copy trashed")
	}
}

func TestUndoCreate(t *testing.T) {
	f := newFixture(t)
	f.changes()
	var pr pathResp
	f.post("/api/mkdir", map[string]any{"path": f.root, "name": "New folder"}, &pr)
	if ch := f.changes(); !sameSet(ch, []string{f.root}) {
		t.Errorf("changes %v", ch)
	}
	if u, c := f.undo(); c != 200 || u.Label != "New folder “New folder”" || exists(pr.Path) {
		t.Fatalf("undo mkdir %d %+v", c, u)
	}
	f.post("/api/mkdir", map[string]any{"path": f.root, "name": "Plná"}, &pr)
	f.write("Plná/f.txt", "f")
	if u, c := f.undo(); c != 409 || !exists(pr.Path) {
		t.Errorf("non-empty dir %d %+v", c, u)
	}
	f.post("/api/newfile", map[string]any{"path": f.root, "name": "n.txt"}, &pr)
	if u, c := f.undo(); c != 200 || u.Label != "New file “n.txt”" || exists(pr.Path) {
		t.Errorf("undo newfile %d %+v", c, u)
	}
	f.post("/api/newfile", map[string]any{"path": f.root, "name": "n.txt"}, &pr)
	os.WriteFile(pr.Path, []byte("typed"), 0o644)
	if _, c := f.undo(); c != 409 || !exists(pr.Path) {
		t.Errorf("edited file: %d", c)
	}
}

func TestUndoTrash(t *testing.T) {
	f := newFixture(t)
	a := f.write("sub/a.txt", "a")
	b := f.write("b.txt", "b")
	f.changes()
	var or opResp
	f.post("/api/trash", map[string]any{"paths": []string{a, b}}, &or)
	if ch := f.changes(); !sameSet(ch, []string{filepath.Dir(a), f.root}) {
		t.Errorf("changes %v", ch)
	}
	if u, c := f.undo(); c != 200 || u.Label != "Move to Trash (2)" {
		t.Fatalf("undo %d %+v", c, u)
	}
	if !exists(a) || !exists(b) || exists(filepath.Join(f.trash, "a.txt")) {
		t.Error("not put back")
	}
	f.post("/api/trash", map[string]any{"paths": []string{a}}, &or)
	f.write("sub/a.txt", "replacement")
	if u, c := f.undo(); c != 409 || !strings.Contains(u.Error, "already taken") {
		t.Errorf("occupied %d %+v", c, u)
	}
	f.post("/api/trash", map[string]any{"paths": []string{a}}, &or) // trash the replacement
	os.Remove(or.Results[0].Target)                                 // and empty the trash // emptied the trash
	if u, c := f.undo(); c != 409 || !strings.Contains(u.Error, "no longer in the Trash") {
		t.Errorf("trash emptied %d %+v", c, u)
	}
}

// nonRestorable is a platform whose trash cannot be undone (like Finder).
type nonRestorable struct{ *platform.Test }

func (n nonRestorable) TrashEx(p string) (platform.TrashResult, error) {
	t, err := n.Test.Trash(p)
	return platform.TrashResult{Target: t}, err
}

func TestTrashNotRestorableRecordsNoUndo(t *testing.T) {
	f := newFixture(t)
	pt := platform.NewTest(nil)
	pt.Dir = f.trash
	f.api = New(Options{Platform: nonRestorable{pt}, Home: f.root, ConfigDir: t.TempDir()})
	a := f.write("a.txt", "a")
	var or opResp
	f.post("/api/trash", map[string]any{"paths": []string{a}}, &or)
	if or.Results[0].Error != "" || len(f.undoLabels()) != 0 {
		t.Errorf("%+v %v", or, f.undoLabels())
	}
}

func TestRestoreFromTrashRemovesTrashinfo(t *testing.T) {
	dir := t.TempDir()
	files := filepath.Join(dir, "Trash", "files")
	info := filepath.Join(dir, "Trash", "info")
	os.MkdirAll(files, 0o755)
	os.MkdirAll(info, 0o755)
	os.WriteFile(filepath.Join(files, "x.txt"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(info, "x.txt.trashinfo"), []byte("i"), 0o644)
	orig := filepath.Join(dir, "x.txt")
	if err := platform.RestoreFromTrash(filepath.Join(files, "x.txt"), orig); err != nil {
		t.Fatal(err)
	}
	if !exists(orig) || exists(filepath.Join(info, "x.txt.trashinfo")) {
		t.Error("restore")
	}
	if err := platform.RestoreFromTrash(orig, orig); !errors.Is(err, fs.ErrExist) {
		t.Errorf("occupied: %v", err)
	}
}

func TestBranchView(t *testing.T) {
	f := newFixture(t)
	f.write("top.txt", "t")
	f.write("a/one.txt", "1")
	f.write("a/b/two.txt", "22")
	f.write("a/.hid/secret.txt", "s")
	f.write(".dot.txt", "d")
	f.mkdir("Tool.app/Contents")
	f.write("Tool.app/Contents/inner.txt", "i")
	f.mkdir("empty")
	os.Symlink(filepath.Join(f.root, "a"), filepath.Join(f.root, "linkdir"))
	os.Symlink(filepath.Join(f.root, "top.txt"), filepath.Join(f.root, "linkfile"))
	type br struct {
		Path      string        `json:"path"`
		Entries   []branchEntry `json:"entries"`
		Truncated bool          `json:"truncated"`
		Recursive bool          `json:"recursive"`
	}
	var r br
	if c := f.get("/api/list", q("path", f.root, "recursive", "1"), &r); c != 200 {
		t.Fatal(c)
	}
	got := []string{}
	for _, e := range r.Entries {
		got = append(got, e.Dir+"|"+e.Name)
	}
	if strings.Join(got, ",") != "|linkfile,|Tool.app,|top.txt,a|one.txt,a/b|two.txt" || r.Truncated || !r.Recursive {
		t.Errorf("branch: %v %+v", got, r.Truncated)
	}
	// "dir" is always present in JSON, even for top level
	rec := f.do("GET", "/api/list", q("path", f.root, "recursive", "1"), nil)
	if !strings.Contains(rec.Body.String(), `"dir":""`) {
		t.Error("dir field missing for top level")
	}
	r = br{}
	f.get("/api/list", q("path", f.root, "recursive", "1", "hidden", "1"), &r)
	if len(r.Entries) != 7 { // + .dot.txt, a/.hid/secret.txt
		t.Errorf("hidden: %d", len(r.Entries))
	}
	r = br{}
	f.get("/api/list", q("path", f.root, "recursive", "1", "limit", "2"), &r)
	if len(r.Entries) != 2 || !r.Truncated {
		t.Errorf("limit: %d %v", len(r.Entries), r.Truncated)
	}
	var er errResp
	if c := f.get("/api/list", q("path", f.root, "recursive", "1", "limit", "x"), &er); c != 400 {
		t.Errorf("bad limit %d", c)
	}
}

// ---------------------------------------------------------------- QA fixes

func TestFoldNameNFCNFD(t *testing.T) {
	nfc := "Příliš žluťoučký kůň úpěl ďábelské ódy Straße Ärger.txt"
	nfd := "Příliš žluťoučký kůň úpěl ďábelské ódy Straße Ärger.txt"
	if foldName(nfc) != foldName(nfd) {
		t.Errorf("%q != %q", foldName(nfc), foldName(nfd))
	}
	if foldName("ŽLUŤOUČKÝ") != "zlutoucky" || foldName("ABC") != "abc" {
		t.Error(foldName("ŽLUŤOUČKÝ"))
	}
	if len(foldBase) != 0x17F-0xC0+1 {
		t.Errorf("table length %d", len(foldBase))
	}
	f := newFixture(t)
	f.write("Příloha.txt", "nfd") // macOS-style NFD name
	f.write("Účet.txt", "nfc")
	for query, want := range map[string]int{"příloha": 1, "Příl": 1, "Účet": 1, "ucet": 1} {
		var sr struct {
			Entries []Entry `json:"entries"`
		}
		f.get("/api/search", q("path", f.root, "q", query), &sr)
		if len(sr.Entries) != want {
			t.Errorf("search %q: %d", query, len(sr.Entries))
		}
	}
	zp := makeZip(t, filepath.Join(f.root, "z.zip"), []arcEnt{{name: "Příloha.pdf", body: "x"}})
	var sr struct {
		Entries []Entry `json:"entries"`
	}
	f.get("/api/search", q("path", zp+"!/", "q", "Příloha"), &sr)
	if len(sr.Entries) != 1 {
		t.Errorf("archive search: %d", len(sr.Entries))
	}
}

func TestCopySkipsSpecialFiles(t *testing.T) {
	f := newFixture(t)
	d := f.mkdir("withfifo")
	f.write("withfifo/ok.txt", "ok")
	if err := syscall.Mkfifo(filepath.Join(d, "pipe"), 0o644); err != nil {
		t.Skip("mkfifo:", err)
	}
	dst := f.mkdir("dst")
	var or opResp
	f.post("/api/copy", map[string]any{"sources": []string{d}, "dest": dst}, &or)
	r := or.Results[0]
	if r.Error != "" || r.Target != filepath.Join(dst, "withfifo") || !strings.Contains(r.Warning, "pipe") {
		t.Fatalf("%+v", r)
	}
	if !exists(filepath.Join(dst, "withfifo/ok.txt")) || exists(filepath.Join(dst, "withfifo/pipe")) {
		t.Error("copy content")
	}
	// the FIFO itself as source is still an error
	f.post("/api/copy", map[string]any{"sources": []string{filepath.Join(d, "pipe")}, "dest": dst}, &or)
	if or.Results[0].Error == "" {
		t.Error("fifo source accepted")
	}
}

func TestMoveIntoSameFolderViaSymlink(t *testing.T) {
	f := newFixture(t)
	a := f.write("real/a.txt", "a")
	link := filepath.Join(f.root, "alias")
	os.Symlink(filepath.Join(f.root, "real"), link)
	var or opResp
	f.post("/api/move", map[string]any{"sources": []string{a}, "dest": link}, &or)
	if r := or.Results[0]; r.Error != "" || r.Target != a || exists(filepath.Join(f.root, "real", "a 2.txt")) {
		t.Errorf("%+v", r)
	}
	if len(f.undoLabels()) != 0 {
		t.Error("no-op move recorded undo")
	}
}

func TestNameAndErrorMapping(t *testing.T) {
	f := newFixture(t)
	a := f.write("a.txt", "a")
	var er errResp
	if c := f.post("/api/rename", map[string]any{"path": f.root, "newName": "x"}, &er); c != 400 {
		t.Errorf("rename home: %d", c)
	}
	if c := f.post("/api/rename", map[string]any{"path": "/", "newName": "x"}, &er); c != 400 {
		t.Errorf("rename /: %d", c)
	}
	if c := f.post("/api/rename", map[string]any{"path": a, "newName": "x\x00y"}, &er); c != 400 || !strings.Contains(er.Error, "NUL") {
		t.Errorf("NUL name: %d %q", c, er.Error)
	}
	if c := f.post("/api/rename", map[string]any{"path": a, "newName": strings.Repeat("x", 256)}, &er); c != 400 {
		t.Errorf("long name: %d", c)
	}
	if c := f.post("/api/mkdir", map[string]any{"path": f.root, "name": strings.Repeat("é", 128)}, &er); c != 400 {
		t.Errorf("long (bytes) name: %d", c)
	}
	if c := f.get("/api/list", q("path", f.root+"/a\x00b"), &er); c != 400 {
		t.Errorf("NUL path: %d", c)
	}
	perm := &fs.PathError{Op: "open", Path: "/x", Err: syscall.EACCES}
	if statusOf(perm) != http.StatusForbidden || !strings.HasPrefix(errMessage(perm), "Permission denied") {
		t.Errorf("permission: %d %q", statusOf(perm), errMessage(perm))
	}
	if statusOf(&fs.PathError{Op: "open", Path: "/x", Err: syscall.ENAMETOOLONG}) != 400 {
		t.Error("ENAMETOOLONG")
	}
	for errno, want := range map[syscall.Errno]int{syscall.EROFS: 403, syscall.ENOSPC: 507, syscall.EBUSY: 409} {
		e := &fs.PathError{Op: "write", Path: "/v/f", Err: errno}
		if statusOf(e) != want || !strings.Contains(errMessage(e), "/v/f") {
			t.Errorf("%v: %d %q", errno, statusOf(e), errMessage(e))
		}
	}
	rec := httptest.NewRecorder()
	fail(rec, perm)
	if rec.Code != 403 || !strings.Contains(rec.Body.String(), `"settingsUrl":"x-apple.systempreferences:`) ||
		!strings.Contains(rec.Body.String(), "Full Disk Access") || strings.Contains(rec.Body.String(), "invalid token") {
		t.Errorf("permission body %d %s", rec.Code, rec.Body.String())
	}
	le := &os.LinkError{Op: "rename", Old: "/src/item", New: "/trash/item", Err: syscall.EACCES}
	if msg := errMessage(le); !strings.Contains(msg, "/src/item") {
		t.Errorf("link error names %q", msg)
	}
}

func TestCrossDeviceMoveChecks(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission checks are bypassed for root")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	os.MkdirAll(filepath.Join(src, "ro"), 0o755)
	os.WriteFile(filepath.Join(src, "ro", "f"), []byte("f"), 0o644)
	os.Chmod(filepath.Join(src, "ro"), 0o555)
	defer os.Chmod(filepath.Join(src, "ro"), 0o755)
	if err := platform.CheckRemovable(src); err == nil {
		t.Error("read-only subdir not detected")
	}
	os.Chmod(filepath.Join(src, "ro"), 0o755)
	if err := platform.CheckRemovable(src); err != nil {
		t.Error(err)
	}
}

func TestWarningText(t *testing.T) {
	w := warningText([]string{"/a/p1", "/a/p2", "/a/p3", "/a/p4"}, &platform.PartialMoveError{Err: syscall.EACCES})
	if !strings.Contains(w, "(4): p1, p2, p3, …") || !strings.Contains(w, "original couldn't be removed") {
		t.Error(w)
	}
	if warningText(nil, nil) != "" {
		t.Error("empty")
	}
}
