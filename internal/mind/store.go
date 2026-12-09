package mind

// Persistence (§19.1): ConfigDir/mind/
//   graph.json.gz  snapshot (nodes, edges, proposals, learning), atomic write
//   events.log     append-only JSONL of observations, rotated at 20 MB (→ events.log.1)
//   vectors.bin    embeddings keyed by file id; model id + dims per record
//   roots.json     scope settings (GET/POST /api/mind/roots)

import (
	"bufio"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"

	"strom/internal/store"
)

var logger = log.New(io.Discard, "", 0)

// SetLogger sets the package logger.
func SetLogger(l *log.Logger) {
	if l != nil {
		logger = l
	}
}

func logf(format string, args ...any) { logger.Printf(format, args...) }

func sprintf(format string, args ...any) string { return fmt.Sprintf(format, args...) }

const snapshotVersion = 1

type snapshot struct {
	Version     int              `json:"version"`
	Saved       int64            `json:"saved"`
	Nodes       []*Node          `json:"nodes"`
	Edges       []*Edge          `json:"edges"`
	Proposals   []*Proposal      `json:"proposals"`
	Stats       map[string]*Stat `json:"stats"`
	Rejected    map[string]int64 `json:"rejected"`
	Never       map[string]bool  `json:"never"`
	NextProp    int              `json:"nextProp"`
	NextCluster int              `json:"nextCluster"`
	LastDecay   int64            `json:"lastDecay"`
	LastCluster int64            `json:"lastCluster"`
	LastScan    int64            `json:"lastScan"`
	LastPropose int64            `json:"lastPropose"`
	// Retry: files waiting for another model attempt (WP G; absent in
	// snapshots written before 1.2.0, which load unchanged).
	Retry map[string]retryEntry `json:"retry,omitempty"`
	// LocSplit: clusters made before groups were kept apart by location
	// have been split (locality.go; absent in older snapshots).
	LocSplit bool `json:"locSplit,omitempty"`
}

// writeFileAtomic and writeStreamAtomic write durably (temp file, fsync,
// rename, folder fsync: store.WriteAtomic).
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	if beforeWrite != nil {
		beforeWrite(path)
	}
	return store.WriteAtomic(path, data, perm)
}

func writeStreamAtomic(path string, perm os.FileMode, fn func(w io.Writer) error) error {
	if beforeWrite != nil {
		beforeWrite(path)
	}
	return store.WriteStreamAtomic(path, perm, fn)
}

// beforeWrite lets tests hold a save between its snapshot and its write.
var beforeWrite func(path string)

// Save writes the snapshot (and vectors when changed) if dirty.
func (m *Mind) Save() error {
	// One save at a time, from the snapshot to the last rename: the saver, a
	// purge, Forget and Close all save, and of two overlapping saves the
	// later rename wins. An older snapshot renamed over a purge's would put
	// the purged data back on disk with dirty already cleared.
	m.saveMu.Lock()
	defer m.saveMu.Unlock()
	if m.storeClosed {
		return nil
	}
	if err := m.saveLearn(); err != nil {
		logf("mind: learn: %v", err)
	}
	m.mu.Lock()
	if !m.dirty && !m.vecDirty {
		m.mu.Unlock()
		return nil
	}
	if store.ReadOnly(filepath.Join(m.dir, "graph.json.gz")) {
		m.mu.Unlock()
		return nil // written by a newer Strom: left as it is (AD-3)
	}
	snap := snapshot{Version: snapshotVersion, Saved: m.nowMs(), Stats: map[string]*Stat{}, Rejected: map[string]int64{},
		Never: map[string]bool{}, NextProp: m.nextProp, NextCluster: m.nextClus, LastDecay: m.lastDecay,
		LastCluster: m.lastCluster, LastScan: m.lastScan, LastPropose: m.lastPropose, LocSplit: m.locSplit}
	for _, id := range sortedKeys(m.g.Nodes) {
		n := cloneNode(m.g.Nodes[id])
		snap.Nodes = append(snap.Nodes, &n)
	}
	for _, k := range sortedKeys(m.g.Edges) {
		e := *m.g.Edges[k]
		e.Evidence = append([]Evidence(nil), e.Evidence...)
		snap.Edges = append(snap.Edges, &e)
	}
	for _, p := range m.props {
		c := cloneProposal(p)
		snap.Proposals = append(snap.Proposals, &c)
	}
	for k, v := range m.stats {
		c := *v
		snap.Stats[k] = &c
	}
	for k, v := range m.rejected {
		snap.Rejected[k] = v
	}
	for k, v := range m.never {
		snap.Never[k] = v
	}
	if len(m.rob.retry) > 0 {
		snap.Retry = make(map[string]retryEntry, len(m.rob.retry))
		for k, v := range m.rob.retry {
			snap.Retry[k] = v
		}
	}
	var vecs map[string]Vec
	if m.vecDirty {
		vecs = make(map[string]Vec, len(m.vecs))
		for k, v := range m.vecs {
			vecs[k] = v // vectors are immutable once stored
		}
	}
	m.dirty, m.vecDirty = false, false
	m.mu.Unlock()

	err := writeStreamAtomic(filepath.Join(m.dir, "graph.json.gz"), 0o600, func(w io.Writer) error {
		zw := gzip.NewWriter(w)
		enc := json.NewEncoder(zw)
		if err := enc.Encode(&snap); err != nil {
			return err
		}
		return zw.Close()
	})
	if err == nil && vecs != nil {
		err = writeVectors(filepath.Join(m.dir, "vectors.bin"), vecs)
	}
	m.excludeDerived() // the files were replaced: their Time Machine exclusion is set again
	gpath := filepath.Join(m.dir, "graph.json.gz")
	if err != nil {
		m.mu.Lock()
		m.dirty = true
		if vecs != nil {
			m.vecDirty = true
		}
		m.mu.Unlock()
		reportWriteFailed(gpath, "Strom Mind index", err)
	} else {
		clearWriteFailed(gpath)
		dropCopyIf(gpath, func() bool {
			f, e := os.Open(gpath)
			if e != nil {
				return false
			}
			defer f.Close()
			zr, e := gzip.NewReader(f)
			if e != nil {
				return false
			}
			var back struct {
				Version int `json:"version"`
			}
			return json.NewDecoder(zr).Decode(&back) == nil && back.Version == snapshotVersion
		})
	}
	return err
}

func (m *Mind) load() error {
	f, err := os.Open(filepath.Join(m.dir, "graph.json.gz"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	var snap snapshot
	gpath := filepath.Join(m.dir, "graph.json.gz")
	if err := json.NewDecoder(zr).Decode(&snap); err != nil {
		// AD-3: move the damaged index aside (the newest three are kept); it
		// is rebuilt from the folders
		f.Close()
		c, _ := store.Quarantine(gpath)
		store.Report(gpath, "Strom Mind index", false, store.Issue{Kind: store.KindReset, Quarantined: filepath.Base(c),
			Message: "The Strom Mind index was damaged; it is being rebuilt from your folders. The damaged file was kept as " + filepath.Base(c) + "."})
		return fmt.Errorf("%w (moved aside as %s)", err, c)
	}
	if snap.Version > snapshotVersion {
		// AD-3: never overwrite an index written by a newer Strom
		store.Report(gpath, "Strom Mind index", true, store.Issue{Kind: store.KindNewer, Version: snap.Version,
			Message: fmt.Sprintf("The Strom Mind index was saved by a newer version of Strom (format %d). It is left as it is and nothing new is saved.", snap.Version)})
		c, _ := keepCopy(gpath, fmt.Sprintf("v%d", snap.Version))
		return fmt.Errorf("snapshot version %d is newer than supported (copy kept at %s)", snap.Version, c)
	}
	if snap.Version < snapshotVersion {
		from := snap.Version
		c, cerr := keepCopy(gpath, fmt.Sprintf("v%d", from))
		if cerr != nil {
			return fmt.Errorf("cannot keep a copy of the snapshot: %w", cerr)
		}
		if merr := migrateSnapshot(&snap); merr != nil {
			return fmt.Errorf("%w (copy kept at %s)", merr, c)
		}
		copyPending(gpath, c)
		logf("mind: snapshot converted from format %d to %d (copy at %s until the new one is proven)", from, snapshotVersion, c)
	}
	g := newGraph()
	for _, n := range snap.Nodes {
		if n != nil && n.ID != "" {
			g.Nodes[n.ID] = n
		}
	}
	for _, e := range snap.Edges {
		if e != nil {
			g.Edges[edgeKey(e.Kind, e.From, e.To)] = e
		}
	}
	g.reindex()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.g = g
	for _, p := range snap.Proposals {
		if p != nil {
			m.props = append(m.props, p)
		}
	}
	if snap.Stats != nil {
		m.stats = snap.Stats
	}
	if snap.Rejected != nil {
		m.rejected = snap.Rejected
	}
	if snap.Never != nil {
		m.never = snap.Never
	}
	for id, e := range snap.Retry {
		if n := g.Nodes[id]; n != nil && n.Kind == KindFile {
			m.rob.retry[id] = e
		}
	}
	m.pruneStoresLocked() // caps and expiry (WP G, g_caps.go)
	m.nextProp, m.nextClus = snap.NextProp, snap.NextCluster
	m.locSplit = snap.LocSplit
	if m.pruneUndoLocked() {
		m.dirty = true
	}
	m.lastDecay, m.lastCluster, m.lastScan, m.lastPropose = snap.LastDecay, snap.LastCluster, snap.LastScan, snap.LastPropose
	if vecs, err := readVectors(filepath.Join(m.dir, "vectors.bin")); err == nil {
		for id, v := range vecs {
			if n := g.Nodes[id]; n != nil && n.Kind == KindFile {
				m.vecs[id] = v
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		logf("mind: vectors: %v", err)
	}
	for _, n := range g.Nodes {
		if n.Kind == KindFile {
			m.indexTokensLocked(n)
		}
	}
	return nil
}

// ------------------------------------------------------------- vectors.bin
//
// "SMV1" | u32 count | count × record
// record: u16 len id | id | u16 len model | model | u32 dims | u8 enc |
//   enc 0 (dense):  dims × f32 (little endian)
//   enc 1 (sparse): u32 nnz | nnz × (u32 index, f32 value)

const vecMagic = "SMV1"

func writeVectors(path string, vecs map[string]Vec) error {
	return writeStreamAtomic(path, 0o600, func(w io.Writer) error {
		if _, err := io.WriteString(w, vecMagic); err != nil {
			return err
		}
		le := binary.LittleEndian
		var buf [8]byte
		le.PutUint32(buf[:4], uint32(len(vecs)))
		if _, err := w.Write(buf[:4]); err != nil {
			return err
		}
		for _, id := range sortedKeys(vecs) {
			v := vecs[id]
			hdr := make([]byte, 0, 16+len(id)+len(v.Model))
			hdr = le.AppendUint16(hdr, uint16(len(id)))
			hdr = append(hdr, id...)
			hdr = le.AppendUint16(hdr, uint16(len(v.Model)))
			hdr = append(hdr, v.Model...)
			hdr = le.AppendUint32(hdr, uint32(len(v.V)))
			nnz := 0
			for _, x := range v.V {
				if x != 0 {
					nnz++
				}
			}
			body := hdr
			if nnz*2 < len(v.V) {
				body = append(body, 1)
				body = le.AppendUint32(body, uint32(nnz))
				for i, x := range v.V {
					if x != 0 {
						body = le.AppendUint32(body, uint32(i))
						body = le.AppendUint32(body, math.Float32bits(x))
					}
				}
			} else {
				body = append(body, 0)
				for _, x := range v.V {
					body = le.AppendUint32(body, math.Float32bits(x))
				}
			}
			if _, err := w.Write(body); err != nil {
				return err
			}
		}
		return nil
	})
}

func readVectors(path string) (map[string]Vec, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<16)
	le := binary.LittleEndian
	magic := make([]byte, 4)
	if _, err := io.ReadFull(r, magic); err != nil || string(magic) != vecMagic {
		return nil, errors.New("bad vectors file")
	}
	var b4 [4]byte
	var b2 [2]byte
	if _, err := io.ReadFull(r, b4[:]); err != nil {
		return nil, err
	}
	count := le.Uint32(b4[:])
	out := make(map[string]Vec, min(count, 1<<20))
	readStr := func() (string, error) {
		if _, err := io.ReadFull(r, b2[:]); err != nil {
			return "", err
		}
		s := make([]byte, le.Uint16(b2[:]))
		_, err := io.ReadFull(r, s)
		return string(s), err
	}
	for i := uint32(0); i < count; i++ {
		id, err := readStr()
		if err != nil {
			return nil, err
		}
		model, err := readStr()
		if err != nil {
			return nil, err
		}
		if _, err := io.ReadFull(r, b4[:]); err != nil {
			return nil, err
		}
		dims := le.Uint32(b4[:])
		if dims > 65536 {
			return nil, errors.New("bad vector dims")
		}
		enc, err := r.ReadByte()
		if err != nil {
			return nil, err
		}
		v := make([]float32, dims)
		switch enc {
		case 0:
			for j := range v {
				if _, err := io.ReadFull(r, b4[:]); err != nil {
					return nil, err
				}
				v[j] = math.Float32frombits(le.Uint32(b4[:]))
			}
		case 1:
			if _, err := io.ReadFull(r, b4[:]); err != nil {
				return nil, err
			}
			nnz := le.Uint32(b4[:])
			if nnz > dims {
				return nil, errors.New("bad sparse vector")
			}
			for j := uint32(0); j < nnz; j++ {
				if _, err := io.ReadFull(r, b4[:]); err != nil {
					return nil, err
				}
				idx := le.Uint32(b4[:])
				if _, err := io.ReadFull(r, b4[:]); err != nil {
					return nil, err
				}
				if idx < dims {
					v[idx] = math.Float32frombits(le.Uint32(b4[:]))
				}
			}
		default:
			return nil, errors.New("bad vector encoding")
		}
		out[id] = Vec{Model: model, V: v}
	}
	return out, nil
}

// ------------------------------------------------------------- events.log

const eventLogMax = 20 << 20

type eventLog struct {
	mu   sync.Mutex
	path string
	max  int64
	f    *os.File
	size int64
}

func (l *eventLog) append(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	b = append(b, '\n')
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		f, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return
		}
		fi, _ := f.Stat()
		if fi != nil {
			l.size = fi.Size()
		}
		l.f = f
		excludeFromBackup(l.path)
	}
	if l.size+int64(len(b)) > l.max {
		l.f.Close()
		l.f = nil
		os.Rename(l.path, l.path+".1")
		f, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			return
		}
		l.f, l.size = f, 0
		excludeFromBackup(l.path)
	}
	n, _ := l.f.Write(b)
	l.size += int64(n)
}

func (l *eventLog) close() {
	l.mu.Lock()
	if l.f != nil {
		l.f.Close()
		l.f = nil
	}
	l.mu.Unlock()
}

// saverLoop writes a snapshot at most every 30 s while dirty.
func (m *Mind) saverLoop() {
	defer m.wg.Done()
	t := time.NewTicker(saveInterval)
	defer t.Stop()
	for {
		select {
		case <-m.stop:
			m.evlog.close()
			return
		case <-t.C:
			if err := m.Save(); err != nil {
				logf("mind: save: %v", err)
			}
		}
	}
}

var saveInterval = 30 * time.Second
