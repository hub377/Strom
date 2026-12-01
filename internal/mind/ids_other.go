//go:build !unix

package mind

import "os"

// fileKey returns the path-based node id (no inode on this OS).
func fileKey(path string, fi os.FileInfo) string {
	if fi != nil && fi.IsDir() && !isPackageName(path) {
		return "d:p:" + path
	}
	return "f:p:" + path
}
