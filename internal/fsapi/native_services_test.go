package fsapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"strom/internal/ai"
)

func TestHandshakeCapsAreKeptAndCleaned(t *testing.T) {
	c := NewCredentials(true)
	tok := NewSecret()
	line, _ := json.Marshal(Handshake{V: 1, ShellToken: tok, Caps: []string{"power", "eject", "Bad", "x/y", "", strings.Repeat("a", 40), "power"}})
	if err := c.ApplyHandshake(line); err != nil {
		t.Fatalf("a handshake with odd caps must still be accepted (only the odd names are dropped): %v", err)
	}
	if got := c.ShellCaps(); !reflect.DeepEqual(got, []string{"eject", "power"}) {
		t.Errorf("caps %v", got)
	}
	// a shell of 1.2 sends no caps
	old := NewCredentials(true)
	if err := old.ApplyHandshake([]byte(`{"v":1,"shellToken":"` + NewSecret() + `"}`)); err != nil {
		t.Fatal(err)
	}
	if got := old.ShellCaps(); len(got) != 0 {
		t.Errorf("caps without any announced: %v", got)
	}
	if RouteClass("/api/native/power") != RouteShell {
		t.Error("/api/native/power must be the shell's alone")
	}
}

func TestNativePowerReport(t *testing.T) {
	ai.ShellPower.Reset()
	defer ai.ShellPower.Reset()
	a := New(Options{Home: t.TempDir(), ConfigDir: t.TempDir()})
	defer a.Close()
	post := func(body string) int {
		rec := httptest.NewRecorder()
		a.nativePowerHandler(rec, httptest.NewRequest(http.MethodPost, "/api/native/power", strings.NewReader(body)))
		return rec.Code
	}
	if code := post(`{"lowPower":true,"thermal":"melting"}`); code != http.StatusBadRequest {
		t.Errorf("unknown thermal state: %d", code)
	}
	if code := post(`not json`); code != http.StatusBadRequest {
		t.Errorf("bad JSON: %d", code)
	}
	if code := post(`{"lowPower":true,"thermal":"serious"}`); code != http.StatusOK {
		t.Fatalf("report: %d", code)
	}
	st := (&ai.SystemPower{Run: func(ctx context.Context, name string, args ...string) ([]byte, error) { return nil, nil }}).State()
	if !st.LowPower || st.Thermal != "serious" {
		t.Errorf("the report did not reach the power state: %+v", st)
	}
}
