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

// SFDataless is SF_DATALESS from <sys/stat.h> (macOS): the file is a
// cloud-only placeholder whose content the File Provider downloads when it
// is read.
const SFDataless = 0x40000000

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

// testDatalessInfo simulates cloud-only placeholders by file info (tests).
var testDatalessInfo atomic.Pointer[func(fi os.FileInfo) bool]

// SetTestDatalessInfo installs a hook that marks file infos as cloud-only
// (tests that only have the os.FileInfo, e.g. by name). Pass nil to remove
// it. It returns a function that restores the previous hook.
func SetTestDatalessInfo(f func(fi os.FileInfo) bool) (restore func()) {
	prev := testDatalessInfo.Load()
	if f == nil {
		testDatalessInfo.Store(nil)
	} else {
		testDatalessInfo.Store(&f)
	}
	return func() { testDatalessInfo.Store(prev) }
}

// IsDataless reports whether fi describes a cloud-only (dataless)
// placeholder. fi must come from lstat/stat (or a directory entry), which
// never downloads; IsDataless never opens the file. It is the one dataless
// check of the engine: fsapi (badges, previews, tools, rules) and Readable
// both use it.
func IsDataless(fi os.FileInfo) bool {
	if fi == nil {
		return false
	}
	if h := testDatalessInfo.Load(); h != nil && (*h)(fi) {
		return true
	}
	return StatFlags(fi)&SFDataless != 0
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
	if IsDataless(fi) {
		return false, ReasonInCloud
	}
	return true, ""
}
