package ai

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Default base URLs.
const (
	DefaultOpenAIURL       = "https://api.openai.com"
	DefaultOpenAICompatURL = "http://127.0.0.1:1234"
)

// OpenAI is an OpenAI-compatible server (/v1/models, /v1/chat/completions,
// /v1/embeddings): api.openai.com, LM Studio, llama.cpp server, vLLM….
type OpenAI struct {
	httpBase
	name string
}

// NewOpenAI returns a provider named name ("openai" or
// "openai-compatible"). key may be empty for local servers. baseURL may
// end with /v1 or not.
func NewOpenAI(name, baseURL, key string, client *http.Client, timeout time.Duration) *OpenAI {
	if baseURL == "" {
		baseURL = DefaultOpenAICompatURL
		if name == ProvOpenAI {
			baseURL = DefaultOpenAIURL
		}
	}
	baseURL = strings.TrimSuffix(strings.TrimRight(baseURL, "/"), "/v1")
	p := &OpenAI{httpBase: newHTTPBase(baseURL, timeout, client), name: name}
	if key != "" {
		p.headers = func(h http.Header) { h.Set("Authorization", "Bearer "+key) }
	}
	return p
}

func (p *OpenAI) Name() string { return p.name }

func (p *OpenAI) Models(ctx context.Context) ([]ModelInfo, error) {
	var out struct {
		Data []struct {
			ID      string `json:"id"`
			OwnedBy string `json:"owned_by"`
		} `json:"data"`
	}
	if err := p.doJSON(ctx, http.MethodGet, "/v1/models", nil, &out, modelsTimeout); err != nil {
		return nil, err
	}
	res := make([]ModelInfo, 0, len(out.Data))
	for _, m := range out.Data {
		res = append(res, ModelInfo{Name: m.ID, Family: m.OwnedBy})
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Name < res[j].Name })
	return res, nil
}

var schemaNameRe = regexp.MustCompile(`[^A-Za-z0-9_-]`)

func (p *OpenAI) Chat(ctx context.Context, req ChatRequest) (ChatResponse, error) {
	msgs := []map[string]string{}
	if req.System != "" {
		msgs = append(msgs, map[string]string{"role": "system", "content": req.System})
	}
	msgs = append(msgs, map[string]string{"role": "user", "content": req.User})
	body := map[string]any{"model": req.Model, "messages": msgs, "temperature": 0}
	if req.MaxTokens > 0 {
		body["max_tokens"] = req.MaxTokens
	}
	if req.Schema != nil {
		name := schemaNameRe.ReplaceAllString(req.SchemaName, "_")
		if name == "" {
			name = "answer"
		}
		// strict:false — Strom's schemas use optional properties, which
		// strict mode rejects; the answer is validated locally anyway.
		body["response_format"] = map[string]any{
			"type":        "json_schema",
			"json_schema": map[string]any{"name": name, "schema": req.Schema, "strict": false},
		}
	} else {
		body["response_format"] = map[string]any{"type": "json_object"}
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
				Refusal string `json:"refusal"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := p.doJSON(ctx, http.MethodPost, "/v1/chat/completions", body, &out, 0); err != nil {
		return ChatResponse{}, err
	}
	u := Usage{In: out.Usage.PromptTokens, Out: out.Usage.CompletionTokens}
	if len(out.Choices) == 0 {
		return ChatResponse{Usage: u}, fmt.Errorf("empty answer")
	}
	if r := out.Choices[0].Message.Refusal; r != "" {
		return ChatResponse{Usage: u}, fmt.Errorf("model refused: %s", r)
	}
	return ChatResponse{Text: out.Choices[0].Message.Content, Usage: u}, nil
}

func (p *OpenAI) Embed(ctx context.Context, model string, texts []string) ([][]float32, Usage, error) {
	body := map[string]any{"model": model, "input": texts}
	var out struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
		Usage struct {
			PromptTokens int `json:"prompt_tokens"`
		} `json:"usage"`
	}
	if err := p.doJSON(ctx, http.MethodPost, "/v1/embeddings", body, &out, 0); err != nil {
		return nil, Usage{}, err
	}
	if len(out.Data) != len(texts) {
		return nil, Usage{}, fmt.Errorf("%d embeddings for %d inputs", len(out.Data), len(texts))
	}
	res := make([][]float32, len(texts))
	for i, d := range out.Data {
		idx := d.Index
		if idx < 0 || idx >= len(res) || res[idx] != nil {
			idx = i
		}
		res[idx] = d.Embedding
	}
	return res, Usage{In: out.Usage.PromptTokens}, nil
}
