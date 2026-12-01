package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

var objSchema = &Schema{Type: "object", Required: []string{"summary"}, Properties: map[string]*Schema{
	"summary": {Type: "string", MaxLength: 50},
	"doctype": {Type: "string", Enum: []string{"invoice", "contract"}},
	"tags":    {Type: "array", MaxItems: 2, Items: &Schema{Type: "string"}},
	"score":   {Type: "number", Minimum: F(0), Maximum: F(1)},
}}

func TestSchemaValidate(t *testing.T) {
	good := []string{
		`{"summary":"x"}`,
		"```json\n{\"summary\":\"x\",\"doctype\":\"invoice\"}\n```",
		`Here you go: {"summary":"x","tags":["a","b"],"score":0.5}`,
	}
	for _, g := range good {
		if _, err := ValidateJSON(g, objSchema); err != nil {
			t.Errorf("%s: %v", g, err)
		}
	}
	bad := map[string]string{
		`{"doctype":"invoice"}`:                              "required",
		`{"summary":"x","doctype":"memo"}`:                   "one of",
		`{"summary":"x","tags":["a","b","c"]}`:               "at most",
		`{"summary":"x","score":2}`:                          "≤",
		`{"summary":` + `"` + strings.Repeat("y", 51) + `"}`: "longer",
		`{"summary":1}`:                                      "string",
		`not json`:                                           "JSON",
		`[1,2]`:                                              "object",
	}
	for in, want := range bad {
		_, err := ValidateJSON(in, objSchema)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err %v, want %q", in, err, want)
		}
	}
	f := false
	strict := &Schema{Type: "object", AdditionalProperties: &f, Properties: map[string]*Schema{"a": {Type: "integer"}}}
	if _, err := ValidateJSON(`{"a":1.5}`, strict); err == nil {
		t.Error("integer accepted 1.5")
	}
	if _, err := ValidateJSON(`{"b":1}`, strict); err == nil {
		t.Error("additional property accepted")
	}
}

func TestOllamaProvider(t *testing.T) {
	f := ollamaFake(t, `{"summary":"ok"}`)
	o := NewOllama(f.URL, nil, time.Second)
	ctx := context.Background()
	models, err := o.Models(ctx)
	if err != nil || len(models) != 2 || models[0].Name != "qwen3.5:4b" || models[0].Family != "qwen3" {
		t.Fatalf("models %v %v", models, err)
	}
	resp, err := o.Chat(ctx, ChatRequest{Model: "qwen3.5:4b", System: "sys", User: "hi", Schema: objSchema})
	if err != nil || resp.Text != `{"summary":"ok"}` || resp.Usage.In != 10 || resp.Usage.Out != 5 {
		t.Fatalf("chat %+v %v", resp, err)
	}
	var chat recorded
	for _, r := range f.requests() {
		if r.Path == "/api/chat" {
			chat = r
		}
	}
	if chat.Body["stream"] != false || chat.Body["keep_alive"] != "5m" {
		t.Errorf("chat body %v", chat.Body)
	}
	if fm, ok := chat.Body["format"].(map[string]any); !ok || fm["type"] != "object" {
		t.Errorf("format is not the schema: %v", chat.Body["format"])
	}
	vecs, _, err := o.Embed(ctx, "embeddinggemma", []string{"a", "b"})
	if err != nil || len(vecs) != 2 || len(vecs[0]) != 3 {
		t.Fatalf("embed %v %v", vecs, err)
	}
	var lines []PullProgress
	if err := o.Pull(ctx, "qwen3.5:4b", func(p PullProgress) { lines = append(lines, p) }); err != nil {
		t.Fatal(err)
	}
	if len(lines) != 5 || lines[2].Completed != 1000 || lines[4].Status != "success" {
		t.Errorf("pull lines %+v", lines)
	}
}

func TestOllamaPullError(t *testing.T) {
	f := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, _ int) {
		w.Write([]byte(`{"status":"pulling manifest"}` + "\n" + `{"error":"pull model manifest: file does not exist"}` + "\n"))
	})
	err := NewOllama(f.URL, nil, time.Second).Pull(context.Background(), "nope:1b", nil)
	if err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("err %v", err)
	}
	// stream ending without success
	f2 := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, _ int) {
		w.Write([]byte(`{"status":"pulling manifest"}` + "\n"))
	})
	if err := NewOllama(f2.URL, nil, time.Second).Pull(context.Background(), "x", nil); err == nil {
		t.Fatal("truncated pull succeeded")
	}
}

func TestOpenAIProvider(t *testing.T) {
	f := newFake(t, func(w http.ResponseWriter, r *http.Request, body map[string]any, _ int) {
		if r.Header.Get("Authorization") != "Bearer sk-test" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/v1/models":
			writeJ(w, map[string]any{"data": []map[string]any{{"id": "b-model"}, {"id": "a-model"}}})
		case "/v1/chat/completions":
			writeJ(w, map[string]any{"choices": []map[string]any{{"message": map[string]any{"content": `{"summary":"hi"}`}}},
				"usage": map[string]any{"prompt_tokens": 7, "completion_tokens": 3}})
		case "/v1/embeddings":
			writeJ(w, map[string]any{"data": []map[string]any{{"index": 1, "embedding": []float32{2}}, {"index": 0, "embedding": []float32{1}}}})
		}
	})
	p := NewOpenAI(ProvOpenAI, f.URL+"/v1/", "sk-test", nil, time.Second)
	ctx := context.Background()
	models, err := p.Models(ctx)
	if err != nil || len(models) != 2 || models[0].Name != "a-model" {
		t.Fatalf("models %v %v", models, err)
	}
	resp, err := p.Chat(ctx, ChatRequest{Model: "m", User: "u", Schema: objSchema, SchemaName: "file summary"})
	if err != nil || resp.Text != `{"summary":"hi"}` || resp.Usage.In != 7 {
		t.Fatalf("chat %+v %v", resp, err)
	}
	var body map[string]any
	for _, r := range f.requests() {
		if r.Path == "/v1/chat/completions" {
			body = r.Body
		}
	}
	rf, _ := body["response_format"].(map[string]any)
	js, _ := rf["json_schema"].(map[string]any)
	if rf["type"] != "json_schema" || js["name"] != "file_summary" || js["schema"] == nil {
		t.Errorf("response_format %v", rf)
	}
	vecs, _, err := p.Embed(ctx, "e", []string{"x", "y"})
	if err != nil || vecs[0][0] != 1 || vecs[1][0] != 2 {
		t.Fatalf("embed order %v %v", vecs, err)
	}
}

func TestAnthropicProvider(t *testing.T) {
	f := newFake(t, func(w http.ResponseWriter, r *http.Request, body map[string]any, _ int) {
		if r.Header.Get("x-api-key") != "ak-test" || r.Header.Get("anthropic-version") != AnthropicVersion {
			w.WriteHeader(401)
			return
		}
		if body["tools"] != nil {
			writeJ(w, map[string]any{"content": []map[string]any{{"type": "tool_use", "name": "answer", "input": map[string]any{"summary": "tool"}}},
				"usage": map[string]any{"input_tokens": 11, "output_tokens": 4}})
			return
		}
		writeJ(w, map[string]any{"content": []map[string]any{{"type": "text", "text": "```json\n[1]\n```"}}})
	})
	p := NewAnthropic(f.URL, "ak-test", nil, time.Second)
	resp, err := p.Chat(context.Background(), ChatRequest{Model: "claude-haiku-4-5", System: "s", User: "u", Schema: objSchema})
	if err != nil || resp.Text != `{"summary":"tool"}` || resp.Usage.In != 11 {
		t.Fatalf("chat %+v %v", resp, err)
	}
	b := f.requests()[0].Body
	tc, _ := b["tool_choice"].(map[string]any)
	if tc["type"] != "tool" || b["max_tokens"] == nil || b["system"] != "s" {
		t.Errorf("body %v", b)
	}
	// non-object schema → instructions, text answer
	resp, err = p.Chat(context.Background(), ChatRequest{Model: "m", User: "u", Schema: &Schema{Type: "array"}})
	if err != nil || !strings.Contains(resp.Text, "[1]") {
		t.Fatalf("text %+v %v", resp, err)
	}
	if _, _, err := p.Embed(context.Background(), "m", []string{"x"}); !errors.Is(err, ErrUnsupported) {
		t.Errorf("embed %v", err)
	}
}

func TestRetryOn5xxAndTimeout(t *testing.T) {
	f := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, n int) {
		if n == 1 {
			w.WriteHeader(503)
			return
		}
		writeJ(w, map[string]any{"models": []any{}})
	})
	if _, err := NewOllama(f.URL, nil, time.Second).Models(context.Background()); err != nil {
		t.Fatalf("retry failed: %v", err)
	}
	if f.count.Load() != 2 {
		t.Errorf("requests %d", f.count.Load())
	}
	// 400 is not retried
	f400 := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, n int) { w.WriteHeader(400) })
	NewOllama(f400.URL, nil, time.Second).Models(context.Background())
	if f400.count.Load() != 1 {
		t.Errorf("400 retried: %d", f400.count.Load())
	}
	// timeout: the server hangs; request fails after timeout (+1 retry)
	block := make(chan struct{})
	slow := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, _ int) {
		select {
		case <-block:
		case <-r.Context().Done():
		}
	})
	defer close(block)
	start := time.Now()
	_, err := NewOllama(slow.URL, nil, 100*time.Millisecond).Chat(context.Background(), ChatRequest{Model: "m", User: "u"})
	if err == nil || time.Since(start) > 2*time.Second {
		t.Fatalf("timeout err %v after %v", err, time.Since(start))
	}
	// cancellation stops immediately, no retry
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(50 * time.Millisecond); cancel() }()
	before := slow.count.Load()
	_, err = NewOllama(slow.URL, nil, 5*time.Second).Chat(ctx, ChatRequest{Model: "m", User: "u"})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("cancel err %v", err)
	}
	if slow.count.Load()-before != 1 {
		t.Errorf("cancelled request retried")
	}
}

func TestResponseSizeCap(t *testing.T) {
	f := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, _ int) {
		w.Write([]byte(`{"models":[],"pad":"`))
		chunk := strings.Repeat("x", 1<<20)
		for i := 0; i < 17; i++ {
			w.Write([]byte(chunk))
		}
		w.Write([]byte(`"}`))
	})
	_, err := NewOllama(f.URL, nil, 5*time.Second).Models(context.Background())
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("err %v", err)
	}
}

func TestIsCloud(t *testing.T) {
	cases := map[[2]string]bool{
		{ProvAnthropic, ""}:                            true,
		{ProvOpenAI, ""}:                               true,
		{ProvOllama, "http://10.0.0.5:11434"}:          true, // another machine: needs folder level Cloud
		{ProvOllama, "http://127.0.0.1:11434"}:         false,
		{ProvOllama, "http://localhost:11434"}:         false,
		{ProvOllama, "http://my-mac.local:11434"}:      true, // names are never resolved
		{ProvOllama, "http://localhost@evil.example/"}: true,
		{ProvOllama, "http://127.0.0.1.nip.io:11434"}:  true,
		{ProvOllama, "unix:///tmp/ollama.sock"}:        false,
		{ProvOllama, "http://[::1]:11434"}:             false,
		{ProvOllama, "http://127.9.9.9:11434"}:         false,
		{ProvOpenAICompat, "http://127.0.0.1:1234"}:    false,
		{ProvOpenAICompat, "http://localhost:8080"}:    false,
		{ProvOpenAICompat, "http://[::1]:8080/v1"}:     false,
		{ProvOpenAICompat, "https://api.groq.com"}:     true,
		{ProvApple, ""}:                                false,
	}
	for in, want := range cases {
		if IsCloud(in[0], in[1]) != want {
			t.Errorf("IsCloud%v != %v", in, want)
		}
	}
}

func TestAppleBridge(t *testing.T) {
	b := NewAppleBridge()
	p := Apple{B: b}
	if _, err := p.Chat(context.Background(), ChatRequest{User: "x"}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unregistered: %v", err)
	}
	b.Register(true, []string{"apple-on-device"}, false)
	go func() {
		r := b.Next(context.Background(), time.Second)
		if r == nil || r.Op != "chat" || r.User != "hello" || !strings.Contains(string(r.Schema), "summary") {
			b.Result(AppleResult{ID: r.ID, Error: "bad request"})
			return
		}
		b.Result(AppleResult{ID: r.ID, Text: `{"summary":"apple"}`, In: 2})
	}()
	resp, err := p.Chat(context.Background(), ChatRequest{User: "hello", Schema: objSchema})
	if err != nil || resp.Text != `{"summary":"apple"}` {
		t.Fatalf("chat %+v %v", resp, err)
	}
	if _, _, err := p.Embed(context.Background(), "", []string{"a"}); !errors.Is(err, ErrUnsupported) {
		t.Errorf("embed without capability: %v", err)
	}
	if err := b.Result(AppleResult{ID: "nope"}); err == nil {
		t.Error("unknown id accepted")
	}
	if r := b.Next(context.Background(), 20*time.Millisecond); r != nil {
		t.Errorf("unexpected request %v", r)
	}
	// stale shell → unavailable
	b.now = func() time.Time { return time.Now().Add(2 * appleStale) }
	if ok, _, _ := b.Status(); ok {
		t.Error("stale bridge still available")
	}
	_ = json.RawMessage{}
}
