// Package mcp implements `strom-server --mcp`: a Model Context Protocol
// server over stdio (newline-delimited JSON-RPC 2.0, DESIGN §19.7/§19.15)
// that exposes Strom (file listing, search and the Strom Mind meaning
// layer) to Claude and other agents. It holds no data itself: every tool
// is a request to the running Strom server, marked X-Strom-Client: mcp so
// the server applies the agents' privacy scope.
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"strings"
	"sync"
)

// Protocol versions, newest first.
var supportedVersions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

// LatestVersion is the newest supported protocol version.
const LatestVersion = "2025-06-18"

// JSON-RPC error codes.
const (
	codeParse          = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeInternal       = -32603
	codeNotFound       = -32002 // MCP: resource not found
)

// maxLine is the largest accepted message.
const maxLine = 16 << 20

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func (e *rpcError) Error() string { return e.Message }

func errf(code int, format string, args ...any) *rpcError {
	return &rpcError{Code: code, Message: fmt.Sprintf(format, args...)}
}

type inMsg struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   json.RawMessage `json:"error,omitempty"`
}

type outMsg struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// Server is one MCP session.
type Server struct {
	Name    string
	Version string
	Backend Backend
	Logger  *log.Logger

	wmu sync.Mutex
	w   io.Writer

	mu          sync.Mutex
	initialized bool   // initialize answered
	protocol    string // negotiated version
	clientName  string
	inflight    map[string]context.CancelFunc
	wg          sync.WaitGroup
	slots       chan struct{} // bounds the requests that run at once
}

// maxInflight bounds the requests that run at once (B2-22).
const maxInflight = 16

// sourceName is the client name from the initialize handshake, cleaned for
// use as the source of a proposal ("mcp" when the client gave none).
func (s *Server) sourceName() string {
	s.mu.Lock()
	n := s.clientName
	s.mu.Unlock()
	return cleanClientName(n)
}

// cleanClientName keeps printable characters and at most 40 bytes.
func cleanClientName(n string) string {
	var b strings.Builder
	for _, r := range n {
		if r >= ' ' && r != 0x7f {
			b.WriteRune(r)
		}
	}
	n = strings.TrimSpace(b.String())
	if len(n) > 40 {
		n = strings.TrimSpace(strings.ToValidUTF8(n[:40], ""))
	}
	if n == "" {
		return "mcp"
	}
	return n
}

// NewServer returns a session using backend.
func NewServer(version string, backend Backend, logger *log.Logger) *Server {
	if logger == nil {
		logger = log.New(io.Discard, "", 0)
	}
	return &Server{Name: "strom", Version: version, Backend: backend, Logger: logger, inflight: map[string]context.CancelFunc{}, slots: make(chan struct{}, maxInflight)}
}

// Serve reads messages from r and writes answers to w until r ends (EOF =
// shutdown, after the requests in flight are answered) or ctx is
// cancelled. Requests run concurrently; answers may arrive out of order
// (they carry the request id).
func (s *Server) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	s.w = w
	ctx, cancel := context.WithCancel(ctx)
	defer func() {
		cancel()
		s.wg.Wait()
	}()
	br := bufio.NewReaderSize(r, 64<<10)
	for {
		line, err := readLine(br)
		if len(bytes.TrimSpace(line)) > 0 {
			s.handleLine(ctx, line)
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				s.wg.Wait() // answer what is in flight, then shut down
				return nil
			}
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
}

// readLine returns the next line (without the newline). Over-long lines
// are consumed and reported as a parse error by the caller (returned as
// invalid JSON).
func readLine(br *bufio.Reader) ([]byte, error) {
	var buf []byte
	tooLong := false
	for {
		chunk, err := br.ReadSlice('\n')
		if !tooLong {
			if len(buf)+len(chunk) > maxLine {
				tooLong, buf = true, nil
			} else {
				buf = append(buf, chunk...)
			}
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		if tooLong {
			return []byte("\x00message too long"), err
		}
		return bytes.TrimRight(buf, "\r\n"), err
	}
}

func (s *Server) send(m outMsg) {
	m.JSONRPC = "2.0"
	if m.ID == nil {
		m.ID = json.RawMessage("null")
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b) // one line, ends with \n
	enc.SetEscapeHTML(false)
	if err := enc.Encode(m); err != nil {
		s.Logger.Printf("encode: %v", err)
		return
	}
	s.wmu.Lock()
	defer s.wmu.Unlock()
	if _, err := s.w.Write(b.Bytes()); err != nil {
		s.Logger.Printf("write: %v", err)
	}
}

func (s *Server) handleLine(ctx context.Context, line []byte) {
	trim := bytes.TrimSpace(line)
	if len(trim) > 0 && trim[0] == '[' {
		s.send(outMsg{Error: errf(codeInvalidRequest, "Batch requests are not supported")})
		return
	}
	var m inMsg
	if err := json.Unmarshal(trim, &m); err != nil {
		s.send(outMsg{Error: errf(codeParse, "Parse error: %v", err)})
		return
	}
	isRequest := len(m.ID) > 0 && string(m.ID) != "null"
	if m.Method == "" {
		if len(m.Result) > 0 || len(m.Error) > 0 {
			return // a response to a request we never send: ignore
		}
		if isRequest {
			s.send(outMsg{ID: m.ID, Error: errf(codeInvalidRequest, "Invalid request: method is missing")})
		} else {
			s.send(outMsg{Error: errf(codeInvalidRequest, "Invalid request")})
		}
		return
	}
	if m.JSONRPC != "2.0" {
		if isRequest {
			s.send(outMsg{ID: m.ID, Error: errf(codeInvalidRequest, `Invalid request: jsonrpc must be "2.0"`)})
		}
		return
	}
	if !isRequest {
		s.notification(m)
		return
	}
	if !validID(m.ID) {
		s.send(outMsg{Error: errf(codeInvalidRequest, "Invalid request: id must be a string or a number")})
		return
	}
	// initialize and ping are answered in order; everything else runs
	// concurrently so a slow tool never blocks ping or cancellation.
	if m.Method == "initialize" || m.Method == "ping" {
		res, err := s.dispatch(ctx, m)
		s.reply(m.ID, res, err)
		return
	}
	rctx, cancel := context.WithCancel(ctx)
	key := string(m.ID)
	s.mu.Lock()
	if _, dup := s.inflight[key]; dup {
		s.mu.Unlock()
		cancel()
		// the id is in use: answering would clash with the first request
		s.send(outMsg{Error: errf(codeInvalidRequest, "Invalid request: id %s is already in use by a request in progress", key)})
		return
	}
	s.inflight[key] = cancel
	s.mu.Unlock()
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer func() {
			s.mu.Lock()
			delete(s.inflight, key)
			s.mu.Unlock()
			cancel()
		}()
		select { // bounded concurrency: wait for a free slot
		case s.slots <- struct{}{}:
			defer func() { <-s.slots }()
		case <-rctx.Done():
			return
		}
		defer func() {
			if p := recover(); p != nil {
				s.Logger.Printf("panic in %s: %v", m.Method, p)
				s.reply(m.ID, nil, errf(codeInternal, "Internal error"))
			}
		}()
		res, err := s.dispatch(rctx, m)
		if rctx.Err() != nil && ctx.Err() == nil && errors.Is(rctx.Err(), context.Canceled) {
			return // cancelled by the client: no answer (MCP cancellation)
		}
		s.reply(m.ID, res, err)
	}()
}

func validID(id json.RawMessage) bool {
	var v any
	if json.Unmarshal(id, &v) != nil {
		return false
	}
	switch v.(type) {
	case string, float64:
		return true
	}
	return false
}

func (s *Server) reply(id json.RawMessage, res any, err error) {
	if err != nil {
		var re *rpcError
		if !errors.As(err, &re) {
			re = errf(codeInternal, "%v", err)
		}
		s.send(outMsg{ID: id, Error: re})
		return
	}
	if res == nil {
		res = map[string]any{}
	}
	s.send(outMsg{ID: id, Result: res})
}

func (s *Server) notification(m inMsg) {
	switch m.Method {
	case "notifications/initialized":
		s.Logger.Printf("client initialized")
	case "notifications/cancelled":
		var p struct {
			RequestID json.RawMessage `json:"requestId"`
			Reason    string          `json:"reason"`
		}
		if json.Unmarshal(m.Params, &p) == nil && len(p.RequestID) > 0 {
			s.mu.Lock()
			cancel := s.inflight[string(p.RequestID)]
			s.mu.Unlock()
			if cancel != nil {
				cancel()
			}
		}
	default:
		// other notifications (progress, roots/list_changed …) are ignored
	}
}

func (s *Server) dispatch(ctx context.Context, m inMsg) (any, error) {
	if m.Method != "initialize" && m.Method != "ping" {
		s.mu.Lock()
		ok := s.initialized
		s.mu.Unlock()
		if !ok {
			return nil, errf(codeInvalidRequest, "Server not initialized: send initialize first")
		}
	}
	switch m.Method {
	case "initialize":
		return s.initialize(m.Params)
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return s.toolsList()
	case "tools/call":
		return s.toolsCall(ctx, m.Params)
	case "resources/list":
		return s.resourcesList(ctx)
	case "resources/templates/list":
		return s.resourceTemplates(), nil
	case "resources/read":
		return s.resourcesRead(ctx, m.Params)
	case "prompts/list":
		return nil, errf(codeMethodNotFound, "Method not found: %s (this server offers tools and resources)", m.Method)
	case "logging/setLevel":
		return map[string]any{}, nil
	}
	return nil, errf(codeMethodNotFound, "Method not found: %s", m.Method)
}

// decodeParams unmarshals params into v; missing params are an empty object.
func decodeParams(raw json.RawMessage, v any) error {
	if len(bytes.TrimSpace(raw)) == 0 || string(bytes.TrimSpace(raw)) == "null" {
		raw = json.RawMessage("{}")
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return errf(codeInvalidParams, "Invalid params: %v", err)
	}
	return nil
}

func (s *Server) initialize(raw json.RawMessage) (any, error) {
	var p struct {
		ProtocolVersion string         `json:"protocolVersion"`
		Capabilities    map[string]any `json:"capabilities"`
		ClientInfo      struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"clientInfo"`
	}
	if err := decodeParams(raw, &p); err != nil {
		return nil, err
	}
	if p.ProtocolVersion == "" {
		return nil, errf(codeInvalidParams, "Invalid params: protocolVersion is required")
	}
	version := LatestVersion
	for _, v := range supportedVersions {
		if v == p.ProtocolVersion {
			version = v
		}
	}
	s.mu.Lock()
	if s.initialized {
		s.mu.Unlock()
		return nil, errf(codeInvalidRequest, "Invalid request: the server is already initialized")
	}
	s.initialized = true
	s.protocol = version
	s.clientName = p.ClientInfo.Name
	s.mu.Unlock()
	s.Logger.Printf("initialize: client %q %s, protocol %s (asked %s)", p.ClientInfo.Name, p.ClientInfo.Version, version, p.ProtocolVersion)
	return map[string]any{
		"protocolVersion": version,
		"capabilities": map[string]any{
			"tools":     map[string]any{"listChanged": false},
			"resources": map[string]any{"subscribe": false, "listChanged": false},
		},
		"serverInfo": map[string]any{"name": s.Name, "version": s.Version},
		"instructions": "Strom is the user's file manager. These tools search and explain the user's files and " +
			"Strom's meaning layer (entities, clusters, relations). Only folders the user shared with agents are " +
			"visible. Agents can never move, rename or delete files: use strom_propose to suggest a change; the " +
			"user accepts it in Strom.",
	}, nil
}

// proto returns the negotiated protocol version.
func (s *Server) proto() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.protocol
}

// atLeast reports whether the negotiated version is ≥ v (dates compare as strings).
func (s *Server) atLeast(v string) bool { return s.proto() >= v }
