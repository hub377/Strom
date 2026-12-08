package mind

// The index survives a change of its format (owner decision, 2026-11-28: "keep
// the scanning there and not deleted in some secured safe local way, no
// internet"). When the stored index is older than this build understands, it
// is converted in place; when it is unreadable, it cannot be used and is
// rebuilt; when it is newer, it is reported and never overwritten (AD-3).
// In each of these cases but a newer passage index (never written to, and
// deleted by Off or Forget when it holds their files: see purgeNewerLocked)
// a copy of what was on disk is kept beside it (same 0700 folder, file 0600)
// before anything could overwrite it, and the
// copy of a converted index is removed only after the new one has been
// written and read back. Nothing here talks to the network.

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"strom/internal/store"
)

// passageMigrations[n] converts an index of format n to format n+1.
var passageMigrations = map[int]func(*passageIndexDisk) error{1: passageIndex1to2}

// passageIndex1to2: format 2 (1.3.0, E4) indexes word keys ("~rechnung")
// and each passage's language beside the words. The word index of format 1
// has neither, so it is dropped here and built again from the stored
// passages when the index is loaded (no file is read again); file list,
// failures, vectors and on-demand roots are kept as they are.
func passageIndex1to2(d *passageIndexDisk) error {
	d.BM = nil
	return nil
}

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
	err = store.WriteStreamAtomic(dst, 0o600, func(w io.Writer) error {
		_, err := io.Copy(w, src)
		return err
	})
	if err != nil {
		return "", err
	}
	return dst, nil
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

// dropKeptCopies removes the copies keepCopy set aside beside path (an
// unreadable index, one of a newer or an older format). Off and Forget call
// it: those copies still hold the names and text of the purged files.
func dropKeptCopies(path string) {
	des, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		return
	}
	pre := filepath.Base(path) + "."
	for _, de := range des {
		tag, ok := strings.CutPrefix(de.Name(), pre)
		if !ok {
			continue
		}
		if v, isV := strings.CutPrefix(tag, "v"); (isV && v != "" && strings.Trim(v, "0123456789") == "") ||
			strings.HasPrefix(tag, "unreadable-") {
			if err := os.Remove(filepath.Join(filepath.Dir(path), de.Name())); err != nil && !os.IsNotExist(err) {
				logf("mind: kept copy: %v", err)
			}
		}
	}
}
