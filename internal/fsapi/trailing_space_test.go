package fsapi

import (
	"path/filepath"
	"slices"
	"testing"

	"strom/internal/mind"
)

// A folder name may end with a space on macOS: "Project Alpha " and
// "Project Alpha" are two folders. Paths sent to Forget this folder, the
// watched folders and the path settings are kept byte for byte (QA2-01); a
// value of spaces only counts as empty.
func TestTrailingSpacePathsAreKept(t *testing.T) {
	f := newMindFix(t)
	spaced := filepath.Join(f.root, "Documents", "Project Alpha ")
	plain := filepath.Join(f.root, "Documents", "Project Alpha")
	f.write("Documents/Project Alpha /notes.txt", "a")
	f.write("Documents/Project Alpha/notes.txt", "b")

	var res struct {
		Excluded bool          `json:"excluded"`
		Settings mind.Settings `json:"settings"`
	}
	if code := f.do("POST", "/api/mind/forget", map[string]any{"path": spaced}, &res); code != 200 || !res.Excluded {
		t.Fatalf("forget: %d %+v", code, res)
	}
	if !slices.Contains(res.Settings.Ignores, spaced+"/**") || slices.Contains(res.Settings.Ignores, plain+"/**") {
		t.Fatalf("Forget this folder acted on another folder: ignores %q", res.Settings.Ignores)
	}

	var roots struct{ Settings mind.Settings }
	if code := f.do("POST", "/api/mind/roots", map[string]any{"roots": []string{spaced, "  "}}, &roots); code != 200 {
		t.Fatalf("roots: %d", code)
	}
	if !slices.Equal(roots.Settings.Roots, []string{spaced}) {
		t.Fatalf("watched folders: %q, want only %q", roots.Settings.Roots, spaced)
	}

	var r setResp
	if code := f.do("POST", "/api/settings", map[string]any{"settings": map[string]any{"lastPath": spaced, "newWindowPath": "  "}}, &r); code != 200 {
		t.Fatalf("settings: %d", code)
	}
	if r.Settings["lastPath"] != spaced || r.Settings["newWindowPath"] != "" {
		t.Fatalf("lastPath %q, newWindowPath %q", r.Settings["lastPath"], r.Settings["newWindowPath"])
	}
}
