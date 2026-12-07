//go:build !darwin && !linux

package fsapi

// volumeFree is unknown here: only the size limit applies.
func volumeFree(dir string) (int64, bool) { return 0, false }
