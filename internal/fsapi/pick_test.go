package fsapi

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"strom/internal/platform"
)

// The app (PickFolders): nothing is read until the owner chooses folders.
func bxNewPick(t *testing.T, root, cfg string) *bxFix {
	t.Helper()
	p := platform.NewTest(nil)
	p.Dir = t.TempDir()
	f := &bxFix{t: t, root: root, cfg: cfg, api: New(Options{Platform: p, Home: root, ConfigDir: cfg, PickFolders: true})}
	t.Cleanup(func() {
		if m := f.api.Mind(); m != nil {
			m.Close()
		}
	})
	return f
}

type pickRoots struct {
	Settings struct {
		Roots          []string
		Chosen         bool
		SuggestFolders bool
	}
	Defaults struct{ Roots []string }
	Pick     bool
	Home     string
}

type pickTree struct {
	Files  []treeFile
	Places []treePlace
	Total  int
	Choose bool
}

func TestNothingIsReadUntilFoldersAreChosen(t *testing.T) {
	f := bxNewPick(t, t.TempDir(), t.TempDir())
	f.write("Documents/Payroll/Plan.docx", "plan")
	f.write("Desktop/todo.txt", "todo")
	f.write("Downloads/setup.zip", "zip")
	f.write("Projects/Alpha/notes.md", "alpha notes")
	f.write("Projects/Alpha/deep/more.md", "more")
	f.write("Projects/Beta/b.txt", "beta")

	var r pickRoots
	if code := f.do("GET", "/api/mind/roots", nil, &r); code != 200 {
		t.Fatal(code)
	}
	if !r.Pick || r.Settings.Chosen || len(r.Settings.Roots) != 0 || len(r.Defaults.Roots) != 0 || r.Settings.SuggestFolders {
		t.Fatalf("a fresh start must have no folders, not chosen, no suggestions: %+v", r)
	}
	var d pickTree
	if code := f.do("GET", "/api/tree/data", nil, &d); code != 200 {
		t.Fatal(code)
	}
	if len(d.Files) != 0 || len(d.Places) != 0 || !d.Choose {
		t.Fatalf("the tree read files before a folder was chosen: %d files, %d places, choose=%v", len(d.Files), len(d.Places), d.Choose)
	}
	time.Sleep(300 * time.Millisecond)
	if st := f.api.Mind().Status(); st.Files != 0 {
		t.Fatalf("Strom Mind read %d files before a folder was chosen", st.Files)
	}

	// the owner chooses one folder: only that one is read
	alpha := filepath.Join(f.root, "Projects", "Alpha")
	if code := f.do("POST", "/api/mind/roots", map[string]any{"roots": []string{alpha}}, &r); code != 200 {
		t.Fatal(code)
	}
	if !r.Settings.Chosen || len(r.Settings.Roots) != 1 || r.Settings.Roots[0] != alpha {
		t.Fatalf("after choosing: %+v", r.Settings)
	}
	if code := f.do("GET", "/api/tree/data", nil, &d); code != 200 {
		t.Fatal(code)
	}
	if len(d.Files) != 2 || d.Choose || len(d.Places) != 1 || d.Places[0].Name != "Alpha" {
		t.Fatalf("the tree after choosing Alpha: %d files, places %+v, choose=%v", len(d.Files), d.Places, d.Choose)
	}
	for _, x := range d.Files {
		if filepath.Dir(x.Full) != alpha && filepath.Dir(filepath.Dir(x.Full)) != alpha {
			t.Fatalf("a file outside the chosen folder is on the tree: %s", x.Full)
		}
	}

	// he chooses again: another folder instead. The first one is no longer read.
	beta := filepath.Join(f.root, "Projects", "Beta")
	if code := f.do("POST", "/api/mind/roots", map[string]any{"roots": []string{beta}}, &r); code != 200 {
		t.Fatal(code)
	}
	if code := f.do("GET", "/api/tree/data", nil, &d); code != 200 || len(d.Files) != 1 || d.Files[0].Name != "b" {
		t.Fatalf("after choosing Beta instead: %d %+v", code, d.Files)
	}

	// no folder at all is a choice too: nothing is read, and the tree offers the chooser
	if code := f.do("POST", "/api/mind/roots", map[string]any{"roots": []string{}}, &r); code != 200 {
		t.Fatal(code)
	}
	if !r.Settings.Chosen || len(r.Settings.Roots) != 0 {
		t.Fatalf("choosing nothing: %+v", r.Settings)
	}
	if code := f.do("GET", "/api/tree/data", nil, &d); code != 200 || len(d.Files) != 0 || !d.Choose {
		t.Fatalf("after choosing nothing: %d files, choose=%v", len(d.Files), d.Choose)
	}
}

// Folders an earlier version watched by default are not a choice: after the
// update nothing is read until the owner chooses, and a real choice survives
// a restart.
func TestFoldersWatchedByDefaultBeforeAreDropped(t *testing.T) {
	root, cfg := t.TempDir(), t.TempDir()
	// the earlier version: Documents, Desktop, Downloads from the start
	p := platform.NewTest(nil)
	p.Dir = t.TempDir()
	old := &bxFix{t: t, root: root, cfg: cfg, api: New(Options{Platform: p, Home: root, ConfigDir: cfg})}
	old.write("Documents/a.txt", "alpha")
	old.write("Work/b.txt", "beta")
	var r pickRoots
	// it saved its settings once (for example a changed ignore list), with the default folders inside
	if code := old.do("POST", "/api/mind/roots", map[string]any{"ignores": []string{"node_modules"}}, &r); code != 200 || len(r.Settings.Roots) != 3 || r.Settings.Chosen {
		t.Fatalf("the earlier version: %d %+v", code, r.Settings)
	}
	// it read its default folders. The test asks for that read itself: in the background it happens only
	// when the Mac's load policy allows (not on battery, not while busy), which a test must not depend on.
	old.api.Mind().Scan()
	if read := old.api.Mind().Status().Files; read == 0 {
		t.Fatal("the earlier version did not read its default folders (the test would prove nothing)")
	}
	if m := old.api.Mind(); m != nil {
		m.Close()
	}
	if _, err := os.Stat(filepath.Join(cfg, "mind", "roots.json")); err != nil {
		// the settings file lives in the Mind folder, wherever this build keeps it
		found := false
		filepath.Walk(cfg, func(path string, info os.FileInfo, err error) error {
			if err == nil && info.Name() == "roots.json" {
				found = true
			}
			return nil
		})
		if !found {
			t.Fatal("the earlier version did not write its settings")
		}
	}

	// the update
	f := bxNewPick(t, root, cfg)
	if code := f.do("GET", "/api/mind/roots", nil, &r); code != 200 || len(r.Settings.Roots) != 0 || r.Settings.Chosen {
		t.Fatalf("after the update the old default folders must be gone: %d %+v", code, r.Settings)
	}
	var d pickTree
	if code := f.do("GET", "/api/tree/data", nil, &d); code != 200 || len(d.Files) != 0 || !d.Choose {
		t.Fatalf("after the update: %d files, choose=%v", len(d.Files), d.Choose)
	}
	if st := f.api.Mind().Status(); st.Files != 0 {
		t.Fatalf("after the update Strom Mind still remembers %d files it read before", st.Files)
	}
	work := filepath.Join(root, "Work")
	if code := f.do("POST", "/api/mind/roots", map[string]any{"roots": []string{work}}, &r); code != 200 || !r.Settings.Chosen {
		t.Fatal(code)
	}
	if m := f.api.Mind(); m != nil {
		m.Close()
	}

	// a restart keeps the choice
	g := bxNewPick(t, root, cfg)
	if code := g.do("GET", "/api/mind/roots", nil, &r); code != 200 || len(r.Settings.Roots) != 1 || r.Settings.Roots[0] != work || !r.Settings.Chosen {
		t.Fatalf("after a restart: %d %+v", code, r.Settings)
	}
	if code := g.do("GET", "/api/tree/data", nil, &d); code != 200 || len(d.Files) != 1 || d.Files[0].Name != "b" {
		t.Fatalf("after a restart the tree: %d %+v", code, d.Files)
	}
}
