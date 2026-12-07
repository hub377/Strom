package fsapi

import (
	"net/http"
	"path/filepath"
	"testing"
)

// Pinning a folder that is already a Finder favorite leaves Finder's list
// as it is, and unpinning an item the sidebar does not hold is a 404 that
// leaves the writer on.
func TestFinderFavoritesAddExistingRemoveMissing(t *testing.T) {
	f := newFixture(t)
	var r finderResp
	if code := f.get("/api/finder", nil, &r); code != 200 || len(r.Favorites) != 8 {
		t.Fatalf("%d %+v", code, r)
	}
	if code := f.post("/api/finder/favorites", map[string]string{"add": f.root}, &r); code != 200 || len(r.Favorites) != 8 || r.Favorites[6].Path != f.root {
		t.Fatalf("add of a favorite: %d %+v", code, r.Favorites)
	}
	other := f.mkdir("Elsewhere")
	r = finderResp{}
	if code := f.post("/api/finder/favorites", map[string]string{"remove": filepath.Join(other)}, &r); code != http.StatusNotFound || r.Error != "This item isn't in Finder's sidebar" {
		t.Fatalf("remove of a non-favorite: %d %+v", code, r)
	}
	r = finderResp{}
	if f.get("/api/finder", nil, &r); !r.CanWriteFavorites {
		t.Fatal("the writer was turned off")
	}
}
