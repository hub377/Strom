package finder

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func probeHome(t *testing.T) (home, dir string) {
	home = t.TempDir()
	dir = filepath.Join(home, sflDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return
}

func darwinSvc(home string) *Service {
	return NewService(Options{Home: home, GOOS: "darwin", Run: func(context.Context, []byte, string, ...string) ([]byte, error) {
		return nil, errors.New("no osascript in tests")
	}})
}

func TestFClassifyErr(t *testing.T) {
	for _, c := range []struct {
		err  error
		want string
	}{
		{&fs.PathError{Op: "open", Path: "x", Err: syscall.ENOENT}, ResultNotFound},
		{&fs.PathError{Op: "open", Path: "x", Err: syscall.EPERM}, ResultPermission},
		{&fs.PathError{Op: "open", Path: "x", Err: syscall.EACCES}, ResultPermission},
		{&fs.PathError{Op: "read", Path: "x", Err: syscall.EIO}, ResultUnreadable},
	} {
		if got, _ := classifyErr(c.err); got != c.want {
			t.Errorf("%v: %s, want %s", c.err, got, c.want)
		}
	}
}

func TestFCandidateNames(t *testing.T) {
	got := candidateNames(favPrefix, []string{favPrefix + "sfl5", favPrefix + "sfl3.bak", "other", favPrefix + "sfl4"})
	want := []string{favPrefix + "sfl5", favPrefix + "sfl4", favPrefix + "sfl3", favPrefix + "sfl2", favPrefix + "sfl3.bak"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("%v", got)
	}
}

func TestFFavoritesMissingFolderReported(t *testing.T) {
	home := t.TempDir() // no sharedfilelist folder at all
	snap := darwinSvc(home).Snapshot(context.Background())
	if snap.FavoritesStatus != StatusMissing || snap.FavoritesDiag == nil || snap.FavoritesDiag.DirStatus != ResultNotFound {
		t.Fatalf("%+v %+v", snap.FavoritesStatus, snap.FavoritesDiag)
	}
	if len(snap.FavoritesDiag.Tried) < 3 || snap.FavoritesDiag.Tried[0].Result != ResultNotFound {
		t.Fatalf("tried %+v", snap.FavoritesDiag.Tried)
	}
	if len(snap.Warnings) == 0 || !strings.Contains(snap.Warnings[0], "no Finder sidebar folder") {
		t.Fatalf("warnings %v", snap.Warnings)
	}
}

func TestFFavoritesRenamedFileListed(t *testing.T) {
	home, dir := probeHome(t)
	os.WriteFile(filepath.Join(dir, "com.apple.LSSharedFileList.Favorites27.sfl9"), []byte("x"), 0o644)
	snap := darwinSvc(home).Snapshot(context.Background())
	d := snap.FavoritesDiag
	if snap.FavoritesStatus != StatusMissing || d == nil || len(d.Present) != 1 || d.Present[0] != "com.apple.LSSharedFileList.Favorites27.sfl9" {
		t.Fatalf("%v %+v", snap.FavoritesStatus, d)
	}
	if !strings.Contains(snap.Warnings[0], "Favorites27.sfl9") {
		t.Fatalf("warning does not name the file present: %v", snap.Warnings)
	}
}

func TestFFavoritesNewestDecodableWins(t *testing.T) {
	home, dir := probeHome(t)
	data, err := BuildFavoritesSFL([]FixtureItem{{Path: "/Applications"}})
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, favPrefix+"sfl4"), data, 0o644)
	os.WriteFile(filepath.Join(dir, favPrefix+"sfl5"), []byte("garbage"), 0o644)
	snap := darwinSvc(home).Snapshot(context.Background())
	d := snap.FavoritesDiag
	if snap.FavoritesStatus != StatusOK || d.Used != favPrefix+"sfl4" || len(snap.Favorites) != 1 {
		t.Fatalf("%v %+v", snap.FavoritesStatus, d)
	}
	if d.Tried[0].File != favPrefix+"sfl5" || d.Tried[0].Result != ResultBadFormat {
		t.Fatalf("tried %+v", d.Tried)
	}
}

func TestFFavoritesUndecodableAndPermission(t *testing.T) {
	home, dir := probeHome(t)
	os.WriteFile(filepath.Join(dir, favPrefix+"sfl3"), []byte("garbage"), 0o644)
	snap := darwinSvc(home).Snapshot(context.Background())
	if snap.FavoritesStatus != StatusUndecodable || !strings.Contains(snap.Warnings[0], "format") {
		t.Fatalf("%v %v", snap.FavoritesStatus, snap.Warnings)
	}
	if os.Geteuid() == 0 {
		t.Skip("root ignores file permissions")
	}
	os.Chmod(filepath.Join(dir, favPrefix+"sfl3"), 0)
	snap = darwinSvc(home).Snapshot(context.Background())
	if snap.FavoritesStatus != StatusPermission || !strings.Contains(snap.Warnings[0], "Full Disk Access") {
		t.Fatalf("%v %v", snap.FavoritesStatus, snap.Warnings)
	}
	os.Chmod(filepath.Join(dir, favPrefix+"sfl3"), 0o644)
	os.Chmod(dir, 0)
	defer os.Chmod(dir, 0o755)
	snap = darwinSvc(home).Snapshot(context.Background())
	if snap.FavoritesStatus != StatusPermission || snap.FavoritesDiag.DirStatus != ResultPermission {
		t.Fatalf("%v %+v", snap.FavoritesStatus, snap.FavoritesDiag)
	}
}

func TestFWriterOffUntilReadWorked(t *testing.T) {
	home := t.TempDir() // nothing to read
	old := lookPath
	lookPath = func(string) (string, error) { return "/usr/bin/osascript", nil }
	defer func() { lookPath = old }()
	s := darwinSvc(home)
	s.Favorites(context.Background())
	if s.CanWriteFavorites() {
		t.Fatal("writer on although reading failed")
	}
	err := s.AddFavorite(context.Background(), "/Applications")
	var we *WriteError
	if !errors.Is(err, ErrWriteUnsupported) || !errors.As(err, &we) || we.Detail == "" {
		t.Fatalf("%v", err)
	}
}
