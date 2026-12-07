package fsapi

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A named pipe must never block Checksum or Compare Folders: opening a FIFO
// for reading waits for a writer, and nothing could interrupt that.

// fifoCall runs the handler in the background and fails when it has not
// answered within 3 s. It then opens every FIFO for writing once so the
// stuck goroutine (unchanged code) can finish.
func fifoCall(t *testing.T, f *bxFix, path string, body any, fifos ...string) (int, string) {
	t.Helper()
	type answer struct {
		code int
		body string
	}
	done := make(chan answer, 1)
	go func() {
		var out map[string]any
		code := f.do("POST", path, body, &out)
		done <- answer{code, strings.TrimSpace(jsonString(out))}
	}()
	select {
	case a := <-done:
		return a.code, a.body
	case <-time.After(3 * time.Second):
		for _, p := range fifos {
			if w, err := os.OpenFile(p, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
				w.Close()
			}
		}
		t.Fatalf("%s did not answer within 3 s: it is blocked opening a named pipe", path)
		return 0, ""
	}
}

func jsonString(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func mkfifo(t *testing.T, p string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(p, 0o644); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	return p
}

func TestChecksumRejectsFIFOWithoutBlocking(t *testing.T) {
	f := bxNew(t)
	pipe := mkfifo(t, filepath.Join(f.root, "pipe"))
	code, body := fifoCall(t, f, "/api/checksum", map[string]any{"paths": []string{pipe}}, pipe)
	if code != 200 || !strings.Contains(body, "Not a regular file") {
		t.Fatalf("checksum of a FIFO: %d %s", code, body)
	}
}

func TestCompareContentSkipsFIFOsWithoutBlocking(t *testing.T) {
	f := bxNew(t)
	f.write("L/a.txt", "same")
	f.write("R/a.txt", "same")
	lp := mkfifo(t, filepath.Join(f.root, "L", "pipe"))
	rp := mkfifo(t, filepath.Join(f.root, "R", "pipe"))
	left, right := filepath.Join(f.root, "L"), filepath.Join(f.root, "R")
	for _, path := range []string{"/api/compare", "/api/sync/plan"} {
		code, body := fifoCall(t, f, path, map[string]any{"left": left, "right": right, "content": true}, lp, rp)
		if code != 200 {
			t.Fatalf("%s with content: %d %s", path, code, body)
		}
	}
	// the hash itself refuses before opening, also with a live context
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	errc := make(chan error, 1)
	go func() { _, err := cmpSameContent(ctx, lp, rp); errc <- err }()
	select {
	case err := <-errc:
		if err == nil {
			t.Fatal("two FIFOs were hashed")
		}
	case <-time.After(3 * time.Second):
		for _, p := range []string{lp, rp} {
			if w, err := os.OpenFile(p, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
				w.Close()
			}
		}
		t.Fatal("cmpSameContent blocked on a FIFO")
	}
}
