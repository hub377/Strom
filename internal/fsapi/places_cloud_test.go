package fsapi

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestCloudDisplayName(t *testing.T) {
	for in, want := range map[string]string{
		"OneDrive-ExampleOrg":                 "OneDrive – ExampleOrg",
		"OneDrive-Personal":                   "OneDrive – Personal",
		"OneDrive-SharedLibraries-ExampleOrg": "SharePoint – ExampleOrg",
		"OneDrive-SharedLibraries-":           "OneDrive – SharedLibraries-",
		"GoogleDrive-alice@example.com":       "Google Drive – alice@example.com",
		"Dropbox":                             "Dropbox",
		"Box-Box":                             "Box",
		"Box-ExampleOrg":                      "Box – ExampleOrg",
		"ExampleCloud-alice-work":             "ExampleCloud – alice-work",
		"ExampleCloud-":                       "ExampleCloud-",
		"-ExampleCloud":                       "-ExampleCloud",
	} {
		if got := cloudDisplayName(in); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}

func TestListCloudStorage(t *testing.T) {
	home := t.TempDir()
	cs := cloudStorageDir(home)
	for _, d := range []string{"OneDrive-ExampleOrg", "OneDrive-SharedLibraries-ExampleOrg", "GoogleDrive-alice@example.com",
		"Dropbox", "Box-Box", ".Trash", ".hidden-provider"} {
		if err := os.MkdirAll(filepath.Join(cs, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(cs, "Icon\r"), nil, 0o644)    // a file: left out
	os.WriteFile(filepath.Join(cs, ".DS_Store"), nil, 0o644) // hidden file
	outside := t.TempDir()
	os.Symlink(outside, filepath.Join(cs, "Elsewhere"))                     // leads outside: left out
	os.Symlink(filepath.Join(cs, "missing"), filepath.Join(cs, "Dangling")) // leads nowhere
	os.Symlink(filepath.Join(cs, "Dropbox"), filepath.Join(cs, "Dropbox-Alias"))
	got := listCloudStorage(cs)
	want := []string{"Box", "Dropbox", "Dropbox – Alias", "Google Drive – alice@example.com", "OneDrive – ExampleOrg", "SharePoint – ExampleOrg"}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i, p := range got {
		if p.Name != want[i] || p.Icon != "cloud" || filepath.Dir(p.Path) != cs {
			t.Errorf("%d: %+v, want %q", i, p, want[i])
		}
	}
	if got[0].Path != filepath.Join(cs, "Box-Box") {
		t.Errorf("path %q", got[0].Path)
	}
	if listCloudStorage(filepath.Join(home, "nope")) != nil {
		t.Error("missing CloudStorage listed something")
	}
}

func TestListCloudICloudFirst(t *testing.T) {
	home := t.TempDir()
	if got := listCloud(context.Background(), home); got == nil || len(got) != 0 {
		t.Fatalf("empty home: %+v", got)
	}
	os.MkdirAll(iCloudDriveDir(home), 0o755)
	os.MkdirAll(filepath.Join(cloudStorageDir(home), "Box-Box"), 0o755)
	got := listCloud(context.Background(), home)
	if len(got) != 2 || got[0].Name != "iCloud Drive" || got[0].Icon != "icloud" || got[0].Path != iCloudDriveDir(home) || got[1].Name != "Box" {
		t.Errorf("cloud %+v", got)
	}
}

func TestIsCloudStorageRoot(t *testing.T) {
	if !isCloudStorageRoot("/Users/alice/Library/CloudStorage") || !isCloudStorageRoot("/Users/alice/Library/CloudStorage/") {
		t.Error("root not recognised")
	}
	if isCloudStorageRoot("/Users/alice/Library/CloudStorage/Dropbox") || isCloudStorageRoot("/Users/alice/CloudStorage") {
		t.Error("non-root recognised")
	}
}

func TestPlacesCloudSection(t *testing.T) {
	f := newFixture(t)
	f.mkdir("Library/Mobile Documents/com~apple~CloudDocs")
	f.mkdir("Library/CloudStorage/OneDrive-ExampleOrg")
	f.mkdir("Library/CloudStorage/Dropbox")
	f.write("Library/CloudStorage/notes.txt", "x")
	var r struct {
		Sections []section `json:"sections"`
	}
	f.get("/api/places", nil, &r)
	if len(r.Sections) != 4 || r.Sections[1].ID != "cloud" || r.Sections[1].Title != "Cloud" {
		t.Fatalf("sections %+v", r.Sections)
	}
	c := r.Sections[1].Items
	if len(c) != 3 || c[0].Name != "iCloud Drive" || c[1].Name != "Dropbox" || c[2].Name != "OneDrive – ExampleOrg" {
		t.Errorf("cloud %+v", c)
	}
	for _, q := range r.Sections[0].Items {
		if q.Name == "iCloud Drive" {
			t.Error("iCloud Drive still in Quick access")
		}
	}
}
