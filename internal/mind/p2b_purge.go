package mind

// Purge on Off (B3-09, G1-09): forget what Strom derived from the content of
// the files of a folder. The orchestrator connects the privacy change to
// PurgeDerived; Start runs an idempotent sweep for folders that are Off but
// still have derived data (a crash, an older version).

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"strom/internal/store"
)

// PurgeDerived removes, for every file inside root (a folder or a single
// file) that is Off now, everything Strom derived from its content: summary,
// language and document type, tokens, vectors, the file and folder nodes
// themselves (names and locations are forgotten too),
// the extracted passages (store, BM25 index and the stored text), model-
// extracted entity links, similarity links, and the entities that only those
// links kept alive; the copies of those files and their facts in context
// packs; proposals about them and what Strom learned from decisions and
// visits there (rejected suggestions, statistics, "never" folders, undo
// records, the folder learner's signals); their paths in events.log and the
// recent-changes list. The result
// is saved before it returns (a restart does not bring anything back) and
// nothing from root is written to events.log afterwards while it is Off.
// It returns the number of files that were purged (file nodes and indexed
// files). It is idempotent.
//
// The privacy hook calls it when root becomes Off. root may be spelled
// differently from the paths Strom stored (a link to the folder, another
// case on macOS, /tmp for /private/tmp): the level follows the real folder,
// so the purge does too. A folder inside root that keeps its own Local or
// Cloud level (the nearest explicit setting wins) is not Off and keeps
// everything, the owner's links and accepted proposals included.
//
// In the chat history, each conversation loses the first exchange that drew
// on those files and every exchange after it (a later answer may repeat it,
// since earlier exchanges are sent along as history); a conversation left
// empty is deleted.
func (m *Mind) PurgeDerived(root string) (files int) {
	return m.purgeDerived(root, true)
}

// purgeDerived is PurgeDerived; emit false sends no event (the start-up
// sweeps: Start may run while the caller holds the lock its event handler
// takes).
func (m *Mind) purgeDerived(root string, emit bool) (files int) {
	root = filepath.Clean(root)
	if !filepath.IsAbs(root) {
		return 0
	}
	sel := m.newPurgeSel(root, true) // before any lock is taken
	// the chat history first: purgeWith saves the graph last, so a crash
	// before that leaves the derived data the start-up sweep looks for, and
	// the sweep cuts the conversations again
	m.chatHist.dropFrom(sel.passage)
	return m.purgeWith(sel.node, sel.passage, sel, emit)
}

// purgeWith removes the stored data of the paths node and pass select (see
// purgeMatching), what Strom learned about them (sel.names: rejected
// suggestions, statistics, "never" folders; learn.json), their lines in
// events.log and their copies in context packs, and saves. Returns the
// number of files purged.
func (m *Mind) purgeWith(node, pass func(string) bool, sel *purgeSel, emit bool) int {
	set := m.purgeMatching(node, pass, sel)
	m.purgeLearn(node, sel)
	m.purgeEventsLog(node)
	m.purgePacks(node)
	if err := m.passages().save(true); err != nil {
		logf("mind: purge: passages: %v", err)
	}
	if err := m.Save(); err != nil {
		logf("mind: purge: save: %v", err)
	}
	m.dropOldCopies("purge")
	if emit {
		m.emitIndex()
	}
	return set
}

// dropOldCopies removes what the stores set aside and what still holds the
// purged files: the previous generation and quarantined copies of the graph
// and of learn.json (internal/store), and the copies of the graph and the
// passage index kept beside them (keepCopy).
func (m *Mind) dropOldCopies(what string) {
	for _, n := range []string{"graph.json.gz", "learn.json"} {
		if err := store.DropCopies(filepath.Join(m.dir, n)); err != nil {
			logf("mind: %s: old copies of %s: %v", what, n, err)
		}
	}
	dropKeptCopies(filepath.Join(m.dir, "graph.json.gz"))
	dropKeptCopies(m.passages().indexPath())
}

// purgeSel decides which stored paths a purge of root removes: those inside
// root under any of its spellings and, for an Off purge, only those that are
// Off now (judged like allowedReal, on the stored path and its real path).
// With onlyOff false it selects everything inside root ("Forget this
// folder").
type purgeSel struct {
	forms     []string
	onlyOff   bool
	m         *Mind
	models    Models
	aliases   func() [][2]string
	off       map[string]bool   // memo of the level check
	listed    dirNames          // folder listings read by inside (listedPath)
	listedPre map[string]string // prefix of a stored path -> its listed spelling (inside)
}

func (m *Mind) newPurgeSel(root string, onlyOff bool) *purgeSel {
	al := m.pathAliases()
	s := &purgeSel{forms: spellingsOf(root, m.knownPlaces()), onlyOff: onlyOff, m: m,
		models: m.getModels(), aliases: func() [][2]string { return al }, off: map[string]bool{}}
	if onlyOff {
		// the level of every stored node path inside root is looked up now:
		// the lookups call the file system, and the graph lock is held while
		// the nodes are removed
		var cand []string
		m.mu.RLock()
		for _, n := range m.g.Nodes {
			if (n.Kind == KindFile || n.Kind == KindFolder) && s.inside(n.Path) {
				cand = append(cand, n.Path)
			}
		}
		m.mu.RUnlock()
		for _, p := range cand {
			s.isOff(p)
		}
	}
	return s
}

// inside reports whether p lies in root under one of its spellings. A
// stored path that only differs from them in case or Unicode form (a file
// or folder renamed that way after it was stored, or a folder opened as
// typed) is compared by its listed spelling on disk, so a purge of the
// folder's current spelling also takes what was stored under an earlier one
// (path-identity#1). Only the part of p that stands for the folder is
// looked up (listedPath of that prefix), only when it could be a spelling of
// it (foldEqual), and once per prefix: a purge reads the folders above root
// a few times at most, whatever the number of stored paths, so a caller
// may hold the graph lock.
func (s *purgeSel) inside(p string) bool {
	for _, f := range s.forms {
		if within(p, f) {
			return true
		}
	}
	for _, f := range s.forms {
		if !mayBeWithin(p, f) {
			continue
		}
		n := len(strings.FieldsFunc(f, func(c rune) bool { return c == '/' }))
		pc := strings.FieldsFunc(p, func(c rune) bool { return c == '/' })
		pre := "/" + strings.Join(pc[:n], "/")
		lp, ok := s.listedPre[pre]
		if !ok {
			if s.listed == nil {
				s.listed, s.listedPre = dirNames{}, map[string]string{}
			}
			lp = listedPath(pre, s.listed)
			s.listedPre[pre] = lp
		}
		for _, g := range s.forms {
			if within(lp, g) {
				return true
			}
		}
	}
	return false
}

func (s *purgeSel) isOff(p string) bool {
	if !s.onlyOff {
		return true
	}
	if v, ok := s.off[p]; ok {
		return v
	}
	ai, _ := s.models.Allowed(p)
	if ai {
		if r := s.m.realPathWith(p, s.aliases); r != filepath.Clean(p) {
			ai, _ = s.models.Allowed(r)
		}
	}
	s.off[p] = !ai
	return !ai
}

// node selects stored paths of nodes, events.log lines, pack entries,
// proposals and recent changes.
func (s *purgeSel) node(p string) bool {
	return s.inside(p) && s.isOff(p)
}

// passage selects passage paths and the paths chats cite, also one stored
// under a link whose target is inside root.
func (s *purgeSel) passage(p string) bool {
	if !s.inside(p) && !s.inside(s.m.realPathWith(p, s.aliases)) && !s.inside(resolveExistingPath(p)) {
		return false
	}
	return s.isOff(p)
}

// names reports whether key, a key of what Strom learned from decisions (a
// rejected proposal's signature, a statistics feature, a "never" folder),
// names a path the purge selects.
func (s *purgeSel) names(key string) bool {
	for _, p := range namedPaths(key, s.forms) {
		if s.inside(p) && s.isOff(p) { // not a sibling "<root>,old"
			return true
		}
	}
	return false
}

// root reports whether p is root itself under one of its spellings.
func (s *purgeSel) root(p string) bool { return containsStr(s.forms, p) }

// namedPaths returns the paths inside one of forms that key names. Such keys
// hold paths as "p:<path>", "folder:<path>", "dest:<path>" or bare, between
// "|" (fields) and "," (the targets of a signature); a file name may contain
// either, so a path is recognised by where a form starts and ends, and runs
// to the next field or target.
func namedPaths(key string, forms []string) []string {
	var out []string
	for _, f := range forms {
		for from := 0; from < len(key); {
			i := strings.Index(key[from:], f)
			if i < 0 {
				break
			}
			i += from
			from = i + 1
			if i > 0 && !strings.ContainsRune("|,:", rune(key[i-1])) {
				continue
			}
			end := i + len(f)
			if f != "/" && end < len(key) && !strings.ContainsRune("/|,", rune(key[end])) {
				continue
			}
			p := key[i:]
			if j := strings.IndexByte(key[end:], '|'); j >= 0 {
				p = key[i : end+j]
			}
			if j := nextTarget(p[len(f):]); j >= 0 {
				p = p[:len(f)+j]
			}
			out = append(out, p)
		}
	}
	return out
}

// nextTarget returns where the next target of a signature starts in s (a ","
// before "p:/" or a node id), or -1.
func nextTarget(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] != ',' {
			continue
		}
		for _, pre := range []string{"p:/", "f:", "d:", "e:", "c:"} {
			if strings.HasPrefix(s[i+1:], pre) {
				return i
			}
		}
	}
	return -1
}

// purgeMatching clears the graph data of file nodes whose path satisfies
// node and the passage data of paths that satisfy pass, and what Strom
// learned from decisions about them (purgeLearnedLocked). Returns the number of
// distinct files touched.
func (m *Mind) purgeMatching(node func(string) bool, pass func(string) bool, sel *purgeSel) int {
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
			if o := m.g.Nodes[e.Other(id)]; o != nil && (o.Kind == KindEntity || o.Kind == KindCluster) {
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
	// entities and clusters that only those files kept alive disappear,
	// whatever found them and even when the owner confirmed or pinned them:
	// their names and labels came from those files. Only a name the owner
	// typed himself (an entity he created, a cluster he named) stays; it
	// derives from no folder.
	sort.Strings(entities)
	// names (as "<type>:<aliasKey>") of the entities removed here: learned
	// keys spell an entity by its name, not by its id
	goneNames := map[string]bool{}
	for i, eid := range entities {
		if i > 0 && entities[i-1] == eid {
			continue
		}
		e := m.g.Nodes[eid]
		if e == nil || len(m.g.edgesOf(eid)) > 0 {
			continue
		}
		if (e.Kind == KindEntity && e.Origin != "user") || (e.Kind == KindCluster && !e.UserLabel) {
			if e.Kind == KindEntity {
				for _, nm := range append([]string{e.Name}, e.Aliases...) {
					if k := aliasKey(nm); k != "" {
						goneNames[e.Type+":"+k] = true
					}
				}
			}
			m.g.remove(eid)
			m.dirty = true
			ids = append(ids, eid)
		}
	}
	gone := map[string]bool{}
	for _, id := range ids {
		gone[id] = true
	}
	m.purgeLearnedLocked(node, sel, gone, goneNames)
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
	dropped := false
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
		dropped = true
	}
	// BM25 keeps removed passages as tombstones (their path and every word)
	// until it compacts; the saved index must not hold them after a purge,
	// also those left from an earlier version of a purged file
	if len(ps.bm.Docs) > ps.bm.LiveN {
		need, seen := dropped, map[string]bool{}
		for i := 0; !need && i < len(ps.bm.Docs); i++ {
			if d := ps.bm.Docs[i]; !d.Live && !seen[d.File] {
				seen[d.File] = true
				need = node(d.File)
			}
		}
		if need {
			ps.bm.compact()
		}
	}
	if ps.readOnly { // a newer Strom's index: Off and Forget still delete its data
		for _, p := range ps.purgeNewerLocked(pass) {
			touched[p] = true
		}
	}
	ps.mu.Unlock()
	return len(touched)
}

// purgeLearnedLocked removes, for the purged nodes (gone: files, folders and
// the entities and clusters they left behind) and paths (node, sel.names):
//
//   - proposals about them: by target, by the entity or cluster they link
//     to, by destination folder, by watched folder; their titles name them;
//   - undo records that hold a link of a purged node (a merge keeps every
//     link of the merged entity, with evidence naming folders): only the
//     marker stays, as for an undo too old to keep;
//   - rejected signatures, statistics features and "never" folders that name
//     them (paths, entity ids), except a rejected suggestion to watch root
//     itself (see purgeLearn).
//
// The caller holds m.mu.
func (m *Mind) purgeLearnedLocked(node func(string) bool, sel *purgeSel, gone, goneNames map[string]bool) {
	path := func(p string) bool { return p != "" && filepath.IsAbs(p) && node(filepath.Clean(p)) }
	keptProps := m.props[:0:0]
	var dropped []*Proposal
	for _, pr := range m.props {
		drop := gone[pr.To] || path(pr.Dest) || path(pr.Folder)
		for _, t := range pr.Targets {
			if drop {
				break
			}
			drop = gone[t] || path(t)
		}
		if drop {
			dropped = append(dropped, pr)
			m.dirty = true
			continue
		}
		if u := pr.Undo; u != nil && !u.Expired && undoNames(u, gone, path) {
			pr.Undo = &AcceptUndo{Time: u.Time, Undone: u.Undone, Expired: true}
			m.dirty = true
		}
		keptProps = append(keptProps, pr)
	}
	m.props = keptProps
	// A dropped proposal's signature and the names it suggested were learned
	// from the purged files: a rejected entity suggestion ("entity|person:
	// <name>") holds no path, and its entity never existed. They go unless a
	// kept proposal carries the same signature, or the name is still that of
	// an entity in the graph (found elsewhere too).
	keptSig, keptFeat := map[string]bool{}, map[string]bool{}
	for _, pr := range keptProps {
		keptSig[pr.Sig] = true
		for _, f := range pr.Features {
			keptFeat[f] = true
		}
	}
	for _, pr := range dropped {
		if pr.Sig != "" && !keptSig[pr.Sig] {
			if _, ok := m.rejected[pr.Sig]; ok {
				delete(m.rejected, pr.Sig)
				m.dirty = true
			}
		}
		for _, f := range pr.Features {
			if keptFeat[f] {
				continue
			}
			tn, ok := strings.CutPrefix(f, "entity:")
			if !ok || strings.HasPrefix(tn, "e:") {
				continue // an entity id is handled by gone
			}
			if t, nm, ok := strings.Cut(tn, ":"); ok && t != "" && m.g.lookupEntity(nm) == nil {
				goneNames[tn] = true
			}
		}
	}
	// keys: "p:<path>", "folder:<path>", "dest:<path>", bare paths, node ids
	// ("e:<type>:<name>" names the entity), "<type>:<aliasKey>" of an entity
	// name (a signature, a feature "entity:<type>:<aliasKey>")
	names := func(k string) bool {
		if sel != nil && sel.names(k) {
			return true
		}
		for _, tok := range strings.FieldsFunc(k, func(r rune) bool { return r == '|' || r == ',' }) {
			tok = strings.TrimPrefix(strings.TrimPrefix(tok, "entity:"), "to:")
			if gone[tok] || gone["e:"+tok] || goneNames[tok] {
				return true
			}
		}
		return false
	}
	for k := range m.rejected {
		if f, ok := strings.CutPrefix(k, PropWatchFolder+"|"); ok && sel != nil && sel.root(f) {
			continue // keeps the learner from suggesting root again at once, as learn.Removed does
		}
		if names(k) {
			delete(m.rejected, k)
			m.dirty = true
		}
	}
	for k := range m.stats {
		if names(k) {
			delete(m.stats, k)
			m.dirty = true
		}
	}
	for k := range m.never {
		if names(k) {
			delete(m.never, k)
			m.dirty = true
		}
	}
}

// undoNames reports whether an undo record holds a purged node or path.
func undoNames(u *AcceptUndo, gone map[string]bool, path func(string) bool) bool {
	if gone[u.Node] || gone[u.Keep] || path(u.Folder) {
		return true
	}
	for _, e := range u.Edges {
		if gone[e.From] || gone[e.To] {
			return true
		}
	}
	for _, me := range u.Merged {
		for _, e := range me.Edges {
			if gone[e.From] || gone[e.To] {
				return true
			}
		}
		for _, mv := range me.Moved {
			if gone[mv.File] {
				return true
			}
		}
	}
	for r := range u.Extra {
		if path(r) {
			return true
		}
	}
	return false
}

// purgeLearn removes what the folder learner noticed about purged paths
// (learn.json): their signals, and the record of watched folders inside them
// that the owner stopped watching. The record of root itself stays: it only
// names the folder the owner chose to forget or set to Off, and keeps the
// learner from suggesting it again at once.
func (m *Mind) purgeLearn(node func(string) bool, sel *purgeSel) {
	m.learnMu.Lock()
	defer m.learnMu.Unlock()
	if m.learn == nil {
		return
	}
	for f := range m.learn.Folders {
		if node(f) {
			delete(m.learn.Folders, f)
			m.learnDirty = true
		}
	}
	for r := range m.learn.Removed {
		if node(r) && (sel == nil || !sel.root(r)) {
			delete(m.learn.Removed, r)
			m.learnDirty = true
		}
	}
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
// real path) but still carry derived data are purged, and with them what the
// purge of their folder removes: the folder's node and the names of its other
// files, their lines in events.log and their copies in context packs (a crash
// or a failed save between the privacy change and the end of the purge).
// Idempotent; cheap when there is nothing to do.
func (m *Mind) sweepOffDerived() {
	// the level check takes no lock of Mind: it runs under the graph and
	// passage locks too (purgeMatching)
	al := m.pathAliases()
	sel := &purgeSel{onlyOff: true, m: m, models: m.getModels(), aliases: func() [][2]string { return al }, off: map[string]bool{}}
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
		if sel.isOff(p) {
			off[p] = true
		}
	}
	ps := m.passages()
	ps.mu.RLock()
	indexed := sortedKeys(ps.files)
	ps.mu.RUnlock()
	for _, p := range indexed {
		if !off[p] && sel.isOff(p) {
			off[p] = true
		}
	}
	if len(off) == 0 {
		return
	}
	// the topmost Off folder above each of those files: everything Off
	// inside it goes, as in PurgeDerived of that folder
	for p := range off {
		top := ""
		for d := filepath.Dir(p); d != filepath.Dir(d) && sel.isOff(d); d = filepath.Dir(d) {
			top = d
		}
		if top != "" && !sel.inside(top) {
			sel.forms = append(sel.forms, top)
		}
	}
	m.mu.RLock()
	var more []string
	for _, n := range m.g.Nodes {
		if (n.Kind == KindFile || n.Kind == KindFolder) && sel.inside(n.Path) {
			more = append(more, n.Path)
		}
	}
	m.mu.RUnlock()
	for _, p := range more { // looked up now, not under the graph lock
		sel.isOff(p)
	}
	match := func(p string) bool { return off[p] || sel.node(p) }
	pass := func(p string) bool { return off[p] || sel.passage(p) } // failed and unread entries too
	m.chatHist.dropFrom(pass)
	n := m.purgeWith(match, pass, sel, false)
	if n > 0 {
		logf("mind: purged derived data of %d files in folders set to Off", n)
	}
}

// OffLister is implemented by a Models that can list the folders the owner
// set to Off (internal/ai: the explicit Off settings).
type OffLister interface {
	OffFolders() []string
}

// offSweptFile records, as hashes, the Off folders sweepOffFoldersIn has
// purged; its absence means data written by an older version may be left.
const offSweptFile = "off-swept.json"

type offSwept struct {
	V   int      `json:"v"`
	Off []string `json:"off"` // sha256 of each folder path
}

// offSweptRecord reads the record of sweepOffFoldersIn; nil when there is
// none yet (the first start of this version, or after Delete Strom Mind
// Data).
func (m *Mind) offSweptRecord() *offSwept {
	var rec offSwept
	b, err := os.ReadFile(filepath.Join(m.opts.Dir, offSweptFile))
	if err != nil || json.Unmarshal(b, &rec) != nil || rec.V != 2 {
		return nil
	}
	return &rec
}

// sweepOffFoldersIn runs PurgeDerived, at start, for every folder set to Off
// that it has not purged before: Off set while Strom Mind was not running,
// a purge cut short by a crash or a quit (PurgeDerived saves last), and
// what an older version left behind (conversations citing the folder, its
// lines in events.log, pack copies, learned keys). Once per folder: a
// folder Off again later is purged by the privacy hook. The first time
// (no record yet) it also compacts the passage index, which may still hold
// the words of files an older version purged or forgot. prev is the record
// read at start (offSweptRecord).
func (m *Mind) sweepOffFoldersIn(prev *offSwept) {
	var folders []string
	if ol, ok := m.getModels().(OffLister); ok {
		folders = ol.OffFolders()
	}
	file := filepath.Join(m.opts.Dir, offSweptFile)
	first := prev == nil
	var rec offSwept
	if prev != nil {
		rec = *prev
	}
	done := map[string]bool{}
	for _, h := range rec.Off {
		done[h] = true
	}
	now := []string{}
	for _, f := range folders {
		f = filepath.Clean(f)
		if !filepath.IsAbs(f) {
			continue
		}
		h := hashHex(f)
		now = append(now, h)
		if !first && done[h] {
			continue
		}
		if n := m.purgeDerived(f, false); n > 0 {
			logf("mind: purged derived data of %d files in a folder set to Off", n)
		}
	}
	if first {
		ps := m.passages()
		ps.mu.Lock()
		compacted := len(ps.bm.Docs) > ps.bm.LiveN
		if compacted {
			ps.bm.compact()
			ps.dirty = true
		}
		ps.mu.Unlock()
		if compacted {
			if err := ps.save(true); err != nil {
				logf("mind: sweep: passages: %v", err)
			}
		}
	}
	sort.Strings(now)
	if !first && strings.Join(now, ",") == strings.Join(rec.Off, ",") {
		return
	}
	nb, _ := json.Marshal(offSwept{V: 2, Off: now})
	if err := writeFileAtomic(file, nb, 0o600); err != nil {
		logf("mind: sweep: %v", err)
	}
}

func hashHex(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// relabelAcceptedEntities gives an entity that an older version created by
// accepting a suggestion of the gardener, a model, an agent or the rules the
// origin of that suggestion (entityOrigin) instead of "user": it was not
// typed by the owner, so Off and Forget remove it with the files it came
// from. Only entities whose accept still has its undo record can be told
// apart; the record of an older accept is gone (Expired).
func (m *Mind) relabelAcceptedEntities() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.props {
		u := p.Undo
		if p.Status != StatusAccepted || u == nil || u.Expired || u.Undone != 0 || !u.Created || u.Node == "" {
			continue
		}
		o := entityOrigin(p.CreatedBy)
		if n := m.g.Nodes[u.Node]; n != nil && n.Kind == KindEntity && n.Origin == "user" && o != "user" {
			n.Origin = o
			m.dirty = true
		}
	}
}
