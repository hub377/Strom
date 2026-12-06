package fsapi

import (
	"os"
	"syscall"
	"testing"
)

// bindMount mounts dir at alt (a new folder) so both names open one folder
// without a symlink. It needs root; false when the mount is refused.
func bindMount(t *testing.T, dir, alt string) bool {
	t.Helper()
	if err := os.Mkdir(alt, 0o755); err != nil {
		return false
	}
	if err := syscall.Mount(dir, alt, "", syscall.MS_BIND, ""); err != nil {
		os.Remove(alt)
		return false
	}
	t.Cleanup(func() {
		if err := syscall.Unmount(alt, syscall.MNT_DETACH); err != nil {
			t.Errorf("unmount %s: %v", alt, err)
			return
		}
		os.Remove(alt)
	})
	return true
}
