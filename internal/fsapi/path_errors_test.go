package fsapi

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

// A path through a file ("report.txt/x") names nothing: 404 not_found. A
// symbolic link loop can't be resolved: 400 invalid. Neither is an internal
// error (DESIGN §4: programs branch on the code).
func TestPathThroughFileOrLinkLoop(t *testing.T) {
	f := newFixture(t)
	file := f.write("report.txt", "x")
	loop := filepath.Join(f.root, "loop")
	if err := os.Symlink(loop, loop); err != nil {
		t.Skip(err)
	}
	var e struct{ Error, Code string }
	for _, route := range []string{"/api/list", "/api/info", "/api/text", "/api/tree"} {
		if c := f.get(route, url.Values{"path": {filepath.Join(file, "x")}}, &e); c != http.StatusNotFound || e.Code != CodeNotFound {
			t.Errorf("%s through a file: %d %+v", route, c, e)
		}
		if c := f.get(route, url.Values{"path": {filepath.Join(loop, "x")}}, &e); c != http.StatusBadRequest || e.Code != CodeInvalid {
			t.Errorf("%s through a link loop: %d %+v", route, c, e)
		}
	}
	if c := f.post("/api/rename", map[string]any{"path": filepath.Join(file, "x"), "newName": "y"}, &e); c != http.StatusNotFound || e.Code != CodeNotFound {
		t.Errorf("rename through a file: %d %+v", c, e)
	}
}
