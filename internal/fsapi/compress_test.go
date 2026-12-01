package fsapi

import (
	"archive/zip"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

type pathResp struct {
	Path  string `json:"path"`
	Count int    `json:"count"`
	Error string `json:"error"`
}

func zipNames(t *testing.T, p string) map[string]*zip.File {
	t.Helper()
	zr, err := zip.OpenReader(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { zr.Close() })
	m := map[string]*zip.File{}
	for _, f := range zr.File {
		m[f.Name] = f
	}
	return m
}

func keys(m map[string]*zip.File) []string {
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func TestCompressRoundtrip(t *testing.T) {
	f := newFixture(t)
	mt := time.Date(2023, 3, 4, 5, 6, 8, 0, time.Local)
	src := f.mkdir("proj")
	f.write("proj/a.txt", "alpha")
	f.write("proj/sub/b.sh", "#!/bin/sh\necho b\n")
	os.Chmod(filepath.Join(src, "sub/b.sh"), 0o755)
	f.write("proj/.DS_Store", "junk")
	f.write("proj/sub/.DS_Store", "junk")
	f.mkdir("proj/empty")
	os.Symlink("a.txt", filepath.Join(src, "ln"))
	for _, p := range []string{"proj/a.txt", "proj/sub/b.sh", "proj/empty", "proj/sub", "proj"} {
		os.Chtimes(filepath.Join(f.root, p), mt, mt)
	}
	other := f.write("other.txt", "o")
	f.changes()

	var pr pathResp
	if c := f.post("/api/compress", map[string]any{"sources": []string{src, other}, "dest": f.root, "name": "Archiv.zip"}, &pr); c != 200 {
		t.Fatalf("compress: %d %+v", c, pr)
	}
	if pr.Path != filepath.Join(f.root, "Archiv.zip") {
		t.Errorf("path %q", pr.Path)
	}
	if ch := f.changes(); !sameSet(ch, []string{f.root}) {
		t.Errorf("changes %v", ch)
	}
	zn := zipNames(t, pr.Path)
	want := "other.txt,proj/,proj/a.txt,proj/empty/,proj/ln,proj/sub/,proj/sub/b.sh"
	if got := strings.Join(keys(zn), ","); got != want {
		t.Errorf("zip names: %s", got)
	}
	if zf := zn["proj/a.txt"]; zf.Method != zip.Deflate || !zf.Modified.Equal(mt) {
		t.Errorf("a.txt header: %v %v", zf.Method, zf.Modified)
	}
	if zn["proj/sub/b.sh"].Mode().Perm() != 0o755 || zn["proj/ln"].Mode()&fs.ModeSymlink == 0 {
		t.Error("modes")
	}

	// second compress → suffix
	pr = pathResp{}
	f.post("/api/compress", map[string]any{"sources": []string{src, other}, "dest": f.root, "name": "Archiv.zip"}, &pr)
	if pr.Path != filepath.Join(f.root, "Archiv 2.zip") {
		t.Errorf("suffix: %q", pr.Path)
	}
	// default names
	pr = pathResp{}
	f.post("/api/compress", map[string]any{"sources": []string{other}, "dest": f.root}, &pr)
	if pr.Path != filepath.Join(f.root, "other.txt.zip") {
		t.Errorf("default single: %q", pr.Path)
	}
	pr = pathResp{}
	f.post("/api/compress", map[string]any{"sources": []string{src}, "dest": f.root, "name": "bez-pripony"}, &pr)
	if pr.Path != filepath.Join(f.root, "bez-pripony.zip") {
		t.Errorf("ext added: %q", pr.Path)
	}

	// extract it back (folder mode) and compare
	out := f.mkdir("out")
	f.changes()
	pr2 := pathResp{}
	if c := f.post("/api/extract", map[string]any{"archive": filepath.Join(f.root, "Archiv.zip"), "dest": out, "mode": "folder"}, &pr2); c != 200 {
		t.Fatalf("extract: %d %+v", c, pr2)
	}
	if pr2.Path != filepath.Join(out, "Archiv") || pr2.Count != 7 {
		t.Errorf("extract resp: %+v", pr2)
	}
	if ch := f.changes(); !sameSet(ch, []string{out}) {
		t.Errorf("changes %v", ch)
	}
	if b, _ := os.ReadFile(filepath.Join(pr2.Path, "proj/a.txt")); string(b) != "alpha" {
		t.Errorf("a.txt %q", b)
	}
	fi, err := os.Stat(filepath.Join(pr2.Path, "proj/sub/b.sh"))
	if err != nil || fi.Mode().Perm() != 0o755 || !fi.ModTime().Equal(mt) {
		t.Errorf("b.sh: %v %v", fi, err)
	}
	if fi, err := os.Stat(filepath.Join(pr2.Path, "proj/empty")); err != nil || !fi.IsDir() || !fi.ModTime().Equal(mt) {
		t.Errorf("empty dir: %v %v", fi, err)
	}
	if l, _ := os.Readlink(filepath.Join(pr2.Path, "proj/ln")); l != "a.txt" {
		t.Errorf("symlink %q", l)
	}
	if exists(filepath.Join(pr2.Path, "proj/.DS_Store")) {
		t.Error(".DS_Store included")
	}
	// folder name conflict
	pr2 = pathResp{}
	f.post("/api/extract", map[string]any{"archive": filepath.Join(f.root, "Archiv.zip"), "dest": out, "mode": "folder"}, &pr2)
	if pr2.Path != filepath.Join(out, "Archiv 2") {
		t.Errorf("folder suffix: %q", pr2.Path)
	}
}

func TestCompressErrors(t *testing.T) {
	f := newFixture(t)
	var er errResp
	if c := f.post("/api/compress", map[string]any{"sources": []string{}, "dest": f.root}, &er); c != 400 {
		t.Errorf("no sources: %d", c)
	}
	if c := f.post("/api/compress", map[string]any{"sources": []string{filepath.Join(f.root, "nope")}, "dest": f.root}, &er); c != 404 {
		t.Errorf("missing: %d", c)
	}
	a := f.write("a.txt", "a")
	if c := f.post("/api/compress", map[string]any{"sources": []string{a}, "dest": f.root, "name": "x/y.zip"}, &er); c != 400 {
		t.Errorf("bad name: %d", c)
	}
	zp := makeZip(t, filepath.Join(f.root, "z.zip"), []arcEnt{{name: "q.txt", body: "q"}})
	if c := f.post("/api/compress", map[string]any{"sources": []string{zp + "!/q.txt"}, "dest": f.root}, &er); c != 400 {
		t.Errorf("archive source: %d", c)
	}
	// compressing a folder into itself does not include the zip
	d := f.mkdir("self")
	f.write("self/f.txt", "f")
	var pr pathResp
	f.post("/api/compress", map[string]any{"sources": []string{d}, "dest": d, "name": "s.zip"}, &pr)
	if got := strings.Join(keys(zipNames(t, pr.Path)), ","); got != "self/,self/f.txt" {
		t.Errorf("self: %s", got)
	}
	// extract errors
	if c := f.post("/api/extract", map[string]any{"archive": a, "dest": f.root}, &er); c != 415 {
		t.Errorf("unsupported: %d", c)
	}
	if c := f.post("/api/extract", map[string]any{"archive": zp, "dest": f.root, "mode": "bogus"}, &er); c != 400 {
		t.Errorf("mode: %d", c)
	}
	if c := f.post("/api/extract", map[string]any{"archive": zp + "!/q.txt", "dest": f.root}, &er); c != 400 {
		t.Errorf("nested: %d", c)
	}
}

func TestExtractHereConflictsAndFormats(t *testing.T) {
	f := newFixture(t)
	dest := f.mkdir("d")
	f.write("d/top.txt", "existing")
	f.mkdir("d/dir")
	ents := []arcEnt{{name: "top.txt", body: "new"}, {name: "dir/in.txt", body: "in"}, {name: "solo.txt", body: "s"}}
	for i, p := range []string{
		makeZip(t, filepath.Join(f.root, "h.zip"), ents),
		makeTar(t, filepath.Join(f.root, "h.tgz"), true, ents),
	} {
		var pr pathResp
		if c := f.post("/api/extract", map[string]any{"archive": p, "dest": dest, "mode": "here"}, &pr); c != 200 {
			t.Fatalf("%s: %d %+v", p, c, pr)
		}
		if pr.Path != dest || pr.Count != 4 {
			t.Errorf("resp %+v", pr)
		}
		n := []string{"2", "3"}[i]
		for rel, want := range map[string]string{"top " + n + ".txt": "new", "dir " + n + "/in.txt": "in"} {
			if b, _ := os.ReadFile(filepath.Join(dest, rel)); string(b) != want {
				t.Errorf("%s: %q", rel, b)
			}
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "top.txt")); string(b) != "existing" {
		t.Error("overwrote existing")
	}
	if !exists(filepath.Join(dest, "solo.txt")) || !exists(filepath.Join(dest, "solo 2.txt")) {
		t.Error("solo files")
	}
	des, _ := os.ReadDir(dest)
	for _, de := range des {
		if strings.HasPrefix(de.Name(), ".strom-x-") {
			t.Error("temp left")
		}
	}
	// undo of the last extract trashes exactly its three items
	var ur struct {
		Label string `json:"label"`
	}
	if c := f.post("/api/undo", map[string]any{}, &ur); c != 200 || ur.Label != "Extract “h.tgz”" {
		t.Fatalf("undo: %d %+v", c, ur)
	}
	for _, rel := range []string{"top 3.txt", "dir 3", "solo 2.txt"} {
		if exists(filepath.Join(dest, rel)) {
			t.Errorf("not undone %s", rel)
		}
	}
	for _, rel := range []string{"top 2.txt", "dir 2", "solo.txt", "top.txt"} {
		if !exists(filepath.Join(dest, rel)) {
			t.Errorf("undo removed %s", rel)
		}
	}
	// default dest = archive's folder, default mode = folder
	var pr pathResp
	f.post("/api/extract", map[string]any{"archive": filepath.Join(f.root, "h.zip")}, &pr)
	if pr.Path != filepath.Join(f.root, "h") {
		t.Errorf("defaults: %+v", pr)
	}
	pr = pathResp{}
	f.post("/api/extract", map[string]any{"archive": filepath.Join(f.root, "h.tgz")}, &pr)
	if pr.Path != filepath.Join(f.root, "h 2") {
		t.Errorf("tgz base name: %+v", pr)
	}
	if archiveBaseName("/x/a.tar.gz") != "a" || archiveBaseName("/x/a.tar.bz2") != "a" || archiveBaseName("/x/b.tgz") != "b" {
		t.Error("archiveBaseName")
	}
}
