package fsapi

import (
	"os"
	"testing"
)

// TestMain keeps tests away from the user's real settings: on macOS the
// settings service would otherwise read and write the defaults domain
// cz.strom.app of the person running the tests.
func TestMain(m *testing.M) {
	settingsUseDefaultsStore = false
	finderUseSystem = false
	os.Setenv("STROM_OLLAMA_LAUNCH", "off") // never start the developer's Ollama
	os.Exit(m.Run())
}
