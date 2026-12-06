//go:build !darwin

package platform

import "os"

// StatFlags returns the BSD st_flags of fi. Only macOS has them (and
// dataless placeholders), so it is 0 here.
func StatFlags(fi os.FileInfo) uint32 { return 0 }
