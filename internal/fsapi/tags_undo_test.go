package fsapi

import (
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"

	"strom/internal/finder"
)

func undoItems(t *testing.T, f *fixture) []UndoEntry {
	t.Helper()
	var out struct {
		Items []UndoEntry `json:"items"`
	}
	if code := f.get("/api/undo", nil, &out); code != 200 {
		t.Fatalf("undo list %d", code)
	}
	return out.Items
}

// A rule's tag step is undone as the change it made: a tag added in Finder
// after the rule ran stays.
func TestRuleTagUndoKeepsLaterTags(t *testing.T) {
	f := newRulesFix(t)
	requireXattrs(t, f.root)
	finder.SetTagTestMode(true)
	a := f.write("in/a.pdf", "a")
	if err := finder.WriteTags(a, []finder.Tag{{Name: "Blue", Color: "blue"}}); err != nil {
		t.Fatal(err)
	}
	rules := f.saveRules(map[string]any{"id": "mark", "name": "Mark", "enabled": false, "folder": filepath.Join(f.root, "in"),
		"conditions": []any{cond("ext", "is", "pdf")},
		"actions":    []any{map[string]any{"type": "tag", "tags": []string{"Red"}}, map[string]any{"type": "untag", "tags": []string{"Blue"}}}})
	if code := f.do("POST", "/api/rules/run", map[string]any{"id": rules[0].ID}, nil); code != 200 {
		t.Fatalf("run %d", code)
	}
	if got := mustTags(t, a); !reflect.DeepEqual(got, []finder.Tag{{Name: "Red", Color: "red"}}) {
		t.Fatalf("after the rule: %v", got)
	}
	// The user tags the file in Finder (outside Strom's undo journal).
	if _, err := finder.ChangeTags(a, []finder.Tag{{Name: "Important", Color: "orange"}}, nil); err != nil {
		t.Fatal(err)
	}
	if code := f.do("POST", "/api/undo", nil, nil); code != 200 {
		t.Fatalf("undo %d", code)
	}
	want := []finder.Tag{{Name: "Important", Color: "orange"}, {Name: "Blue", Color: "blue"}}
	if got := mustTags(t, a); !reflect.DeepEqual(got, want) {
		t.Fatalf("after undoing the rule: %v, want %v", got, want)
	}
}

// Undo never writes the old tags onto another file that now has the name.
func TestRuleTagUndoRefusesReplacedFile(t *testing.T) {
	f := newRulesFix(t)
	requireXattrs(t, f.root)
	finder.SetTagTestMode(true)
	a := f.write("in/a.pdf", "a")
	rules := f.saveRules(map[string]any{"id": "mark", "name": "Mark", "enabled": false, "folder": filepath.Join(f.root, "in"),
		"conditions": []any{cond("ext", "is", "pdf")},
		"actions":    []any{map[string]any{"type": "tag", "tags": []string{"Red"}}}})
	if code := f.do("POST", "/api/rules/run", map[string]any{"id": rules[0].ID}, nil); code != 200 {
		t.Fatalf("run %d", code)
	}
	tmp := filepath.Join(f.root, "new.pdf")
	os.WriteFile(tmp, []byte("another file"), 0o644)
	other := []finder.Tag{{Name: "Red", Color: "red"}, {Name: "Other", Color: "gray"}}
	if err := finder.WriteTags(tmp, other); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, a); err != nil {
		t.Fatal(err)
	}
	if code := f.do("POST", "/api/undo", nil, nil); code != http.StatusConflict {
		t.Fatalf("undo on a replaced file: %d, want 409", code)
	}
	if got := mustTags(t, a); !reflect.DeepEqual(got, other) {
		t.Fatalf("the replacing file's tags changed: %v", got)
	}
}

// A tag edit by the user (context menu, Shortcuts) is one undo entry, so
// ⌘Z takes it back instead of an older, unrelated operation.
func TestTagEditsAreUndoable(t *testing.T) {
	f := newFixture(t)
	requireXattrs(t, f.root)
	finder.SetTagTestMode(true)
	if code := f.post("/api/mkdir", createReq{f.root, "Earlier"}, nil); code != 200 {
		t.Fatalf("mkdir %d", code)
	}
	var paths []string
	for _, n := range []string{"1.jpg", "2.jpg", "3.jpg"} {
		p := f.write("photos/"+n, n)
		if err := finder.WriteTags(p, []finder.Tag{{Name: "Client A", Color: "purple"}, {Name: "Keep", Color: "none"}}); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	var r tagsResp
	if code := f.post("/api/tags/set", map[string]any{"paths": paths, "remove": []string{"Client A"}}, &r); code != 200 {
		t.Fatalf("set %d %+v", code, r)
	}
	items := undoItems(t, f)
	if len(items) != 2 || items[0].Source != UndoSourceUser || items[0].Label != "Remove tag “Client A” from 3 items" || len(items[0].Paths) != 3 {
		t.Fatalf("undo list %+v", items)
	}
	// A tag set on one file since stays when the edit is undone.
	if _, err := finder.ChangeTags(paths[0], []finder.Tag{{Name: "Later", Color: "green"}}, nil); err != nil {
		t.Fatal(err)
	}
	if code := f.post("/api/undo", map[string]any{}, nil); code != 200 {
		t.Fatalf("undo %d", code)
	}
	if got := mustTags(t, paths[0]); !reflect.DeepEqual(got, []finder.Tag{{Name: "Keep", Color: "none"}, {Name: "Later", Color: "green"}, {Name: "Client A", Color: "purple"}}) {
		t.Fatalf("first file: %v", got)
	}
	if got := mustTags(t, paths[2]); !reflect.DeepEqual(got, []finder.Tag{{Name: "Keep", Color: "none"}, {Name: "Client A", Color: "purple"}}) {
		t.Fatalf("third file: %v", got)
	}
	if !pathExists(filepath.Join(f.root, "Earlier")) {
		t.Fatal("⌘Z undid the earlier, unrelated operation")
	}
	if items := undoItems(t, f); len(items) != 1 {
		t.Fatalf("undo list after undo %+v", items)
	}

	// Adding a tag every item already has changes nothing and records nothing.
	if code := f.post("/api/tags/set", map[string]any{"paths": paths[1:], "add": []finder.Tag{{Name: "Keep"}}}, &r); code != 200 {
		t.Fatal(code)
	}
	if items := undoItems(t, f); len(items) != 1 {
		t.Fatalf("a no-op edit was recorded: %+v", items)
	}
	if code := f.post("/api/tags/set", map[string]any{"paths": paths[1:2], "add": []finder.Tag{{Name: "Red", Color: "red"}}}, &r); code != 200 {
		t.Fatal(code)
	}
	if items := undoItems(t, f); len(items) != 2 || items[0].Label != "Add tag “Red” to “2.jpg”" {
		t.Fatalf("undo list %+v", items)
	}
}

// A rule that tags an item and then moves it to another volume is undone
// in full: the move back gives the item a new identity, which must not
// make the tag step refuse.
func TestRuleTagUndoAfterMoveAcrossVolumes(t *testing.T) {
	f := newRulesFix(t)
	requireXattrs(t, f.root)
	finder.SetTagTestMode(true)
	other, err := os.MkdirTemp("/dev/shm", "strom-tags-")
	if err != nil {
		t.Skip("no second volume:", err)
	}
	defer os.RemoveAll(other)
	if !platformXattrs(other) || sameDevice(other, f.root) {
		t.Skip("/dev/shm is not a second volume with user attributes")
	}
	a := f.write("in/a.pdf", "a")
	// Hold the original open: its inode then stays allocated after the move
	// away, so the copy back cannot be given the same number and the item
	// is certain to come back with a new identity.
	held, err := os.Open(a)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	origIno := inodeOf(t, a)
	rules := f.saveRules(map[string]any{"id": "mark", "name": "Mark", "enabled": false, "folder": filepath.Join(f.root, "in"),
		"conditions": []any{cond("ext", "is", "pdf")},
		"actions":    []any{map[string]any{"type": "tag", "tags": []string{"Red"}}, map[string]any{"type": "move", "to": other}}})
	var out ruleRunResp
	if code := f.do("POST", "/api/rules/run", map[string]any{"id": rules[0].ID}, &out); code != 200 {
		t.Fatalf("run %d", code)
	}
	for _, r := range out.Results {
		if r.Error != "" {
			t.Fatalf("result %+v", r)
		}
	}
	moved := filepath.Join(other, "a.pdf")
	if pathExists(a) || !pathExists(moved) {
		t.Fatal("not moved")
	}
	// A tag set on the moved item outside Strom's journal (as Finder would)
	// travels back with it and must survive the undo of the rule's tag.
	if _, err := finder.ChangeTags(moved, []finder.Tag{{Name: "Later", Color: "green"}}, nil); err != nil {
		t.Fatal(err)
	}
	if code := f.do("POST", "/api/undo", nil, nil); code != 200 {
		t.Fatalf("undo %d", code)
	}
	if inodeOf(t, a) == origIno {
		t.Fatal("the item came back with its old inode; the test proves nothing")
	}
	if got := mustTags(t, a); !reflect.DeepEqual(got, []finder.Tag{{Name: "Later", Color: "green"}}) {
		t.Fatalf("tags after undo: %v, want only Later", got)
	}
}

func inodeOf(t *testing.T, p string) uint64 {
	t.Helper()
	fi, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		t.Skip("no inode numbers here")
	}
	return uint64(st.Ino)
}

func platformXattrs(dir string) bool {
	p := filepath.Join(dir, ".probe")
	os.WriteFile(p, nil, 0o644)
	defer os.Remove(p)
	return finder.WriteTags(p, []finder.Tag{{Name: "probe"}}) == nil
}

func sameDevice(a, b string) bool {
	fa, err1 := os.Stat(a)
	fb, err2 := os.Stat(b)
	if err1 != nil || err2 != nil {
		return true
	}
	sa, ok1 := fa.Sys().(*syscall.Stat_t)
	sb, ok2 := fb.Sys().(*syscall.Stat_t)
	return !ok1 || !ok2 || sa.Dev == sb.Dev
}
