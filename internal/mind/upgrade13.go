package mind

// The first start after the upgrade to 1.3.0 (M2).
//
// Lexical vectors changed format (lexical:v1 → v2, word forms, E4), and
// local connections (mail, calendar, contact and transcript files) are new.
// Reading every file again for that, as 1.3.0's first snapshot did, is a
// full re-index of a large home. Instead the upgrade works in the
// background, after the start, in three steps:
//
//  1. Recompute: the v2 vector of a file is computed again from what is
//     stored, without reading the file: its name and folder (the graph),
//     and the start of its text from its stored passages (the joined
//     passages, overlaps removed, as the inference worker would have read
//     them; whitespace folded). A file whose text Strom does not read for
//     vectors (Extractable false: images, archives, most of a home) or that
//     is empty has a vector of name and folder only, exactly as before.
//     Its similarity edges are kept: they were made from the same text, and
//     comparing every file again (similarLocked) is what made the old way
//     slow (measured: 50 000 files, ~2 min of work and lock holds up to
//     0.7 s); they are made again when the file changes. Batches of
//     upgradeBatch files, gated by the load policy at PriorityBacklog.
//  2. Read again, at the lowest priority (PriorityMaintenance, which the
//     load policy runs only on power and when the Mac is idle, never on
//     battery), one file at a time, only while the inference queue is
//     empty, with upgradeReadGap between two files: files whose text is
//     needed but not stored (no passages, or passages of another version of
//     the file), and, once, the connection files (.eml .msg .ics .vcf .vtt
//     of a kind that is on) that were never read as connections. The
//     latter is independent of the vector model, so it runs in both builds.
//  3. Links of files saved from a mail (their "where from") to the sender
//     and thread are made again from the graph once the mails are read.
//
// connections done is recorded in upgrade.json, so the connection files
// are queued once; vectors are found by their model id at every start (a
// quit in the middle resumes where it stopped). Until a file is converted
// it keeps its vector and its edges and is not compared with v2 vectors.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Pacing of the upgrade (tests shorten them).
var (
	upgradeDelay    = 5 * time.Second // after Start, before the upgrade begins
	upgradeBatch    = 64              // files per recompute batch (one hold of m.mu)
	upgradeReadGap  = 2 * time.Second // between two files read again
	upgradeIdlePoll = 2 * time.Second // while the inference queue has work
)

const upgradeFile = "upgrade.json"

// upgradeRecord is upgrade.json.
type upgradeRecord struct {
	V           int  `json:"v"`
	Connections bool `json:"connections"` // the connection files were read once as connections
}

// UpgradeStatus is the progress of the upgrade (Health).
type UpgradeStatus struct {
	Running     bool  `json:"running"`
	Recompute   int   `json:"recompute"`   // vectors of an earlier format to convert
	Recomputed  int   `json:"recomputed"`  // converted from what is stored, no file read
	ToRead      int   `json:"toRead"`      // files that must be read again
	Read        int   `json:"read"`        // of them, read so far
	Connections int   `json:"connections"` // of ToRead: connection files read once
	Started     int64 `json:"started,omitempty"`
	Finished    int64 `json:"finished,omitempty"`
}

type upgradeState struct {
	mu sync.Mutex
	st UpgradeStatus
}

func (m *Mind) upgradeUpdate(fn func(st *UpgradeStatus)) {
	m.upg.mu.Lock()
	fn(&m.upg.st)
	m.upg.mu.Unlock()
}

// UpgradeStatus reports the progress of the upgrade.
func (m *Mind) UpgradeStatus() UpgradeStatus {
	m.upg.mu.Lock()
	defer m.upg.mu.Unlock()
	return m.upg.st
}

func (m *Mind) upgradeRecord() upgradeRecord {
	var rec upgradeRecord
	b, err := os.ReadFile(filepath.Join(m.dir, upgradeFile))
	if err != nil || json.Unmarshal(b, &rec) != nil || rec.V != 1 {
		return upgradeRecord{V: 1}
	}
	return rec
}

func (m *Mind) saveUpgradeRecord(rec upgradeRecord) {
	rec.V = 1
	b, _ := json.Marshal(rec)
	if err := os.MkdirAll(m.dir, 0o700); err != nil {
		return
	}
	if err := writeFileAtomic(filepath.Join(m.dir, upgradeFile), b, 0o600); err != nil {
		logf("mind: upgrade: %v", err)
	}
}

// upgradeLoop runs the upgrade once after the start (a background loop).
func (m *Mind) upgradeLoop() {
	defer m.wg.Done()
	if m.sleep(upgradeDelay) {
		return
	}
	m.runUpgrade(true)
}

// RunUpgradeNow runs the upgrade synchronously, ignoring the load policy
// and the pacing (tests, CLI). Returns the status at the end.
func (m *Mind) RunUpgradeNow() UpgradeStatus {
	m.runUpgrade(false)
	return m.UpgradeStatus()
}

// upgradePlan lists the work: files with vectors of an earlier format, and
// connection files never read as connections (when not done before).
func (m *Mind) upgradePlan(rec upgradeRecord) (lex, conns []string) {
	on := m.ConnKindsOn()
	m.mu.RLock()
	defer m.mu.RUnlock()
	for id, v := range m.vecs {
		if !lexicalOldIDs[v.Model] {
			continue
		}
		if n := m.g.Nodes[id]; n != nil && n.Kind == KindFile && n.Gone == 0 {
			lex = append(lex, id)
		}
	}
	if !rec.Connections {
		for _, n := range m.g.Nodes {
			if n.Kind == KindFile && n.Gone == 0 && n.Conn == nil && n.Size > 0 && on[n.Ext] {
				conns = append(conns, n.ID)
			}
		}
	}
	sort.Strings(lex)
	sort.Strings(conns)
	return lex, conns
}

func (m *Mind) runUpgrade(paced bool) {
	rec := m.upgradeRecord()
	lex, conns := m.upgradePlan(rec)
	if len(lex) == 0 && len(conns) == 0 {
		if !rec.Connections {
			rec.Connections = true
			m.saveUpgradeRecord(rec)
		}
		return
	}
	isConn := map[string]bool{}
	for _, id := range conns {
		isConn[id] = true
	}
	var recompute []string
	for _, id := range lex {
		if !isConn[id] { // a connection file is read anyway: its vector comes with it
			recompute = append(recompute, id)
		}
	}
	m.upgradeUpdate(func(st *UpgradeStatus) {
		*st = UpgradeStatus{Running: true, Recompute: len(recompute), ToRead: len(conns), Connections: len(conns), Started: m.nowMs()}
	})
	defer m.upgradeUpdate(func(st *UpgradeStatus) {
		st.Running = false
		if st.Read == st.ToRead && st.Recomputed == st.Recompute {
			st.Finished = m.nowMs()
		}
	})
	logf("mind: upgrade: %d vectors of an earlier format to convert, %d connection files to read", len(recompute), len(conns))

	// 1. recompute from what is stored
	var reread []string
	for i := 0; i < len(recompute); i += upgradeBatch {
		if paced && (m.waitPolicy(PriorityBacklog) || m.stopped()) {
			return
		}
		batch := recompute[i:min(len(recompute), i+upgradeBatch)]
		need, done := m.recomputeLexical(batch)
		reread = append(reread, need...)
		m.upgradeUpdate(func(st *UpgradeStatus) {
			st.Recomputed += done
			st.Recompute -= len(need) // these are read instead
			st.ToRead += len(need)
		})
	}
	if len(recompute) > 0 {
		logf("mind: upgrade: %d vectors converted without reading the files, %d files to read again", len(recompute)-len(reread), len(reread))
	}

	// 2. read again, lowest priority, one at a time
	reads := append(append([]string{}, conns...), reread...)
	for _, id := range reads {
		if paced {
			for m.q.len() > 0 {
				if m.sleep(upgradeIdlePoll) {
					return
				}
			}
			if m.waitPolicy(PriorityMaintenance) || m.stopped() {
				return
			}
		} else if m.stopped() {
			return
		}
		m.mu.RLock()
		n := m.g.Nodes[id]
		live := n != nil && n.Kind == KindFile && n.Gone == 0
		m.mu.RUnlock()
		if live {
			m.processFile(bg(), id)
			m.notifyPassageID(id, PriorityMaintenance)
		}
		m.upgradeUpdate(func(st *UpgradeStatus) { st.Read++ })
		if paced && m.sleep(upgradeReadGap) {
			return
		}
	}

	// 3. links of files saved from a mail, now that the mails are read
	if len(conns) > 0 {
		m.relinkWhereFroms()
	}
	if !rec.Connections {
		rec.Connections = true
		m.saveUpgradeRecord(rec)
	}
	logf("mind: upgrade: done")
}

// recomputeLexical converts the vectors of ids to the current lexical
// format from what is stored (no file is read). It returns the files whose
// text is needed but not stored (read again instead) and how many it
// converted.
func (m *Mind) recomputeLexical(ids []string) (reread []string, done int) {
	type item struct {
		id, path, name, ext string
		size, mtime         int64
	}
	var items []item
	m.mu.RLock()
	for _, id := range ids {
		n := m.g.Nodes[id]
		v, ok := m.vecs[id]
		if n == nil || n.Kind != KindFile || n.Gone != 0 || !ok || !lexicalOldIDs[v.Model] {
			continue
		}
		items = append(items, item{id, n.Path, n.Name, n.Ext, n.Size, n.Mtime})
	}
	m.mu.RUnlock()
	models := m.getModels()
	ps := m.passages()
	type result struct {
		item
		v []float32
	}
	var out []result
	for _, it := range items {
		if ai, _ := models.Allowed(it.path); !ai {
			continue // Off: the sweeps remove its vector
		}
		text := ""
		if it.size > 0 && Extractable(it.ext, richText) {
			ps.mu.RLock()
			meta := ps.files[it.path]
			var key string
			n := 0
			fresh := meta != nil && meta.Mtime == it.mtime && meta.Size == it.size
			if fresh {
				key, n = meta.Key, meta.N
			}
			ps.mu.RUnlock()
			if !fresh {
				reread = append(reread, it.id)
				continue
			}
			if n > 0 {
				var doc passageDoc
				if err := readGobGz(ps.docPath(key), &doc); err != nil || doc.Path != it.path {
					reread = append(reread, it.id)
					continue
				}
				text = passagePrefix(doc.Passages, vectorTextBytes)
			}
		}
		folder := filepath.Base(filepath.Dir(it.path))
		out = append(out, result{it, LexicalVector(embedInput(it.name, folder, text))})
	}
	if len(out) == 0 {
		return reread, 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range out {
		n := m.g.Nodes[r.id]
		v, ok := m.vecs[r.id]
		if n == nil || n.Gone != 0 || n.Path != r.path || n.Mtime != r.mtime || n.Size != r.size || !ok || !lexicalOldIDs[v.Model] {
			continue // changed meanwhile: the worker reads it as a changed file
		}
		m.vecs[r.id] = Vec{Model: LexicalModelID, V: r.v}
		done++
	}
	m.vecDirty = true
	m.dirty = true
	return reread, done
}

// vectorTextBytes is how much of a file's text a vector reads (embedInput
// keeps 4000 bytes; the raw text is taken a little longer because
// whitespace is folded below).
const vectorTextBytes = 8000

// passagePrefix rebuilds the start of a file's text from its passages
// (they overlap by ChunkOverlap; Offset is the place in the joined text),
// up to max bytes of it, with whitespace folded as the plain-text reader
// does (Metadata.Text).
func passagePrefix(pp []Passage, max int) string {
	var b strings.Builder
	cur := 0
	for _, p := range pp {
		if cur >= max {
			break
		}
		end := p.Offset + len(p.Text)
		if end <= cur {
			continue
		}
		if p.Offset >= cur {
			if b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(p.Text)
		} else {
			b.WriteString(p.Text[cur-p.Offset:])
		}
		cur = end
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// relinkWhereFroms links the files saved from a mail to the mail's sender
// and thread again (from the graph, no file read), in batches.
func (m *Mind) relinkWhereFroms() {
	if !m.ConnKindOn("eml") && !m.ConnKindOn("msg") {
		return
	}
	m.mu.RLock()
	paths := map[string]string{}
	for _, n := range m.g.Nodes {
		if n.Kind == KindFile && n.Gone == 0 && n.Conn == nil && len(n.WhereFroms) > 0 {
			paths[n.ID] = n.Path
		}
	}
	m.mu.RUnlock()
	models := m.getModels()
	var ids []string
	for id, p := range paths {
		if ai, _ := models.Allowed(p); ai { // outside m.mu, like processFile
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for i := 0; i < len(ids); i += 256 {
		m.mu.Lock()
		now := m.nowMs()
		for _, id := range ids[i:min(len(ids), i+256)] {
			if n := m.g.Nodes[id]; n != nil && n.Gone == 0 && n.Conn == nil && n.Path == paths[id] {
				m.connApplyLocked(n, nil, now)
			}
		}
		m.dirty = true
		m.mu.Unlock()
	}
}
