package ai

import (
	"strings"
	"testing"
)

// The agent gate's view of privacy.json decides by identity like the
// evaluator Strom Mind uses: another spelling of an Off folder on a volume
// that ignores case and normalisation is Off, and the view cannot be changed.
func TestPrivacyViewDecidesByIdentity(t *testing.T) {
	f := newFakeFS(nfcFold)
	f.add("/Docs", true)
	f.add("/Docs/Finance", true)
	f.add("/Docs/Finance/salary.txt", false)
	f.add("/Docs/Caf\u00e9", true)
	f.add("/Docs/Caf\u00e9/menu.txt", false)
	f.add("/Docs/public.txt", false)
	p := newPrivacyView(map[string]string{
		"/Docs":           LevelCloud,
		"/Docs/Finance":   LevelOff,
		"/Docs/Caf\u00e9": LevelLocal,
		"relative":        LevelCloud, // ignored
		"/Docs/Bad":       "public",   // ignored
	}, f.ops())
	wantLevel(t, p, "/Docs/public.txt", LevelCloud)
	wantLevel(t, p, "/Docs/Finance/salary.txt", LevelOff)
	wantLevel(t, p, "/Docs/finance/salary.txt", LevelOff)
	wantLevel(t, p, "/Docs/FINANCE", LevelOff)
	wantLevel(t, p, "/Docs/Cafe\u0301/menu.txt", LevelLocal) // decomposed e + accent
	if got := len(p.List()); got != 3 {
		t.Errorf("view keeps %d folders, want the 3 valid ones", got)
	}
	if err := p.Set("/Docs/Finance", LevelCloud); err == nil || !strings.Contains(err.Error(), "cannot change") {
		t.Fatalf("Set on a view: %v", err)
	}
	wantLevel(t, p, "/Docs/finance/salary.txt", LevelOff)
}
