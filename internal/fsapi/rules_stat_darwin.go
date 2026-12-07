//go:build darwin

package fsapi

import (
	"os"
	"syscall"
	"time"
)

// ruleDateAdded approximates Finder's "Date Added" (DESIGN §16.4) with the
// file's birth time (st_birthtimespec): stdlib only, so no
// kMDItemDateAdded/ATTR_CMN_ADDEDTIME. Items moved into a folder keep
// their old birth time; the rules engine therefore also treats any item
// that appears while Strom runs as new (per-rule baseline of names).
func ruleDateAdded(fi os.FileInfo) time.Time {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok && st.Birthtimespec.Sec > 0 {
		return time.Unix(st.Birthtimespec.Sec, st.Birthtimespec.Nsec)
	}
	return fi.ModTime()
}

// ruleChangeTime is the status change time (st_ctimespec): set when the item
// is written, renamed or moved into a folder, copied (a new file) or gets
// new attributes, and no program can set it back.
func ruleChangeTime(fi os.FileInfo) time.Time {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok && st.Ctimespec.Sec > 0 {
		return time.Unix(st.Ctimespec.Sec, st.Ctimespec.Nsec)
	}
	return fi.ModTime()
}
