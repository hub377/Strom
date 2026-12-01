package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// DefaultAnthropicURL is the Messages API host.
const DefaultAnthropicURL = "https://api.anthropic.com"

// AnthropicVersion is the anthropic-version header value.
const AnthropicVersion = "2023-06-01"

// Anthropic calls the Messages API. Structured output is obtained by forcing
// a single tool call whose input_schema is the requested schema; the
// tool's input is the answer. No embeddings (the router falls back).
type Anthropic struct {
	httpBase
}

// NewAnthropic returns the provider; key is required.
func NewAnthropic(baseURL, key string, client *http.Client, timeout time.Duration) *Anthropic {
	if baseURL == "" {
		baseURL = DefaultAnthropicURL
	}
	p := &Anthropic{httpBase: newHTTPBase(baseURL, timeout, client)}
	p.headers = func(h http.Header) {
		h.Set("x-api-key", key)
		h.Set("anthropic-version", AnthropicVersion)
	}
	return p
}

func (p *Anthropic) Name() string { return ProvAnthropic }

func (p *Anthropic) Models(ctx context.Context) ([]ModelInfo, error) {
	var out struct {
		Data []struct {
			ID          string `json:"id"`
			DisplayName string `json:"display_name"`
			CreatedAt   string `json:"created_at"`
		} `json:"data"`
	}
	if err := p.doJSON(ctx, http.MethodGet, "/v1/models?limit=100", nil, &out, modelsTimeout); err != nil {
		return nil, err
	}
	res := make([]ModelInfo, 0, len(out.Data))
	for _, m := range out.Data {
		res = append(res, ModelInfo{Name: m.ID, Family: m.DisplayName, Modified: m.CreatedAt})
	}
	return res, nil
}

func (p *Anthropic) Chat(ctx context.Context, req ChatRequest) (ChatResponse, error) {
	maxTok := req.MaxTokens
	if maxTok <= 0 {
		maxTok = 2048
	}
	body := map[string]any{
		"model":       req.Model,
		"max_tokens":  maxTok,
		"temperature": 0,
		"messages":    []map[string]any{{"role": "user", "content": req.User}},
	}
	system := req.System
	useTool := req.Schema != nil && req.Schema.Type == "object"
	if useTool {
		name := schemaNameRe.ReplaceAllString(req.SchemaName, "_")
		if name == "" {
			name = "answer"
		}
		body["tools"] = []map[string]any{{
			"name":         name,
			"description":  "Return the answer in exactly this structure.",
			"input_schema": req.Schema,
		}}
		body["tool_choice"] = map[string]any{"type": "tool", "name": name}
	} else {
		system = strings.TrimSpace(system + "\n\nAnswer with one JSON value only, no prose, no code fences.")
		if req.Schema != nil {
			system += "\nJSON schema: " + string(MarshalSchema(req.Schema))
		}
	}
	if system != "" {
		body["system"] = system
	}
	var out struct {
		Content []struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
		StopReason string `json:"stop_reason"`
		Usage      struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := p.doJSON(ctx, http.MethodPost, "/v1/messages", body, &out, 0); err != nil {
		return ChatResponse{}, err
	}
	u := Usage{In: out.Usage.InputTokens, Out: out.Usage.OutputTokens}
	var text strings.Builder
	for _, c := range out.Content {
		if c.Type == "tool_use" && len(c.Input) > 0 {
			return ChatResponse{Text: string(c.Input), Usage: u}, nil
		}
		if c.Type == "text" {
			text.WriteString(c.Text)
		}
	}
	if text.Len() == 0 {
		return ChatResponse{Usage: u}, fmt.Errorf("empty answer (stop reason %q)", out.StopReason)
	}
	return ChatResponse{Text: text.String(), Usage: u}, nil
}

func (p *Anthropic) Embed(context.Context, string, []string) ([][]float32, Usage, error) {
	return nil, Usage{}, ErrUnsupported
}
