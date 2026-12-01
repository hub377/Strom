package fsapi

import (
	"os"
	"path/filepath"
	"testing"

	"strom/internal/platform"
)

const testQuarantine = "0083;65f00000;Safari;F5A1B2C3-0000-4000-8000-000000000000"

// requireXattrs skips when the temp file system has no user xattrs.
func requireXattrs(t *testing.T, dir string) {
	t.Helper()
	if !platform.XattrSupported(dir) {
		t.Skip("file system without (user) extended attributes")
	}
}

func quarantineOf(p string) string { return string(platform.Quarantine(p)) }

func TestCopyMovePreserveXattrs(t *testing.T) {
	f := newFixture(t)
	requireXattrs(t, f.root)
	a := f.write("src/a.txt", "a")
	d := f.mkdir("src/d")
	f.write("src/d/inner.txt", "i")
	tags := []byte("bplist00-tags")
	for _, p := range []string{a, d, filepath.Join(d, "inner.txt")} {
		if err := platform.SetXattr(p, "com.apple.metadata:_kMDItemUserTags", tags); err != nil {
			t.Fatal(err)
		}
		platform.SetXattr(p, platform.QuarantineXattr, []byte(testQuarantine))
	}
	check := func(label, p string) {
		t.Helper()
		v, err := platform.GetXattr(p, "com.apple.metadata:_kMDItemUserTags")
		if err != nil || string(v) != string(tags) || quarantineOf(p) != testQuarantine {
			t.Errorf("%s: xattrs lost on %s (%q, %v)", label, p, v, err)
		}
	}
	// sync copy
	dest := f.mkdir("dest")
	var r opResp
	f.post("/api/copy", map[string]any{"sources": []string{a, d}, "dest": dest}, &r)
	check("copy", filepath.Join(dest, "a.txt"))
	check("copy", filepath.Join(dest, "d"))
	check("copy", filepath.Join(dest, "d/inner.txt"))
	// job copy
	dest2 := f.mkdir("dest2")
	f.runJob(map[string]any{"kind": "copy", "sources": []string{a, d}, "dest": dest2})
	check("job copy", filepath.Join(dest2, "a.txt"))
	check("job copy", filepath.Join(dest2, "d/inner.txt"))
	// move (rename keeps them; cross-device uses the same copy code)
	f.post("/api/move", map[string]any{"sources": []string{filepath.Join(dest2, "a.txt")}, "dest": dest}, &r)
	check("move", r.Results[0].Target)
	// platform copy directly (cross-device move path)
	if err := platform.CopyTree(d, filepath.Join(f.root, "d-copy")); err != nil {
		t.Fatal(err)
	}
	check("CopyTree", filepath.Join(f.root, "d-copy/inner.txt"))
}

func TestExtractPropagatesQuarantine(t *testing.T) {
	f := newFixture(t)
	requireXattrs(t, f.root)
	zp := makeZip(t, filepath.Join(f.root, "dl.zip"), []arcEnt{
		{name: "App/"}, {name: "App/run.sh", body: "#!/bin/sh", mode: 0o755}, {name: "readme.txt", body: "r"},
		{name: "App/link", symlink: "run.sh"},
	})
	if err := platform.SetXattr(zp, platform.QuarantineXattr, []byte(testQuarantine)); err != nil {
		t.Fatal(err)
	}
	all := func(label, root string) {
		t.Helper()
		n := 0
		filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
			if err != nil || info.Mode()&os.ModeSymlink != 0 {
				return nil
			}
			n++
			if quarantineOf(p) != testQuarantine {
				t.Errorf("%s: %s not quarantined", label, p)
			}
			return nil
		})
		if n == 0 {
			t.Errorf("%s: nothing at %s", label, root)
		}
	}
	// /api/extract folder + here
	out := f.mkdir("out")
	var pr struct {
		Path string `json:"path"`
	}
	f.post("/api/extract", map[string]any{"archive": zp, "dest": out, "mode": "folder"}, &pr)
	all("extract folder", pr.Path)
	here := f.mkdir("here")
	f.post("/api/extract", map[string]any{"archive": zp, "dest": here, "mode": "here"}, &pr)
	all("extract here App", filepath.Join(here, "App"))
	all("extract here readme", filepath.Join(here, "readme.txt"))
	// copying out of x.zip!/… (sync + job)
	cp := f.mkdir("cp")
	var r opResp
	f.post("/api/copy", map[string]any{"sources": []string{zp + "!/App", zp + "!/readme.txt"}, "dest": cp}, &r)
	all("copy out", filepath.Join(cp, "App"))
	all("copy out file", filepath.Join(cp, "readme.txt"))
	cj := f.mkdir("cj")
	f.runJob(map[string]any{"kind": "copy", "sources": []string{zp + "!/"}, "dest": cj})
	all("job copy root", filepath.Join(cj, "dl"))
	ej := f.mkdir("ej")
	f.runJob(map[string]any{"kind": "extract", "archive": zp, "dest": ej, "mode": "here"})
	all("job extract", filepath.Join(ej, "App"))
	all("job extract file", filepath.Join(ej, "readme.txt"))
	if quarantineOf(ej) != "" {
		t.Error("existing destination folder must not be quarantined")
	}

	// an archive without quarantine adds none
	clean := makeZip(t, filepath.Join(f.root, "clean.zip"), []arcEnt{{name: "c.txt", body: "c"}})
	f.post("/api/extract", map[string]any{"archive": clean, "dest": out, "mode": "folder"}, &pr)
	if q := quarantineOf(filepath.Join(pr.Path, "c.txt")); q != "" {
		t.Errorf("unexpected quarantine %q", q)
	}
}
