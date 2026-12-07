package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"strom/internal/fsapi"
)

// ---------------------------------------------------------------- fixture

// testHome builds a home with Documents (cloud, visible to agents),
// Documents/Off (off) and Private (outside the roots); cfg/mind holds the
// privacy files the server reads.
func testHome(t *testing.T) (home, cfg string) {
	t.Helper()
	base := t.TempDir()
	home, cfg = filepath.Join(base, "home"), filepath.Join(base, "cfg")
	// the pack lists a visible file: agents see only packs that list files
	for rel, body := range map[string]string{
		"Documents/proj/contract.txt":                                 "Contract between Examplecorp and Strom.\nSecond line.",
		"Documents/proj/photo.jpg":                                    "\xff\xd8\xff\xe0 not really",
		"Documents/Off/secret-contract.txt":                           "secret",
		"Private/contract-private.txt":                                "private",
		"Documents/Strom Context Packs/Examplecorp 2026/CONTEXT.md":   "# Examplecorp\n\nFiles: contract.txt\n",
		"Documents/Strom Context Packs/Examplecorp 2026/context.json": `{"format":"strom-context-pack/1","name":"Examplecorp","files":[{"path":"HOME/Documents/proj/contract.txt","name":"contract.txt"}]}`,
	} {
		p := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(strings.ReplaceAll(body, "HOME/", home+"/")), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writePolicy(t, cfg, map[string]string{
		filepath.Join(home, "Documents"):        "cloud",
		filepath.Join(home, "Documents", "Off"): "off",
	})
	return home, cfg
}

func writePolicy(t *testing.T, cfg string, levels map[string]string) {
	t.Helper()
	dir := filepath.Join(cfg, "mind")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(map[string]any{"folders": levels})
	if err := os.WriteFile(filepath.Join(dir, "privacy.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

// fakeMind serves /api/mind/* from canned answers and passes everything
// else to the real fsapi backend. Paths not in answers are "missing
// routes" (404 Unknown endpoint), like a Strom without the mind module.
type fakeMind struct {
	inner   Backend
	answers map[string]any // "GET /api/mind/entity" → answer; error values are returned
	mu      sync.Mutex
	calls   []fakeCall
	block   chan struct{} // when set, mind calls wait for ctx or this
}

type fakeCall struct {
	Method, Path string
	Query        url.Values
	Body         any
}

func (f *fakeMind) Do(ctx context.Context, method, path string, q url.Values, body, out any) error {
	if _, canned := f.answers[method+" "+path]; !strings.HasPrefix(path, "/api/mind/") && !canned {
		return f.inner.Do(ctx, method, path, q, body, out)
	}
	f.mu.Lock()
	f.calls = append(f.calls, fakeCall{method, path, q, body})
	f.mu.Unlock()
	if f.block != nil {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-f.block:
		}
	}
	ans, ok := f.answers[method+" "+path]
	if !ok {
		return &APIError{Status: 404, Msg: "Unknown endpoint"}
	}
	if err, ok := ans.(error); ok {
		return err
	}
	if fn, ok := ans.(func(url.Values, any) any); ok {
		ans = fn(q, body)
		if err, ok := ans.(error); ok {
			return err
		}
	}
	b, _ := json.Marshal(ans)
	if out != nil {
		return json.Unmarshal(b, out)
	}
	return nil
}

func (f *fakeMind) lastCall(path string) *fakeCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.calls) - 1; i >= 0; i-- {
		if f.calls[i].Path == path {
			c := f.calls[i]
			return &c
		}
	}
	return nil
}

// session is an MCP client over in-process pipes.
type session struct {
	t      *testing.T
	in     *io.PipeWriter
	lines  chan []byte
	done   chan error
	nextID int
	home   string
	mind   *fakeMind
}

func newSession(t *testing.T, answers map[string]any) *session {
	t.Helper()
	return newSessionWith(t, answers, nil)
}

// newSessionWith lets prep change the fixture before the server starts.
func newSessionWith(t *testing.T, answers map[string]any, prep func(home, cfg string)) *session {
	t.Helper()
	home, cfg := testHome(t)
	if prep != nil {
		prep(home, cfg)
	}
	api := fsapi.New(fsapi.Options{Home: home, ConfigDir: cfg})
	t.Cleanup(api.Close)
	ts := httptest.NewServer(api)
	t.Cleanup(ts.Close)
	mind := &fakeMind{inner: &httpBackend{BaseURL: ts.URL, Token: "t", Client: ts.Client()}, answers: answers}
	s := startSession(t, mind)
	s.home, s.mind = home, mind
	return s
}

func startSession(t *testing.T, b Backend) *session {
	srv := NewServer("1.2.3", b, nil)
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	s := &session{t: t, in: inW, lines: make(chan []byte, 100), done: make(chan error, 1)}
	go func() {
		s.done <- srv.Serve(context.Background(), inR, outW)
		outW.Close()
	}()
	go func() {
		sc := bufio.NewScanner(outR)
		sc.Buffer(make([]byte, 1<<20), 16<<20)
		for sc.Scan() {
			s.lines <- append([]byte(nil), sc.Bytes()...)
		}
		close(s.lines)
	}()
	t.Cleanup(func() { inW.Close() })
	return s
}

type resp struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func (s *session) sendRaw(line string) {
	s.t.Helper()
	if _, err := io.WriteString(s.in, line+"\n"); err != nil {
		s.t.Fatal(err)
	}
}

func (s *session) read() resp {
	s.t.Helper()
	select {
	case line, ok := <-s.lines:
		if !ok {
			s.t.Fatal("server closed stdout")
		}
		var r resp
		if err := json.Unmarshal(line, &r); err != nil {
			s.t.Fatalf("invalid JSON from server: %q", line)
		}
		if r.JSONRPC != "2.0" {
			s.t.Fatalf("jsonrpc = %q in %s", r.JSONRPC, line)
		}
		return r
	case <-time.After(15 * time.Second):
		s.t.Fatal("timeout waiting for the server")
	}
	return resp{}
}

// call sends a request and returns its answer.
func (s *session) call(method string, params any) resp {
	s.t.Helper()
	s.nextID++
	msg := map[string]any{"jsonrpc": "2.0", "id": s.nextID, "method": method}
	if params != nil {
		msg["params"] = params
	}
	b, _ := json.Marshal(msg)
	s.sendRaw(string(b))
	r := s.read()
	if string(r.ID) != fmt.Sprint(s.nextID) {
		s.t.Fatalf("answer id %s, want %d", r.ID, s.nextID)
	}
	return r
}

func (s *session) notify(method string, params any) {
	msg := map[string]any{"jsonrpc": "2.0", "method": method}
	if params != nil {
		msg["params"] = params
	}
	b, _ := json.Marshal(msg)
	s.sendRaw(string(b))
}

func (s *session) init(version string) map[string]any {
	s.t.Helper()
	r := s.call("initialize", map[string]any{"protocolVersion": version, "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "test-client", "version": "1"}})
	if r.Error != nil {
		s.t.Fatalf("initialize: %+v", r.Error)
	}
	s.notify("notifications/initialized", nil)
	var m map[string]any
	json.Unmarshal(r.Result, &m)
	return m
}

type toolResult struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	IsError    bool           `json:"isError"`
	Structured map[string]any `json:"structuredContent"`
}

func (s *session) tool(name string, args map[string]any) (toolResult, resp) {
	s.t.Helper()
	r := s.call("tools/call", map[string]any{"name": name, "arguments": args})
	var tr toolResult
	if r.Error == nil {
		if err := json.Unmarshal(r.Result, &tr); err != nil {
			s.t.Fatal(err)
		}
		if len(tr.Content) == 0 || tr.Content[0].Type != "text" {
			s.t.Fatalf("%s: content must hold a text item: %s", name, r.Result)
		}
	}
	return tr, r
}

// okTool calls a tool that must succeed and checks structuredContent
// against the tool's outputSchema.
func (s *session) okTool(name string, args map[string]any) map[string]any {
	s.t.Helper()
	tr, r := s.tool(name, args)
	if r.Error != nil {
		s.t.Fatalf("%s: protocol error %+v", name, r.Error)
	}
	if tr.IsError {
		s.t.Fatalf("%s: tool error %q", name, tr.Content[0].Text)
	}
	if tr.Structured == nil {
		s.t.Fatalf("%s: no structuredContent", name)
	}
	if out := toolByName[name].Output; out != nil {
		if err := out.Validate(tr.Structured); err != nil {
			s.t.Fatalf("%s: structuredContent does not match outputSchema: %v\n%v", name, err, tr.Structured)
		}
	}
	return tr.Structured
}

func (s *session) errTool(name string, args map[string]any) string {
	s.t.Helper()
	tr, r := s.tool(name, args)
	if r.Error != nil {
		s.t.Fatalf("%s: protocol error %+v, want isError result", name, r.Error)
	}
	if !tr.IsError {
		s.t.Fatalf("%s: want isError, got %s", name, r.Result)
	}
	if tr.Structured != nil {
		s.t.Fatalf("%s: error results carry no structuredContent", name)
	}
	return tr.Content[0].Text
}

func (s *session) protoErr(r resp, code int) {
	s.t.Helper()
	if r.Error == nil || r.Error.Code != code {
		s.t.Fatalf("want JSON-RPC error %d, got %+v / %s", code, r.Error, r.Result)
	}
}

func paths(v any) []string {
	var out []string
	l, _ := v.([]any)
	for _, e := range l {
		if m, ok := e.(map[string]any); ok {
			p, _ := m["path"].(string)
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// ---------------------------------------------------------------- lifecycle

func TestInitializeNegotiation(t *testing.T) {
	for asked, want := range map[string]string{
		"2025-06-18": "2025-06-18",
		"2025-03-26": "2025-03-26",
		"2024-11-05": "2024-11-05",
		"2099-01-01": LatestVersion,
		"1.0":        LatestVersion,
	} {
		s := newSession(t, nil)
		m := s.init(asked)
		if m["protocolVersion"] != want {
			t.Errorf("asked %s: got %v, want %s", asked, m["protocolVersion"], want)
		}
		si, _ := m["serverInfo"].(map[string]any)
		if si["name"] != "strom" || si["version"] != "1.2.3" {
			t.Errorf("serverInfo = %v", si)
		}
		b, _ := json.Marshal(m["capabilities"])
		if string(b) != `{"resources":{"listChanged":false,"subscribe":false},"tools":{"listChanged":false}}` {
			t.Errorf("capabilities = %s", b)
		}
	}
	s := newSession(t, nil)
	s.protoErr(s.call("initialize", map[string]any{"capabilities": map[string]any{}}), codeInvalidParams)
	s.protoErr(s.call("initialize", "not an object"), codeInvalidParams)
}

func TestLifecycleAndErrors(t *testing.T) {
	s := newSession(t, nil)
	// Before initialize: ping works, others are refused.
	if r := s.call("ping", nil); r.Error != nil || string(r.Result) != "{}" {
		t.Fatalf("ping = %+v %s", r.Error, r.Result)
	}
	s.protoErr(s.call("tools/list", nil), codeInvalidRequest)
	s.init(LatestVersion)
	s.protoErr(s.call("no/such/method", nil), codeMethodNotFound)
	s.protoErr(s.call("prompts/list", nil), codeMethodNotFound)
	// Parse error and batch: answered with id null.
	s.sendRaw(`{"jsonrpc":"2.0","id":`)
	if r := s.read(); r.Error == nil || r.Error.Code != codeParse || string(r.ID) != "null" {
		t.Fatalf("parse error = %+v id %s", r.Error, r.ID)
	}
	s.sendRaw(`[{"jsonrpc":"2.0","id":99,"method":"ping"}]`)
	if r := s.read(); r.Error == nil || r.Error.Code != codeInvalidRequest {
		t.Fatalf("batch = %+v", r.Error)
	}
	// Wrong jsonrpc version, missing method.
	s.sendRaw(`{"jsonrpc":"1.0","id":"a","method":"ping"}`)
	if r := s.read(); r.Error == nil || r.Error.Code != codeInvalidRequest || string(r.ID) != `"a"` {
		t.Fatalf("jsonrpc 1.0 = %+v", r.Error)
	}
	s.sendRaw(`{"jsonrpc":"2.0","id":"b"}`)
	if r := s.read(); r.Error == nil || r.Error.Code != codeInvalidRequest {
		t.Fatalf("no method = %+v", r.Error)
	}
	// Notifications and stray responses get no answer: the next line is the ping's.
	s.notify("notifications/whatever", nil)
	s.sendRaw(`{"jsonrpc":"2.0","id":7,"result":{}}`)
	s.sendRaw(``)
	if r := s.call("ping", nil); r.Error != nil {
		t.Fatal(r.Error)
	}
	// String ids are echoed.
	s.sendRaw(`{"jsonrpc":"2.0","id":"x-1","method":"ping"}`)
	if r := s.read(); string(r.ID) != `"x-1"` {
		t.Fatalf("id = %s", r.ID)
	}
	// EOF ends Serve cleanly.
	s.in.Close()
	select {
	case err := <-s.done:
		if err != nil {
			t.Fatalf("Serve = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not return on EOF")
	}
}

func TestCancellationAndInflightOnEOF(t *testing.T) {
	answers := map[string]any{"GET /api/mind/clusters": map[string]any{"clusters": []any{}}}
	s := newSession(t, answers)
	s.init(LatestVersion)
	s.mind.block = make(chan struct{})
	// Cancelled request: no answer.
	s.sendRaw(`{"jsonrpc":"2.0","id":50,"method":"tools/call","params":{"name":"strom_clusters","arguments":{}}}`)
	time.Sleep(50 * time.Millisecond)
	s.notify("notifications/cancelled", map[string]any{"requestId": 50, "reason": "test"})
	// A pending request is answered before EOF shutdown completes.
	s.sendRaw(`{"jsonrpc":"2.0","id":51,"method":"tools/call","params":{"name":"strom_clusters","arguments":{}}}`)
	if r := s.call("ping", nil); r.Error != nil { // ping is not blocked by the slow tool
		t.Fatal(r.Error)
	}
	close(s.mind.block)
	r := s.read()
	if string(r.ID) != "51" || r.Error != nil {
		t.Fatalf("got %s %+v, want the answer to 51 (50 was cancelled)", r.ID, r.Error)
	}
	s.in.Close()
	if err := <-s.done; err != nil {
		t.Fatal(err)
	}
	if line, ok := <-s.lines; ok {
		t.Fatalf("unexpected extra message %s", line)
	}
}

// ---------------------------------------------------------------- tools/list

func TestToolsListSchemas(t *testing.T) {
	want := []string{"strom_search", "strom_ask", "strom_related", "strom_explain", "strom_entities", "strom_entity",
		"strom_clusters", "strom_recent_changes", "strom_context_pack", "strom_list", "strom_read_summary",
		"strom_propose", "strom_open", "strom_passages", "strom_chat"}
	for _, version := range supportedVersions {
		s := newSession(t, nil)
		s.init(version)
		r := s.call("tools/list", nil)
		if r.Error != nil {
			t.Fatal(r.Error)
		}
		var res struct {
			Tools []map[string]any `json:"tools"`
		}
		json.Unmarshal(r.Result, &res)
		var names []string
		for _, tl := range res.Tools {
			name, _ := tl["name"].(string)
			names = append(names, name)
			if d, _ := tl["description"].(string); len(d) < 20 {
				t.Errorf("%s: description too short", name)
			}
			checkSchema(t, name+".inputSchema", tl["inputSchema"], true)
			_, hasOut := tl["outputSchema"]
			_, hasTitle := tl["title"]
			_, hasAnn := tl["annotations"]
			if version == "2025-06-18" {
				if !hasTitle {
					t.Errorf("%s: no title", name)
				}
				if hasOut {
					checkSchema(t, name+".outputSchema", tl["outputSchema"], true)
				}
			} else if hasOut || hasTitle {
				t.Errorf("%s: outputSchema/title must not be sent for %s", name, version)
			}
			if hasAnn != (version >= "2025-03-26") {
				t.Errorf("%s: annotations present=%v for %s", name, hasAnn, version)
			}
			if hasAnn {
				ann := tl["annotations"].(map[string]any)
				ro := ann["readOnlyHint"].(bool)
				if ro == (name == "strom_propose" || name == "strom_open" || name == "strom_context_pack") {
					t.Errorf("%s: readOnlyHint = %v", name, ro)
				}
				if ann["destructiveHint"] != false {
					t.Errorf("%s: no tool is destructive", name)
				}
			}
		}
		if strings.Join(names, ",") != strings.Join(want, ",") {
			t.Fatalf("tools = %v", names)
		}
	}
}

// checkSchema validates a schema of the subset we use (and that defaults
// pass their own schema).
func checkSchema(t *testing.T, at string, v any, top bool) {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("%s: not an object", at)
	}
	typ, _ := m["type"].(string)
	switch typ {
	case "object", "array", "string", "integer", "number", "boolean":
	default:
		t.Fatalf("%s: bad type %q", at, typ)
	}
	if top && typ != "object" {
		t.Fatalf("%s: must be type object", at)
	}
	allowed := map[string]bool{"type": true, "description": true, "properties": true, "required": true, "items": true,
		"enum": true, "minimum": true, "maximum": true, "minLength": true, "maxItems": true, "default": true, "additionalProperties": true}
	for k := range m {
		if !allowed[k] {
			t.Errorf("%s: unexpected keyword %s", at, k)
		}
	}
	props, _ := m["properties"].(map[string]any)
	if typ == "object" {
		if _, ok := m["properties"]; !ok && top {
			t.Errorf("%s: object without properties", at)
		}
		for k, p := range props {
			checkSchema(t, at+"."+k, p, false)
		}
		if req, ok := m["required"].([]any); ok {
			for _, r := range req {
				if _, ok := props[r.(string)]; !ok {
					t.Errorf("%s: required %v is not a property", at, r)
				}
			}
		}
	}
	if typ == "array" {
		if it, ok := m["items"]; ok {
			checkSchema(t, at+"[]", it, false)
		}
	}
	if e, ok := m["enum"].([]any); ok && len(e) == 0 {
		t.Errorf("%s: empty enum", at)
	}
	if d, ok := m["default"]; ok {
		var s Schema
		b, _ := json.Marshal(m)
		json.Unmarshal(b, &s)
		if err := s.validate(d, at+".default"); err != nil {
			t.Errorf("%s: default does not validate: %v", at, err)
		}
	}
}

// ---------------------------------------------------------------- tools/call

func TestToolsFilesAndScope(t *testing.T) {
	s := newSession(t, nil)
	s.init(LatestVersion)
	docs := filepath.Join(s.home, "Documents")

	// strom_list without a path: the shared roots only.
	l := s.okTool("strom_list", map[string]any{})
	if got := paths(l["results"]); len(got) != 1 || got[0] != docs {
		t.Fatalf("roots = %v", got)
	}
	// strom_list of Documents: Off and the pack folder are invisible.
	os.MkdirAll(filepath.Join(docs, "other"), 0o755)
	l = s.okTool("strom_list", map[string]any{"path": "~/Documents"})
	names := []string{}
	for _, e := range l["results"].([]any) {
		names = append(names, e.(map[string]any)["name"].(string))
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "other,proj" {
		t.Fatalf("list = %v", names)
	}
	l = s.okTool("strom_list", map[string]any{"path": docs, "limit": 1})
	if len(l["results"].([]any)) != 1 || l["truncated"] != true || l["total"].(float64) != 2 {
		t.Fatalf("limited list = %v", l)
	}
	// strom_search over the roots: no hits from Off or Private.
	sr := s.okTool("strom_search", map[string]any{"query": "contract"})
	if got := paths(sr["results"]); len(got) != 1 || got[0] != filepath.Join(docs, "proj", "contract.txt") {
		t.Fatalf("search = %v", got)
	}
	sr = s.okTool("strom_search", map[string]any{"query": "o", "ext": "jpg"})
	if got := paths(sr["results"]); len(got) != 1 || !strings.HasSuffix(got[0], "photo.jpg") {
		t.Fatalf("search ext = %v", got)
	}
	// strom_read_summary: metadata + excerpt, never binary.
	rs := s.okTool("strom_read_summary", map[string]any{"path": "~/Documents/proj/contract.txt"})
	if rs["name"] != "contract.txt" || !strings.HasPrefix(rs["excerpt"].(string), "Contract between Examplecorp") || rs["size"].(float64) == 0 {
		t.Fatalf("summary = %v", rs)
	}
	rs = s.okTool("strom_read_summary", map[string]any{"path": filepath.Join(docs, "proj", "photo.jpg")})
	if _, ok := rs["excerpt"]; ok {
		t.Fatalf("binary file must have no excerpt: %v", rs)
	}
	// strom_recent_changes.
	rc := s.okTool("strom_recent_changes", map[string]any{"since": "1h"})
	got := paths(rc["results"])
	for _, p := range got {
		if strings.Contains(p, "/Off/") || strings.Contains(p, "Private") {
			t.Fatalf("recent leaked %s", p)
		}
	}
	if len(got) < 2 {
		t.Fatalf("recent = %v", got)
	}
	// strom_open (test platform, no window: queued).
	op := s.okTool("strom_open", map[string]any{"path": filepath.Join(docs, "proj", "contract.txt")})
	if op["ok"] != true || op["action"] != "reveal" {
		t.Fatalf("open = %v", op)
	}

	// Invisible paths: tool errors with the standard message.
	for _, p := range []string{filepath.Join(s.home, "Private"), filepath.Join(docs, "Off"), "~/Private/contract-private.txt"} {
		for _, tool := range []string{"strom_list", "strom_read_summary", "strom_open"} {
			if msg := s.errTool(tool, map[string]any{"path": p}); !strings.Contains(msg, "Not visible to agents") {
				t.Errorf("%s %s: %q", tool, p, msg)
			}
		}
	}
	if msg := s.errTool("strom_search", map[string]any{"query": "contract", "path": "~/Private"}); !strings.Contains(msg, "Not visible") {
		t.Errorf("search private: %q", msg)
	}
	if msg := s.errTool("strom_list", map[string]any{"path": "~/Documents/nope"}); msg == "" {
		t.Error("missing folder must fail")
	}

	// Mind is not installed in this backend: clear tool errors.
	for name, a := range map[string]map[string]any{
		"strom_ask":          {"question": "contracts with Examplecorp"},
		"strom_related":      {"path": filepath.Join(docs, "proj", "contract.txt")},
		"strom_explain":      {"path": filepath.Join(docs, "proj", "contract.txt")},
		"strom_entities":     {},
		"strom_entity":       {"name": "Examplecorp"},
		"strom_clusters":     {},
		"strom_context_pack": {"entity": "Examplecorp"},
		"strom_propose":      {"kind": "link", "title": "t", "targets": []any{"a"}, "to": "x"},
		"strom_search":       {"query": "x", "mode": "semantic"},
	} {
		if msg := s.errTool(name, a); !strings.Contains(msg, "Strom Mind") {
			t.Errorf("%s without mind: %q", name, msg)
		}
	}
}

func TestToolsNothingShared(t *testing.T) {
	s := newSessionWith(t, nil, func(home, cfg string) { writePolicy(t, cfg, map[string]string{}) })
	s.init(LatestVersion)
	l := s.okTool("strom_list", map[string]any{})
	if len(l["results"].([]any)) != 0 || !strings.Contains(l["note"].(string), "Settings › Intelligence") {
		t.Fatalf("list = %v", l)
	}
	sr := s.okTool("strom_search", map[string]any{"query": "contract"})
	if len(sr["results"].([]any)) != 0 || sr["note"] == nil {
		t.Fatalf("search = %v", sr)
	}
}

func TestToolsInvalidParams(t *testing.T) {
	s := newSession(t, nil)
	s.init(LatestVersion)
	for _, tc := range []struct {
		params any
		frag   string
	}{
		{map[string]any{"name": "strom_nope", "arguments": map[string]any{}}, "Unknown tool"},
		{map[string]any{"arguments": map[string]any{}}, "name is required"},
		{map[string]any{"name": "strom_entity", "arguments": map[string]any{}}, "name is required"},
		{map[string]any{"name": "strom_entity", "arguments": map[string]any{"name": ""}}, "must not be empty"},
		{map[string]any{"name": "strom_entity", "arguments": map[string]any{"name": 5}}, "must be a string"},
		{map[string]any{"name": "strom_list", "arguments": map[string]any{"limit": 2.5}}, "integer"},
		{map[string]any{"name": "strom_list", "arguments": map[string]any{"limit": 0}}, "≥ 1"},
		{map[string]any{"name": "strom_list", "arguments": map[string]any{"pth": "/x"}}, "not a known parameter"},
		{map[string]any{"name": "strom_list", "arguments": []any{}}, "arguments must be an object"},
		{map[string]any{"name": "strom_search", "arguments": map[string]any{"mode": "fuzzy", "query": "x"}}, "one of"},
		{map[string]any{"name": "strom_search", "arguments": map[string]any{}}, "query, entity or both"},
		{map[string]any{"name": "strom_propose", "arguments": map[string]any{"kind": "delete", "title": "x", "targets": []any{"a"}}}, "one of"},
		{map[string]any{"name": "strom_propose", "arguments": map[string]any{"kind": "link", "title": "x", "targets": []any{}}}, "targets must not be empty"},
		{map[string]any{"name": "strom_propose", "arguments": map[string]any{"kind": "link", "title": "x", "targets": []any{"a"}, "confidence": 2}}, "≤ 1"},
		{map[string]any{"name": "strom_context_pack", "arguments": map[string]any{"name": "x"}}, "paths, entity, cluster or question"},
		{map[string]any{"name": "strom_recent_changes", "arguments": map[string]any{"since": "soon"}}, "Invalid since"},
		{"text", "Invalid params"},
	} {
		r := s.call("tools/call", tc.params)
		s.protoErr(r, codeInvalidParams)
		if !strings.Contains(r.Error.Message, tc.frag) {
			t.Errorf("%v: message %q lacks %q", tc.params, r.Error.Message, tc.frag)
		}
	}
	// Explicit null arguments = none.
	if _, r := s.tool("strom_clusters", nil); r.Error != nil {
		t.Fatalf("null arguments: %+v", r.Error)
	}
}

func TestToolsWithMind(t *testing.T) {
	var home string
	answers := map[string]any{
		"GET /api/mind/entity": func(q url.Values, _ any) any {
			return map[string]any{"name": q.Get("name"), "type": "customer", "aliases": []any{"Example Corporation"},
				"files": []any{
					map[string]any{"path": filepath.Join(home, "Documents", "proj", "contract.txt"), "name": "contract.txt", "summary": "The contract."},
					map[string]any{"path": filepath.Join(home, "Documents", "proj", "photo.jpg"), "name": "photo.jpg"},
				},
				"timeline": []any{map[string]any{"month": "2026-11", "count": 2}}}
		},
		"GET /api/mind/entities": map[string]any{"entities": []any{map[string]any{"name": "Examplecorp", "type": "customer"}}},
		"GET /api/mind/related":  map[string]any{"path": "x", "groups": []any{}},
		"GET /api/mind/node":     map[string]any{"node": map[string]any{"summary": "A contract with Examplecorp.", "doctype": "contract"}, "entities": []any{map[string]any{"name": "Examplecorp"}}},
		"POST /api/mind/ask":     map[string]any{"query": map[string]any{"entities": []any{"Examplecorp"}}, "results": []any{map[string]any{"path": "/a/b.pdf", "name": "b.pdf"}}},
		"GET /api/mind/clusters": map[string]any{"clusters": []any{map[string]any{"id": "c1", "label": "Examplecorp SOW 2026"}}},
		"POST /api/mind/proposals": func(_ url.Values, body any) any {
			p := body.(map[string]any)["proposals"].([]any)[0].(map[string]any)
			return map[string]any{"added": []any{map[string]any{"id": "p42", "kind": p["kind"], "status": "open"}}}
		},
		"POST /api/mind/pack": map[string]any{"name": "Examplecorp", "packName": "Examplecorp 2026-11-24", "markdown": "# Examplecorp\n", "files": 1},
		"GET /api/mind/changes": map[string]any{"changes": []any{
			map[string]any{"time": 1764000000000.0, "op": "deleted", "path": "/x/elsewhere.txt"},
			map[string]any{"time": 1764000000000.0, "op": "moved", "path": "PLACEHOLDER", "from": "/old"},
		}},
	}
	s := newSession(t, answers)
	home = s.home
	s.init(LatestVersion)
	docs := filepath.Join(home, "Documents")

	e := s.okTool("strom_entity", map[string]any{"name": "Examplecorp"})
	if e["name"] != "Examplecorp" || e["type"] != "customer" {
		t.Fatalf("entity = %v", e)
	}
	// Entity filter in search (only the entity's files, here only contract.txt matches "contract").
	sr := s.okTool("strom_search", map[string]any{"query": "o", "entity": "Examplecorp"})
	if got := paths(sr["results"]); len(got) != 2 {
		t.Fatalf("search with entity = %v", got)
	}
	sr = s.okTool("strom_search", map[string]any{"entity": "Examplecorp", "ext": "txt"})
	if got := paths(sr["results"]); len(got) != 1 || sr["engine"] != "entity" {
		t.Fatalf("entity-only search = %v %v", got, sr["engine"])
	}
	sr = s.okTool("strom_search", map[string]any{"query": "examplecorp contracts", "mode": "semantic"})
	if got := paths(sr["results"]); len(got) != 1 || got[0] != "/a/b.pdf" {
		t.Fatalf("semantic = %v", got)
	}
	if c := s.mind.lastCall("/api/mind/ask"); c == nil || c.Body.(map[string]any)["mode"] != "semantic" {
		t.Fatalf("semantic call = %+v", c)
	}
	if a := s.okTool("strom_ask", map[string]any{"question": "Examplecorp?"}); a["results"] == nil {
		t.Fatalf("ask = %v", a)
	}
	s.okTool("strom_related", map[string]any{"path": filepath.Join(docs, "proj", "contract.txt")})
	if c := s.mind.lastCall("/api/mind/related"); c.Query.Get("path") != filepath.Join(docs, "proj", "contract.txt") {
		t.Fatalf("related query = %v", c.Query)
	}
	s.okTool("strom_explain", map[string]any{"path": filepath.Join(docs, "proj", "contract.txt")})
	en := s.okTool("strom_entities", map[string]any{"query": "bo", "type": "customer"})
	if c := s.mind.lastCall("/api/mind/entities"); c.Query.Get("q") != "bo" || c.Query.Get("type") != "customer" || en["entities"] == nil {
		t.Fatalf("entities = %v %v", c.Query, en)
	}
	if cl := s.okTool("strom_clusters", map[string]any{}); cl["clusters"] == nil {
		t.Fatalf("clusters = %v", cl)
	}
	// Summary merges the mind node.
	rs := s.okTool("strom_read_summary", map[string]any{"path": filepath.Join(docs, "proj", "contract.txt")})
	if rs["summary"] != "A contract with Examplecorp." || fmt.Sprint(rs["entities"]) != "[Examplecorp]" || rs["doctype"] != "contract" {
		t.Fatalf("summary with mind = %v", rs)
	}
	// Propose: createdBy names the client; never applied directly.
	pr := s.okTool("strom_propose", map[string]any{"kind": "link", "title": "contract is about Examplecorp",
		"targets": []any{filepath.Join(docs, "proj", "contract.txt")}, "to": "Examplecorp", "confidence": 0.8, "evidence": []any{"name"}})
	if pr["id"] != "p42" || pr["status"] != "open" {
		t.Fatalf("propose = %v", pr)
	}
	body := s.mind.lastCall("/api/mind/proposals").Body.(map[string]any)
	prop := body["proposals"].([]any)[0].(map[string]any)
	if body["createdBy"] != "agent:test-client" || prop["kind"] != "link" || prop["confidence"] != 0.8 || prop["to"] != "Examplecorp" {
		t.Fatalf("propose body = %v", body)
	}
	s.okTool("strom_propose", map[string]any{"kind": "entity", "targets": []any{filepath.Join(docs, "proj", "contract.txt")},
		"entity": map[string]any{"name": "Examplecorp", "type": "customer"}})
	if p := s.mind.lastCall("/api/mind/proposals").Body.(map[string]any)["proposals"].([]any)[0].(map[string]any); fmt.Sprint(p["entity"]) != "map[name:Examplecorp type:customer]" {
		t.Fatalf("entity proposal = %v", p)
	}
	_, r := s.tool("strom_propose", map[string]any{"kind": "entity", "targets": []any{"x"}, "entity": map[string]any{"name": "B", "type": "company"}})
	s.protoErr(r, codeInvalidParams)
	s.mind.answers["POST /api/mind/proposals"] = map[string]any{"added": []any{}}
	if pr := s.okTool("strom_propose", map[string]any{"kind": "version", "targets": []any{"a", "b"}}); pr["status"] != "not added" {
		t.Fatalf("suppressed proposal = %v", pr)
	}
	// Recent changes include Mind's change log, limited to the folder.
	s.mind.answers["GET /api/mind/changes"].(map[string]any)["changes"].([]any)[1].(map[string]any)["path"] = filepath.Join(docs, "proj", "moved.txt")
	rc := s.okTool("strom_recent_changes", map[string]any{"since": "1h"})
	if ch := rc["changes"].([]any); len(ch) != 2 || ch[0].(map[string]any)["time"] != "2025-11-24T16:00:00Z" {
		t.Fatalf("changes = %v", rc["changes"])
	}
	rc = s.okTool("strom_recent_changes", map[string]any{"since": "1h", "path": "~/Documents/proj"})
	if ch := rc["changes"].([]any); len(ch) != 1 || ch[0].(map[string]any)["op"] != "moved" {
		t.Fatalf("changes in folder = %v", rc["changes"])
	}
	if c := s.mind.lastCall("/api/mind/changes"); c.Query.Get("since") == "" {
		t.Fatal("changes since missing")
	}
	// Context pack: CONTEXT.md text + folder.
	tr, _ := s.tool("strom_context_pack", map[string]any{"entity": "Examplecorp", "files": "symlinks"})
	if tr.IsError || tr.Structured["contextMd"] != "# Examplecorp\n" || !strings.Contains(tr.Content[0].Text, "strom://pack/Examplecorp%202026-11-24") {
		t.Fatalf("pack = %+v", tr)
	}
	// agents cannot ask for copies or links: "files" is not forwarded
	if b := s.mind.lastCall("/api/mind/pack").Body.(map[string]any); b["entity"] != "Examplecorp" || b["mode"] != nil || b["createdBy"] != nil {
		t.Fatalf("pack body = %v", b)
	}
	// A 404 that is not a missing route = not found.
	s.mind.answers["GET /api/mind/entity"] = &APIError{Status: 404, Msg: "Unknown entity: Nobody"}
	if msg := s.errTool("strom_entity", map[string]any{"name": "Nobody"}); !strings.Contains(msg, "not found") {
		t.Fatalf("missing entity: %q", msg)
	}
}

func TestStructuredContentOnlyForNewProtocol(t *testing.T) {
	s := newSession(t, nil)
	s.init("2025-03-26")
	tr, r := s.tool("strom_list", map[string]any{})
	if r.Error != nil || tr.IsError || tr.Structured != nil {
		t.Fatalf("2025-03-26 must get no structuredContent: %s", r.Result)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(tr.Content[0].Text), &m); err != nil || m["results"] == nil {
		t.Fatalf("text content must be the JSON result: %q", tr.Content[0].Text)
	}
}

// ---------------------------------------------------------------- resources

func TestResources(t *testing.T) {
	answers := map[string]any{
		"GET /api/mind/entities": []any{map[string]any{"name": "Examplecorp SOW", "type": "project"}},
		"GET /api/mind/entity":   func(q url.Values, _ any) any { return map[string]any{"name": q.Get("name")} },
		"GET /api/mind/list":     func(q url.Values, _ any) any { return map[string]any{"id": q.Get("id"), "kind": "cluster"} },
		"GET /api/mcp/scope":     map[string]any{"roots": []any{}, "packs": []any{"Examplecorp 2026"}},
		"GET /api/mind/pack": func(q url.Values, _ any) any {
			if q.Get("name") != "Examplecorp 2026" {
				return &APIError{Status: 404, Msg: "Not found in Strom Mind"}
			}
			return map[string]any{"name": q.Get("name"), "markdown": "# Examplecorp\n"}
		},
	}
	s := newSession(t, answers)
	s.init(LatestVersion)
	r := s.call("resources/templates/list", nil)
	var tl struct {
		ResourceTemplates []struct {
			URITemplate string `json:"uriTemplate"`
			Name        string `json:"name"`
		} `json:"resourceTemplates"`
	}
	json.Unmarshal(r.Result, &tl)
	if len(tl.ResourceTemplates) != 3 || tl.ResourceTemplates[0].URITemplate != "strom://entity/{name}" ||
		tl.ResourceTemplates[2].URITemplate != "strom://pack/{name}" {
		t.Fatalf("templates = %s", r.Result)
	}
	r = s.call("resources/list", nil)
	var rl struct {
		Resources []struct {
			URI, Name, MimeType string
		} `json:"resources"`
	}
	json.Unmarshal(r.Result, &rl)
	uris := []string{}
	for _, x := range rl.Resources {
		uris = append(uris, x.URI)
		if x.Name == "" || x.MimeType == "" {
			t.Errorf("resource without name/mimeType: %+v", x)
		}
	}
	if strings.Join(uris, " ") != "strom://pack/Examplecorp%202026 strom://entity/Examplecorp%20SOW" {
		t.Fatalf("resources = %v", uris)
	}
	read := func(uri string) (resp, string, string) {
		r := s.call("resources/read", map[string]any{"uri": uri})
		var rr struct {
			Contents []struct {
				URI, MimeType, Text string
			} `json:"contents"`
		}
		json.Unmarshal(r.Result, &rr)
		if r.Error == nil && (len(rr.Contents) != 1 || rr.Contents[0].URI != uri) {
			t.Fatalf("read %s = %s", uri, r.Result)
		}
		if r.Error != nil {
			return r, "", ""
		}
		return r, rr.Contents[0].MimeType, rr.Contents[0].Text
	}
	if _, mime, text := read("strom://pack/Examplecorp%202026"); mime != "text/markdown" || !strings.HasPrefix(text, "# Examplecorp") {
		t.Fatalf("pack = %s %q", mime, text)
	}
	if _, mime, text := read("strom://entity/Examplecorp%20SOW"); mime != "application/json" || !strings.Contains(text, `"name": "Examplecorp SOW"`) {
		t.Fatalf("entity = %s %q", mime, text)
	}
	if _, _, text := read("strom://cluster/c%2F1"); !strings.Contains(text, `"id": "c/1"`) {
		t.Fatalf("cluster = %q", text)
	}
	r, _, _ = read("strom://pack/Nope")
	s.protoErr(r, codeNotFound)
	for _, bad := range []string{"file:///etc/passwd", "strom://other/x", "strom://pack/", "strom://pack/..%2F..%2Fetc", "nonsense"} {
		r, _, _ = read(bad)
		s.protoErr(r, codeInvalidParams)
	}
	s.protoErr(s.call("resources/read", map[string]any{}), codeInvalidParams)
	s.mind.answers["GET /api/mind/entity"] = &APIError{Status: 404, Msg: "Unknown entity"}
	r, _, _ = read("strom://entity/Nobody")
	s.protoErr(r, codeNotFound)
}

func TestResourcesWithoutMind(t *testing.T) {
	s := newSession(t, nil)
	s.init(LatestVersion)
	r := s.call("resources/list", nil)
	if r.Error != nil || strings.Contains(string(r.Result), "strom://pack/") {
		t.Fatalf("resources/list without mind = %+v %s", r.Error, r.Result)
	}
	r = s.call("resources/read", map[string]any{"uri": "strom://entity/Examplecorp"})
	s.protoErr(r, codeInternal)
	if !strings.Contains(r.Error.Message, "Strom Mind") {
		t.Fatalf("message = %q", r.Error.Message)
	}
}

// ---------------------------------------------------------------- units

func TestSchemaValidate(t *testing.T) {
	s := obj(map[string]*Schema{
		"a": nonEmpty(""), "n": integer("", 1, 10, 5), "l": arr("", &Schema{Type: "string"}), "b": {Type: "boolean"},
	}, "a")
	for _, tc := range []struct {
		v  string
		ok bool
	}{
		{`{"a":"x"}`, true}, {`{"a":"x","n":3,"l":["q"],"b":true}`, true}, {`{"a":"x","n":null}`, true},
		{`{}`, false}, {`{"a":" "}`, false}, {`{"a":"x","n":11}`, false}, {`{"a":"x","l":[1]}`, false},
		{`{"a":"x","b":"yes"}`, false}, {`{"a":"x","z":1}`, false}, {`[]`, false},
	} {
		var v any
		json.Unmarshal([]byte(tc.v), &v)
		if err := s.Validate(v); (err == nil) != tc.ok {
			t.Errorf("%s: err=%v want ok=%v", tc.v, err, tc.ok)
		}
	}
}

func TestReadLineLimits(t *testing.T) {
	big := strings.Repeat("x", maxLine+10)
	br := bufio.NewReaderSize(strings.NewReader(big+"\n{\"a\":1}\r\n"), 64<<10)
	l, err := readLine(br)
	if err != nil || l[0] != 0 {
		t.Fatalf("over-long line = %q… %v", l[:min(10, len(l))], err)
	}
	l, err = readLine(br)
	if err != nil || string(l) != `{"a":1}` {
		t.Fatalf("next line = %q %v", l, err)
	}
	if _, err := readLine(br); !errors.Is(err, io.EOF) {
		t.Fatalf("eof = %v", err)
	}
}

func TestHTTPBackendErrors(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Strom-Client") != "mcp" || r.Header.Get("X-Strom-Token") != "tok" {
			w.WriteHeader(400)
			return
		}
		switch r.URL.Path {
		case "/api/missing":
			w.WriteHeader(404)
			io.WriteString(w, `{"error":"Unknown endpoint"}`)
		case "/api/gone":
			w.WriteHeader(404)
			io.WriteString(w, `{"error":"No such file"}`)
		case "/api/bad":
			io.WriteString(w, `not json`)
		default:
			io.WriteString(w, `{"ok":true}`)
		}
	}))
	defer ts.Close()
	b := &httpBackend{BaseURL: ts.URL, Token: "tok"}
	ctx := context.Background()
	var out map[string]any
	if err := b.Do(ctx, "GET", "/api/x", nil, nil, &out); err != nil || out["ok"] != true {
		t.Fatalf("ok: %v %v", err, out)
	}
	if err := b.Do(ctx, "GET", "/api/missing", nil, nil, nil); !isMissingRoute(err) || isNotFound(err) {
		t.Fatalf("missing: %v", err)
	}
	if err := b.Do(ctx, "GET", "/api/gone", nil, nil, nil); isMissingRoute(err) || !isNotFound(err) {
		t.Fatalf("gone: %v", err)
	}
	if err := b.Do(ctx, "GET", "/api/bad", nil, nil, &out); err == nil {
		t.Fatal("bad JSON must fail")
	}
}
