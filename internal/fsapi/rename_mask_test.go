package fsapi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sp(s string) *string { return &s }

func jn(s string) jsNum { return jsNum{text: s} }

func TestSubstrSpec(t *testing.T) {
	cases := []struct {
		str, spec, want string
		ok              bool
	}{
		{"Report", "", "Report", true},
		{"Report", "2", "e", true},
		{"Report", "1-3", "Rep", true},
		{"Report", "2-", "eport", true},
		{"Report", "-3", "o", true},
		{"Report", "-3-", "ort", true},
		{"Report", "-8--5", "Re", true},
		{"Report", "2,4", "epor", true},
		{"Report", "-2,5", "rt", true},
		{"Report", "10", "", true},
		{"Report", "4-2", "", true},
		{"Report", "x", "", false},
		{"Report", "1-2-3", "", false},
		{"Příliš", "2-3", "ří", true}, // code points, not bytes
	}
	for _, c := range cases {
		got, ok := substrSpec(c.str, c.spec)
		if got != c.want || ok != c.ok {
			t.Errorf("substrSpec(%q,%q) = %q,%v want %q,%v", c.str, c.spec, got, ok, c.want, c.ok)
		}
	}
}

func TestComputeMaskTable(t *testing.T) {
	oldFold := maskFoldCase
	maskFoldCase = true // like tools.js
	defer func() { maskFoldCase = oldFold }()
	mt := time.Date(2024, 3, 5, 7, 8, 9, 0, time.Local)
	file := func(name string) maskEntry { return maskEntry{Path: "/d/" + name, Name: name, Mtime: mt} }
	cases := []struct {
		label string
		list  []maskEntry
		o     MaskOptions
		want  []string
	}{
		{"defaults keep the name", []maskEntry{file("Report.pdf")}, MaskOptions{}, []string{"Report.pdf"}},
		{"substring", []maskEntry{file("Report.pdf")}, MaskOptions{Mask: sp("[N1-3]")}, []string{"Rep.pdf"}},
		{"substring from 2", []maskEntry{file("Report.pdf")}, MaskOptions{Mask: sp("[N2-]")}, []string{"eport.pdf"}},
		{"from end", []maskEntry{file("Report.pdf")}, MaskOptions{Mask: sp("[N-3-]")}, []string{"ort.pdf"}},
		{"comma count", []maskEntry{file("Report.pdf")}, MaskOptions{Mask: sp("[N2,4]")}, []string{"epor.pdf"}},
		{"out of range → empty base", []maskEntry{file("Report.pdf")}, MaskOptions{Mask: sp("[N10]")}, []string{".pdf"}},
		{"invalid spec kept", []maskEntry{file("Report.pdf")}, MaskOptions{Mask: sp("[Nx]")}, []string{"[Nx].pdf"}},
		{"ext substring", []maskEntry{file("Report.pdf")}, MaskOptions{Ext: sp("[E1]")}, []string{"Report.p"}},
		{"empty ext mask drops the dot", []maskEntry{file("Report.pdf")}, MaskOptions{Ext: sp("")}, []string{"Report"}},
		{"parent", []maskEntry{file("a.txt")}, MaskOptions{Mask: sp("[P]-[N]-[P1-1]")}, []string{"d-a-d.txt"}},
		{"counter defaults", []maskEntry{file("a.txt"), file("b.txt")}, MaskOptions{Mask: sp("[C]"), Start: jn(""), Step: jn("")}, []string{"1.txt", "2.txt"}},
		{"counter digits", []maskEntry{file("a.txt"), file("b.txt")}, MaskOptions{Mask: sp("x[C]"), Digits: jn("3")}, []string{"x001.txt", "x002.txt"}},
		{"counter negative step", []maskEntry{file("a"), file("b"), file("c"), file("d")}, MaskOptions{Mask: sp("[C]"), Start: jn("5"), Step: jn("-2"), Digits: jn("2")}, []string{"05", "03", "01", "-01"}},
		{"step fallback", []maskEntry{file("a"), file("b")}, MaskOptions{Mask: sp("[C]"), Start: jn("7"), Step: jn("abc")}, []string{"7", "8"}},
		{"fractional start", []maskEntry{file("a"), file("b")}, MaskOptions{Mask: sp("[C]"), Start: jn("1.5")}, []string{"1.5", "2.5"}},
		{"json number start", []maskEntry{file("a")}, MaskOptions{Mask: sp("[C]"), Start: jsNum{text: "10", isNum: true, num: 10}}, []string{"10"}},
		{"digits 0 → 1, 15 → 10", []maskEntry{file("a")}, MaskOptions{Mask: sp("[C]"), Digits: jn("0")}, []string{"1"}},
		{"digits clamp", []maskEntry{file("a")}, MaskOptions{Mask: sp("[C]"), Digits: jn("15")}, []string{"0000000001"}},
		{"digits parseInt prefix", []maskEntry{file("a")}, MaskOptions{Mask: sp("[C]"), Digits: jn("3abc")}, []string{"001"}},
		{"date from mtime", []maskEntry{file("a.jpg")}, MaskOptions{Mask: sp("[YMD] [hms] [Y][M][D][h][m][s]")}, []string{"2024-03-05 07.08.09 20240305070809.jpg"}},
		{"no mtime: date tokens empty, unknown kept", []maskEntry{{Path: "/d/a.jpg", Name: "a.jpg"}}, MaskOptions{Mask: sp("[N][YMD][X]")}, []string{"a[X].jpg"}},
		{"unknown token with date kept", []maskEntry{file("a.jpg")}, MaskOptions{Mask: sp("[Q]")}, []string{"[Q].jpg"}},
		{"literal brackets", []maskEntry{file("a.txt")}, MaskOptions{Mask: sp("[[]N[]]")}, []string{"[N[]].txt"}},
		{"folder has no extension", []maskEntry{{Path: "/d/Folder.v2", Name: "Folder.v2", IsDir: true}}, MaskOptions{Mask: sp("[N]-x")}, []string{"Folder.v2-x"}},
		{"dot file and trailing dot", []maskEntry{file(".bashrc"), file("name.")}, MaskOptions{Mask: sp("[N]!")}, []string{".bashrc!", "name.!"}},
		{"plain find, all, case-insensitive", []maskEntry{file("Report.pdf")}, MaskOptions{Find: "r", Replace: "X"}, []string{"XepoXt.pdf"}},
		{"plain find, match case", []maskEntry{file("Report.pdf")}, MaskOptions{Find: "r", Replace: "X", MatchCase: true}, []string{"RepoXt.pdf"}},
		{"plain replacement is literal", []maskEntry{file("Report.pdf")}, MaskOptions{Find: "e", Replace: "$1$&", MatchCase: true}, []string{"R$1$&port.pdf"}},
		{"plain find with regex chars", []maskEntry{file("a.b.txt")}, MaskOptions{Search: ".", Replace: "_"}, []string{"a_b_txt"}},
		{"regex groups $1", []maskEntry{file("Report.pdf")}, MaskOptions{Find: `^(\w+)\.(\w+)$`, Replace: "$2.$1", Regex: true}, []string{"pdf.Report"}},
		{"regex $& $$", []maskEntry{file("Report.pdf")}, MaskOptions{Find: "o", Replace: "[$&]$$", Regex: true, MatchCase: true}, []string{"Rep[o]$rt.pdf"}},
		{"regex $` $'", []maskEntry{file("ab.c")}, MaskOptions{Find: `b`, Replace: "<$`|$'>", Regex: true}, []string{"a<a|.c>.c"}},
		{"regex named group", []maskEntry{file("Report.pdf")}, MaskOptions{Find: `(?<a>port)`, Replace: "<$<a>>", Regex: true}, []string{"Re<port>.pdf"}},
		{"regex $10 with one group", []maskEntry{file("ab")}, MaskOptions{Find: `(a)`, Replace: "$10", Regex: true}, []string{"a0b"}},
		{"regex $0 and $9 literal", []maskEntry{file("ab")}, MaskOptions{Find: `(a)`, Replace: "$0$9", Regex: true}, []string{"$0$9b"}},
		{"regex case-insensitive", []maskEntry{file("IMG_1.JPG")}, MaskOptions{Find: `img_`, Replace: "", Regex: true}, []string{"1.JPG"}},
		{"title case", []maskEntry{file("hello wORLD-foo_bar.TXT")}, MaskOptions{Case: "title"}, []string{"Hello World-Foo_Bar.Txt"}},
		{"title case (caseMode, brackets)", []maskEntry{file("a (b) [c] {d}.e")}, MaskOptions{CaseMode: "title"}, []string{"A (B) [C] {D}.E"}},
		{"upper ß", []maskEntry{file("straße.txt")}, MaskOptions{Case: "upper"}, []string{"STRASSE.TXT"}},
		{"lower", []maskEntry{file("ABC.TXT")}, MaskOptions{Case: "lower"}, []string{"abc.txt"}},
		{"replace before case", []maskEntry{file("abc.txt")}, MaskOptions{Find: "b", Replace: "x", Case: "upper"}, []string{"AXC.TXT"}},
	}
	for _, c := range cases {
		res := computeMask(c.list, &c.o, nil)
		if res.ReError != "" {
			t.Errorf("%s: reError %s", c.label, res.ReError)
			continue
		}
		var got []string
		for _, r := range res.Rows {
			got = append(got, r.NewName)
		}
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("%s: got %q want %q", c.label, got, c.want)
		}
	}
}

func TestComputeMaskConflicts(t *testing.T) {
	oldFold := maskFoldCase
	defer func() { maskFoldCase = oldFold }()
	maskFoldCase = true
	e := func(name string) maskEntry { return maskEntry{Path: "/d/" + name, Name: name} }
	// invalid regex: names stay, reError set
	res := computeMask([]maskEntry{e("a.txt")}, &MaskOptions{Find: "(", Regex: true, Replace: "x"}, nil)
	if res.ReError == "" || res.Rows[0].NewName != "a.txt" || res.Changed != 0 {
		t.Fatalf("invalid regex: %+v", res)
	}
	// two items → same name
	res = computeMask([]maskEntry{e("a.txt"), e("b.txt")}, &MaskOptions{Mask: sp("same")}, nil)
	if res.Conflicts != 2 || res.Rows[0].Conflict != "Two items would get the same name" {
		t.Fatalf("dup: %+v", res)
	}
	// existing other item (case-insensitive), but a case-only rename of itself is fine
	others := []maskEntry{e("a.txt"), e("B.TXT"), e("other.txt")}
	res = computeMask([]maskEntry{e("a.txt")}, &MaskOptions{Mask: sp("b")}, others)
	if res.Conflicts != 1 || res.Rows[0].Conflict != "An item with this name already exists" {
		t.Fatalf("exists: %+v", res)
	}
	res = computeMask([]maskEntry{e("a.txt")}, &MaskOptions{Case: "upper"}, others)
	if res.Conflicts != 0 || res.Changed != 1 || res.Rows[0].NewName != "A.TXT" {
		t.Fatalf("case-only: %+v", res)
	}
	// swapping names inside the selection is not a conflict
	res = computeMask([]maskEntry{e("a.txt"), e("b.txt")}, &MaskOptions{Find: "^(a|b)", Replace: "x$1", Regex: true}, []maskEntry{e("a.txt"), e("b.txt")})
	if res.Conflicts != 0 || res.Changed != 2 {
		t.Fatalf("participants: %+v", res)
	}
	// invalid names
	for mask, want := range map[string]string{
		" ":                      "Name is empty",
		"a/b":                    `Name can't contain "/"`,
		strings.Repeat("x", 300): "Name is too long",
	} {
		res = computeMask([]maskEntry{e("a.txt")}, &MaskOptions{Mask: sp(mask), Ext: sp("")}, nil)
		if res.Rows[0].Conflict != want {
			t.Errorf("mask %q: %q want %q", mask[:min(len(mask), 10)], res.Rows[0].Conflict, want)
		}
	}
	res = computeMask([]maskEntry{e("a.txt")}, &MaskOptions{Mask: sp(".."), Ext: sp("")}, nil)
	if res.Rows[0].Conflict != "Invalid name" {
		t.Errorf("..: %+v", res.Rows[0])
	}
	// an unchanged row never reports a problem
	res = computeMask([]maskEntry{e("a.txt"), e("a.txt")}, &MaskOptions{}, nil)
	if res.Conflicts != 0 || res.Rows[0].Conflict != "" {
		t.Errorf("unchanged: %+v", res)
	}
	// case-sensitive systems: other names differing in case don't collide
	maskFoldCase = false
	res = computeMask([]maskEntry{e("a.txt")}, &MaskOptions{Mask: sp("b")}, others)
	if res.Conflicts != 0 {
		t.Errorf("no fold: %+v", res)
	}
}

func TestRenameMaskEndpoint(t *testing.T) {
	f := bxNew(t)
	a := f.write("d/IMG_1.jpg", "1")
	b := f.write("d/IMG_2.jpg", "2")
	f.write("d/photo-02.jpg", "taken")
	mt := time.Date(2023, 12, 24, 18, 0, 0, 0, time.Local)
	os.Chtimes(a, mt, mt)
	os.Chtimes(b, mt, mt)
	var resp struct {
		Items []struct {
			Path, Name, NewName, Conflict string
			Changed                       bool
		} `json:"items"`
		Changed   int      `json:"changed"`
		Conflicts int      `json:"conflicts"`
		ReError   string   `json:"reError"`
		Error     string   `json:"error"`
		Paths     []string `json:"paths"`
		Results   []brResult
	}
	req := map[string]any{"paths": []string{a, b}, "mask": "photo-[C]", "digits": 2, "case": "lower"}
	if code := f.do("POST", "/api/rename/mask", req, &resp); code != 200 {
		t.Fatalf("preview %d %+v", code, resp)
	}
	if resp.Changed != 2 || resp.Conflicts != 1 || resp.Items[1].Conflict != "An item with this name already exists" || resp.Items[0].NewName != "photo-01.jpg" {
		t.Fatalf("preview %+v", resp)
	}
	// apply with a conflict → 409, nothing renamed
	req["apply"] = true
	if code := f.do("POST", "/api/rename/mask", req, &resp); code != 409 || !f.exists("d/IMG_1.jpg") {
		t.Fatalf("apply conflict %d %+v", code, resp)
	}
	// invalid regex → preview 200 with reError, apply 400
	bad := map[string]any{"paths": []string{a}, "find": "(", "regex": true}
	if code := f.do("POST", "/api/rename/mask", bad, &resp); code != 200 || resp.ReError == "" {
		t.Fatalf("reError %d %+v", code, resp)
	}
	bad["apply"] = true
	if code := f.do("POST", "/api/rename/mask", bad, &resp); code != 400 {
		t.Fatalf("reError apply %d", code)
	}
	// date mask applied, one undo entry
	req = map[string]any{"paths": []string{a, b}, "mask": "[YMD] [N2-]", "find": "img_", "replace": "", "apply": true}
	if code := f.do("POST", "/api/rename/mask", req, &resp); code != 200 {
		t.Fatalf("apply %d %+v", code, resp)
	}
	if !f.exists("d/2023-12-24 MG_1.jpg") || !f.exists("d/2023-12-24 MG_2.jpg") || len(resp.Paths) != 2 || filepath.Base(resp.Paths[1]) != "2023-12-24 MG_2.jpg" {
		t.Fatalf("after apply: %+v", resp)
	}
	var undo struct {
		Items []UndoEntry `json:"items"`
	}
	f.do("GET", "/api/undo", nil, &undo)
	if len(undo.Items) != 1 || undo.Items[0].Label != "Batch rename (2)" {
		t.Fatalf("undo %+v", undo)
	}
	if code := f.do("POST", "/api/undo", nil, nil); code != 200 || !f.exists("d/IMG_1.jpg") || !f.exists("d/IMG_2.jpg") {
		t.Fatalf("undo failed %d", code)
	}
	// errors
	if code := f.do("POST", "/api/rename/mask", map[string]any{"paths": []string{}}, nil); code != 400 {
		t.Errorf("empty: %d", code)
	}
	if code := f.do("POST", "/api/rename/mask", map[string]any{"paths": []string{filepath.Join(f.root, "nope")}}, nil); code != 404 {
		t.Errorf("missing: %d", code)
	}
	// nothing changes → 200, empty results
	if code := f.do("POST", "/api/rename/mask", map[string]any{"paths": []string{a}, "apply": true}, &resp); code != 200 || len(resp.Results) != 0 || resp.Paths[0] != a {
		t.Errorf("noop: %d %+v", code, resp)
	}
}

func TestMaskRename(t *testing.T) {
	f := bxNew(t)
	p := f.write("x/My File.TXT", "")
	n, err := MaskRename(p, &MaskOptions{Mask: sp("[N]-done"), Case: "lower"})
	if err != nil || n != "my file-done.txt" {
		t.Fatalf("%q %v", n, err)
	}
	if _, err := MaskRename(p, &MaskOptions{Mask: sp("a/b")}); err == nil {
		t.Fatal("invalid name accepted")
	}
}
