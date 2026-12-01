package ai

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// redirectTransport sends every request to target, whatever the URL says,
// so a configuration can name a host that is not on this Mac.
type redirectTransport struct{ target *url.URL }

func (rt redirectTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r2 := r.Clone(r.Context())
	r2.URL.Scheme, r2.URL.Host = rt.target.Scheme, rt.target.Host
	return http.DefaultTransport.RoundTrip(r2)
}

func TestLocality(t *testing.T) {
	cases := []struct{ prov, url, want string }{
		{ProvOllama, "http://127.0.0.1:11434", LocThisMac},
		{ProvOllama, "http://localhost:11434", LocThisMac},
		{ProvOllama, "http://[::1]:11434", LocThisMac},
		{ProvOllama, "unix:///tmp/o.sock", LocThisMac},
		{ProvOllama, "http://192.168.1.20:11434", LocNetwork},
		{ProvOllama, "http://studio.local:11434", LocNetwork},
		{ProvOpenAICompat, "http://127.0.0.1:1234/v1", LocThisMac},
		{ProvOpenAICompat, "https://api.example.com/v1", LocNetwork},
		{ProvAnthropic, "https://api.anthropic.com", LocCloud},
		{ProvOpenAI, "https://api.openai.com", LocCloud},
		{ProvApple, "", LocThisMac},
		{ProvLexical, "", LocThisMac},
	}
	for _, c := range cases {
		if got := Locality(c.prov, c.url); got != c.want {
			t.Errorf("Locality(%s, %s) = %s, want %s", c.prov, c.url, got, c.want)
		}
	}
}

// B-01: Ollama on another machine needs Cloud, is logged as leaving the
// Mac and is labelled "network" in the status.
func TestOllamaOnAnotherMachineB01(t *testing.T) {
	fake := ollamaFake(t, `{"summary":"remote"}`)
	target, _ := url.Parse(fake.URL)
	dir := t.TempDir()
	s := New(Options{Dir: dir, Keys: NewFileKeys(dir + "/keys.json"),
		Hardware: StaticProbe{MemBytes: 16 * gib, AppleSilicon: true, OS: "darwin"},
		Power:    staticPower{IdleSeconds: 1000, BatteryPercent: -1}, Timeout: 2 * time.Second,
		Client: &http.Client{Transport: redirectTransport{target}}})
	t.Cleanup(s.Close)
	mustSettings(t, s, `{"providers":{"ollama":{"baseURL":"http://192.0.2.10:11434"}},"routing":{"extract":{"provider":"ollama","fallback":[]}}}`)
	root := t.TempDir()
	loc, cld := filepath.Join(root, "local"), filepath.Join(root, "cloud")
	s.Privacy.Set(loc, LevelLocal)
	s.Privacy.Set(cld, LevelCloud)
	ask := func(p string) (Meta, error) {
		_, m, err := s.ChatJSON(context.Background(), ChatRequestSpec{Task: TaskExtract, Paths: []string{p}, User: "u", Schema: objSchema})
		return m, err
	}
	if _, err := ask(filepath.Join(loc, "a.txt")); !errors.Is(err, ErrNoModel) {
		t.Fatalf("Local content reached a network Ollama: %v", err)
	}
	if n := fake.count.Load(); n != 0 {
		t.Fatalf("the remote Ollama got %d requests for a Local folder", n)
	}
	if m, err := ask(filepath.Join(cld, "a.txt")); err != nil || m.Provider != ProvOllama {
		t.Fatalf("Cloud folder: %+v %v", m, err)
	}
	if _, _, err := s.Embed(context.Background(), []string{filepath.Join(loc, "a.txt")}, []string{"x"}); err == nil {
		t.Error("Local embedding went to a network Ollama")
	}
	var e LogEntry
	for _, x := range s.Log.Read(LogFilter{}) {
		if x.OK {
			e = x
		}
	}
	if !e.Cloud || e.Locality != LocNetwork {
		t.Errorf("log entry %+v: must record that the call left the Mac (cloud=true, locality=network)", e)
	}
	o := s.Overview(context.Background(), nil, true)
	for _, p := range o.Providers {
		if p.Provider == ProvOllama && (p.Locality != LocNetwork || !p.Cloud) {
			t.Errorf("status provider %+v", p)
		}
		if p.Provider == ProvLexical && p.Locality != LocThisMac {
			t.Errorf("lexical %+v", p)
		}
	}
	// the data of a network Ollama is not metered against the cloud budget
	if s.CloudUsage() != 0 {
		t.Errorf("budget counted a user's own Ollama: %d", s.CloudUsage())
	}
	// default (loopback) stays this-mac
	s2 := newTestService(t)
	for _, p := range s2.Overview(context.Background(), nil, true).Providers {
		if p.Provider == ProvOllama && (p.Locality != LocThisMac || p.Cloud) {
			t.Errorf("default ollama %+v", p)
		}
	}
}

// B-07: current Anthropic defaults; whatever the user saved wins.
func TestAnthropicDefaultModelsB07(t *testing.T) {
	d := DefaultSettings().Providers[ProvAnthropic]
	if d.ChatModel != "claude-haiku-5-5" || d.SmartModel != "claude-sonnet-5-5" {
		t.Errorf("defaults %q %q", d.ChatModel, d.SmartModel)
	}
	if o := DefaultSettings().Providers[ProvOpenAI]; o.ChatModel != "gpt-5-mini" || o.SmartModel != "gpt-5" {
		t.Errorf("other providers' defaults must not change: %+v", o)
	}
	path := filepath.Join(t.TempDir(), "ai-settings.json")
	os.WriteFile(path, []byte(`{"providers":{"anthropic":{"chatModel":"my-own-haiku"}}}`), 0o600)
	got := loadSettings(path).Providers[ProvAnthropic]
	if got.ChatModel != "my-own-haiku" || got.SmartModel != "claude-sonnet-5-5" {
		t.Errorf("saved name must win, the rest default: %+v", got)
	}
	os.WriteFile(path, []byte(`{"providers":{"anthropic":{"chatModel":"claude-haiku-4-5","smartModel":"claude-sonnet-4-5"}}}`), 0o600)
	if got := loadSettings(path).Providers[ProvAnthropic]; got.ChatModel != "claude-haiku-4-5" || got.SmartModel != "claude-sonnet-4-5" {
		t.Errorf("a saved older name is kept: %+v", got)
	}
}

// B-10: Embed neither truncates nor otherwise modifies the caller's slice,
// yet sends at most 32 KiB per text.
func TestEmbedLeavesCallersSliceAloneB10(t *testing.T) {
	var sent []int
	f := newFake(t, func(w http.ResponseWriter, r *http.Request, body map[string]any, _ int) {
		if r.URL.Path == "/api/embed" {
			in, _ := body["input"].([]any)
			vecs := [][]float32{}
			for _, x := range in {
				sent = append(sent, len(x.(string)))
				vecs = append(vecs, []float32{1})
			}
			writeJ(w, map[string]any{"embeddings": vecs})
		}
	})
	s := newTestService(t)
	mustSettings(t, s, `{"providers":{"ollama":{"baseURL":"`+f.URL+`"}}}`)
	long := strings.Repeat("a", 100<<10)
	in := []string{long, "short"}
	if _, _, err := s.Embed(context.Background(), nil, in); err != nil {
		t.Fatal(err)
	}
	if len(in[0]) != 100<<10 || in[1] != "short" {
		t.Errorf("caller's slice was modified: %d %q", len(in[0]), in[1])
	}
	if len(sent) != 2 || sent[0] != 32<<10 || sent[1] != 5 {
		t.Errorf("sent sizes %v", sent)
	}
}
