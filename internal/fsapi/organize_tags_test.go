package fsapi

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"strom/internal/ai"
	"strom/internal/finder"
	"strom/internal/mind"
	"strom/internal/platform"
)

// withTopics makes Strom Mind's topics for the test: name → files (by base
// name) and whether it is an entity.
func withTopics(t *testing.T, topics map[string][]string, entities ...string) {
	t.Helper()
	ent := map[string]bool{}
	for _, e := range entities {
		ent[e] = true
	}
	tidyTopicsTest = func(paths []string) map[string][]mind.TopicRef {
		out := map[string][]mind.TopicRef{}
		for _, p := range paths {
			for name, files := range topics {
				for _, f := range files {
					if filepath.Base(p) == f {
						kind := mind.KindCluster
						if ent[name] {
							kind = mind.KindEntity
						}
						out[p] = append(out[p], mind.TopicRef{ID: "t:" + strings.ToLower(name), Name: name, Kind: kind, Weight: 1})
					}
				}
			}
		}
		return out
	}
	t.Cleanup(func() { tidyTopicsTest = nil })
}

func (f *fixture) tagPlan(dir, by, mode string) TidyPlan {
	f.t.Helper()
	var plan TidyPlan
	if code := f.post("/api/organize/tidy/plan", map[string]any{"path": dir, "by": by, "mode": mode}, &plan); code != 200 || plan.Tagging == nil {
		f.t.Fatalf("plan %d %+v", code, plan)
	}
	return plan
}

func planTag(tp *TidyTagPlan, name string) *TidyTag {
	for i := range tp.Tags {
		if tp.Tags[i].Name == name {
			return &tp.Tags[i]
		}
	}
	return nil
}

func planFile(tp *TidyTagPlan, name string) *TidyTagFile {
	for i := range tp.Files {
		if tp.Files[i].Name == name {
			return &tp.Files[i]
		}
	}
	return nil
}

func setYear(t *testing.T, p string, year int) {
	t.Helper()
	tm := time.Date(year, 6, 1, 12, 0, 0, 0, time.Local)
	if err := os.Chtimes(p, tm, tm); err != nil {
		t.Fatal(err)
	}
}

// Tags from kinds and years: a kind or a year needs two files, nothing
// moves, the folder plan is empty, and planning changes nothing.
func TestTidyTagPlanKindsAndYears(t *testing.T) {
	f := newFixture(t)
	withTopics(t, nil)
	dir := f.mkdir("Inbox")
	for name, year := range map[string]int{"a.pdf": 2021, "b.pdf": 2026, "c.jpg": 2021, "d.png": 2026, "e.docx": 2026, "odd.xyz": 2021} {
		setYear(t, f.write("Inbox/"+name, name), year)
	}
	f.mkdir("Inbox/Old")
	plan := f.tagPlan(dir, "auto", "tags")
	tp := plan.Tagging
	if plan.Mode != "tags" || len(plan.Groups) != 0 || len(plan.Stays) != 0 || plan.Kept != 1 {
		t.Fatalf("a tags plan proposes no folders: %+v", plan)
	}
	var names []string
	for _, tg := range tp.Tags {
		names = append(names, tg.Name)
	}
	if strings.Join(names, ",") != "2021,2026,Images,PDFs" {
		t.Fatalf("tags %v", names)
	}
	if planTag(tp, "PDFs").Count != 2 || planTag(tp, "2021").Count != 3 || planTag(tp, "Documents") != nil {
		t.Fatalf("counts %+v", tp.Tags)
	}
	if got := planFile(tp, "a.pdf").Tags; strings.Join(got, ",") != "PDFs,2021" {
		t.Fatalf("a.pdf %v", got)
	}
	if got := planFile(tp, "e.docx").Tags; strings.Join(got, ",") != "2026" {
		t.Fatalf("e.docx %v", got)
	}
	if len(orgNames(t, dir)) != 7 {
		t.Fatal("planning changed the folder")
	}
	// one year for every file says nothing
	same := f.mkdir("Same")
	for _, n := range []string{"a.pdf", "b.pdf", "c.txt"} {
		setYear(t, f.write("Same/"+n, n), 2024)
	}
	if tp := f.tagPlan(same, "auto", "tags").Tagging; planTag(tp, "2024") != nil || planTag(tp, "PDFs") == nil {
		t.Fatalf("same year %+v", tp.Tags)
	}
	if tp := f.tagPlan(same, "year", "tags").Tagging; planTag(tp, "2024") == nil || planTag(tp, "PDFs") != nil {
		t.Fatalf("by year %+v", tp.Tags)
	}
}

// The caps: at most orgTagsPerFile tags per file (the strongest topic, the
// kind, the year first), at most orgMaxNewTags new tags overall; word forms
// of one name, and tags on exactly the same files, merged into one tag.
func TestTidyTagPlanCapsAndMergedForms(t *testing.T) {
	f := newFixture(t)
	dir := f.mkdir("Mess")
	var all []string
	for i := 0; i < 40; i++ {
		ext := ".pdf"
		if i%2 == 1 {
			ext = ".txt"
		}
		name := "n" + string(rune('A'+i/26)) + string(rune('a'+i%26)) + ext
		p := f.write("Mess/"+name, name)
		year := 2026
		if i%3 == 0 {
			year = 2021 // not the same files as a kind
		}
		setYear(t, p, year)
		all = append(all, name)
	}
	topics := map[string][]string{
		"Invoice":   all[0:4],
		"invoices":  all[2:6], // another form of the same word: one tag
		"Extra One": all[0:2],
		"Extra Two": all[0:2],
	}
	for k := 0; k < 15; k++ {
		topics["Topic "+string(rune('A'+k))] = all[6+2*k : 8+2*k]
	}
	withTopics(t, topics, "Invoice")
	tp := f.tagPlan(dir, "auto", "tags").Tagging
	if len(tp.Tags) > orgMaxNewTags || tp.Dropped == 0 {
		t.Fatalf("%d tags, %d dropped: %+v", len(tp.Tags), tp.Dropped, tp.Tags)
	}
	inv := planTag(tp, "Invoice")
	if inv == nil || inv.Count != 6 || inv.Reason != "topic" || planTag(tp, "invoices") != nil {
		t.Fatalf("word forms not merged: %+v", tp.Tags)
	}
	for _, fl := range tp.Files {
		if len(fl.Tags)+len(fl.Has) > orgTagsPerFile {
			t.Errorf("%s gets %v", fl.Name, fl.Tags)
		}
	}
	if planTag(tp, "Extra One") != nil && planTag(tp, "Extra Two") != nil {
		t.Fatal("two tags on exactly the same files were both proposed")
	}
	if got := tp.Files[0].Tags; strings.Join(got, ",") != "Invoice,PDFs,2021" {
		t.Fatalf("first file %v", got)
	}
	for _, n := range []string{"PDFs", "Documents", "2021", "2026"} {
		if planTag(tp, n) == nil {
			t.Errorf("the broad tag %s was cut for small topics: %+v", n, tp.Tags)
		}
	}
}

// A tag the user has already is reused under its own name and colour: the
// same name in any case, or another form of it; a file that has it keeps it.
func TestTidyTagPlanReusesExistingTags(t *testing.T) {
	f := newFixture(t)
	requireXattrs(t, f.root)
	finder.SetTagTestMode(true)
	withTopics(t, nil)
	dir := f.mkdir("Pics")
	x := f.write("Pics/x.jpg", "x")
	f.write("Pics/y.png", "y")
	f.write("Pics/z.jpg", "z")
	f.write("Pics/s1.xlsx", "s")
	f.write("Pics/s2.csv", "s")
	f.write("Pics/notes.txt", "n")
	if err := finder.WriteTags(x, []finder.Tag{{Name: "Image", Color: "red"}, {Name: "Keep", Color: "blue"}}); err != nil {
		t.Fatal(err)
	}
	if err := f.api.writeStromTags([]stromTagEntry{{Name: "spreadsheets", Color: "green"}}); err != nil {
		t.Fatal(err)
	}
	tp := f.tagPlan(dir, "kind", "tags").Tagging
	img := planTag(tp, "Image")
	if img == nil || !img.Exists || img.Color != "red" || img.Count != 3 || img.Add != 2 || planTag(tp, "Images") != nil {
		t.Fatalf("Image %+v (all %+v)", img, tp.Tags)
	}
	if sp := planTag(tp, "spreadsheets"); sp == nil || !sp.Exists || sp.Color != "green" {
		t.Fatalf("spreadsheets %+v", tp.Tags)
	}
	xf := planFile(tp, "x.jpg")
	if len(xf.Tags) != 0 || strings.Join(xf.Has, ",") != "Image" || strings.Join(xf.Own, ",") != "Image,Keep" {
		t.Fatalf("x.jpg %+v", xf)
	}
}

// A folder set to Off is never grouped by topic, even when topics are known.
func TestTidyTagPlanOffFolderNoTopics(t *testing.T) {
	f := newFixture(t)
	dir := f.mkdir("Private")
	for _, n := range []string{"a.txt", "b.txt", "c.pdf"} {
		f.write("Private/"+n, n)
	}
	withTopics(t, map[string][]string{"Project Alpha": {"a.txt", "b.txt"}}, "Project Alpha")
	if tp := f.tagPlan(dir, "topic", "tags").Tagging; planTag(tp, "Project Alpha") == nil {
		t.Fatalf("the topic is not proposed: %+v", tp.Tags)
	}
	f.api.aiService().Privacy.Set(dir, ai.LevelOff)
	plan := f.tagPlan(dir, "auto", "tags")
	if plan.Topics || planTag(plan.Tagging, "Project Alpha") != nil {
		t.Fatalf("an Off folder was grouped by topic: %+v", plan.Tagging.Tags)
	}
	plan = f.tagPlan(dir, "auto", "both")
	for _, g := range plan.Groups {
		if g.Reason == "topic" {
			t.Fatalf("an Off folder got a topic folder: %+v", plan.Groups)
		}
	}
}

// A cloud-only file is planned from its name and date alone, marked.
func TestTidyTagPlanCloudOnlyByName(t *testing.T) {
	f := newFixture(t)
	withTopics(t, nil)
	dir := f.mkdir("iCloud")
	p := f.write("iCloud/remote.pdf", "")
	f.write("iCloud/local.pdf", "x")
	f.write("iCloud/other.txt", "x")
	restore := platform.SetTestDataless(func(q string) bool { return q == p })
	defer restore()
	restore2 := platform.SetTestDatalessInfo(func(fi os.FileInfo) bool { return fi.Name() == "remote.pdf" })
	defer restore2()
	tp := f.tagPlan(dir, "auto", "tags").Tagging
	rf := planFile(tp, "remote.pdf")
	if rf == nil || !rf.Cloud || strings.Join(rf.Tags, ",") != "PDFs" {
		t.Fatalf("remote %+v", rf)
	}
}

// Applying tags is one job with one undo entry; a file keeps the tags it
// had (their colours too), and undo removes exactly the tags the job added:
// a tag set since stays. Tags Finder does not list show in the sidebar's
// list until undo.
func TestTidyTagApplyAndUndoKeepsOtherTags(t *testing.T) {
	f := newFixture(t)
	requireXattrs(t, f.root)
	finder.SetTagTestMode(true)
	dir := f.mkdir("Inbox")
	a := f.write("Inbox/a.pdf", "a")
	b := f.write("Inbox/b.pdf", "b")
	if err := finder.WriteTags(a, []finder.Tag{{Name: "Keep", Color: "red"}, {Name: "PDFs", Color: "blue"}}); err != nil {
		t.Fatal(err)
	}
	body := map[string]any{"path": dir, "tags": []map[string]any{
		{"source": a, "tags": []finder.Tag{{Name: "pdfs", Color: "none"}, {Name: "Project Alpha", Color: "green"}}},
		{"source": b, "tags": []finder.Tag{{Name: "PDFs"}, {Name: "Project Alpha", Color: "green"}}},
	}}
	v := f.orgJob("/api/organize/tidy/apply", body)
	if len(v.Results) != 2 || strings.Join(v.Results[0].Tags, ",") != "Project Alpha" {
		t.Fatalf("results %+v", v.Results)
	}
	if got := mustTags(t, a); len(got) != 3 || got[0] != (finder.Tag{Name: "Keep", Color: "red"}) || got[1] != (finder.Tag{Name: "PDFs", Color: "blue"}) || got[2].Name != "Project Alpha" {
		t.Fatalf("a.pdf %v", got)
	}
	if got := mustTags(t, b); len(got) != 2 || got[0].Name != "PDFs" || got[1].Color != "green" {
		t.Fatalf("b.pdf %v", got)
	}
	var snap struct {
		Tags []finder.Tag `json:"tags"`
	}
	f.get("/api/finder", nil, &snap)
	listed := map[string]bool{}
	for _, tg := range snap.Tags {
		listed[tg.Name] = true
	}
	if !listed["Project Alpha"] || !listed["PDFs"] {
		t.Fatalf("the new tags are not in the sidebar's list: %v", snap.Tags)
	}
	// a tag set in Finder after the job stays through undo
	if _, err := finder.ChangeTags(b, []finder.Tag{{Name: "Later", Color: "none"}}, nil); err != nil {
		t.Fatal(err)
	}
	if len(undoItems(t, f)) != 1 {
		t.Fatal("not one undo entry")
	}
	if l := f.undoTop(); l != "Tag the files in “Inbox”" {
		t.Fatalf("label %q", l)
	}
	if got := mustTags(t, a); len(got) != 2 || got[0].Name != "Keep" || got[1] != (finder.Tag{Name: "PDFs", Color: "blue"}) {
		t.Fatalf("a.pdf after undo %v", got)
	}
	if got := mustTags(t, b); len(got) != 1 || got[0].Name != "Later" {
		t.Fatalf("b.pdf after undo %v", got)
	}
	snap.Tags = nil
	f.get("/api/finder", nil, &snap)
	for _, tg := range snap.Tags {
		if tg.Name == "Project Alpha" || tg.Name == "PDFs" {
			t.Fatalf("undo left %s in the sidebar's list", tg.Name)
		}
	}
	if len(undoItems(t, f)) != 0 {
		t.Fatal("undo left an entry")
	}
}

// Folders and tags: the plan holds both halves, the job tags and moves,
// and one undo moves back, removes the tags and the folders it made.
func TestTidyFoldersAndTagsWithMind(t *testing.T) {
	f := newMindFix(t)
	requireXattrs(t, f.root)
	finder.SetTagTestMode(true)
	work := filepath.Join(f.root, "Documents", "Work")
	var plan TidyPlan
	if code := f.do("POST", "/api/organize/tidy/plan", map[string]any{"path": work, "mode": "both"}, &plan); code != 200 || plan.Tagging == nil || len(plan.Groups) == 0 {
		t.Fatalf("plan %d %+v", code, plan)
	}
	tg := planTag(plan.Tagging, "PYCH-12")
	if tg == nil || tg.Count != 4 || tg.Reason != "topic" {
		t.Fatalf("topic tag %+v", plan.Tagging.Tags)
	}
	if planTag(plan.Tagging, "Documents") != nil {
		t.Fatal("a kind every file shares (and the folder's own name) became a tag")
	}
	var moves []map[string]string
	for _, g := range plan.Groups {
		for _, it := range g.Items {
			moves = append(moves, map[string]string{"source": it.Path, "folder": g.Folder})
		}
	}
	var tags []map[string]any
	for _, fl := range plan.Tagging.Files {
		if fl.Folder == "" && len(fl.Tags) > 0 {
			t.Errorf("%s has no folder in mode both", fl.Name)
		}
		if len(fl.Tags) > 0 {
			var ts []finder.Tag
			for _, n := range fl.Tags {
				ts = append(ts, finder.Tag{Name: n, Color: "orange"})
			}
			tags = append(tags, map[string]any{"source": fl.Path, "tags": ts})
		}
	}
	var r jobStart
	if c := f.do("POST", "/api/organize/tidy/apply", map[string]any{"path": work, "moves": moves, "tags": tags}, &r); c != http.StatusAccepted {
		t.Fatalf("apply %d", c)
	}
	deadline := time.Now().Add(10 * time.Second)
	var v JobView
	for time.Now().Before(deadline) {
		f.do("GET", "/api/jobs/"+r.ID, nil, &v)
		if v.State == jobDone || v.State == jobFailed || v.State == jobCancelled {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if v.State != jobDone {
		t.Fatalf("job %+v", v)
	}
	moved := filepath.Join(work, tg.Name, "PYCH-12 Budget.txt")
	if got := mustTags(t, moved); len(got) != 1 || got[0] != (finder.Tag{Name: "PYCH-12", Color: "orange"}) {
		t.Fatalf("moved file tags %v", got)
	}
	var ur struct{ Label string }
	if code := f.do("POST", "/api/undo", map[string]any{}, &ur); code != 200 || ur.Label != "Tidy and tag “Work”" {
		t.Fatalf("undo %d %q", code, ur.Label)
	}
	back := filepath.Join(work, "PYCH-12 Budget.txt")
	if got := mustTags(t, back); len(got) != 0 {
		t.Fatalf("undo left tags %v", got)
	}
	if _, err := os.Lstat(filepath.Join(work, tg.Name)); err == nil {
		t.Fatal("undo left the folder it made")
	}
	var list struct {
		Items []UndoEntry `json:"items"`
	}
	f.do("GET", "/api/undo", nil, &list)
	if len(list.Items) != 0 {
		t.Fatalf("undo entries left %+v", list.Items)
	}
}

// Apply checks every tag: only files directly in the folder, valid names
// and colours, a few per file.
func TestTidyTagApplyRefuses(t *testing.T) {
	f := newFixture(t)
	dir := f.mkdir("Mess")
	in := f.write("Mess/a.pdf", "a")
	out := f.write("Other/b.pdf", "b")
	sub := f.mkdir("Mess/sub")
	many := make([]finder.Tag, orgMaxApplyTags+1)
	for i := range many {
		many[i] = finder.Tag{Name: "T" + string(rune('a'+i))}
	}
	for _, tr := range []map[string]any{
		{"source": out, "tags": []finder.Tag{{Name: "X"}}},
		{"source": sub, "tags": []finder.Tag{{Name: "X"}}},
		{"source": in, "tags": []finder.Tag{{Name: " "}}},
		{"source": in, "tags": []finder.Tag{{Name: "a\nb"}}},
		{"source": in, "tags": []finder.Tag{{Name: "X", Color: "pink"}}},
		{"source": in, "tags": many},
	} {
		if code := f.post("/api/organize/tidy/apply", map[string]any{"path": dir, "tags": []map[string]any{tr}}, nil); code != 400 && code != 409 {
			t.Errorf("%v: %d", tr, code)
		}
	}
	if code := f.post("/api/organize/tidy/plan", map[string]any{"path": dir, "mode": "labels"}, nil); code != 400 {
		t.Errorf("invalid mode: %d", code)
	}
	if code := f.post("/api/organize/tidy/apply", map[string]any{"path": dir}, nil); code != 400 {
		t.Errorf("nothing to do: %d", code)
	}
}

func listedTags(f *fixture) map[string]bool {
	out := map[string]bool{}
	for _, t := range f.api.stromTags() {
		out[t.Name] = true
	}
	return out
}

func addedEdit(p, name string) []tagEdit {
	return []tagEdit{{path: p, after: []finder.Tag{{Name: name, Color: "none"}}}}
}

// Strom's tag list counts which jobs listed a tag: undoing one job keeps a
// tag another job's files still carry.
func TestStromTagListPerJob(t *testing.T) {
	f := newFixture(t)
	a, b := f.mkdir("A"), f.mkdir("B")
	want := []finder.Tag{{Name: "Project Alpha", Color: "none"}}
	j1 := f.api.addStromTags(want, addedEdit(filepath.Join(a, "x.txt"), "Project Alpha"), a)
	j2 := f.api.addStromTags(want, addedEdit(filepath.Join(b, "y.txt"), "Project Alpha"), b)
	if j1 == "" || j2 == "" || j1 == j2 || !listedTags(f)["Project Alpha"] {
		t.Fatalf("jobs %q %q, list %v", j1, j2, listedTags(f))
	}
	f.api.removeStromTagRefs(j1)
	if !listedTags(f)["Project Alpha"] {
		t.Fatal("undoing one job dropped a tag another job's files still carry")
	}
	f.api.removeStromTagRefs(j2)
	if listedTags(f)["Project Alpha"] {
		t.Fatal("the tag stays listed after both jobs were undone")
	}
}

// Names in Strom's tag list go when the only folders they were written in
// are set to Off or forgotten ("Off folders forget names too").
func TestStromTagListForgetsOffAndForgottenFolders(t *testing.T) {
	f := newFixture(t)
	a, b, c := f.mkdir("Docs/A"), f.mkdir("Docs/B"), f.mkdir("Docs/C")
	f.api.addStromTags([]finder.Tag{{Name: "Alpha"}}, addedEdit(filepath.Join(a, "x"), "Alpha"), a)
	f.api.addStromTags([]finder.Tag{{Name: "Shared"}}, addedEdit(filepath.Join(a, "x"), "Shared"), a)
	f.api.addStromTags([]finder.Tag{{Name: "Shared"}}, addedEdit(filepath.Join(b, "y"), "Shared"), b)
	f.api.addStromTags([]finder.Tag{{Name: "Gamma"}}, addedEdit(filepath.Join(c, "z"), "Gamma"), c)
	if code := f.post("/api/mind/privacy", map[string]string{"path": a, "level": "off"}, nil); code != 200 {
		t.Fatalf("privacy %d", code)
	}
	got := listedTags(f)
	if got["Alpha"] || !got["Shared"] || !got["Gamma"] {
		t.Fatalf("after Off: %v", got)
	}
	f.api.forgetStromTags(c) // what "Forget this folder" calls
	if got := listedTags(f); got["Gamma"] || !got["Shared"] {
		t.Fatalf("after forget: %v", got)
	}
}
