package fsapi

// Settings › Health: the conversion after an upgrade (1.3.0, M2/M3) and the
// storage probes (m4). Counts and states only, like the rest of Health.

import (
	"fmt"
	"strings"

	"strom/internal/mind"
)

// HealthUpgrade is the work Strom Mind does once after an upgrade: the
// passage word index built again in the new format, and lexical vectors of
// an earlier format converted (from what is stored) or read again.
type HealthUpgrade struct {
	WordIndex  mind.WordIndexStatus `json:"wordIndex"`
	Conversion mind.UpgradeStatus   `json:"conversion"`
}

// HealthStorage is the storage probes ("where your files are"): how many
// ran into the volume probe deadline since the start.
type HealthStorage struct {
	Stalls    int   `json:"stalls"`
	LastStall int64 `json:"lastStall"` // Unix ms, 0 = never
}

var healthUpgradeContains = []string{
	"conversion after an upgrade: progress of the word index being built again, how many vectors were converted, how many files are read again (counts)",
	"storage probes: how many ran into their time limit, and when the last one did",
}

func (a *API) healthUpgrade() HealthUpgrade {
	v, ok := a.lookupState("mind")
	if !ok {
		return HealthUpgrade{}
	}
	ms, _ := v.(*mindState)
	if ms == nil || ms.m == nil {
		return HealthUpgrade{}
	}
	return HealthUpgrade{WordIndex: ms.m.WordIndexStatus(), Conversion: ms.m.UpgradeStatus()}
}

func (a *API) healthStorage() HealthStorage {
	n, last := a.storageStalls()
	hs := HealthStorage{Stalls: n}
	if !last.IsZero() {
		hs.LastStall = last.UnixMilli()
	}
	return hs
}

// healthUpgradeReport is the report's [Upgrade] and [Storage] sections.
func healthUpgradeReport(h Health) string {
	var b strings.Builder
	p := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	p("[Upgrade]")
	w, c := h.Upgrade.WordIndex, h.Upgrade.Conversion
	switch {
	case w.Building:
		p("word index  being built: %d of %d files", w.Done, w.Total)
	default:
		p("word index  ready")
	}
	switch {
	case c.Started == 0:
		p("conversion  nothing to do")
	default:
		state := "done"
		if c.Running {
			state = "running"
		} else if c.Finished == 0 {
			state = "stopped, continues at the next start"
		}
		p("conversion  %s: %d of %d vectors converted without reading, %d of %d files read again (%d connection files)",
			state, c.Recomputed, c.Recompute, c.Read, c.ToRead, c.Connections)
	}
	p("")
	p("[Storage]")
	p("probe stalls %d, last %s", h.Storage.Stalls, healthTime(h.Storage.LastStall))
	return b.String()
}
