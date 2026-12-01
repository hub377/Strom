package mind

// The index survives a change of its format (owner decision, 2026-11-28: "keep
// the scanning there and not deleted in some secured safe local way, no
// internet"). When the stored index is older than this build understands, it
// is converted in place; when it is newer or unreadable, it cannot be used.
// In every one of these cases a copy of what was on disk is kept beside it
// (same 0700 folder, file 0600) before anything overwrites it, and the copy of
// a converted index is removed only after the new one has been written and
// read back. Nothing here talks to the network.

import (
	"fmt"
	"io"
	"os"
	"sync"
)

// passageMigrations[n] converts an index of format n to format n+1.
var passageMigrations = map[int]func(*passageIndexDisk) error{}

// snapshotMigrations[n] converts a graph snapshot of format n to n+1.
var snapshotMigrations = map[int]func(*snapshot) error{}

// keepCopy copies path to path.<tag> unless that copy already exists.
func keepCopy(path, tag string) (string, error) {
	dst := path + "." + tag
	if _, err := os.Lstat(dst); err == nil {
		return dst, nil
	}
	src, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer src.Close()
	out, err := os.OpenFile(dst+".tmp", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	if _, err = io.Copy(out, src); err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(dst + ".tmp")
		return "", err
	}
	return dst, os.Rename(dst+".tmp", dst)
}

// migratePassageIndex brings d up to passageStoreVersion step by step.
func migratePassageIndex(d *passageIndexDisk) error {
	for d.Version < passageStoreVersion {
		step := passageMigrations[d.Version]
		if step == nil {
			return fmt.Errorf("no conversion from index format %d", d.Version)
		}
		if err := step(d); err != nil {
			return err
		}
		d.Version++
	}
	return nil
}

func migrateSnapshot(s *snapshot) error {
	for s.Version < snapshotVersion {
		step := snapshotMigrations[s.Version]
		if step == nil {
			return fmt.Errorf("no conversion from snapshot format %d", s.Version)
		}
		if err := step(s); err != nil {
			return err
		}
		s.Version++
	}
	return nil
}

// Copies of converted files that wait for the new file to be proven.
var (
	pendingMu     sync.Mutex
	pendingCopies = map[string]string{} // live path -> copy
)

func copyPending(live, copy string) {
	pendingMu.Lock()
	pendingCopies[live] = copy
	pendingMu.Unlock()
}

// dropCopyIf removes the kept copy of live once check says the new file is good.
func dropCopyIf(live string, check func() bool) {
	pendingMu.Lock()
	c := pendingCopies[live]
	pendingMu.Unlock()
	if c == "" || !check() {
		return
	}
	if os.Remove(c) == nil {
		pendingMu.Lock()
		delete(pendingCopies, live)
		pendingMu.Unlock()
		logf("mind: converted index proven, copy %s removed", c)
	}
}
