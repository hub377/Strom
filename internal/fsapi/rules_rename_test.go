package fsapi

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"testing"
	"time"
)

// Folder-rule rename: the mask is the name without the extension; the
// extension is kept (DESIGN §16.4, USER_GUIDE "Folder rules").

func ruleDay(t *testing.T, p string) string {
	t.Helper()
	fi, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	d := ruleDateAdded(fi)
	if d.IsZero() || d.Unix() <= 0 {
		d = fi.ModTime()
	}
	d = d.Local()
	return strconv.Itoa(d.Year()) + "-" + pad2(int(d.Month())) + "-" + pad2(d.Day())
}

// The documented mask "{YYYY}-{MM}-{DD} {name}.{ext}" (rule editor
// placeholder, user guide) must not give the file a second extension.
func TestRuleRenameDocumentedMaskKeepsOneExtension(t *testing.T) {
	f := newRulesFix(t)
	inv := f.write("in/invoice.pdf", "a")
	photo := f.write("in/Photo.JPG", "b")
	readme := f.write("in/README", "c")
	tokens := f.write("in/Scan.PNG", "d")
	days := map[string]string{}
	for _, p := range []string{inv, photo, readme, tokens} {
		days[p] = ruleDay(t, p)
	}
	rules := f.saveRules(map[string]any{"id": "r", "name": "Dated", "enabled": false, "folder": filepath.Join(f.root, "in"),
		"match":      "any",
		"conditions": []any{cond("ext", "is", "pdf"), cond("ext", "is", "jpg"), cond("name", "is", "README")},
		"actions":    []any{map[string]any{"type": "rename", "mask": "{YYYY}-{MM}-{DD} {name}.{ext}"}}},
		map[string]any{"id": "t", "name": "Token", "enabled": false, "folder": filepath.Join(f.root, "in"),
			"conditions": []any{cond("ext", "is", "png")},
			"actions":    []any{map[string]any{"type": "rename", "mask": "x [N].[E]"}}})
	for _, r := range rules {
		var out ruleRunResp
		if code := f.do("POST", "/api/rules/run", map[string]any{"id": r.ID}, &out); code != 200 {
			t.Fatalf("run %s: %d %s", r.ID, code, out.Error)
		}
		for _, res := range out.Results {
			if res.Error != "" {
				t.Errorf("result error %+v", res)
			}
		}
	}
	want := []string{
		days[photo] + " Photo.JPG",
		days[readme] + " README",
		days[inv] + " invoice.pdf",
		"x Scan.PNG",
	}
	sort.Strings(want)
	got := brDirNames(t, filepath.Join(f.root, "in"))
	if len(got) != len(want) {
		t.Fatalf("names %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("names %q, want %q", got, want)
		}
	}
}

// [C] in a rule rename counts up to the first free number instead of
// giving every item the name of the first one (and with "Replace", trashing
// the previous item).
func TestRuleRenameCounterIsTheNextFreeNumber(t *testing.T) {
	f := newRulesFix(t)
	f.write("in/doc-a.pdf", "A")
	f.write("in/doc-b.pdf", "B")
	f.write("in/doc-c.pdf", "C")
	f.write("in/Scan 1.pdf", "OLD") // not handled by the rule, holds number 1
	rule := map[string]any{"id": "scan", "name": "Scans", "enabled": false, "folder": filepath.Join(f.root, "in"),
		"conditions": []any{cond("name", "startsWith", "doc-")},
		"actions":    []any{map[string]any{"type": "rename", "mask": "Scan [C]", "conflict": "replace"}}}
	rules := f.saveRules(rule)

	// Test plans the same names the run gives
	var plan ruleTestResp
	if code := f.do("POST", "/api/rules/test", map[string]any{"rule": rule}, &plan); code != 200 {
		t.Fatalf("test %d %s", code, plan.Error)
	}
	var planned []string
	for _, m := range plan.Matches {
		for _, a := range m.Actions {
			planned = append(planned, filepath.Base(a.Target))
		}
	}
	sort.Strings(planned)
	if len(planned) != 3 || planned[0] != "Scan 2.pdf" || planned[1] != "Scan 3.pdf" || planned[2] != "Scan 4.pdf" {
		t.Fatalf("planned %q", planned)
	}

	var out ruleRunResp
	if code := f.do("POST", "/api/rules/run", map[string]any{"id": rules[0].ID}, &out); code != 200 {
		t.Fatalf("run %d %s", code, out.Error)
	}
	got := brDirNames(t, filepath.Join(f.root, "in"))
	want := []string{"Scan 1.pdf", "Scan 2.pdf", "Scan 3.pdf", "Scan 4.pdf"}
	if len(got) != len(want) {
		t.Fatalf("names %q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("names %q", got)
		}
	}
	if f.read("in/Scan 1.pdf") != "OLD" {
		t.Fatal("the existing Scan 1.pdf was replaced")
	}
	contents := map[string]bool{}
	for _, n := range want[1:] {
		contents[f.read("in/"+n)] = true
	}
	if !contents["A"] || !contents["B"] || !contents["C"] {
		t.Fatalf("an item was lost: %v", contents)
	}
	if left := brDirNames(t, f.trash); len(left) != 0 {
		t.Fatalf("items went to the Trash: %q", left)
	}
}

// Brackets in a file's own name are not tokens: {name} is the name as it is.
func TestRuleRenameNameWithBracketsStaysAsItIs(t *testing.T) {
	f := newRulesFix(t)
	a := f.write("in/T-Shirt [M].pdf", "a")
	b := f.write("in/Mix [C] [N2] [[x]].pdf", "b")
	rule := map[string]any{"name": "Done", "folder": filepath.Join(f.root, "in"),
		"conditions": []any{cond("ext", "is", "pdf")},
		"actions":    []any{map[string]any{"type": "rename", "mask": "{name} done"}}}
	var plan ruleTestResp
	if code := f.do("POST", "/api/rules/test", map[string]any{"rule": rule}, &plan); code != 200 {
		t.Fatalf("test %d %s", code, plan.Error)
	}
	want := map[string]string{
		a: filepath.Join(f.root, "in", "T-Shirt [M] done.pdf"),
		b: filepath.Join(f.root, "in", "Mix [C] [N2] [[x]] done.pdf"),
	}
	if len(plan.Matches) != 2 {
		t.Fatalf("matches %+v", plan.Matches)
	}
	for _, m := range plan.Matches {
		if len(m.Actions) != 1 || m.Actions[0].Target != want[m.Path] {
			t.Errorf("%s: plan %+v, want %s", m.Path, m.Actions, want[m.Path])
		}
	}
}

// Test reads metadata (date taken) from the item itself, not from the path
// an earlier move would give it, so it shows what Run Now does.
func TestRuleTestReadsMetadataFromTheItemAfterAPlannedMove(t *testing.T) {
	f := newRulesFix(t)
	t.Setenv("STROM_MDLS", "")
	tiff := buildTIFF(binary.LittleEndian, []tiffTag{{0x0110, 2, "Cam A"}}, []tiffTag{{0x9003, 2, "2019:03:04 10:00:00"}})
	p := filepath.Join(f.root, "in", "photo.jpg")
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, exifJPEG(t, 3, 2, tiff), 0o644); err != nil {
		t.Fatal(err)
	}
	mt := time.Date(2025, 11, 20, 12, 0, 0, 0, time.Local)
	os.Chtimes(p, mt, mt)
	rule := map[string]any{"id": "ph", "name": "Photos", "enabled": false, "folder": filepath.Join(f.root, "in"),
		"conditions": []any{cond("ext", "is", "jpg")},
		"actions": []any{
			map[string]any{"type": "move", "to": "~/out/{TY}"},
			map[string]any{"type": "rename", "mask": "[T] {T} [N]"},
		}}
	rules := f.saveRules(rule)
	want := filepath.Join(f.root, "out", "2019", "2019-03-04 2019-03-04 photo.jpg")
	var plan ruleTestResp
	if code := f.do("POST", "/api/rules/test", map[string]any{"rule": rule}, &plan); code != 200 {
		t.Fatalf("test %d %s", code, plan.Error)
	}
	if len(plan.Matches) != 1 || len(plan.Matches[0].Actions) != 2 || plan.Matches[0].Actions[1].Target != want {
		t.Fatalf("plan %+v, want %s", plan.Matches, want)
	}
	var out ruleRunResp
	if code := f.do("POST", "/api/rules/run", map[string]any{"id": rules[0].ID}, &out); code != 200 {
		t.Fatalf("run %d %s", code, out.Error)
	}
	if !exists(want) {
		t.Fatalf("run did not produce %s: %+v", want, out.Results)
	}
}
