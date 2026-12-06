package ai

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"strom/internal/store"
)

func newServiceIn(t *testing.T, dir string) *Service {
	t.Helper()
	s := New(Options{Dir: dir, Keys: NewFileKeys(dir + "/keys.json"),
		Hardware: StaticProbe{MemBytes: 16 * gib, AppleSilicon: true, OS: "darwin"},
		Power:    staticPower{IdleSeconds: 1000, BatteryPercent: -1}, Timeout: 2 * time.Second})
	t.Cleanup(s.Close)
	return s
}

// AD-3: privacy.json that can't be read and has no usable previous copy
// fails closed: every path is Off, Strom Mind's load policy says no, Set is
// refused, and the banner issue is there until the owner starts over.
func TestPrivacyFailsClosed(t *testing.T) {
	dir := t.TempDir()
	docs := filepath.Join(t.TempDir(), "Documents")
	os.MkdirAll(docs, 0o755)
	os.WriteFile(filepath.Join(dir, "privacy.json"), []byte(`{"folders":{"`+docs+`":"cloud"`), 0o600) // torn
	s := newServiceIn(t, dir)
	p := s.Privacy
	if !p.FailClosed() {
		t.Fatal("not fail-closed")
	}
	if l := p.Level(docs); l != LevelOff {
		t.Fatalf("level %s", l)
	}
	if l := p.MinLevel(nil); l != LevelOff {
		t.Fatalf("min level %s", l)
	}
	if lp := (&LoadPolicy{S: s}); lp.MayRun(PriorityNew) {
		t.Fatal("Strom Mind not paused")
	}
	if err := p.Set(docs, LevelCloud); err == nil {
		t.Fatal("Set accepted while fail-closed")
	}
	is, ok := store.IssueOf(filepath.Join(dir, "privacy.json"))
	if !ok || is.Kind != store.KindFailClosed || !strings.Contains(is.Message, "agents see nothing") {
		t.Fatalf("issue %+v", is)
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "privacy.json.corrupt-*")); len(m) != 1 {
		t.Fatalf("damaged file not kept: %v", m)
	}
	// the owner starts over: default levels, Mind may run, issue gone
	if err := p.ResetFailClosed(); err != nil {
		t.Fatal(err)
	}
	if p.FailClosed() || p.Level(docs) != DefaultLevel {
		t.Fatalf("after reset: %v %s", p.FailClosed(), p.Level(docs))
	}
	if lp := (&LoadPolicy{S: s}); !lp.MayRun(PriorityNew) {
		t.Fatal("Strom Mind still paused")
	}
	if _, ok := store.IssueOf(filepath.Join(dir, "privacy.json")); ok {
		t.Fatal("issue kept after reset")
	}
	if err := p.Set(docs, LevelOff); err != nil {
		t.Fatal(err)
	}
}

// A damaged privacy.json with a good previous generation keeps every level.
func TestPrivacyRecoversFromBackup(t *testing.T) {
	dir := t.TempDir()
	root := t.TempDir()
	off := filepath.Join(root, "Private")
	os.MkdirAll(off, 0o755)
	p := NewPrivacy(filepath.Join(dir, "privacy.json"))
	if err := p.Set(root, LevelCloud); err != nil {
		t.Fatal(err)
	}
	if err := p.Set(off, LevelOff); err != nil { // previous generation: root cloud
		t.Fatal(err)
	}
	if err := p.Set(root, LevelLocal); err != nil { // previous generation: root cloud + Private off
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "privacy.json"), []byte("{"), 0o600)
	p2 := NewPrivacy(filepath.Join(dir, "privacy.json"))
	if p2.FailClosed() || p2.Level(off) != LevelOff || p2.Level(root) != LevelCloud {
		t.Fatalf("%v %s %s", p2.FailClosed(), p2.Level(off), p2.Level(root))
	}
	if is, _ := store.IssueOf(filepath.Join(dir, "privacy.json")); is.Kind != store.KindRecovered {
		t.Fatalf("issue %+v", is)
	}
}

// Files written before AD-3 (no version field) load unchanged; saving adds
// "version": 1. A privacy.json from a newer Strom is used but never written.
func TestAIStoresLegacyAndNewer(t *testing.T) {
	dir := t.TempDir()
	root := t.TempDir()
	os.WriteFile(filepath.Join(dir, "privacy.json"), []byte(`{"folders":{"`+root+`":"cloud"}}`), 0o600)
	os.WriteFile(filepath.Join(dir, "ai-settings.json"), []byte(`{"mcp":{"allowLocalOnlyForMCP":true}}`), 0o600)
	s := newServiceIn(t, dir)
	if s.Privacy.Level(root) != LevelCloud || !s.Settings().MCP.AllowLocalOnlyForMCP {
		t.Fatalf("legacy files not loaded: %s %+v", s.Privacy.Level(root), s.Settings().MCP)
	}
	mustSettings(t, s, `{"mcp":{"allowLocalOnlyForMCP":false}}`)
	var raw map[string]any
	b, _ := os.ReadFile(filepath.Join(dir, "ai-settings.json"))
	json.Unmarshal(b, &raw)
	if raw["version"] != 1.0 {
		t.Fatalf("no version: %s", b)
	}
	if _, err := os.Stat(filepath.Join(dir, "ai-settings.json.bak")); err != nil {
		t.Fatal("no previous generation kept")
	}

	newer := `{"version":5,"folders":{"` + root + `":"off"},"future":true}`
	pp := filepath.Join(t.TempDir(), "privacy.json")
	os.WriteFile(pp, []byte(newer), 0o600)
	p := NewPrivacy(pp)
	if p.FailClosed() || p.Level(root) != LevelOff {
		t.Fatalf("newer file: %v %s", p.FailClosed(), p.Level(root))
	}
	if err := p.Set(root, LevelCloud); err == nil {
		t.Fatal("newer privacy.json overwritten")
	}
	if b, _ := os.ReadFile(pp); string(b) != newer {
		t.Fatalf("changed: %s", b)
	}
}
