package fsapi

import (
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"strom/internal/finder"
	"strom/internal/platform"
)

type collectPreview struct {
	Target  string        `json:"target"`
	Items   []CollectItem `json:"items"`
	Count   int           `json:"count"`
	Skipped int           `json:"skipped"`
	Error   string        `json:"error"`
}

func (f *fixture) orgJob(path string, body map[string]any) JobView {
	f.t.Helper()
	var r jobStart
	if c := f.post(path, body, &r); c != http.StatusAccepted || r.ID == "" {
		f.t.Fatalf("%s %v: %d %+v", path, body, c, r)
	}
	v := f.waitJob(r.ID, finished)
	if v.State != jobDone {
		f.t.Fatalf("job %+v", v)
	}
	return v
}

func (f *fixture) undoTop() string {
	f.t.Helper()
	var ur struct {
		Label string `json:"label"`
		Error string `json:"error"`
	}
	if c := f.post("/api/undo", map[string]any{}, &ur); c != 200 {
		f.t.Fatalf("undo: %d %s", c, ur.Error)
	}
	return ur.Label
}

func orgNames(t *testing.T, dir string) []string {
	t.Helper()
	des, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, de := range des {
		out = append(out, de.Name())
	}
	sort.Strings(out)
	return out
}

// Collect copies into a new folder: the preview shows the numbered name a
// clash gets, the job copies, and ONE undo removes the copies and the folder.
func TestCollectCopyPreviewJobAndOneUndo(t *testing.T) {
	f := newFixture(t)
	a := f.write("Alpha/Report.txt", "a")
	b := f.write("Beta/Report.txt", "b")
	c := f.write("Beta/Notes.txt", "c")
	dest := f.mkdir("Out")
	body := map[string]any{"paths": []string{a, b, c, a}, "dest": dest, "folder": "Project Alpha", "mode": "copy", "dryRun": true}
	var pv collectPreview
	if code := f.post("/api/organize/collect", body, &pv); code != 200 {
		t.Fatalf("preview %d %s", code, pv.Error)
	}
	if pv.Count != 3 || len(pv.Items) != 3 || pv.Target != filepath.Join(dest, "Project Alpha") {
		t.Fatalf("preview %+v", pv)
	}
	if pv.Items[1].Name != "Report 2.txt" || !pv.Items[1].Renamed || pv.Items[0].Renamed {
		t.Fatalf("clash not numbered in the preview: %+v", pv.Items)
	}
	if f.exists("Out/Project Alpha") {
		t.Fatal("a preview must change nothing")
	}
	delete(body, "dryRun")
	f.orgJob("/api/organize/collect", body)
	if got := orgNames(t, filepath.Join(dest, "Project Alpha")); strings.Join(got, ",") != "Notes.txt,Report 2.txt,Report.txt" {
		t.Fatalf("collected %v", got)
	}
	if readFile(t, a) != "a" || readFile(t, b) != "b" {
		t.Fatal("originals changed")
	}
	if l := f.undoTop(); l != "Copy 3 items into “Project Alpha”" {
		t.Fatalf("undo label %q", l)
	}
	if f.exists("Out/Project Alpha") {
		t.Fatal("the folder the collect made is still there after undo")
	}
	if !f.exists("Alpha/Report.txt") || !f.exists("Beta/Notes.txt") {
		t.Fatal("undo touched the originals")
	}
	if len(undoItems(t, f)) != 0 {
		t.Fatal("more than one undo entry")
	}
}

// Moves go back on undo; an item already in the folder is skipped; a name
// taken in the folder is never replaced.
func TestCollectMoveNeverReplacesAndUndoes(t *testing.T) {
	f := newFixture(t)
	a := f.write("in/a.txt", "new a")
	b := f.write("in/sub/b.txt", "b")
	f.write("Out/a.txt", "old a") // taken: must survive
	here := f.write("Out/c.txt", "c")
	dest := filepath.Join(f.root, "Out")
	f.orgJob("/api/organize/collect", map[string]any{"paths": []string{a, b, here}, "dest": dest, "mode": "move"})
	if readFile(t, filepath.Join(dest, "a.txt")) != "old a" || readFile(t, filepath.Join(dest, "a 2.txt")) != "new a" {
		t.Fatal("an existing item was replaced")
	}
	if f.exists("in/a.txt") || f.exists("in/sub/b.txt") || !f.exists("Out/b.txt") {
		t.Fatal("not moved")
	}
	if l := f.undoTop(); !strings.HasPrefix(l, "Move 2 items") {
		t.Fatalf("label %q", l)
	}
	if readFile(t, a) != "new a" || readFile(t, b) != "b" || f.exists("Out/a 2.txt") || readFile(t, filepath.Join(dest, "a.txt")) != "old a" || !f.exists("Out/c.txt") {
		t.Fatal("undo did not put things back")
	}
}

// Links are symbolic links to the originals, removed by undo.
func TestCollectLinks(t *testing.T) {
	f := newFixture(t)
	a := f.write("docs/a.txt", "a")
	d := f.mkdir("docs/folder")
	dest := f.mkdir("Links")
	f.orgJob("/api/organize/collect", map[string]any{"paths": []string{a, d}, "dest": dest, "mode": "link"})
	for _, n := range []string{"a.txt", "folder"} {
		got, err := os.Readlink(filepath.Join(dest, n))
		if err != nil || filepath.Base(got) != n {
			t.Fatalf("link %s: %q %v", n, got, err)
		}
	}
	f.undoTop()
	if len(orgNames(t, dest)) != 0 || readFile(t, a) != "a" || !isDirPath(d) {
		t.Fatal("undo of links")
	}
}

// What can't be collected is listed with a reason and left alone.
func TestCollectSkipsWithReasons(t *testing.T) {
	f := newFixture(t)
	dir := f.mkdir("Box")
	inner := f.write("Box/inner.txt", "x")
	gone := filepath.Join(f.root, "gone.txt")
	var pv collectPreview
	f.post("/api/organize/collect", map[string]any{"paths": []string{dir, inner, gone}, "dest": dir, "mode": "copy", "dryRun": true}, &pv)
	reasons := map[string]string{}
	for _, it := range pv.Items {
		reasons[filepath.Base(it.Source)] = it.Skip
	}
	if reasons["Box"] == "" || reasons["inner.txt"] == "" || reasons["gone.txt"] == "" || pv.Count != 0 {
		t.Fatalf("reasons %v", reasons)
	}
	if code := f.post("/api/organize/collect", map[string]any{"paths": []string{gone}, "dest": dir, "mode": "copy"}, nil); code != 400 {
		t.Fatalf("nothing to collect: %d", code)
	}
	for _, bad := range []map[string]any{
		{"paths": []string{inner}, "dest": dir, "mode": "zip"},
		{"paths": []string{inner}, "dest": dir, "folder": "../x"},
		{"paths": []string{inner}, "dest": dir, "folder": ".hidden"},
		{"paths": []string{inner}, "entity": "x", "dest": dir},
		{"dest": dir},
	} {
		if code := f.post("/api/organize/collect", bad, nil); code != 400 {
			t.Errorf("%v: %d", bad, code)
		}
	}
}

// Tidy Folder by kind: the plan is shown whole and changes nothing; applying
// moves only the folder's own loose files into folders in it; one undo puts
// everything back and removes the folders it made.
func TestTidyKindPlanApplyUndo(t *testing.T) {
	f := newFixture(t)
	dir := f.mkdir("Downloads")
	for _, n := range []string{"a.jpg", "b.png", "c.pdf", "d.pdf", "e.docx", "f.zip", "odd.xyz"} {
		f.write("Downloads/"+n, n)
	}
	f.write("Downloads/.hidden", "h")
	f.write("Downloads/Images/old.jpg", "old") // an existing folder of the same name is used
	f.write("Elsewhere/x.pdf", "x")
	if err := os.Symlink(filepath.Join(f.root, "Elsewhere/x.pdf"), filepath.Join(dir, "link.pdf")); err != nil {
		t.Fatal(err)
	}
	var plan TidyPlan
	if code := f.post("/api/organize/tidy/plan", map[string]any{"path": dir, "by": "kind"}, &plan); code != 200 {
		t.Fatalf("plan %d", code)
	}
	got := map[string][]string{}
	for _, g := range plan.Groups {
		for _, it := range g.Items {
			got[g.Folder] = append(got[g.Folder], it.Name)
		}
		if g.Folder == "Images" && !g.Exists {
			t.Error("the existing Images folder is not marked as existing")
		}
	}
	if strings.Join(got["Images"], ",") != "a.jpg,b.png" || strings.Join(got["PDFs"], ",") != "c.pdf,d.pdf" || len(got["Documents"]) != 1 || len(got["Archives"]) != 1 {
		t.Fatalf("plan %v", got)
	}
	if len(plan.Stays) != 1 || plan.Stays[0].Name != "odd.xyz" || plan.Kept != 3 { // .hidden, Images, link.pdf
		t.Fatalf("stays %+v kept %d", plan.Stays, plan.Kept)
	}
	if len(orgNames(t, dir)) != 10 {
		t.Fatal("planning changed the folder")
	}
	// the user renames one folder and leaves one file out
	var moves []map[string]string
	for _, g := range plan.Groups {
		for _, it := range g.Items {
			if it.Name == "f.zip" {
				continue
			}
			folder := g.Folder
			if folder == "PDFs" {
				folder = "Papers"
			}
			moves = append(moves, map[string]string{"source": it.Path, "folder": folder})
		}
	}
	f.orgJob("/api/organize/tidy/apply", map[string]any{"path": dir, "moves": moves})
	if strings.Join(orgNames(t, filepath.Join(dir, "Papers")), ",") != "c.pdf,d.pdf" || strings.Join(orgNames(t, filepath.Join(dir, "Images")), ",") != "a.jpg,b.png,old.jpg" {
		t.Fatalf("after tidy: %v", orgNames(t, dir))
	}
	if !f.exists("Downloads/f.zip") || !f.exists("Elsewhere/x.pdf") {
		t.Fatal("tidy moved what it should not")
	}
	if l := f.undoTop(); l != "Tidy “Downloads”" {
		t.Fatalf("label %q", l)
	}
	if strings.Join(orgNames(t, dir), ",") != ".hidden,Images,a.jpg,b.png,c.pdf,d.pdf,e.docx,f.zip,link.pdf,odd.xyz" {
		t.Fatalf("after undo: %v", orgNames(t, dir))
	}
	if strings.Join(orgNames(t, filepath.Join(dir, "Images")), ",") != "old.jpg" {
		t.Fatal("undo removed the folder that was there before")
	}
}

// A folder the tidy made that holds something new stays after undo.
func TestTidyUndoKeepsFolderWithNewContent(t *testing.T) {
	f := newFixture(t)
	dir := f.mkdir("Mess")
	a := f.write("Mess/a.pdf", "a")
	f.orgJob("/api/organize/tidy/apply", map[string]any{"path": dir, "moves": []map[string]string{{"source": a, "folder": "PDFs"}}})
	f.write("Mess/PDFs/new.pdf", "n")
	f.undoTop()
	if !f.exists("Mess/a.pdf") || !f.exists("Mess/PDFs/new.pdf") {
		t.Fatal("undo must keep a folder that holds new things")
	}
}

// Tidy never reaches outside the folder.
func TestTidyApplyRefusesOutside(t *testing.T) {
	f := newFixture(t)
	dir := f.mkdir("Mess")
	out := f.write("Other/a.pdf", "a")
	deep := f.write("Mess/sub/b.pdf", "b")
	in := f.write("Mess/c.pdf", "c")
	sub := filepath.Join(dir, "sub")
	f.write("Mess/plain", "file named like a folder")
	for _, mv := range []map[string]string{
		{"source": out, "folder": "PDFs"},
		{"source": deep, "folder": "PDFs"},
		{"source": sub, "folder": "PDFs"},
		{"source": in, "folder": "../Other"},
		{"source": in, "folder": "a/b"},
		{"source": in, "folder": ".."},
		{"source": in, "folder": ""},
		{"source": in, "folder": "plain"},
	} {
		code := f.post("/api/organize/tidy/apply", map[string]any{"path": dir, "moves": []map[string]string{mv}}, nil)
		if code != 400 && code != 409 {
			t.Errorf("%v: %d", mv, code)
		}
	}
	if code := f.post("/api/organize/tidy/plan", map[string]any{"path": f.root}, nil); code != 400 {
		t.Errorf("tidying the home folder: %d", code)
	}
	if !f.exists("Other/a.pdf") || !f.exists("Mess/sub/b.pdf") || !f.exists("Mess/c.pdf") {
		t.Fatal("something moved")
	}
}

// Tidy by year groups by the date of last change.
func TestTidyByYear(t *testing.T) {
	f := newFixture(t)
	dir := f.mkdir("Old")
	p := f.write("Old/a.txt", "a")
	os.Chtimes(p, time.Date(2021, 5, 1, 12, 0, 0, 0, time.Local), time.Date(2021, 5, 1, 12, 0, 0, 0, time.Local))
	f.write("Old/b.txt", "b")
	var plan TidyPlan
	f.post("/api/organize/tidy/plan", map[string]any{"path": dir, "by": "year"}, &plan)
	if len(plan.Groups) != 2 || plan.Groups[0].Folder != "2021" {
		t.Fatalf("%+v", plan.Groups)
	}
}

// Planning never reads a cloud-only file: it is listed by name, marked.
func TestTidyPlanCloudOnlyByName(t *testing.T) {
	f := newFixture(t)
	dir := f.mkdir("iCloud")
	p := f.write("iCloud/remote.pdf", "")
	f.write("iCloud/local.pdf", "x")
	restore := platform.SetTestDataless(func(q string) bool { return q == p })
	defer restore()
	restore2 := platform.SetTestDatalessInfo(func(fi os.FileInfo) bool { return fi.Name() == "remote.pdf" })
	defer restore2()
	var plan TidyPlan
	f.post("/api/organize/tidy/plan", map[string]any{"path": dir, "by": "kind"}, &plan)
	if len(plan.Groups) != 1 || len(plan.Groups[0].Items) != 2 {
		t.Fatalf("%+v", plan)
	}
	cloud := false
	for _, it := range plan.Groups[0].Items {
		cloud = cloud || (it.Name == "remote.pdf" && it.Cloud)
	}
	if !cloud {
		t.Fatal("the cloud-only file is not marked")
	}
}

// ---------------------------------------------------------------- with Strom Mind

// Collect from an entity, Tidy by topic and the entity written as a Finder
// tag, all from what Strom Mind knows (no model).
func TestOrganizeWithMind(t *testing.T) {
	f := newMindFix(t)
	work := filepath.Join(f.root, "Documents", "Work")
	dest := filepath.Join(f.root, "Documents")

	// Collect: the entity's five files (four in Work, one in Downloads) as links
	var pv collectPreview
	if code := f.do("POST", "/api/organize/collect", map[string]any{"entity": "e:project:pych-12", "dest": dest, "folder": "PYCH-12 all", "mode": "link", "dryRun": true}, &pv); code != 200 || pv.Count != 5 {
		t.Fatalf("collect entity %d %+v", code, pv)
	}
	if code := f.do("POST", "/api/organize/collect", map[string]any{"entity": "e:project:nothing-here", "dest": dest, "dryRun": true}, nil); code != 404 {
		t.Errorf("unknown entity: %d", code)
	}

	// Tidy: the four PYCH-12 files get a folder for their project, the two
	// offers (same kind) one for their kind
	var plan TidyPlan
	if code := f.do("POST", "/api/organize/tidy/plan", map[string]any{"path": work}, &plan); code != 200 || !plan.Topics {
		t.Fatalf("plan %d %+v", code, plan)
	}
	var topic *TidyGroup
	for i, g := range plan.Groups {
		if g.Reason == "topic" {
			topic = &plan.Groups[i]
		}
	}
	if topic == nil || len(topic.Items) != 4 || !strings.EqualFold(topic.Folder, "PYCH-12") {
		t.Fatalf("topic group %+v (all %+v)", topic, plan.Groups)
	}

	// Topic as Finder tag
	requireXattrs(t, f.root)
	finder.SetTagTestMode(true)
	var tr struct {
		Tag   string `json:"tag"`
		Add   int    `json:"add"`
		Files []struct {
			Path string `json:"path"`
			Has  bool   `json:"has"`
		} `json:"files"`
	}
	kick := filepath.Join(work, "PYCH-12 Kickoff.txt")
	if err := finder.WriteTags(kick, []finder.Tag{{Name: "pych-12", Color: "red"}}); err != nil {
		t.Fatal(err)
	}
	if code := f.do("POST", "/api/organize/tag", map[string]any{"entity": "e:project:pych-12", "dryRun": true}, &tr); code != 200 || tr.Add != 4 || len(tr.Files) != 5 {
		t.Fatalf("tag preview %d %+v", code, tr)
	}
	tag := tr.Tag
	if mustTags(t, filepath.Join(work, "PYCH-12 Budget.txt")) != nil && len(mustTags(t, filepath.Join(work, "PYCH-12 Budget.txt"))) != 0 {
		t.Fatal("a preview wrote tags")
	}
	if code := f.do("POST", "/api/organize/tag", map[string]any{"entity": "e:project:pych-12"}, &tr); code != 200 || tr.Add != 4 {
		t.Fatalf("tag %d %+v", code, tr)
	}
	if got := mustTags(t, filepath.Join(work, "PYCH-12 Budget.txt")); len(got) != 1 || got[0].Name != tag {
		t.Fatalf("tags %v", got)
	}
	if got := mustTags(t, kick); len(got) != 1 || got[0].Color != "red" {
		t.Fatalf("an existing tag was changed: %v", got)
	}
	var ur struct{ Label string }
	if code := f.do("POST", "/api/undo", map[string]any{}, &ur); code != 200 || !strings.Contains(ur.Label, "4 items") {
		t.Fatalf("undo %d %q", code, ur.Label)
	}
	if got := mustTags(t, filepath.Join(work, "PYCH-12 Budget.txt")); len(got) != 0 {
		t.Fatalf("undo left %v", got)
	}
	if got := mustTags(t, kick); len(got) != 1 {
		t.Fatalf("undo removed the tag that was there before: %v", got)
	}
}

// Agents can't reach the organize routes.
func TestOrganizeClosedToAgents(t *testing.T) {
	f := newMindFix(t)
	for _, p := range []string{"/api/organize/collect", "/api/organize/tidy/plan", "/api/organize/tidy/apply", "/api/organize/tag"} {
		if code := f.mcp("POST", p, map[string]any{}, nil); code != 403 {
			t.Errorf("%s: %d", p, code)
		}
	}
}

func (f *fixture) exists(rel string) bool {
	_, err := os.Lstat(filepath.Join(f.root, rel))
	return err == nil
}
