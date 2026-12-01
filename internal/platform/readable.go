package platform

import (
	"os"
	"sync/atomic"
)

// Reasons returned by Readable. They are shown to the user in the index
// status, so they stay plain English.
const (
	ReasonNotRegular = "not a regular file"
	ReasonInCloud    = "in the cloud - not downloaded"
)

// sfDataless is SF_DATALESS from <sys/stat.h> (macOS).
const sfDataless = 0x40000000

// testDataless simulates cloud-only placeholders on systems that have none.
// It is called with the path; nil means none.
var testDataless atomic.Pointer[func(path string) bool]

// SetTestDataless installs a hook that marks paths as cloud-only (tests).
// Pass nil to remove it. It returns a function that restores the previous hook.
func SetTestDataless(f func(path string) bool) (restore func()) {
	prev := testDataless.Load()
	if f == nil {
		testDataless.Store(nil)
	} else {
		testDataless.Store(&f)
	}
	return func() { testDataless.Store(prev) }
}

// Readable is the one gate for reading file content in the background.
// fi must come from os.Stat/os.Lstat of path (or a directory entry). It
// reports false with a reason for anything that is not a regular file
// (FIFO, device, socket, directory) and for cloud-only placeholders, whose
// content would have to be downloaded first. It never opens the file.
func Readable(path string, fi os.FileInfo) (ok bool, reason string) {
	if fi == nil || !fi.Mode().IsRegular() {
		return false, ReasonNotRegular
	}
	if h := testDataless.Load(); h != nil && (*h)(path) {
		return false, ReasonInCloud
	}
	if isDatalessInfo(fi) {
		return false, ReasonInCloud
	}
	return true, ""
}
