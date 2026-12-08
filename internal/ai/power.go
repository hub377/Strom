package ai

import (
	"context"
	"regexp"
	"runtime"
	"strconv"
	"sync"
	"time"
)

// PowerState is what the load policy looks at.
type PowerState struct {
	OnBattery      bool `json:"onBattery"`
	BatteryPercent int  `json:"batteryPercent"` // -1 = unknown / no battery
	IdleSeconds    int  `json:"idleSeconds"`    // -1 = unknown
	// From the Swift shell (AD-7 "power", power_native.go); zero without a shell.
	LowPower bool   `json:"lowPower,omitempty"` // macOS Low Power Mode
	Thermal  string `json:"thermal,omitempty"`  // nominal | fair | serious | critical
}

// PowerProbe reads the power state (behind an interface for tests).
type PowerProbe interface {
	State() PowerState
}

// SystemPower reads `pmset -g batt` and `ioreg -c IOHIDSystem` on darwin;
// elsewhere it reports "on power, idle" (load policy: always run).
type SystemPower struct {
	Run Runner
	mu  sync.Mutex
	at  time.Time
	st  PowerState
}

var (
	pmsetPctRe = regexp.MustCompile(`(\d{1,3})%`)
	hidIdleRe  = regexp.MustCompile(`"HIDIdleTime"\s*=\s*(\d+)`)
)

func (p *SystemPower) State() PowerState {
	return ShellPower.merge(p.probe(), time.Now())
}

// probe is pmset and ioreg, read at most every 10 s.
func (p *SystemPower) probe() PowerState {
	if runtime.GOOS != "darwin" {
		return PowerState{BatteryPercent: -1, IdleSeconds: 1 << 30}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if time.Since(p.at) < 10*time.Second {
		return p.st
	}
	run := p.Run
	if run == nil {
		run = ExecRunner
	}
	p.st = ParsePower(runOut(run, "/usr/bin/pmset", "-g", "batt"), runOut(run, "/usr/sbin/ioreg", "-c", "IOHIDSystem", "-d", "4"))
	p.at = time.Now()
	return p.st
}

func runOut(run Runner, name string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, _ := run(ctx, name, args...)
	return string(out)
}

// ParsePower interprets pmset and ioreg output.
func ParsePower(pmset, ioreg string) PowerState {
	st := PowerState{BatteryPercent: -1, IdleSeconds: -1}
	if regexp.MustCompile(`'Battery Power'`).MatchString(pmset) {
		st.OnBattery = true
	}
	if m := pmsetPctRe.FindStringSubmatch(pmset); m != nil {
		st.BatteryPercent, _ = strconv.Atoi(m[1])
	}
	if m := hidIdleRe.FindStringSubmatch(ioreg); m != nil {
		ns, _ := strconv.ParseInt(m[1], 10, 64)
		st.IdleSeconds = int(ns / 1e9)
	}
	return st
}

// LoadPolicy implements mind.LoadPolicy (MayRun) from the settings and
// the power state (§19.3):
//   - paused: nothing runs;
//   - always: everything runs;
//   - power-idle: on power and idle ≥ idleSeconds everything runs; on
//     power but busy only new/changed files; on battery only new files,
//     at most one item per 5 s, and nothing below the battery threshold.
//     Intel tier: on battery nothing runs. Low Power Mode counts as battery;
//     a thermal state of serious or critical lets nothing run (both from the
//     Swift shell, AD-7 "power").
type LoadPolicy struct {
	S        *Service
	mu       sync.Mutex
	lastBatt time.Time
	now      func() time.Time
}

// Priorities (mirror mind.Priority*).
const (
	PriorityMaintenance = 0
	PriorityBacklog     = 1
	PriorityNew         = 2
)

// batteryInterval is the battery rate limit.
var batteryInterval = 5 * time.Second

// MayRun reports whether a work item of this priority may run now.
func (lp *LoadPolicy) MayRun(priority int) bool {
	if lp.S.Privacy != nil && lp.S.Privacy.FailClosed() {
		return false // AD-3: privacy settings unreadable → Strom Mind paused
	}
	set := lp.S.Settings()
	switch set.LoadPolicy.Mode {
	case "paused":
		return false
	case "always":
		return true
	}
	st := lp.S.power.State()
	if ThermalPauses(st.Thermal) {
		return false // AD-7 "power": the Mac is hot; indexing waits until it cools down
	}
	if !st.OnBattery && !st.LowPower { // Low Power Mode counts as battery (AD-7 "power")
		idle := st.IdleSeconds < 0 || st.IdleSeconds >= set.LoadPolicy.IdleSeconds
		return idle || priority >= PriorityNew
	}
	if lp.S.Tier().Models.PowerOnly {
		return false
	}
	if priority < PriorityNew {
		return false
	}
	if st.BatteryPercent >= 0 && st.BatteryPercent < set.LoadPolicy.BatteryThreshold {
		return false
	}
	now := time.Now
	if lp.now != nil {
		now = lp.now
	}
	lp.mu.Lock()
	defer lp.mu.Unlock()
	if since := now().Sub(lp.lastBatt); since < batteryInterval {
		return false // retried later by the worker (≈ 5 s)
	}
	lp.lastBatt = now()
	return true
}
