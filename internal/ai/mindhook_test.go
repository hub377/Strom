package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"strom/internal/mind"
)

// mindFixture creates a Mind over a small tree; its init hook installs the
// service from ForDir (pre-installed here with test options).
func mindFixture(t *testing.T, ollamaURL string) (*mind.Mind, *Service, string) {
	return mindFixtureFiles(t, ollamaURL, nil)
}

func mindFixtureFiles(t *testing.T, ollamaURL string, extra map[string]string) (*mind.Mind, *Service, string) {
	t.Helper()
	home := t.TempDir()
	root := filepath.Join(home, "Documents")
	files := map[string]string{
		"Testco/2026-03 Invoice TESTCO-12.txt":  "invoice for Testco project TESTCO-12",
		"Testco/2026-04 Contract TESTCO-12.txt": "contract Testco",
		"Misc/notes.txt":                        "loose notes",
		"Secret/diary.txt":                      "private",
	}
	for k, v := range extra {
		files[k] = v
	}
	for rel, body := range files {
		p := filepath.Join(root, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(body), 0o644)
	}
	dir := filepath.Join(t.TempDir(), "mind")
	s := New(Options{Dir: dir, Keys: NewFileKeys(filepath.Join(dir, "keys.json")),
		Hardware: StaticProbe{MemBytes: 16 * gib, AppleSilicon: true, OS: "darwin"},
		Power:    staticPower{IdleSeconds: 1000, BatteryPercent: -1}, Timeout: 2 * time.Second})
	Install(dir, s)
	t.Cleanup(func() { Forget(dir) })
	mustSettings(t, s, `{"providers":{"ollama":{"baseURL":"`+ollamaURL+`"}}}`)
	s.Privacy.Set(filepath.Join(root, "Secret"), LevelOff)
	m, err := mind.New(mind.Options{Dir: dir, Home: home, NoWatch: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.Close() })
	if _, err := m.UpdateSettings(mind.SettingsPatch{Roots: []string{root}}); err != nil {
		t.Fatal(err)
	}
	m.Scan()
	m.ProcessAll()
	return m, s, root
}

func TestMindModelsAdapter(t *testing.T) {
	f := ollamaFake(t, `{"summary":"An invoice.","doctype":"invoice","entities":[]}`)
	_, s, root := mindFixture(t, f.URL)
	mm := &MindModels{S: s}
	if ai, cloud := mm.Allowed(filepath.Join(root, "Secret", "diary.txt")); ai || cloud {
		t.Error("off folder allowed")
	}
	if ai, cloud := mm.Allowed(filepath.Join(root, "Testco", "x")); !ai || cloud {
		t.Error("local folder")
	}
	vecs, model, err := mm.Embed(context.Background(), filepath.Join(root, "Testco", "a.txt"), []string{"x"})
	if err != nil || model != "ollama:qwen3-embedding:0.6b" || len(vecs) != 1 {
		t.Errorf("embed %v %q %v", vecs, model, err)
	}
	if _, _, err := mm.Embed(context.Background(), filepath.Join(root, "Secret", "a"), []string{"x"}); err == nil {
		t.Error("embed in off folder")
	}
	// lexical fallback
	mustSettings(t, s, `{"routing":{"embed":{"provider":"lexical","fallback":[]}}}`)
	if _, model, _ := mm.Embed(context.Background(), "", []string{"x"}); model != mind.LexicalModelID {
		t.Errorf("lexical model id %q", model)
	}
	var out struct {
		Summary string `json:"summary"`
	}
	schema := map[string]any{"type": "object", "required": []any{"summary"}, "properties": map[string]any{"summary": map[string]any{"type": "string"}}}
	if err := mm.ExtractJSON(context.Background(), filepath.Join(root, "Testco", "a.txt"), "extract", "s", "u", schema, &out); err != nil || out.Summary != "An invoice." {
		t.Errorf("extract %+v %v", out, err)
	}
	// no model → mind.ErrNoModel
	mustSettings(t, s, `{"routing":{"extract":{"provider":"lexical","fallback":[]}}}`)
	if err := mm.ExtractJSON(context.Background(), "/x", "extract", "s", "u", schema, &out); !errorsIs(err, mind.ErrNoModel) {
		t.Errorf("no model err %v", err)
	}
	// nothing was ever sent for the off folder
	for _, r := range f.requests() {
		if strings.Contains(r.Raw, "diary") || strings.Contains(r.Raw, "Secret") {
			t.Errorf("off-folder data sent: %s %s", r.Path, r.Raw)
		}
	}
}

func TestGardenerValidation(t *testing.T) {
	var mu sync.Mutex
	var answers []string
	var prompts []string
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
			defer mu.Unlock()
			msgs, _ := body["messages"].([]any)
			last, _ := msgs[len(msgs)-1].(map[string]any)
			prompts = append(prompts, last["content"].(string))
			a := `{}`
			if len(answers) > 0 {
				a, answers = answers[0], answers[1:]
			}
			writeJ(w, map[string]any{"message": map[string]any{"content": a}})
		}
	})
	m, s, root := mindFixture(t, f.URL)
	// the digest the gardener sees: off folders are filtered out
	raw, known, paths := (&mindGarden{m: m, s: s}).Digest(50)
	if strings.Contains(string(raw), "Secret") {
		t.Fatalf("off folder in digest: %s", raw)
	}
	notes := filepath.Join(root, "Misc", "notes.txt")
	inv := filepath.Join(root, "Testco", "2026-03 Invoice TESTCO-12.txt")
	con := filepath.Join(root, "Testco", "2026-04 Contract TESTCO-12.txt")
	if !known[notes] && !known[inv] {
		t.Fatalf("digest knows no files: %v\n%s", known, raw)
	}
	if len(paths) == 0 || paths[0] != root {
		t.Errorf("privacy paths %v", paths)
	}
	if !known[notes] || !known["e:project:testco-12"] {
		t.Fatalf("digest: %s", raw)
	}
	target := notes
	_, _ = inv, con
	bad := `{"proposals":[{"kind":"place","title":"Move it","targets":["/nope/ghost.pdf"],"dest":"/nope","confidence":0.9}]}`
	good := `{"proposals":[
		{"kind":"link","title":"Link notes to TESTCO-12","targets":["` + target + `"],"to":"e:project:testco-12","confidence":0.8,"evidence":["mentions TESTCO"]},
		{"kind":"link","title":"Invented","targets":["/invented/file.txt"],"to":"e:x","confidence":0.9}]}`
	mu.Lock()
	answers, prompts = []string{bad, good}, nil
	mu.Unlock()
	mustSettings(t, s, `{"providers":{"ollama":{"baseURL":"`+f.URL+`"}}}`)
	run, err := s.Garden.Start()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Garden.Start(); err == nil {
		// may already have finished; only a concurrent start must fail
	}
	done, ok := s.Garden.Wait(run.ID, 5*time.Second)
	if !ok || done.State != StateDone {
		t.Fatalf("run %+v", done)
	}
	if done.Proposals != 1 || done.Rejected != 1 || done.Provider != ProvOllama || done.Model != "gemma4:12b" {
		t.Errorf("run %+v", done)
	}
	mu.Lock()
	if len(prompts) != 2 || !strings.Contains(prompts[1], "does not exist") {
		t.Errorf("retry hint missing: %d prompts", len(prompts))
	}
	mu.Unlock()
	var found bool
	for _, p := range m.Proposals("open", 100) {
		if p.CreatedBy == "gardener" {
			found = true
			if p.Kind != "link" || p.To != "e:project:testco-12" {
				t.Errorf("proposal %+v", p)
			}
		}
		for _, tg := range p.Targets {
			if strings.Contains(tg, "invented") || strings.Contains(tg, "ghost") {
				t.Errorf("invalid target reached the inbox: %+v", p)
			}
		}
	}
	if done.Proposals > 0 && !found {
		t.Error("gardener proposal not in inbox")
	}
	sum := s.Garden.Summary()
	if sum.LastRun == 0 || len(sum.Runs) != 1 || sum.Schedule != "weekly" || sum.NextRun == 0 {
		t.Errorf("summary %+v", sum)
	}
	// unit: validation rules
	k := map[string]bool{"/a": true, "/b": true, "/dir": true, "e:1": true}
	for _, c := range []struct {
		p    string
		want int
	}{
		{`{"proposals":[{"kind":"place","title":"t","targets":["/a"],"dest":"/dir","confidence":1}]}`, 1},
		{`{"proposals":[{"kind":"place","title":"t","targets":["/a"],"confidence":1}]}`, 0},
		{`{"proposals":[{"kind":"merge","title":"t","targets":["e:1"],"confidence":1}]}`, 0},
		{`{"proposals":[{"kind":"name","title":"t","targets":["/a"],"newName":"x/y","confidence":1}]}`, 0},
		{`{"proposals":[{"kind":"link","title":"t","targets":["/a","/b"],"to":"e:1","confidence":1}]}`, 1},
		{`{"proposals":[{"kind":"link","title":"t","targets":["/a"],"to":"e:404","confidence":1}]}`, 0},
		{`{"proposals":[{"kind":"entity","title":"t","targets":[],"entity":{"name":"Examplecorp","type":"customer"},"confidence":1}]}`, 1},
	} {
		ps, _, _ := ValidateGardenProposals(json.RawMessage(c.p), k, 20)
		if len(ps) != c.want {
			t.Errorf("%s → %d valid, want %d", c.p, len(ps), c.want)
		}
	}
}

func TestAskConverter(t *testing.T) {
	m, s, _ := mindFixture(t, ollamaFake(t).URL)
	f := ollamaFake(t, `{"entities":["Nonexistent Corp"],"text":"x"}`, `{"text":"invoice","from":"2026-03","to":"2026"}`)
	mustSettings(t, s, `{"providers":{"ollama":{"baseURL":"`+f.URL+`"}}}`)
	sq, err := MindAsk(context.Background(), s, m, "invoices since March", nil)
	if err != nil {
		t.Fatal(err)
	}
	if sq.Text != "invoice" || sq.From != "2026-03" || sq.To != "2026" || len(sq.Entities) != 0 {
		t.Errorf("query %+v", sq)
	}
	var chats []recorded
	for _, r := range f.requests() {
		if r.Path == "/api/chat" {
			chats = append(chats, r)
		}
	}
	if len(chats) != 2 || !strings.Contains(chats[1].Raw, "not in the known entity list") || !strings.Contains(chats[0].Raw, "Today:") {
		t.Errorf("ask prompts: %d", len(chats))
	}
	// through Mind.Ask (converter registered by the init hook)
	res, err := m.Ask(context.Background(), "invoices since March", 10)
	if err != nil {
		t.Fatal(err)
	}
	if res.Converter != "model" && len(res.Results) > 0 {
		t.Errorf("ask converter not used: %+v", res)
	}
	// invalid dates are rejected by the check
	f2 := ollamaFake(t, `{"from":"March"}`)
	mustSettings(t, s, `{"providers":{"ollama":{"baseURL":"`+f2.URL+`"}},"routing":{"ask":{"fallback":[]}}}`)
	if _, err := MindAsk(context.Background(), s, m, "since march", nil); err == nil {
		t.Error("bad date accepted")
	}
}

func errorsIs(err, target error) bool {
	for err != nil {
		if err == target {
			return true
		}
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}

// For a scoped client (an agent) the converter's vocabulary comes only from
// what the agent may see: no entity, person, thread or folder from other
// folders reaches the model (B1-b of the final review).
func TestAskConverterScopedVocabulary(t *testing.T) {
	f := ollamaFake(t, `{"text":"plan"}`)
	m, s, root := mindFixtureFiles(t, f.URL, map[string]string{
		"Mail/1.eml": "Message-ID: <q1@example.net>\r\nFrom: Alice Qzhidname <alice@qzhid.example.com>\r\nTo: frank@qzhid.example.org\r\n" +
			"Subject: Qzhidsubj budget\r\nDate: Mon, 02 Mar 2026 09:00:00 +0000\r\n\r\nHello\r\n",
		"Shared/Plan VISP-77.txt":    "visible plan VISP-77",
		"Shared/Plan VISP-77 v2.txt": "visible plan VISP-77 again",
		"Shared/Mail/2.eml":          "Message-ID: <v2@example.net>\r\nFrom: bob@vis.example.com\r\nTo: erin@vis.example.com\r\nSubject: Visthread plan\r\nDate: Tue, 03 Mar 2026 09:00:00 +0000\r\n\r\nPlan\r\n",
	})
	m.Scan()
	m.ProcessAll()
	shared := filepath.Join(root, "Shared")
	vis := mind.Visible(func(p string) bool { return p == shared || strings.HasPrefix(p, shared+string(filepath.Separator)) })
	if _, err := MindAsk(context.Background(), s, m, "plan", vis); err != nil {
		t.Fatal(err)
	}
	var prompt string
	for _, r := range f.requests() {
		if r.Path == "/api/chat" {
			prompt = r.Raw
		}
	}
	if prompt == "" {
		t.Fatal("no prompt sent")
	}
	low := strings.ToLower(prompt)
	for _, bad := range []string{"qzhid", "testco", "@vis.example.com", "visthread", filepath.Join(root, "Mail"), filepath.Join(root, "Testco")} {
		if strings.Contains(low, strings.ToLower(bad)) {
			t.Errorf("the scoped vocabulary holds %q: %.800s", bad, prompt)
		}
	}
	if !strings.Contains(prompt, "VISP-77") {
		t.Errorf("the agent's own entity is missing from the vocabulary: %.800s", prompt)
	}
	// the owner's vocabulary is the whole graph as before
	if _, err := MindAsk(context.Background(), s, m, "plan", nil); err != nil {
		t.Fatal(err)
	}
	all := f.requests()
	if last := all[len(all)-1].Raw; !strings.Contains(strings.ToLower(last), "testco") {
		t.Errorf("owner vocabulary: %.500s", last)
	}
}

// An agent whose folders hold no Mind root and no file behind the
// vocabulary gives the request no privacy paths: the model is not asked
// (never at the level of "/"), and Mind.Ask falls back to keywords.
func TestAskConverterScopedWithoutPathsUsesKeywords(t *testing.T) {
	f := ollamaFake(t, `{"text":"plan"}`)
	m, s, root := mindFixture(t, f.URL)
	empty := filepath.Join(root, "Nothing here")
	vis := mind.Visible(func(p string) bool { return p == empty || strings.HasPrefix(p, empty+string(filepath.Separator)) })
	before := len(f.requests()) // the fixture's indexing asked the model already
	if _, err := MindAsk(context.Background(), s, m, "plan", vis); !errors.Is(err, mind.ErrNoModel) {
		t.Fatalf("scoped ask without paths: %v", err)
	}
	res, err := m.Ask(context.Background(), "plan", 10, vis)
	if err != nil || res.Converter != "keyword" {
		t.Fatalf("Mind.Ask: %v %+v", err, res)
	}
	for _, r := range f.requests()[before:] {
		if r.Path == "/api/chat" {
			t.Errorf("the model was asked: %.300s", r.Raw)
		}
	}
}
