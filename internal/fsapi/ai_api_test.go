package fsapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"strom/internal/ai"
)

// fakeOllama implements the Ollama endpoints Strom uses.
func fakeOllama(t *testing.T, chat string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/tags":
			io.WriteString(w, `{"models":[{"name":"qwen3.5:4b","size":3400000000}]}`)
		case "/api/chat":
			b, _ := json.Marshal(map[string]any{"message": map[string]any{"content": chat}})
			w.Write(b)
		case "/api/embed":
			io.WriteString(w, `{"embeddings":[[0.1,0.2]]}`)
		case "/api/pull":
			for _, l := range []string{`{"status":"pulling manifest"}`, `{"status":"downloading","digest":"d1","total":200,"completed":100}`,
				`{"status":"downloading","digest":"d1","total":200,"completed":200}`, `{"status":"success"}`} {
				io.WriteString(w, l+"\n")
				w.(http.Flusher).Flush()
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestAISettingsRoute(t *testing.T) {
	f := newFixture(t)
	var got struct {
		Settings struct {
			Providers map[string]struct {
				Enabled bool   `json:"enabled"`
				BaseURL string `json:"baseURL"`
				HasKey  bool   `json:"hasKey"`
			} `json:"providers"`
			Routing map[string]struct {
				Provider string   `json:"provider"`
				Fallback []string `json:"fallback"`
			} `json:"routing"`
			LoadPolicy struct {
				Mode string `json:"mode"`
			} `json:"loadPolicy"`
			MCP struct {
				AllowLocalOnlyForMCP bool `json:"allowLocalOnlyForMCP"`
			} `json:"mcp"`
		} `json:"settings"`
		KeysStore string `json:"keysStore"`
		Tier      struct {
			ID string `json:"id"`
		} `json:"tier"`
		Error string `json:"error"`
	}
	if c := f.get("/api/mind/settings", nil, &got); c != 200 {
		t.Fatalf("GET %d", c)
	}
	if got.Settings.Providers["ollama"].BaseURL != os.Getenv(ai.OllamaURLEnv) /* TestMain: the default address, moved off a running Ollama */ || got.Settings.LoadPolicy.Mode != "power-idle" ||
		got.Settings.Routing["embed"].Provider != "ollama" || got.KeysStore != "file" || got.Tier.ID == "" || got.Settings.MCP.AllowLocalOnlyForMCP {
		t.Errorf("defaults %+v", got)
	}
	secret := "sk-ant-TOPSECRET-abcdef"
	body := map[string]any{"settings": map[string]any{"providers": map[string]any{"anthropic": map[string]any{"enabled": true}},
		"routing": map[string]any{"garden": map[string]any{"provider": "anthropic", "fallback": []string{"ollama"}}}},
		"keys": map[string]string{"anthropic": secret}}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/mind/settings", bytes.NewReader(b))
	rec := httptest.NewRecorder()
	f.api.ServeHTTP(rec, req)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), secret) {
		t.Fatalf("POST %d %s", rec.Code, rec.Body.String())
	}
	json.Unmarshal(rec.Body.Bytes(), &got)
	if !got.Settings.Providers["anthropic"].HasKey || !got.Settings.Providers["anthropic"].Enabled || got.Settings.Routing["garden"].Provider != "anthropic" {
		t.Errorf("after POST %+v", got.Settings)
	}
	rec = httptest.NewRecorder()
	f.api.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/mind/settings", nil))
	if strings.Contains(rec.Body.String(), secret) {
		t.Fatal("key in GET")
	}
	if c := f.post("/api/mind/settings", map[string]any{"settings": map[string]any{"tier": "huge"}}, &got); c != 400 || !strings.Contains(got.Error, "tier") {
		t.Errorf("bad tier %d %q", c, got.Error)
	}
	if c := f.post("/api/mind/settings", map[string]any{"keys": map[string]string{"ollama": "x"}}, &got); c != 400 {
		t.Errorf("ollama key %d", c)
	}
	if c := f.post("/api/mind/settings", map[string]any{"reset": true}, &got); c != 200 || got.Settings.Providers["anthropic"].Enabled {
		t.Errorf("reset %d", c)
	}
	// MCP clients are refused
	req = httptest.NewRequest(http.MethodGet, "/api/mind/settings", nil)
	req.Header.Set(MCPClientHeader, MCPClientValue)
	rec = httptest.NewRecorder()
	f.api.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Errorf("mcp → %d", rec.Code)
	}
	// no key anywhere on disk except keys.json
	filepath.Walk(f.api.opts.ConfigDir, func(p string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() || filepath.Base(p) == "keys.json" {
			return nil
		}
		data, _ := os.ReadFile(p)
		if strings.Contains(string(data), secret) {
			t.Errorf("key in %s", p)
		}
		return nil
	})
}

func TestAIPrivacyAndLogRoutes(t *testing.T) {
	f := newFixture(t)
	dir := f.mkdir("Clients/Testco")
	var info struct {
		Path, Level, Source string
		Explicit            bool
		Error               string
	}
	if c := f.get("/api/mind/privacy", url.Values{"path": {dir}}, &info); c != 200 || info.Level != "local" || info.Source != "default" {
		t.Fatalf("default %d %+v", c, info)
	}
	if c := f.post("/api/mind/privacy", map[string]string{"path": filepath.Dir(dir), "level": "off"}, &info); c != 200 || info.Level != "off" || !info.Explicit {
		t.Fatalf("set %d %+v", c, info)
	}
	f.get("/api/mind/privacy", url.Values{"path": {filepath.Join(dir, "x.pdf")}}, &info)
	if info.Level != "off" || info.Source != filepath.Dir(dir) || info.Explicit {
		t.Errorf("inherited %+v", info)
	}
	var list struct {
		Default string `json:"default"`
		Folders []struct{ Path, Level string }
	}
	f.get("/api/mind/privacy", nil, &list)
	if list.Default != "local" || len(list.Folders) != 1 {
		t.Errorf("list %+v", list)
	}
	if c := f.post("/api/mind/privacy", map[string]string{"path": dir, "level": "public"}, &info); c != 400 {
		t.Errorf("bad level %d", c)
	}
	if c := f.post("/api/mind/privacy", map[string]string{"path": "relative", "level": "off"}, &info); c != 400 {
		t.Errorf("relative %d", c)
	}
	// a model request shows up in the log
	srv := fakeOllama(t, `{"a":1}`)
	f.post("/api/mind/settings", map[string]any{"settings": map[string]any{"providers": map[string]any{"ollama": map[string]any{"baseURL": srv.URL}}}}, nil)
	s := f.api.aiService()
	if _, _, err := s.Embed(t.Context(), []string{f.write("Notes/a.txt", "x")}, []string{"x"}); err != nil {
		t.Fatal(err)
	}
	var lg struct {
		Entries []struct {
			Provider, Model, Task string
			Paths                 []string
			OK                    bool
		} `json:"entries"`
		File string `json:"file"`
	}
	if c := f.get("/api/mind/log", url.Values{"limit": {"10"}}, &lg); c != 200 || len(lg.Entries) != 1 || lg.Entries[0].Task != "embed" ||
		!lg.Entries[0].OK || !strings.HasSuffix(lg.File, "ai-log.jsonl") {
		t.Fatalf("log %d %+v", c, lg)
	}
}

func TestAIModelsAndPullRoutes(t *testing.T) {
	f := newFixture(t)
	srv := fakeOllama(t, `{}`)
	f.post("/api/mind/settings", map[string]any{"settings": map[string]any{"tier": "16gb", "providers": map[string]any{"ollama": map[string]any{"baseURL": srv.URL}}}}, nil)
	var ov struct {
		Ollama      struct{ State string } `json:"ollama"`
		Installed   []string               `json:"installed"`
		Missing     []string               `json:"missing"`
		Recommended []struct {
			Role, Model string
			Installed   bool
		} `json:"recommended"`
		Tier struct {
			ID string `json:"id"`
		} `json:"tier"`
	}
	if c := f.get("/api/mind/models", url.Values{"fresh": {"1"}}, &ov); c != 200 || ov.Ollama.State != "running" || ov.Tier.ID != "16gb" ||
		len(ov.Installed) != 1 || len(ov.Missing) != 2 || !ov.Recommended[0].Installed {
		t.Fatalf("models %d %+v", c, ov)
	}
	var started struct {
		ID   string `json:"id"`
		Pull struct {
			State string `json:"state"`
		} `json:"pull"`
	}
	if c := f.post("/api/mind/pull", map[string]string{"model": "gemma4:12b"}, &started); c != 202 || started.ID == "" {
		t.Fatalf("pull %d %+v", c, started)
	}
	var pv struct {
		State   string  `json:"state"`
		Percent float64 `json:"percent"`
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		f.get("/api/mind/pull/"+started.ID, nil, &pv)
		if pv.State != "running" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if pv.State != "done" || pv.Percent != 100 {
		t.Fatalf("pull result %+v", pv)
	}
	var e struct{ Error string }
	if c := f.post("/api/mind/pull", map[string]string{"model": ""}, &e); c != 400 {
		t.Errorf("empty model %d", c)
	}
	if c := f.get("/api/mind/pull/nope", nil, &e); c != 404 {
		t.Errorf("unknown %d", c)
	}
	var gs struct {
		Schedule string `json:"schedule"`
	}
	if c := f.get("/api/mind/garden", nil, &gs); c != 200 || gs.Schedule != "weekly" {
		t.Errorf("garden summary %d %+v", c, gs)
	}
}

func TestAIAppleBridgeRoutes(t *testing.T) {
	f := newFixture(t)
	var st struct {
		Available bool     `json:"available"`
		Models    []string `json:"models"`
	}
	f.get("/api/mind/apple", nil, &st)
	if st.Available {
		t.Fatal("available before registration")
	}
	f.post("/api/mind/apple", map[string]any{"available": true, "models": []string{"apple-on-device"}}, nil)
	f.get("/api/mind/apple", nil, &st)
	if !st.Available || st.Models[0] != "apple-on-device" {
		t.Fatalf("status %+v", st)
	}
	// route a task to apple and serve it like the native shell would
	f.post("/api/mind/settings", map[string]any{"settings": map[string]any{"routing": map[string]any{"label": map[string]any{"provider": "apple", "fallback": []string{}}}}}, nil)
	go func() {
		for i := 0; i < 50; i++ {
			rec := httptest.NewRecorder()
			f.api.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/mind/apple/next?wait=1", nil))
			if rec.Code == 204 {
				continue
			}
			var req struct{ ID, Op, User string }
			json.Unmarshal(rec.Body.Bytes(), &req)
			b, _ := json.Marshal(map[string]any{"id": req.ID, "text": `{"label":"Examplecorp SOW 2026"}`})
			res := httptest.NewRecorder()
			f.api.ServeHTTP(res, httptest.NewRequest(http.MethodPost, "/api/mind/apple/result", bytes.NewReader(b)))
			return
		}
	}()
	s := f.api.aiService()
	out, meta, err := s.ChatJSON(t.Context(), aiChatSpec("label", "name this cluster"))
	if err != nil || meta.Provider != "apple" || !strings.Contains(string(out), "Examplecorp") {
		t.Fatalf("apple chat %s %+v %v", out, meta, err)
	}
	var e struct{ Error string }
	if c := f.post("/api/mind/apple/result", map[string]any{"id": "zzz"}, &e); c != 404 {
		t.Errorf("unknown result %d", c)
	}
	rec := httptest.NewRecorder()
	f.api.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/mind/apple/next?wait=0", nil))
	if rec.Code != 204 {
		t.Errorf("empty queue %d", rec.Code)
	}
}

func aiChatSpec(task, user string) ai.ChatRequestSpec {
	return ai.ChatRequestSpec{Task: task, User: user}
}

func TestAIGardenRouteAndMCPPolicy(t *testing.T) {
	f := newFixture(t)
	f.write("Documents/Testco/a.txt", "hello")
	srv := fakeOllama(t, `{"proposals":[]}`)
	f.post("/api/mind/settings", map[string]any{"settings": map[string]any{"providers": map[string]any{"ollama": map[string]any{"baseURL": srv.URL}}}}, nil)
	var started struct {
		ID  string `json:"id"`
		Run struct {
			State string `json:"state"`
		} `json:"run"`
		Error string `json:"error"`
	}
	if c := f.post("/api/mind/garden", map[string]any{}, &started); c != 202 || started.ID == "" {
		t.Fatalf("garden %d %+v", c, started)
	}
	run, ok := f.api.aiService().Garden.Wait(started.ID, 5*time.Second)
	if !ok || run.State != "done" || run.Provider != "ollama" {
		t.Fatalf("run %+v", run)
	}
	var sum struct {
		LastRun int64 `json:"lastRun"`
		Runs    []struct {
			ID, State string
		} `json:"runs"`
	}
	f.get("/api/mind/garden", nil, &sum)
	if sum.LastRun == 0 || len(sum.Runs) != 1 {
		t.Errorf("summary %+v", sum)
	}
	// Mind's status carries the provider part under "ai"
	var st struct {
		AI struct {
			Ollama struct{ State string } `json:"ollama"`
			Tier   struct {
				ID string `json:"id"`
			} `json:"tier"`
		} `json:"ai"`
	}
	if c := f.get("/api/mind/status", nil, &st); c != 200 || st.AI.Ollama.State != "running" || st.AI.Tier.ID == "" {
		t.Errorf("status ai %d %+v", c, st)
	}
	// MCP policy follows the AI layer's privacy + setting
	docs := filepath.Join(f.root, "Documents")
	pol := f.api.MCPPolicy()
	if pol.AllowLocal || pol.Level(docs) != "local" || len(pol.Roots) == 0 {
		t.Errorf("policy %+v", pol)
	}
	f.post("/api/mind/privacy", map[string]string{"path": docs, "level": "cloud"}, nil)
	f.post("/api/mind/settings", map[string]any{"settings": map[string]any{"mcp": map[string]any{"allowLocalOnlyForMCP": true}}}, nil)
	pol = f.api.MCPPolicy()
	if !pol.AllowLocal || pol.Level(filepath.Join(docs, "Testco")) != "cloud" {
		t.Errorf("policy after change %+v", pol)
	}
}

// 1.0.1: Ollama start/stop routes and the useModels / autoStartOllama /
// stopOllamaOnQuit settings (the test main installs a launcher that finds
// nothing, so starting answers 409 "not installed").
func TestAIOllamaStartStopRoutes(t *testing.T) {
	f := newFixture(t)
	var set struct {
		Settings struct {
			UseModels        *bool `json:"useModels"`
			AutoStartOllama  *bool `json:"autoStartOllama"`
			StopOllamaOnQuit *bool `json:"stopOllamaOnQuit"`
		} `json:"settings"`
	}
	if c := f.get("/api/mind/settings", nil, &set); c != 200 || set.Settings.UseModels == nil || !*set.Settings.UseModels ||
		!*set.Settings.AutoStartOllama || *set.Settings.StopOllamaOnQuit {
		t.Fatalf("defaults %d %+v", c, set.Settings)
	}
	// nothing listens on port 1
	f.post("/api/mind/settings", map[string]any{"settings": map[string]any{"providers": map[string]any{"ollama": map[string]any{"baseURL": "http://127.0.0.1:1"}}}}, nil)
	type ost struct {
		State     string `json:"state"`
		Installed bool   `json:"installed"`
		Local     bool   `json:"local"`
		AutoStart bool   `json:"autoStart"`
	}
	var ov struct {
		Ollama    ost  `json:"ollama"`
		UseModels bool `json:"useModels"`
	}
	if c := f.get("/api/mind/models", url.Values{"fresh": {"1"}}, &ov); c != 200 || ov.Ollama.State != "missing" || !ov.Ollama.Local || !ov.Ollama.AutoStart || !ov.UseModels {
		t.Fatalf("models %d %+v", c, ov)
	}
	var e struct {
		Error        string `json:"error"`
		NeedsConfirm bool   `json:"needsConfirm"`
		Ollama       ost    `json:"ollama"`
	}
	if c := f.post("/api/mind/ollama/start", nil, &e); c != 409 || !strings.Contains(e.Error, "not installed") || e.Ollama.State != "missing" {
		t.Errorf("start %d %+v", c, e)
	}
	if c := f.post("/api/mind/ollama/stop", map[string]any{}, &ov); c != 200 || ov.Ollama.State != "missing" { // nothing running: no-op
		t.Errorf("stop %d %+v", c, ov)
	}
	// master switch off → state "off", start refused
	f.post("/api/mind/settings", map[string]any{"settings": map[string]any{"useModels": false}}, nil)
	if c := f.get("/api/mind/models", nil, &ov); c != 200 || ov.Ollama.State != "off" || ov.UseModels {
		t.Errorf("models off %d %+v", c, ov)
	}
	if c := f.post("/api/mind/ollama/start", nil, &e); c != 409 || !strings.Contains(e.Error, "turned off") {
		t.Errorf("start off %d %+v", c, e)
	}
	// agents may not start or stop Ollama
	for _, p := range []string{"/api/mind/ollama/start", "/api/mind/ollama/stop"} {
		if r := f.do(http.MethodPost, p, nil, map[string]string{"X-Strom-Client": "mcp"}); r.Code != 403 {
			t.Errorf("%s as agent: %d", p, r.Code)
		}
	}
}
