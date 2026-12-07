package fsapi

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// caseFoldingDir returns a folder on a file system that finds a name under
// another spelling (macOS volumes are case-insensitive by default; on Linux
// a ciopfs mount when ciopfs and FUSE are available), or skips the test.
// Call it before newFixture, so the mount goes away after the API closed.
func caseFoldingDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	probe := filepath.Join(dir, "Probe")
	if err := os.Mkdir(probe, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := os.Stat(filepath.Join(dir, "PROBE"))
	os.Remove(probe)
	if err == nil {
		return dir
	}
	bin, err := exec.LookPath("ciopfs")
	if err != nil {
		t.Skip("needs a case-insensitive file system or ciopfs")
	}
	src, mnt := filepath.Join(dir, "src"), filepath.Join(dir, "mnt")
	os.Mkdir(src, 0o755)
	os.Mkdir(mnt, 0o755)
	// use_ino: one item has one inode number under every spelling
	if out, err := exec.Command(bin, "-o", "use_ino", src, mnt).CombinedOutput(); err != nil {
		t.Skipf("ciopfs: %v %s", err, out)
	}
	t.Cleanup(func() {
		if exec.Command("fusermount", "-u", mnt).Run() != nil && exec.Command("umount", mnt).Run() != nil {
			exec.Command("umount", "-l", mnt).Run()
		}
	})
	if _, err := os.Stat(filepath.Join(mnt, ".")); err != nil {
		t.Skipf("ciopfs mount: %v", err)
	}
	return mnt
}

// A folder name with a control character must not reach the defaults
// domain: `defaults export` writes such characters as they are, the XML
// reader can't read them back, and every setting then stopped loading and
// saving (lastPath is written 2 s after any navigation).
func TestSettingsRefuseTextAPlistCannotCarry(t *testing.T) {
	s := NewSettings(NewSettingsStore(t.TempDir(), false), "")
	for _, p := range []string{
		"/Users/demo/Downloads/evil\x01dir",
		"/Users/demo/a\x1fb",
		"/Users/demo/a\rb", // read back as "a\nb": another folder
		"/Users/demo/a\uFFFEb",
		"/Users/demo/a\uFFFFb",
	} {
		for _, k := range []string{"lastPath", "newWindowPath"} {
			if _, err := s.Update(map[string]any{k: p}); err == nil {
				t.Errorf("%s %q accepted", k, p)
			}
		}
	}
	for _, v := range []any{"a\x01b", []any{"x", "a\x02b"}, map[string]any{"k\x03": "v"}} {
		if _, err := s.Update(map[string]any{"someTool": v}); err == nil {
			t.Errorf("unknown key value %q accepted", v)
		}
	}
	// what a property list carries is still stored
	eff, err := s.Update(map[string]any{"lastPath": "/Users/demo/Příloha\tA\nB", "someTool": "line 1\r\nline 2"})
	if err != nil || eff["lastPath"] != "/Users/demo/Příloha\tA\nB" {
		t.Fatalf("%v %v", eff["lastPath"], err)
	}
}

// One value that the XML reader can't read (stored by an older version or
// by hand) must not make every other setting unreadable and unsaveable.
func TestSettingsDefaultsLoadSurvivesUnreadableCharacters(t *testing.T) {
	fakeDefaults(t, "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<plist version=\"1.0\"><dict>"+
		"<key>view</key><string>list</string>"+
		"<key>lastPath</key><string>/Users/demo/evil\x01dir\uFFFE</string>"+
		"<key>note\x02</key><string>a\x1fb</string></dict></plist>\n")
	s := NewSettings(NewSettingsStore(t.TempDir(), true), "")
	eff, err := s.Effective()
	if err != nil {
		t.Fatal(err)
	}
	if eff["view"] != "list" || eff["lastPath"] != "/Users/demo/evil\uFFFDdir\uFFFD" || eff["note\uFFFD"] != "a\uFFFDb" {
		t.Fatalf("%q", eff)
	}
	if _, err := s.Update(map[string]any{"lastPath": "/Users/demo/Documents"}); err != nil {
		t.Fatal(err)
	}
}

// The undo fingerprint of a tree stops after sigMaxEntries items, so two
// fingerprints of a large tree matched while a file further on was edited,
// and undo of a copy moved the edited copy to the Trash.
func TestUndoCopyOfLargeTreeNeverTrashesUnverifiedChanges(t *testing.T) {
	f := newFixture(t)
	big := f.mkdir("dst/big")
	for i := 0; i <= sigMaxEntries; i++ {
		if err := os.WriteFile(filepath.Join(big, fmt.Sprintf("f%05d", i)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	notes := f.write("dst/big/zz_notes.txt", "draft")
	f.api.recordCopyUndo([]string{big})
	if err := os.WriteFile(notes, []byte("draft and an afternoon of work"), 0o644); err != nil {
		t.Fatal(err)
	}
	u, c := f.undo()
	if c != 409 || !strings.Contains(u.Error, "too large to check") {
		t.Errorf("undo %d %+v", c, u)
	}
	if b, err := os.ReadFile(notes); err != nil || string(b) != "draft and an afternoon of work" {
		t.Fatalf("the edited copy was moved: %v", err)
	}
}

// Spotlight reports a hit under the spelling it indexed. A folder opened
// under another letter case (~/documents for ~/Documents) dropped every
// hit, and content searches and smart folders with Contents showed nothing.
func TestSpotlightHitsUnderAnotherCaseOfTheRoot(t *testing.T) {
	ci := caseFoldingDir(t)
	f := newFixture(t)
	stored := filepath.Join(ci, "Documents")
	if err := os.MkdirAll(stored, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stored, "budget.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	typed := filepath.Join(ci, "documents")
	fakeMdfind(t, []string{filepath.Join(stored, "budget.txt")}, "")
	code, res := f.search(url.Values{"path": {typed}, "q": {"budget"}, "content": {"1"}})
	if code != 200 || res.Engine != "spotlight" || len(res.Entries) != 1 || res.Entries[0].Path != filepath.Join(typed, "budget.txt") {
		t.Fatalf("search: %d %+v", code, res)
	}
	var r smartResp
	body := map[string]any{"smart": []any{map[string]any{"id": "s", "name": "S", "scope": typed, "query": "budget", "contents": true}}}
	if c := f.post("/api/smart", body, &r); c != 200 {
		t.Fatalf("%d %+v", c, r)
	}
	var s searchResp
	if c := f.get("/api/smart/run", url.Values{"id": {"s"}}, &s); c != 200 || len(s.Entries) != 1 || s.Entries[0].Path != filepath.Join(typed, "budget.txt") {
		t.Fatalf("smart folder: %d %+v", c, s)
	}
}

// The same on any file system: a hit reported through a link to the root
// is under the root, a hit in a sibling folder at the same depth is not.
func TestSpotlightHitsUnderALinkToTheRoot(t *testing.T) {
	f := newFixture(t)
	f.write("docs/budget.txt", "x")
	f.write("other/budget.txt", "x")
	if err := os.Symlink(filepath.Join(f.root, "docs"), filepath.Join(f.root, "alias")); err != nil {
		t.Fatal(err)
	}
	fakeMdfind(t, []string{f.root + "/alias/budget.txt", f.root + "/other/budget.txt", f.root + "/alias"}, "")
	root := filepath.Join(f.root, "docs")
	code, res := f.search(url.Values{"path": {root}, "q": {"budget"}, "content": {"1"}})
	if code != 200 || res.Engine != "spotlight" || relNames(root, res.Entries) != "budget.txt" {
		t.Fatalf("%d %+v", code, res)
	}
}

// On a volume that finds a name under another spelling, the new name finds
// the item itself. A respelling that strings.EqualFold does not see (NFD
// "Café" from an old disk retyped as NFC, or İ against i + U+0307) was
// refused as "already exists".
func TestRenameToAnotherSpellingOfItsOwnName(t *testing.T) {
	ci := caseFoldingDir(t)
	f := newFixture(t)
	var from, to string
	for _, pair := range [][2]string{
		{"Café.txt", "Café.txt"}, // NFD → NFC (APFS, HFS+)
		{"İx.txt", "i̇x.txt"},     // full case folding (ciopfs)
	} {
		p := filepath.Join(ci, pair[0])
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		a, _ := os.Lstat(p)
		if b, err := os.Lstat(filepath.Join(ci, pair[1])); err == nil && os.SameFile(a, b) && !strings.EqualFold(pair[0], pair[1]) {
			from, to = pair[0], pair[1]
			break
		}
		os.Remove(p)
	}
	if from == "" {
		t.Skip("this file system tells the spellings apart")
	}
	var pr pathResp
	if c := f.post("/api/rename", map[string]any{"path": filepath.Join(ci, from), "newName": to}, &pr); c != 200 || pr.Path != filepath.Join(ci, to) {
		t.Fatalf("rename: %d %+v", c, pr)
	}
	des, err := os.ReadDir(ci)
	var names []string
	for _, d := range des {
		// a FUSE mount (ciopfs) keeps a file removed while still open as
		// .fuse_hidden*: not an item the rename made
		if !strings.HasPrefix(d.Name(), ".fuse_hidden") {
			names = append(names, d.Name())
		}
	}
	if err != nil || len(names) != 1 || names[0] != to {
		t.Fatalf("listing after the rename: %q %v", names, err)
	}
}

// A second hard link is the same file under another name: renaming onto it
// would do nothing and still report success, so it stays a conflict.
func TestRenameOntoAHardLinkIsAConflict(t *testing.T) {
	f := newFixture(t)
	a := f.write("a.txt", "x")
	b := filepath.Join(f.root, "b.txt")
	if err := os.Link(a, b); err != nil {
		t.Skip(err)
	}
	var pr pathResp
	if c := f.post("/api/rename", map[string]any{"path": a, "newName": "b.txt"}, &pr); c != 409 {
		t.Errorf("rename onto a hard link: %d %+v", c, pr)
	}
	if !exists(a) || !exists(b) {
		t.Error("a name is gone")
	}
}
