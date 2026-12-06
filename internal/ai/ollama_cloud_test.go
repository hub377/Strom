package ai

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"testing"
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
