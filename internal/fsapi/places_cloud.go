package fsapi

// Sidebar section "Cloud" (DESIGN §11.2): iCloud Drive and every cloud
// storage provider macOS keeps in ~/Library/CloudStorage (File Provider
// apps: OneDrive and synced SharePoint libraries, Google Drive, Dropbox,
// Box, …), like the iCloud and Locations sections of Finder's sidebar.
//
// Only the CloudStorage folder itself is read (ReadDir) and each entry is
// Lstat'ed (Stat'ed through a symlink): no provider folder is listed, so
// nothing is downloaded and no provider is woken. The whole listing runs
// with the volume-probe deadline: a stalled provider must not stall the
// sidebar (then the section shows only iCloud Drive until the next refresh).

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"strom/internal/platform"
)

// cloudStorageDir is ~/Library/CloudStorage for home.
func cloudStorageDir(home string) string {
	return filepath.Join(home, "Library", "CloudStorage")
}

// iCloudDriveDir is the iCloud Drive folder for home.
func iCloudDriveDir(home string) string {
	return filepath.Join(home, "Library", "Mobile Documents", "com~apple~CloudDocs")
}

// isCloudStorageRoot reports whether d is a ~/Library/CloudStorage folder
// (the watcher treats it like /Volumes: entries added or removed only).
func isCloudStorageRoot(d string) bool {
	d = filepath.Clean(d)
	return filepath.Base(d) == "CloudStorage" && filepath.Base(filepath.Dir(d)) == "Library"
}

// listCloud returns the Cloud section: iCloud Drive (when it exists), then
// the providers in ~/Library/CloudStorage sorted by display name.
func listCloud(ctx context.Context, home string) []place {
	out := []place{}
	v, err := runBounded(ctx, platform.ExecTimeout("volume-probe"), func() ([]place, error) {
		var r []place
		if fi, err := os.Stat(iCloudDriveDir(home)); err == nil && fi.IsDir() {
			r = append(r, place{Name: "iCloud Drive", Path: iCloudDriveDir(home), Icon: "icloud"})
		}
		return append(r, listCloudStorage(cloudStorageDir(home))...), nil
	})
	if err != nil {
		return out
	}
	return append(out, v...)
}

// listCloudStorage lists the provider folders directly in dir: hidden
// entries, files and symlinks that lead outside dir (or nowhere) are left
// out.
func listCloudStorage(dir string) []place {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil
	}
	var out []place
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		p := filepath.Join(dir, name)
		if e.Type()&os.ModeSymlink != 0 {
			t, err := filepath.EvalSymlinks(p)
			if err != nil || !strings.HasPrefix(t, realDir+string(filepath.Separator)) {
				continue
			}
			if fi, err := os.Stat(t); err != nil || !fi.IsDir() {
				continue
			}
		} else if !e.IsDir() {
			continue
		}
		out = append(out, place{Name: cloudDisplayName(name), Path: p, Icon: "cloud"})
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if a != b {
			return a < b
		}
		return out[i].Path < out[j].Path
	})
	return out
}

// cloudDisplayName turns a CloudStorage folder name into a readable label:
// "OneDrive-ExampleOrg" → "OneDrive – ExampleOrg",
// "OneDrive-SharedLibraries-ExampleOrg" → "SharePoint – ExampleOrg",
// "GoogleDrive-alice@example.com" → "Google Drive – alice@example.com",
// "Box-Box" → "Box"; anything else shows its first '-' as " – ".
func cloudDisplayName(name string) string {
	const dash = " – "
	prov, acct, ok := strings.Cut(name, "-")
	if !ok || prov == "" || acct == "" {
		return name
	}
	switch prov {
	case "OneDrive":
		if rest, ok := strings.CutPrefix(acct, "SharedLibraries-"); ok && rest != "" {
			return "SharePoint" + dash + rest
		}
	case "GoogleDrive":
		prov = "Google Drive"
	}
	if acct == prov { // "Box-Box"
		return prov
	}
	return prov + dash + acct
}
