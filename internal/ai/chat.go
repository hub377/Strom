package ai

// Streaming free-text chat for "Chat with your files" (DESIGN §20.3):
// task "chat" (role smart, fallback chain like ask). Ollama /api/chat
// stream:true (NDJSON), OpenAI-compatible /v1/chat/completions stream:true
// (SSE), Anthropic /v1/messages stream:true (SSE), Apple on-device bridge
// (one non-streamed answer). Privacy is enforced per step against the
// paths of the passages in the prompt; every request is logged with task
// "chat".

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"strom/internal/mind"
)

// ChatMsg is one message of a streamed chat.
type ChatMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// StreamRequest asks for a free-text answer.
type StreamRequest struct {
	Model     string
	System    string
	Messages  []ChatMsg
	MaxTokens int
}

// Streamer is implemented by providers that can answer free text.
type Streamer interface {
	ChatStream(ctx context.Context, req StreamRequest, onToken func(string)) (Usage, error)
}

// Streaming time limits (1.1.1). A slow local model on an 8 GB Mac may need
// minutes to load and read a long prompt before the first token, then
// writes a few tokens per second — so there is no short total timeout:
// StreamFirstToken bounds the wait for the first line (connect, model load,
// prompt evaluation), StreamIdle the silence between two lines after that,
// StreamTimeout (sanity bound, 0 = none) the whole answer.
var (
	StreamFirstToken = 10 * time.Minute
	StreamIdle       = 2 * time.Minute
	StreamTimeout    = 30 * time.Minute
)

// Ollama chat options (1.1.1): the context window is sized from the prompt
// (Ollama's default of 2048–4096 tokens silently cuts long prompts from the
// start — the system prompt and the first passages were lost), in steps so
// the model isn't reloaded for every question.
var (
	OllamaMinCtx        = 8192
	OllamaMaxCtx        = 32768
	OllamaChatKeepAlive = "15m"
	ChatTemperature     = 0.2
)

// ollamaNumCtx returns num_ctx for a request: estimated prompt tokens
// (UTF-8 bytes / 3, conservative for Czech and German) + the answer budget
// + a margin, rounded up to OllamaMinCtx·2^k, at most OllamaMaxCtx.
func ollamaNumCtx(req StreamRequest) int {
	need := req.bytes()/3 + max(req.MaxTokens, 512) + 256
	n := OllamaMinCtx
	for n < need && n < OllamaMaxCtx {
		n *= 2
	}
	return min(n, OllamaMaxCtx)
}

func (r StreamRequest) bytes() int {
	n := len(r.System)
	for _, m := range r.Messages {
		n += len(m.Content)
	}
	return n
}

// stream POSTs body to path and calls line for every response line.
// Connection failures before any data are retried once.
func (b *httpBase) stream(ctx context.Context, path string, body any, line func([]byte) error) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	if len(payload) > maxRequestBytes {
		return fmt.Errorf("request too large (%d bytes)", len(payload))
	}
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(retryDelay):
			}
		}
		started, err := b.streamOnce(ctx, path, payload, line)
		if err == nil || started || !retryable(err) || ctx.Err() != nil {
			return err
		}
		lastErr = err
	}
	return lastErr
}

func (b *httpBase) streamOnce(ctx context.Context, path string, payload []byte, line func([]byte) error) (bool, error) {
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if StreamTimeout > 0 {
		var c2 context.CancelFunc
		cctx, c2 = context.WithTimeout(cctx, StreamTimeout)
		defer c2()
	}
	var gotLine, timedOut atomic.Bool
	idle := time.AfterFunc(StreamFirstToken, func() { timedOut.Store(true); cancel() })
	defer idle.Stop()
	why := func(err error) error {
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case timedOut.Load() && !gotLine.Load():
			return fmt.Errorf("the model didn't start answering within %s (timeout)", StreamFirstToken)
		case timedOut.Load():
			return fmt.Errorf("the model stopped answering (nothing for %s, timeout)", StreamIdle)
		case cctx.Err() != nil:
			return fmt.Errorf("the answer took longer than %s (timeout)", StreamTimeout)
		}
		return err
	}
	req, err := http.NewRequestWithContext(cctx, http.MethodPost, b.baseURL+path, bytes.NewReader(payload))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream, application/x-ndjson, application/json")
	req.Header.Set("User-Agent", "Strom")
	if b.headers != nil {
		b.headers(req.Header)
	}
	resp, err := b.client.Do(req)
	if err != nil {
		if timedOut.Load() || (cctx.Err() != nil && ctx.Err() == nil) {
			return true, why(err) // no retry after a timeout
		}
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		return false, &HTTPError{Status: resp.StatusCode, Body: string(data)}
	}
	// bufio.Scanner joins lines split across reads; a last line without a
	// newline is still delivered.
	sc := bufio.NewScanner(io.LimitReader(resp.Body, maxResponseBytes))
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		l := bytes.TrimSpace(sc.Bytes())
		if len(l) == 0 {
			continue
		}
		gotLine.Store(true)
		idle.Reset(StreamIdle)
		if err := line(l); err != nil {
			if errors.Is(err, errStreamDone) {
				return true, nil
			}
			return true, err
		}
	}
	if err := sc.Err(); err != nil {
		return true, why(err)
	}
	if timedOut.Load() || cctx.Err() != nil {
		return true, why(errors.New("the answer ended early"))
	}
	return true, nil
}

var errStreamDone = errors.New("stream done")

func msgsWithSystem(system string, msgs []ChatMsg) []map[string]string {
	out := []map[string]string{}
	if system != "" {
		out = append(out, map[string]string{"role": "system", "content": system})
	}
	for _, m := range msgs {
		out = append(out, map[string]string{"role": m.Role, "content": m.Content})
	}
	return out
}

// ollamaChatBody is the /api/chat request of a streamed answer.
func (o *Ollama) ollamaChatBody(req StreamRequest) map[string]any {
	opts := map[string]any{"temperature": ChatTemperature, "num_ctx": ollamaNumCtx(req)}
	if req.MaxTokens > 0 {
		opts["num_predict"] = req.MaxTokens
	}
	keep := o.KeepAlive
	if keep == "" || keep == "5m" {
		keep = OllamaChatKeepAlive // stay loaded between the questions of a conversation
	}
	return map[string]any{"model": req.Model, "messages": msgsWithSystem(req.System, req.Messages), "stream": true,
		"keep_alive": keep, "options": opts}
}

// ChatStream implements Streamer for Ollama (/api/chat, stream:true, NDJSON).
// Lines that aren't JSON are skipped; an {"error"} object fails the answer
// (also mid-stream); the stream must end with "done":true; <think> blocks
// of reasoning models are not passed on.
func (o *Ollama) ChatStream(ctx context.Context, req StreamRequest, onToken func(string)) (Usage, error) {
	body := o.ollamaChatBody(req)
	var u Usage
	done := false
	tf := &thinkFilter{emit: onToken}
	err := o.stream(ctx, "/api/chat", body, func(l []byte) error {
		var ch struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			Done            bool   `json:"done"`
			DoneReason      string `json:"done_reason"`
			PromptEvalCount int    `json:"prompt_eval_count"`
			EvalCount       int    `json:"eval_count"`
			Error           any    `json:"error"`
		}
		if json.Unmarshal(l, &ch) != nil {
			return nil
		}
		if ch.Error != nil {
			msg := fmt.Sprint(ch.Error)
			if m, ok := ch.Error.(map[string]any); ok && m["message"] != nil {
				msg = fmt.Sprint(m["message"])
			}
			if msg == "" {
				msg = "unknown error"
			}
			return errors.New(msg)
		}
		if ch.Message.Content != "" {
			tf.feed(ch.Message.Content)
		}
		if ch.Done {
			tf.flush()
			u = Usage{In: ch.PromptEvalCount, Out: ch.EvalCount}
			done = true
			return errStreamDone
		}
		return nil
	})
	if err == nil && !done {
		err = errors.New("the answer ended early")
	}
	return u, err
}

// thinkFilter drops <think>…</think> from a token stream (tags may be split
// across tokens).
type thinkFilter struct {
	in   bool
	buf  string
	emit func(string)
}

const thinkOpen, thinkClose = "<think>", "</think>"

func (f *thinkFilter) feed(t string) {
	f.buf += t
	for {
		if f.in {
			i := strings.Index(f.buf, thinkClose)
			if i < 0 {
				if k := len(f.buf) - len(thinkClose); k > 0 {
					f.buf = f.buf[k:]
				}
				return
			}
			f.buf = strings.TrimLeft(f.buf[i+len(thinkClose):], " \r\n")
			f.in = false
			continue
		}
		if i := strings.Index(f.buf, thinkOpen); i >= 0 {
			if i > 0 {
				f.emit(f.buf[:i])
			}
			f.buf = f.buf[i+len(thinkOpen):]
			f.in = true
			continue
		}
		k := partialPrefix(f.buf, thinkOpen)
		if out := f.buf[:len(f.buf)-k]; out != "" {
			f.emit(out)
		}
		f.buf = f.buf[len(f.buf)-k:]
		return
	}
}

func (f *thinkFilter) flush() {
	if !f.in && f.buf != "" {
		f.emit(f.buf)
	}
	f.buf = ""
}

// partialPrefix: length of the longest suffix of s that is a proper prefix of tag.
func partialPrefix(s, tag string) int {
	for k := min(len(s), len(tag)-1); k > 0; k-- {
		if strings.HasSuffix(s, tag[:k]) {
			return k
		}
	}
	return 0
}

// ChatStream implements Streamer for the lazily started local Ollama.
func (o *autoOllama) ChatStream(ctx context.Context, req StreamRequest, onToken func(string)) (Usage, error) {
	var u Usage
	err := o.do(ctx, req.Model, func() (e error) { u, e = o.Ollama.ChatStream(ctx, req, onToken); return })
	return u, err
}

// sseData returns the payload of an SSE "data:" line (nil otherwise).
func sseData(l []byte) []byte {
	if !bytes.HasPrefix(l, []byte("data:")) {
		return nil
	}
	return bytes.TrimSpace(l[5:])
}

// ChatStream implements Streamer for OpenAI-compatible servers.
func (p *OpenAI) ChatStream(ctx context.Context, req StreamRequest, onToken func(string)) (Usage, error) {
	body := map[string]any{"model": req.Model, "messages": msgsWithSystem(req.System, req.Messages), "stream": true, "temperature": 0.2}
	if req.MaxTokens > 0 {
		body["max_tokens"] = req.MaxTokens
	}
	if p.name == ProvOpenAI {
		body["stream_options"] = map[string]any{"include_usage": true}
	}
	var u Usage
	err := p.stream(ctx, "/v1/chat/completions", body, func(l []byte) error {
		d := sseData(l)
		if d == nil {
			return nil
		}
		if string(d) == "[DONE]" {
			return errStreamDone
		}
		var ch struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
					Refusal string `json:"refusal"`
				} `json:"delta"`
			} `json:"choices"`
			Usage *struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
			} `json:"usage"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(d, &ch) != nil {
			return nil
		}
		if ch.Error != nil {
			return errors.New(ch.Error.Message)
		}
		if ch.Usage != nil {
			u = Usage{In: ch.Usage.PromptTokens, Out: ch.Usage.CompletionTokens}
		}
		for _, c := range ch.Choices {
			if c.Delta.Refusal != "" {
				return fmt.Errorf("model refused: %s", c.Delta.Refusal)
			}
			if c.Delta.Content != "" {
				onToken(c.Delta.Content)
			}
		}
		return nil
	})
	return u, err
}

// ChatStream implements Streamer for Anthropic's Messages API.
func (p *Anthropic) ChatStream(ctx context.Context, req StreamRequest, onToken func(string)) (Usage, error) {
	maxTok := req.MaxTokens
	if maxTok <= 0 {
		maxTok = 2048
	}
	var msgs []map[string]any
	for _, m := range req.Messages {
		role := m.Role
		if role != "assistant" {
			role = "user"
		}
		if n := len(msgs); n > 0 && msgs[n-1]["role"] == role { // the API wants alternating roles
			msgs[n-1]["content"] = msgs[n-1]["content"].(string) + "\n\n" + m.Content
			continue
		}
		msgs = append(msgs, map[string]any{"role": role, "content": m.Content})
	}
	if len(msgs) > 0 && msgs[0]["role"] == "assistant" {
		msgs = msgs[1:]
	}
	body := map[string]any{"model": req.Model, "max_tokens": maxTok, "temperature": 0.2, "messages": msgs, "stream": true}
	if req.System != "" {
		body["system"] = req.System
	}
	var u Usage
	err := p.stream(ctx, "/v1/messages", body, func(l []byte) error {
		d := sseData(l)
		if d == nil {
			return nil
		}
		var ev struct {
			Type  string `json:"type"`
			Delta struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"delta"`
			Message struct {
				Usage struct {
					InputTokens int `json:"input_tokens"`
				} `json:"usage"`
			} `json:"message"`
			Usage struct {
				OutputTokens int `json:"output_tokens"`
			} `json:"usage"`
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(d, &ev) != nil {
			return nil
		}
		switch ev.Type {
		case "message_start":
			u.In = ev.Message.Usage.InputTokens
		case "content_block_delta":
			if ev.Delta.Type == "text_delta" && ev.Delta.Text != "" {
				onToken(ev.Delta.Text)
			}
		case "message_delta":
			if ev.Usage.OutputTokens > 0 {
				u.Out = ev.Usage.OutputTokens
			}
		case "message_stop":
			return errStreamDone
		case "error":
			return errors.New(ev.Error.Message)
		}
		return nil
	})
	return u, err
}

// ChatStream implements Streamer for the Apple bridge (not streamed: the
// whole answer arrives as one token).
func (a Apple) ChatStream(ctx context.Context, req StreamRequest, onToken func(string)) (Usage, error) {
	var b strings.Builder
	for i, m := range req.Messages {
		if i == len(req.Messages)-1 && m.Role == "user" {
			b.WriteString(m.Content)
			break
		}
		if m.Role == "assistant" {
			b.WriteString("Assistant (earlier): ")
		} else {
			b.WriteString("User (earlier): ")
		}
		b.WriteString(m.Content + "\n\n")
	}
	r, err := a.B.call(ctx, &AppleRequest{Op: "chat", Model: req.Model, System: req.System, User: b.String()})
	if err != nil {
		return Usage{}, err
	}
	if strings.TrimSpace(r.Text) == "" {
		return Usage{}, errors.New("empty answer")
	}
	onToken(r.Text)
	return Usage{In: r.In, Out: r.Out}, nil
}

// ---------------------------------------------------------------- service

// ChatSteps returns the usable steps of the chat chain (providers enabled
// and configured, budget left). Privacy is checked per request.
func (s *Service) ChatSteps() ([]step, string) {
	set := s.Settings()
	if !set.UseModels {
		return nil, ErrModelsOff.Error()
	}
	var out []step
	var why []string
	s.learnOllamaTask(context.Background(), set, TaskChat)
	for _, st := range s.chain(set, TaskChat) {
		if st.Provider == ProvLexical {
			continue
		}
		if st.Model == "" {
			why = append(why, st.Provider+": no model configured")
			continue
		}
		if err := s.budgetOK(set, st); err != nil {
			why = append(why, st.Provider+": "+err.Error())
			continue
		}
		p, err := s.provider(set, st.Provider)
		if err != nil {
			why = append(why, st.Provider+": "+err.Error())
			continue
		}
		if _, ok := p.(Streamer); !ok {
			continue
		}
		out = append(out, st)
	}
	if len(out) == 0 {
		if len(why) == 0 {
			return nil, "no chat model available"
		}
		return nil, "no chat model available (" + strings.Join(why, "; ") + ")"
	}
	return out, ""
}

// ChatStream runs one step of the chat chain for a prompt built from the
// passages of paths.
func (s *Service) ChatStream(ctx context.Context, st step, paths []string, req StreamRequest, onToken func(string)) error {
	set := s.Settings()
	if !set.UseModels {
		return ErrModelsOff
	}
	s.learnOllama(ctx, set, st.Provider, st.Model)
	st.Locality = s.stepLocality(set, st.Provider, st.Model)
	st.Cloud = st.Locality != LocThisMac
	if err := privacyGate(s.Privacy.MinLevel(paths), st); err != nil {
		return err
	}
	if err := s.budgetOK(set, st); err != nil {
		return err
	}
	p, err := s.provider(set, st.Provider)
	if err != nil {
		return err
	}
	sp, ok := p.(Streamer)
	if !ok {
		return ErrUnsupported
	}
	if req.bytes() > maxPromptBytes && len(req.Messages) > 0 {
		last := &req.Messages[len(req.Messages)-1]
		last.Content = truncateUTF8(last.Content, max(1024, maxPromptBytes-(req.bytes()-len(last.Content))))
	}
	req.Model = st.Model
	start := time.Now()
	n := req.bytes()
	u, err := sp.ChatStream(ctx, req, onToken)
	s.addUsage(st, u, n)
	s.logReq(TaskChat, st, paths, n, u, start, err)
	if err != nil && st.Provider == ProvOllama && ctx.Err() == nil && isConnRefused(err) {
		err = &friendlyErr{msg: "Ollama isn't running", err: err}
	}
	return err
}

// friendlyErr shows msg but keeps the cause for errors.Is/As.
type friendlyErr struct {
	msg string
	err error
}

func (e *friendlyErr) Error() string { return e.msg }
func (e *friendlyErr) Unwrap() error { return e.err }

// ChatSteps implements mind.ChatModels.
func (x *MindModels) ChatSteps() ([]mind.ChatStep, string) {
	steps, why := x.S.ChatSteps()
	out := make([]mind.ChatStep, 0, len(steps))
	for _, st := range steps {
		out = append(out, mind.ChatStep{Provider: st.Provider, Model: st.Model, Cloud: st.Cloud})
	}
	return out, why
}

// ChatStream implements mind.ChatModels.
func (x *MindModels) ChatStream(ctx context.Context, st mind.ChatStep, paths []string, system string, msgs []mind.ChatMessage, onToken func(string)) error {
	req := StreamRequest{System: system, MaxTokens: 1500}
	for _, m := range msgs {
		req.Messages = append(req.Messages, ChatMsg{Role: m.Role, Content: m.Content})
	}
	return x.S.ChatStream(ctx, step{Provider: st.Provider, Model: st.Model, Cloud: st.Cloud}, paths, req, onToken)
}
