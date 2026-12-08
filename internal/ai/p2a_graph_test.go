package ai

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"strom/internal/mind"
)

// capturingOllama records every chat prompt it receives.
func capturingOllama(t *testing.T, answer string) (*fakeServer, func() string) {
	var mu sync.Mutex
	var all []string
	f := newFake(t, func(w http.ResponseWriter, r *http.Request, body map[string]any, n int) {
		switch r.URL.Path {
		case "/api/tags":
			writeJ(w, map[string]any{"models": []any{}})
		case "/api/embed":
			in, _ := body["input"].([]any)
			v := [][]float32{}
			for range in {
				v = append(v, []float32{1, 0})
			}
			writeJ(w, map[string]any{"embeddings": v})
		case "/api/chat":
			mu.Lock()
			all = append(all, r.URL.Path+" "+rawMessages(body))
			mu.Unlock()
			writeJ(w, map[string]any{"message": map[string]any{"content": answer}})
		}
	})
	return f, func() string { mu.Lock(); defer mu.Unlock(); return strings.Join(all, "\n---\n") }
}

func rawMessages(body map[string]any) string {
	var b strings.Builder
	msgs, _ := body["messages"].([]any)
	for _, m := range msgs {
		if mm, ok := m.(map[string]any); ok {
			b.WriteString(mm["content"].(string))
			b.WriteString("\n")
		}
	}
	return b.String()
}

var offFiles = map[string]string{
	"Vault/QUARTZ-77 plan.txt":  "quartz plan",
	"Vault/QUARTZ-77 notes.txt": "quartz notes",
	"Vault/QUARTZ-77 draft.txt": "quartz draft",
}

// B-03: entities, labels, decisions and folders derived from an Off folder
// never reach the Ask or garden model.
func TestOffFolderNamesNeverInPromptsB03(t *testing.T) {
	f, prompts := capturingOllama(t, `{"text":"x"}`)
	m, s, root := mindFixtureFiles(t, f.URL, offFiles)
	vault := filepath.Join(root, "Vault")
	// control: with the folder at Local the entity is in the vocabulary
	s.Privacy.Set(vault, LevelLocal)
	if _, err := MindAsk(context.Background(), s, m, "plans", nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(prompts(), "QUARTZ-77") {
		t.Fatalf("control failed: the entity should be visible while the folder is Local\n%s", prompts())
	}
	// a proposal about an Off file (its title carries the file name)
	added, err := m.AddProposals([]mind.Proposal{{Kind: "name", Title: "Rename QUARTZ-77 plan.txt", Targets: []string{filepath.Join(vault, "QUARTZ-77 plan.txt")}, NewName: "plan.txt", Confidence: 0.9}}, "gardener")
	if err != nil || len(added) != 1 {
		t.Fatalf("proposal not added: %v %v", added, err)
	}
	if raw0, _, _ := (&mindGarden{m: m, s: s}).Digest(50); !strings.Contains(string(raw0), "QUARTZ-77 plan.txt") { // the engine writes the title itself
		t.Fatalf("control failed: decision title missing while Local\n%s", raw0)
	}
	// Off: nothing derived from it
	s.Privacy.Set(vault, LevelOff)
	before := len(prompts())
	if _, err := MindAsk(context.Background(), s, m, "plans", nil); err != nil {
		t.Fatal(err)
	}
	g := &mindGarden{m: m, s: s}
	raw, known, paths := g.Digest(50)
	ask := prompts()[before:]
	if !strings.Contains(string(raw), "TESTCO-12") || !strings.Contains(ask, "TESTCO-12") {
		t.Fatalf("allowed data should still be there:\n%s\n%s", raw, ask)
	}
	for _, text := range []string{ask, string(raw)} {
		for _, bad := range []string{"QUARTZ", "Quartz", "quartz", "Vault", "Secret"} {
			if strings.Contains(text, bad) {
				t.Errorf("Off-folder data %q in a prompt:\n%s", bad, text)
			}
		}
	}
	for k := range known {
		if strings.Contains(k, "QUARTZ") || strings.Contains(k, "Vault") {
			t.Errorf("known id %q derives from an Off folder", k)
		}
	}
	for _, p := range paths {
		if strings.Contains(p, "Vault") {
			t.Errorf("Off folder in the privacy/log paths: %s", p)
		}
	}
	// the Off root itself is not listed to the model
	s.Privacy.Set(root, LevelOff)
	s.Privacy.Set(vault, "inherit")
	before = len(prompts())
	MindAsk(context.Background(), s, m, "plans", nil)
	if strings.Contains(prompts()[before:], root) {
		t.Error("an Off root is listed in the Ask prompt")
	}
}

// B-09: the transparency log names the real source folders of an Ask prompt.
func TestLogListsSourceFoldersB09(t *testing.T) {
	f, _ := capturingOllama(t, `{"text":"x"}`)
	m, s, root := mindFixtureFiles(t, f.URL, offFiles)
	s.Privacy.Set(filepath.Join(root, "Vault"), LevelLocal)
	if _, err := MindAsk(context.Background(), s, m, "plans", nil); err != nil {
		t.Fatal(err)
	}
	es := s.Log.Read(LogFilter{Task: TaskAsk})
	if len(es) == 0 {
		t.Fatal("no log entry")
	}
	var got []string
	got = append(got, es[0].Paths...)
	has := func(p string) bool {
		for _, x := range got {
			if x == p {
				return true
			}
		}
		return false
	}
	if !has(filepath.Join(root, "Vault")) || !has(filepath.Join(root, "Testco")) {
		t.Errorf("log paths %v should list the folders the vocabulary came from", got)
	}
	if es[0].Locality != LocThisMac {
		t.Errorf("locality %q", es[0].Locality)
	}
}

// Local folder content only goes to this-Mac providers: with the entity from
// a Local folder, a network provider is refused for the Ask prompt.
func TestAskVocabularyLevelFollowsSources(t *testing.T) {
	f, _ := capturingOllama(t, `{"text":"x"}`)
	m, s, root := mindFixtureFiles(t, f.URL, offFiles)
	for _, d := range []string{"Testco", "Misc", "Vault"} {
		s.Privacy.Set(filepath.Join(root, d), LevelCloud)
	}
	s.Privacy.Set(root, LevelCloud)
	g := &mindGarden{m: m, s: s}
	_, _, paths := g.Digest(50)
	if lvl := s.Privacy.MinLevel(paths); lvl != LevelCloud {
		t.Fatalf("all-cloud sources should allow cloud, got %s (%v)", lvl, paths)
	}
	s.Privacy.Set(filepath.Join(root, "Vault"), LevelLocal)
	_, _, paths = g.Digest(50)
	if lvl := s.Privacy.MinLevel(paths); lvl != LevelLocal {
		t.Errorf("a Local folder behind an entity must make the request Local, got %s (%v)", lvl, paths)
	}
}

// B-04: a label prompt built from several files is gated by all of them.
func TestExtractJSONPathsUsesMostRestrictiveB04(t *testing.T) {
	cloud := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, _ int) {
		writeJ(w, map[string]any{"content": []map[string]any{{"type": "tool_use", "input": map[string]any{"label": "L"}}}})
	})
	local := ollamaFake(t, `{"label":"local"}`)
	s := newTestService(t)
	s.SetKey(ProvAnthropic, "k")
	mustSettings(t, s, `{"providers":{"anthropic":{"enabled":true,"baseURL":"`+cloud.URL+`"},"ollama":{"baseURL":"`+local.URL+`"}},
		"routing":{"label":{"provider":"anthropic","fallback":["ollama"]}}}`)
	root := t.TempDir()
	c, l := filepath.Join(root, "c"), filepath.Join(root, "l")
	s.Privacy.Set(c, LevelCloud)
	s.Privacy.Set(l, LevelLocal)
	mm := &MindModels{S: s}
	schema := map[string]any{"type": "object", "required": []any{"label"}, "properties": map[string]any{"label": map[string]any{"type": "string"}}}
	var out struct{ Label string }
	if err := mm.ExtractJSONPaths(context.Background(), []string{filepath.Join(c, "a"), filepath.Join(l, "b")}, "label", "s", "u", schema, &out); err != nil {
		t.Fatal(err)
	}
	if cloud.count.Load() != 0 || out.Label != "local" {
		t.Errorf("a Local member must keep the label prompt off the cloud (cloud calls %d, label %q)", cloud.count.Load(), out.Label)
	}
	if err := mm.ExtractJSON(context.Background(), filepath.Join(c, "a"), "label", "s", "u", schema, &out); err != nil || cloud.count.Load() != 1 {
		t.Errorf("single Cloud file should still reach the cloud: %v %d", err, cloud.count.Load())
	}
	_ = mind.ErrNoModel
}

// B-03, shared names: an entity that also occurs in an Off folder stays in
// the vocabulary through its allowed files; nothing else from the Off folder
// reaches a prompt, and the count covers the allowed files only.
func TestSharedEntityKeptThroughAllowedFilesB03(t *testing.T) {
	f, prompts := capturingOllama(t, `{"text":"x"}`)
	m, s, root := mindFixtureFiles(t, f.URL, map[string]string{
		"Vault/TESTCO-12 zebrafile.txt": "testco private",
	})
	s.Privacy.Set(filepath.Join(root, "Vault"), LevelOff)
	before := len(prompts()) // indexing prompts from before the folder was Off do not count
	if _, err := MindAsk(context.Background(), s, m, "plans", nil); err != nil {
		t.Fatal(err)
	}
	raw, _, paths := (&mindGarden{m: m, s: s}).Digest(50)
	for _, text := range []string{prompts()[before:], string(raw)} {
		if !strings.Contains(text, "TESTCO-12") {
			t.Fatalf("an entity with allowed files must stay in the prompt:\n%s", text)
		}
		for _, bad := range []string{"zebrafile", "Vault"} {
			if strings.Contains(text, bad) {
				t.Errorf("Off-folder data %q in a prompt:\n%s", bad, text)
			}
		}
	}
	for _, p := range paths {
		if strings.Contains(p, "Vault") {
			t.Errorf("Off folder in the privacy/log paths: %s", p)
		}
	}
	allow := func(p string) bool { return s.Privacy.Level(p) != LevelOff }
	ents, _ := m.EntitiesFor("", 50, allow)
	for _, e := range ents {
		if e.Name == "TESTCO-12" && e.Count != 2 {
			t.Errorf("count must cover allowed files only: got %d, want 2", e.Count)
		}
	}
}
