package fsapi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"strom/internal/appdirs"
)

func TestSystemEndpoint(t *testing.T) {
	f := bxNew(t)
	old := AppVersion
	AppVersion = "9.9.9"
	defer func() { AppVersion = old }()
	var r struct {
		Version, Build, OS, Locale, Region, FullDiskAccess, AutomationFinder string
		Paths                                                                map[string]string
		Licenses                                                             []License
	}
	if code := f.do("GET", "/api/system", nil, &r); code != 200 {
		t.Fatal(code)
	}
	if r.Version != "9.9.9" || r.OS == "" || r.Locale == "" || r.FullDiskAccess != "unknown" || r.AutomationFinder != "unknown" {
		t.Fatalf("%+v", r)
	}
	if len(r.Licenses) != 1 || r.Licenses[0].License != "BSD-3-Clause" || !strings.Contains(r.Licenses[0].Text, "Redistribution and use") || r.Build == "" {
		t.Fatalf("licenses/build %+v", r.Licenses)
	}
	if r.Paths["appSupport"] != f.cfg || r.Paths["caches"] != filepath.Join(f.cfg, "Caches") ||
		r.Paths["logs"] != filepath.Join(f.cfg, "Logs") || r.Paths["preferencesDomain"] != "cz.strom.app" {
		t.Fatalf("paths %v", r.Paths)
	}
	// SetDirs overrides
	f.api.SetDirs(appdirs.Resolve("darwin", "/Users/h", nil, ""))
	f.do("GET", "/api/system", nil, &r)
	if r.Paths["caches"] != "/Users/h/Library/Caches/cz.strom.app" {
		t.Fatalf("SetDirs %v", r.Paths)
	}
}

func TestLocaleHelpers(t *testing.T) {
	env := map[string]string{"LANG": "cs_CZ.UTF-8"}
	if l := envLocale(func(k string) string { return env[k] }); l != "cs_CZ" {
		t.Error(l)
	}
	env = map[string]string{"LC_ALL": "C", "LANG": "de_AT@euro"}
	if l := envLocale(func(k string) string { return env[k] }); l != "de_AT" {
		t.Error(l)
	}
	if l := envLocale(func(string) string { return "" }); l != "en_US" {
		t.Error(l)
	}
	for in, want := range map[string]string{"cs_CZ": "CZ", "de-AT": "AT", "zh_Hant_TW": "TW", "es_419": "419", "en": "", "en_US@rg=gbzzzz": "US"} {
		if got := localeRegion(in); got != want {
			t.Errorf("%s: %q", in, got)
		}
	}
}

func TestFullDiskAccessProbe(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root ignores permissions")
	}
	home := t.TempDir()
	if s := fullDiskAccess("linux", home); s != "unknown" {
		t.Error(s)
	}
	if s := fullDiskAccess("darwin", home); s != "unknown" {
		t.Errorf("nothing there: %s", s)
	}
	mail := filepath.Join(home, "Library", "Mail")
	os.MkdirAll(mail, 0o755)
	if s := fullDiskAccess("darwin", home); s != "granted" {
		t.Errorf("mail readable: %s", s)
	}
	os.Chmod(mail, 0o000)
	defer os.Chmod(mail, 0o755)
	if s := fullDiskAccess("darwin", home); s != "denied" {
		t.Errorf("mail denied: %s", s)
	}
	safari := filepath.Join(home, "Library", "Safari")
	os.MkdirAll(safari, 0o755)
	os.WriteFile(filepath.Join(safari, "Bookmarks.plist"), nil, 0o644)
	if s := fullDiskAccess("darwin", home); s != "granted" {
		t.Errorf("bookmarks readable: %s", s)
	}
}

func TestQuicklookNoop(t *testing.T) {
	f := bxNew(t)
	p := f.write("a.txt", "x")
	var r map[string]any
	if code := f.do("POST", "/api/quicklook", map[string]any{"paths": []string{p}}, &r); code != 200 || r["ok"] != true || r["noop"] != true {
		t.Fatalf("%d %v", code, r)
	}
	if code := f.do("POST", "/api/quicklook", map[string]any{"paths": []string{}}, &r); code != 400 {
		t.Errorf("empty %d", code)
	}
	if code := f.do("POST", "/api/quicklook", map[string]any{"paths": []string{filepath.Join(f.root, "missing")}}, &r); code != 404 {
		t.Errorf("missing %d", code)
	}
}

func TestQuicklookDarwin(t *testing.T) {
	dir := t.TempDir()
	logf := filepath.Join(dir, "calls")
	bin := filepath.Join(dir, "qlmanage")
	os.WriteFile(bin, []byte("#!/bin/sh\necho \"$*\" >> "+logf+"\nexec sleep 30\n"), 0o755)
	oldBin, oldOS := quicklookBin, quicklookGOOS
	quicklookBin, quicklookGOOS = bin, "darwin"
	defer func() { quicklookBin, quicklookGOOS = oldBin, oldOS }()
	root := t.TempDir()
	api := New(Options{Platform: &fakePlatform{}, Home: root, ConfigDir: t.TempDir()})
	f := &bxFix{t: t, root: root, api: api}
	a := f.write("a.txt", "x")
	b := f.write("b.txt", "y")
	zp := makeZip(t, filepath.Join(root, "z.zip"), []arcEnt{{name: "in.txt", body: "zip"}})

	waitCalls := func(n int) {
		t.Helper()
		for i := 0; i < 100; i++ {
			if b, _ := os.ReadFile(logf); strings.Count(string(b), "\n") >= n {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("fake qlmanage didn't run %d time(s) within 5 s", n)
	}
	var r map[string]any
	if code := f.do("POST", "/api/quicklook", map[string]any{"paths": []string{a, b}}, &r); code != 200 || r["ok"] != true || r["noop"] != nil {
		t.Fatalf("%d %v", code, r)
	}
	waitCalls(1)
	st := api.quicklookState()
	first := st.cmd
	if first == nil {
		t.Fatal("not started")
	}
	// same selection again → toggles the panel closed
	if f.do("POST", "/api/quicklook", map[string]any{"paths": []string{a, b}}, &r); r["closed"] != true {
		t.Fatalf("toggle %v", r)
	}
	select {
	case <-st.done:
	case <-time.After(3 * time.Second):
		t.Fatal("panel process not terminated")
	}
	// archive member is extracted to a temp file
	if code := f.do("POST", "/api/quicklook", map[string]any{"paths": []string{zp + "!/in.txt"}}, &r); code != 200 {
		t.Fatalf("archive %d %v", code, r)
	}
	waitCalls(2) // let the fake log its argv
	// a different selection replaces the panel
	r = nil
	f.do("POST", "/api/quicklook", map[string]any{"paths": []string{a}}, &r)
	if r["closed"] != nil || st.key != a {
		t.Fatalf("replace %v %q", r, st.key)
	}
	waitCalls(3)
	syscallKillGroup(st)
	calls, _ := os.ReadFile(logf)
	lines := strings.Split(strings.TrimSpace(string(calls)), "\n")
	if len(lines) != 3 || lines[0] != "-p "+a+" "+b || !strings.HasSuffix(lines[1], "/in.txt") || lines[2] != "-p "+a {
		t.Fatalf("calls %q", lines)
	}
}

// TestQuicklookArchiveCopiesRemoved: the copy of an archive member shown in
// Quick Look lives as long as its panel. It is removed when the panel
// closes or is replaced, at clean shutdown (Close) if the panel is still
// open, and by the start-up sweep when a crash left it behind.
func TestQuicklookArchiveCopiesRemoved(t *testing.T) {
	dir := t.TempDir()
	logf := filepath.Join(dir, "calls")
	bin := filepath.Join(dir, "qlmanage")
	os.WriteFile(bin, []byte("#!/bin/sh\necho \"$*\" >> "+logf+"\nexec sleep 30\n"), 0o755)
	oldBin, oldOS := quicklookBin, quicklookGOOS
	quicklookBin, quicklookGOOS = bin, "darwin"
	defer func() { quicklookBin, quicklookGOOS = oldBin, oldOS }()
	root := t.TempDir()
	api := New(Options{Platform: &fakePlatform{}, Home: root, ConfigDir: t.TempDir()})
	f := &bxFix{t: t, root: root, api: api}
	a := f.write("a.txt", "x")
	zp := makeZip(t, filepath.Join(root, "z.zip"), []arcEnt{{name: "in.txt", body: "zip"}})
	st := api.quicklookState()
	defer syscallKillGroup(st)

	// lastCopy waits for the n-th qlmanage call and returns the extracted
	// file it was given.
	lastCopy := func(n int) string {
		t.Helper()
		for i := 0; i < 100; i++ {
			b, _ := os.ReadFile(logf)
			if lines := strings.Split(strings.TrimSpace(string(b)), "\n"); len(lines) >= n && b != nil {
				return strings.TrimPrefix(lines[n-1], "-p ")
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("fake qlmanage didn't run %d time(s) within 5 s", n)
		return ""
	}
	gone := func(p string) bool {
		for i := 0; i < 60; i++ {
			if _, err := os.Stat(p); os.IsNotExist(err) {
				return true
			}
			time.Sleep(50 * time.Millisecond)
		}
		return false
	}

	var r map[string]any
	if code := f.do("POST", "/api/quicklook", map[string]any{"paths": []string{zp + "!/in.txt"}}, &r); code != 200 {
		t.Fatalf("archive %d %v", code, r)
	}
	first := lastCopy(1)
	if b, err := os.ReadFile(first); err != nil || string(b) != "zip" || !strings.HasPrefix(filepath.Base(filepath.Dir(first)), "strom-ql-") {
		t.Fatalf("extracted copy %q: %q %v", first, b, err)
	}
	// another selection replaces the panel: the old copy goes with it
	f.do("POST", "/api/quicklook", map[string]any{"paths": []string{a}}, &r)
	lastCopy(2)
	if !gone(filepath.Dir(first)) {
		t.Error("the copy stayed after its Quick Look panel was replaced")
	}
	// the same member again, then a clean shutdown with the panel open
	f.do("POST", "/api/quicklook", map[string]any{"paths": []string{zp + "!/in.txt"}}, &r)
	second := lastCopy(3)
	if second == first || !exists(second) {
		t.Fatalf("second copy %q (first %q)", second, first)
	}
	api.Close()
	if exists(filepath.Dir(second)) {
		t.Error("Close did not remove the Quick Look copy")
	}

	// leftovers of a crashed run are swept at start-up when old enough
	tmp := t.TempDir()
	old := filepath.Join(tmp, "strom-ql-old")
	fresh := filepath.Join(tmp, "strom-ql-new")
	for _, d := range []string{old, fresh} {
		os.MkdirAll(d, 0o700)
	}
	past := time.Now().Add(-48 * time.Hour)
	os.Chtimes(old, past, past)
	if n := SweepOpenTemps(tmp, openTempMaxAge); n != 1 || exists(old) || !exists(fresh) {
		t.Errorf("sweep removed %d; old=%v fresh=%v", n, exists(old), exists(fresh))
	}
}

func syscallKillGroup(st *qlState) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.cmd != nil && st.cmd.Process != nil {
		st.cmd.Process.Kill()
	}
}

func TestQuitEndpoint(t *testing.T) {
	f := bxNew(t)
	var r map[string]any
	if code := f.do("POST", "/api/quit", map[string]any{}, &r); code != 501 {
		t.Fatalf("without handler %d", code)
	}
	quit := make(chan struct{})
	f.api.SetQuitHandler(func() { close(quit) })
	if code := f.do("POST", "/api/quit", map[string]any{}, &r); code != 200 || r["ok"] != true {
		t.Fatalf("%d %v", code, r)
	}
	select {
	case <-quit:
	case <-time.After(2 * time.Second):
		t.Fatal("quit handler not called")
	}
	if code := f.do("GET", "/api/quit", nil, nil); code != 405 {
		t.Errorf("GET %d", code)
	}
}

func TestRemoteWithoutWindow(t *testing.T) {
	f := bxNew(t)
	dir := filepath.Join(f.root, "d")
	os.Mkdir(dir, 0o755)
	var r map[string]any
	f.do("POST", "/api/remote", map[string]any{"cmd": "open", "path": dir}, &r)
	if r["clients"] != float64(0) || r["queued"] != true || r["launched"] != false {
		t.Fatalf("no launcher %v", r)
	}
	launched := make(chan struct{}, 4)
	f.api.SetWindowLauncher(func() { launched <- struct{}{} })
	r = nil
	f.do("POST", "/api/remote", map[string]any{"cmd": "reveal", "path": dir}, &r)
	r = nil
	f.do("POST", "/api/remote", map[string]any{"cmd": "reveal", "path": dir}, &r) // debounced
	if r["launched"] != true {
		t.Fatalf("launch %v", r)
	}
	time.Sleep(100 * time.Millisecond)
	if len(launched) != 1 {
		t.Fatalf("launcher called %d times", len(launched))
	}
	// the queued events reach the next window
	ch := f.api.eventHub().subscribe()
	defer f.api.eventHub().unsubscribe(ch)
	if len(ch) != 3 {
		t.Fatalf("queued events %d", len(ch))
	}
	first := string(<-ch)
	if !strings.Contains(first, `"type":"open"`) || !strings.Contains(first, dir) {
		t.Fatalf("event %s", first)
	}
}
