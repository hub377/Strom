package finder

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestNormalizePrefs(t *testing.T) {
	home := "/Users/h"
	d := NormalizePrefs(nil, nil, home)
	if d != DefaultPrefs(home) || d.NewWindowTarget != "recents" || d.PreferredView != "icons" || !d.ExtensionChangeWarning {
		t.Fatalf("defaults %+v", d)
	}
	pl, err := ParsePlist([]byte(xmlDefaults))
	if err != nil {
		t.Fatal(err)
	}
	p := NormalizePrefs(pl.(map[string]any), map[string]any{"AppleShowAllExtensions": int64(1)}, home)
	if !p.ShowAllFiles || !p.ShowAllExtensions || p.PreferredView != "column" ||
		p.NewWindowTarget != "path" || p.NewWindowPath != "/Users/h/Projekty ř" {
		t.Fatalf("got %+v", p)
	}
	cases := []struct {
		f    map[string]any
		want func(Prefs) bool
	}{
		{map[string]any{"NewWindowTarget": "PfHm"}, func(p Prefs) bool { return p.NewWindowTarget == "home" && p.NewWindowPath == home }},
		{map[string]any{"NewWindowTarget": "PfDe"}, func(p Prefs) bool { return p.NewWindowTarget == "desktop" && p.NewWindowPath == "/Users/h/Desktop" }},
		{map[string]any{"NewWindowTarget": "PfDo"}, func(p Prefs) bool { return p.NewWindowTarget == "documents" }},
		{map[string]any{"NewWindowTarget": "PfCm"}, func(p Prefs) bool { return p.NewWindowTarget == "computer" && p.NewWindowPath == "" }},
		{map[string]any{"NewWindowTarget": "PfAF"}, func(p Prefs) bool { return p.NewWindowTarget == "recents" }},
		{map[string]any{"NewWindowTarget": "PfID"}, func(p Prefs) bool { return p.NewWindowTarget == "icloud" && p.NewWindowPath == iCloudDrivePath(home) }},
		{map[string]any{"NewWindowTarget": "PfLo"}, func(p Prefs) bool { return p.NewWindowTarget == "home" }},
		{map[string]any{"NewWindowTarget": "PfLo", "NewWindowTargetPath": "/tmp/x/"}, func(p Prefs) bool { return p.NewWindowPath == "/tmp/x" }},
		{map[string]any{"FXPreferredViewStyle": "Nlsv"}, func(p Prefs) bool { return p.PreferredView == "list" }},
		{map[string]any{"FXPreferredViewStyle": "glyv"}, func(p Prefs) bool { return p.PreferredView == "gallery" }},
		{map[string]any{"AppleShowAllFiles": "YES"}, func(p Prefs) bool { return p.ShowAllFiles }},
		{map[string]any{"AppleShowAllFiles": "0"}, func(p Prefs) bool { return !p.ShowAllFiles }},
		{map[string]any{"_FXSortFoldersFirst": true, "FXEnableExtensionChangeWarning": false, "FXRemoveOldTrashItems": true,
			"WarnOnEmptyTrash": false, "SidebarDevicesSectionDisclosedState": false},
			func(p Prefs) bool {
				return p.FoldersFirst && !p.ExtensionChangeWarning && p.RemoveOldTrashItems && !p.WarnOnEmptyTrash && !p.ShowDevices
			}},
	}
	for i, c := range cases {
		if p := NormalizePrefs(c.f, nil, home); !c.want(p) {
			t.Errorf("case %d: %+v", i, p)
		}
	}
	if (Prefs{}).StartFolder(home) != home || (Prefs{NewWindowPath: "/x"}).StartFolder(home) != "/x" {
		t.Fatal("StartFolder")
	}
}

func TestTagCodec(t *testing.T) {
	in := []Tag{{"Red", "red"}, {"Projekt Ř", "none"}, {"Work", "Blue"}, {"", "red"}}
	data, err := EncodeTags(in)
	if err != nil {
		t.Fatal(err)
	}
	pl, _ := ParseBplist(data)
	if !reflect.DeepEqual(pl, []any{"Red\n6", "Projekt Ř", "Work\n4"}) {
		t.Fatalf("encoded %#v", pl)
	}
	out, err := DecodeTags(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(out, []Tag{{"Red", "red"}, {"Projekt Ř", "none"}, {"Work", "blue"}}) {
		t.Fatalf("decoded %#v", out)
	}
	for i, c := range TagColors {
		b, _ := MarshalBplist([]any{"T\n" + string(rune('0'+i))})
		got, _ := DecodeTags(b)
		if got[0].Color != c {
			t.Errorf("index %d → %s", i, got[0].Color)
		}
	}
	if _, err := DecodeTags([]byte("bplist00junk")); err == nil {
		t.Fatal("junk accepted")
	}
}

func xattrDir(t *testing.T) string {
	t.Helper()
	SetTagTestMode(true)
	dir := t.TempDir()
	probe := filepath.Join(dir, "probe")
	os.WriteFile(probe, nil, 0o644)
	if err := setxattr(probe, TagAttrName(), []byte("x")); err != nil {
		t.Skipf("file system lacks user xattrs: %v", err)
	}
	return dir
}

func TestReadWriteTags(t *testing.T) {
	dir := xattrDir(t)
	if TagAttrName() != "user.com.apple.metadata:_kMDItemUserTags" {
		t.Fatalf("attr name %s", TagAttrName())
	}
	f := filepath.Join(dir, "a.txt")
	os.WriteFile(f, []byte("x"), 0o644)
	tags, err := ReadTags(f)
	if err != nil || len(tags) != 0 || tags == nil {
		t.Fatalf("fresh file: %v %#v", err, tags)
	}
	if err := WriteTags(f, []Tag{{"Red", "red"}, {"red", "blue"}, {"Home", ""}}); err != nil {
		t.Fatal(err)
	}
	tags, _ = ReadTags(f)
	if !reflect.DeepEqual(tags, []Tag{{"Red", "red"}, {"Home", "none"}}) {
		t.Fatalf("got %#v", tags)
	}
	tags, err = ChangeTags(f, []Tag{{"home", "green"}, {"Blue", "blue"}}, []string{"RED"})
	if err != nil || !reflect.DeepEqual(tags, []Tag{{"Home", "green"}, {"Blue", "blue"}}) {
		t.Fatalf("change: %v %#v", err, tags)
	}
	if _, err := ChangeTags(f, nil, []string{"home", "blue"}); err != nil {
		t.Fatal(err)
	}
	if _, err := getxattr(f, TagAttrName(), tagMaxXattr); !errors.Is(err, errNoAttr) {
		t.Fatalf("attribute not removed: %v", err)
	}
	if _, err := ReadTags(filepath.Join(dir, "missing")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing: %v", err)
	}
	if err := WriteTags(filepath.Join(dir, "missing"), []Tag{{"A", "red"}}); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing write: %v", err)
	}
	// Directories carry tags too.
	if err := WriteTags(dir, []Tag{{"Dir", "purple"}}); err != nil {
		t.Fatal(err)
	}
	if got, _ := ReadTags(dir); len(got) != 1 || got[0].Color != "purple" {
		t.Fatalf("dir tags %#v", got)
	}
}

func TestKnownTags(t *testing.T) {
	home := t.TempDir()
	if !reflect.DeepEqual(KnownTags(home), DefaultTags) {
		t.Fatal("defaults expected")
	}
	synced := map[string]any{"values": map[string]any{"FinderTagDict": map[string]any{"value": map[string]any{
		"FinderTags": []any{
			map[string]any{"n": "Červená", "l": int64(6)},
			map[string]any{"n": "Work"},
			map[string]any{"n": "work", "l": int64(4)},
			map[string]any{"n": "Important", "l": int64(7), "p": true},
		}}}}}
	data, err := MarshalBplist(synced)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, "Library", "SyncedPreferences")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "com.apple.finder.plist"), data, 0o644)
	want := []Tag{{"Červená", "red"}, {"Work", "none"}, {"Important", "orange"}}
	if got := KnownTags(home); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v", got)
	}
}
