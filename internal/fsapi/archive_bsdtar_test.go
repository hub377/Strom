package fsapi

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Captured-style libarchive mtree output (bsdtar -cf - --format=mtree @a.7z).
const sampleMtree = `#mtree
. time=1700000000.0 mode=755 type=dir
./a\040b.txt time=1700000001.500000000 mode=644 size=5 type=file
./dir type=dir mode=755 time=1700000000.0
./dir/x\134y\1331\135.txt size=3 time=1700000000.0 mode=600 type=file
./dir/lnk type=link link=../a\040b.txt mode=777 time=1700000000.0
/set type=file mode=644 uid=0
./setfile size=7 time=1700000002.0
./long\
 size=4 time=1700000003.0
/unset all
./fifo type=fifo
../escape size=1 type=file
./deep/only/file.txt size=2 time=1700000004.0 type=file
`

func TestParseMtree(t *testing.T) {
	var got []mtreeEntry
	if err := parseMtree(strings.NewReader(sampleMtree), func(e mtreeEntry) error {
		got = append(got, e)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	byName := map[string]mtreeEntry{}
	for _, e := range got {
		byName[e.name] = e
	}
	if e := byName["./a b.txt"]; e.typ != "file" || e.size != 5 || e.mode != 0o644 ||
		!e.mtime.Equal(time.Unix(1700000001, 500000000)) {
		t.Errorf("a b.txt: %+v", e)
	}
	if e := byName[`./dir/x\y[1].txt`]; e.size != 3 || e.mode != 0o600 {
		t.Errorf("escaped: %+v", e)
	}
	if e := byName["./dir/lnk"]; e.typ != "link" || e.link != "../a b.txt" {
		t.Errorf("link: %+v", e)
	}
	if e := byName["./setfile"]; e.typ != "file" || e.mode != 0o644 || e.size != 7 {
		t.Errorf("/set: %+v", e)
	}
	if e := byName["./long"]; e.size != 4 {
		t.Errorf("continuation: %+v", e)
	}
	if e := byName["./fifo"]; e.typ != "fifo" || e.mode != 0 {
		t.Errorf("/unset: %+v", e)
	}
	if mtreeUnvis(`a\sb\tc\\d\043`) != "a b\tc\\d#" {
		t.Error("unvis")
	}
	if globEscape(`a*b?[c]\d`) != `a\*b\?\[c\]\\d` {
		t.Error(globEscape(`a*b?[c]\d`))
	}
}

const fakeBsdtar = `#!/bin/sh
printf '%s\n' "$*" >> "$FAKE_BSDTAR_LOG"
unesc() { printf '%s' "$1" | sed 's/\\\(.\)/\1/g'; }
case "$1" in
-cf) eval "a=\${$#}"; a=${a#@}; cat "$a.mtree" ;;
-xOqf) n=$(unesc "$4"); cat "$2.d/$n" || exit 1 ;;
-xf)
  if [ $# -ge 7 ]; then
    n=$(unesc "$7"); mkdir -p "$4/$(dirname "$n")"; cp -a "$2.d/$n" "$4/$n"
  else
    cp -a "$2.d/." "$4/"
  fi ;;
*) exit 2 ;;
esac
`

func TestBsdtarBackedArchive(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	f := newFixture(t)
	tools := t.TempDir()
	bin := filepath.Join(tools, "bsdtar")
	logf := filepath.Join(tools, "log")
	// The log path is written into the fake: tools get a minimal environment (AD-9).
	os.WriteFile(bin, []byte(strings.ReplaceAll(fakeBsdtar, "$FAKE_BSDTAR_LOG", logf)), 0o755)
	restore := setBsdtarPath(bin)
	defer restore()

	arch := f.write("pack.7z", "7z bytes")
	os.WriteFile(arch+".mtree", []byte(sampleMtree), 0o644)
	// content tree the fake extracts from
	f.write("pack.7z.d/a b.txt", "hello")
	f.write(`pack.7z.d/dir/x\y[1].txt`, "xyz")
	f.write("pack.7z.d/deep/only/file.txt", "dp")

	var lr listResp
	f.get("/api/list", q("path", f.root), &lr)
	for _, e := range lr.Entries {
		if e.Name == "pack.7z" && !e.Archive {
			t.Error("7z not flagged with bsdtar")
		}
	}
	lr = listResp{}
	if c := f.get("/api/list", q("path", arch+"!/"), &lr); c != 200 {
		t.Fatal(c)
	}
	if got := strings.Join(names(lr.Entries), ","); got != "deep,dir,a b.txt,long,setfile" {
		t.Errorf("entries: %s", got)
	}
	lr = listResp{}
	f.get("/api/list", q("path", arch+"!/dir"), &lr)
	if got := strings.Join(names(lr.Entries), ","); got != "lnk,x\\y[1].txt" {
		t.Errorf("dir: %s", got)
	}
	if txt, c := f.text(arch+`!/dir/x\y[1].txt`, ""); c != 200 || txt.Text != "xyz" {
		t.Errorf("text: %d %+v", c, txt)
	}
	if rec := f.do("GET", "/api/raw", q("path", arch+"!/a b.txt"), map[string]string{"Range": "bytes=1-2"}); rec.Code != 206 || rec.Body.String() != "el" {
		t.Errorf("raw: %d %q", rec.Code, rec.Body.String())
	}
	if _, c := f.text(arch+"!/setfile", ""); c != 400 { // fake fails → bsdtar error
		t.Errorf("missing content: %d", c)
	}
	// copy a file and a subtree out
	out := f.mkdir("out")
	var or opResp
	f.post("/api/copy", map[string]any{"sources": []string{arch + "!/a b.txt", arch + "!/deep"}, "dest": out}, &or)
	for _, r := range or.Results {
		if r.Error != "" {
			t.Errorf("copy: %+v", r)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(out, "a b.txt")); string(b) != "hello" {
		t.Errorf("copied file %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(out, "deep/only/file.txt")); string(b) != "dp" {
		t.Errorf("copied dir %q", b)
	}
	// full extract
	var xr struct {
		Path  string `json:"path"`
		Count int    `json:"count"`
	}
	if c := f.post("/api/extract", map[string]any{"archive": arch, "dest": out, "mode": "folder"}, &xr); c != 200 {
		t.Fatalf("extract %d", c)
	}
	if xr.Path != filepath.Join(out, "pack") || !exists(filepath.Join(xr.Path, "dir", `x\y[1].txt`)) {
		t.Errorf("extract: %+v", xr)
	}
	// exact command lines
	logb, _ := os.ReadFile(logf)
	log := string(logb)
	for _, want := range []string{
		"-cf - --format=mtree @" + arch,
		"-xOqf " + arch + ` -- dir/x\\y\[1\].txt`,
		"-xf " + arch + " -C ",
		"--no-same-owner -- deep",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("log lacks %q:\n%s", want, log)
		}
	}
	if fi, err := os.Stat(xr.Path); err != nil || !fi.IsDir() || fi.Mode()&fs.ModeSymlink != 0 {
		t.Error("extract target")
	}
	// no temp folders left behind
	des, _ := os.ReadDir(out)
	for _, de := range des {
		if strings.HasPrefix(de.Name(), ".strom-x-") {
			t.Errorf("leftover %s", de.Name())
		}
	}
}
