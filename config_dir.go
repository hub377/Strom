package main

import (
	"os"
	"path/filepath"

	"strom/internal/fsapi"
)

// privateConfigDir returns $STROM_CONFIG (made absolute), or "" when it is
// not set. When it is set, the engine keeps everything in that folder however
// it is started (--test, --shell from Strom.app, a browser window, headless):
// app data, instance.json, caches, logs and settings (as a JSON file, never
// the user-defaults domain). Such an engine also stays off the stable ports,
// so it never takes the port (and with it the page storage) of the owner's
// own Strom, and it never hands a path to the installed Strom.app. This is
// what lets the Mac check run the app on a private configuration.
func privateConfigDir() string {
	d := os.Getenv("STROM_CONFIG")
	if d == "" {
		return ""
	}
	if abs, err := filepath.Abs(d); err == nil {
		return abs
	}
	return d
}

// resolveConfigDir is the engine's app-data folder: $STROM_CONFIG when set,
// a private temp folder in --test mode, else the per-user folder.
func resolveConfigDir(testMode bool) (string, error) {
	if d := privateConfigDir(); d != "" {
		return d, nil
	}
	if testMode {
		return os.MkdirTemp("", "strom-config-")
	}
	return fsapi.DefaultConfigDir(), nil
}
