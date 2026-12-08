package mind

import (
	"os"
	"path/filepath"
	"testing"
)

// An index of an older format is converted, a copy is kept until the new
// index has been written and read back, and nothing is lost on the way.
func TestIndexSurvivesFormatChange(t *testing.T) {
	dir := t.TempDir()
	ps := newPassageStore(dir)
	old := passageIndexDisk{Version: passageStoreVersion - 1, Files: map[string]*PassageFileMeta{"/a/b.txt": {}}}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeGobGz(ps.indexPath(), &old); err != nil {
		t.Fatal(err)
	}
	prev := passageMigrations[passageStoreVersion-1]
	passageMigrations[passageStoreVersion-1] = func(d *passageIndexDisk) error { return nil }
	defer func() { passageMigrations[passageStoreVersion-1] = prev }()

	ps.mu.Lock()
	ps.ensureLocked()
	ps.mu.Unlock()
	copies, _ := filepath.Glob(ps.indexPath() + ".v*")
	if len(copies) != 1 {
		t.Fatalf("no copy kept before converting: %v", copies)
	}
	if st, _ := os.Stat(copies[0]); st == nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("copy is not private")
	}
	if err := ps.save(true); err != nil {
		t.Fatal(err)
	}
	var back passageIndexDisk
	if err := readGobGz(ps.indexPath(), &back); err != nil || back.Version != passageStoreVersion {
		t.Fatalf("new index not good: %v %+v", err, back.Version)
	}
	if copies, _ = filepath.Glob(ps.indexPath() + ".v*"); len(copies) != 0 {
		t.Fatalf("copy not removed after the new index was proven: %v", copies)
	}
}

// With no conversion for the old format, and for an unreadable index, the
// file on disk is copied before a rescan can write over it.
func TestIndexCopyKeptWhenItCannotBeUsed(t *testing.T) {
	dir := t.TempDir()
	ps := newPassageStore(dir)
	os.MkdirAll(dir, 0o700)
	writeGobGz(ps.indexPath(), &passageIndexDisk{Version: 0}) // no conversion from format 0
	ps.mu.Lock()
	ps.ensureLocked()
	ps.mu.Unlock()
	if c, _ := filepath.Glob(ps.indexPath() + ".v*"); len(c) != 1 {
		t.Fatalf("old index without conversion: copy missing %v", c)
	}
	dir2 := t.TempDir()
	ps2 := newPassageStore(dir2)
	os.WriteFile(ps2.indexPath(), []byte("not an index"), 0o600)
	ps2.mu.Lock()
	ps2.ensureLocked()
	ps2.mu.Unlock()
	if c, _ := filepath.Glob(ps2.indexPath() + ".unreadable-*"); len(c) != 1 {
		t.Fatalf("unreadable index: copy missing %v", c)
	}
}
