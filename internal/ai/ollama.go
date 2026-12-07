package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// DefaultOllamaURL is Ollama's standard local address.
const DefaultOllamaURL = "http://127.0.0.1:11434"

// OllamaURLEnv, when set, replaces DefaultOllamaURL as the address the
// default settings and a provider without an address use. The test suites
// point it at a closed port, so an Ollama the developer has running is
// never asked.
const OllamaURLEnv = "STROM_OLLAMA_URL"

func defaultOllamaURL() string {
	if u := os.Getenv(OllamaURLEnv); u != "" {
		return u
	}
	return DefaultOllamaURL
}

// Ollama talks to a local Ollama server.
type Ollama struct {
	httpBase
	KeepAlive string
}

// NewOllama returns an Ollama provider (client may be nil).
func NewOllama(baseURL string, client *http.Client, timeout time.Duration) *Ollama {
	if baseURL == "" {
		baseURL = defaultOllamaURL()
	}
	return &Ollama{httpBase: newHTTPBase(baseURL, timeout, client), KeepAlive: "5m"}
}

func (o *Ollama) Name() string { return ProvOllama }

// Models lists installed models (/api/tags).
func (o *Ollama) Models(ctx context.Context) ([]ModelInfo, error) {
	var out struct {
		Models []struct {
			Name       string `json:"name"`
			Model      string `json:"model"`
			Size       int64  `json:"size"`
			ModifiedAt string `json:"modified_at"`
			// set for Ollama's cloud models: the request goes on to this host
			RemoteModel string `json:"remote_model"`
			RemoteHost  string `json:"remote_host"`
			Details     struct {
				Family string `json:"family"`
			} `json:"details"`
		} `json:"models"`
	}
	if err := o.doJSON(ctx, http.MethodGet, "/api/tags", nil, &out, modelsTimeout); err != nil {
		return nil, err
	}
	res := make([]ModelInfo, 0, len(out.Models))
	for _, m := range out.Models {
		n := m.Name
		if n == "" {
			n = m.Model
		}
		res = append(res, ModelInfo{Name: n, Size: m.Size, Family: m.Details.Family, Modified: m.ModifiedAt,
			Remote: m.RemoteModel != "" || m.RemoteHost != ""})
	}
	return res, nil
}

// Chat calls /api/chat with format = JSON schema, stream:false.
func (o *Ollama) Chat(ctx context.Context, req ChatRequest) (ChatResponse, error) {
	msgs := []map[string]string{}
	if req.System != "" {
		msgs = append(msgs, map[string]string{"role": "system", "content": req.System})
	}
	msgs = append(msgs, map[string]string{"role": "user", "content": req.User})
	body := map[string]any{
		"model":      req.Model,
		"messages":   msgs,
		"stream":     false,
		"keep_alive": o.KeepAlive,
		"options":    map[string]any{"temperature": 0},
	}
	if req.Schema != nil {
		body["format"] = req.Schema
	} else {
		body["format"] = "json"
	}
	if req.MaxTokens > 0 {
		body["options"].(map[string]any)["num_predict"] = req.MaxTokens
	}
	var out struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		PromptEvalCount int    `json:"prompt_eval_count"`
		EvalCount       int    `json:"eval_count"`
		Error           string `json:"error"`
	}
	if err := o.doJSON(ctx, http.MethodPost, "/api/chat", body, &out, 0); err != nil {
		return ChatResponse{}, err
	}
	if out.Error != "" {
		return ChatResponse{}, errors.New(out.Error)
	}
	return ChatResponse{Text: out.Message.Content, Usage: Usage{In: out.PromptEvalCount, Out: out.EvalCount}}, nil
}

// Embed calls /api/embed.
func (o *Ollama) Embed(ctx context.Context, model string, texts []string) ([][]float32, Usage, error) {
	body := map[string]any{"model": model, "input": texts, "keep_alive": o.KeepAlive, "truncate": true}
	var out struct {
		Embeddings      [][]float32 `json:"embeddings"`
		PromptEvalCount int         `json:"prompt_eval_count"`
	}
	if err := o.doJSON(ctx, http.MethodPost, "/api/embed", body, &out, 0); err != nil {
		return nil, Usage{}, err
	}
	if len(out.Embeddings) != len(texts) {
		return nil, Usage{}, fmt.Errorf("ollama returned %d embeddings for %d inputs", len(out.Embeddings), len(texts))
	}
	return out.Embeddings, Usage{In: out.PromptEvalCount}, nil
}

// PullProgress is one line of /api/pull's progress stream.
type PullProgress struct {
	Status    string `json:"status"`
	Digest    string `json:"digest,omitempty"`
	Total     int64  `json:"total,omitempty"`
	Completed int64  `json:"completed,omitempty"`
	Error     string `json:"error,omitempty"`
}

// Pull downloads a model, calling fn for every progress line. It has no
// overall timeout (big models take long); cancel ctx to stop. A stall of
// more than 2 minutes between lines fails the pull.
func (o *Ollama) Pull(ctx context.Context, model string, fn func(PullProgress)) error {
	payload, _ := json.Marshal(map[string]any{"model": model, "stream": true})
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodPost, o.baseURL+"/api/pull", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := o.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return &HTTPError{Status: resp.StatusCode, Body: string(b)}
	}
	stall := time.AfterFunc(pullStall, cancel)
	defer stall.Stop()
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	success := false
	for sc.Scan() {
		stall.Reset(pullStall)
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var p PullProgress
		if err := json.Unmarshal([]byte(line), &p); err != nil {
			continue
		}
		if p.Error != "" {
			return errors.New(p.Error)
		}
		if p.Status == "success" {
			success = true
		}
		if fn != nil {
			fn(p)
		}
	}
	if err := sc.Err(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !success {
		return errors.New("the download ended before it finished")
	}
	return nil
}

var pullStall = 2 * time.Minute

// Version returns Ollama's version (health check).
func (o *Ollama) Version(ctx context.Context) (string, error) {
	var out struct {
		Version string `json:"version"`
	}
	err := o.doJSON(ctx, http.MethodGet, "/api/version", nil, &out, modelsTimeout)
	return out.Version, err
}
