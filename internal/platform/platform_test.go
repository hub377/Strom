package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNumberedName(t *testing.T) {
	cases := []struct {
		name string
		n    int
		dir  bool
		want string
	}{
		{"doc.txt", 1, false, "doc.txt"},
		{"doc.txt", 2, false, "doc 2.txt"},
		{"archive.tar.gz", 3, false, "archive 3.tar.gz"},
		{".bashrc", 2, false, ".bashrc 2"},
		{"Makefile", 2, false, "Makefile 2"},
		{"my.folder", 2, true, "my.folder 2"},
	}
	for _, c := range cases {
		if got := NumberedName(c.name, c.n, c.dir); got != c.want {
			t.Errorf("%q %d: %q want %q", c.name, c.n, got, c.want)
		}
	}
}

func TestTestTrashEnv(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("STROM_TRASH", filepath.Join(dir, "bin"))
	p := New(true, nil)
	src := filepath.Join(dir, "f.txt")
	os.WriteFile(src, []byte("x"), 0o644)
	target, err := p.Trash(src)
	if err != nil || target != filepath.Join(dir, "bin", "f.txt") {
		t.Fatalf("trash: %q %v", target, err)
	}
	if _, err := os.Stat(target); err != nil {
		t.Error(err)
	}
	if err := p.Open(src); err != nil {
		t.Error(err)
	}
}

func TestChromeQuietFlags(t *testing.T) {
	want := map[string]bool{"--no-first-run": true, "--no-default-browser-check": true, "--disable-background-networking": true,
		"--disable-sync": true, "--disable-component-update": true, "--disable-features=Translate,MediaRouter": true}
	for _, f := range ChromeQuietFlags {
		delete(want, f)
	}
	if len(want) != 0 {
		t.Errorf("missing flags %v", want)
	}
}
