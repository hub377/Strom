package fsapi

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// afterReturnWriter records a write that comes after the handler returned:
// net/http has by then handed the connection's buffer to another response.
type afterReturnWriter struct {
	mu       sync.Mutex
	h        http.Header
	body     bytes.Buffer
	returned atomic.Bool
	late     atomic.Int32
}

func (w *afterReturnWriter) Header() http.Header { return w.h }
func (w *afterReturnWriter) WriteHeader(int) {
	if w.returned.Load() {
		w.late.Add(1)
	}
}
func (w *afterReturnWriter) Write(b []byte) (int, error) {
	if w.returned.Load() {
		w.late.Add(1)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.body.Write(b)
}
func (w *afterReturnWriter) Flush() {
	if w.returned.Load() {
		w.late.Add(1)
	}
}

// The keep-alive pings of a streamed chat answer stop before the handler
// returns: none is written after it.
func TestChatSSENoPingAfterReturn(t *testing.T) {
	f, _ := newChatFix(t)
	f.aiSettings(`{"useModels":false}`) // an extractive answer: quick, no model
	old := chatPingEvery
	chatPingEvery = 50 * time.Microsecond
	t.Cleanup(func() { chatPingEvery = old })
	var ws []*afterReturnWriter
	for i := 0; i < 40; i++ {
		w := &afterReturnWriter{h: http.Header{}}
		req := httptest.NewRequest(http.MethodPost, "/api/mind/chat", strings.NewReader(`{"question":"examplecorp payroll kickoff","stream":true}`))
		req.Header.Set("Content-Type", "application/json")
		f.api.ServeHTTP(w, req)
		w.returned.Store(true)
		ws = append(ws, w)
	}
	time.Sleep(100 * time.Millisecond) // a ping that was still on its way
	for i, w := range ws {
		w.mu.Lock()
		body := w.body.String()
		w.mu.Unlock()
		if !strings.Contains(body, "event: done") {
			t.Fatalf("request %d: no answer: %q", i, body)
		}
		if n := w.late.Load(); n > 0 {
			t.Fatalf("request %d: %d writes after the handler returned", i, n)
		}
	}
}
