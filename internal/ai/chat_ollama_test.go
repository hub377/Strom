package ai

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// 1.1.1 (DESIGN §20.11): Ollama chat options, NDJSON parser edge cases,
// first-token / idle timeouts, <think> filtering, friendly errors.

func collectOllama(t *testing.T, url string, req StreamRequest) (string, error) {
	t.Helper()
	var b strings.Builder
	if req.Model == "" {
		req.Model = "m"
	}
	if len(req.Messages) == 0 {
		req.Messages = []ChatMsg{{Role: "user", Content: "q"}}
	}
	_, err := NewOllama(url, nil, time.Second).ChatStream(context.Background(), req, func(s string) { b.WriteString(s) })
	return b.String(), err
}

func TestOllamaChatOptions(t *testing.T) {
	ok := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, _ int) {
		streamLines(w, `{"message":{"content":"ok"},"done":true}`)
	})
	opts := func(i int) map[string]any { return ok.requests()[i].Body["options"].(map[string]any) }
	// a short prompt: the minimum context, low temperature, a longer keep-alive than the 5m default
	if _, err := collectOllama(t, ok.URL, StreamRequest{System: "sys", MaxTokens: 1500}); err != nil {
		t.Fatal(err)
	}
	o := opts(0)
	if o["num_ctx"].(float64) != 8192 || o["temperature"].(float64) != 0.2 || o["num_predict"].(float64) != 1500 {
		t.Errorf("options = %v", o)
	}
	if ka := ok.requests()[0].Body["keep_alive"]; ka != "15m" {
		t.Errorf("keep_alive = %v", ka)
	}
	// a long prompt (≈ 20 passages + history): the next step, never below the estimate
	long := strings.Repeat("Passage text with Czech words: smlouva, mzdová účetní. ", 600) // ≈ 34 KB
	collectOllama(t, ok.URL, StreamRequest{System: "sys", MaxTokens: 1500, Messages: []ChatMsg{{Role: "user", Content: long}}})
	if n := opts(1)["num_ctx"].(float64); n != 16384 || int(n) < len(long)/3 {
		t.Errorf("num_ctx for %d bytes = %v", len(long), n)
	}
	// capped
	huge := strings.Repeat("x", 400000)
	collectOllama(t, ok.URL, StreamRequest{Messages: []ChatMsg{{Role: "user", Content: huge}}})
	if n := opts(2)["num_ctx"].(float64); n != float64(OllamaMaxCtx) {
		t.Errorf("num_ctx capped = %v", n)
	}
	if ollamaNumCtx(StreamRequest{}) != OllamaMinCtx {
		t.Error("min ctx")
	}
}

func TestOllamaStreamParserEdgeCases(t *testing.T) {
	// lines split across writes, blank and non-JSON lines, CRLF, a final line without newline
	split := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, _ int) {
		fl := w.(http.Flusher)
		for _, part := range []string{`{"message":{"con`, `tent":"Hel"}}` + "\r\n", "\n", "garbage line\n", `{"message":{"content":"lo [1]"}}` + "\n{\"mess", `age":{"content":"."},"done":true,"eval_count":3}`} {
			io.WriteString(w, part)
			fl.Flush()
			time.Sleep(3 * time.Millisecond)
		}
	})
	if txt, err := collectOllama(t, split.URL, StreamRequest{}); err != nil || txt != "Hello [1]." {
		t.Errorf("split = %q %v", txt, err)
	}
	// an error object mid-stream fails the answer after the first tokens
	mid := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, _ int) {
		streamLines(w, `{"message":{"content":"Partial "}}`, `{"error":"model runner has unexpectedly stopped"}`)
	})
	txt, err := collectOllama(t, mid.URL, StreamRequest{})
	if err == nil || !strings.Contains(err.Error(), "unexpectedly stopped") || txt != "Partial " {
		t.Errorf("mid-stream error = %q %v", txt, err)
	}
	// an error object without a message field shape
	obj := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, _ int) {
		streamLines(w, `{"error":{"message":"out of memory"}}`)
	})
	if _, err := collectOllama(t, obj.URL, StreamRequest{}); err == nil || !strings.Contains(err.Error(), "out of memory") {
		t.Errorf("error object = %v", err)
	}
	// <think> blocks of reasoning models are dropped, also when the tags are split across tokens
	think := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, _ int) {
		streamLines(w, `{"message":{"content":"<thi"}}`, `{"message":{"content":"nk>let me reason</th"}}`, `{"message":{"content":"ink>\n\nAnswer "}}`,
			`{"message":{"content":"a < b [2]"}}`, `{"message":{"content":""},"done":true}`)
	})
	if txt, err := collectOllama(t, think.URL, StreamRequest{}); err != nil || txt != "Answer a < b [2]" {
		t.Errorf("think = %q %v", txt, err)
	}
	// HTTP error before the stream (model not pulled)
	nf := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, _ int) {
		http.Error(w, `{"error":"model 'x' not found"}`, 404)
	})
	if _, err := collectOllama(t, nf.URL, StreamRequest{}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("404 = %v", err)
	}
}

func TestStreamFirstTokenAndIdleTimeouts(t *testing.T) {
	oldF, oldI := StreamFirstToken, StreamIdle
	defer func() { StreamFirstToken, StreamIdle = oldF, oldI }()
	release := make(chan struct{})
	defer close(release)
	// a slow first token is fine as long as it comes within StreamFirstToken (no 2-minute total limit)
	StreamFirstToken, StreamIdle = 600*time.Millisecond, 150*time.Millisecond
	slow := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, _ int) {
		time.Sleep(300 * time.Millisecond) // "model loading": longer than the idle limit
		streamLines(w, `{"message":{"content":"late but fine"}}`)
		for i := 0; i < 4; i++ { // a steady trickle: each gap below the idle limit, the total above it
			time.Sleep(80 * time.Millisecond)
			streamLines(w, `{"message":{"content":"."}}`)
		}
		streamLines(w, `{"message":{"content":""},"done":true}`)
	})
	if txt, err := collectOllama(t, slow.URL, StreamRequest{}); err != nil || txt != "late but fine...." {
		t.Errorf("slow first token = %q %v", txt, err)
	}
	// silence after the first token → idle timeout
	stall := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, _ int) {
		streamLines(w, `{"message":{"content":"Start "}}`)
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	start := time.Now()
	txt, err := collectOllama(t, stall.URL, StreamRequest{})
	if err == nil || !strings.Contains(err.Error(), "stopped answering") || txt != "Start " || time.Since(start) > 3*time.Second {
		t.Errorf("idle = %q %v after %v", txt, err, time.Since(start))
	}
	// nothing at all → first-token timeout
	StreamFirstToken = 200 * time.Millisecond
	mute := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, _ int) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	start = time.Now()
	if _, err := collectOllama(t, mute.URL, StreamRequest{}); err == nil || !strings.Contains(err.Error(), "didn't start answering") || time.Since(start) > 3*time.Second {
		t.Errorf("first token = %v after %v", err, time.Since(start))
	}
	if n := len(mute.requests()); n != 1 {
		t.Errorf("a timed-out request was retried (%d requests)", n)
	}
}

func TestThinkFilter(t *testing.T) {
	for _, c := range []struct {
		in   []string
		want string
	}{
		{[]string{"plain ", "text"}, "plain text"},
		{[]string{"<think>x</think>A"}, "A"},
		{[]string{"<", "t", "h", "i", "n", "k", ">", "x", "<", "/think", ">", "B"}, "B"},
		{[]string{"a <b> c"}, "a <b> c"},
		{[]string{"ends with <thi"}, "ends with <thi"},
		{[]string{"<think>never closed"}, ""},
	} {
		var b strings.Builder
		f := &thinkFilter{emit: func(s string) { b.WriteString(s) }}
		for _, s := range c.in {
			f.feed(s)
		}
		f.flush()
		if b.String() != c.want {
			t.Errorf("%q → %q, want %q", c.in, b.String(), c.want)
		}
	}
}

func TestChatStreamOllamaNotRunning(t *testing.T) {
	s := newTestService(t)
	srv := newFake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any, _ int) {})
	dead := srv.URL
	srv.Close() // nothing listens there any more
	if _, err := s.UpdateSettings([]byte(`{"providers":{"ollama":{"baseURL":"` + dead + `"}},"routing":{"chat":{"provider":"ollama","model":"m","fallback":[]}},"autoStartOllama":false}`)); err != nil {
		t.Fatal(err)
	}
	err := s.ChatStream(context.Background(), step{Provider: ProvOllama, Model: "m"}, nil, StreamRequest{Messages: []ChatMsg{{Role: "user", Content: "q"}}}, func(string) {})
	if err == nil || err.Error() != "Ollama isn't running" {
		t.Errorf("err = %v", err)
	}
}
