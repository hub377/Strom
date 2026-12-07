package mind

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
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

// savedIndexHas reports whether the saved passage index (decompressed)
// contains s.
func (f *fix) savedIndexHas(s string) bool {
	f.t.Helper()
	fh, err := os.Open(f.m.passages().indexPath())
	if err != nil {
		f.t.Fatal(err)
	}
	defer fh.Close()
	zr, err := gzip.NewReader(fh)
	if err != nil {
		f.t.Fatal(err)
	}
	b, err := io.ReadAll(zr)
	if err != nil {
		f.t.Fatal(err)
	}
	return bytes.Contains(b, []byte(s))
}

// Off and Forget leave neither the paths nor the words of the purged files
// in the saved passage index: the BM25 index kept removed passages as
// tombstones with their path and every word until a rare compaction (mind#2).
func TestPurgeLeavesNothingInSavedPassageIndex(t *testing.T) {
	for _, forget := range []bool{false, true} {
		name := "off"
		if forget {
			name = "forget"
		}
		t.Run(name, func(t *testing.T) {
			f := newFix(t)
			f.m.Close()
			vault := filepath.Join(f.docs, "Vault")
			tm := &testModels{}
			f.open()
			f.m.SetModels(tm)
			f.m.SetOSText(nil)
			f.write("Documents/Vault/canaryexample-report.txt", "Person A diagnosed with xenocarcinoma, report by Example Clinic.", 0)
			for i := 0; i < 5; i++ {
				f.write(filepath.Join("Documents/Other", string(rune('a'+i))+".txt"), "Plain harbour notes of the other folder.", 0)
			}
			f.index()
			f.m.IndexPassagesNow(context.Background())
			f.m.passages().save(true)
			if !f.savedIndexHas("canaryexample-report") || !f.savedIndexHas("xenocarcinoma") {
				t.Fatal("setup: the saved index does not hold the file")
			}
			if forget {
				if _, err := f.m.ForgetFolder(vault); err != nil {
					t.Fatal(err)
				}
			} else {
				tm.off = []string{vault}
				f.m.PurgeDerived(vault)
			}
			for _, s := range []string{"canaryexample-report", "xenocarcinoma", "Vault"} {
				if f.savedIndexHas(s) {
					t.Errorf("the saved passage index still holds %q", s)
				}
			}
			if !f.savedIndexHas("harbour") {
				t.Error("the other folder's words left the index")
			}
		})
	}
}
