package platform

import (
	"log"
	"os"
	"path/filepath"
)

// Darwin is the macOS implementation.
type Darwin struct {
	Log *log.Logger
}

func (d *Darwin) Open(p string) error     { return run("open", p) }
func (d *Darwin) Reveal(p string) error   { return run("open", "-R", p) }
func (d *Darwin) Terminal(p string) error { return run("open", "-a", "Terminal", p) }

// Trash asks Finder to delete the item (which enables "Put Back"); if that
// fails it falls back to renaming into ~/.Trash.
func (d *Darwin) Trash(p string) (string, error) {
	r, err := d.TrashEx(p)
	return r.Target, err
}

// TrashEx implements TrashReporter. Finder's `delete` returns the trashed
// item (its POSIX path is read from the result), so the item is journalled
// with its Trash location and Strom can put it back (A-03). The Finder's own
// "Put Back" memory is kept too, because Finder did the move. If Finder
// fails or times out, the item is renamed into ~/.Trash instead (also
// restorable).
func (d *Darwin) TrashEx(p string) (TrashResult, error) {
	target, err := finderTrash(p)
	if err == nil {
		return TrashResult{Target: target, Restorable: target != "" && pathPresent(target)}, nil
	}
	if d.Log != nil {
		d.Log.Printf("Finder trash failed for %s: %v; falling back to ~/.Trash", p, err)
	}
	if _, statErr := os.Lstat(p); statErr != nil {
		return TrashResult{}, err // already gone or unreadable: nothing to fall back on
	}
	home, herr := os.UserHomeDir()
	if herr != nil {
		return TrashResult{}, herr
	}
	target, err = trashByRename(p, filepath.Join(home, ".Trash"))
	return TrashResult{Target: target, Restorable: err == nil}, err
}

func pathPresent(p string) bool { _, err := os.Lstat(p); return err == nil }

// darwinBrowsers are tried in order for the chromeless --app window.
var darwinBrowsers = []string{"Google Chrome", "Microsoft Edge", "Brave Browser", "Chromium"}

func launchDarwin(url string, logger *log.Logger) error {
	home, _ := os.UserHomeDir()
	profile := filepath.Join(home, "Library", "Application Support", "Strom", "browser")
	for _, name := range darwinBrowsers {
		if !appExists(name, home) {
			continue
		}
		os.MkdirAll(profile, 0o700)
		args := append([]string{"-na", name, "--args",
			"--app=" + url,
			"--user-data-dir=" + profile,
			"--window-size=1280,800"}, ChromeQuietFlags...)
		err := run("open", args...)
		if err == nil {
			return nil
		}
		logger.Printf("launching %s failed: %v", name, err)
	}
	return run("open", url)
}

func appExists(name, home string) bool {
	for _, dir := range []string{"/Applications", filepath.Join(home, "Applications")} {
		if fi, err := os.Stat(filepath.Join(dir, name+".app")); err == nil && fi.IsDir() {
			return true
		}
	}
	return false
}
