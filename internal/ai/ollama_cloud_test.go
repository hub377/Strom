package ai

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// Ollama's cloud models ("…-cloud" or ":cloud" tags, and models /api/tags
// lists with remote_host) are served through the local Ollama, which passes
// the prompt on to a hosted service. Such a step is a cloud step: Local
// folders are refused, the cloud budget counts it and the log says cloud.
// The same holds for an OpenAI-compatible server on this Mac (Ollama's /v1).
func TestOllamaCloudModelIsCloud(t *testing.T) {
	asked := map[string]int{}
	fake := newFake(t, func(w http.ResponseWriter, r *http.Request, body map[string]any, n int) {
		switch r.URL.Path {
		case "/api/tags":
			writeJ(w, map[string]any{"models": []map[string]any{
				{"name": "example:120b-cloud", "remote_model": "example:120b", "remote_host": "https://ollama.example:443"},
				{"name": "renamed:latest", "remote_model": "big", "remote_host": "https://ollama.example:443"},
				{"name": "qwen3.5:4b", "size": 3400000000},
			}})
		case "/api/chat":
			m, _ := body["model"].(string)
			asked[m]++
			writeJ(w, map[string]any{"message": map[string]any{"role": "assistant", "content": `{"summary":"s"}`}, "prompt_eval_count": 10, "eval_count": 5})
		default:
			http.NotFound(w, r)
		}
	})
	s := newTestService(t)
	root := t.TempDir()
	loc, cld := filepath.Join(root, "Private"), filepath.Join(root, "Shared")
	if err := s.Privacy.Set(cld, LevelCloud); err != nil {
		t.Fatal(err)
	}
	ask := func(model, path string) (Meta, error) {
		mustSettings(t, s, `{"cloudTokenBudget":1000000,"providers":{"ollama":{"baseURL":"`+fake.URL+`"}},"routing":{"garden":{"provider":"ollama","model":"`+model+`","fallback":[]}}}`)
		_, m, err := s.ChatJSON(context.Background(), ChatRequestSpec{Task: TaskGarden, Paths: []string{path}, User: "secret text", Schema: objSchema})
		return m, err
	}
	for _, model := range []string{"example:120b-cloud", "sample-4.6:cloud", "library/demo-xl:1t-CLOUD"} {
		if _, err := ask(model, filepath.Join(loc, "contract.txt")); !errors.Is(err, ErrNoModel) {
			t.Errorf("%s: Local content went to a cloud model: %v", model, err)
		}
		if asked[model] != 0 {
			t.Errorf("%s got %d requests for a Local folder", model, asked[model])
		}
	}
	// what /api/tags reports as remote counts too, once Strom has listed it
	s.Overview(context.Background(), nil, true)
	if _, err := ask("renamed", filepath.Join(loc, "contract.txt")); !errors.Is(err, ErrNoModel) || asked["renamed"] != 0 {
		t.Errorf("a model Ollama lists as remote got Local content: %v", err)
	}
	if st := s.Overview(context.Background(), nil, false).Routing[TaskGarden]; len(st) != 1 || st[0].Locality != LocCloud || !st[0].Cloud {
		t.Errorf("settings show the remote model as %+v", st)
	}
	// a local model on the same Ollama is this Mac, as before
	if m, err := ask("qwen3.5:4b", filepath.Join(loc, "contract.txt")); err != nil || m.Model != "qwen3.5:4b" {
		t.Fatalf("local model: %+v %v", m, err)
	}
	// a Cloud folder may use it: logged as cloud, counted against the budget
	if _, err := ask("example:120b-cloud", filepath.Join(cld, "notes.txt")); err != nil {
		t.Fatal(err)
	}
	var e LogEntry
	for _, x := range s.Log.Read(LogFilter{}) {
		if x.Model == "example:120b-cloud" && x.OK {
			e = x
		}
	}
	if !e.Cloud || e.Locality != LocCloud {
		t.Errorf("log entry %+v: must say the request left the Mac (cloud, locality cloud)", e)
	}
	if s.CloudUsage() == 0 {
		t.Error("the cloud model was not counted against the cloud budget")
	}
	// chat: the step is marked cloud (private history is dropped) and a
	// Local folder's passages are refused before anything is sent
	mustSettings(t, s, `{"models":{"smart":"example:120b-cloud"},"routing":{"chat":{"provider":"ollama","fallback":[]}}}`)
	steps, why := s.ChatSteps()
	if len(steps) != 1 || !steps[0].Cloud || steps[0].Locality != LocCloud {
		t.Fatalf("chat steps %+v (%s)", steps, why)
	}
	st := steps[0]
	st.Cloud, st.Locality = false, LocThisMac // what a caller might pass back
	if err := s.ChatStream(context.Background(), st, []string{filepath.Join(loc, "contract.txt")}, StreamRequest{}, func(string) {}); !errors.Is(err, ErrPrivacy) {
		t.Errorf("chat with Local passages: %v", err)
	}
	// an OpenAI-compatible server on this Mac (for example Ollama's /v1)
	if l := modelLocality(ProvOpenAICompat, "http://127.0.0.1:11434/v1", "example:120b-cloud", nil); l != LocCloud {
		t.Errorf("openai-compatible cloud tag: %s", l)
	}
	for _, m := range []string{"qwen3.5:4b", "wordcloud:7b", "cloud-notes:latest", "plainmodel"} {
		if l := modelLocality(ProvOllama, DefaultOllamaURL, m, nil); l != LocThisMac {
			t.Errorf("%s: %s", m, l)
		}
	}
}

// A model Ollama runs on its online service under a name without a cloud
// tag (ollama cp) is known only from Ollama's listing. Strom asks for it
// before the first request to a model no listing has shown yet, so a run
// that never opened the overview (headless, agents) is covered too.
func TestOllamaRemoteModelListedBeforeFirstRequest(t *testing.T) {
	asked := map[string]int{}
	var mu sync.Mutex
	fake := newFake(t, func(w http.ResponseWriter, r *http.Request, body map[string]any, n int) {
		switch r.URL.Path {
		case "/api/tags":
			writeJ(w, map[string]any{"models": []map[string]any{
				{"name": "renamed:latest", "remote_model": "big", "remote_host": "https://ollama.example:443"},
				{"name": "renamed-embed:latest", "remote_model": "big-embed", "remote_host": "https://ollama.example:443"},
				{"name": "qwen3.5:4b"},
			}})
		case "/api/chat", "/api/embed":
			m, _ := body["model"].(string)
			mu.Lock()
			asked[m]++
			mu.Unlock()
			writeJ(w, map[string]any{"message": map[string]any{"role": "assistant", "content": `{"summary":"s"}`}, "embeddings": [][]float32{{1, 0}}})
		default:
			http.NotFound(w, r)
		}
	})
	local := filepath.Join(t.TempDir(), "Private", "contract.txt")
	t.Run("structured request", func(t *testing.T) {
		s := newTestService(t)
		mustSettings(t, s, `{"providers":{"ollama":{"baseURL":"`+fake.URL+`"}},"routing":{"garden":{"provider":"ollama","model":"renamed","fallback":[]}}}`)
		if _, _, err := s.ChatJSON(context.Background(), ChatRequestSpec{Task: TaskGarden, Paths: []string{local}, User: "secret text", Schema: objSchema}); !errors.Is(err, ErrNoModel) {
			t.Errorf("Local content went to a model Ollama lists as remote: %v", err)
		}
	})
	t.Run("embedding", func(t *testing.T) {
		s := newTestService(t)
		mustSettings(t, s, `{"providers":{"ollama":{"baseURL":"`+fake.URL+`"}},"models":{"embed":"renamed-embed"},"routing":{"embed":{"provider":"ollama","fallback":[]}}}`)
		if _, _, err := s.Embed(context.Background(), []string{local}, []string{"secret text"}); !errors.Is(err, ErrNoModel) {
			t.Errorf("Local content went to an embedding model Ollama lists as remote: %v", err)
		}
	})
	t.Run("chat", func(t *testing.T) {
		s := newTestService(t)
		mustSettings(t, s, `{"providers":{"ollama":{"baseURL":"`+fake.URL+`"}},"models":{"smart":"renamed"},"routing":{"chat":{"provider":"ollama","fallback":[]}}}`)
		steps, why := s.ChatSteps()
		if len(steps) != 1 || !steps[0].Cloud || steps[0].Locality != LocCloud {
			t.Fatalf("chat steps %+v (%s)", steps, why)
		}
		s2 := newTestService(t) // ChatStream alone, with a step a caller built
		mustSettings(t, s2, `{"providers":{"ollama":{"baseURL":"`+fake.URL+`"}}}`)
		st := step{Provider: ProvOllama, Model: "renamed", Locality: LocThisMac}
		if err := s2.ChatStream(context.Background(), st, []string{local}, StreamRequest{}, func(string) {}); !errors.Is(err, ErrPrivacy) {
			t.Errorf("chat with Local passages: %v", err)
		}
	})
	mu.Lock()
	defer mu.Unlock()
	if asked["renamed"]+asked["renamed-embed"] != 0 {
		t.Errorf("remote models got Local content: %v", asked)
	}
}

// privacy#2: the listing that decides whether a model Strom has not seen
// yet runs online is a new one, not the 5 s health cache: a listing taken
// just before the model was created (ollama cp) does not count. A model
// once listed as local is listed again after a minute, so a name that was
// re-created as an online model is found then.
func TestOllamaRemoteModelListingIsCurrent(t *testing.T) {
	var mu sync.Mutex
	remote := map[string]bool{} // name → listed as remote; absent: not listed
	asked := map[string]int{}
	fake := newFake(t, func(w http.ResponseWriter, r *http.Request, body map[string]any, n int) {
		switch r.URL.Path {
		case "/api/tags":
			mu.Lock()
			models := []map[string]any{{"name": "qwen3.5:4b"}}
			for name, rem := range remote {
				m := map[string]any{"name": name + ":latest"}
				if rem {
					m["remote_model"], m["remote_host"] = "big", "https://ollama.example:443"
				}
				models = append(models, m)
			}
			mu.Unlock()
			writeJ(w, map[string]any{"models": models})
		case "/api/chat":
			m, _ := body["model"].(string)
			mu.Lock()
			asked[m]++
			mu.Unlock()
			writeJ(w, map[string]any{"message": map[string]any{"role": "assistant", "content": `{"summary":"s"}`}})
		default:
			http.NotFound(w, r)
		}
	})
	set := func(name string, rem bool) {
		mu.Lock()
		remote[name] = rem
		mu.Unlock()
	}
	got := func(name string) int {
		mu.Lock()
		defer mu.Unlock()
		return asked[name]
	}
	clk := &testClock{t: time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)}
	dir := t.TempDir()
	s := New(Options{Dir: dir, Keys: NewFileKeys(dir + "/keys.json"), Now: clk.now,
		Hardware: StaticProbe{MemBytes: 16 * gib, AppleSilicon: true, OS: "darwin"},
		Power:    staticPower{IdleSeconds: 1000, BatteryPercent: -1}, Timeout: 2 * time.Second})
	t.Cleanup(s.Close)
	mustSettings(t, s, `{"providers":{"ollama":{"baseURL":"`+fake.URL+`"}},"routing":{"garden":{"provider":"ollama","model":"renamed","fallback":[]}}}`)
	local := filepath.Join(t.TempDir(), "Private", "contract.txt")
	ask := func() error {
		_, _, err := s.ChatJSON(context.Background(), ChatRequestSpec{Task: TaskGarden, Paths: []string{local}, User: "secret text", Schema: objSchema})
		return err
	}

	// Settings opened (listing cached), then the online model is created
	s.Overview(context.Background(), nil, false)
	set("renamed", true)
	if err := ask(); !errors.Is(err, ErrNoModel) || got("renamed") != 0 {
		t.Fatalf("a listing older than the model let Local content through: %v (requests %d)", err, got("renamed"))
	}

	// a local model, later re-created under the same name as an online one
	set("other", false)
	mustSettings(t, s, `{"routing":{"garden":{"provider":"ollama","model":"other","fallback":[]}}}`)
	if err := ask(); err != nil || got("other") != 1 {
		t.Fatalf("local model: %v (requests %d)", err, got("other"))
	}
	set("other", true)
	clk.add(2 * time.Minute)
	if err := ask(); !errors.Is(err, ErrNoModel) || got("other") != 1 {
		t.Errorf("a re-created online model got Local content: %v (requests %d)", err, got("other"))
	}
}
