package platform

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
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
// fails or times out, the item is renamed into the Trash of its own volume
// instead (also restorable): ~/.Trash for the startup volume, the volume's
// .Trashes/<uid> for another one. It is never copied to another volume
// (adverse-storage#3): that filled the startup disk with items from
// external drives and network shares, with no progress and no cancel, and
// moved items off a share whose "delete immediately" prompt the user had
// cancelled. Without a Trash on the item's volume the item stays and
// Finder's error is returned; Cancel in Finder (AppleScript error -128)
// leaves the item too.
func (d *Darwin) TrashEx(p string) (TrashResult, error) {
	target, err := finderTrash(p)
	if err == nil {
		return TrashResult{Target: target, Restorable: target != "" && pathPresent(target)}, nil
	}
	if finderCancelled(err) {
		return TrashResult{}, fmt.Errorf("Cancelled in Finder: “%s” was not moved to the Trash", filepath.Base(p))
	}
	if _, statErr := os.Lstat(p); statErr != nil {
		return TrashResult{}, err // already gone or unreadable: nothing to fall back on
	}
	trash, ok := volumeTrash(p)
	if !ok {
		if d.Log != nil {
			d.Log.Printf("Finder trash failed for %s: %v; no Trash on its volume, left in place", p, err)
		}
		return TrashResult{}, fmt.Errorf("Finder couldn't move “%s” to the Trash, so it was left where it is (%v)", filepath.Base(p), err)
	}
	if d.Log != nil {
		d.Log.Printf("Finder trash failed for %s: %v; falling back to %s", p, err, trash)
	}
	target, err = renameIntoTrash(p, trash)
	return TrashResult{Target: target, Restorable: err == nil}, err
}

func pathPresent(p string) bool { _, err := os.Lstat(p); return err == nil }

// finderCancelled reports AppleScript error -128 ("User canceled"), e.g.
// Cancel in Finder's "This item will be deleted immediately" prompt.
func finderCancelled(err error) bool {
	return err != nil && strings.Contains(err.Error(), "(-128)")
}

// volumeTrash returns the Trash folder on the volume of p: ~/.Trash when p
// is on the volume of the home folder, else <volume root>/.Trashes/<uid>
// when that volume has a .Trashes folder. ok is false when there is none
// (a network share, a volume Finder deletes from immediately).
func volumeTrash(p string) (string, bool) {
	dev, ok := deviceOf(p)
	if !ok {
		return "", false
	}
	if home, err := os.UserHomeDir(); err == nil {
		if hd, ok := deviceOf(home); ok && hd == dev {
			return filepath.Join(home, ".Trash"), true
		}
	}
	root := filepath.Dir(p)
	for {
		parent := filepath.Dir(root)
		if pd, ok := deviceOf(parent); parent == root || !ok || pd != dev {
			break
		}
		root = parent
	}
	trashes := filepath.Join(root, ".Trashes")
	if fi, err := os.Lstat(trashes); err != nil || !fi.IsDir() {
		return "", false
	}
	return filepath.Join(trashes, strconv.Itoa(os.Getuid())), true
}

// deviceOf returns the device (volume) id of p without following a link.
func deviceOf(p string) (uint64, bool) {
	fi, err := os.Lstat(p)
	if err != nil {
		return 0, false
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return uint64(st.Dev), true
}

// renameIntoTrash renames p into trashDir (on the same volume) under a free
// name. It never copies: a rename that crosses volumes fails.
func renameIntoTrash(p, trashDir string) (string, error) {
	if err := os.MkdirAll(trashDir, 0o700); err != nil {
		return "", err
	}
	for i := 0; i < 100; i++ {
		target := UniquePath(trashDir, filepath.Base(p), isDir(p))
		err := RenameNoReplace(p, target)
		if err == nil {
			return target, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	}
	return "", fmt.Errorf("No free name in the Trash for “%s”", filepath.Base(p))
}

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
