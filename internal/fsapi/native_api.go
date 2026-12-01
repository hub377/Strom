package fsapi

// Native PDFKit text-extraction bridge (DESIGN §20.6, contract §20.8):
// the Swift shell registers with POST /api/mind/native {pdf:true}, long-polls
// GET /api/mind/native/next?wait=25 for {id, op:"extract", kind:"pdf", path,
// maxPages} jobs and answers POST /api/mind/native/result {id, pages:[{n,
// text}], text?, pageCount?, truncated?, note?, error?}. Jobs expire 20 s
// after they were queued; Mind then uses its Go extractor. User-only.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"strom/internal/mind"
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		a.mux.HandleFunc("/api/mind/native", a.aiOnly(a.nativeRegister))
		get("/api/mind/native/next", a.aiOnly(a.nativeNext))
		post("/api/mind/native/result", a.aiOnly(a.nativeResult))
	})
}

// NativeJob is one extraction job for the shell.
type NativeJob struct {
	ID       string `json:"id"`
	Op       string `json:"op"`
	Kind     string `json:"kind"`
	Path     string `json:"path"`
	MaxPages int    `json:"maxPages"`
}

// NativeResult is the shell's answer. Unknown fields are ignored.
type NativeResult struct {
	ID    string `json:"id"`
	Pages []struct {
		N    int    `json:"n"`
		Text string `json:"text"`
	} `json:"pages"`
	Text      string `json:"text"`
	PageCount int    `json:"pageCount"`
	Truncated bool   `json:"truncated"`
	Note      string `json:"note"`
	Error     string `json:"error"`
}

// nativeStale: the shell counts as gone when it has not polled this long.
var nativeStale = 90 * time.Second

// nativeJobTimeout bounds a job from the moment it is queued.
var nativeJobTimeout = mind.NativePDFWait

type nativeBridge struct {
	mu       sync.Mutex
	pdf      bool
	maxPages int
	lastSeen time.Time
	queue    []*NativeJob
	wake     chan struct{}
	waiting  map[string]chan NativeResult
}

func (a *API) nativeBridge() *nativeBridge {
	return a.State("native-bridge", func() any {
		return &nativeBridge{wake: make(chan struct{}), waiting: map[string]chan NativeResult{}, maxPages: mind.MaxNativePages}
	}).(*nativeBridge)
}

// Available implements mind.NativePDF.
func (b *nativeBridge) Available() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.availLocked()
}

func (b *nativeBridge) availLocked() bool {
	return b.pdf && time.Since(b.lastSeen) < nativeStale
}

func (b *nativeBridge) register(pdf bool, maxPages int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.pdf = pdf
	if maxPages > 0 {
		b.maxPages = min(maxPages, mind.MaxNativePages)
	}
	b.lastSeen = time.Now()
	if !pdf {
		for id, ch := range b.waiting {
			select {
			case ch <- NativeResult{ID: id, Error: "the native bridge is not available"}:
			default:
			}
		}
		b.queue = nil
	}
}

func (b *nativeBridge) next(ctx context.Context, wait time.Duration) *NativeJob {
	t := time.NewTimer(wait)
	defer t.Stop()
	for {
		b.mu.Lock()
		b.lastSeen = time.Now()
		if len(b.queue) > 0 {
			j := b.queue[0]
			b.queue = b.queue[1:]
			b.mu.Unlock()
			return j
		}
		wake := b.wake
		b.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
			return nil
		case <-wake:
		}
	}
}

func (b *nativeBridge) result(r NativeResult) error {
	b.mu.Lock()
	ch, ok := b.waiting[r.ID]
	b.lastSeen = time.Now()
	b.mu.Unlock()
	if !ok {
		return errors.New("unknown or expired job id")
	}
	select {
	case ch <- r:
	default:
	}
	return nil
}

// ExtractPDF implements mind.NativePDF.
func (b *nativeBridge) ExtractPDF(ctx context.Context, path string, maxPages int) ([]mind.Segment, bool, error) {
	idb := make([]byte, 6)
	rand.Read(idb)
	b.mu.Lock()
	if !b.availLocked() {
		b.mu.Unlock()
		return nil, false, errors.New("native bridge unavailable")
	}
	if maxPages <= 0 || maxPages > b.maxPages {
		maxPages = b.maxPages
	}
	job := &NativeJob{ID: "n" + hex.EncodeToString(idb), Op: "extract", Kind: "pdf", Path: path, MaxPages: maxPages}
	ch := make(chan NativeResult, 1)
	b.waiting[job.ID] = ch
	b.queue = append(b.queue, job)
	close(b.wake)
	b.wake = make(chan struct{})
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		delete(b.waiting, job.ID)
		for i, q := range b.queue {
			if q == job {
				b.queue = append(b.queue[:i], b.queue[i+1:]...)
				break
			}
		}
		b.mu.Unlock()
	}()
	t := time.NewTimer(nativeJobTimeout)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return nil, false, ctx.Err()
	case <-t.C:
		return nil, false, context.DeadlineExceeded
	case r := <-ch:
		if r.Error != "" {
			return nil, false, errors.New(r.Error)
		}
		var segs []mind.Segment
		pages := r.Pages
		sort.SliceStable(pages, func(i, j int) bool { return pages[i].N < pages[j].N })
		for _, p := range pages {
			if p.N < 1 || p.N > maxPages {
				continue
			}
			segs = append(segs, mind.Segment{Loc: "page:" + strconv.Itoa(p.N), Text: p.Text})
		}
		if len(segs) == 0 && strings.TrimSpace(r.Text) != "" {
			segs = []mind.Segment{{Text: r.Text}}
		}
		return segs, r.Truncated, nil
	}
}

func (a *API) nativeRegister(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, http.MethodGet, http.MethodPost) {
		return
	}
	b := a.nativeBridge()
	if r.Method == http.MethodPost {
		var req struct {
			PDF      bool `json:"pdf"`
			MaxPages int  `json:"maxPages"`
		}
		if err := decode(w, r, &req); err != nil {
			fail(w, err)
			return
		}
		b.register(req.PDF, req.MaxPages)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	b.mu.Lock()
	out := map[string]any{"pdf": b.availLocked(), "available": b.availLocked(), "lastSeen": b.lastSeen.UnixMilli()}
	if b.lastSeen.IsZero() {
		out["lastSeen"] = 0
	}
	b.mu.Unlock()
	writeJSON(w, http.StatusOK, out)
}

func (a *API) nativeNext(w http.ResponseWriter, r *http.Request) {
	wait := 25
	if v, err := strconv.Atoi(r.URL.Query().Get("wait")); err == nil {
		wait = v
	}
	wait = max(0, min(wait, 30))
	j := a.nativeBridge().next(r.Context(), time.Duration(wait)*time.Second)
	if j == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, j)
}

func (a *API) nativeResult(w http.ResponseWriter, r *http.Request) {
	var res NativeResult
	if err := decodeLimit(w, r, &res, maxBodyBulk); err != nil {
		fail(w, err)
		return
	}
	if err := a.nativeBridge().result(res); err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
