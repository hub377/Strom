//go:build !linux

package fsapi

import "testing"

// bindMount: no bind mounts outside Linux (macOS volumes that ignore case
// give the second spelling by themselves).
func bindMount(t *testing.T, dir, alt string) bool { return false }
