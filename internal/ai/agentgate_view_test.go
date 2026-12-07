package ai

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"strom/internal/store"
)

// writeFile writes b to path (the test fails when it can't).
func writeFile(t *testing.T, path string, b []byte) {
	t.Helper()
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

// sameFiles fails when a file in dir differs from want (name → content;
// "" = must not exist) or a file not listed is there.
func sameFiles(t *testing.T, dir string, want map[string][]byte) {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		if _, ok := want[e.Name()]; !ok {
			t.Errorf("the view wrote %s", e.Name())
		}
	}
	for name, b := range want {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || !bytes.Equal(got, b) {
			t.Errorf("%s changed: %q %v, want %q", name, got, err, b)
		}
	}
}

// The agent gate's view reads privacy.json itself (the ai package owns the
// document) and decides by identity like the evaluator Strom Mind uses:
// another spelling of an Off folder on a volume that ignores case and
// normalisation is Off. The view never changes anything on disk.
func TestPrivacyViewDecidesByIdentity(t *testing.T) {
	f := newFakeFS(nfcFold)
	f.add("/Docs", true)
	f.add("/Docs/Finance", true)
	f.add("/Docs/Finance/salary.txt", false)
	f.add("/Docs/Café", true)
	f.add("/Docs/Café/menu.txt", false)
	f.add("/Docs/public.txt", false)
	dir := t.TempDir()
	path := filepath.Join(dir, "privacy.json")
	doc := []byte(`{"folders":{"/Docs":"cloud","/Docs/Finance":"off","/Docs/Café":"local",` +
		`"relative":"cloud","/Docs/Bad":"public"}}`)
	writeFile(t, path, doc)
	p := loadPrivacyView(path, f.ops())
	wantLevel(t, p, "/Docs/public.txt", LevelCloud)
	wantLevel(t, p, "/Docs/Finance/salary.txt", LevelOff)
	wantLevel(t, p, "/Docs/finance/salary.txt", LevelOff)
	wantLevel(t, p, "/Docs/FINANCE", LevelOff)
	wantLevel(t, p, "/Docs/Café/menu.txt", LevelLocal) // decomposed e + accent
	if got := len(p.List()); got != 3 {
		t.Errorf("view keeps %d folders, want the 3 valid ones", got)
	}
	if err := p.Set("/Docs/Finance", LevelCloud); err == nil || !strings.Contains(err.Error(), "cannot change") {
		t.Fatalf("Set on a view: %v", err)
	}
	if err := p.ResetFailClosed(); err == nil {
		t.Fatal("ResetFailClosed on a view must refuse")
	}
	// identities are looked at again after identityTTL: still nothing written
	f.advance(2 * identityTTL)
	wantLevel(t, p, "/Docs/finance/salary.txt", LevelOff)
	sameFiles(t, dir, map[string][]byte{"privacy.json": doc})
}

// privacy.json that can't be used fails the view closed, without moving the
// damaged file aside or reporting it (that is the owner's job); with a
// usable previous copy the view uses that copy.
func TestPrivacyViewDamagedFile(t *testing.T) {
	f := newFakeFS(nfcFold)
	f.add("/Docs", true)
	f.add("/Docs/Finance", true)
	dir := t.TempDir()
	path := filepath.Join(dir, "privacy.json")
	bad := []byte(`{"folders":`)
	writeFile(t, path, bad)
	p := loadPrivacyView(path, f.ops())
	if !p.FailClosed() {
		t.Fatal("a damaged privacy.json with no previous copy must fail the view closed")
	}
	wantLevel(t, p, "/Docs", LevelOff)
	if _, ok := store.IssueOf(path); ok {
		t.Error("the view reported an issue (only the owner does)")
	}
	sameFiles(t, dir, map[string][]byte{"privacy.json": bad})

	prev := []byte(`{"v":1,"folders":{"/Docs":"cloud","/Docs/Finance":"off"}}`)
	writeFile(t, store.BackupPath(path), prev)
	p = loadPrivacyView(path, f.ops())
	if p.FailClosed() {
		t.Fatal("the previous copy is usable")
	}
	wantLevel(t, p, "/Docs", LevelCloud)
	wantLevel(t, p, "/docs/finance", LevelOff)
	sameFiles(t, dir, map[string][]byte{"privacy.json": bad, "privacy.json.bak": prev})

	// the owner reported the settings as failing closed: the view follows
	writeFile(t, path, prev)
	store.Report(path, privacySpec.Name, true, store.Issue{Kind: store.KindFailClosed, Message: "test"})
	t.Cleanup(func() { store.Clear(path) })
	if p = loadPrivacyView(path, f.ops()); !p.FailClosed() {
		t.Fatal("a reported fail-closed state must fail the view closed")
	}
}
