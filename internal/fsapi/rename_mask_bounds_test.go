package fsapi

import (
	"net/http"
	"runtime"
	"strings"
	"testing"
)

// The mask engine never builds a name much longer than a file name can be:
// a short request must not make it allocate hundreds of megabytes.
func TestMaskEngineOutputIsBounded(t *testing.T) {
	name := strings.Repeat("n", 250) + ".txt"
	e := maskEntry{Path: "/x/" + name, Name: name}
	cases := map[string]*MaskOptions{
		// every [N] expands to the whole 250-byte name
		"tokens": {Mask: sp(strings.Repeat("[N]", 40000))},
		// "x*" matches the empty string at every position of the name
		"empty matches": {Find: "x*", Regex: true, Replace: strings.Repeat("r", 20000)},
		// $` repeats the text before each match
		"patterns": {Find: "n", Regex: true, Replace: strings.Repeat("$`", 4000)},
	}
	for label, o := range cases {
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		res := computeMask([]maskEntry{e}, o, nil)
		runtime.ReadMemStats(&after)
		if got := after.TotalAlloc - before.TotalAlloc; got > 8<<20 {
			t.Errorf("%s: allocated %d MB", label, got>>20)
		}
		if len(res.Rows) != 1 || res.Rows[0].Conflict != "Name is too long" {
			t.Errorf("%s: row %.80q conflict %q", label, res.Rows[0].NewName, res.Rows[0].Conflict)
		}
		if n := len(res.Rows[0].NewName); n > 4096 {
			t.Errorf("%s: name of %d bytes kept", label, n)
		}
	}
}

// /api/rename/mask refuses mask, extension, find and replace texts far
// longer than any file name.
func TestRenameMaskRefusesHugeFields(t *testing.T) {
	f := newFixture(t)
	p := f.write("a.txt", "a")
	long := strings.Repeat("[N]", 2000)
	for _, field := range []string{"mask", "ext", "find", "replace"} {
		var out struct {
			Error string `json:"error"`
		}
		code := f.post("/api/rename/mask", map[string]any{"paths": []string{p}, field: long}, &out)
		if code != http.StatusBadRequest || !strings.Contains(out.Error, "too long") {
			t.Errorf("%s: %d %q", field, code, out.Error)
		}
	}
	// ordinary masks still work
	var out struct {
		Items []MaskRow `json:"items"`
	}
	if code := f.post("/api/rename/mask", map[string]any{"paths": []string{p}, "mask": "[N]-[C]"}, &out); code != 200 || len(out.Items) != 1 || out.Items[0].NewName != "a-1.txt" {
		t.Fatalf("plain mask: %d %+v", code, out)
	}
}
