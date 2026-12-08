package mind

// Building the passage word index (BM25) in the background (1.3.0, M3).
//
// The word index is built again from the stored passage files when the
// index on disk has none that fits its files: after the conversion from
// format 1 (passageIndex1to2 drops the old one), after a crash during such
// a build, or when it lists other files than the index. The build reads
// every passage file and runs the word forms over every passage: tens of
// seconds for a large index. It must not hold ps.mu meanwhile, or search
// by meaning, chat, Find Similar and the Off/Forget purge would wait for it.
//
// So ensureLocked starts it and returns at once with an empty live index
// (ps.bm). The builder works on a snapshot of the file list, without the
// lock, into its own index. Everything that changes the live index while
// it runs (a file indexed, dropped, purged) marks the path in
// bmBuild.touched. To finish, the builder takes the lock briefly, takes
// the touched paths and copies their current passages out of the live
// index, lets go of the lock, removes those paths from its own index and
// adds the copies (compacting when a path is gone, so no tombstone keeps
// the words of a purged file). It repeats until a turn finds nothing
// touched, and swaps its index in during that same short hold. A purge
// therefore never waits for the build and nothing of a purged file
// survives the swap. RebuildPassages("") or a reload abandons the build
// (ps.bmBuild no longer points to it).
//
// While the build runs, queries answer from the live index (only what was
// indexed since) and say so (WordIndexNote). Saves write the index without
// a word index (BM nil), so a crash or quit during the build leaves an
// index that is built again at the next start, and the copy of an older
// format is kept until a save after the build proved the new index (AD-3).

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"strom/internal/safego"
)

// bmBuild is a word index being built in the background.
type bmBuild struct {
	touched map[string]bool // paths whose passages changed in the live index since the snapshot (ps.mu)
	total   int
	done    atomic.Int64
	started time.Time
	stop    chan struct{} // closed by passageStore.close
	end     chan struct{} // closed when the builder returns
}

// bmBuildHook lets tests act between the builder's read pass and its
// catch-up (nil in production).
var bmBuildHook func(b *bmBuild)

// bmConsistentLocked reports whether the live word index fits the file
// list: every file with passages has its passages in it, and no other
// file has (a file whose text gave no passage is not in the word index).
func (ps *passageStore) bmConsistentLocked() bool {
	if ps.bm == nil || ps.bm.Post == nil || ps.bm.ByFile == nil {
		return false
	}
	n := 0
	for p, meta := range ps.files {
		if meta.N <= 0 {
			continue
		}
		if _, ok := ps.bm.ByFile[p]; !ok {
			return false
		}
		n++
	}
	return n == len(ps.bm.ByFile)
}

// startBM25BuildLocked starts building the word index from the stored
// passages in the background (ps.mu held for writing). The live index is
// empty until the build is swapped in.
func (ps *passageStore) startBM25BuildLocked() {
	ps.bm = NewBM25()
	type item struct{ path, key string }
	snap := make([]item, 0, len(ps.files))
	for _, p := range sortedKeys(ps.files) {
		snap = append(snap, item{p, ps.files[p].Key})
	}
	b := &bmBuild{touched: map[string]bool{}, total: len(snap), started: time.Now(), stop: make(chan struct{}), end: make(chan struct{})}
	ps.bmBuild = b // a build still running is abandoned: it sees ps.bmBuild changed at its next turn
	ps.dirty = true
	if c := olderIndexCopy(ps.indexPath()); c != "" {
		copyPending(ps.indexPath(), c) // left by a build cut short: dropped once this one is proven
	}
	logf("mind: passages: building the word index of %d files in the background", len(snap))
	safego.Go("mind.passages.wordindex", func() {
		defer close(b.end)
		x := NewBM25()
		var bad []string // stored passages that cannot be read: the file is read again
		for _, it := range snap {
			select {
			case <-b.stop:
				return
			default:
			}
			if !ps.buildCurrent(b) {
				return
			}
			var doc passageDoc
			if err := readGobGz(ps.docPath(it.key), &doc); err != nil || doc.Path != it.path {
				bad = append(bad, it.path)
			} else {
				x.Add(it.path, passageTexts(doc.Passages))
			}
			b.done.Add(1)
		}
		if bmBuildHook != nil {
			bmBuildHook(b)
		}
		ps.finishBM25Build(b, x, bad)
	})
}

// buildCurrent reports whether b is still the build in progress.
func (ps *passageStore) buildCurrent(b *bmBuild) bool {
	ps.mu.RLock()
	defer ps.mu.RUnlock()
	return ps.bmBuild == b
}

// finishBM25Build catches up with what changed during the build and swaps
// x in (see the file comment). Each hold of ps.mu is short: it copies only
// the touched files' passages out of the live index.
func (ps *passageStore) finishBM25Build(b *bmBuild, x *BM25, bad []string) {
	for {
		select {
		case <-b.stop:
			return
		default:
		}
		ps.mu.Lock()
		if ps.bmBuild != b {
			ps.mu.Unlock()
			return
		}
		for _, p := range bad {
			if meta := ps.files[p]; meta != nil && !b.touched[p] {
				// as the old rebuild did: forget the file, the reconcile reads it again
				delete(ps.files, p)
				delete(ps.vecs, p)
				ps.dirty = true
			}
		}
		bad = nil
		if len(b.touched) == 0 {
			ps.bm = x
			ps.bmBuild = nil
			ps.dirty = true
			ps.mu.Unlock()
			logf("mind: passages: word index built (%d files, %d passages) in %s", len(x.ByFile), x.LiveN, time.Since(b.started).Round(time.Millisecond))
			return
		}
		touched := b.touched
		b.touched = map[string]bool{}
		part := NewBM25()
		part.absorb(ps.bm, touched)
		ps.mu.Unlock()
		gone := false
		for p := range touched {
			x.Remove(p)
			if _, ok := part.ByFile[p]; !ok {
				gone = true
			}
		}
		x.absorb(part, nil)
		if gone && len(x.Docs) > x.LiveN {
			x.compact() // no tombstone may keep the words of a dropped or purged file
		}
	}
}

// markTouchedLocked records that path's passages changed in the live index
// while a word index is built (ps.mu held for writing).
func (ps *passageStore) markTouchedLocked(path string) {
	if ps.bmBuild != nil {
		ps.bmBuild.touched[path] = true
	}
}

// cancelBuildLocked abandons a build in progress (ps.mu held for writing):
// the live index was replaced as a whole.
func (ps *passageStore) cancelBuildLocked() {
	ps.bmBuild = nil
}

// waitWordIndex waits until no word index is being built, or d passed.
// Returns true when none is being built.
func (ps *passageStore) waitWordIndex(d time.Duration) bool {
	deadline := time.Now().Add(d)
	for {
		ps.mu.RLock()
		b := ps.bmBuild
		ps.mu.RUnlock()
		if b == nil {
			return true
		}
		left := time.Until(deadline)
		if left <= 0 {
			return false
		}
		select {
		case <-b.end:
		case <-time.After(min(left, 20*time.Millisecond)):
		}
	}
}

// stopBuild stops a build in progress and waits for its goroutine (Close).
func (ps *passageStore) stopBuild() {
	ps.mu.Lock()
	b := ps.bmBuild
	ps.mu.Unlock()
	if b == nil {
		return
	}
	select {
	case <-b.stop:
	default:
		close(b.stop)
	}
	<-b.end
}

// WordIndexStatus describes a word index being built.
type WordIndexStatus struct {
	Building bool  `json:"building"`
	Done     int   `json:"done"`  // files read so far
	Total    int   `json:"total"` // files to read
	Since    int64 `json:"since,omitempty"`
}

// wordIndexStatus reports the build without starting the store.
func (ps *passageStore) wordIndexStatus() WordIndexStatus {
	ps.mu.RLock()
	b := ps.bmBuild
	ps.mu.RUnlock()
	if b == nil {
		return WordIndexStatus{}
	}
	return WordIndexStatus{Building: true, Done: int(b.done.Load()), Total: b.total, Since: b.started.UnixMilli()}
}

// WordIndexStatus reports whether the passage word index is being built.
func (m *Mind) WordIndexStatus() WordIndexStatus { return m.ps.wordIndexStatus() }

// WordIndexNote is the note added to search by meaning, Find Similar and
// chat answers while the word index is built ("" when it is not).
func (m *Mind) WordIndexNote() string {
	st := m.ps.wordIndexStatus()
	if !st.Building {
		return ""
	}
	pct := 0
	if st.Total > 0 {
		pct = st.Done * 100 / st.Total
	}
	return "Strom is rebuilding its word index (" + strconv.Itoa(pct) + " %): matches in the text of documents may be missing for a moment."
}

// absorb copies the live passages of the given files (nil = all) from src
// into x, which must not hold them, without reading their words again.
func (x *BM25) absorb(src *BM25, files map[string]bool) {
	remap := map[int32]int32{}
	var names []string
	for f := range src.ByFile {
		if files == nil || files[f] {
			names = append(names, f)
		}
	}
	if len(names) == 0 {
		return
	}
	sort.Strings(names)
	for _, f := range names {
		var ids []int32
		for _, id := range src.ByFile[f] {
			d := src.Docs[id]
			if !d.Live {
				continue
			}
			nid := int32(len(x.Docs))
			x.Docs = append(x.Docs, d)
			remap[id] = nid
			x.LiveN++
			x.TotalLen += int64(d.Len)
			ids = append(ids, nid)
		}
		if len(ids) > 0 {
			x.ByFile[f] = ids
		}
	}
	add := map[string][]BM25Post{}
	for t, ps := range src.Post {
		for _, p := range ps {
			if nid, ok := remap[p.Doc]; ok {
				add[t] = append(add[t], BM25Post{Doc: nid, TF: p.TF})
			}
		}
	}
	for t, ps := range add {
		sort.Slice(ps, func(i, j int) bool { return ps[i].Doc < ps[j].Doc })
		x.Post[t] = append(x.Post[t], ps...)
	}
}

// olderIndexCopy returns the copy of an older format kept beside the index
// (index.gob.gz.v<n>, n < passageStoreVersion), "" if none.
func olderIndexCopy(live string) string {
	des, err := os.ReadDir(filepath.Dir(live))
	if err != nil {
		return ""
	}
	pre := filepath.Base(live) + ".v"
	for _, de := range des {
		tag, ok := strings.CutPrefix(de.Name(), pre)
		if !ok {
			continue
		}
		if n, err := strconv.Atoi(tag); err == nil && n < passageStoreVersion {
			return filepath.Join(filepath.Dir(live), de.Name())
		}
	}
	return ""
}
