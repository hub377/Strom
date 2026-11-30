package fsapi

import "testing"

// Appearance (Settings › General): System (follow the Mac, default), Light or Dark.
// The page applies it live; the native window reads the same key from the
// cz.strom.app defaults domain at launch.
func TestSettingsAppearance(t *testing.T) {
	f := bxNew(t)
	var r setResp
	if code := f.do("GET", "/api/settings", nil, &r); code != 200 {
		t.Fatal(code)
	}
	if r.Settings["appearance"] != "system" || r.Defaults["appearance"] != "system" {
		t.Fatalf("default appearance %v / %v", r.Settings["appearance"], r.Defaults["appearance"])
	}
	for _, v := range []string{"dark", "light", "system"} {
		r = setResp{}
		if code := f.do("POST", "/api/settings", map[string]any{"settings": map[string]any{"appearance": v}}, &r); code != 200 || r.Settings["appearance"] != v {
			t.Fatalf("appearance %s: %d %v", v, code, r.Settings["appearance"])
		}
	}
	for _, bad := range []any{"Dark", "auto", "", true, 1} {
		r = setResp{}
		if code := f.do("POST", "/api/settings", map[string]any{"settings": map[string]any{"appearance": bad}}, &r); code != 400 || r.Error == "" {
			t.Errorf("accepted appearance %v: %d", bad, code)
		}
	}
	// null goes back to following the Mac
	r = setResp{}
	f.do("POST", "/api/settings", map[string]any{"settings": map[string]any{"appearance": "dark"}}, &r)
	f.do("POST", "/api/settings", map[string]any{"settings": map[string]any{"appearance": nil}}, &r)
	if r.Settings["appearance"] != "system" {
		t.Fatalf("null: %v", r.Settings["appearance"])
	}
	if _, ok := r.Settings["theme"]; ok {
		t.Error("the old theme key must not come back")
	}
}
