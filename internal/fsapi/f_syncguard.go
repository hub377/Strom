package fsapi

// WP F (A-05, binding decision 3): a sync run never trusts the plan blindly.
// The plan call remembers what both sides looked like (existence, kind, size,
// mtime) for every planned item. Right before a step runs, both sides are
// stat'ed again. If the side the step writes to or deletes has changed since
// the plan was made (or appeared), the step is not run: it is reported as a
// conflict ("changed since the plan"), never resolved silently. A changed
// source is fine for a copy (the newer content is what the user wants), but
// the step is still checked against the destination.

import (
	"path"
	"path/filepath"
	"sync"
	"time"
)

// syncStamp is how one side of a pair looked.
type syncStamp struct {
	Exists bool
	IsDir  bool
	Size   int64
	Mtime  int64 // ms
}

func stampOfEntry(e *Entry) syncStamp {
	if e == nil {
		return syncStamp{}
	}
	return syncStamp{Exists: true, IsDir: e.IsDir, Size: e.Size, Mtime: e.Mtime}
}

// stampNow stats root/rel again.
func stampNow(root, rel string) syncStamp {
	p := filepath.Join(root, filepath.FromSlash(rel))
	if !pathExists(p) {
		return syncStamp{}
	}
	e := makeEntry(filepath.Dir(p), filepath.Base(p))
	return stampOfEntry(&e)
}

// same compares stamps; folders compare by existence only (their mtime moves
// with every change inside, including the sync's own).
func (s syncStamp) same(o syncStamp) bool {
	if s.Exists != o.Exists || s.IsDir != o.IsDir {
		return false
	}
	if !s.Exists || s.IsDir {
		return true
	}
	return s.Size == o.Size && s.Mtime == o.Mtime
}

type syncPair struct{ left, right syncStamp }

type syncSnapshot struct {
	left, right string
	pairs       map[string]syncPair
}

type syncPlans struct {
	mu   sync.Mutex
	list []*syncSnapshot // newest last
}

const syncPlansKept = 8

func (a *API) syncPlans() *syncPlans {
	return a.State("syncPlans", func() any { return &syncPlans{} }).(*syncPlans)
}

// remember stores the snapshot of a plan, replacing an older one of the same
// two folders.
func (p *syncPlans) remember(left, right string, items []SyncItem) {
	snap := &syncSnapshot{left: left, right: right, pairs: make(map[string]syncPair, len(items))}
	for _, it := range items {
		snap.pairs[it.Rel] = syncPair{stampOfEntry(it.Left), stampOfEntry(it.Right)}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for i, s := range p.list {
		if s.left == left && s.right == right {
			p.list = append(p.list[:i], p.list[i+1:]...)
			break
		}
	}
	p.list = append(p.list, snap)
	if len(p.list) > syncPlansKept {
		p.list = p.list[len(p.list)-syncPlansKept:]
	}
}

func (p *syncPlans) find(left, right string) *syncSnapshot {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, s := range p.list {
		if s.left == left && s.right == right {
			return s
		}
	}
	return nil
}

// syncStale re-stats both sides of the pair for step s and reports why the
// step must not run ("" = fine to run). snap may be nil (plan unknown).
func syncStale(snap *syncSnapshot, left, right string, s syncStep) string {
	curL, curR := stampNow(left, s.Rel), stampNow(right, s.Rel)
	dstIsRight := s.Op == syncCopyRight || s.Op == syncDeleteRight
	curDst, curSrc := curL, curR
	if dstIsRight {
		curDst, curSrc = curR, curL
	}
	var planned syncPair
	known := false
	if snap != nil {
		planned, known = snap.pairs[path.Clean(s.Rel)]
	}
	if known {
		plannedDst := planned.left
		if dstIsRight {
			plannedDst = planned.right
		}
		if !plannedDst.same(curDst) {
			return "changed since the plan was made"
		}
		return ""
	}
	// No plan on record for this pair: stay on the safe side. A newer
	// destination is never overwritten.
	if (s.Op == syncCopyRight || s.Op == syncCopyLeft) && curDst.Exists && curSrc.Exists && !curDst.IsDir && !curSrc.IsDir {
		dt := time.Duration(curDst.Mtime-curSrc.Mtime) * time.Millisecond
		if dt > cmpTolerance {
			return "the destination is newer and no plan is on record"
		}
	}
	return ""
}
