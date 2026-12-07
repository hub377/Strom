package mind

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"

	"strom/internal/platform"
)

// chatAbout stores a conversation whose answer cites path.
func (f *fix) chatAbout(path string) string {
	f.t.Helper()
	cv := f.m.chatHist.getOrNew("", "What does the agreement say?", f.m.nowMs(), true)
	f.m.chatHist.appendTurns(cv, ChatScope{Kind: "all"}, ChatDone{Question: "What does the agreement say?", Answer: "It names Examplecorp [1].",
		Sources: []Source{{N: 1, Path: path, Name: filepath.Base(path), Snippet: "zephyrine harbour"}}}, f.m.nowMs(), true, 0)
	return cv.ID
}

func (f *fix) learnFolders() []string {
	f.m.learnMu.Lock()
	defer f.m.learnMu.Unlock()
	var out []string
	for k := range f.m.learn.Folders {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// userFiles reads every file below dir (path → content).
func userFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
		if err == nil && fi.Mode().IsRegular() {
			b, _ := os.ReadFile(p)
			out[p] = string(b)
		}
		return nil
	})
	return out
}

func sameFiles(t *testing.T, when string, before, after map[string]string) {
	t.Helper()
	if len(before) != len(after) {
		t.Errorf("%s: %d user files, want %d", when, len(after), len(before))
	}
	for p, c := range before {
		if after[p] != c {
			t.Errorf("%s: user file %s changed or gone", when, p)
		}
	}
}

func TestForgetFolder(t *testing.T) {
	f := newFix(t)
	f.m.Close()
	vault := filepath.Join(f.docs, "Vault")
	tm := &testModels{vectors: true}
	f.open()
	f.m.SetModels(extractModels{tm})
	f.m.SetOSText(nil)
	a := f.write("Documents/Vault/a.txt", "Solo and shared zephyrine harbour agreement of Examplecorp.", 0)
	b := f.write("Documents/Vault/Sub/b.txt", "Another zephyrine memo about harbour tides.", 0)
	c := f.write("Documents/Other/c.txt", "Shared harbour agreement of the other folder.", 0)
	d := f.write("Downloads/d.txt", "A zephyrine download.", 0)
	f.index()
	f.m.IndexPassagesNow(context.Background())
	chatVault := f.chatAbout(a)
	chatOther := f.chatAbout(c)
	f.m.learnMu.Lock()
	f.m.learn.Folders[filepath.Join(vault, "Sub")] = &learnFolder{Events: []learnEvent{{T: f.m.nowMs(), Op: "visit"}}}
	f.m.learn.Folders[filepath.Join(f.docs, "Other")] = &learnFolder{Events: []learnEvent{{T: f.m.nowMs(), Op: "visit"}}}
	f.m.learnMu.Unlock()
	if !f.known(a) || !f.known(b) || !f.hasEntity("Solo Canaryexample Corp") || f.m.IndexStatus().Files != 4 {
		t.Fatalf("setup: a=%v b=%v solo=%v passages=%+v", f.known(a), f.known(b), f.hasEntity("Solo Canaryexample Corp"), f.m.IndexStatus())
	}
	files := userFiles(t, f.home)

	res, err := f.m.ForgetFolder(vault)
	if err != nil {
		t.Fatal(err)
	}
	if res.Files != 2 || !res.Excluded || len(res.Unwatched) != 0 || res.Chats != 1 {
		t.Errorf("result %+v, want 2 files, excluded inside Documents, 1 chat", res)
	}
	s := f.m.GetSettings()
	if !containsStr(s.Roots, f.docs) || !containsStr(s.Ignores, vault+"/**") || !f.m.InScope(c) || f.m.InScope(a) {
		t.Errorf("settings after forget: roots %v ignores %v", s.Roots, s.Ignores)
	}
	gone := func(when string) {
		t.Helper()
		for _, p := range []string{a, b, vault, filepath.Join(vault, "Sub")} {
			if f.known(p) {
				t.Errorf("%s: %s is still known to Strom Mind", when, p)
			}
			if _, err := f.m.PassageAt(p, 0, "", ""); err == nil {
				t.Errorf("%s: passages of %s remain", when, p)
			}
		}
		if f.vecCount(vault) != 0 || f.hasEntity("Solo Canaryexample Corp") {
			t.Errorf("%s: vectors or an entity of the folder remain", when)
		}
		if !f.known(c) || !f.known(d) || !f.hasEntity("Shared Canaryexample Corp") {
			t.Errorf("%s: other folders were forgotten too", when)
		}
		if _, err := f.m.ChatGet(chatVault); err == nil {
			t.Errorf("%s: the conversation that cited the folder remains", when)
		}
		if _, err := f.m.ChatGet(chatOther); err != nil {
			t.Errorf("%s: another conversation was deleted", when)
		}
		if got := f.learnFolders(); len(got) != 1 || got[0] != filepath.Join(f.docs, "Other") {
			t.Errorf("%s: learned folders %v", when, got)
		}
		for _, name := range []string{"events.log", "learn.json"} {
			if b, _ := os.ReadFile(filepath.Join(f.dir, name)); strings.Contains(string(b), "Vault") {
				t.Errorf("%s: %s still names the folder", when, name)
			}
		}
		res, _ := f.m.Retrieve(context.Background(), "zephyrine harbour", ChatScope{Kind: "all"}, 8, nil)
		for _, s := range res.Sources {
			if within(s.Path, vault) {
				t.Errorf("%s: retrieval returns %s", when, s.Path)
			}
		}
	}
	gone("after forget")
	sameFiles(t, "after forget", files, userFiles(t, f.home))

	// a later scan does not bring it back, nor does a restart
	f.write("Documents/Vault/new.txt", "A new zephyrine file.", 0)
	f.index()
	f.m.IndexPassagesNow(context.Background())
	f.m.ReconcilePassages()
	f.reopen()
	f.m.SetModels(extractModels{tm})
	f.m.SetOSText(nil)
	gone("after restart")
	if f.known(filepath.Join(vault, "new.txt")) {
		t.Error("a new file in the forgotten folder became known")
	}
	if !containsStr(f.m.GetSettings().Ignores, vault+"/**") {
		t.Error("the ignore entry was not kept")
	}

	// a watched folder itself: it stops being watched
	res, err = f.m.ForgetFolder(f.dl)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Unwatched) != 1 || res.Unwatched[0] != f.dl || res.Excluded || res.Files != 1 {
		t.Errorf("forget a watched folder: %+v", res)
	}
	if containsStr(f.m.GetSettings().Roots, f.dl) || f.known(d) || !f.m.GetSettings().Chosen {
		t.Errorf("Downloads still watched or known: %v", f.m.GetSettings().Roots)
	}
	if _, err := os.Stat(d); err != nil {
		t.Errorf("the user's file was touched: %v", err)
	}
	// idempotent, and refuses what is not a folder choice
	if res, err := f.m.ForgetFolder(f.dl); err != nil || res.Files != 0 {
		t.Errorf("second forget: %+v %v", res, err)
	}
	// a folder whose name is not a valid glob can be forgotten and read again
	odd := filepath.Dir(f.write("Documents/Old [draft/e.txt", "draft", 0))
	if _, err := f.m.ForgetFolder(odd); err != nil {
		t.Fatal(err)
	}
	if f.m.InScope(filepath.Join(odd, "e.txt")) {
		t.Error("a file in the forgotten [draft folder is still in scope")
	}
	var rest []string
	for _, ig := range f.m.GetSettings().Ignores {
		if ig != odd+"/**" {
			rest = append(rest, ig)
		}
	}
	if _, err := f.m.UpdateSettings(SettingsPatch{Ignores: append(rest, odd+"/**")}); err != nil {
		t.Errorf("saving the ignore list with the forgotten folder: %v", err)
	}
	if _, err := f.m.UpdateSettings(SettingsPatch{Ignores: rest}); err != nil || !f.m.InScope(filepath.Join(odd, "e.txt")) {
		t.Errorf("reading the folder again: %v", err)
	}
	for _, bad := range []string{"", "Documents", f.home, "/"} {
		if _, err := f.m.ForgetFolder(bad); err == nil || !IsBadRequest(err) {
			t.Errorf("ForgetFolder(%q) = %v, want a bad request", bad, err)
		}
	}
}

func TestResetStoreDeletesEverythingButSettings(t *testing.T) {
	f := newFix(t)
	f.m.Close()
	tm := &testModels{vectors: true}
	f.open()
	f.m.SetModels(extractModels{tm})
	f.m.SetOSText(nil)
	a := f.write("Documents/Vault/a.txt", "Solo zephyrine harbour agreement of Examplecorp.", 0)
	f.write("Downloads/d.txt", "A zephyrine download.", 0)
	f.index()
	f.m.IndexPassagesNow(context.Background())
	f.chatAbout(a)
	if _, err := f.m.UpdateSettings(SettingsPatch{Roots: []string{f.docs, f.dl}, Ignores: []string{"*.tmp", "/x/**"}, PackMode: strp("copies")}); err != nil {
		t.Fatal(err)
	}
	f.m.learnMu.Lock()
	f.m.learn.Folders[filepath.Join(f.docs, "Vault")] = &learnFolder{Events: []learnEvent{{T: f.m.nowMs(), Op: "visit"}}}
	f.m.learnDirty = true
	f.m.learnMu.Unlock()
	if err := f.m.Close(); err != nil {
		t.Fatal(err)
	}
	// settings of internal/ai that live in the same folder, a kept copy of an older format, a model log
	priv := []byte(`{"folders":{"` + f.docs + `/Private":"off"}}`)
	for name, data := range map[string][]byte{"privacy.json": priv, "ai-settings.json": []byte(`{"useModels":false}`), "ai-usage.json": []byte(`{"month":"2026-12","tokens":5}`),
		"ai-log.jsonl": []byte(`{"paths":["` + a + `"]}` + "\n"), "graph.json.gz.v0": []byte("old"), ".tmp-privacy.json-1": []byte("{}"),
		// privacy.json's previous generation and a quarantined copy stay: they
		// keep privacy failing closed on the next start (store.Spec.FailClosed)
		"privacy.json.bak": priv, "privacy.json.corrupt-20261201-101010": []byte(`{"folders":`),
		"ai-settings.json.bak": []byte(`{}`), "graph.json.gz.corrupt-20261201-101010": []byte("x")} {
		os.WriteFile(filepath.Join(f.dir, name), data, 0o600)
	}
	for _, name := range []string{"graph.json.gz", "vectors.bin", "events.log", "learn.json", "passages", "chats"} {
		if _, err := os.Stat(filepath.Join(f.dir, name)); err != nil {
			t.Fatalf("setup: %s missing: %v", name, err)
		}
	}
	files := userFiles(t, f.home)

	if err := ResetStore(f.dir, true); err != nil {
		t.Fatal(err)
	}
	des, _ := os.ReadDir(f.dir)
	var left []string
	for _, de := range des {
		left = append(left, de.Name())
	}
	sort.Strings(left)
	want := []string{".tmp-privacy.json-1", "ai-settings.json", "ai-usage.json", "privacy.json", "privacy.json.bak", "privacy.json.corrupt-20261201-101010", "roots.json"}
	if strings.Join(left, ",") != strings.Join(want, ",") {
		t.Errorf("left in the store: %v, want %v", left, want)
	}
	if b, _ := os.ReadFile(filepath.Join(f.dir, "privacy.json")); !bytes.Equal(b, priv) {
		t.Errorf("privacy levels changed: %s", b)
	}
	rb, _ := os.ReadFile(filepath.Join(f.dir, "roots.json"))
	if !strings.Contains(string(rb), `"roots": []`) {
		t.Errorf("roots.json does not say that no folder is chosen: %s", rb)
	}
	for _, gone := range []string{f.dl, `"ignores"`, "/x/**", `"learned"`, `"customerRoots"`} {
		if strings.Contains(string(rb), gone) {
			t.Errorf("roots.json keeps %q: %s", gone, rb)
		}
	}
	if !strings.Contains(string(rb), `"copies"`) {
		t.Errorf("roots.json lost the pack setting: %s", rb)
	}
	sameFiles(t, "after reset", files, userFiles(t, f.home))

	// a Mind on the folder starts empty, and in the app reads nothing until the owner chooses
	m, err := New(Options{Dir: f.dir, Home: f.home, Metadata: f.meta, Now: f.clock.now, NoWatch: true, PickedOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	s := m.GetSettings()
	if len(s.Roots) != 0 || s.Chosen || len(s.Learned) != 0 || s.PackMode != "copies" || strings.Join(s.Ignores, ",") != strings.Join(DefaultIgnores, ",") {
		t.Errorf("settings after reset: %+v", s)
	}
	st := m.Status()
	if st.Files != 0 || st.Entities != 0 || st.Proposals != 0 || m.IndexStatus().Files != 0 || len(m.ChatList()) != 0 || len(m.Changes(0, 100)) != 0 {
		t.Errorf("Strom Mind is not empty after the reset: %+v, passages %+v, chats %d", st, m.IndexStatus(), len(m.ChatList()))
	}
	m.Scan()
	if m.Status().Files != 0 {
		t.Error("a scan after the reset read a folder although none is chosen")
	}
	m.Close()
	// without PickedOnly (tests, --test mode) the default folders come back, as on a first start
	if err := ResetStore(f.dir, false); err != nil {
		t.Fatal(err)
	}
	m2, err := New(Options{Dir: f.dir, Home: f.home, Metadata: f.meta, Now: f.clock.now, NoWatch: true})
	if err != nil {
		t.Fatal(err)
	}
	if r := m2.GetSettings().Roots; len(r) != 3 || r[0] != f.docs {
		t.Errorf("roots after a reset outside the app: %v", r)
	}
	m2.Close()
	if err := ResetStore(filepath.Join(f.dir, "missing"), true); err != nil {
		t.Errorf("a missing store: %v", err)
	}
	if err := ResetStore("relative", true); err == nil {
		t.Error("a relative store folder was accepted")
	}
}

func strp(s string) *string { return &s }

func TestIndexExcludedFromTimeMachine(t *testing.T) {
	if len(timeMachineExcludeValue) != 61 || !bytes.HasPrefix(timeMachineExcludeValue, []byte("bplist00_\x10\x11com.apple.backupd")) {
		t.Fatalf("the exclusion value is not tmutil's: %q", timeMachineExcludeValue)
	}
	dir := t.TempDir()
	probe := filepath.Join(dir, "probe")
	os.WriteFile(probe, nil, 0o600)
	if err := platform.SetXattr(probe, TimeMachineExcludeXattr, timeMachineExcludeValue); err != nil {
		if errors.Is(err, syscall.ENOTSUP) || errors.Is(err, syscall.EPERM) {
			t.Skipf("no extended attributes here: %v", err)
		}
		t.Fatal(err)
	}
	old := backupExclusion
	backupExclusion = true
	defer func() { backupExclusion = old }()

	f := newFix(t)
	f.m.Close()
	f.open()
	f.m.SetModels(&testModels{vectors: true})
	f.m.SetOSText(nil)
	f.write("Documents/a.txt", "A zephyrine harbour agreement of Examplecorp.", 0)
	f.index()
	f.m.IndexPassagesNow(context.Background())
	if _, err := f.m.UpdateSettings(SettingsPatch{Ignores: []string{"*.tmp"}}); err != nil {
		t.Fatal(err)
	}
	f.m.mu.Lock()
	f.m.dirty, f.m.vecDirty = true, true
	f.m.mu.Unlock()
	if err := f.m.Save(); err != nil {
		t.Fatal(err)
	}
	f.m.passages().save(true)
	os.WriteFile(filepath.Join(f.dir, "privacy.json"), []byte(`{"folders":{}}`), 0o600)
	excluded := func(name string) bool {
		v, err := platform.GetXattr(filepath.Join(f.dir, name), TimeMachineExcludeXattr)
		return err == nil && bytes.Equal(v, timeMachineExcludeValue)
	}
	for _, name := range []string{"graph.json.gz", "vectors.bin", "events.log", "passages"} {
		if !excluded(name) {
			t.Errorf("%s is not excluded from Time Machine", name)
		}
	}
	for _, name := range []string{"roots.json", "privacy.json"} {
		if excluded(name) {
			t.Errorf("the owner's setting %s is excluded from Time Machine", name)
		}
	}
	// a save replaces the file: the exclusion is set again
	f.write("Documents/b.txt", "Another file.", 0)
	f.index()
	f.m.Save()
	if !excluded("graph.json.gz") {
		t.Error("graph.json.gz lost its exclusion after a save")
	}
	// the user's files are never marked
	if v, err := platform.GetXattr(filepath.Join(f.docs, "a.txt"), TimeMachineExcludeXattr); err == nil && len(v) > 0 {
		t.Error("a user file was excluded from Time Machine")
	}
}

// "Forget this folder" leaves no older copy that would bring the folder back:
// roots.json's previous generation (internal/store keeps one on every save)
// still lacks the ignore entry, and quarantined copies of the index and of
// learn.json still hold the folder's files.
func TestForgetFolderDropsOldCopies(t *testing.T) {
	f := newFix(t)
	vault := filepath.Join(f.docs, "Vault")
	f.write("Documents/Vault/a.txt", "A vault memo.", 0)
	f.index()
	// two saves, so roots.json.bak exists and names no ignore
	if _, err := f.m.UpdateSettings(SettingsPatch{Ignores: []string{"*.tmp"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.UpdateSettings(SettingsPatch{Ignores: []string{"*.tmp", "*.bak"}}); err != nil {
		t.Fatal(err)
	}
	roots := filepath.Join(f.dir, "roots.json")
	if _, err := os.Stat(roots + ".bak"); err != nil {
		t.Fatalf("setup: no previous generation of roots.json: %v", err)
	}
	planted := []string{roots + ".corrupt-20261201-101010", filepath.Join(f.dir, "graph.json.gz.corrupt-20261201-101010"),
		filepath.Join(f.dir, "learn.json.corrupt-20261201-101010")}
	for _, p := range planted {
		if err := os.WriteFile(p, []byte(vault), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.m.ForgetFolder(vault); err != nil {
		t.Fatal(err)
	}
	for _, p := range append(planted, roots+".bak") {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("%s survived Forget", filepath.Base(p))
		}
	}
	b, err := os.ReadFile(roots)
	if err != nil || !strings.Contains(string(b), vault+"/**") || !strings.Contains(string(b), `"version"`) {
		t.Errorf("roots.json after Forget: %s %v (want the ignore entry and a version)", b, err)
	}
}
