//go:build !darwin

package fsapi

import "os"

// statFlags: BSD file flags (SF_DATALESS) exist only on macOS.
func statFlags(fi os.FileInfo) uint32 { return 0 }
