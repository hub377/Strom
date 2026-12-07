package fsapi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// WP F A-07: no rename may replace an item that another program puts at the
// target name between Strom's check and the rename. The racer below stands
// in for that program: it creates the target right before the real rename.

// raceRename makes *seam create target-with-content "OTHER" just before the
// rename to want runs, once.
func raceRename(t *testing.T, seam *func(string, string) error, want string) {
	t.Helper()
	orig := *seam
	done := false
	*seam = func(from, to string) error {
		if !done && filepath.Base(to) == want {
			done = true
			if err := os.WriteFile(to, []byte("OTHER"), 0o644); err != nil {
				t.Errorf("racer: %v", err)
			}
		}
		return orig(from, to)
	}
	t.Cleanup(func() { *seam = orig })
}

func TestExtractHereNeverReplacesAConcurrentItem(t *testing.T) {
	f := newFixture(t)
	dest := f.mkdir("Downloads")
	zp := makeZip(t, filepath.Join(f.root, "in.zip"), []arcEnt{{name: "dl.bin", body: "EXTRACTED"}})
	raceRename(t, &renameExcl, "dl.bin")
	var pr pathResp
	if c := f.post("/api/extract", map[string]any{"archive": zp, "dest": dest, "mode": "here"}, &pr); c != 200 {
		t.Fatalf("extract: %d %+v", c, pr)
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "dl.bin")); string(b) != "OTHER" {
		t.Fatalf("the other program's dl.bin was replaced: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "dl 2.bin")); string(b) != "EXTRACTED" {
		t.Fatalf("the extracted item did not move to the next free name: %q", b)
	}
}

func TestRenameUndoNeverReplacesAConcurrentItem(t *testing.T) {
	f := newFixture(t)
	f.write("b.txt", "MINE")
	old, cur := filepath.Join(f.root, "a.txt"), filepath.Join(f.root, "b.txt")
	f.api.recordRenameUndo(old, cur)
	raceRename(t, &renameExcl, "a.txt")
	var ur map[string]any
	if c := f.post("/api/undo", map[string]any{}, &ur); c != 409 {
		t.Fatalf("undo onto a name taken meanwhile: %d %v", c, ur)
	}
	if b, _ := os.ReadFile(old); string(b) != "OTHER" {
		t.Fatalf("the other program's a.txt was replaced: %q", b)
	}
	if b, _ := os.ReadFile(cur); string(b) != "MINE" {
		t.Fatalf("the renamed item is gone: %q", b)
	}
}

func TestRenameUndoCaseOnlyStillWorks(t *testing.T) {
	f := newFixture(t)
	p := f.write("Report.txt", "R")
	// a case-only rename on a case-sensitive test volume is a plain rename;
	// what matters is that the exclusive rename does not refuse it
	f.api.recordRenameUndo(filepath.Join(f.root, "report.txt"), p)
	if c := f.post("/api/undo", map[string]any{}, nil); c != 200 {
		t.Fatalf("undo: %d", c)
	}
	if !exists(filepath.Join(f.root, "report.txt")) {
		t.Fatal("not renamed back")
	}
}

func TestBatchRenameNeverReplacesAConcurrentItem(t *testing.T) {
	f := bxNew(t)
	a := f.write("a.txt", "MINE")
	raceRename(t, &brRename, "b.txt")
	var res bxBR
	code := f.do("POST", "/api/batchrename", map[string]any{"items": []map[string]string{{"path": a, "newName": "b.txt"}}}, &res)
	if code != 409 || !strings.Contains(res.Error, "already exists") {
		t.Fatalf("batch rename onto a name taken meanwhile: %d %+v", code, res)
	}
	if f.read("b.txt") != "OTHER" {
		t.Fatal("the other program's b.txt was replaced")
	}
	if f.read("a.txt") != "MINE" {
		t.Fatal("not rolled back to the old name")
	}
}

func TestBatchRenameRollbackNeverReplacesAConcurrentItem(t *testing.T) {
	f := bxNew(t)
	a := f.write("a.txt", "MINE")
	b := f.write("b.txt", "B")
	// the second item's rename fails after the first one is done;
	// meanwhile another program takes the old name a.txt that the rollback
	// wants back
	orig := brRename
	brRename = func(from, to string) error {
		if filepath.Base(to) == "d.txt" {
			os.WriteFile(a, []byte("OTHER"), 0o644)
			return os.ErrPermission
		}
		return orig(from, to)
	}
	t.Cleanup(func() { brRename = orig })
	var res bxBR
	code := f.do("POST", "/api/batchrename", map[string]any{"items": []map[string]string{
		{"path": a, "newName": "c.txt"}, {"path": b, "newName": "d.txt"},
	}}, &res)
	if code == 200 {
		t.Fatalf("batch rename should fail: %+v", res)
	}
	if f.read("a.txt") != "OTHER" {
		t.Fatal("the rollback replaced the other program's a.txt")
	}
	if f.read("a 2.txt") != "MINE" || !strings.Contains(res.Error, "“a.txt” is now named “a 2.txt”") {
		ents, _ := os.ReadDir(f.root)
		t.Fatalf("the item that couldn't get its name back must take the next free name and be named: %+v %v", res, ents)
	}
}
