package mind

// Purge on Off (B3-09, G1-09): forget what Strom derived from the content of
// the files of a folder. The orchestrator connects the privacy change to
// PurgeDerived; Start runs an idempotent sweep for folders that are Off but
// still have derived data (a crash, an older version).

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// PurgeDerived removes, for every file inside root (a folder or a single
// file), everything Strom derived from its content: summary, language and
// document type, tokens, vectors, the file and folder nodes themselves (names
// and locations are forgotten too),
// the extracted passages (store, BM25 index and the stored text), model-
// extracted entity links, similarity links, and the entities that only those
// links kept alive; the copies of those files and their facts in context
// packs; their paths in events.log and the recent-changes list. The result
// is saved before it returns (a restart does not bring anything back) and
// nothing from root is written to events.log afterwards while it is Off.
// It returns the number of files that were purged (file nodes and indexed
// files). It is idempotent.
func (m *Mind) PurgeDerived(root string) (files int) {
	root = filepath.Clean(root)
	if !filepath.IsAbs(root) {
		return 0
	}
	match := func(p string) bool { return within(p, root) }
	al := m.pathAliases() // before any lock is taken
	aliases := func() [][2]string { return al }
	set := m.purgeMatching(match, func(p string) bool {
		// a passage stored under a link whose target is inside root
		if within(p, root) {
			return true
		}
		return within(m.realPathWith(p, aliases), root) || within(resolveExistingPath(p), root)
	})
	m.purgeEventsLog(match)
	m.purgePacks(match)
	if err := m.passages().save(true); err != nil {
		logf("mind: purge: passages: %v", err)
	}
	if err := m.Save(); err != nil {
		logf("mind: purge: save: %v", err)
	}
	m.emitIndex()
	return set
}

// purgeMatching clears the graph data of file nodes whose path satisfies
// node and the passage data of paths that satisfy pass. Returns the number of
// distinct files touched.
func (m *Mind) purgeMatching(node func(string) bool, pass func(string) bool) int {
	touched := map[string]bool{}

	m.mu.Lock()
	var entities []string
	ids := make([]string, 0)
	for id, n := range m.g.Nodes {
		if n.Kind == KindFile && node(n.Path) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	// Off forgets the names too (owner decision, 2026-11-28): the file and
	// folder nodes go, with every link they had. Off means invisible to Strom
	// Mind; Folders still lists the files like any others.
	for id, n := range m.g.Nodes {
		if n.Kind == KindFolder && node(n.Path) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		n := m.g.Nodes[id]
		if n == nil {
			continue
		}
		if n.Kind == KindFile {
			touched[n.Path] = true
		}
		for _, e := range m.g.edgesOf(id) {
			if o := m.g.Nodes[e.Other(id)]; o != nil && o.Kind == KindEntity {
				entities = append(entities, o.ID)
			}
		}
		m.unindexTokensLocked(id)
		if _, ok := m.vecs[id]; ok {
			delete(m.vecs, id)
			m.vecDirty = true
		}
		m.g.remove(id)
		m.dirty = true
	}
	// entities that only those files kept alive disappear, whatever found them
	sort.Strings(entities)
	for i, eid := range entities {
		if i > 0 && entities[i-1] == eid {
			continue
		}
		e := m.g.Nodes[eid]
		if e == nil || e.Kind != KindEntity || e.Confirmed || e.Pinned {
			continue
		}
		if len(m.g.edgesOf(eid)) == 0 {
			m.g.remove(eid)
			m.dirty = true
		}
	}
	// proposals about those files carry their names in titles and targets
	gone := map[string]bool{}
	for _, id := range ids {
		gone[id] = true
	}
	keptProps := m.props[:0:0]
	for _, pr := range m.props {
		drop := false
		for _, t := range pr.Targets {
			if gone[t] || (filepath.IsAbs(t) && node(filepath.Clean(t))) {
				drop = true
				break
			}
		}
		if drop {
			m.dirty = true
			continue
		}
		keptProps = append(keptProps, pr)
	}
	m.props = keptProps
	// recent changes of those files
	kept := m.changes[:0:0]
	for _, c := range m.changes {
		if node(c.Path) || (c.From != "" && node(c.From)) {
			continue
		}
		kept = append(kept, c)
	}
	m.changes = kept
	m.mu.Unlock()

	ps := m.passages()
	ps.mu.Lock()
	ps.ensureLocked() // an index not used yet this run holds the files too
	var paths []string
	for p := range ps.files {
		paths = append(paths, p)
	}
	for p := range ps.failed {
		paths = append(paths, p)
	}
	for p := range ps.unread {
		paths = append(paths, p)
	}
	for r := range ps.extra {
		if node(r) {
			delete(ps.extra, r)
			ps.dirty = true
		}
	}
	sort.Strings(paths)
	for i, p := range paths {
		if i > 0 && paths[i-1] == p {
			continue
		}
		if !pass(p) {
			continue
		}
		if _, ok := ps.files[p]; ok {
			touched[p] = true
		}
		ps.dropLocked(p)
		delete(ps.failed, p)
		delete(ps.unread, p)
		delete(ps.force, p)
		ps.dirty = true
	}
	if ps.readOnly { // a newer Strom's index: Off and Forget still delete its data
		for _, p := range ps.purgeNewerLocked(pass) {
			touched[p] = true
		}
	}
	ps.mu.Unlock()
	return len(touched)
}

// purgeEventsLog rewrites events.log (and its rotated copy) without the
// lines of the matching paths.
func (m *Mind) purgeEventsLog(match func(string) bool) {
	l := m.evlog
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f != nil {
		l.f.Close()
		l.f = nil
	}
	for _, path := range []string{l.path, l.path + ".1"} {
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var out bytes.Buffer
		changed := false
		sc := bufio.NewScanner(bytes.NewReader(b))
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			var c Change
			if json.Unmarshal(sc.Bytes(), &c) == nil && (match(c.Path) || (c.From != "" && match(c.From))) {
				changed = true
				continue
			}
			out.Write(sc.Bytes())
			out.WriteByte('\n')
		}
		if !changed {
			continue
		}
		if err := writeFileAtomic(path, out.Bytes(), 0o600); err != nil {
			logf("mind: purge: events.log: %v", err)
		}
	}
	if fi, err := os.Stat(l.path); err == nil {
		l.size = fi.Size()
	} else {
		l.size = 0
	}
}

// purgePacks deletes the copies of matching files from context packs and
// removes their facts (summary, entities, why) from context.json and
// CONTEXT.md.
func (m *Mind) purgePacks(match func(string) bool) {
	base := m.GetSettings().PackDir
	des, err := os.ReadDir(base)
	if err != nil {
		return
	}
	for _, de := range des {
		if !de.IsDir() {
			continue
		}
		dir := filepath.Join(base, de.Name())
		b, err := os.ReadFile(filepath.Join(dir, "context.json"))
		if err != nil {
			continue
		}
		var pj PackJSON
		if json.Unmarshal(b, &pj) != nil || pj.Format != "strom-context-pack/1" {
			continue
		}
		changed := false
		for i := range pj.Files {
			f := &pj.Files[i]
			if !match(f.Path) {
				continue
			}
			if f.PackPath != "" {
				cp := filepath.Join(dir, filepath.FromSlash(f.PackPath))
				if strings.HasPrefix(cp, filepath.Join(dir, "files")+string(filepath.Separator)) {
					os.Remove(cp)
				}
				f.PackPath = ""
				changed = true
			}
			if f.Summary != "" || f.Doctype != "" || len(f.Entities) > 0 || f.Why != "" {
				f.Summary, f.Doctype, f.Entities, f.Why = "", "", []EntityRef{}, ""
				changed = true
			}
		}
		if !changed {
			continue
		}
		created, _ := time.Parse(time.RFC3339, pj.Created)
		nb, _ := json.MarshalIndent(pj, "", "  ")
		md := renderContextMD(pj, created, m.opts.Home)
		for name, data := range map[string][]byte{"context.json": append(nb, '\n'), "CONTEXT.md": []byte(md)} {
			if err := writeFileAtomic(filepath.Join(dir, name), data, 0o444); err != nil {
				logf("mind: purge: pack %s: %v", de.Name(), err)
			}
		}
	}
}

// sweepOffDerived is the start-up sweep: files that are Off (judged on the
// real path) but still carry derived data are purged. Idempotent; cheap when
// there is nothing to do.
func (m *Mind) sweepOffDerived() {
	offNode := func(p string) bool {
		ai, _, _ := m.allowedReal(p)
		return !ai
	}
	m.mu.RLock()
	var cands []string
	for id, n := range m.g.Nodes {
		if n.Kind != KindFile {
			continue
		}
		_, hasVec := m.vecs[id]
		derived := n.Summary != "" || n.Lang != "" || n.Doctype != "" || hasVec
		if !derived {
			for _, e := range m.g.edgesOf(id, EdgeAbout) {
				if e.Source == SrcLLM {
					derived = true
					break
				}
			}
		}
		if derived {
			cands = append(cands, n.Path)
		}
	}
	m.mu.RUnlock()
	off := map[string]bool{}
	for _, p := range cands {
		if offNode(p) {
			off[p] = true
		}
	}
	ps := m.passages()
	ps.mu.RLock()
	indexed := sortedKeys(ps.files)
	ps.mu.RUnlock()
	for _, p := range indexed { // no lock held: the link check reads the passage store too
		if !off[p] && offNode(p) {
			off[p] = true
		}
	}
	if len(off) == 0 {
		return
	}
	n := m.purgeMatching(func(p string) bool { return off[p] }, func(p string) bool { return off[p] })
	if n > 0 {
		logf("mind: purged derived data of %d files in folders set to Off", n)
	}
	m.passages().save(true)
	m.Save()
}
