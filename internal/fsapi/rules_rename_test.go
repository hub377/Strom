package fsapi

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"testing"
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
	got := dirNames(t, filepath.Join(f.root, "in"))
	if len(got) != len(want) {
		t.Fatalf("names %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("names %q, want %q", got, want)
		}
	}
}
