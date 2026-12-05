package mind

// Background maintenance: scans, debounced folder rescans, Spotlight sync,
// purging, decay, clustering and proposal runs, watcher subscription.

import (
	"path/filepath"
	"sort"
	"time"
)

// Intervals (tests shorten them).
var (
	maintenanceTick  = 20 * time.Second
	clusterEvery     = time.Hour
	proposeEvery     = 15 * time.Minute
	decayEvery       = 24 * time.Hour
	metadataEvery    = 30 * time.Minute
	HalfLife         = 90 * 24 * time.Hour
	maxWatchDirs     = 60
	pendingDirsBatch = 50
)

// poke wakes the maintenance loop.
func (m *Mind) poke() {
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

// requestScan asks for a full scan soon (synchronous without loops).
func (m *Mind) requestScan() {
	m.mu.Lock()
	running := m.started && !m.opts.NoWatch && !m.closed
	m.scanReq = true
	m.mu.Unlock()
	if running {
		m.poke()
	}
}

func (m *Mind) maintenanceLoop() {
	defer m.wg.Done()
	t := time.NewTicker(maintenanceTick)
	defer t.Stop()
	var lastMeta time.Time
	var watched []string
	first := true
	for {
		if !first {
			select {
			case <-m.stop:
				return
			case <-t.C:
			case <-m.wake:
			}
		}
		first = false
		if m.stopped() {
			return
		}
		m.maintain(&lastMeta, &watched)
	}
}

// maintain runs one maintenance step.
func (m *Mind) maintain(lastMeta *time.Time, watched *[]string) {
	pol := m.getPolicy()
	now := m.now()
	m.mu.Lock()
	scan := m.scanReq || m.lastScan == 0 || now.Sub(time.UnixMilli(m.lastScan)) > rescanEvery
	var dirs []string
	for d := range m.pendingDirs {
		dirs = append(dirs, d)
		if len(dirs) >= pendingDirsBatch {
			break
		}
	}
	for _, d := range dirs {
		delete(m.pendingDirs, d)
	}
	m.mu.Unlock()
	sort.Strings(dirs)
	// Strom's own changes are cheap and expected by the user: always.
	for _, d := range dirs {
		m.rescanDir(d)
	}
	if len(dirs) > 0 {
		m.emit("graph", map[string]any{"dirs": dirs})
	}
	if scan && pol.MayRun(PriorityMaintenance) {
		m.mu.Lock()
		m.scanReq = false
		m.mu.Unlock()
		m.Scan()
		m.updateWatch(watched)
	} else if m.learnWatchStale() && m.lastScanDone() {
		m.updateWatch(watched) // visited folders changed (§19.18)
	}
	if m.stopped() {
		return
	}
	if now.Sub(*lastMeta) >= metadataEvery && pol.MayRun(PriorityMaintenance) {
		since := *lastMeta
		if since.IsZero() {
			since = now.Add(-24 * time.Hour)
		}
		*lastMeta = now
		m.syncMetadata(since)
	}
	m.mu.Lock()
	purged := m.purgeGoneLocked()
	if m.lastDecay == 0 {
		m.lastDecay = now.UnixMilli()
	} else if now.Sub(time.UnixMilli(m.lastDecay)) >= decayEvery {
		m.g.decay(now, HalfLife, time.UnixMilli(m.lastDecay))
		m.lastDecay = now.UnixMilli()
		m.dirty = true
	}
	idle := m.q.len() == 0
	needCluster := m.lastCluster == 0 || now.Sub(time.UnixMilli(m.lastCluster)) >= clusterEvery
	needPropose := now.Sub(time.UnixMilli(m.lastPropose)) >= proposeEvery
	m.mu.Unlock()
	if purged > 0 {
		m.emit("graph", nil)
	}
	if idle && needCluster && pol.MayRun(PriorityMaintenance) {
		m.Recluster()
		needPropose = true
	}
	if idle && needPropose && pol.MayRun(PriorityMaintenance) {
		m.GenerateProposals()
	}
	m.requeueRetries() // files whose model calls failed earlier (WP G)
}

// updateWatch subscribes the watched roots and the most recently changed
// folders to the internal watcher.
func (m *Mind) updateWatch(watched *[]string) {
	if m.opts.Watch == nil {
		return
	}
	s := m.GetSettings()
	m.mu.RLock()
	type fd struct {
		p string
		t int64
	}
	var folders []fd
	for _, n := range m.g.Nodes {
		if n.Kind == KindFolder && n.Gone == 0 {
			folders = append(folders, fd{n.Path, n.Mtime})
		}
	}
	m.mu.RUnlock()
	sort.Slice(folders, func(i, j int) bool {
		if folders[i].t != folders[j].t {
			return folders[i].t > folders[j].t
		}
		return folders[i].p < folders[j].p
	})
	set := map[string]bool{}
	var dirs []string
	for _, r := range s.Roots {
		if !set[r] {
			set[r] = true
			dirs = append(dirs, r)
		}
	}
	for _, d := range m.learnWatchDirs() { // visited folders outside the roots (§19.18)
		if !set[d] && len(dirs) < maxWatchDirs {
			set[d] = true
			dirs = append(dirs, d)
		}
	}
	for _, f := range folders {
		if len(dirs) >= maxWatchDirs {
			break
		}
		if !set[f.p] {
			set[f.p] = true
			dirs = append(dirs, f.p)
		}
	}
	sort.Strings(dirs)
	if equalStrings(dirs, *watched) {
		return
	}
	*watched = dirs
	m.opts.Watch(dirs, func(dir string) {
		d := filepath.Clean(dir)
		m.ObserveDirs([]string{d})
		m.learnWatchEvent(d)
	})
}

func (m *Mind) lastScanDone() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.lastScan != 0
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
