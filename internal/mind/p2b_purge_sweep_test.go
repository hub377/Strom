package mind

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The start-up sweep (a folder that became Off while the purge did not run
// or was not saved) removes the same things as the purge itself: names of
// the folder and its files, their lines in events.log and their copies in
// context packs (privacy#4).
func TestStartSweepPurgesNamesLogAndPacks(t *testing.T) {
	f := newFix(t)
	f.m.Close()
	vault := filepath.Join(f.docs, "Vault")
	tm := &testModels{vectors: true}
	f.open()
	f.m.SetModels(extractModels{tm})
	f.m.SetOSText(nil)
	a := f.write("Documents/Vault/a.txt", "Solo zephyrine harbour agreement.", 0)
	c := f.write("Documents/Other/c.txt", "Plain text of the other folder.", 0)
	f.index()
	f.m.IndexPassagesNow(context.Background())
	res, err := f.m.MakePack(PackRequest{Paths: []string{a, c}, Name: "P", Mode: "copies"})
	if err != nil || res.Copied != 2 {
		t.Fatalf("pack: %+v %v", res, err)
	}
	if ev, _ := os.ReadFile(filepath.Join(f.dir, "events.log")); !strings.Contains(string(ev), "Vault") {
		t.Fatal("setup: events.log names no Vault file")
	}
	f.m.Close()
	f.open()
	f.m.SetModels(extractModels{&testModels{off: []string{vault}}})
	f.m.SetOSText(nil)
	f.m.Start() // NoWatch: only the start-up sweep runs
	if f.known(a) || f.known(vault) {
		t.Errorf("sweep: file known=%v folder known=%v", f.known(a), f.known(vault))
	}
	if !f.known(c) {
		t.Error("sweep removed a file of an allowed folder")
	}
	if ev, _ := os.ReadFile(filepath.Join(f.dir, "events.log")); strings.Contains(string(ev), "Vault") {
		t.Errorf("sweep: events.log still names the Off folder: %s", ev)
	}
	if _, err := os.Stat(filepath.Join(res.Path, "files", "a.txt")); err == nil {
		t.Error("sweep: pack copy of the Off file remains")
	}
	if _, err := os.Stat(filepath.Join(res.Path, "files", "c.txt")); err != nil {
		t.Errorf("sweep: pack copy of the allowed file removed: %v", err)
	}
}
