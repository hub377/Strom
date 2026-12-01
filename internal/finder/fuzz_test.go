package finder

// Native fuzz tests (DESIGN §13: no crashes on malformed plists/bookmarks).
// `go test` runs the seed corpora; fuzz with e.g.
//   go test ./internal/finder -run=^$ -fuzz=FuzzBookmark -fuzztime=60s

import (
	"encoding/hex"
	"testing"
)

func seedSFL(t interface{ Fatal(...any) }) []byte {
	data, err := BuildFavoritesSFL(fixtureFavorites("/Users/h"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func FuzzBplist(f *testing.F) {
	py, _ := hex.DecodeString(pythonVector)
	f.Add(py)
	f.Add(seedSFL(f))
	tags, _ := EncodeTags([]Tag{{"Red", "red"}, {"Work", "none"}})
	f.Add(tags)
	f.Add([]byte("bplist00"))
	f.Fuzz(func(t *testing.T, data []byte) {
		v, err := ParseBplist(data)
		if err == nil && v == nil && len(data) < 41 {
			t.Fatal("tiny input decoded to nil without error")
		}
		_, _ = DecodeTags(data)
		_ = knownTagsFrom(data)
	})
}

func FuzzKeyedArchive(f *testing.F) {
	f.Add(seedSFL(f))
	k := NewKeyedArchiver()
	d := &Dict{}
	d.Set("items", []any{map[string]any{"Name": "x", "URL": URLString("nwnode://domain-AirDrop")}})
	b, _ := MarshalBplist(k.Archive(k.Encode(d)))
	f.Add(b)
	f.Add([]byte(`<plist><dict><key>$top</key><dict><key>root</key><dict><key>CF$UID</key><integer>1</integer></dict></dict><key>$objects</key><array><string>$null</string><dict><key>$class</key><dict><key>CF$UID</key><integer>1</integer></dict></dict></array></dict></plist>`))
	f.Fuzz(func(t *testing.T, data []byte) {
		if pl, err := ParsePlist(data); err == nil {
			_, _ = DecodeKeyedArchive(pl)
		}
		_, _, _ = ParseFavorites(data, "/Users/h")
	})
}

func FuzzBookmark(f *testing.F) {
	f.Add(BuildBookmark(BookmarkSpec{Path: "/Users/h/Přílohy", DisplayName: "Přílohy", VolumePath: "/", VolumeName: "Macintosh HD", VolumeIsRoot: true}))
	f.Add(BuildBookmark(BookmarkSpec{URL: "x-apple-finder:icloud"}))
	f.Add(BuildBookmark(BookmarkSpec{Path: "/"}))
	f.Add([]byte("book\x00\x00\x00\x00\x00\x00\x04\x10\x30\x00\x00\x00"))
	f.Fuzz(func(t *testing.T, data []byte) {
		bm, err := ParseBookmark(data)
		if err == nil && bm.Path == "" && bm.URL == "" {
			t.Fatal("success without path or URL")
		}
	})
}

func FuzzXMLPlist(f *testing.F) {
	f.Add([]byte(xmlDefaults))
	f.Add([]byte(`<plist><array><data>AAEC</data><real>nan</real><integer>0x10</integer><date>2025-01-02T03:04:05Z</date></array></plist>`))
	f.Add([]byte(`<plist><dict><key>a</key><dict><key>CF$UID</key><integer>-1</integer></dict></dict></plist>`))
	f.Fuzz(func(t *testing.T, data []byte) {
		v, err := ParseXMLPlist(data)
		if err == nil {
			if m, ok := v.(map[string]any); ok {
				_ = NormalizePrefs(m, m, "/Users/h")
			}
		}
	})
}
