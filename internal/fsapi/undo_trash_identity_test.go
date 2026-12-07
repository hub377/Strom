package fsapi

import (
	"os"
	"path/filepath"
	"testing"
)

// Undo puts back from the Trash only the item that was moved there. After
// Empty Trash, Finder reuses the freed name for the next item trashed with
// the same name; undo must not move that unrelated item into the old folder.

// recycleTrashSlot empties the Trash slot and puts an unrelated item with
// the same name there, as Finder does after Empty Trash.
func recycleTrashSlot(t *testing.T, slot, otherDir string) {
	t.Helper()
	other := filepath.Join(otherDir, filepath.Base(slot))
	if err := os.MkdirAll(otherDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, []byte("UNRELATED file trashed elsewhere"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(slot); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(other, slot); err != nil {
		t.Fatal(err)
	}
}

func TestUndoTrashRefusesARecycledTrashSlot(t *testing.T) {
	f := newFixture(t)
	p := f.write("Work/A/report.pdf", "ORIGINAL")
	var r opResp
	if c := f.post("/api/trash", map[string]any{"paths": []string{p}}, &r); c != 200 || len(r.Results) != 1 {
		t.Fatalf("trash: %d %+v", c, r)
	}
	slot := r.Results[0].Target
	recycleTrashSlot(t, slot, filepath.Join(f.root, "Desktop"))
	var ur map[string]any
	if c := f.post("/api/undo", map[string]any{}, &ur); c != 409 {
		t.Fatalf("undo with a different item in the Trash slot: %d %v", c, ur)
	}
	if exists(p) {
		t.Fatal("the unrelated item was put into Work/A")
	}
	if b, _ := os.ReadFile(slot); string(b) != "UNRELATED file trashed elsewhere" {
		t.Fatal("the unrelated item left the Trash")
	}
}

func TestUndoTrashStillWorks(t *testing.T) {
	f := newFixture(t)
	p := f.write("Work/A/report.pdf", "ORIGINAL")
	d := f.write("Work/B/inner.txt", "x")
	var r opResp
	if c := f.post("/api/trash", map[string]any{"paths": []string{p, filepath.Dir(d)}}, &r); c != 200 {
		t.Fatalf("trash: %d %+v", c, r)
	}
	// a folder in the Trash may get a .DS_Store when Finder shows it
	for _, res := range r.Results {
		if fi, err := os.Stat(res.Target); err == nil && fi.IsDir() {
			os.WriteFile(filepath.Join(res.Target, ".DS_Store"), []byte("x"), 0o644)
		}
	}
	if c := f.post("/api/undo", map[string]any{}, nil); c != 200 {
		t.Fatalf("undo: %d", c)
	}
	if b, _ := os.ReadFile(p); string(b) != "ORIGINAL" || !exists(d) {
		t.Fatal("not put back")
	}
}

func TestUndoJobRefusesARecycledTrashSlotOfAReplacedItem(t *testing.T) {
	f := newFixture(t)
	src := f.write("src/x.txt", "NEW")
	dst := f.write("dst/x.txt", "OLD")
	f.runJob(map[string]any{"kind": "copy", "sources": []string{src}, "dest": filepath.Dir(dst), "conflict": "replace"})
	if b, _ := os.ReadFile(dst); string(b) != "NEW" {
		t.Fatalf("not replaced: %q", b)
	}
	slot := filepath.Join(f.trash, "x.txt")
	if b, _ := os.ReadFile(slot); string(b) != "OLD" {
		t.Fatalf("the replaced item is not at %s: %q", slot, b)
	}
	recycleTrashSlot(t, slot, filepath.Join(f.root, "Desktop"))
	if c := f.post("/api/undo", map[string]any{}, nil); c != 409 {
		t.Fatalf("undo with a different item in the Trash slot: %d", c)
	}
	if b, _ := os.ReadFile(dst); string(b) != "NEW" {
		t.Fatalf("undo changed dst/x.txt: %q", b)
	}
	if b, _ := os.ReadFile(slot); string(b) != "UNRELATED file trashed elsewhere" {
		t.Fatal("the unrelated item left the Trash")
	}
}

func TestUndoRuleTrashRefusesARecycledTrashSlot(t *testing.T) {
	f := newRulesFix(t)
	p := f.write("in/old.jpg", "ORIGINAL")
	rules := f.saveRules(map[string]any{"id": "t", "name": "Trash photos", "enabled": false, "folder": filepath.Join(f.root, "in"),
		"conditions": []any{cond("ext", "is", "jpg")}, "actions": []any{map[string]any{"type": "trash"}}})
	var out ruleRunResp
	if code := f.do("POST", "/api/rules/run", map[string]any{"id": rules[0].ID}, &out); code != 200 || out.Processed != 1 {
		t.Fatalf("run %d %+v", code, out)
	}
	slot := filepath.Join(f.trash, "old.jpg")
	if !exists(slot) {
		t.Fatalf("not in the Trash: %+v", out)
	}
	recycleTrashSlot(t, slot, filepath.Join(f.root, "Desktop"))
	if c := f.do("POST", "/api/undo", map[string]any{}, nil); c != 409 {
		t.Fatalf("undo with a different item in the Trash slot: %d", c)
	}
	if exists(p) {
		t.Fatal("the unrelated item was put into the rule's folder")
	}
}
