package fsapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"strom/internal/platform"
)

func TestTreeDataAndLearned(t *testing.T) {
	f := bxNew(t)
	f.write("Documents/Payroll/Wage types.xlsx", "a")
	f.write("Documents/Payroll/Plan.docx", "b")
	f.write("Documents/Legal/Rules.pdf", "c")
	f.write("Documents/note.txt", "d")
	f.write("Documents/.hidden/secret.txt", "e")
	f.write("Documents/App.app/Contents/Info.plist", "f")
	f.write("Documents/Payroll/.DS_Store", "g")
	f.write("Downloads/setup.zip", "h")
	var d struct {
		Places []treePlace
		Topics []struct {
			ID   int
			Name string
		}
		Files   []treeFile
		Total   int
		Learned map[string]map[string]any
	}
	if code := f.do("GET", "/api/tree/data", nil, &d); code != 200 {
		t.Fatal(code)
	}
	if len(d.Places) != 2 || d.Places[0].Name != "Documents" || d.Places[0].Root != "~/Documents" {
		t.Fatalf("places: %+v", d.Places)
	}
	if len(d.Files) != 5 || d.Total != 5 {
		names := []string{}
		for _, x := range d.Files {
			names = append(names, x.Full)
		}
		t.Fatalf("hidden files, packages or .DS_Store got in, or a file is missing: %v", names)
	}
	topic := map[int]string{}
	for _, tp := range d.Topics {
		topic[tp.ID] = tp.Name
	}
	for i, x := range d.Files {
		if x.ID != i || x.Rel <= 0 || x.Rel > 1 || x.Labels == nil || x.Uses == nil || x.People == nil {
			t.Fatalf("file %d: %+v", i, x)
		}
		want := map[string][2]string{"Wage types": {"Payroll", "sheet"}, "Plan": {"Payroll", "doc"}, "Rules": {"Legal", "pdf"}, "note": {"Loose files", "doc"}, "setup": {"Loose files", "other"}}[x.Name]
		if topic[x.Topic] != want[0] || x.Kind != want[1] {
			t.Fatalf("%s: topic %q kind %q", x.Name, topic[x.Topic], x.Kind)
		}
		if x.Name == "Rules" && (x.Path != "~/Documents/Legal" || x.Full != filepath.Join(f.root, "Documents/Legal/Rules.pdf") || x.Ext != "pdf") {
			t.Fatalf("%+v", x)
		}
	}
	if d.Learned != nil {
		t.Fatalf("nothing was learned yet: %v", d.Learned)
	}

	p := filepath.Join(f.root, "Documents/Legal/Rules.pdf")
	body := map[string]any{"uses": map[string]int{p: 2}, "fav": map[string]bool{p: true}, "links": map[string]int{}}
	if code := f.do("POST", "/api/tree/learned", body, nil); code != 200 {
		t.Fatal(code)
	}
	kept := f.api.treeLearnedPath()
	if fi, err := os.Stat(kept); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", fi, err)
	}
	if code := f.do("GET", "/api/tree/data", nil, &d); code != 200 || d.Learned["uses"][p] != float64(2) || d.Learned["fav"][p] != true {
		t.Fatalf("%d %v", code, d.Learned)
	}
	// forgetting removes the file
	if code := f.do("POST", "/api/tree/learned", map[string]any{"uses": map[string]int{}}, nil); code != 200 {
		t.Fatal(code)
	}
	if _, err := os.Stat(kept); !os.IsNotExist(err) {
		t.Fatalf("still there: %v", err)
	}
}

func TestTreeNeverReadsOffFolders(t *testing.T) {
	f := bxNew(t)
	f.write("Documents/Payroll/Plan.docx", "b")
	f.write("Documents/Payroll/Wage types.xlsx", "b")
	f.write("Documents/Private/Diary.txt", "c")
	f.write("Documents/Private/Deep/Letter.txt", "c")
	if code := f.do("POST", "/api/mind/privacy", map[string]any{"path": filepath.Join(f.root, "Documents/Private"), "level": "off"}, nil); code != 200 {
		t.Fatal(code)
	}
	var d struct{ Files []treeFile }
	if code := f.do("GET", "/api/tree/data", nil, &d); code != 200 {
		t.Fatal(code)
	}
	if len(d.Files) != 2 {
		t.Fatalf("%+v", d.Files)
	}
	for _, x := range d.Files {
		if x.Name == "Diary" || x.Name == "Letter" {
			t.Fatalf("a file of an Off folder is in the tree: %s", x.Full)
		}
	}
}

// A place that is set to Off, or lies inside an Off folder, gives the tree
// nothing, not even the files directly in it; a file set to Off by itself is
// left out too.
func TestTreeNeverReadsOffPlacesOrFiles(t *testing.T) {
	f := bxNew(t)
	f.write("Documents/Salary 2026.txt", "a")
	f.write("Documents/Sub/inner.txt", "b")
	f.write("Downloads/setup.zip", "c")
	f.write("Downloads/Project Alpha/secret.txt", "d")
	f.write("Desktop/Notes/todo.txt", "e")
	off := func(rel string) {
		t.Helper()
		if code := f.do("POST", "/api/mind/privacy", map[string]any{"path": filepath.Join(f.root, rel), "level": "off"}, nil); code != 200 {
			t.Fatal(code)
		}
	}
	names := func() map[string]bool {
		t.Helper()
		var d struct{ Files []treeFile }
		if code := f.do("GET", "/api/tree/data", nil, &d); code != 200 {
			t.Fatal(code)
		}
		out := map[string]bool{}
		for _, x := range d.Files {
			out[x.Name] = true
		}
		return out
	}
	off("Documents")
	off("Downloads/Project Alpha/secret.txt")
	got := names()
	for _, n := range []string{"Salary 2026", "inner", "secret"} {
		if got[n] {
			t.Fatalf("a file set to Off, or of an Off folder, is in the tree: %s (%v)", n, got)
		}
	}
	if !got["setup"] || !got["todo"] {
		t.Fatalf("files of folders that are not Off are missing: %v", got)
	}
	// the home folder Off: every place lies inside it
	off(".")
	if got := names(); len(got) != 0 {
		t.Fatalf("places inside an Off folder were read: %v", got)
	}
}

// What the tree learned about the files of a folder goes when the folder is
// set to Off, and is never sent back while it is Off.
func TestTreeLearnedForgetsOffFolders(t *testing.T) {
	f := bxNew(t)
	f.write("Documents/Sub/inner.txt", "b")
	f.write("Documents/Sub/other.txt", "b")
	f.write("Documents/Shared/plan.txt", "c")
	in := filepath.Join(f.root, "Documents/Sub/inner.txt")
	in2 := filepath.Join(f.root, "Documents/Sub/other.txt")
	out := filepath.Join(f.root, "Documents/Shared/plan.txt")
	now := time.Now().UnixMilli()
	body := map[string]any{
		"uses": map[string]int{in: 2, out: 1}, "fav": map[string]bool{in: true}, "links": map[string]int{in + "\n" + out: 2},
		"unlink": map[string]bool{in2 + "\n" + out: true}, "wiped": map[string]bool{in2: true},
		"times": map[string][]int64{in: {now}, out: {now}},
		"slots": map[string]any{"folder": map[string]any{"Shared": map[string]any{"i": 0, "tb": 0.4, "main": 0}}},
	}
	if code := f.do("POST", "/api/tree/learned", body, nil); code != 200 {
		t.Fatal(code)
	}
	if code := f.do("POST", "/api/mind/privacy", map[string]any{"path": filepath.Join(f.root, "Documents/Sub"), "level": "off"}, nil); code != 200 {
		t.Fatal(code)
	}
	b, err := os.ReadFile(f.api.treeLearnedPath())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "Documents/Sub") {
		t.Fatalf("tree-learned.json keeps paths of an Off folder: %s", b)
	}
	var kept treeLearned
	if err := json.Unmarshal(b, &kept); err != nil || kept.Uses[out] != 1 || len(kept.Times[out]) != 1 || len(kept.Slots["folder"]) != 1 {
		t.Fatalf("what was learned about other files was lost: %s (%v)", b, err)
	}

	// learned while the folder was allowed, written back by an older Strom:
	// still never sent while the folder is Off
	if err := os.WriteFile(f.api.treeLearnedPath(), mustJSONBytes(t, body), 0o600); err != nil {
		t.Fatal(err)
	}
	var d struct{ Learned json.RawMessage }
	if code := f.do("GET", "/api/tree/data", nil, &d); code != 200 {
		t.Fatal(code)
	}
	if strings.Contains(string(d.Learned), "Documents/Sub") {
		t.Fatalf("the tree got paths of an Off folder: %s", d.Learned)
	}
	var l treeLearned
	if err := json.Unmarshal(d.Learned, &l); err != nil || l.Uses[out] != 1 || len(l.Slots["folder"]) != 1 {
		t.Fatalf("what was learned about other files is missing: %s (%v)", d.Learned, err)
	}

	// a tree window opened before the folder was set to Off sends back
	// everything it holds: what concerns the Off folder is not kept
	if code := f.do("POST", "/api/tree/learned", body, nil); code != 200 {
		t.Fatal(code)
	}
	b, _ = os.ReadFile(f.api.treeLearnedPath())
	if strings.Contains(string(b), "Documents/Sub") || !strings.Contains(string(b), "Documents/Shared") {
		t.Fatalf("a save kept paths of an Off folder, or lost the others: %s", b)
	}
}

// While the privacy settings can't be read every path counts as Off: the tree
// gets nothing, and a save neither shows nor deletes what was learned.
func TestTreeWhilePrivacyFailsClosed(t *testing.T) {
	root, cfg := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(cfg, "mind"), 0o700)
	os.WriteFile(filepath.Join(cfg, "mind", "privacy.json"), []byte(`{"folders":`), 0o600)
	p := platform.NewTest(nil)
	p.Dir = t.TempDir()
	f := &bxFix{t: t, root: root, cfg: cfg, api: New(Options{Platform: p, Home: root, ConfigDir: cfg})}
	f.write("Documents/Payroll/Plan.docx", "a")
	plan := filepath.Join(root, "Documents/Payroll/Plan.docx")
	kept := mustJSONBytes(t, map[string]any{"uses": map[string]int{plan: 4}, "fav": map[string]bool{}, "links": map[string]int{}})
	os.MkdirAll(filepath.Dir(f.api.treeLearnedPath()), 0o700)
	if err := os.WriteFile(f.api.treeLearnedPath(), kept, 0o600); err != nil {
		t.Fatal(err)
	}
	var d struct {
		Files   []treeFile
		Learned json.RawMessage
	}
	if code := f.do("GET", "/api/tree/data", nil, &d); code != 200 {
		t.Fatal(code)
	}
	if len(d.Files) != 0 || strings.Contains(string(d.Learned), "Plan.docx") {
		t.Fatalf("the tree read or sent paths while every path is Off: %+v %s", d.Files, d.Learned)
	}
	if code := f.do("POST", "/api/tree/learned", map[string]any{"slots": map[string]any{"folder": map[string]any{"X": map[string]any{"i": 0, "tb": 0.1, "main": 0}}}}, nil); code != 503 {
		t.Fatalf("a save while the privacy settings can't be read: %d", code)
	}
	if b, _ := os.ReadFile(f.api.treeLearnedPath()); string(b) != string(kept) {
		t.Fatalf("what the tree learned changed: %s", b)
	}
	// forgetting everything always works
	if code := f.do("POST", "/api/tree/learned", map[string]any{}, nil); code != 200 {
		t.Fatal(code)
	}
	if _, err := os.Stat(f.api.treeLearnedPath()); !os.IsNotExist(err) {
		t.Fatalf("still there: %v", err)
	}
}

func mustJSONBytes(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The map (where a branch stays), the corrections and the times of opens are
// kept too, cleaned of what cannot be meant, and forgotten with the rest.
func TestTreeLearnedMapCorrectionsAndTimes(t *testing.T) {
	f := bxNew(t)
	f.write("Documents/Payroll/Plan.docx", "b")
	f.write("Documents/Payroll/Wage types.xlsx", "b")
	f.write("Documents/Legal/Rules.pdf", "c")
	a, b := filepath.Join(f.root, "Documents/Payroll/Plan.docx"), filepath.Join(f.root, "Documents/Legal/Rules.pdf")
	now := time.Now().UnixMilli()
	many := make([]int64, 100)
	for i := range many {
		many[i] = now - int64(i)*1000
	}
	body := map[string]any{
		"uses": map[string]int{a: 3}, "fav": map[string]bool{}, "links": map[string]int{a + "\n" + b: 2},
		"unlink": map[string]bool{a + "\n" + b: true}, "wiped": map[string]bool{b: true},
		"times": map[string][]int64{a: many, b: {now + 9*24*3600*1000, -5}},
		"slots": map[string]any{
			"folder": map[string]any{"Payroll": map[string]any{"i": 0, "tb": 0.4, "main": 0}, "Legal": map[string]any{"i": 1, "tb": 0.7, "main": 0}, "Bad": map[string]any{"i": -3, "tb": 7, "main": 0}},
			"topic":  map[string]any{"X": map[string]any{"i": 0, "tb": 0.1, "main": 0}},
		},
	}
	if code := f.do("POST", "/api/tree/learned", body, nil); code != 200 {
		t.Fatal(code)
	}
	var d struct{ Learned treeLearned }
	if code := f.do("GET", "/api/tree/data", nil, &d); code != 200 {
		t.Fatal(code)
	}
	l := d.Learned
	if l.Uses[a] != 3 || !l.Unlink[a+"\n"+b] || !l.Wiped[b] {
		t.Fatalf("uses, unlink or wiped lost: %+v", l)
	}
	if len(l.Times[a]) != treeMaxTimes || l.Times[a][0] != now {
		t.Fatalf("times of opens: %d kept, want the newest %d", len(l.Times[a]), treeMaxTimes)
	}
	if _, ok := l.Times[b]; ok {
		t.Fatalf("a time in the future and a negative time were kept: %v", l.Times[b])
	}
	if len(l.Slots) != 1 || len(l.Slots["folder"]) != 2 || l.Slots["folder"]["Legal"].I != 1 || l.Slots["folder"]["Payroll"].Tb != 0.4 {
		t.Fatalf("the map: %+v", l.Slots)
	}
	// only the map left: it is kept; nothing left: the file goes
	if code := f.do("POST", "/api/tree/learned", map[string]any{"slots": map[string]any{"folder": map[string]any{"Payroll": map[string]any{"i": 0, "tb": 0.4, "main": 0}}}}, nil); code != 200 {
		t.Fatal(code)
	}
	if _, err := os.Stat(f.api.treeLearnedPath()); err != nil {
		t.Fatalf("the map alone must be kept: %v", err)
	}
	if code := f.do("POST", "/api/tree/learned", map[string]any{}, nil); code != 200 {
		t.Fatal(code)
	}
	if _, err := os.Stat(f.api.treeLearnedPath()); !os.IsNotExist(err) {
		t.Fatalf("still there: %v", err)
	}
}

// More files than the tree draws: the newest are sent, the total is said.
func TestTreeSendsTheNewestFilesOnly(t *testing.T) {
	old := treeMaxFiles
	treeMaxFiles = 12
	defer func() { treeMaxFiles = old }()
	f := bxNew(t)
	for i := 0; i < treeMaxFiles+25; i++ {
		f.write(filepath.Join("Documents", "Bulk", "f"+strconv.Itoa(i)+".txt"), "x")
	}
	var d struct {
		Files []treeFile
		Total int
	}
	if code := f.do("GET", "/api/tree/data", nil, &d); code != 200 {
		t.Fatal(code)
	}
	if len(d.Files) != treeMaxFiles || d.Total != treeMaxFiles+25 {
		t.Fatalf("%d files of %d", len(d.Files), d.Total)
	}
}

// A request that changes something and names a foreign web page as its origin
// is refused even with the right token; Strom's own page and requests without
// an Origin header (the command-line tool) pass; reading is not affected.
func TestGuardRefusesForeignOrigins(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	h := Guard("secret", 4321, ok)
	cases := []struct {
		method, origin string
		want           int
	}{
		{"POST", "", 200},
		{"POST", "http://127.0.0.1:4321", 200},
		{"POST", "http://localhost:4321", 200},
		{"POST", "https://evil.example", 403},
		{"POST", "http://127.0.0.1:9999", 403},
		{"POST", "null", 403},
		{"DELETE", "https://evil.example", 403},
		{"PUT", "http://evil.example:4321", 403},
		{"GET", "https://evil.example", 200},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, "/api/tree/learned", nil)
		req.Host = "127.0.0.1:4321"
		req.Header.Set("X-Strom-Token", "secret")
		if c.origin != "" {
			req.Header.Set("Origin", c.origin)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s from %q: %d, want %d", c.method, c.origin, rec.Code, c.want)
		}
	}
}
