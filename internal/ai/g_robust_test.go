package ai

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"strom/internal/mind"
)

// ---------------------------------------------------------------- model failures (WP G)

func TestModelFailedClassification(t *testing.T) {
	if !modelFailed(&ChainError{Task: TaskEmbed, Failed: true}) || modelFailed(&ChainError{Task: TaskEmbed}) {
		t.Error("ChainError.Failed")
	}
	if !modelFailed(fmt.Errorf("x: %w", context.DeadlineExceeded)) || modelFailed(ErrNoModel) || modelFailed(nil) {
		t.Error("deadline / no model")
	}
	e := &mindModelError{&ChainError{Failed: true}}
	if !errors.Is(e, mind.ErrModelFailed) || !errors.Is(e, mind.ErrNoModel) {
		t.Error("mindModelError must match ErrModelFailed and ErrNoModel")
	}
}

// A model server that answers with errors is a failure Mind retries; a
// folder that is Off is not.
func TestMindModelsReportFailures(t *testing.T) {
	down := newFake(t, func(w http.ResponseWriter, r *http.Request, body map[string]any, n int) {
		http.Error(w, "overloaded", http.StatusInternalServerError)
	})
	_, s, root := mindFixture(t, down.URL)
	mustSettings(t, s, `{"routing":{"embed":{"provider":"ollama","fallback":[]},"extract":{"provider":"ollama","fallback":[]}}}`)
	mm := &MindModels{S: s}
	_, _, err := mm.Embed(context.Background(), filepath.Join(root, "Testco", "a.txt"), []string{"x"})
	if !errors.Is(err, mind.ErrModelFailed) || !errors.Is(err, mind.ErrNoModel) {
		t.Errorf("embed against a failing server: %v", err)
	}
	var out map[string]any
	err = mm.ExtractJSON(context.Background(), filepath.Join(root, "Testco", "a.txt"), "extract", "s", "u", map[string]any{"type": "object"}, &out)
	if !errors.Is(err, mind.ErrModelFailed) {
		t.Errorf("extract against a failing server: %v", err)
	}
	if _, _, err := mm.Embed(context.Background(), filepath.Join(root, "Secret", "a.txt"), []string{"x"}); err == nil || errors.Is(err, mind.ErrModelFailed) {
		t.Errorf("off folder: %v (no retry for privacy)", err)
	}
}

// ---------------------------------------------------------------- hard links (1.2.0 backlog)

func TestPrivacyHardLinkDoesNotLeak(t *testing.T) {
	dir := t.TempDir()
	off := filepath.Join(dir, "Private")
	shared := filepath.Join(dir, "Shared")
	os.MkdirAll(off, 0o755)
	os.MkdirAll(shared, 0o755)
	secret := filepath.Join(off, "salary.txt")
	os.WriteFile(secret, []byte("secret"), 0o644)
	plain := filepath.Join(shared, "plain.txt")
	os.WriteFile(plain, []byte("plain"), 0o644)
	p := NewPrivacy(filepath.Join(dir, "privacy.json"))
	p.Set(off, LevelOff)
	p.Set(shared, LevelCloud)
	wantLevel(t, p, plain, LevelCloud)
	link := filepath.Join(shared, "copy.txt")
	if err := os.Link(secret, link); err != nil {
		t.Skip("no hard links:", err)
	}
	if fi, _ := os.Lstat(link); fi != nil {
		if n, _, ok := linkInfo(fi); !ok || n < 2 {
			t.Skip("link count not reported")
		}
	}
	wantLevel(t, p, link, LevelOff)
	if e := p.Effective(link); e.Source != off {
		t.Errorf("source %+v", e)
	}
	// a file with one link keeps its folder's level
	wantLevel(t, p, plain, LevelCloud)
	// the link removed: the remaining file is a single file again
	os.Remove(link)
	wantLevel(t, p, secret, LevelOff)
}

// ---------------------------------------------------------------- outdated model names (1.2.0 backlog)

func TestModelWarnings(t *testing.T) {
	for model, want := range map[string]string{
		"claude-sonnet-4-5":          "retired",
		"claude-sonnet-4-5-20250929": "retired",
		"claude-sonnet-4-20250514":   "retired",
		"claude-opus-4-1":            "retired",
		"claude-opus-4":              "retired",
		"claude-3-haiku-20240307":    "retired",
		"claude-3-5-sonnet-latest":   "retired",
		"claude-2.1":                 "retired",
		"claude-opus-4-5":            "deprecated",
		"CLAUDE-OPUS-4-5-20251101":   "deprecated",
		"claude-sonnet-5-5":          "",
		"claude-haiku-5-5":           "",
		"claude-opus-4-8":            "",
		"claude-sonnet-4-6":          "",
		"":                           "",
	} {
		l, ok := anthropicStatus(model)
		if got := map[bool]string{true: l.status, false: ""}[ok]; got != want {
			t.Errorf("%q: %q, want %q", model, got, want)
		}
	}
	if l, _ := anthropicStatus("claude-3-haiku-20240307"); l.suggest != "claude-haiku-5-5" {
		t.Errorf("haiku successor %q", l.suggest)
	}
	set := Settings{Providers: map[string]ProviderConfig{ProvAnthropic: {ChatModel: "claude-sonnet-4-5", SmartModel: "claude-opus-4-5", EmbedModel: ""}},
		Routing: map[string]Route{"garden": {Provider: ProvAnthropic, Model: "claude-3-opus-20240229"}, "chat": {Provider: ProvOllama, Model: "claude-3-opus"}}}
	ws := ModelWarnings(set)
	if len(ws) != 3 {
		t.Fatalf("warnings %+v", ws)
	}
	fields := []string{ws[0].Field, ws[1].Field, ws[2].Field}
	if strings.Join(fields, ",") != "providers.anthropic.chatModel,providers.anthropic.smartModel,routing.garden.model" {
		t.Errorf("fields %v", fields)
	}
	if !strings.Contains(ws[1].Message, "2027-01-22") || ws[0].Suggest != "claude-sonnet-5-5" || ws[2].Status != "retired" {
		t.Errorf("warnings %+v", ws)
	}
	if ws := ModelWarnings(DefaultSettings()); len(ws) != 0 {
		t.Errorf("defaults flagged: %+v", ws)
	}
}
