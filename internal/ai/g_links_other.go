//go:build !unix

package ai

import "os"

// linkInfo: hard links are not looked at on this platform.
func linkInfo(os.FileInfo) (nlink, dev uint64, ok bool) { return 0, 0, false }

// fileKeyOf: identities are not kept as numbers on this platform.
func fileKeyOf(os.FileInfo) (fileKey, bool) { return fileKey{}, false }
