package ai

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"strom/internal/mind"
)

func streamLines(w http.ResponseWriter, lines ...string) {
	fl := w.(http.Flusher)
	for _, l := range lines {
		io.WriteString(w, l+"\n")
		fl.Flush()
		time.Sleep(2 * time.Millisecond)
	}
}

func TestChatStreamProviders(t *testing.T) {
	collect := func(p Streamer) (string, Usage, error) {
		var b strings.Builder
		u, err := p.ChatStream(context.Background(), StreamRequest{Model: "m", System: "sys",
			Messages: []ChatMsg{{Role: "user", Content: "q1"}, {Role: "assistant", Content: "a1"}, {Role: "user", Content: "q2"}}},
			func(s string) { b.WriteString(s) })
		return b.String(), u, err
	}
	// Ollama NDJSON
	ol := newFake(t, func(w http.ResponseWriter, r *http.Request, body map[string]any, _ int) {
		if body["stream"] != true || r.URL.Path != "/api/chat" {
			http.Error(w, "bad", 400)
			return
		}
		streamLines(w, `{"message":{"content":"Go-live "}}`, `{"message":{"content":"is March [1]."}}`,
			`{"message":{"content":""},"done":true,"prompt_eval_count":12,"eval_count":4}`)
	})
	txt, u, err := collect(NewOllama(ol.URL, nil, time.Second))
	if err != nil || txt != "Go-live is March [1]." || u.In != 12 || u.Out != 4 {
		t.Errorf("ollama = %q %+v %v", txt, u, err)
	}
	msgs := ol.requests()[0].Body["messages"].([]any)
	if len(msgs) != 4 || msgs[0].(map[string]any)["role"] != "system" {
		t.Errorf("ollama messages = %v", msgs)
	}
	// Ollama error line / early end
	bad := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, _ int) {
		streamLines(w, `{"message":{"content":"x"}}`)
	})
	if _, _, err := collect(NewOllama(bad.URL, nil, time.Second)); err == nil {
		t.Error("ollama stream without done must fail")
	}
	// OpenAI-compatible SSE
	oa := newFake(t, func(w http.ResponseWriter, r *http.Request, body map[string]any, _ int) {
		w.Header().Set("Content-Type", "text/event-stream")
		streamLines(w, `data: {"choices":[{"delta":{"role":"assistant"}}]}`, ``, `data: {"choices":[{"delta":{"content":"Hello "}}]}`,
			`data: {"choices":[{"delta":{"content":"world"}}]}`, `data: {"choices":[],"usage":{"prompt_tokens":7,"completion_tokens":2}}`, `data: [DONE]`)
	})
	txt, u, err = collect(NewOpenAI(ProvOpenAI, oa.URL, "key", nil, time.Second))
	if err != nil || txt != "Hello world" || u.In != 7 {
		t.Errorf("openai = %q %+v %v", txt, u, err)
	}
	r0 := oa.requests()[0]
	if r0.Path != "/v1/chat/completions" || r0.Body["stream"] != true || r0.Header.Get("Authorization") != "Bearer key" || r0.Body["stream_options"] == nil {
		t.Errorf("openai request = %+v", r0)
	}
	// Anthropic SSE
	an := newFake(t, func(w http.ResponseWriter, r *http.Request, body map[string]any, _ int) {
		w.Header().Set("Content-Type", "text/event-stream")
		streamLines(w, "event: message_start", `data: {"type":"message_start","message":{"usage":{"input_tokens":20}}}`,
			"event: content_block_delta", `data: {"type":"content_block_delta","delta":{"type":"text_delta","text":"Ahoj "}}`,
			`data: {"type":"content_block_delta","delta":{"type":"text_delta","text":"světe"}}`,
			`data: {"type":"message_delta","usage":{"output_tokens":3}}`, `data: {"type":"message_stop"}`)
	})
	txt, u, err = collect(NewAnthropic(an.URL, "k", nil, time.Second))
	if err != nil || txt != "Ahoj světe" || u.In != 20 || u.Out != 3 {
		t.Errorf("anthropic = %q %+v %v", txt, u, err)
	}
	ab := an.requests()[0].Body
	if ab["system"] != "sys" || ab["stream"] != true || len(ab["messages"].([]any)) != 3 {
		t.Errorf("anthropic body = %v", ab)
	}
	// HTTP errors are errors
	e5 := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, _ int) { http.Error(w, "nope", 404) })
	if _, _, err := collect(NewOpenAI(ProvOpenAICompat, e5.URL, "", nil, time.Second)); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("404: %v", err)
	}
}

func TestChatServiceRoutingPrivacyLog(t *testing.T) {
	s := newTestService(t)
	local := newFake(t, func(w http.ResponseWriter, r *http.Request, body map[string]any, _ int) {
		streamLines(w, `{"message":{"content":"local answer [1]"}}`, `{"done":true}`)
	})
	cloud := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, _ int) {
		streamLines(w, `data: {"type":"content_block_delta","delta":{"type":"text_delta","text":"cloud answer"}}`, `data: {"type":"message_stop"}`)
	})
	s.SetKey(ProvAnthropic, "k")
	mustSettings(t, s, `{"providers":{"anthropic":{"enabled":true,"baseURL":"`+cloud.URL+`"},"ollama":{"baseURL":"`+local.URL+`"}},
		"routing":{"chat":{"provider":"anthropic","fallback":["ollama","lexical"]}}}`)
	mm := &MindModels{S: s}
	steps, why := mm.ChatSteps()
	if len(steps) != 2 || !steps[0].Cloud || steps[0].Provider != ProvAnthropic || steps[0].Model != "claude-sonnet-5-5" ||
		steps[1].Provider != ProvOllama || steps[1].Model != s.Tier().Models.Smart || why != "" {
		t.Fatalf("steps = %+v %q", steps, why)
	}
	root := t.TempDir()
	pub, priv := filepath.Join(root, "pub"), filepath.Join(root, "priv")
	s.Privacy.Set(pub, LevelCloud)
	var got strings.Builder
	on := func(x string) { got.WriteString(x) }
	msgs := []mind.ChatMessage{{Role: "user", Content: "passages + question"}}
	// local passage + cloud step → refused without a request
	err := mm.ChatStream(context.Background(), steps[0], []string{filepath.Join(priv, "a.txt")}, "sys", msgs, on)
	if err == nil || cloud.count.Load() != 0 {
		t.Fatalf("local passages reached the cloud: %v (%d requests)", err, cloud.count.Load())
	}
	// a forged Cloud:false for a cloud provider is recomputed
	forged := steps[0]
	forged.Cloud = false
	if err := mm.ChatStream(context.Background(), forged, []string{filepath.Join(priv, "a.txt")}, "sys", msgs, on); err == nil || cloud.count.Load() != 0 {
		t.Fatal("forged step reached the cloud")
	}
	if err := mm.ChatStream(context.Background(), steps[0], []string{filepath.Join(pub, "a.txt")}, "sys", msgs, on); err != nil || got.String() != "cloud answer" {
		t.Errorf("cloud passages: %q %v", got.String(), err)
	}
	got.Reset()
	if err := mm.ChatStream(context.Background(), steps[1], []string{filepath.Join(priv, "a.txt")}, "sys", msgs, on); err != nil || got.String() != "local answer [1]" {
		t.Errorf("local: %q %v", got.String(), err)
	}
	// transparency log: task chat, paths, bytes, no prompt text
	entries := s.Log.Read(LogFilter{Task: TaskChat})
	if len(entries) != 2 || entries[0].Provider != ProvOllama || entries[1].Provider != ProvAnthropic || !entries[1].Cloud ||
		entries[0].Paths[0] != filepath.Join(priv, "a.txt") || entries[0].Bytes == 0 {
		t.Errorf("log = %+v", entries)
	}
	// models off → no steps, no request
	mustSettings(t, s, `{"useModels":false}`)
	if steps, why := mm.ChatSteps(); len(steps) != 0 || !strings.Contains(why, "off") {
		t.Errorf("models off = %+v %q", steps, why)
	}
	n := local.count.Load()
	if err := mm.ChatStream(context.Background(), steps[1], nil, "s", msgs, on); err == nil || local.count.Load() != n {
		t.Error("models off still sent a request")
	}
	// settings: chat section and agents switch
	set := s.Settings()
	if !set.Chat.KeepHistory || set.Chat.K != 8 || set.MCP.AgentsMayUseModel {
		t.Errorf("chat defaults = %+v %+v", set.Chat, set.MCP)
	}
	if _, err := s.UpdateSettings([]byte(`{"chat":{"k":30}}`)); err == nil {
		t.Error("chat.k 30 accepted")
	}
}
