package fsapi

// Regression tests for QA round 2 (backend engineer 1 items).

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"strom/internal/platform"
)

// QA2-01: paths are never trimmed.
func TestQA2PathsNotTrimmed(t *testing.T) {
	f := newFixture(t)
	plain := f.write("report", "plain")
	spaced := f.write("report ", "spaced")
	nbsp := f.write("report ", "nbsp")
	var r opResp
	if c := f.post("/api/trash", map[string]any{"paths": []string{spaced}}, &r); c != 200 || r.Results[0].Error != "" {
		t.Fatalf("trash %d %+v", c, r)
	}
	if !exists(plain) || exists(spaced) || !exists(nbsp) {
		t.Fatalf("wrong file trashed: plain=%v spaced=%v nbsp=%v", exists(plain), exists(spaced), exists(nbsp))
	}
	var info struct {
		Entry Entry `json:"entry"`
	}
	if c := f.get("/api/info", q("path", nbsp), &info); c != 200 || info.Entry.Name != "report " {
		t.Errorf("info nbsp %d %+v", c, info.Entry)
	}
	if c := f.get("/api/info", q("path", plain+"\n"), &info); c != 404 {
		t.Errorf("trailing newline resolved to another file: %d", c)
	}
	d := f.mkdir("x ")
	f.mkdir("x")
	var lr listResp
	f.write("x /inside.txt", "i")
	if c := f.get("/api/list", q("path", d), &lr); c != 200 || len(lr.Entries) != 1 {
		t.Errorf("list 'x ' %d %+v", c, lr.Entries)
	}
	var er struct{ Error string }
	if c := f.get("/api/list", q("path", " "), &er); c != 400 {
		t.Errorf("blank path %d", c)
	}
}

// QA2-07: selection endpoints accept large bodies, others stay at 1 MiB.
func TestQA2BulkBodyLimit(t *testing.T) {
	f := newFixture(t)
	dir := f.mkdir("many")
	var items []map[string]string
	for i := 0; i < 10000; i++ {
		p := filepath.Join(dir, fmt.Sprintf("file-with-a-fairly-long-name-%05d.txt", i))
		os.WriteFile(p, nil, 0o644)
		items = append(items, map[string]string{"path": p, "newName": fmt.Sprintf("renamed-with-a-long-new-name-%05d.txt", i)})
	}
	body := map[string]any{"items": items}
	if b, _ := jsonSize(body); b <= maxBody {
		t.Fatalf("test body too small: %d", b)
	}
	var res struct {
		Results []map[string]any `json:"results"`
		Error   string           `json:"error"`
	}
	if c := f.post("/api/batchrename", body, &res); c != 200 || len(res.Results) != 10000 {
		t.Fatalf("batch rename 10k: %d %q", c, res.Error)
	}
	// a big trash selection (paths padded to exceed 1 MiB) is not 413
	var paths []string
	for i := 0; i < 9000; i++ {
		paths = append(paths, filepath.Join(dir, strings.Repeat("n", 120)+fmt.Sprint(i)))
	}
	var r opResp
	if c := f.post("/api/trash", map[string]any{"paths": paths}, &r); c != 200 {
		t.Errorf("trash big body %d %q", c, r.Error)
	}
	// 1 MiB limit elsewhere
	if c := f.post("/api/mkdir", map[string]any{"path": f.root, "name": strings.Repeat("x", 2<<20)}, &r); c != http.StatusRequestEntityTooLarge {
		t.Errorf("mkdir big body %d", c)
	}
}

func jsonSize(v any) (int, error) {
	b, err := json.Marshal(v)
	return len(b), err
}

// QA2-13: a failing multi-item move undo keeps the rest undoable.
func TestQA2MoveUndoKeepsRemaining(t *testing.T) {
	f := newFixture(t)
	a := f.write("a/x.txt", "x")
	b := f.write("b/y.txt", "y")
	c := f.write("c/z.txt", "z")
	dest := f.mkdir("dest")
	var r opResp
	f.post("/api/move", map[string]any{"sources": []string{a, b, c}, "dest": dest}, &r)
	orig := undoMovePath
	defer func() { undoMovePath = orig }()
	undoMovePath = func(from, to string) error {
		if filepath.Base(to) == "y.txt" {
			return &os.PathError{Op: "rename", Path: from, Err: os.ErrPermission}
		}
		return orig(from, to)
	}
	if u, code := f.undo(); code != 409 || !strings.Contains(u.Error, "Permission denied") {
		t.Fatalf("undo %d %+v", code, u)
	}
	if !exists(a) || exists(b) {
		t.Fatal("first item should be back, second not")
	}
	if l := f.undoLabels(); len(l) != 1 || l[0] != "Move 2 items" {
		t.Fatalf("remaining entry %v", l)
	}
	undoMovePath = orig
	if u, code := f.undo(); code != 200 || !exists(b) || !exists(c) {
		t.Errorf("second undo %d %+v", code, u)
	}
}

// QA2-19: old strom-open-* folders are swept, Close removes this run's.
func TestQA2OpenTempsSweep(t *testing.T) {
	tmp := t.TempDir()
	old := filepath.Join(tmp, openTempPrefix+"old")
	fresh := filepath.Join(tmp, openTempPrefix+"new")
	other := filepath.Join(tmp, "unrelated")
	for _, d := range []string{old, fresh, other} {
		os.MkdirAll(d, 0o700)
	}
	past := time.Now().Add(-48 * time.Hour)
	os.Chtimes(old, past, past)
	os.Chtimes(other, past, past)
	if n := SweepOpenTemps(tmp, openTempMaxAge); n != 1 || exists(old) || !exists(fresh) || !exists(other) {
		t.Errorf("sweep removed %d; old=%v fresh=%v other=%v", n, exists(old), exists(fresh), exists(other))
	}

	f := newFixture(t)
	zp := makeZip(t, filepath.Join(f.root, "z.zip"), []arcEnt{{name: "doc.txt", body: "d"}})
	var ok map[string]any
	if c := f.post("/api/open", map[string]any{"path": zp + "!/doc.txt"}, &ok); c != 200 {
		t.Fatalf("open %d %v", c, ok)
	}
	st := f.api.openTempState()
	st.mu.Lock()
	dirs := append([]string(nil), st.dirs...)
	st.mu.Unlock()
	if len(dirs) != 1 || !exists(filepath.Join(dirs[0], "doc.txt")) {
		t.Fatalf("temp dirs %v", dirs)
	}
	f.api.Close()
	if exists(dirs[0]) {
		t.Error("Close did not remove the temp folder")
	}
}

// QA2-22: bad members are skipped with warnings; symlinks can be copied out.
func TestQA2ExtractSkipsBadMembers(t *testing.T) {
	f := newFixture(t)
	// zip with an "encrypted" member (flag bit 0)
	zp := filepath.Join(f.root, "enc.zip")
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("ok.txt")
	w.Write([]byte("fine"))
	h := &zip.FileHeader{Name: "secret.txt", Method: zip.Store, Flags: 1}
	w, _ = zw.CreateHeader(h)
	w.Write([]byte("gibberish"))
	zw.Close()
	os.WriteFile(zp, buf.Bytes(), 0o644)

	out := f.mkdir("out")
	var xr struct {
		Path     string   `json:"path"`
		Count    int      `json:"count"`
		Warnings []string `json:"warnings"`
		Error    string   `json:"error"`
	}
	if c := f.post("/api/extract", map[string]any{"archive": zp, "dest": out, "mode": "folder"}, &xr); c != 200 {
		t.Fatalf("extract %d %q", c, xr.Error)
	}
	if !exists(filepath.Join(xr.Path, "ok.txt")) || exists(filepath.Join(xr.Path, "secret.txt")) ||
		len(xr.Warnings) != 1 || !strings.Contains(xr.Warnings[0], "secret.txt") || !strings.Contains(xr.Warnings[0], "encrypted") || xr.Count != 1 {
		t.Errorf("extract result %+v", xr)
	}
	// copying the encrypted member alone fails with a clear error
	var r opResp
	f.post("/api/copy", map[string]any{"sources": []string{zp + "!/secret.txt", zp + "!/ok.txt"}, "dest": out}, &r)
	if !strings.Contains(r.Results[0].Error, "encrypted") || r.Results[1].Error != "" {
		t.Errorf("copy members %+v", r.Results)
	}
	// tar with a self-referencing hard link
	tp := makeTar(t, filepath.Join(f.root, "h.tar"), false, []arcEnt{{name: "a.txt", body: "a"}, {name: "self", body: "hardlink:self"}, {name: "b.txt", body: "b"}})
	xr.Warnings = nil
	if c := f.post("/api/extract", map[string]any{"archive": tp, "dest": out, "mode": "folder"}, &xr); c != 200 {
		t.Fatalf("tar extract %d %q", c, xr.Error)
	}
	if !exists(filepath.Join(xr.Path, "a.txt")) || !exists(filepath.Join(xr.Path, "b.txt")) || len(xr.Warnings) != 1 {
		t.Errorf("tar result %+v", xr)
	}
	// jobs report skipped members too
	v := f.runJob(map[string]any{"kind": "extract", "archive": zp, "dest": out, "mode": "folder"})
	if v.State != jobDone || !strings.Contains(v.Results[0].Warning, "secret.txt") {
		t.Errorf("job %+v", v.Results)
	}

	// symlink copy-out: recreated as a link, target kept literally
	lz := makeZip(t, filepath.Join(f.root, "l.zip"), []arcEnt{{name: "t.txt", body: "t"}, {name: "rel", symlink: "t.txt"}, {name: "abs", symlink: "/etc/passwd"}})
	lout := f.mkdir("lout")
	f.post("/api/copy", map[string]any{"sources": []string{lz + "!/rel", lz + "!/abs"}, "dest": lout}, &r)
	for i, want := range []string{"t.txt", "/etc/passwd"} {
		if r.Results[i].Error != "" {
			t.Errorf("link copy %+v", r.Results[i])
			continue
		}
		fi, err := os.Lstat(r.Results[i].Target)
		tgt, _ := os.Readlink(r.Results[i].Target)
		if err != nil || fi.Mode()&os.ModeSymlink == 0 || tgt != want {
			t.Errorf("link %d: %v %v %q", i, fi, err, tgt)
		}
	}
	v = f.runJob(map[string]any{"kind": "copy", "sources": []string{lz + "!/rel"}, "dest": lout})
	if tgt, _ := os.Readlink(v.Results[0].Target); v.State != jobDone || tgt != "t.txt" {
		t.Errorf("job link copy %+v", v.Results)
	}
}

// QA2-02: bsdtar extraction and open-from-archive are quarantined too.
func TestQA2QuarantineBsdtarAndOpen(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	f := newFixture(t)
	requireXattrs(t, f.root)
	tools := t.TempDir()
	bin := filepath.Join(tools, "bsdtar")
	os.WriteFile(bin, []byte(strings.ReplaceAll(fakeBsdtar, "$FAKE_BSDTAR_LOG", filepath.Join(tools, "log"))), 0o755)
	defer setBsdtarPath(bin)()
	arch := f.write("pack.7z", "7z bytes")
	platform.SetXattr(arch, platform.QuarantineXattr, []byte(testQuarantine))
	os.WriteFile(arch+".mtree", []byte("#mtree\n./a.txt type=file size=5\n./d type=dir\n./d/b.txt type=file size=1\n"), 0o644)
	f.write("pack.7z.d/a.txt", "hello")
	f.write("pack.7z.d/d/b.txt", "b")
	out := f.mkdir("out")
	var xr struct {
		Path string `json:"path"`
	}
	if c := f.post("/api/extract", map[string]any{"archive": arch, "dest": out, "mode": "here"}, &xr); c != 200 {
		t.Fatalf("extract %d", c)
	}
	for _, p := range []string{"a.txt", "d", "d/b.txt"} {
		if quarantineOf(filepath.Join(out, p)) != testQuarantine {
			t.Errorf("bsdtar: %s not quarantined", p)
		}
	}
	// open from archive (zip)
	zp := makeZip(t, filepath.Join(f.root, "z.zip"), []arcEnt{{name: "doc.txt", body: "d"}})
	platform.SetXattr(zp, platform.QuarantineXattr, []byte(testQuarantine))
	f.post("/api/open", map[string]any{"path": zp + "!/doc.txt"}, nil)
	st := f.api.openTempState()
	st.mu.Lock()
	dir := st.dirs[len(st.dirs)-1]
	st.mu.Unlock()
	defer f.api.Close()
	if quarantineOf(filepath.Join(dir, "doc.txt")) != testQuarantine || quarantineOf(dir) != testQuarantine {
		t.Error("open-from-archive temp copy not quarantined")
	}
	// ⌘D duplicate = /api/copy into the same folder keeps xattrs
	q := f.write("dl.sh", "#!/bin/sh")
	platform.SetXattr(q, platform.QuarantineXattr, []byte(testQuarantine))
	var r opResp
	f.post("/api/copy", map[string]any{"sources": []string{q}, "dest": f.root}, &r)
	if quarantineOf(r.Results[0].Target) != testQuarantine {
		t.Error("duplicate lost quarantine")
	}
}

// QA2-23 at the API level: unreadable child → warning, rest copied.
func TestQA2CopyFolderWithUnreadableFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read everything (covered by platform TestCopyTreeCtlContinuesAfterUnreadable)")
	}
	f := newFixture(t)
	f.write("src/a.txt", "a")
	bad := f.write("src/bad.txt", "b")
	os.Chmod(bad, 0)
	defer os.Chmod(bad, 0o644)
	dest := f.mkdir("dest")
	var r opResp
	f.post("/api/copy", map[string]any{"sources": []string{filepath.Join(f.root, "src")}, "dest": dest}, &r)
	if r.Results[0].Error != "" || !strings.Contains(r.Results[0].Warning, "Couldn't copy 1 item: bad.txt") || !exists(filepath.Join(dest, "src/a.txt")) {
		t.Errorf("%+v", r.Results)
	}
}
