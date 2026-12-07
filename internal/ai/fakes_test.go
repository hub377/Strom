package ai

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func init() {
	retryDelay = time.Millisecond
	batteryInterval = 50 * time.Millisecond
	DefaultOllamaLauncher = NoOllamaLauncher // never start the developer's Ollama
}

// fakeServer records requests and answers via a handler.
type fakeServer struct {
	*httptest.Server
	mu    sync.Mutex
	reqs  []recorded
	count atomic.Int32
}

type recorded struct {
	Method, Path string
	Header       http.Header
	Body         map[string]any
	Raw          string
}

func newFake(t *testing.T, h func(w http.ResponseWriter, r *http.Request, body map[string]any, n int)) *fakeServer {
	t.Helper()
	f := &fakeServer{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var body map[string]any
		json.Unmarshal(b, &body)
		n := int(f.count.Add(1))
		f.mu.Lock()
		f.reqs = append(f.reqs, recorded{r.Method, r.URL.Path, r.Header.Clone(), body, string(b)})
		f.mu.Unlock()
		h(w, r, body, n)
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeServer) requests() []recorded {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]recorded(nil), f.reqs...)
}

// modelRequests are the requests other than Ollama's model listing
// (GET /api/tags, which Strom sends before the first request to a model
// no listing has shown yet).
func (f *fakeServer) modelRequests() []recorded {
	var out []recorded
	for _, r := range f.requests() {
		if r.Method != http.MethodGet || r.Path != "/api/tags" {
			out = append(out, r)
		}
	}
	return out
}

func (f *fakeServer) paths() []string {
	var out []string
	for _, r := range f.requests() {
		out = append(out, r.Method+" "+r.Path)
	}
	return out
}

func writeJ(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// ollamaFake implements /api/tags, /api/chat, /api/embed, /api/pull. chat
// answers come from the answers list in order (last one repeats).
func ollamaFake(t *testing.T, answers ...string) *fakeServer {
	var mu sync.Mutex
	i := 0
	return newFake(t, func(w http.ResponseWriter, r *http.Request, body map[string]any, n int) {
		switch r.URL.Path {
		case "/api/tags":
			writeJ(w, map[string]any{"models": []map[string]any{
				{"name": "qwen3.5:4b", "size": 3400000000, "details": map[string]any{"family": "qwen3"}},
				{"name": "embeddinggemma:latest", "size": 600000000},
			}})
		case "/api/chat":
			mu.Lock()
			a := "{}"
			if len(answers) > 0 {
				a = answers[min(i, len(answers)-1)]
			}
			i++
			mu.Unlock()
			writeJ(w, map[string]any{"message": map[string]any{"role": "assistant", "content": a}, "prompt_eval_count": 10, "eval_count": 5})
		case "/api/embed":
			in, _ := body["input"].([]any)
			vecs := [][]float32{}
			for range in {
				vecs = append(vecs, []float32{0.1, 0.2, 0.3})
			}
			writeJ(w, map[string]any{"embeddings": vecs, "prompt_eval_count": 3})
		case "/api/pull":
			w.Header().Set("Content-Type", "application/x-ndjson")
			fl := w.(http.Flusher)
			lines := []string{
				`{"status":"pulling manifest"}`,
				`{"status":"downloading","digest":"sha256:a","total":1000,"completed":250}`,
				`{"status":"downloading","digest":"sha256:a","total":1000,"completed":1000}`,
				`{"status":"verifying sha256 digest"}`,
				`{"status":"success"}`,
			}
			for _, l := range lines {
				io.WriteString(w, l+"\n")
				fl.Flush()
				time.Sleep(5 * time.Millisecond)
			}
		default:
			http.NotFound(w, r)
		}
	})
}

func newTestService(t *testing.T) *Service {
	t.Helper()
	dir := t.TempDir()
	s := New(Options{Dir: dir, Keys: NewFileKeys(dir + "/keys.json"),
		Hardware: StaticProbe{MemBytes: 16 * gib, AppleSilicon: true, OS: "darwin"},
		Power:    staticPower{IdleSeconds: 1000, BatteryPercent: -1}, Timeout: 2 * time.Second})
	t.Cleanup(s.Close)
	return s
}

type staticPower PowerState

func (p staticPower) State() PowerState { return PowerState(p) }

func mustSettings(t *testing.T, s *Service, patch string) {
	t.Helper()
	if _, err := s.UpdateSettings(json.RawMessage(patch)); err != nil {
		t.Fatalf("settings %s: %v", patch, err)
	}
}

func hasPrefixAny(list []string, p string) bool {
	for _, x := range list {
		if strings.HasPrefix(x, p) {
			return true
		}
	}
	return false
}
