package fsapi

import (
	"path/filepath"
	"testing"
)

// An <img> cannot send a header, so the page asks for thumbnails with its
// token in the address (t=…). A browser that keeps the answer writes that
// address to its disk cache (Chromium: <profile>/Default/Cache), where any
// program of the user could read the token: the answer must not be stored.
func TestThumbAnswerIsNotStored(t *testing.T) {
	f := bxNew(t)
	p := writeImage(t, filepath.Join(f.root, "a.png"), gradient(40, 30, false), "png")
	rec := thumbGet(t, f.api, p, "128", nil)
	if rec.Code != 200 {
		t.Fatalf("thumb: %d", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control %q, want no-store", got)
	}
}
