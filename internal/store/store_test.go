package store

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type pinsDoc struct {
	Pins []string `json:"pins"`
}

var pinSpec = Spec{Name: "Pinned items", Version: 1, Indent: true}

func TestWriteAtomicModeAndDurability(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sub")
	p := filepath.Join(dir, "a.json")
	if err := WriteAtomic(p, []byte("one"), 0); err != nil {
		t.Fatal(err)
	}
	if err := WriteAtomic(p, []byte("two"), 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	fi, _ := os.Stat(p)
	di, _ := os.Stat(dir)
	if string(b) != "two" || fi.Mode().Perm() != 0o600 || di.Mode().Perm() != 0o700 {
		t.Fatalf("%q %v %v", b, fi.Mode(), di.Mode())
	}
	if err := WriteAtomic(p, []byte("ro"), 0o444); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o444 {
		t.Fatalf("perm %v", fi.Mode())
	}
	des, _ := os.ReadDir(dir)
	if len(des) != 1 {
		t.Fatalf("temp files left: %v", des)
	}
}

// A crash between writing the temp file and the rename leaves the temp file
// behind: the store still loads the last complete version, and an old temp
// file is removed later.
func TestAtomicWriteSurvivesCrash(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "pins.json")
	if err := SaveJSON(p, pinSpec, pinsDoc{Pins: []string{"/a"}}); err != nil {
		t.Fatal(err)
	}
	// simulated crash: a half-written temp file of the next save
	tmp := filepath.Join(dir, ".pins.json"+tempInfix+"123")
	os.WriteFile(tmp, []byte(`{"pins":["/b"`), 0o600)
	// and a write that fails half-way never touches the target
	werr := WriteStreamAtomic(p, 0, func(w io.Writer) error {
		io.WriteString(w, `{"pins":["/c"`)
		return errors.New("disk full")
	})
	if werr == nil {
		t.Fatal("no error")
	}
	var d pinsDoc
	res, err := LoadJSON(p, pinSpec, &d)
	if err != nil || !res.Found || len(d.Pins) != 1 || d.Pins[0] != "/a" {
		t.Fatalf("%+v %v %+v", res, err, d)
	}
	if _, err := os.Stat(tmp); err != nil {
		t.Fatal("fresh temp file removed (could belong to a running save)")
	}
	old := time.Now().Add(-time.Hour)
	os.Chtimes(tmp, old, old)
	LoadJSON(p, pinSpec, &d)
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Fatal("stale temp file kept")
	}
	if _, ok := IssueOf(p); ok {
		t.Fatal("issue for a healthy store")
	}
}

func TestLegacyFileLoadsUnchangedAndGetsVersion(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "pins.json")
	os.WriteFile(p, []byte("{\n  \"pins\": [\"/Users/persona/Documents\"]\n}\n"), 0o600)
	var d pinsDoc
	res, err := LoadJSON(p, pinSpec, &d)
	if err != nil || res.Version != 0 || !res.Migrated || len(d.Pins) != 1 {
		t.Fatalf("%+v %v %+v", res, err, d)
	}
	if err := SaveJSON(p, pinSpec, d); err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	b, _ := os.ReadFile(p)
	json.Unmarshal(b, &raw)
	if raw["version"] != float64(1) || len(raw["pins"].([]any)) != 1 {
		t.Fatalf("%s", b)
	}
	// the previous generation is the legacy file
	bak, _ := os.ReadFile(BackupPath(p))
	if strings.Contains(string(bak), "version") || !strings.Contains(string(bak), "persona") {
		t.Fatalf("bak %s", bak)
	}
}

func TestMigrateChain(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "rules.json")
	var steps []int
	spec := Spec{Name: "Rules", Version: 3, Migrate: func(from int, doc map[string]json.RawMessage) error {
		steps = append(steps, from)
		switch from {
		case 1: // v1 → v2: "list" renamed to "rules"
			doc["rules"] = doc["list"]
			delete(doc, "list")
		case 2: // v2 → v3: a new field with its default
			doc["enabled"] = json.RawMessage("true")
		}
		return nil
	}}
	os.WriteFile(p, []byte(`{"version":1,"list":["x","y"]}`), 0o600)
	var d struct {
		Rules   []string `json:"rules"`
		Enabled bool     `json:"enabled"`
	}
	res, err := LoadJSON(p, spec, &d)
	if err != nil || res.Version != 1 || !res.Migrated || len(d.Rules) != 2 || !d.Enabled {
		t.Fatalf("%+v %v %+v", res, err, d)
	}
	if len(steps) != 2 || steps[0] != 1 || steps[1] != 2 {
		t.Fatalf("steps %v", steps)
	}
	// missing version = 0: every step runs
	steps = nil
	os.WriteFile(p, []byte(`{"list":["z"]}`), 0o600)
	if _, err := LoadJSON(p, spec, &d); err != nil || len(steps) != 3 || d.Rules[0] != "z" {
		t.Fatalf("%v %v %+v", err, steps, d)
	}
	// a failing step is a damaged file
	bad := spec
	bad.Migrate = func(from int, doc map[string]json.RawMessage) error { return errors.New("nope") }
	os.WriteFile(p, []byte(`{"version":2}`), 0o600)
	if _, err := LoadJSON(p, bad, &d); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("err %v", err)
	}
}

func TestCorruptIsQuarantinedAndBackupUsed(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "pins.json")
	SaveJSON(p, pinSpec, pinsDoc{Pins: []string{"/one"}})
	SaveJSON(p, pinSpec, pinsDoc{Pins: []string{"/two"}}) // /one becomes .bak
	os.WriteFile(p, []byte(`{"pins":["/two"`), 0o600)     // torn by a crash of an old writer
	d := pinsDoc{Pins: []string{"default"}}
	res, err := LoadJSON(p, pinSpec, &d)
	if err != nil || !res.Recovered || res.Quarantined == "" || len(d.Pins) != 1 || d.Pins[0] != "/one" {
		t.Fatalf("%+v %v %+v", res, err, d)
	}
	if b, _ := os.ReadFile(res.Quarantined); string(b) != `{"pins":["/two"` {
		t.Fatalf("quarantined %q", b)
	}
	// the previous copy is back in place: the next load reads it directly
	d2 := pinsDoc{}
	if res2, err := LoadJSON(p, pinSpec, &d2); err != nil || res2.Recovered || len(d2.Pins) != 1 || d2.Pins[0] != "/one" {
		t.Fatalf("second load: %+v %v %+v", res2, err, d2)
	}
	is, ok := IssueOf(p)
	if !ok || is.Kind != KindRecovered || is.File != filepath.Join(filepath.Base(dir), "pins.json") || is.ReadOnly {
		t.Fatalf("%+v", is)
	}
	// the next save writes normally and does not replace the good backup by nothing
	if err := SaveJSON(p, pinSpec, d); err != nil {
		t.Fatal(err)
	}
	// both damaged: defaults, ErrCorrupt, v unchanged
	os.WriteFile(p, []byte("garbage"), 0o600)
	os.WriteFile(BackupPath(p), []byte("[1,2]"), 0o600)
	d = pinsDoc{Pins: []string{"default"}}
	res, err = LoadJSON(p, pinSpec, &d)
	if !errors.Is(err, ErrCorrupt) || res.Found || d.Pins[0] != "default" {
		t.Fatalf("%+v %v %+v", res, err, d)
	}
	if is, _ := IssueOf(p); is.Kind != KindReset {
		t.Fatalf("%+v", is)
	}
	// a wrong type counts as damage too
	os.WriteFile(p, []byte(`{"pins":"not a list"}`), 0o600)
	if _, err := LoadJSON(p, pinSpec, &d); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("err %v", err)
	}
	// only three quarantined copies are kept
	for i := 0; i < 4; i++ {
		os.WriteFile(p, []byte("x"), 0o600)
		LoadJSON(p, pinSpec, &d)
	}
	if n := len(corruptCopies(p)); n != keepCorrupt {
		t.Fatalf("%d copies: %v", n, corruptCopies(p))
	}
	// Remove takes everything
	if err := Remove(p); err != nil {
		t.Fatal(err)
	}
	if m, _ := filepath.Glob(p + "*"); len(m) != 0 {
		t.Fatalf("left: %v", m)
	}
	if _, ok := IssueOf(p); ok {
		t.Fatal("issue kept after Remove")
	}
}

func TestNewerVersionIsReadOnly(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "pins.json")
	content := `{"version":7,"pins":["/a"],"futureField":{"x":1}}`
	os.WriteFile(p, []byte(content), 0o600)
	var d pinsDoc
	res, err := LoadJSON(p, pinSpec, &d)
	if err != nil || !res.ReadOnly || res.Version != 7 || len(d.Pins) != 1 {
		t.Fatalf("%+v %v %+v", res, err, d)
	}
	if err := SaveJSON(p, pinSpec, d); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("save: %v", err)
	}
	if b, _ := os.ReadFile(p); string(b) != content {
		t.Fatalf("overwritten: %s", b)
	}
	if _, err := os.Stat(BackupPath(p)); !os.IsNotExist(err) {
		t.Fatal("backup made of a read-only store")
	}
	is, ok := IssueOf(p)
	if !ok || is.Kind != KindNewer || is.Version != 7 || !is.ReadOnly || !strings.Contains(is.Message, "newer version") {
		t.Fatalf("%+v", is)
	}
	// read again (stores are read on every request): the same issue, not a new one
	time.Sleep(2 * time.Millisecond)
	LoadJSON(p, pinSpec, &d)
	if again, _ := IssueOf(p); again.At != is.At {
		t.Fatalf("issue renewed on every load: %d → %d", is.At, again.At)
	}
	found := false
	for _, x := range Issues() {
		found = found || x.File == is.File && x.Kind == KindNewer
	}
	if !found {
		t.Fatal("not in Issues")
	}
	// a newer file with unusable content: still never overwritten
	os.WriteFile(p, []byte(`{"version":9,"pins":{"changed":"shape"}}`), 0o600)
	if _, err := LoadJSON(p, pinSpec, &d); !errors.Is(err, ErrNewer) {
		t.Fatalf("err %v", err)
	}
	if SaveJSON(p, pinSpec, d) == nil {
		t.Fatal("saved over a newer file")
	}
	if len(corruptCopies(p)) != 0 {
		t.Fatal("newer file quarantined")
	}
}

func TestUnreadableIsReadOnly(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads everything")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "pins.json")
	SaveJSON(p, pinSpec, pinsDoc{Pins: []string{"/a"}})
	os.Chmod(p, 0)
	defer os.Chmod(p, 0o600)
	var d pinsDoc
	if _, err := LoadJSON(p, pinSpec, &d); !errors.Is(err, ErrUnreadable) {
		t.Fatalf("err %v", err)
	}
	if !errors.Is(SaveJSON(p, pinSpec, d), ErrReadOnly) {
		t.Fatal("saved over an unreadable file")
	}
}

func TestNoBackupAndPeek(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "keys.json")
	spec := Spec{Name: "Keys", Version: 1, NoBackup: true}
	SaveJSON(p, spec, map[string]string{"a": "1"})
	SaveJSON(p, spec, map[string]string{"a": "2"})
	if _, err := os.Stat(BackupPath(p)); !os.IsNotExist(err) {
		t.Fatal("backup of a NoBackup store")
	}
	// Peek: no side effects
	q := filepath.Join(dir, "privacy.json")
	if ex, ok := Peek(q, pinSpec, func([]byte) error { return nil }); ex || ok {
		t.Fatal("missing file peeked")
	}
	SaveJSON(q, pinSpec, pinsDoc{Pins: []string{"/one"}})
	SaveJSON(q, pinSpec, pinsDoc{Pins: []string{"/two"}})
	os.WriteFile(q, []byte("{"), 0o600)
	var d pinsDoc
	ex, ok := Peek(q, pinSpec, decodeInto(&d))
	if !ex || !ok || d.Pins[0] != "/one" {
		t.Fatalf("%v %v %+v", ex, ok, d)
	}
	if b, _ := os.ReadFile(q); string(b) != "{" || len(corruptCopies(q)) != 0 {
		t.Fatal("Peek changed the disk")
	}
	os.WriteFile(BackupPath(q), []byte("{"), 0o600)
	if ex, ok := Peek(q, pinSpec, decodeInto(&d)); !ex || ok {
		t.Fatalf("%v %v", ex, ok)
	}
}

// Spec.FailClosed: a missing file that was moved aside after damage is not
// "never written". Without the flag nothing changes (a store that resets
// by deleting its file keeps working).
func TestFailClosedMissingFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "privacy.json")
	fc := pinSpec
	fc.FailClosed = true
	// a fresh install: nothing there
	if res, err := LoadJSON(p, fc, &pinsDoc{}); err != nil || res.Found {
		t.Fatalf("fresh: %+v %v", res, err)
	}
	if ex, ok := Peek(p, fc, func([]byte) error { return nil }); ex || ok {
		t.Fatal("fresh: peeked")
	}
	// only a quarantined copy left: damaged, every reader says so
	os.WriteFile(p+".corrupt-20260101-101010", []byte("{"), 0o600)
	d := pinsDoc{Pins: []string{"default"}}
	if _, err := LoadJSON(p, fc, &d); !errors.Is(err, ErrCorrupt) || d.Pins[0] != "default" {
		t.Fatalf("quarantined only: %v %+v", err, d)
	}
	if is, _ := IssueOf(p); is.Kind != KindReset || is.Quarantined != "privacy.json.corrupt-20260101-101010" {
		t.Fatalf("issue %+v", is)
	}
	if ex, ok := Peek(p, fc, func([]byte) error { return nil }); !ex || ok {
		t.Fatalf("quarantined only: Peek %v %v", ex, ok)
	}
	if res, err := LoadJSON(p, pinSpec, &d); err != nil || res.Found {
		t.Fatalf("without the flag: %+v %v", res, err)
	}
	// a previous generation is there: used and put back
	os.WriteFile(BackupPath(p), []byte(`{"version":1,"pins":["/kept"]}`), 0o600)
	d = pinsDoc{}
	if res, err := LoadJSON(p, fc, &d); err != nil || !res.Recovered || len(d.Pins) != 1 || d.Pins[0] != "/kept" {
		t.Fatalf("backup: %+v %v %+v", res, err, d)
	}
	if b, err := os.ReadFile(p); err != nil || !strings.Contains(string(b), "/kept") {
		t.Fatalf("not put back: %s %v", b, err)
	}
	if is, _ := IssueOf(p); is.Kind != KindRecovered {
		t.Fatalf("issue %+v", is)
	}
	// a damaged previous generation and no file: damaged
	os.Remove(p)
	os.WriteFile(BackupPath(p), []byte("["), 0o600)
	if _, err := LoadJSON(p, fc, &d); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("damaged backup: %v", err)
	}
}

func TestReportAndClear(t *testing.T) {
	p := filepath.Join(t.TempDir(), "mind", "graph.json.gz")
	Report(p, "Strom Mind index", true, Issue{Kind: KindNewer, Version: 2, Message: "m"})
	if !ReadOnly(p) {
		t.Fatal("not read-only")
	}
	if is, _ := IssueOf(p); is.File != "mind/graph.json.gz" || is.Name != "Strom Mind index" {
		t.Fatalf("%+v", is)
	}
	Clear(p)
	if ReadOnly(p) {
		t.Fatal("still read-only")
	}
}

func TestConcurrentSaves(t *testing.T) {
	p := filepath.Join(t.TempDir(), "pins.json")
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := SaveJSON(p, pinSpec, pinsDoc{Pins: []string{strings.Repeat("x", i)}}); err != nil {
				t.Error(err)
			}
			var d pinsDoc
			if _, err := LoadJSON(p, pinSpec, &d); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	if len(corruptCopies(p)) != 0 {
		t.Fatal("a concurrent save produced a damaged file")
	}
}

func TestLockExclusiveAndReleased(t *testing.T) {
	dir := t.TempDir()
	l, err := AcquireLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AcquireLock(dir); !errors.Is(err, ErrLocked) {
		t.Fatalf("second lock: %v", err)
	}
	if !LockHeld(dir) || LockOwner(dir) != os.Getpid() {
		t.Fatal("not reported as held")
	}
	l.Release()
	l.Release() // idempotent
	if LockHeld(dir) {
		t.Fatal("held after Release")
	}
	l2, err := AcquireLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	l2.Release()
	if _, err := os.Stat(filepath.Join(dir, LockName)); err != nil {
		t.Fatal("lock file removed")
	}
}

// The kernel releases the lock when the holder exits, even without Release.
func TestLockReleasedOnProcessExit(t *testing.T) {
	if os.Getenv("STORE_LOCK_CHILD") != "" {
		if _, err := AcquireLock(os.Getenv("STORE_LOCK_CHILD")); err != nil {
			os.Exit(3)
		}
		os.Stdout.WriteString("locked\n")
		time.Sleep(300 * time.Millisecond)
		os.Exit(0) // no Release
	}
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestLockReleasedOnProcessExit$")
	cmd.Env = append(os.Environ(), "STORE_LOCK_CHILD="+dir)
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 7)
	if _, err := io.ReadFull(out, buf); err != nil || string(buf) != "locked\n" {
		t.Fatalf("%q %v", buf, err)
	}
	if _, err := AcquireLock(dir); !errors.Is(err, ErrLocked) {
		t.Fatalf("child's lock not exclusive: %v", err)
	}
	cmd.Wait()
	l, err := AcquireLock(dir)
	if err != nil {
		t.Fatalf("lock not released at exit: %v", err)
	}
	l.Release()
}
