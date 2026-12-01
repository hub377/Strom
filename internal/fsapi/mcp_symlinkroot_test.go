package fsapi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// On macOS temporary (and some user) folders live behind a symlink
// (/var → /private/var). Privacy levels are stored under the path as the user
// configured it; a symlink-resolved form of the same path must get the same level.
func TestMCPVisibleThroughSymlinkedRoot(t *testing.T) {
	base := t.TempDir()
	real := filepath.Join(base, "private", "home")
	os.MkdirAll(filepath.Join(real, "Documents", "proj"), 0o755)
	os.WriteFile(filepath.Join(real, "Documents", "proj", "contract.txt"), []byte("x"), 0o644)
	link := filepath.Join(base, "home")
	if err := os.Symlink(real, link); err != nil {
		t.Skip("symlinks not supported:", err)
	}
	docs := filepath.Join(link, "Documents")
	pol := MCPPolicy{
		Roots: []string{docs},
		Level: func(p string) string {
			if p == docs || strings.HasPrefix(p, docs+"/") {
				return PrivacyCloud
			}
			return PrivacyLocal
		},
	}
	s := newMCPScope(pol)
	// the temp dir itself may sit behind a symlink (macOS: /var → /private/var)
	resolvedContract, err := filepath.EvalSymlinks(filepath.Join(real, "Documents", "proj", "contract.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{
		docs,
		filepath.Join(docs, "proj", "contract.txt"),
		filepath.Join(docs, "proj", "not-yet-there.txt"),
		resolvedContract, // fully resolved form
	} {
		if !s.visible(p) {
			t.Errorf("visible(%s) = false, want true", p)
		}
	}
	if s.visible(filepath.Join(base, "other.txt")) {
		t.Error("a file outside the root must stay hidden")
	}
}
