package fsapi

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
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
