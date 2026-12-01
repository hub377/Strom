package fsapi

import "testing"

// Look (Settings › General): "mac" (the native macOS look, default) or "classic" (the Windows-style look of 1.1.x).
// The page switches it live; the native window reads the same key from the cz.strom.app defaults domain at launch.
func TestSettingsLook(t *testing.T) {
	f := bxNew(t)
	var r setResp
	if code := f.do("GET", "/api/settings", nil, &r); code != 200 {
		t.Fatal(code)
	}
	if r.Settings["look"] != "mac" || r.Defaults["look"] != "mac" {
		t.Fatalf("default look %v / %v", r.Settings["look"], r.Defaults["look"])
	}
	for _, v := range []string{"classic", "mac", "classic"} {
		r = setResp{}
		if code := f.do("POST", "/api/settings", map[string]any{"settings": map[string]any{"look": v}}, &r); code != 200 || r.Settings["look"] != v {
			t.Fatalf("look %s: %d %v", v, code, r.Settings["look"])
		}
	}
	for _, bad := range []any{"Mac", "windows", "glass", "", true, 1, []any{"mac"}} {
		r = setResp{}
		if code := f.do("POST", "/api/settings", map[string]any{"settings": map[string]any{"look": bad}}, &r); code != 400 || r.Error == "" {
			t.Errorf("accepted look %v: %d", bad, code)
		}
	}
	// a rejected value leaves the stored one alone
	r = setResp{}
	f.do("GET", "/api/settings", nil, &r)
	if r.Settings["look"] != "classic" {
		t.Fatalf("after junk: %v", r.Settings["look"])
	}
	// null goes back to the default (Mac)
	r = setResp{}
	f.do("POST", "/api/settings", map[string]any{"settings": map[string]any{"look": nil}}, &r)
	if r.Settings["look"] != "mac" {
		t.Fatalf("null: %v", r.Settings["look"])
	}
	// Appearance is independent of the look
	r = setResp{}
	f.do("POST", "/api/settings", map[string]any{"settings": map[string]any{"look": "classic", "appearance": "dark"}}, &r)
	if r.Settings["look"] != "classic" || r.Settings["appearance"] != "dark" {
		t.Fatalf("look + appearance: %v %v", r.Settings["look"], r.Settings["appearance"])
	}
}
