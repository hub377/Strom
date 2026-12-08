package ai

import (
	"sync"
	"time"
)

// AD-7 native service "power" (PLAN 1.3.0, DESIGN §19.3). The Swift shell
// reports what pmset and ioreg do not tell: macOS's Low Power Mode and the
// thermal state (ProcessInfo), on every change and once a minute, with
// POST /api/native/power (shellToken only). SystemPower merges the report into
// PowerState; a report older than shellPowerFresh is ignored (the shell quit
// or stopped reporting), so headless, MCP and Linux engines are unchanged.
// The load policy treats Low Power Mode like running on battery and lets
// nothing run while the Mac is hot (thermal state serious or critical).

// ShellPowerReport is the shell's last report.
type ShellPowerReport struct {
	mu       sync.Mutex
	lowPower bool
	thermal  string
	at       time.Time
}

// ShellPower is the engine's one report holder (one shell per engine).
var ShellPower = &ShellPowerReport{}

// shellPowerFresh: the shell reports at least once a minute.
var shellPowerFresh = 3 * time.Minute

// thermalStates are ProcessInfo.ThermalState's names.
var thermalStates = map[string]bool{"nominal": true, "fair": true, "serious": true, "critical": true}

// Set stores a report; false (and nothing stored) for an unknown thermal state.
func (r *ShellPowerReport) Set(lowPower bool, thermal string) bool {
	if !thermalStates[thermal] {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lowPower, r.thermal, r.at = lowPower, thermal, time.Now()
	return true
}

// Reset forgets the report (tests; a shell that went away).
func (r *ShellPowerReport) Reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lowPower, r.thermal, r.at = false, "", time.Time{}
}

// merge adds a fresh report to st.
func (r *ShellPowerReport) merge(st PowerState, now time.Time) PowerState {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.at.IsZero() || now.Sub(r.at) > shellPowerFresh {
		return st
	}
	st.LowPower, st.Thermal = r.lowPower, r.thermal
	return st
}

// ThermalPauses reports whether background work waits at this thermal state.
func ThermalPauses(thermal string) bool { return thermal == "serious" || thermal == "critical" }
