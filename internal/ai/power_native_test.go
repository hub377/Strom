package ai

import (
	"testing"
	"time"
)

func TestShellPowerReportIsMergedWhileFresh(t *testing.T) {
	r := &ShellPowerReport{}
	base := PowerState{BatteryPercent: 80, IdleSeconds: 10}
	if got := r.merge(base, time.Now()); got != base {
		t.Fatalf("no report yet: %+v", got)
	}
	if r.Set(true, "boiling") {
		t.Fatal("an unknown thermal state was accepted")
	}
	if !r.Set(true, "serious") {
		t.Fatal("a valid report was refused")
	}
	got := r.merge(base, time.Now())
	if !got.LowPower || got.Thermal != "serious" || got.BatteryPercent != 80 {
		t.Fatalf("merged %+v", got)
	}
	if old := r.merge(base, time.Now().Add(shellPowerFresh+time.Second)); old.LowPower || old.Thermal != "" {
		t.Fatalf("a stale report still counts: %+v", old)
	}
	r.Reset()
	if got := r.merge(base, time.Now()); got != base {
		t.Fatalf("after Reset: %+v", got)
	}
}

func TestLoadPolicyLowPowerAndHeat(t *testing.T) {
	s := newTestService(t)
	lp := &LoadPolicy{S: s}
	set := func(p PowerState) { s.power = staticPower(p) }
	// on power and idle, but the Mac is hot: nothing runs
	for _, th := range []string{"serious", "critical"} {
		set(PowerState{IdleSeconds: 999, BatteryPercent: -1, Thermal: th})
		if lp.MayRun(PriorityNew) {
			t.Errorf("thermal %s: work ran", th)
		}
	}
	set(PowerState{IdleSeconds: 999, BatteryPercent: -1, Thermal: "fair"})
	if !lp.MayRun(PriorityBacklog) {
		t.Error("thermal fair: the backlog should run on power when idle")
	}
	// Low Power Mode on power counts as battery: no backlog, new files rate-limited
	set(PowerState{IdleSeconds: 999, BatteryPercent: 100, LowPower: true, Thermal: "nominal"})
	if lp.MayRun(PriorityBacklog) {
		t.Error("low power: backlog ran")
	}
	if !lp.MayRun(PriorityNew) {
		t.Error("low power: a new file should run")
	}
	if lp.MayRun(PriorityNew) {
		t.Error("low power: no rate limit")
	}
	// "always" is the owner's choice: it wins over Low Power Mode and heat alike
	mustSettings(t, s, `{"loadPolicy":{"mode":"always"}}`)
	set(PowerState{LowPower: true, Thermal: "critical"})
	if !lp.MayRun(PriorityMaintenance) {
		t.Error("always: the owner's setting wins")
	}
}
