// Package appdirs resolves Strom's per-user locations the way a Mac app
// does (DESIGN §12.1):
//
//	app data     ~/Library/Application Support/Strom/   (dir 0700, files 0600)
//	caches       ~/Library/Caches/cz.strom.app/         (purgeable)
//	logs         ~/Library/Logs/Strom/strom.log
//	preferences  user-defaults domain cz.strom.app
//
// On Linux the XDG equivalents are used; in --test mode everything lives
// under $STROM_CONFIG.
package appdirs

import (
	"os"
	"path/filepath"
	"runtime"
)

// BundleID is the app's bundle identifier and user-defaults domain.
const BundleID = "cz.strom.app"

// Dirs are the resolved per-user locations.
type Dirs struct {
	AppSupport  string `json:"appSupport"`
	Caches      string `json:"caches"`
	Logs        string `json:"logs"`
	PrefsDomain string `json:"preferencesDomain"`
}

// Thumbs is the thumbnail cache folder.
func (d Dirs) Thumbs() string { return filepath.Join(d.Caches, "thumbs") }

// LogFile is the main log file.
func (d Dirs) LogFile() string { return filepath.Join(d.Logs, "strom.log") }

// Resolve computes the locations for goos and home. getenv supplies XDG
// variables (os.Getenv in production). When testConfig is non-empty
// (--test mode) every location is placed under it.
func Resolve(goos, home string, getenv func(string) string, testConfig string) Dirs {
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	if testConfig != "" {
		return Dirs{
			AppSupport:  testConfig,
			Caches:      filepath.Join(testConfig, "Caches"),
			Logs:        filepath.Join(testConfig, "Logs"),
			PrefsDomain: BundleID,
		}
	}
	if goos == "darwin" {
		lib := filepath.Join(home, "Library")
		return Dirs{
			AppSupport:  filepath.Join(lib, "Application Support", "Strom"),
			Caches:      filepath.Join(lib, "Caches", BundleID),
			Logs:        filepath.Join(lib, "Logs", "Strom"),
			PrefsDomain: BundleID,
		}
	}
	xdg := func(key, def string) string {
		if v := getenv(key); filepath.IsAbs(v) {
			return v
		}
		return filepath.Join(home, def)
	}
	return Dirs{
		AppSupport:  filepath.Join(xdg("XDG_CONFIG_HOME", ".config"), "Strom"),
		Caches:      filepath.Join(xdg("XDG_CACHE_HOME", ".cache"), "strom"),
		Logs:        filepath.Join(xdg("XDG_STATE_HOME", filepath.Join(".local", "state")), "strom"),
		PrefsDomain: BundleID,
	}
}

// Default resolves the locations for the running OS. testConfig as in
// Resolve.
func Default(testConfig string) Dirs {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		home = filepath.Join(os.TempDir(), "strom-home")
	}
	return Resolve(runtime.GOOS, home, os.Getenv, testConfig)
}

// EnsurePrivateDir creates dir (and parents) and makes dir itself 0700.
func EnsurePrivateDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.Chmod(dir, 0o700)
}

// SecureAppSupport makes the app-data folder 0700 and every regular file
// directly inside it 0600 (pins.json, instance.json, settings, …).
// Subfolders (actions/) are left alone except for dropping group/other
// write permission.
func SecureAppSupport(dir string) error {
	if err := EnsurePrivateDir(dir); err != nil {
		return err
	}
	des, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, de := range des {
		p := filepath.Join(dir, de.Name())
		fi, err := os.Lstat(p)
		if err != nil {
			continue
		}
		switch {
		case fi.Mode().IsRegular() && fi.Mode().Perm() != 0o600:
			os.Chmod(p, 0o600)
		case fi.IsDir() && fi.Mode().Perm()&0o022 != 0:
			os.Chmod(p, fi.Mode().Perm()&^0o022)
		}
	}
	return nil
}

// WriteFileAtomic writes data to p via a temp file + rename with mode 0600,
// creating the parent folder (0700) if needed.
func WriteFileAtomic(p string, data []byte) error {
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(name, 0o600)
	}
	if err == nil {
		err = os.Rename(name, p)
	}
	if err != nil {
		os.Remove(name)
	}
	return err
}
