package fsapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"strom/internal/ai"
	"strom/internal/mind"
)

// 1.1.1 (DESIGN §20.11): on-demand indexing over SSE, Ollama failures →
// extractive answers, suggestions / attachment / index-folder routes.

func TestChatOnDemandIndexingSSE(t *testing.T) {
	f, ol := newChatFix(t)
	srv := httptest.NewServer(f.api)
	defer srv.Close()
	// a folder outside the watched ones (Documents/Desktop/Downloads)
	out := filepath.Join(f.root, "Projects", "Kestrel")
	os.MkdirAll(out, 0o755)
	os.WriteFile(filepath.Join(out, "kestrel plan.txt"), []byte("The kestrel project launches in May. Budget is 9000."), 0o644)
	os.WriteFile(filepath.Join(out, "kestrel risks.md"), []byte("# Risks\nWeather delays the kestrel launch."), 0o644)
	body, _ := json.Marshal(map[string]any{"question": "When does the kestrel project launch?", "stream": true, "scope": map[string]any{"kind": "folder", "value": out}})
	resp, err := http.Post(srv.URL+"/api/mind/chat", "application/json", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	frames := readSSE(t, resp.Body)
	resp.Body.Close()
	var idx []map[string]any
	sourcesAt := -1
	for i, fr := range frames {
		if fr.Event == "indexing" {
			if sourcesAt >= 0 {
				t.Error("indexing after sources")
			}
			idx = append(idx, fr.Data)
		}
		if fr.Event == "sources" && sourcesAt < 0 {
			sourcesAt = i
		}
	}
	if len(idx) != 3 || idx[0]["total"].(float64) != 2 || idx[0]["current"] == "" || idx[2]["done"].(float64) != 2 {
		t.Fatalf("indexing frames = %v", idx)
	}
	done := frames[len(frames)-1]
	if done.Event != "done" {
		t.Fatalf("last frame = %+v", done)
	}
	srcs := done.Data["sources"].([]any)
	if len(srcs) == 0 || !strings.HasPrefix(srcs[0].(map[string]any)["path"].(string), out) || done.Data["indexed"] == nil {
		t.Errorf("done = %v", done.Data)
	}
	// the prompt has num_ctx and the new system prompt
	chats := ol.requests("/api/chat")
	last := chats[len(chats)-1]
	if !strings.Contains(last, `"num_ctx":8192`) || !strings.Contains(last, "language of the question") || !strings.Contains(last, "kestrel plan.txt") {
		t.Errorf("prompt = %s", last)
	}
	// agents: no on-demand indexing (the MCP scope filter would also refuse paths outside the visible folders)
	f.aiSettings(`{"mcp":{"agentsMayUseModel":true}}`)
	out2 := filepath.Join(f.root, "Projects", "Osprey")
	os.MkdirAll(out2, 0o755)
	os.WriteFile(filepath.Join(out2, "osprey.txt"), []byte("Osprey nests."), 0o644)
	f.mcp("POST", "/api/mind/chat", map[string]any{"question": "osprey nests", "scope": map[string]any{"kind": "folder", "value": out2}}, nil)
	if _, err := f.m.PassageAt(filepath.Join(out2, "osprey.txt"), 0, "", ""); err == nil {
		t.Error("an agent request indexed files on demand")
	}
}

func TestChatOllamaFailuresGiveExtractiveAnswers(t *testing.T) {
	f, _ := newChatFix(t)
	// 1. the model fails mid-stream → the extractive answer replaces the partial text
	mid := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			io.WriteString(w, `{"models":[]}`)
			return
		}
		io.WriteString(w, `{"message":{"content":"The go-live "}}`+"\n")
		w.(http.Flusher).Flush()
		io.WriteString(w, `{"error":"llama runner process has terminated"}`+"\n")
	}))
	defer mid.Close()
	f.aiSettings(`{"providers":{"ollama":{"baseURL":"` + mid.URL + `"}}}`)
	var d mind.ChatDone
	if code := f.do("POST", "/api/mind/chat", map[string]any{"question": "examplecorp payroll kickoff"}, &d); code != 200 {
		t.Fatalf("status %d", code)
	}
	if !d.Extractive || !strings.HasPrefix(d.Answer, mind.ExtractiveHeader) || len(d.Sources) == 0 || !strings.Contains(d.Fallback, "terminated") {
		t.Errorf("mid-stream: %+v", d)
	}
	// 2. Ollama isn't running → extractive with a readable reason, not "nothing found"
	dead := httptest.NewServer(http.NotFoundHandler())
	deadURL := dead.URL
	dead.Close()
	f.aiSettings(`{"providers":{"ollama":{"baseURL":"` + deadURL + `"}}}`)
	if code := f.do("POST", "/api/mind/chat", map[string]any{"question": "examplecorp payroll kickoff"}, &d); code != 200 {
		t.Fatalf("status %d", code)
	}
	if !d.Extractive || len(d.Sources) == 0 || d.Answer == mind.NotFoundAnswer || !strings.Contains(d.Fallback, "Ollama isn't running") {
		t.Errorf("ollama down: %+v", d)
	}
	// 3. "Use AI models" off → extractive too
	f.aiSettings(`{"useModels":false}`)
	if f.do("POST", "/api/mind/chat", map[string]any{"question": "examplecorp payroll kickoff"}, &d); !d.Extractive || len(d.Sources) == 0 {
		t.Errorf("models off: %+v", d)
	}
}

func TestChatSuggestionsAttachmentIndexFolderRoutes(t *testing.T) {
	f, _ := newChatFix(t)
	work := filepath.Join(f.root, "Documents", "Work")
	var sg struct {
		Suggestions []mind.ChatSuggestion `json:"suggestions"`
	}
	if code := f.do("GET", "/api/mind/chat/suggestions?folder="+url.QueryEscape(work), nil, &sg); code != 200 || len(sg.Suggestions) == 0 || len(sg.Suggestions) > 4 {
		t.Fatalf("suggestions %d %+v", code, sg)
	}
	if sg.Suggestions[0].Kind != "generic" {
		t.Errorf("generic first: %+v", sg.Suggestions)
	}
	for _, s := range sg.Suggestions {
		if strings.Contains(s.Text, "salary") || strings.Contains(s.Text, "Private") {
			t.Errorf("off folder in a suggestion: %+v", s)
		}
	}
	// the off folder as context gets nothing specific
	priv := filepath.Join(f.root, "Downloads", "Private")
	f.do("GET", "/api/mind/chat/suggestions?folder="+url.QueryEscape(priv)+"&paths="+url.QueryEscape(filepath.Join(priv, "salary.txt")), nil, &sg)
	for _, s := range sg.Suggestions {
		if s.Kind == "learned" && (s.Scope.Value == priv || strings.Contains(s.Text, "Private") || strings.Contains(s.Text, "salary")) {
			t.Errorf("off folder suggested: %+v", s)
		}
	}
	if code := f.do("GET", "/api/mind/chat/suggestions?folder=relative", nil, nil); code != 400 {
		t.Errorf("relative folder %d", code)
	}
	// attachment chip info
	var info mind.AttachmentInfo
	if code := f.do("GET", "/api/mind/chat/attachment?path="+url.QueryEscape(work), nil, &info); code != 200 || !info.IsDir || info.Files == 0 || info.Readable == 0 || info.Off {
		t.Errorf("attachment %d %+v", code, info)
	}
	f.do("GET", "/api/mind/chat/attachment?path="+url.QueryEscape(priv), nil, &info)
	if !info.Off {
		t.Errorf("off attachment %+v", info)
	}
	if code := f.do("GET", "/api/mind/chat/attachment?path="+url.QueryEscape(filepath.Join(f.root, "nope")), nil, nil); code != 404 {
		t.Errorf("missing attachment %d", code)
	}
	// Index this folder (outside the watched folders), off refused
	out := filepath.Join(f.root, "Elsewhere")
	os.MkdirAll(out, 0o755)
	os.WriteFile(filepath.Join(out, "a.txt"), []byte("alpha"), 0o644)
	var r struct {
		OK     bool `json:"ok"`
		Queued int  `json:"queued"`
	}
	if code := f.do("POST", "/api/mind/index/folder", map[string]any{"path": out}, &r); code != 200 || !r.OK || r.Queued != 1 {
		t.Errorf("index folder %d %+v", code, r)
	}
	f.drainPassages()
	if _, err := f.m.PassageAt(filepath.Join(out, "a.txt"), 0, "", ""); err != nil {
		t.Error("index folder did not index")
	}
	if code := f.do("POST", "/api/mind/index/folder", map[string]any{"path": priv}, nil); code != 403 {
		t.Errorf("off folder %d", code)
	}
	f.api.aiService().Privacy.Set(out, ai.LevelOff)
	// user-only routes
	for _, p := range []string{"/api/mind/chat/suggestions", "/api/mind/chat/attachment?path=" + url.QueryEscape(work)} {
		if code := f.mcp("GET", p, nil, nil); code != 403 {
			t.Errorf("agents GET %s → %d", p, code)
		}
	}
	if code := f.mcp("POST", "/api/mind/index/folder", map[string]any{"path": work}, nil); code != 403 {
		t.Errorf("agents index folder %d", code)
	}
}
