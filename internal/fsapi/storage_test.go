package fsapi

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"strom/internal/platform"
)

type storageList struct {
	Entries []Entry    `json:"entries"`
	Stored  storedDesc `json:"stored"`
}

func storageOf(t *testing.T, f *fixture, dir string) (map[string]string, storedDesc) {
	t.Helper()
	var r storageList
	if c := f.get("/api/list", url.Values{"path": {dir}}, &r); c != 200 {
		t.Fatalf("list %s: %d", dir, c)
	}
	m := map[string]string{}
	for _, e := range r.Entries {
		m[e.Name] = e.Storage
	}
	return m, r.Stored
}

// withStorageVolumes points volumesRoot at a temp folder and injects the locality
// of each mount by name.
func withStorageVolumes(t *testing.T, f *fixture, kinds map[string]string) string {
	t.Helper()
	oldRoot, oldLoc := volumesRoot, volumeLocality
	volumesRoot = f.mkdir("Volumes")
	volumeLocality = func(p string) string { return kinds[filepath.Base(p)] }
	t.Cleanup(func() { volumesRoot, volumeLocality = oldRoot, oldLoc })
	for name := range kinds {
		f.mkdir(filepath.Join("Volumes", name))
	}
	return volumesRoot
}

func TestStorageLocalIsUnmarked(t *testing.T) {
	f := newFixture(t)
	f.write("Documents/report.txt", "x")
	f.mkdir("Documents/Sub")
	m, st := storageOf(t, f, filepath.Join(f.root, "Documents"))
	if m["report.txt"] != "" || m["Sub"] != "" {
		t.Errorf("local items got a mark: %v", m)
	}
	if st.Kind != "local" || st.Label != "" {
		t.Errorf("stored %+v", st)
	}
}

func TestStorageSyncedRoots(t *testing.T) {
	f := newFixture(t)
	f.write("Library/CloudStorage/OneDrive-ExampleOrg/Project Alpha/plan.docx", "x")
	f.write("Library/CloudStorage/GoogleDrive-alice@example.com/notes.txt", "x")
	f.write("Library/Mobile Documents/com~apple~CloudDocs/Budget.numbers", "x")
	f.write("Library/CloudStorageNotes/x.txt", "x") // a look-alike name: not synced
	m, st := storageOf(t, f, filepath.Join(f.root, "Library/CloudStorage/OneDrive-ExampleOrg/Project Alpha"))
	if m["plan.docx"] != storageSynced || st.Kind != storageSynced || st.Label != "OneDrive – ExampleOrg" {
		t.Errorf("OneDrive: %v %+v", m, st)
	}
	m, st = storageOf(t, f, filepath.Join(f.root, "Library/CloudStorage"))
	if m["OneDrive-ExampleOrg"] != storageSynced || m["GoogleDrive-alice@example.com"] != storageSynced || st.Kind != "local" {
		t.Errorf("provider roots: %v %+v", m, st)
	}
	m, st = storageOf(t, f, filepath.Join(f.root, "Library/Mobile Documents/com~apple~CloudDocs"))
	if m["Budget.numbers"] != storageSynced || st.Label != "iCloud Drive" {
		t.Errorf("iCloud: %v %+v", m, st)
	}
	m, _ = storageOf(t, f, filepath.Join(f.root, "Library/CloudStorageNotes"))
	if m["x.txt"] != "" {
		t.Errorf("look-alike: %v", m)
	}
}

// The same folder reached under another spelling: home through a link, and
// an alias folder (~/OneDrive → ~/Library/CloudStorage/OneDrive-ExampleOrg).
func TestStorageSyncedSymlinkedSpellings(t *testing.T) {
	real := t.TempDir()
	linkParent := t.TempDir()
	home := filepath.Join(linkParent, "home")
	if err := os.Symlink(real, home); err != nil {
		t.Skip(err)
	}
	p := platform.NewTest(nil)
	p.Dir = t.TempDir()
	f := &fixture{t: t, root: home, trash: p.Dir, api: New(Options{Platform: p, Home: home, ConfigDir: t.TempDir()})}
	t.Cleanup(f.api.Close)
	od := filepath.Join(real, "Library/CloudStorage/OneDrive-ExampleOrg")
	os.MkdirAll(filepath.Join(od, "Shared"), 0o755)
	os.WriteFile(filepath.Join(od, "a.txt"), []byte("x"), 0o644)
	os.Symlink(od, filepath.Join(real, "OneDrive"))
	os.Symlink(filepath.Join(od, "a.txt"), filepath.Join(real, "a-link.txt"))

	for _, dir := range []string{
		filepath.Join(home, "Library/CloudStorage/OneDrive-ExampleOrg"), // home's spelling
		od,                              // the real spelling
		filepath.Join(home, "OneDrive"), // alias of the provider folder
		filepath.Join(real, "OneDrive"), // alias under the real home
	} {
		m, st := storageOf(t, f, dir)
		if m["a.txt"] != storageSynced || m["Shared"] != storageSynced || st.Kind != storageSynced || st.Label != "OneDrive – ExampleOrg" {
			t.Errorf("%s: %v %+v", dir, m, st)
		}
	}
	m, _ := storageOf(t, f, home)
	if m["a-link.txt"] != storageSynced {
		t.Errorf("a link to a synced file: %v", m)
	}
	if m["OneDrive"] != storageSynced {
		t.Errorf("the alias folder itself: %v", m)
	}
}

func TestStorageOnlineOnly(t *testing.T) {
	f := newFixture(t)
	f.write("Library/CloudStorage/Dropbox/big.mov", "x")
	f.write("Library/CloudStorage/Dropbox/here.txt", "x")
	f.write("Desktop/elsewhere.pdf", "x")
	t.Cleanup(platform.SetTestDatalessInfo(func(fi os.FileInfo) bool {
		return fi.Name() == "big.mov" || fi.Name() == "elsewhere.pdf"
	}))
	m, _ := storageOf(t, f, filepath.Join(f.root, "Library/CloudStorage/Dropbox"))
	if m["big.mov"] != storageOnline || m["here.txt"] != storageSynced {
		t.Errorf("Dropbox: %v", m)
	}
	// a placeholder outside a known provider folder (Desktop & Documents sync)
	m, _ = storageOf(t, f, filepath.Join(f.root, "Desktop"))
	if m["elsewhere.pdf"] != storageOnline {
		t.Errorf("Desktop: %v", m)
	}
	var info infoResp
	f.get("/api/info", url.Values{"path": {filepath.Join(f.root, "Library/CloudStorage/Dropbox/big.mov")}}, &info)
	if info.Stored.Kind != storageOnline || info.Stored.Label != "Dropbox" || info.Entry.Storage != storageOnline {
		t.Errorf("info %+v", info.Stored)
	}
}

func TestStorageNetworkAndExternalVolumes(t *testing.T) {
	f := newFixture(t)
	vr := withStorageVolumes(t, f, map[string]string{"Example Share": storageNetwork, "Example USB": storageExternal, "Data": ""})
	f.write("Volumes/Example Share/Team/a.txt", "x")
	f.write("Volumes/Example USB/b.txt", "x")
	f.write("Volumes/Data/c.txt", "x")
	m, st := storageOf(t, f, filepath.Join(vr, "Example Share/Team"))
	if m["a.txt"] != storageNetwork || st.Kind != storageNetwork || st.Label != "Example Share" {
		t.Errorf("share: %v %+v", m, st)
	}
	m, st = storageOf(t, f, filepath.Join(vr, "Example USB"))
	if m["b.txt"] != storageExternal || st.Label != "Example USB" {
		t.Errorf("usb: %v %+v", m, st)
	}
	m, _ = storageOf(t, f, filepath.Join(vr, "Data"))
	if m["c.txt"] != "" {
		t.Errorf("internal volume: %v", m)
	}
	m, _ = storageOf(t, f, vr) // the mount points themselves
	if m["Example Share"] != storageNetwork || m["Example USB"] != storageExternal || m["Data"] != "" {
		t.Errorf("/Volumes: %v", m)
	}
	// a network share is never "online only": its files are not placeholders
	t.Cleanup(platform.SetTestDatalessInfo(func(fi os.FileInfo) bool { return fi.Name() == "a.txt" }))
	m, _ = storageOf(t, f, filepath.Join(vr, "Example Share/Team"))
	if m["a.txt"] != storageNetwork {
		t.Errorf("dataless on a share: %v", m)
	}
	// sidebar: volumes carry their locality
	var pl struct {
		Sections []section `json:"sections"`
	}
	f.get("/api/places", nil, &pl)
	got := map[string]string{}
	for _, s := range pl.Sections {
		if s.ID == "volumes" {
			for _, it := range s.Items {
				got[it.Name] = it.Storage
			}
		}
	}
	if got["Example Share"] != storageNetwork || got["Example USB"] != storageExternal || got["Data"] != "" {
		t.Errorf("places volumes: %v", got)
	}
}

func TestStorageVolumeLocalityIsCached(t *testing.T) {
	f := newFixture(t)
	vr := withStorageVolumes(t, f, map[string]string{"Example Share": storageNetwork})
	calls := 0
	volumeLocality = func(p string) string { calls++; return storageNetwork }
	for i := range 20 {
		f.write(filepath.Join("Volumes/Example Share", string(rune('a'+i))+".txt"), "x")
	}
	storageOf(t, f, filepath.Join(vr, "Example Share"))
	storageOf(t, f, filepath.Join(vr, "Example Share"))
	if calls != 1 {
		t.Errorf("statfs per volume: %d calls, want 1", calls)
	}
}

func TestStoragePlacesCloudAndICloudDesktop(t *testing.T) {
	f := newFixture(t)
	f.mkdir("Library/CloudStorage/OneDrive-ExampleOrg")
	icd := f.mkdir("Library/Mobile Documents/com~apple~CloudDocs")
	f.write("Desktop/todo.txt", "x")
	f.write("Downloads/setup.dmg", "x")
	// iCloud Drive holds a link to ~/Desktop while Desktop & Documents sync is on
	if err := os.Symlink(filepath.Join(f.root, "Desktop"), filepath.Join(icd, "Desktop")); err != nil {
		t.Skip(err)
	}
	m, st := storageOf(t, f, filepath.Join(f.root, "Desktop"))
	if m["todo.txt"] != storageSynced || st.Label != "iCloud Drive" {
		t.Errorf("Desktop synced by iCloud: %v %+v", m, st)
	}
	m, _ = storageOf(t, f, filepath.Join(f.root, "Downloads"))
	if m["setup.dmg"] != "" {
		t.Errorf("Downloads: %v", m)
	}
	var pl struct {
		Sections []section `json:"sections"`
	}
	f.get("/api/places", nil, &pl)
	got := map[string]string{}
	for _, s := range pl.Sections {
		for _, it := range s.Items {
			got[s.ID+"/"+it.Name] = it.Storage
		}
	}
	if got["cloud/OneDrive – ExampleOrg"] != storageSynced || got["cloud/iCloud Drive"] != storageSynced {
		t.Errorf("cloud section: %v", got)
	}
	if got["quick/Desktop"] != storageSynced || got["quick/Downloads"] != "" {
		t.Errorf("quick access: %v", got)
	}
}

// Search results, smart/virtual lists and recursive (branch) lists carry it too.
func TestStorageInSearchAndBranch(t *testing.T) {
	f := newFixture(t)
	f.write("Library/CloudStorage/Box-Box/alpha-report.txt", "x")
	f.write("Work/alpha-local.txt", "x")
	var r struct {
		Entries []Entry `json:"entries"`
	}
	f.get("/api/search", url.Values{"path": {f.root}, "q": {"alpha"}, "engine": {"walk"}}, &r)
	got := map[string]string{}
	for _, e := range r.Entries {
		got[e.Name] = e.Storage
	}
	if got["alpha-report.txt"] != storageSynced || got["alpha-local.txt"] != "" {
		t.Errorf("search: %v", got)
	}
	r.Entries = nil
	f.get("/api/list", url.Values{"path": {filepath.Join(f.root, "Library")}, "recursive": {"1"}}, &r)
	if len(r.Entries) != 1 || r.Entries[0].Storage != storageSynced {
		t.Errorf("branch: %+v", r.Entries)
	}
}

// Tree and Net leaves carry it as well (from the stat the walk already did).
func TestStorageInTreeLeaves(t *testing.T) {
	f := bxNew(t)
	f.write("Documents/here.txt", "a")
	f.write("Documents/cloudy.txt", "b")
	t.Cleanup(platform.SetTestDatalessInfo(func(fi os.FileInfo) bool { return fi.Name() == "cloudy.txt" }))
	var d struct{ Files []treeFile }
	if code := f.do("GET", "/api/tree/data", nil, &d); code != 200 {
		t.Fatal(code)
	}
	got := map[string]string{}
	for _, x := range d.Files {
		got[x.Name+"."+x.Ext] = x.Storage
	}
	if got["here.txt"] != "" || got["cloudy.txt"] != storageOnline {
		t.Errorf("tree leaves: %v", got)
	}
}
