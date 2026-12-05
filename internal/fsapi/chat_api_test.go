package fsapi

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"strom/internal/ai"
	"strom/internal/mind"
)

// streamingOllama is a fake Ollama whose /api/chat streams an answer that
// cites passage [1]; it records every request body.
type streamingOllama struct {
	*httptest.Server
	mu     sync.Mutex
	bodies []string
}

func newStreamingOllama(t *testing.T) *streamingOllama {
	s := &streamingOllama{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.bodies = append(s.bodies, r.URL.Path+" "+string(b))
		s.mu.Unlock()
		switch r.URL.Path {
		case "/api/tags", "/api/version":
			io.WriteString(w, `{"models":[],"version":"0.9"}`)
		case "/api/chat":
			w.Header().Set("Content-Type", "application/x-ndjson")
			for _, part := range []string{"The go-live ", "is with Examplecorp ", "[1] and [9]."} {
				c, _ := json.Marshal(map[string]any{"message": map[string]any{"content": part}})
				w.Write(append(c, '\n'))
				w.(http.Flusher).Flush()
				time.Sleep(5 * time.Millisecond)
			}
			io.WriteString(w, `{"message":{"content":""},"done":true,"prompt_eval_count":50,"eval_count":9}`+"\n")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *streamingOllama) requests(path string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, b := range s.bodies {
		if strings.HasPrefix(b, path+" ") && (path != "/api/chat" || strings.Contains(b, `"stream":true`)) {
			out = append(out, b)
		}
	}
	return out
}

func (f *mindFix) aiSettings(patch string) {
	f.t.Helper()
	if _, err := f.api.aiService().UpdateSettings(json.RawMessage(patch)); err != nil {
		f.t.Fatal(err)
	}
}

// chatFix: the Mind fixture with the real AI layer pointed at a fake
// streaming Ollama (embeddings: built-in lexical engine).
func newChatFix(t *testing.T) (*mindFix, *streamingOllama) {
	f := newMindFix(t)
	ol := newStreamingOllama(t)
	f.write("Downloads/Private/salary.txt", "salary of the board examplecorp payroll secret")
	f.api.aiService().Privacy.Set(filepath.Join(f.root, "Downloads", "Private"), ai.LevelOff)
	f.aiSettings(`{"providers":{"ollama":{"baseURL":"` + ol.URL + `"}},"routing":{"embed":{"provider":"lexical","fallback":[]},
		"chat":{"provider":"ollama","fallback":["lexical"]}},"loadPolicy":{"mode":"always"},"autoStartOllama":false}`)
	f.m.SetModels(&ai.MindModels{S: f.api.aiService()})
	f.m.Scan()
	f.m.ProcessAll()
	f.drainPassages()
	return f, ol
}

type sseFrame struct {
	Event string
	Data  map[string]any
}

func readSSE(t *testing.T, r io.Reader) []sseFrame {
	t.Helper()
	var out []sseFrame
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 8<<20)
	var ev string
	var data []string
	for sc.Scan() {
		l := sc.Text()
		switch {
		case l == "":
			if ev != "" || len(data) > 0 {
				var d map[string]any
				if err := json.Unmarshal([]byte(strings.Join(data, "\n")), &d); err != nil {
					t.Fatalf("frame %q is not one JSON object: %v", data, err)
				}
				out = append(out, sseFrame{ev, d})
			}
			ev, data = "", nil
		case strings.HasPrefix(l, ":"):
		case strings.HasPrefix(l, "event: "):
			ev = l[7:]
		case strings.HasPrefix(l, "data: "):
			data = append(data, l[6:])
		default:
			t.Fatalf("bad SSE line %q", l)
		}
	}
	return out
}

func TestChatSSEStreaming(t *testing.T) {
	f, ol := newChatFix(t)
	srv := httptest.NewServer(f.api)
	defer srv.Close()
	body := `{"question":"examplecorp payroll kickoff","stream":true}`
	resp, err := http.Post(srv.URL+"/api/mind/chat", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("status %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	frames := readSSE(t, resp.Body)
	if len(frames) < 3 || frames[0].Event != "sources" || frames[len(frames)-1].Event != "done" {
		t.Fatalf("frames = %+v", frames)
	}
	var text strings.Builder
	for _, fr := range frames[1 : len(frames)-1] {
		if fr.Event != "token" {
			t.Fatalf("unexpected frame %+v", fr)
		}
		text.WriteString(fr.Data["text"].(string))
	}
	if text.String() != "The go-live is with Examplecorp [1] and [9]." {
		t.Errorf("tokens = %q", text.String())
	}
	srcs := frames[0].Data["sources"].([]any)
	if len(srcs) == 0 || frames[0].Data["provider"] != "ollama" || frames[0].Data["conversationId"] == "" {
		t.Fatalf("sources frame = %v", frames[0].Data)
	}
	s0 := srcs[0].(map[string]any)
	if s0["entry"] == nil || s0["n"].(float64) != 1 || s0["cited"] != false {
		t.Errorf("source = %v", s0)
	}
	done := frames[len(frames)-1].Data
	if done["answer"] != "The go-live is with Examplecorp [1] and." || done["extractive"] != false || done["model"] == "" {
		t.Errorf("done = %v", done)
	}
	if c := done["citations"].([]any); len(c) != 1 || c[0].(float64) != 1 {
		t.Errorf("citations = %v", c)
	}
	// the prompt carries numbered passages and the system instruction
	chats := ol.requests("/api/chat")
	if len(chats) != 1 || !strings.Contains(chats[0], `[1] PYCH-12`) || !strings.Contains(chats[0], "I couldn't find this in your files.") ||
		!strings.Contains(chats[0], `"stream":true`) {
		t.Errorf("prompt = %v", chats)
	}
	// the off folder is never indexed and never in a prompt
	if strings.Contains(chats[0], "salary") {
		t.Error("off file reached the model")
	}
	if code := f.do("GET", "/api/mind/passage?path="+url.QueryEscape(filepath.Join(f.root, "Downloads", "Private", "salary.txt")), nil, nil); code != 404 {
		t.Errorf("off passage %d", code)
	}
	// transparency log has the chat
	if es := f.api.aiService().Log.Read(ai.LogFilter{Task: "chat"}); len(es) != 1 || es[0].Provider != "ollama" {
		t.Errorf("log = %+v", es)
	}

	// JSON mode, follow-up in the same conversation
	var d mind.ChatDone
	if code := f.do("POST", "/api/mind/chat", map[string]any{"question": "and the budget?", "conversationId": done["conversationId"]}, &d); code != 200 ||
		d.ConversationID != done["conversationId"] || d.Turn != 3 {
		t.Errorf("json chat %d %+v", code, d)
	}
	// (1.1.1: earlier answers go into the context without their citation numbers — they point at earlier passages)
	if last := ol.requests("/api/chat"); len(last) != 2 || !strings.Contains(last[1], "The go-live is with Examplecorp and.") || strings.Contains(last[1], "Examplecorp [1] and") {
		t.Error("conversation context missing in the follow-up prompt")
	}
	// validation before the stream starts → plain JSON errors
	resp2, _ := http.Post(srv.URL+"/api/mind/chat", "application/json", strings.NewReader(`{"question":"x","stream":true,"scope":{"kind":"entity","value":"Nobody"}}`))
	if resp2.StatusCode != 404 || !strings.HasPrefix(resp2.Header.Get("Content-Type"), "application/json") {
		t.Errorf("unknown entity %d %s", resp2.StatusCode, resp2.Header.Get("Content-Type"))
	}
	resp2.Body.Close()
	if code := f.do("POST", "/api/mind/chat", map[string]any{"question": ""}, nil); code != 400 {
		t.Errorf("empty question %d", code)
	}
	if code := f.do("POST", "/api/mind/chat", map[string]any{"question": "x", "k": 99}, nil); code != 400 {
		t.Errorf("k 99 %d", code)
	}

	// models off → extractive, zero requests to the model server
	n := len(ol.requests("/api/chat"))
	f.aiSettings(`{"useModels":false}`)
	if code := f.do("POST", "/api/mind/chat", map[string]any{"question": "examplecorp payroll kickoff"}, &d); code != 200 || !d.Extractive ||
		!strings.HasPrefix(d.Answer, mind.ExtractiveHeader) || d.Fallback == "" {
		t.Errorf("extractive %d %+v", code, d)
	}
	if len(ol.requests("/api/chat")) != n {
		t.Error("models off still called the model")
	}
	// scope "folder"
	work := filepath.Join(f.root, "Documents", "Work")
	f.do("POST", "/api/mind/chat", map[string]any{"question": "offer", "scope": map[string]any{"kind": "folder", "value": "~/Documents/Work"}}, &d)
	for _, s := range d.Sources {
		if !strings.HasPrefix(s.Path, work) {
			t.Errorf("folder scope leaked %s", s.Path)
		}
	}
}

func TestChatCloudNeverGetsLocalPassages(t *testing.T) {
	f, ol := newChatFix(t)
	var mu sync.Mutex
	var cloudBodies []string
	cloud := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		cloudBodies = append(cloudBodies, string(b))
		mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"choices":[{"delta":{"content":"Cloud says [1]."}}]}`+"\n\ndata: [DONE]\n\n")
	}))
	defer cloud.Close()
	f.api.aiService().SetKey(ai.ProvOpenAI, "sk-test")
	f.aiSettings(`{"providers":{"openai":{"enabled":true,"baseURL":"` + cloud.URL + `"}},"routing":{"chat":{"provider":"openai","fallback":["ollama"]}}}`)
	// everything is "local" (default): the cloud step is skipped entirely
	var d mind.ChatDone
	f.do("POST", "/api/mind/chat", map[string]any{"question": "examplecorp payroll kickoff"}, &d)
	if len(cloudBodies) != 0 || d.Provider != "ollama" {
		t.Fatalf("local-only: cloud got %d requests, provider %s", len(cloudBodies), d.Provider)
	}
	// Work is cloud, Downloads stays local: only Work passages go to the cloud
	work := filepath.Join(f.root, "Documents", "Work")
	f.api.aiService().Privacy.Set(work, ai.LevelCloud)
	f.write("Downloads/notes.txt", "examplecorp payroll kickoff notes from downloads")
	f.m.Scan()
	f.m.ProcessAll()
	f.drainPassages()
	f.do("POST", "/api/mind/chat", map[string]any{"question": "examplecorp payroll kickoff notes"}, &d)
	mu.Lock()
	defer mu.Unlock()
	if len(cloudBodies) != 1 || d.Provider != "openai" {
		t.Fatalf("cloud: %d requests, provider %s %+v", len(cloudBodies), d.Provider, d)
	}
	if strings.Contains(cloudBodies[0], "downloads") || strings.Contains(cloudBodies[0], "Downloads") {
		t.Error("local passage sent to the cloud fake")
	}
	if d.Skipped.Local == 0 || !strings.Contains(d.Note, "local-only") {
		t.Errorf("skipped = %+v %q", d.Skipped, d.Note)
	}
	for _, s := range d.Sources {
		if !strings.HasPrefix(s.Path, work) {
			t.Errorf("cloud answer lists a local source %s", s.Path)
		}
	}
	_ = ol
}

func TestChatMCPScope(t *testing.T) {
	f, _ := newChatFix(t)
	work := filepath.Join(f.root, "Documents", "Work")
	SetMCPPolicyFunc(func(a *API) MCPPolicy {
		return MCPPolicy{Roots: []string{filepath.Join(f.root, "Documents"), filepath.Join(f.root, "Downloads")},
			Level: func(p string) string {
				if pathWithin(p, work) {
					return PrivacyCloud
				}
				return PrivacyOff
			}}
	})
	defer SetMCPPolicyFunc(nil)
	f.write("Downloads/hidden.txt", "examplecorp payroll kickoff hidden memo")
	f.m.Scan()
	f.m.ProcessAll()
	f.drainPassages()
	// passages: visible files only
	var ps struct {
		Passages []mind.Source `json:"passages"`
	}
	if code := f.mcp("POST", "/api/mind/passages", map[string]any{"question": "examplecorp payroll kickoff memo"}, &ps); code != 200 || len(ps.Passages) == 0 {
		t.Fatalf("agent passages %d %+v", code, ps)
	}
	for _, p := range ps.Passages {
		if !strings.HasPrefix(p.Path, work) {
			t.Errorf("agent saw %s", p.Path)
		}
	}
	// invisible scope folder → 403
	if code := f.mcp("POST", "/api/mind/passages", map[string]any{"question": "x", "scope": map[string]any{"kind": "folder", "value": filepath.Join(f.root, "Downloads")}}, nil); code != 403 {
		t.Errorf("invisible scope %d", code)
	}
	if code := f.mcp("GET", "/api/mind/passage?path="+url.QueryEscape(filepath.Join(f.root, "Downloads", "hidden.txt")), nil, nil); code != 403 {
		t.Errorf("invisible passage %d", code)
	}
	// chat: refused until the user allows it
	if code := f.mcp("POST", "/api/mind/chat", map[string]any{"question": "examplecorp payroll"}, nil); code != 403 {
		t.Errorf("agent chat without permission %d", code)
	}
	f.aiSettings(`{"mcp":{"agentsMayUseModel":true}}`)
	var d mind.ChatDone
	if code := f.mcp("POST", "/api/mind/chat", map[string]any{"question": "examplecorp payroll kickoff memo", "stream": true}, &d); code != 200 || d.ConversationID != "" {
		t.Fatalf("agent chat %d %+v", code, d)
	}
	for _, s := range d.Sources {
		if !strings.HasPrefix(s.Path, work) {
			t.Errorf("agent chat source %s", s.Path)
		}
	}
	if len(f.m.ChatList()) != 0 {
		t.Error("agent chat stored in the user's history")
	}
	// user-only routes
	for _, p := range []string{"/api/mind/chats", "/api/mind/index/status", "/api/mind/native"} {
		if code := f.mcp("GET", p, nil, nil); code != 403 {
			t.Errorf("agent GET %s = %d", p, code)
		}
	}
}

func TestChatHistoryAndIndexRoutes(t *testing.T) {
	f, _ := newChatFix(t)
	f.write("Documents/broken.pdf", "%PDF-1.4 this is not really a pdf")
	f.m.Scan()
	f.m.ProcessAll()
	f.drainPassages()
	var st map[string]any
	if code := f.do("GET", "/api/mind/index/status", nil, &st); code != 200 || st["files"].(float64) < 5 || st["failedCount"].(float64) != 2 {
		t.Fatalf("status %d %v", code, st)
	}
	var failed map[string]any
	for _, x := range st["failed"].([]any) {
		if x.(map[string]any)["name"] == "broken.pdf" {
			failed = x.(map[string]any)
		}
	}
	if failed == nil || failed["reason"] == "" || st["native"].(map[string]any)["pdf"] != false {
		t.Errorf("failed = %v native = %v", st["failed"], st["native"])
	}
	// passage lookup by index and by loc
	p := filepath.Join(f.root, "Documents", "Work", "PYCH-12 Budget.txt")
	var pv mind.PassageView
	if code := f.do("GET", "/api/mind/passage?path="+url.QueryEscape(p)+"&index=0&q=budget", nil, &pv); code != 200 || pv.Text != "examplecorp payroll Budget" || pv.Terms[0] != "budget" {
		t.Errorf("passage %d %+v", code, pv)
	}
	if code := f.do("GET", "/api/mind/passage?path="+url.QueryEscape(p)+"&index=5", nil, nil); code != 404 {
		t.Errorf("missing passage %d", code)
	}
	// rebuild
	var rb struct {
		OK     bool `json:"ok"`
		Queued int  `json:"queued"`
	}
	if code := f.do("POST", "/api/mind/index/rebuild", map[string]any{"path": "~/Documents/Work"}, &rb); code != 200 || !rb.OK || rb.Queued < 6 {
		t.Errorf("rebuild %d %+v", code, rb)
	}
	f.drainPassages()
	// history CRUD
	var d1, d2 mind.ChatDone
	f.do("POST", "/api/mind/chat", map[string]any{"question": "examplecorp payroll kickoff"}, &d1)
	f.do("POST", "/api/mind/chat", map[string]any{"question": "offer v2"}, &d2)
	var list struct {
		Chats       []mind.ChatSummary `json:"chats"`
		KeepHistory bool               `json:"keepHistory"`
	}
	if code := f.do("GET", "/api/mind/chats", nil, &list); code != 200 || len(list.Chats) != 2 || !list.KeepHistory {
		t.Fatalf("list %d %+v", code, list)
	}
	var cv mind.Conversation
	if code := f.do("GET", "/api/mind/chats/"+d1.ConversationID, nil, &cv); code != 200 || len(cv.Turns) != 2 || cv.Turns[0].Text != "examplecorp payroll kickoff" {
		t.Errorf("get %d %+v", code, cv)
	}
	if code := f.do("DELETE", "/api/mind/chats/"+d1.ConversationID, nil, nil); code != 200 {
		t.Errorf("delete %d", code)
	}
	if code := f.do("GET", "/api/mind/chats/"+d1.ConversationID, nil, nil); code != 404 {
		t.Errorf("deleted get %d", code)
	}
	if code := f.do("DELETE", "/api/mind/chats/c-20200101-000000", nil, nil); code != 404 {
		t.Errorf("delete unknown %d", code)
	}
	var cl struct {
		Removed int `json:"removed"`
	}
	if code := f.do("POST", "/api/mind/chats/clear", map[string]any{}, &cl); code != 200 || cl.Removed != 1 {
		t.Errorf("clear %d %+v", code, cl)
	}
	files, _ := os.ReadDir(filepath.Join(f.api.mindDir(), "chats"))
	if len(files) != 0 {
		t.Errorf("chat files left: %d", len(files))
	}
	// keepHistory off: nothing written
	f.aiSettings(`{"chat":{"keepHistory":false}}`)
	f.do("POST", "/api/mind/chat", map[string]any{"question": "examplecorp"}, &d1)
	files, _ = os.ReadDir(filepath.Join(f.api.mindDir(), "chats"))
	if len(files) != 0 {
		t.Error("history written with keepHistory off")
	}
}

func TestNativePDFBridge(t *testing.T) {
	f := newMindFix(t)
	old := nativeJobTimeout
	nativeJobTimeout = 300 * time.Millisecond
	defer func() { nativeJobTimeout = old }()
	srv := httptest.NewServer(f.api)
	defer srv.Close()
	var nv map[string]any
	f.do("GET", "/api/mind/native", nil, &nv)
	if nv["pdf"] != false || nv["available"] != false {
		t.Errorf("before register: %v", nv)
	}
	pdf := filepath.Join(f.root, "Elsewhere", "Scan.pdf") // outside the watched roots: no background jobs for it
	os.MkdirAll(filepath.Dir(pdf), 0o755)
	os.WriteFile(pdf, []byte("%PDF-1.4\n1 0 obj << /Type /Catalog >> endobj\n"), 0o644)
	if code := f.do("POST", "/api/mind/native", map[string]any{"pdf": true, "maxPages": 2000}, nil); code != 200 {
		t.Fatalf("register %d", code)
	}
	f.do("GET", "/api/mind/native", nil, &nv)
	if nv["pdf"] != true || nv["available"] != true {
		t.Errorf("after register: %v", nv)
	}
	// shell: poll, answer with extra fields (pageCount/truncated/note)
	poll := func(wait int) (NativeJob, int) {
		resp, err := http.Get(srv.URL + "/api/mind/native/next?wait=" + strconv.Itoa(wait))
		if err != nil {
			return NativeJob{}, 0
		}
		defer resp.Body.Close()
		var job NativeJob
		json.NewDecoder(resp.Body).Decode(&job)
		return job, resp.StatusCode
	}
	answer := func(v map[string]any) {
		b, _ := json.Marshal(v)
		r2, _ := http.Post(srv.URL+"/api/mind/native/result", "application/json", strings.NewReader(string(b)))
		if r2 != nil {
			r2.Body.Close()
		}
	}
	go func() {
		var job NativeJob
		for i := 0; i < 20; i++ { // the background indexer may queue jobs for the fixture's PDFs
			j, code := poll(5)
			if code != 200 {
				return
			}
			if j.Path == pdf {
				job = j
				break
			}
			answer(map[string]any{"id": j.ID, "error": "not this one"})
		}
		if job.Op != "extract" || job.Kind != "pdf" || job.Path != pdf || job.MaxPages != 2000 {
			t.Errorf("job = %+v", job)
		}
		answer(map[string]any{"id": job.ID, "pages": []map[string]any{{"n": 2, "text": "Second native"}, {"n": 1, "text": "First native"}},
			"pageCount": 9, "truncated": true, "note": "stopped after 2 pages"})
	}()
	x, err := f.m.ExtractFile(context.Background(), pdf)
	if err != nil || x.Method != "native" || !x.Truncated || len(x.Segments) != 2 || x.Segments[0].Loc != "page:1" || x.Segments[0].Text != "First native" {
		t.Fatalf("native extraction = %+v %v", x, err)
	}
	// nobody answers → timeout → Go extractor (which finds no text here)
	start := time.Now()
	x, err = f.m.ExtractFile(context.Background(), pdf)
	if x.Method == "native" || err == nil || time.Since(start) > 3*time.Second {
		t.Errorf("timeout fallback: %+v %v", x, err)
	}
	// expired / unknown ids
	if code := f.do("POST", "/api/mind/native/result", map[string]any{"id": "nope", "text": "x"}, nil); code != 404 {
		t.Errorf("unknown id %d", code)
	}
	// empty poll → 204 (after answering background jobs, if any)
	code := 0
	for i := 0; i < 20; i++ {
		var j NativeJob
		if j, code = poll(0); code != 200 {
			break
		}
		answer(map[string]any{"id": j.ID, "error": "skip"})
	}
	if code != 204 {
		t.Errorf("empty poll %d", code)
	}
	// unregister → unavailable → Go extractor at once
	f.do("POST", "/api/mind/native", map[string]any{"pdf": false}, nil)
	start = time.Now()
	f.m.ExtractFile(context.Background(), pdf)
	if time.Since(start) > 200*time.Millisecond {
		t.Error("unregistered bridge still waited")
	}
}

// Regression: Mind() used to call a.State (native bridge) inside the
// State("mind") constructor; State is not reentrant → every /api/mind/*
// request hung.
func TestMindRoutesDoNotDeadlockOnFreshAPI(t *testing.T) {
	f := newFixture(t)
	for _, p := range []string{"/api/mind/status", "/api/mind/index/status", "/api/mind/native"} {
		done := make(chan int, 1)
		go func() {
			req := httptest.NewRequest("GET", p, nil)
			rec := httptest.NewRecorder()
			f.api.ServeHTTP(rec, req)
			done <- rec.Code
		}()
		select {
		case code := <-done:
			if code != 200 {
				t.Errorf("GET %s = %d", p, code)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("GET %s hangs (State inside State?)", p)
		}
	}
}
