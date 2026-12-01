package finder

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestBookmarkRoundtrip(t *testing.T) {
	nfd := "/Users/h/Dokumenty/Přílohy" // NFD (decomposed) as HFS+ stores it
	bm := BuildBookmark(BookmarkSpec{Path: nfd, DisplayName: "Přílohy", VolumePath: "/", VolumeName: "Macintosh HD",
		VolumeIsRoot: true, Created: time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)})
	b, err := ParseBookmark(bm)
	if err != nil {
		t.Fatal(err)
	}
	if b.Path != nfd { // byte-exact: the path must keep its normalization
		t.Fatalf("path %q", b.Path)
	}
	if b.DisplayName != "Přílohy" || b.VolumePath != "/" || b.VolumeName != "Macintosh HD" || !b.VolumeIsRoot || b.URL != "" {
		t.Fatalf("got %+v", b)
	}
	if d, ok := b.Items[0x1040].(time.Time); !ok || !d.Equal(time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)) {
		t.Fatalf("date %v", b.Items[0x1040])
	}
	u, err := ParseBookmark(BuildBookmark(BookmarkSpec{URL: "nwnode://domain-AirDrop"}))
	if err != nil || u.URL != "nwnode://domain-AirDrop" || u.Path != "" {
		t.Fatalf("url-only: %v %+v", err, u)
	}
	root, err := ParseBookmark(BuildBookmark(BookmarkSpec{Path: "/"}))
	if err != nil || root.Path != "/" {
		t.Fatalf("root: %v %+v", err, root)
	}
}

func TestBookmarkCorrupt(t *testing.T) {
	good := BuildBookmark(BookmarkSpec{Path: "/a/b", URL: "x-apple-finder:icloud"})
	for _, bad := range [][]byte{nil, []byte("book"), []byte("nope000000000000000000"), good[:40]} {
		if _, err := ParseBookmark(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	// TOC pointing at itself as "next" must not loop forever.
	loop := append([]byte(nil), good...)
	tocOff := binary.LittleEndian.Uint32(loop[48:])
	binary.LittleEndian.PutUint32(loop[48+tocOff+12:], tocOff)
	if _, err := ParseBookmark(loop); err == nil {
		t.Fatal("TOC loop accepted")
	}
	for i := 16; i < len(good); i++ { // single-byte damage: never panic
		b := append([]byte(nil), good...)
		b[i] ^= 0xFF
		_, _ = ParseBookmark(b)
	}
}

func TestBookmarkRelativeURL(t *testing.T) {
	// Hand-built: TOC { 0xF080: relative URL(base "file:///Volumes/", rel "USB/") }.
	w := &bmWriter{}
	w.buf.Write(make([]byte, 4))
	base := w.put(bmURL|1, []byte("file:///Volumes/"))
	rel := w.put(bmString|1, []byte("USB/"))
	u := w.put(bmURL|2, w.offsets([]uint32{base, rel}))
	toc := uint32(w.buf.Len())
	hdr := make([]byte, 20)
	binary.LittleEndian.PutUint32(hdr[4:], bmTOCMag)
	binary.LittleEndian.PutUint32(hdr[16:], 1)
	w.buf.Write(hdr)
	e := make([]byte, 12)
	binary.LittleEndian.PutUint32(e[0:], 0xF080)
	binary.LittleEndian.PutUint32(e[4:], u)
	w.buf.Write(e)
	data := w.buf.Bytes()
	binary.LittleEndian.PutUint32(data, toc)
	out := make([]byte, 48)
	copy(out, "book")
	binary.LittleEndian.PutUint32(out[4:], uint32(48+len(data)))
	binary.LittleEndian.PutUint32(out[12:], 48)
	b, err := ParseBookmark(append(out, data...))
	if err != nil || b.URL != "file:///Volumes/USB/" {
		t.Fatalf("%v %+v", err, b)
	}
}

func fixtureFavorites(home string) []FixtureItem {
	return []FixtureItem{
		{Path: "/System/Library/CoreServices/Finder.app/Contents/Resources/MyLibraries/myDocuments.cannedSearch"},
		{URL: "nwnode://domain-AirDrop"},
		{Path: "/Applications", Name: "Applications"},
		{Path: filepath.Join(home, "Desktop")},
		{Path: filepath.Join(home, "Přílohy")}, // NFD, no Name
		{Path: filepath.Join(home, "Secret"), Hidden: true},
		{RawData: []byte("garbage, not a bookmark")},
		{URL: "x-apple-finder:icloud"},
		{Path: "/Volumes/Backup"},
		{Path: "/"},
		{Path: filepath.Join(home, "notes.txt")},
		{URL: "smb://nas.local/share", Name: "NAS"},
	}
}

func TestParseFavorites(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(iCloudDrivePath(home), 0o755)
	os.WriteFile(filepath.Join(home, "notes.txt"), nil, 0o644)
	data, err := BuildFavoritesSFL(fixtureFavorites(home))
	if err != nil {
		t.Fatal(err)
	}
	favs, warns, err := ParseFavorites(data, home)
	if err != nil {
		t.Fatal(err)
	}
	want := []Favorite{
		{Name: "Recents", Kind: "special", Special: "recents"},
		{Name: "AirDrop", Kind: "special", Special: "airdrop"},
		{Name: "Applications", Path: "/Applications", Kind: "folder", Special: "applications"},
		{Name: "Desktop", Path: filepath.Join(home, "Desktop"), Kind: "folder", Special: "desktop"},
		{Name: "Přílohy", Path: filepath.Join(home, "Přílohy"), Kind: "folder"},
		{Name: "iCloud Drive", Path: iCloudDrivePath(home), Kind: "special", Special: "icloud"},
		{Name: "Backup", Path: "/Volumes/Backup", Kind: "volume"},
		{Name: "Macintosh HD", Path: "/", Kind: "volume"},
		{Name: "notes.txt", Path: filepath.Join(home, "notes.txt"), Kind: "file"},
		{Name: "NAS", Kind: "special", Special: "smb"},
	}
	if !reflect.DeepEqual(favs, want) {
		t.Fatalf("got  %+v\nwant %+v", favs, want)
	}
	if len(warns) != 1 || !strings.Contains(warns[0], "#7") {
		t.Fatalf("warnings %v", warns)
	}
	if _, _, err := ParseFavorites([]byte("not a plist"), home); err == nil {
		t.Fatal("garbage accepted")
	}
}

func TestParseFavoritesLegacyObjects(t *testing.T) {
	// sfl (v1) style: SFLListItem objects with name + NSURL, no bookmark.
	k := NewKeyedArchiver()
	cls := k.class("SFLListItem")
	nameU := k.Encode("Work")
	urlU := k.Encode(URLString("file:///Users/h/Work/"))
	item := k.push(map[string]any{"$class": cls, "name": nameU, "URL": urlU, "order": int64(1)})
	root := &Dict{}
	root.Set("items", []any{})
	rootU := k.Encode(root)
	// patch the (empty) NSArray to reference the raw item UID
	arr := k.objects[rootU].(map[string]any)["NS.objects"].([]any)
	arrU := arr[0].(UID)
	k.objects[arrU].(map[string]any)["NS.objects"] = []any{item}
	data, err := MarshalBplist(k.Archive(rootU))
	if err != nil {
		t.Fatal(err)
	}
	favs, _, err := ParseFavorites(data, "/Users/h")
	if err != nil || len(favs) != 1 || favs[0].Path != "/Users/h/Work" || favs[0].Name != "Work" {
		t.Fatalf("%v %+v", err, favs)
	}
}

func TestFavoritesFileFallback(t *testing.T) {
	home := t.TempDir()
	if !strings.HasSuffix(FavoritesFile(home), ".sfl2") {
		t.Fatal("expected sfl2 fallback")
	}
	dir := filepath.Join(home, sflDir)
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, sfl3), nil, 0o644)
	if !strings.HasSuffix(FavoritesFile(home), ".sfl3") {
		t.Fatal("expected sfl3")
	}
}
