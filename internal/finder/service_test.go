package finder

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestServiceTestMode(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(t.TempDir(), "finder")
	s := NewService(Options{Home: home, TestDir: dir})
	ctx := context.Background()
	snap := s.Snapshot(ctx)
	if !snap.Available || !snap.CanWriteFavorites || len(snap.Favorites) != 8 || len(snap.Warnings) != 0 {
		t.Fatalf("snapshot %+v", snap)
	}
	if snap.Favorites[0].Special != "recents" || snap.Favorites[1].Special != "airdrop" || snap.Favorites[6].Special != "home" {
		t.Fatalf("order %+v", snap.Favorites)
	}
	if !snap.Prefs.FoldersFirst || snap.Prefs.PreferredView != "list" || !snap.Prefs.ShowAllExtensions || snap.Prefs.NewWindowTarget != "home" {
		t.Fatalf("prefs %+v", snap.Prefs)
	}
	if len(snap.Tags) != 7 {
		t.Fatalf("tags %v", snap.Tags)
	}
	if s.NewWindowTarget(ctx) != home {
		t.Fatal("NewWindowTarget")
	}

	st0 := s.FavoritesStamp()
	if err := s.AddFavorite(ctx, filepath.Join(home, "Projects")); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveFavorite(ctx, "/Applications"); err != nil {
		t.Fatal(err)
	}
	if s.FavoritesStamp() == st0 {
		t.Fatal("stamp did not change")
	}
	favs, _, _ := s.Favorites(ctx)
	if len(favs) != 8 || favs[7].Path != filepath.Join(home, "Projects") || favs[2].Special == "applications" {
		t.Fatalf("after writes %+v", favs)
	}
	var log []map[string]any
	data, _ := os.ReadFile(filepath.Join(dir, "writes.json"))
	if err := json.Unmarshal(data, &log); err != nil || len(log) != 2 || log[0]["op"] != "add" || log[1]["op"] != "remove" {
		t.Fatalf("writes.json %s", data)
	}
	// The fixture file itself is never modified.
	again, _, _ := ParseFavorites(mustRead(t, filepath.Join(dir, "FavoriteItems.sfl3")), home)
	if len(again) != 8 || again[2].Special != "applications" {
		t.Fatal("fixture was modified")
	}
}

func mustRead(t *testing.T, p string) []byte {
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestServiceNormalizedPrefsFixture(t *testing.T) {
	dir := t.TempDir() // exists → no default fixtures generated
	os.WriteFile(filepath.Join(dir, "finder-prefs.json"), []byte(`{"showAllFiles":true,"preferredView":"column","newWindowTarget":"computer"}`), 0o644)
	s := NewService(Options{Home: "/h", TestDir: dir})
	snap := s.Snapshot(context.Background())
	if !snap.Prefs.ShowAllFiles || snap.Prefs.PreferredView != "column" || snap.Prefs.NewWindowTarget != "computer" {
		t.Fatalf("%+v", snap.Prefs)
	}
	if len(snap.Favorites) != 0 || len(snap.Warnings) != 1 {
		t.Fatalf("expected missing-file warning: %+v", snap)
	}
}

type fakeRun struct {
	mu    sync.Mutex
	calls []string
	resp  func(name string, args []string) ([]byte, error)
}

func (f *fakeRun) run(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	f.mu.Lock()
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	f.mu.Unlock()
	return f.resp(name, args)
}

func darwinHome(t *testing.T, items []FixtureItem) string {
	home := t.TempDir()
	dir := filepath.Join(home, sflDir)
	os.MkdirAll(dir, 0o755)
	data, err := BuildFavoritesSFL(items)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, sfl3), data, 0o644)
	return home
}

func TestServiceDarwin(t *testing.T) {
	home := darwinHome(t, []FixtureItem{{Path: "/Applications"}, {Path: "/Users/h/Desktop"}})
	fr := &fakeRun{resp: func(name string, args []string) ([]byte, error) {
		switch {
		case name == "defaults" && args[1] == "com.apple.finder":
			return []byte(xmlDefaults), nil
		case name == "defaults" && args[1] == "-g":
			return []byte(`<plist><dict><key>AppleShowAllExtensions</key><true/></dict></plist>`), nil
		case name == "osascript":
			// Foundation agrees with the built-in decoder.
			return []byte(`[{"name":"","url":"","path":"/Applications","hidden":false},{"name":"","url":"","path":"/Users/h/Desktop","hidden":false}]`), nil
		}
		return nil, errors.New("unexpected")
	}}
	s := NewService(Options{Home: home, GOOS: "darwin", Run: fr.run})
	ctx := context.Background()
	snap := s.Snapshot(ctx)
	if !snap.Available || len(snap.Favorites) != 2 || len(snap.Warnings) != 0 {
		t.Fatalf("%+v", snap)
	}
	if !snap.Prefs.ShowAllFiles || !snap.Prefs.ShowAllExtensions || snap.Prefs.PreferredView != "column" {
		t.Fatalf("%+v", snap.Prefs)
	}
	n := len(fr.calls)
	s.Snapshot(ctx) // cached: favorites by mtime, prefs for 3 s
	if len(fr.calls) != n {
		t.Fatalf("not cached: %v", fr.calls)
	}

	// Disagreement: the JXA result wins, with a warning.
	fr.resp = func(name string, args []string) ([]byte, error) {
		if name == "osascript" {
			return []byte(`[{"name":"Apps","path":"/Applications"},{"url":"nwnode://domain-AirDrop"},{"path":"/x","hidden":true}]`), nil
		}
		return nil, errors.New("Domain com.apple.finder does not exist")
	}
	s2 := NewService(Options{Home: home, GOOS: "darwin", Run: fr.run})
	snap = s2.Snapshot(ctx)
	if len(snap.Favorites) != 2 || snap.Favorites[0].Name != "Apps" || snap.Favorites[1].Special != "airdrop" {
		t.Fatalf("%+v", snap.Favorites)
	}
	if len(snap.Warnings) != 1 || !strings.Contains(snap.Warnings[0], "decoded by macOS") {
		// a missing defaults domain is silent
		t.Fatalf("warnings %v", snap.Warnings)
	}

	// JXA unavailable → built-in decoder result, no warning about it.
	fr.resp = func(name string, args []string) ([]byte, error) { return nil, errors.New("osascript: not found") }
	s3 := NewService(Options{Home: home, GOOS: "darwin", Run: fr.run})
	if favs, _, err := s3.Favorites(ctx); err != nil || len(favs) != 2 {
		t.Fatalf("%v %+v", err, favs)
	}
}

func TestServiceDarwinWrites(t *testing.T) {
	home := darwinHome(t, []FixtureItem{{Path: "/Users/h/Old"}})
	old := lookPath
	lookPath = func(string) (string, error) { return "/usr/bin/osascript", nil }
	defer func() { lookPath = old }()
	var got [][]string
	ok := true
	run := func(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
		got = append(got, append([]string{name}, args...))
		isWrite := len(args) > 3 && (args[3] == "add" || args[3] == "remove")
		if name == "osascript" && isWrite && !strings.Contains(string(stdin), "LSSharedFileListInsertItemURL") {
			t.Error("writer script not passed on stdin")
		}
		if !ok {
			return nil, errors.New("execution error: TypeError")
		}
		return []byte("ok\n"), nil
	}
	s := NewService(Options{Home: home, GOOS: "darwin", Run: run})
	ctx := context.Background()
	if s.CanWriteFavorites() {
		t.Fatal("the writer must stay off until reading worked in this session")
	}
	s.Favorites(ctx)
	got = nil // the read above ran the decoder check
	if !s.CanWriteFavorites() {
		t.Fatal("should be able to try")
	}
	if err := s.AddFavorite(ctx, "/Users/h/Work/"); err != nil {
		t.Fatal(err)
	}
	if strings.Join(got[0], " ") != "osascript -l JavaScript - add /Users/h/Work" {
		t.Fatalf("call %v", got[0])
	}
	for _, c := range got {
		if c[0] == "killall" {
			t.Fatal("Finder must never be killed")
		}
	}
	ok = false
	if err := s.RemoveFavorite(ctx, "/Users/h/Old"); !errors.Is(err, ErrWriteUnsupported) {
		t.Fatalf("err %v", err)
	}
	if s.CanWriteFavorites() {
		t.Fatal("writer should be disabled after a failure")
	}
	if err := s.AddFavorite(ctx, "/x"); !errors.Is(err, ErrWriteUnsupported) {
		t.Fatal("expected unsupported")
	}
}

func TestServiceLinux(t *testing.T) {
	s := NewService(Options{Home: "/home/u", GOOS: "linux", Run: func(context.Context, []byte, string, ...string) ([]byte, error) {
		t.Error("no commands off macOS")
		return nil, nil
	}})
	snap := s.Snapshot(context.Background())
	if snap.Available || snap.CanWriteFavorites || len(snap.Favorites) != 0 || snap.Prefs.NewWindowTarget != "home" {
		t.Fatalf("%+v", snap)
	}
	if err := s.AddFavorite(context.Background(), "/x"); !errors.Is(err, ErrWriteUnsupported) {
		t.Fatal(err)
	}
	if NewWindowTarget() == "" {
		t.Fatal("NewWindowTarget empty")
	}
}

// Adding a folder that is already a favorite must not move it to the end
// of Finder's sidebar (LSSharedFileListInsertItemURL moves an existing
// item), and removing an item the list does not hold is an answer, not a
// broken writer.
func TestServiceDarwinFavoriteWriterChecksTheList(t *testing.T) {
	home := darwinHome(t, []FixtureItem{{Path: "/Users/h/Documents"}, {URL: "x-apple-finder:icloud"}})
	cloud := iCloudDrivePath(home)
	os.MkdirAll(cloud, 0o755)
	old := lookPath
	lookPath = func(string) (string, error) { return "/usr/bin/osascript", nil }
	defer func() { lookPath = old }()
	var writes [][]string
	reply := "ok\n"
	run := func(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
		if name == "osascript" && len(args) > 3 && (args[3] == "add" || args[3] == "remove") {
			writes = append(writes, args[3:])
			return []byte(reply), nil
		}
		return nil, errors.New("not available") // the built-in decoder reads the list
	}
	s := NewService(Options{Home: home, GOOS: "darwin", Run: run})
	ctx := context.Background()
	if favs, _, err := s.Favorites(ctx); err != nil || len(favs) != 2 || !s.CanWriteFavorites() {
		t.Fatalf("setup: %v %+v", err, favs)
	}
	if err := s.AddFavorite(ctx, "/Users/h/Documents/"); err != nil {
		t.Fatal(err)
	}
	if len(writes) != 0 {
		t.Fatalf("an existing favorite was inserted again: %v", writes)
	}
	if err := s.RemoveFavorite(ctx, "/Users/h/Elsewhere"); !errors.Is(err, ErrFavoriteNotFound) || errors.Is(err, ErrWriteUnsupported) {
		t.Fatalf("remove of a non-favorite: %v", err)
	}
	if len(writes) != 0 || !s.CanWriteFavorites() {
		t.Fatalf("calls %v, writer on %v", writes, s.CanWriteFavorites())
	}
	// The list holds the item but macOS finds no match (moved folder,
	// unmounted volume): still not a broken writer.
	reply = "missing\n"
	if err := s.RemoveFavorite(ctx, "/Users/h/Documents"); !errors.Is(err, ErrFavoriteNotFound) {
		t.Fatalf("remove miss: %v", err)
	}
	if !s.CanWriteFavorites() {
		t.Fatal("a remove miss disabled the writer")
	}
	// iCloud Drive is stored as a URL, which the script matches too.
	reply = "ok\n"
	writes = nil
	if err := s.RemoveFavorite(ctx, cloud); err != nil {
		t.Fatal(err)
	}
	if len(writes) != 1 || strings.Join(writes[0], " ") != "remove "+cloud+" x-apple-finder:icloud" {
		t.Fatalf("iCloud remove: %v", writes)
	}
}
