package ai

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sync"
	"time"
)

// Lexical is the built-in engine (embeddings + keyword only). It never
// sends anything anywhere: Embed returns ErrBuiltin so the caller uses
// mind's own hashed TF-IDF vectors; Chat is unsupported.
type Lexical struct{}

func (Lexical) Name() string { return ProvLexical }
func (Lexical) Models(context.Context) ([]ModelInfo, error) {
	return []ModelInfo{{Name: "lexical", Family: "built-in"}}, nil
}
func (Lexical) Chat(context.Context, ChatRequest) (ChatResponse, error) {
	return ChatResponse{}, ErrUnsupported
}
func (Lexical) Embed(context.Context, string, []string) ([][]float32, Usage, error) {
	return nil, Usage{}, ErrBuiltin
}

// ---------------------------------------------------------------- Apple

// AppleRequest is one job for the native shell's on-device model
// (GET /api/mind/apple/next).
type AppleRequest struct {
	ID     string          `json:"id"`
	Op     string          `json:"op"` // "chat" | "embed"
	Model  string          `json:"model,omitempty"`
	System string          `json:"system,omitempty"`
	User   string          `json:"user,omitempty"`
	Schema json.RawMessage `json:"schema,omitempty"`
	Texts  []string        `json:"texts,omitempty"`
}

// AppleResult is the native shell's answer (POST /api/mind/apple/result).
type AppleResult struct {
	ID      string      `json:"id"`
	Text    string      `json:"text,omitempty"`
	Vectors [][]float32 `json:"vectors,omitempty"`
	Error   string      `json:"error,omitempty"`
	In      int         `json:"tokensIn,omitempty"`
	Out     int         `json:"tokensOut,omitempty"`
}

// AppleBridge queues requests for the native shell, which polls them. It is
// optional: without a registered, polling shell the provider is
// unavailable and the router falls back.
type AppleBridge struct {
	mu        sync.Mutex
	available bool
	models    []string
	embed     bool
	lastSeen  time.Time
	queue     []*AppleRequest
	wake      chan struct{}
	waiting   map[string]chan AppleResult
	now       func() time.Time
}

// appleStale: the shell counts as gone when it has not polled for this long.
const appleStale = 90 * time.Second

// appleTimeout bounds one on-device request.
var appleTimeout = 60 * time.Second

// NewAppleBridge returns an empty bridge.
func NewAppleBridge() *AppleBridge {
	return &AppleBridge{wake: make(chan struct{}), waiting: map[string]chan AppleResult{}, now: time.Now}
}

// Register records the shell's capability (POST /api/mind/apple).
func (b *AppleBridge) Register(available bool, models []string, embed bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.available = available
	b.models = append([]string(nil), models...)
	b.embed = embed
	b.lastSeen = b.now()
	if !available {
		b.failAllLocked("the on-device model is not available")
	}
}

// Status reports availability and models.
func (b *AppleBridge) Status() (available bool, models []string, embed bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.availLocked(), append([]string(nil), b.models...), b.embed
}

func (b *AppleBridge) availLocked() bool {
	return b.available && b.now().Sub(b.lastSeen) < appleStale
}

func (b *AppleBridge) failAllLocked(msg string) {
	for id, ch := range b.waiting {
		select {
		case ch <- AppleResult{ID: id, Error: msg}:
		default:
		}
	}
	b.queue = nil
}

// Next waits up to wait for a queued request (long poll by the shell).
func (b *AppleBridge) Next(ctx context.Context, wait time.Duration) *AppleRequest {
	deadline := time.NewTimer(wait)
	defer deadline.Stop()
	for {
		b.mu.Lock()
		b.lastSeen = b.now()
		if len(b.queue) > 0 {
			r := b.queue[0]
			b.queue = b.queue[1:]
			b.mu.Unlock()
			return r
		}
		wake := b.wake
		b.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil
		case <-deadline.C:
			return nil
		case <-wake:
		}
	}
}

// Result delivers the shell's answer.
func (b *AppleBridge) Result(r AppleResult) error {
	b.mu.Lock()
	ch, ok := b.waiting[r.ID]
	b.lastSeen = b.now()
	b.mu.Unlock()
	if !ok {
		return errors.New("unknown or expired request id")
	}
	select {
	case ch <- r:
	default:
	}
	return nil
}

func (b *AppleBridge) call(ctx context.Context, req *AppleRequest) (AppleResult, error) {
	id := make([]byte, 8)
	rand.Read(id)
	req.ID = hex.EncodeToString(id)
	ch := make(chan AppleResult, 1)
	b.mu.Lock()
	if !b.availLocked() {
		b.mu.Unlock()
		return AppleResult{}, ErrUnavailable
	}
	b.waiting[req.ID] = ch
	b.queue = append(b.queue, req)
	close(b.wake)
	b.wake = make(chan struct{})
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		delete(b.waiting, req.ID)
		for i, q := range b.queue {
			if q == req {
				b.queue = append(b.queue[:i], b.queue[i+1:]...)
				break
			}
		}
		b.mu.Unlock()
	}()
	t := time.NewTimer(appleTimeout)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return AppleResult{}, ctx.Err()
	case <-t.C:
		return AppleResult{}, context.DeadlineExceeded
	case r := <-ch:
		if r.Error != "" {
			return r, errors.New(r.Error)
		}
		return r, nil
	}
}

// Apple is the provider view of the bridge.
type Apple struct{ B *AppleBridge }

func (a Apple) Name() string { return ProvApple }

func (a Apple) Models(context.Context) ([]ModelInfo, error) {
	ok, models, _ := a.B.Status()
	if !ok {
		return nil, ErrUnavailable
	}
	res := []ModelInfo{}
	for _, m := range models {
		res = append(res, ModelInfo{Name: m, Family: "apple"})
	}
	return res, nil
}

func (a Apple) Chat(ctx context.Context, req ChatRequest) (ChatResponse, error) {
	r, err := a.B.call(ctx, &AppleRequest{Op: "chat", Model: req.Model, System: req.System, User: req.User, Schema: MarshalSchema(req.Schema)})
	if err != nil {
		return ChatResponse{}, err
	}
	return ChatResponse{Text: r.Text, Usage: Usage{In: r.In, Out: r.Out}}, nil
}

func (a Apple) Embed(ctx context.Context, model string, texts []string) ([][]float32, Usage, error) {
	if _, _, embed := a.B.Status(); !embed {
		return nil, Usage{}, ErrUnsupported
	}
	r, err := a.B.call(ctx, &AppleRequest{Op: "embed", Model: model, Texts: texts})
	if err != nil {
		return nil, Usage{}, err
	}
	if len(r.Vectors) != len(texts) {
		return nil, Usage{}, errors.New("wrong number of vectors from the on-device model")
	}
	return r.Vectors, Usage{In: r.In}, nil
}
