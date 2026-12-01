//go:build !darwin && !linux

package fsapi

import "os"

// usageStat falls back to the logical size (no block counts, no device
// information: volume boundaries can't be detected).
func usageStat(fi os.FileInfo) (alloc int64, dev, ino, nlink uint64, ok bool) {
	return fi.Size(), 0, 0, 1, false
}
