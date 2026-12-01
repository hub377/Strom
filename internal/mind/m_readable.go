package mind

import (
	"os"

	"strom/internal/platform"
)

// mDatalessHook lets tests pretend that a file is a cloud-only placeholder.
var mDatalessHook func(path string, fi os.FileInfo) bool

// mReadable reports whether the content of the file at path may be read in
// the background: the shared read gate (platform.Readable, AD-6) plus the
// test hook. reason is a short human-readable cause when it may not.
func mReadable(path string, fi os.FileInfo) (ok bool, reason string) {
	if fi == nil {
		return false, "cannot be read"
	}
	if mDatalessHook != nil && mDatalessHook(path, fi) {
		return false, "is in the cloud and not downloaded"
	}
	if ok, why := platform.Readable(path, fi); !ok {
		return false, "is " + why
	}
	return true, ""
}
