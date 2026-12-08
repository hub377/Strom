package fsapi

import (
	"strings"
	"testing"
	"time"
)

// Health shows the conversion after an upgrade and the storage probe
// stalls, as counts; the report has their sections.
func TestHealthUpgradeAndStorage(t *testing.T) {
	f := newCfgFix(t)
	if f.api.Mind() == nil {
		t.Skip("Strom Mind unavailable")
	}
	prev := volumeLocality
	volumeLocality = func(string) string { time.Sleep(3 * time.Second); return "" }
	t.Cleanup(func() { volumeLocality = prev })
	f.api.localityOf("/Volumes/Example Share/x") // runs into the probe deadline
	var h Health
	if code := f.do("GET", "/api/health", nil, &h); code != 200 {
		t.Fatal(code)
	}
	if h.Storage.Stalls != 1 || h.Storage.LastStall == 0 {
		t.Errorf("storage %+v", h.Storage)
	}
	if h.Upgrade.WordIndex.Building || h.Upgrade.Conversion.Running {
		t.Errorf("upgrade %+v", h.Upgrade)
	}
	var r struct{ Text string }
	f.do("GET", "/api/health/report", nil, &r)
	for _, want := range []string{"[Upgrade]", "word index  ready", "[Storage]", "probe stalls 1"} {
		if !strings.Contains(r.Text, want) {
			t.Errorf("report lacks %q:\n%s", want, r.Text)
		}
	}
	if strings.Contains(r.Text, "Example Share") {
		t.Error("the report names a volume")
	}
}
