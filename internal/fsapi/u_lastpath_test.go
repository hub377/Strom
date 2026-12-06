package fsapi

import (
	"os"
	"path/filepath"
	"testing"
)

// §3 of the plan, "New windows open › Last folder": the page saves only
// {lastPath} (app.js rememberLastPath) while the user navigates; the next
// start of the engine reads the same settings store and opens there. A
// lastPath that is gone falls back to the home folder.
func TestULastFolderRoundTrip(t *testing.T) {
	saved := finderNewWindow
	RegisterFinderNewWindow(nil)
	defer RegisterFinderNewWindow(saved)
	f := bxNew(t)
	pics := filepath.Join(f.root, "Pictures", "Holiday")
	if err := os.MkdirAll(pics, 0o755); err != nil {
		t.Fatal(err)
	}
	var r setResp
	if code := f.do("POST", "/api/settings", map[string]any{"settings": map[string]any{"newWindow": "last"}}, &r); code != 200 {
		t.Fatalf("newWindow: %d", code)
	}
	// what the page sends after navigating: lastPath alone
	if code := f.do("POST", "/api/settings", map[string]any{"settings": map[string]any{"lastPath": pics}}, &r); code != 200 {
		t.Fatalf("lastPath: %d", code)
	}
	if r.Settings["newWindow"] != "last" || r.Settings["lastPath"] != pics {
		t.Fatalf("the lastPath patch changed other settings: %+v", r.Settings)
	}
	// next start: a fresh settings object on the same store
	next := NewSettings(NewSettingsStore(f.cfg, false), f.cfg)
	eff, err := next.Effective()
	if err != nil {
		t.Fatal(err)
	}
	if got := StartFolder(eff, f.root); got != pics {
		t.Fatalf("next start opens %s, want the last folder %s", got, pics)
	}
	// the last folder was removed in the meantime: home
	os.RemoveAll(filepath.Join(f.root, "Pictures"))
	if got := StartFolder(eff, f.root); got != f.root {
		t.Fatalf("gone last folder: %s", got)
	}
}
