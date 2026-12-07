package fsapi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// "A folder can't be copied into itself" must hold however the destination
// is spelled. A path typed with the wrong case (~/documents/projects) or a
// firmlink path names the same folder; a string comparison missed it and the
// copy walked into its own growing copy until the path was too long.

// selfCopyTree makes base/Documents with a file and the subfolder projects.
func selfCopyTree(t *testing.T, base string) string {
	t.Helper()
	docs := filepath.Join(base, "Documents")
	for _, d := range []string{"projects", "zz"} {
		if err := os.MkdirAll(filepath.Join(docs, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(docs, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	return docs
}

// assertNoSelfCopy checks that docs holds no copy of itself.
func assertNoSelfCopy(t *testing.T, docs string) {
	t.Helper()
	for _, sub := range []string{"projects", "zz"} {
		if ents, _ := os.ReadDir(filepath.Join(docs, sub)); len(ents) != 0 {
			t.Fatalf("a copy of the folder was written inside itself: %s holds %d items", sub, len(ents))
		}
	}
}

func checkSelfCopyRefused(t *testing.T, f *fixture, docs, dest string) {
	t.Helper()
	var r opResp
	f.post("/api/copy", transferReq{[]string{docs}, dest}, &r)
	if len(r.Results) != 1 || !strings.Contains(r.Results[0].Error, "into itself") {
		assertNoSelfCopy(t, docs)
		t.Fatalf("/api/copy into %s: %+v", dest, r)
	}
	v := f.runJob(map[string]any{"kind": "copy", "sources": []string{docs}, "dest": dest})
	if len(v.Results) != 1 || !strings.Contains(v.Results[0].Error, "into itself") {
		assertNoSelfCopy(t, docs)
		t.Fatalf("copy job into %s: %+v", dest, v)
	}
	v = f.runJob(map[string]any{"kind": "move", "sources": []string{docs}, "dest": dest})
	if len(v.Results) != 1 || !strings.Contains(v.Results[0].Error, "into itself") {
		t.Fatalf("move job into %s: %+v", dest, v)
	}
	assertNoSelfCopy(t, docs)
}

func TestCopyIntoItselfThroughACaseVariant(t *testing.T) {
	ci := caseInsensitiveDir(t)
	f := newFixture(t)
	docs := selfCopyTree(t, ci)
	checkSelfCopyRefused(t, f, docs, filepath.Join(ci, "documents", "projects"))
}

func TestCopyIntoItselfThroughAnAlias(t *testing.T) {
	f := newFixture(t)
	real := t.TempDir()
	docs := selfCopyTree(t, real)
	alias := aliasDir(t, real)
	checkSelfCopyRefused(t, f, docs, filepath.Join(alias, "Documents", "projects"))
}

func TestSyncRefusesNestedFoldersThroughACaseVariantOrAlias(t *testing.T) {
	f := newFixture(t)
	ci := caseInsensitiveDir(t)
	docs := selfCopyTree(t, ci)
	real := t.TempDir()
	rdocs := selfCopyTree(t, real)
	alias := aliasDir(t, real)
	for _, pair := range [][2]string{
		{docs, filepath.Join(ci, "documents", "projects")},
		{filepath.Join(ci, "documents", "projects"), docs},
		{docs, filepath.Join(ci, "DOCUMENTS")},
		{rdocs, filepath.Join(alias, "Documents", "zz")},
		{filepath.Join(alias, "Documents"), rdocs},
	} {
		var out map[string]any
		c := f.post("/api/sync/plan", map[string]any{"left": pair[0], "right": pair[1], "mode": "mirror"}, &out)
		if c != 400 || !strings.Contains(out["error"].(string), "not inside each other") {
			t.Fatalf("sync of %s and %s: %d %v", pair[0], pair[1], c, out)
		}
	}
}

func TestIntoItselfKeepsWorkingForPlainPaths(t *testing.T) {
	d := t.TempDir()
	docs := selfCopyTree(t, d)
	if !intoItself(docs, docs) || !intoItself(docs, filepath.Join(docs, "projects")) {
		t.Fatal("same spelling not caught")
	}
	if intoItself(docs, d) || intoItself(filepath.Join(docs, "projects"), filepath.Join(docs, "zz")) {
		t.Fatal("parent or sibling taken for a descendant")
	}
	link := filepath.Join(d, "link")
	if err := os.Symlink(docs, link); err != nil {
		t.Fatal(err)
	}
	if !intoItself(docs, filepath.Join(link, "projects")) {
		t.Fatal("destination through a symlink not caught")
	}
}

func TestMoveIntoTheSameFolderThroughACaseVariantIsANoOp(t *testing.T) {
	ci := caseInsensitiveDir(t)
	f := newFixture(t)
	p := filepath.Join(ci, "Docs", "a.txt")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(p, []byte("a"), 0o644)
	var r opResp
	f.post("/api/move", transferReq{[]string{p}, filepath.Join(ci, "docs")}, &r)
	if len(r.Results) != 1 || r.Results[0].Error != "" || !exists(p) || exists(filepath.Join(ci, "Docs", "a 2.txt")) {
		ents, _ := os.ReadDir(filepath.Dir(p))
		t.Fatalf("move into its own folder: %+v, folder now %v", r, ents)
	}
	v := f.runJob(map[string]any{"kind": "move", "sources": []string{p}, "dest": filepath.Join(ci, "DOCS")})
	if v.State != jobDone || !exists(p) || exists(filepath.Join(ci, "Docs", "a 2.txt")) {
		t.Fatalf("move job into its own folder: %+v", v)
	}
}
