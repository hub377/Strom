package fsapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"strom/internal/finder"
)

func mustTags(t *testing.T, p string) []finder.Tag {
	t.Helper()
	got, err := finder.ReadTags(p)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// The tag loop stops once the client has gone away.
func TestTagsSetStopsWhenClientGone(t *testing.T) {
	f := newFixture(t)
	requireXattrs(t, f.root)
	finder.SetTagTestMode(true)
	a := f.write("a.txt", "a")
	b := f.write("b.txt", "b")
	body, _ := json.Marshal(map[string]any{"paths": []string{a, b}, "add": []finder.Tag{{Name: "Red", Color: "red"}}})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest(http.MethodPost, "/api/tags/set", bytes.NewReader(body)).WithContext(ctx)
	f.api.ServeHTTP(httptest.NewRecorder(), req)
	if len(mustTags(t, a)) != 0 || len(mustTags(t, b)) != 0 {
		t.Fatal("tags were changed for a client that had gone away")
	}
}
