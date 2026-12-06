package mind

// Strom Mind's index is excluded from Time Machine (AD-8, WP O): it is
// derived from the user's files, can be rebuilt from them, and holds their
// text, so a backup would only keep a second copy of what Strom Mind read,
// beyond the reach of "Forget this folder" and "Delete Strom Mind data".
//
// The exclusion is the one `tmutil addexclusion` sets (a sticky exclusion):
// the extended attribute com.apple.metadata:com_apple_backup_excludeItem
// with the binary property list of the string "com.apple.backupd". It is set
// directly, without running tmutil. An attribute belongs to one file, and the
// index files are replaced on every save (written to a temporary file and
// renamed), so excludeDerived runs after every save and when a file is
// created; the passages and chats folders are excluded as folders, which
// covers everything inside them. The owner's settings in the same folder
// (privacy levels, model settings, the folder choice) stay in the backup.
//
// Only on macOS: elsewhere excludeFromBackup does nothing.

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"

	"strom/internal/platform"
)

// TimeMachineExcludeXattr is the attribute that excludes an item from Time
// Machine backups.
const TimeMachineExcludeXattr = "com.apple.metadata:com_apple_backup_excludeItem"

// timeMachineExcludeValue is bplist00 of the string "com.apple.backupd",
// byte for byte what tmutil writes.
var timeMachineExcludeValue = []byte("bplist00" + "_\x10\x11com.apple.backupd" + "\x08" +
	"\x00\x00\x00\x00\x00\x00\x01\x01" + // trailer: unused, offset size 1, ref size 1
	"\x00\x00\x00\x00\x00\x00\x00\x01" + // one object
	"\x00\x00\x00\x00\x00\x00\x00\x00" + // top object 0
	"\x00\x00\x00\x00\x00\x00\x00\x1c") // offset table at 28

// backupExclusion switches the attribute on (macOS; tests turn it on
// elsewhere to check where it is set).
var backupExclusion = runtime.GOOS == "darwin"

// derivedItems are the items of ConfigDir/mind that hold the index or what
// was derived from the files (relative names; folders cover their contents).
var derivedItems = []string{"graph.json.gz", "vectors.bin", "events.log", "events.log.1", "learn.json",
	"ai-log.jsonl", "ai-log.jsonl.1", "passages", "chats"}

// excludeFromBackup marks path as excluded from Time Machine. Best effort:
// a file system without extended attributes simply keeps it in the backup.
func excludeFromBackup(path string) {
	if !backupExclusion {
		return
	}
	if cur, err := platform.GetXattr(path, TimeMachineExcludeXattr); err == nil && bytes.Equal(cur, timeMachineExcludeValue) {
		return
	}
	if err := platform.SetXattr(path, TimeMachineExcludeXattr, timeMachineExcludeValue); err != nil && !os.IsNotExist(err) {
		logf("mind: could not exclude %s from Time Machine: %v", filepath.Base(path), err)
	}
}

// excludeDerived marks every derived item that exists, and kept copies of
// older index formats, as excluded from Time Machine.
func (m *Mind) excludeDerived() {
	if !backupExclusion {
		return
	}
	for _, n := range derivedItems {
		p := filepath.Join(m.dir, n)
		if _, err := os.Lstat(p); err == nil {
			excludeFromBackup(p)
		}
	}
	for _, pat := range []string{"graph.json.gz.*", "learn.json.*"} { // kept and quarantined copies
		copies, _ := filepath.Glob(filepath.Join(m.dir, pat))
		for _, c := range copies {
			excludeFromBackup(c)
		}
	}
}
