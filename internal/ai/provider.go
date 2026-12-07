package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Provider names (settings keys, log values).
const (
	ProvOllama       = "ollama"
	ProvApple        = "apple"
	ProvOpenAICompat = "openai-compatible"
	ProvAnthropic    = "anthropic"
	ProvOpenAI       = "openai"
	ProvLexical      = "lexical"
)

// AllProviders in display order.
var AllProviders = []string{ProvOllama, ProvApple, ProvOpenAICompat, ProvAnthropic, ProvOpenAI, ProvLexical}

// Locality values: where a provider's requests go.
const (
	LocThisMac = "this-mac" // loopback address or Unix socket, or an on-device model
	LocNetwork = "network"  // any other host: another machine, a LAN server, a name
	LocCloud   = "cloud"    // a hosted cloud service (Anthropic, OpenAI)
)

// Locality classifies a configured provider. A provider is "this Mac" only
// when its base URL host is loopback (127.0.0.0/8, ::1, the literal name
// localhost) or a Unix socket; other names are never resolved through DNS
// to decide. Everything else needs folder level Cloud.
func Locality(provider, baseURL string) string {
	switch provider {
	case ProvAnthropic, ProvOpenAI:
		return LocCloud
	case ProvOllama, ProvOpenAICompat:
		if isLoopbackURL(baseURL) {
			return LocThisMac
		}
		return LocNetwork
	}
	return LocThisMac // apple (on-device), lexical (built in)
}

// modelLocality is Locality for one model. Ollama's cloud models run
// through the local Ollama API, which passes the prompt on to Ollama's
// hosted service, so the base URL alone would call them "this Mac": a model
// named as one (isCloudModelName) or listed by Ollama as remote (remote, may
// be nil) is a hosted cloud service. This also covers an OpenAI-compatible
// server on this Mac, which may be Ollama's /v1.
func modelLocality(provider, baseURL, model string, remote func(string) bool) string {
	loc := Locality(provider, baseURL)
	if provider == ProvOllama || provider == ProvOpenAICompat {
		if isCloudModelName(model) || remote != nil && remote(model) {
			return LocCloud
		}
	}
	return loc
}

// isCloudModelName reports whether model carries Ollama's cloud tag: the
// tag is "cloud" or ends in "-cloud" ("example:120b-cloud", "sample-4.6:cloud").
func isCloudModelName(model string) bool {
	_, tag, ok := strings.Cut(ollamaBaseName(model), ":")
	return ok && (tag == "cloud" || strings.HasSuffix(tag, "-cloud"))
}

// ollamaBaseName is model lower-cased without its namespace or registry
// ("registry/ns/name:tag" → "name:tag").
func ollamaBaseName(model string) string {
	m := strings.ToLower(strings.TrimSpace(model))
	if i := strings.LastIndexByte(m, '/'); i >= 0 {
		m = m[i+1:]
	}
	return m
}

// IsCloud reports whether a provider sends data off this Mac (locality
// "network" or "cloud"): such a provider needs folder level Cloud.
func IsCloud(provider, baseURL string) bool {
	return Locality(provider, baseURL) != LocThisMac
}

// isLoopbackURL: the host of u is loopback or u is a Unix socket address.
func isLoopbackURL(u string) bool {
	u = strings.TrimSpace(u)
	if u == "" {
		return false
	}
	low := strings.ToLower(u)
	for _, p := range []string{"unix:", "http+unix:", "https+unix:"} {
		if strings.HasPrefix(low, p) {
			return true
		}
	}
	if !strings.Contains(u, "://") {
		u = "http://" + u
	}
	pu, err := url.Parse(u)
	if err != nil {
		return false
	}
	host := strings.ToLower(pu.Hostname())
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// ModelInfo is one model a provider offers.
type ModelInfo struct {
	Name     string `json:"name"`
	Size     int64  `json:"size,omitempty"`
	Family   string `json:"family,omitempty"`
	Modified string `json:"modified,omitempty"`
	// Remote: Ollama lists it with a remote host (a cloud model it passes
	// requests on to); it needs folder level Cloud.
	Remote bool `json:"remote,omitempty"`
}

// ChatRequest asks for one JSON answer.
type ChatRequest struct {
	Model      string
	System     string
	User       string
	Schema     *Schema
	SchemaName string
	MaxTokens  int
}

// Usage counts tokens when the provider reports them.
type Usage struct {
	In  int `json:"in"`
	Out int `json:"out"`
}

// ChatResponse is the raw answer text (validated by the caller).
type ChatResponse struct {
	Text  string
	Usage Usage
}

// Provider is one model backend.
type Provider interface {
	Name() string
	Models(ctx context.Context) ([]ModelInfo, error)
	Chat(ctx context.Context, req ChatRequest) (ChatResponse, error)
	Embed(ctx context.Context, model string, texts []string) ([][]float32, Usage, error)
}

// Errors.
var (
	// ErrUnsupported: the provider cannot do this task (e.g. Anthropic
	// embeddings, lexical chat); the router falls back.
	ErrUnsupported = errors.New("not supported by this provider")
	// ErrBuiltin: the lexical provider; callers use mind's built-in engine.
	ErrBuiltin = errors.New("use the built-in lexical engine")
	// ErrUnavailable: provider not configured/running.
	ErrUnavailable = errors.New("provider unavailable")
	// ErrPrivacy: the folder's privacy level forbids this provider.
	ErrPrivacy = errors.New("blocked by the folder's privacy level")
	// ErrBudget: cloud token budget exhausted.
	ErrBudget = errors.New("monthly cloud token budget exhausted")
	// ErrPolicy: the load policy currently forbids model work.
	ErrPolicy = errors.New("paused by the load policy")
	// ErrNotInBuild: language models are not part of this build.
	ErrNotInBuild = errors.New("language models are not part of this build of Strom")
)

// ModelsAllowed reports whether this build may use language models (Ollama,
// Apple's on-device model, OpenAI-compatible servers, cloud services). A
// normal build sets it to false (main.go): then no provider but the built-in
// lexical engine is ever created, Ollama is never started, no request leaves
// for a model and no key is read. Tests keep the default.
var ModelsAllowed = func() bool { return true }

// HTTPError is a non-2xx answer.
type HTTPError struct {
	Status int
	Body   string
}

func (e *HTTPError) Error() string {
	b := e.Body
	if len(b) > 300 {
		b = b[:300] + "…"
	}
	return fmt.Sprintf("HTTP %d: %s", e.Status, strings.TrimSpace(b))
}

// Limits for all provider traffic.
const (
	maxResponseBytes = 16 << 20
	maxRequestBytes  = 4 << 20
	defaultTimeout   = 120 * time.Second
	modelsTimeout    = 5 * time.Second
)

// httpBase is embedded by the HTTP providers.
type httpBase struct {
	client  *http.Client
	baseURL string
	timeout time.Duration
	headers func(h http.Header)
}

func newHTTPBase(baseURL string, timeout time.Duration, client *http.Client) httpBase {
	if client == nil {
		client = &http.Client{Transport: http.DefaultTransport}
	}
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	return httpBase{client: client, baseURL: strings.TrimRight(baseURL, "/"), timeout: timeout}
}

// retryable reports whether a failed request may be retried once.
func retryable(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	var he *HTTPError
	if errors.As(err, &he) {
		return he.Status == 429 || he.Status >= 500
	}
	var ne net.Error
	if errors.As(err, &ne) {
		return true
	}
	return errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, context.DeadlineExceeded)
}

// retryDelay is the pause before the single retry (tests shorten it).
var retryDelay = 500 * time.Millisecond

// doJSON sends method path with body (JSON) and decodes the answer into
// out. Network errors, 429 and 5xx are retried once.
func (b *httpBase) doJSON(ctx context.Context, method, path string, body, out any, timeout time.Duration) error {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return err
		}
		if len(payload) > maxRequestBytes {
			return fmt.Errorf("request too large (%d bytes)", len(payload))
		}
	}
	if timeout <= 0 {
		timeout = b.timeout
	}
	var err error
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(retryDelay):
			}
		}
		err = b.once(ctx, method, path, payload, out, timeout)
		if !retryable(err) || ctx.Err() != nil {
			return err
		}
	}
	return err
}

func (b *httpBase) once(ctx context.Context, method, path string, payload []byte, out any, timeout time.Duration) error {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var rd io.Reader
	if payload != nil {
		rd = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(cctx, method, b.baseURL+path, rd)
	if err != nil {
		return err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Strom")
	if b.headers != nil {
		b.headers(req.Header)
	}
	resp, err := b.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return err
	}
	if len(data) > maxResponseBytes {
		return fmt.Errorf("response too large")
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return &HTTPError{Status: resp.StatusCode, Body: string(data)}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("malformed provider response: %v", err)
	}
	return nil
}

// CheckProvider reports whether the named provider could be created now
// (nil) or why not. For tests and the settings page.
func (s *Service) CheckProvider(name string) error {
	_, err := s.provider(s.Settings(), name)
	return err
}
