package fsapi

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestActionsSelectFromStdout(t *testing.T) {
	f := bxNew(t)
	a := f.write("d/a.txt", "")
	b := f.write("d/b c.txt", "")
	f.script("list.sh", "#!/bin/sh\necho \"$1\"\necho 'not a path'\necho '"+b+"'\necho '/does/not/exist'\necho 'file://"+strings.ReplaceAll(b, " ", "%20")+"'\necho '~/d/a.txt'\n", 0o700)
	os.Chmod(filepath.Join(f.cfg, "actions"), 0o700)
	var res bxRun
	if code := f.do("POST", "/api/actions/run", map[string]any{"id": "script:list.sh", "paths": []string{a}}, &res); code != 200 || !res.OK {
		t.Fatalf("%d %+v", code, res)
	}
	if strings.Join(res.Select, "|") != a+"|"+b {
		t.Fatalf("select %q", res.Select)
	}
}

func TestActionsShortcutOutput(t *testing.T) {
	root := t.TempDir()
	in := filepath.Join(root, "in")
	os.MkdirAll(in, 0o755)
	a := filepath.Join(in, "a.png")
	os.WriteFile(a, nil, 0o644)
	other := filepath.Join(root, "made.txt")
	os.WriteFile(other, nil, 0o644)
	bin := filepath.Join(t.TempDir(), "shortcuts")
	// the fake writes, depending on the shortcut name, a path list, plain
	// text, or a folder of files (several outputs)
	os.WriteFile(bin, []byte(`#!/bin/sh
name="$2"; out=""
while [ $# -gt 0 ]; do [ "$1" = -o ] && out="$2"; shift; done
echo "STROM_DIR=$STROM_DIR"
case "$name" in
paths) printf '%s\n' "`+other+`" > "$out" ;;
text) printf 'hello world\n' > "$out.txt" ;;
files) mkdir "$out"; : > "$out/a.png"; : > "$out/new-only.png" ;;
esac
`), 0o755)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r := actShortcutRun(ctx, bin, "paths", []string{a}, in, root)
	if !r.OK || strings.Join(r.Select, "|") != other || !strings.Contains(r.Stdout, "STROM_DIR="+in) {
		t.Fatalf("paths %+v", r)
	}
	r = actShortcutRun(ctx, bin, "text", []string{a}, in, root)
	if len(r.Select) != 0 || !strings.Contains(r.Stdout, "STROM_DIR") {
		t.Fatalf("text %+v", r)
	}
	r = actShortcutRun(ctx, bin, "files", []string{a}, in, root)
	if strings.Join(r.Select, "|") != a {
		t.Fatalf("files %+v", r)
	}
	if _, err := os.Stat(filepath.Join(in, "new-only.png")); err == nil {
		t.Fatal("output copied into the folder")
	}
	// silent shortcut with text output → stdout
	os.WriteFile(bin, []byte("#!/bin/sh\nwhile [ $# -gt 0 ]; do [ \"$1\" = -o ] && out=\"$2\"; shift; done\nprintf 'result\\n' > \"$out\"\n"), 0o755)
	if r = actShortcutRun(ctx, bin, "x", nil, in, root); r.Stdout != "result" {
		t.Fatalf("silent %+v", r)
	}
}

func TestWatchInternalSubscription(t *testing.T) {
	w := newWatchTest(t)
	dir := w.mkdir("int")
	page := w.mkdir("page")
	got := make(chan string, 16)
	h := w.api.watchHub()
	if n := h.setInternal("test", []string{dir}, func(d string) { got <- d }); n != 1 {
		t.Fatalf("watching %d", n)
	}
	w.mustWatch("p1", 1, page)
	if dirs := h.watchedDirs(); len(dirs) != 1 || dirs[0] != page {
		t.Fatalf("page union %v", dirs)
	}
	w.write("int/x.txt", "x")
	select {
	case d := <-got:
		if d != dir {
			t.Fatalf("callback dir %s", d)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no callback")
	}
	if evs := w.collect(400 * time.Millisecond); changedFor(evs, dir) != 0 {
		t.Fatalf("SSE for an internal-only folder: %v", evs)
	}
	// a folder watched by a page and internally gets both
	h.setInternal("test", []string{page}, func(d string) { got <- d })
	w.write("page/y.txt", "y")
	select {
	case <-got:
	case <-time.After(3 * time.Second):
		t.Fatal("no callback for shared folder")
	}
	if evs := w.collect(600 * time.Millisecond); changedFor(evs, page) == 0 {
		t.Fatal("no SSE for the page folder")
	}
	h.setInternal("test", nil, nil)
	h.mu.Lock()
	n := len(h.intDirs)
	h.mu.Unlock()
	if n != 0 {
		t.Fatalf("intDirs after removal: %d", n)
	}
}
