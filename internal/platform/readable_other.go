//go:build !darwin

package platform

import "os"

// Only macOS has dataless placeholders.
func isDatalessInfo(fi os.FileInfo) bool { return false }
