package mind

// Observation (§19.2): disk scans of the watched roots, watcher callbacks,
// Strom's own operations and Spotlight metadata.

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Tunables.
var (
	coUseWindow  = 30 * time.Minute
	goneTTL      = 10 * time.Minute
	rescanEvery  = 6 * time.Hour
	scanBatch    = 400
	maxCoUsePeer = 20
)

type useEvent struct {
	id string
	t  time.Time
}

var packageExts = map[string]bool{
	"app": true, "bundle": true, "framework": true, "pkg": true, "mpkg": true, "photoslibrary": true, "plugin": true,
	"kext": true, "appex": true, "rtfd": true, "xcodeproj": true, "xcworkspace": true, "playground": true,
	"musiclibrary": true, "photolibrary": true, "fcpbundle": true, "logicx": true, "pages": true, "numbers": true,
	"key": true, "band": true, "prefpane": true, "qlgenerator": true, "saver": true, "xpc": true, "dsym": true,
}

func isPackageName(name string) bool {
	ext := filepath.Ext(name)
	if ext == name || len(ext) < 2 {
		return false
	}
	return packageExts[strings.ToLower(ext[1:])]
}

// scanCtx collects one scan's results.
type scanCtx struct {
	s       Settings
	seen    map[string]bool
	changed []string
	initial bool
	// deferGone (rescanDir): a node whose path another node takes is not
	// marked gone at once but listed in displaced; the scan marks it gone
	// at its end only if it was not seen under another name (a batch rename
	// that shifts or rotates folder names, concurrent-actors#3).
	deferGone bool
	displaced map[string]bool
}

// Scan walks every watched root, updates file/folder nodes, applies rules,
// marks vanished items and queues new/changed files. Safe to call
// concurrently (scans are serialised).
func (m *Mind) Scan() {
	m.scanning.Lock()
	defer m.scanning.Unlock()
	s := m.GetSettings()
	m.mu.RLock()
	initial := m.lastScan == 0
	m.mu.RUnlock()
	for _, root := range s.Roots {
		if m.stopped() {
			return
		}
		m.scanTree(root, s, initial, true)
	}
	m.mu.Lock()
	m.lastScan = m.nowMs()
	m.dirty = true
	m.mu.Unlock()
	m.emit("progress", m.progressData())
}

// scanTree walks root (recursively) and, when full, marks nodes under root
// that were not seen as gone.
func (m *Mind) scanTree(root string, s Settings, initial, full bool) {
	fi, err := os.Stat(root)
	if err != nil || !fi.IsDir() {
		// an unplugged drive or unmounted share keeps what was learned
		// there; only a removed folder is forgotten (WP G)
		if full && (err == nil || !rootOffline(root, err)) {
			m.mu.Lock()
			m.markGoneUnderLocked(root, nil)
			m.mu.Unlock()
		}
		return
	}
	walkRoot, inFrame := walkTarget(root) // a symlinked root is walked at its target (WP G)
	sc := &scanCtx{s: s, seen: map[string]bool{}, initial: initial}
	type item struct {
		p  string
		fi os.FileInfo
	}
	var batch []item
	flush := func() {
		if len(batch) == 0 {
			return
		}
		m.mu.Lock()
		for _, it := range batch {
			m.upsertLocked(it.p, it.fi, sc)
		}
		m.mu.Unlock()
		batch = batch[:0]
	}
	count := 0
	limit := s.MaxFilesPerRoot
	if limit <= 0 {
		limit = 200000
	}
	filepath.WalkDir(walkRoot, func(wp string, d fs.DirEntry, err error) error {
		p := inFrame(wp)
		if m.stopped() {
			return filepath.SkipAll
		}
		if err != nil {
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if p != root && ignored(s, p) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() && m.offDir(p) {
			return filepath.SkipDir // Off: not even the names are kept
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil // never follow symlinks (loops, out-of-scope targets)
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		count++
		if count > limit {
			return filepath.SkipAll
		}
		batch = append(batch, item{p, info})
		if len(batch) >= scanBatch {
			flush()
		}
		if d.IsDir() && p != root && isPackageName(d.Name()) {
			return filepath.SkipDir // packages are opaque files
		}
		return nil
	})
	flush()
	m.mu.Lock()
	if full && !m.stopped() {
		m.markGoneUnderLocked(root, sc.seen)
	}
	prio := PriorityNew
	if initial {
		prio = PriorityBacklog
	}
	changed := sc.changed
	m.mu.Unlock()
	for _, id := range changed {
		m.q.push(id, prio)
	}
}

// rescanDir re-lists one folder (new subfolders are walked recursively) and
// marks direct children that vanished.
func (m *Mind) rescanDir(dir string) {
	s := m.GetSettings()
	if m.rootOf(s, dir) == "" || ignored(s, dir) {
		return
	}
	if m.offDir(dir) {
		return
	}
	des, err := os.ReadDir(dir)
	if err != nil {
		if m.underOfflineRoot(dir) {
			return // its drive is not there: keep what was learned (WP G)
		}
		m.mu.Lock()
		if n := m.g.byPathNode(dir); n != nil {
			m.markGoneUnderLocked(dir, nil)
		}
		m.mu.Unlock()
		return
	}
	offChild := map[string]bool{} // asked before the lock is taken
	for _, de := range des {
		if de.IsDir() {
			if p := filepath.Join(dir, de.Name()); m.offDir(p) {
				offChild[p] = true
			}
		}
	}
	sc := &scanCtx{s: s, seen: map[string]bool{}, deferGone: true, displaced: map[string]bool{}}
	var newDirs []string
	m.mu.Lock()
	if fi, err := os.Stat(dir); err == nil {
		m.upsertLocked(dir, fi, sc)
	}
	for _, de := range des {
		p := filepath.Join(dir, de.Name())
		if ignored(s, p) || de.Type()&fs.ModeSymlink != 0 || offChild[p] {
			continue
		}
		fi, err := de.Info()
		if err != nil {
			continue
		}
		known := m.g.byPathNode(p) != nil
		m.upsertLocked(p, fi, sc)
		if de.IsDir() && !isPackageName(de.Name()) && !known {
			newDirs = append(newDirs, p)
		}
	}
	// direct children no longer present
	for _, e := range m.g.edgesOf(m.idOfPath(dir), EdgeIn) {
		c := m.g.Nodes[e.From]
		if c != nil && e.To == m.idOfPath(dir) && !sc.seen[c.ID] && c.Gone == 0 {
			m.markGoneLocked(c)
		}
	}
	for _, id := range sortedKeys(sc.displaced) {
		if c := m.g.Nodes[id]; c != nil && !sc.seen[id] && c.Gone == 0 {
			m.markGoneLocked(c)
		}
	}
	changed := sc.changed
	m.mu.Unlock()
	for _, id := range changed {
		m.q.push(id, PriorityNew)
	}
	for _, d := range newDirs {
		m.scanTree(d, s, false, false)
	}
}

func (m *Mind) idOfPath(p string) string {
	if n := m.g.byPathNode(p); n != nil {
		return n.ID
	}
	return ""
}

// upsertLocked creates/updates the node for p and its "in" edge.
func (m *Mind) upsertLocked(p string, fi os.FileInfo, sc *scanCtx) *Node {
	id := fileKey(p, fi)
	kind := KindFile
	if strings.HasPrefix(id, "d:") {
		kind = KindFolder
	}
	now := m.nowMs()
	n := m.g.Nodes[id]
	if n == nil {
		if old := m.g.byPathNode(p); old != nil && old.Kind == kind {
			// replaced on disk (atomic save → new inode): keep the meaning
			m.rekeyLocked(old.ID, id)
			n = m.g.Nodes[id]
		}
	}
	created := n == nil
	if created {
		n = &Node{ID: id, Kind: kind, Created: now}
		m.g.put(n)
	} else if n.Kind != kind {
		n.Kind = kind
	}
	if sc != nil {
		sc.seen[id] = true
	}
	oldPath := n.Path
	if oldPath != p {
		if other := m.g.byPathNode(p); other != nil && other.ID != id {
			if sc != nil && sc.deferGone {
				sc.displaced[other.ID] = true // seen later under its new name, or marked gone at the end
			} else {
				m.markGoneLocked(other)
			}
		}
		m.g.setPath(n, p)
	}
	n.Name = filepath.Base(p)
	n.Gone = 0
	if kind == KindFile {
		n.Ext = extOf(n.Name)
		n.FileKind = fileKindFor(n.Ext)
		n.Size = fi.Size()
		if fi.IsDir() {
			n.Size = 0
		}
	}
	n.Mtime = fi.ModTime().UnixMilli()
	// parent edge
	var s Settings
	if sc != nil {
		s = sc.s
	} else {
		s = m.GetSettings()
	}
	if root := m.rootOf(s, p); root != "" && p != root {
		parent := filepath.Dir(p)
		pn := m.g.byPathNode(parent)
		if pn == nil {
			if pfi, err := os.Stat(parent); err == nil {
				pn = m.upsertLocked(parent, pfi, sc)
			}
		}
		if pn != nil {
			var oldParent string
			for _, e := range m.g.edgesOf(id, EdgeIn) {
				if e.From == id && e.To != pn.ID {
					oldParent = e.To
					m.g.removeEdgeKey(edgeKey(e.Kind, e.From, e.To))
				}
			}
			m.g.setEdge(EdgeIn, id, pn.ID, 1, SrcObserved, now)
			if oldParent != "" && oldPath != "" && kind == KindFile {
				m.recordMoveLocked(n, oldPath, oldParent, pn.ID)
			}
		}
	}
	if !created && oldPath != "" && oldPath != p && kind == KindFolder {
		// folder moved/renamed: update descendants' paths
		m.reparentLocked(n, oldPath, p)
	}
	if created {
		m.recordChangeLocked(Change{Time: now, Op: "created", Path: p, ID: id})
	} else if oldPath != p {
		m.recordChangeLocked(Change{Time: now, Op: "moved", Path: p, ID: id, From: oldPath})
	}
	m.applyRulesLocked(n, s)
	if kind == KindFile && (n.IdxAt == 0 || n.IdxMtime != n.Mtime || n.IdxSize != n.Size || oldPath != p) {
		if !created && n.IdxAt != 0 && oldPath == p {
			m.recordChangeLocked(Change{Time: now, Op: "changed", Path: p, ID: id})
		}
		if sc != nil {
			sc.changed = append(sc.changed, id)
		}
	}
	m.dirty = true
	return n
}

// reparentLocked gives the descendants of a moved or renamed folder their
// new paths. They are found by identity, through the "in" edges below the
// folder's node (descendantsLocked), not by the old path prefix: in a batch
// rename that shifts names (Ch1→Ch2, Ch2→Ch3), the old prefix of one folder
// already holds the children of another (concurrent-actors#3).
func (m *Mind) reparentLocked(folder *Node, oldDir, newDir string) {
	for _, c := range m.descendantsLocked(folder, oldDir) {
		if p := m.g.Nodes[c.parent]; p != nil {
			m.g.setPath(c.n, filepath.Join(p.Path, filepath.Base(c.n.Path)))
		} else {
			m.g.setPath(c.n, newDir+strings.TrimPrefix(c.n.Path, oldDir))
		}
	}
}

type descendant struct {
	n      *Node
	parent string // id of the node's parent folder; "" for one without an "in" edge
}

// hasParentEdgeLocked reports whether id has an "in" edge to a parent
// folder (edgesOf also lists the edges of its own children).
func (m *Mind) hasParentEdgeLocked(id string) bool {
	for _, e := range m.g.edgesOf(id, EdgeIn) {
		if e.From == id {
			return true
		}
	}
	return false
}

// descendantsLocked returns the nodes below folder, parents before their
// children: every node reached through "in" edges, and the nodes listed
// under dir/ that have no "in" edge at all (the node of a watched folder
// nested in another one). A node listed under dir/ whose "in" edge leads to
// another folder belongs to that folder, wherever its stale path points.
func (m *Mind) descendantsLocked(folder *Node, dir string) []descendant {
	var out []descendant
	seen := map[string]bool{folder.ID: true}
	walk := func(from string) {
		queue := []string{from}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			var kids []string
			for _, e := range m.g.edgesOf(cur, EdgeIn) {
				if e.To == cur && !seen[e.From] && m.g.Nodes[e.From] != nil {
					kids = append(kids, e.From)
				}
			}
			sort.Strings(kids)
			for _, k := range kids {
				seen[k] = true
				out = append(out, descendant{n: m.g.Nodes[k], parent: cur})
				queue = append(queue, k)
			}
		}
	}
	walk(folder.ID)
	var loose []string
	for p, id := range m.g.byPath {
		if strings.HasPrefix(p, dir+"/") && !seen[id] && !m.hasParentEdgeLocked(id) {
			loose = append(loose, p)
		}
	}
	sort.Strings(loose) // parents sort before their children
	for _, p := range loose {
		if n := m.g.byPathNode(p); n != nil && !seen[n.ID] {
			seen[n.ID] = true
			out = append(out, descendant{n: n})
			walk(n.ID) // the files and folders below a nested watched folder
		}
	}
	return out
}

func (m *Mind) recordMoveLocked(n *Node, oldPath, fromFolder, toFolder string) {
	now := m.nowMs()
	e := m.g.edge(EdgeMovedLike, fromFolder, toFolder)
	w := 0.3
	cnt := 1
	if e != nil {
		cnt = e.Count + 1
		w = 1 - (1-e.Weight)*0.7
	}
	from, to := m.g.Nodes[fromFolder], m.g.Nodes[toFolder]
	if from == nil || to == nil {
		return
	}
	e = m.g.setEdge(EdgeMovedLike, fromFolder, toFolder, w, SrcObserved, now,
		Evidence{Kind: "moved", Text: sprintf("“%s” moved from %s to %s", n.Name, from.Name, to.Name), Time: now})
	if e != nil {
		e.Count = cnt
		e.Weight = w
	}
}

func (m *Mind) rekeyLocked(old, nu string) {
	m.unindexTokensLocked(old)
	m.g.rekey(old, nu)
	if v, ok := m.vecs[old]; ok {
		delete(m.vecs, old)
		m.vecs[nu] = v
		m.vecDirty = true
	}
	if n := m.g.Nodes[nu]; n != nil {
		m.indexTokensLocked(n)
	}
	for _, p := range m.props {
		for i, t := range p.Targets {
			if t == old {
				p.Targets[i] = nu
			}
		}
	}
	m.rekeyProposalsLocked(old, nu) // signatures and "never" keys follow (B3-12)
}

func (m *Mind) markGoneLocked(n *Node) {
	if n.Gone != 0 {
		return
	}
	now := m.nowMs()
	n.Gone = now
	m.recordChangeLocked(Change{Time: now, Op: "deleted", Path: n.Path, ID: n.ID})
	if n.Kind == KindFolder {
		// by identity, like reparentLocked: the folder's old path may already
		// hold another folder's children (concurrent-actors#3)
		for _, c := range m.descendantsLocked(n, n.Path) {
			if c.n.Gone == 0 {
				c.n.Gone = now
				m.recordChangeLocked(Change{Time: now, Op: "deleted", Path: c.n.Path, ID: c.n.ID})
			}
		}
	}
	m.dirty = true
}

// markGoneUnderLocked marks nodes inside dir (and dir itself when seen is
// nil) not contained in seen as gone.
func (m *Mind) markGoneUnderLocked(dir string, seen map[string]bool) {
	var ids []string
	for p, id := range m.g.byPath {
		if (p == dir && seen == nil) || strings.HasPrefix(p, dir+"/") {
			if seen == nil || !seen[id] {
				ids = append(ids, id)
			}
		}
	}
	sort.Strings(ids)
	now := m.nowMs()
	for _, id := range ids {
		if n := m.g.Nodes[id]; n != nil && n.Gone == 0 {
			n.Gone = now
			m.recordChangeLocked(Change{Time: now, Op: "deleted", Path: n.Path, ID: n.ID})
		}
	}
	if len(ids) > 0 {
		m.dirty = true
	}
}

// purgeGoneLocked drops nodes gone for longer than goneTTL.
func (m *Mind) purgeGoneLocked() int {
	cut := m.now().Add(-goneTTL).UnixMilli()
	var ids []string
	for id, n := range m.g.Nodes {
		if n.Gone != 0 && n.Gone <= cut {
			ids = append(ids, id)
		}
	}
	for _, id := range ids {
		m.dropFileLocked(id)
	}
	return len(ids)
}

func (m *Mind) dropFileLocked(id string) {
	m.unindexTokensLocked(id)
	if _, ok := m.vecs[id]; ok {
		delete(m.vecs, id)
		m.vecDirty = true
	}
	m.g.remove(id)
	m.dirty = true
}

// ------------------------------------------------------------- Strom ops

// ObserveOp records one of Strom's own operations: op is "open", "reveal",
// "create"/"copy"/"rename"/"move" (paths = the new items), "change"
// (move/copy/rename/trash/tag/rule/sync: paths are the affected items) or
// "derived" (paths = [source, result]).
func (m *Mind) ObserveOp(op string, paths []string) {
	m.learnOp(op, paths) // learned working folders (§19.18): activity outside the roots
	switch op {
	case "open", "reveal":
		for _, p := range paths {
			m.observeUse(p, m.now())
		}
	case "derived":
		if len(paths) == 2 {
			m.ObserveDerived(paths[0], paths[1])
		}
	default:
		dirs := map[string]bool{}
		for _, p := range paths {
			if m.InScope(p) {
				dirs[filepath.Dir(p)] = true
				if fi, err := os.Stat(p); err == nil && fi.IsDir() {
					dirs[p] = true
				}
			}
		}
		m.ObserveDirs(sortedKeys(dirs))
	}
}

// ObserveDirs schedules rescans of changed folders (NotifyChanged, watcher).
// Without the background loops the rescan runs synchronously.
func (m *Mind) ObserveDirs(dirs []string) {
	var in []string
	for _, d := range dirs {
		d = m.toRootFrame(d) // the real spelling of a symlinked root (WP G)
		if m.InScope(d) {
			in = append(in, d)
		}
	}
	if len(in) == 0 {
		return
	}
	m.mu.Lock()
	running := m.started && !m.opts.NoWatch && !m.closed
	if running {
		if m.pendingDirs == nil {
			m.pendingDirs = map[string]bool{}
		}
		for _, d := range in {
			m.pendingDirs[d] = true
		}
	}
	m.mu.Unlock()
	if running {
		m.poke()
		return
	}
	for _, d := range in {
		m.rescanDir(d)
	}
}

// observeUse records an open of p at t: updates LastUsed/UseCount and links
// co_used with files used within the same 30-minute window.
func (m *Mind) observeUse(p string, t time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := m.g.byPathNode(p)
	if n == nil || n.Kind != KindFile {
		return
	}
	n.LastUsed = t.UnixMilli()
	n.UseCount++
	m.coUseLocked(n, t)
	m.recordChangeLocked(Change{Time: t.UnixMilli(), Op: "opened", Path: p, ID: n.ID})
	m.dirty = true
}

func (m *Mind) coUseLocked(n *Node, t time.Time) {
	cut := t.Add(-coUseWindow)
	kept := m.uses[:0]
	for _, u := range m.uses {
		if u.t.After(cut) || u.t.Equal(cut) {
			kept = append(kept, u)
		}
	}
	m.uses = kept
	peers := 0
	seen := map[string]bool{n.ID: true}
	for i := len(m.uses) - 1; i >= 0 && peers < maxCoUsePeer; i-- {
		u := m.uses[i]
		if seen[u.id] || u.t.Sub(t) > coUseWindow || t.Sub(u.t) > coUseWindow {
			continue
		}
		seen[u.id] = true
		other := m.g.Nodes[u.id]
		if other == nil || other.Gone != 0 {
			continue
		}
		m.bumpCoUseLocked(n, other, t)
		peers++
	}
	m.uses = append(m.uses, useEvent{n.ID, t})
	if len(m.uses) > 500 {
		m.uses = m.uses[len(m.uses)-500:]
	}
}

func (m *Mind) bumpCoUseLocked(a, b *Node, t time.Time) {
	ms := t.UnixMilli()
	e := m.g.edge(EdgeCoUsed, a.ID, b.ID)
	w, cnt := 0.35, 1
	if e != nil {
		// same session counted once per 30 minutes
		if ms-e.Updated < coUseWindow.Milliseconds() && e.Count > 0 {
			return
		}
		cnt = e.Count + 1
		w = 1 - (1-e.Weight)*0.7
	}
	e = m.g.setEdge(EdgeCoUsed, a.ID, b.ID, w, SrcObserved, ms)
	if e != nil {
		e.Weight, e.Count = w, cnt
		e.Evidence = []Evidence{{Kind: "co_used", Text: sprintf("opened together %d×", cnt), Time: ms}}
	}
}

// ObserveDerived records that dst was made from src (conversion, export,
// extraction done in Strom).
func (m *Mind) ObserveDerived(src, dst string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, b := m.g.byPathNode(src), m.g.byPathNode(dst)
	if a == nil || b == nil {
		return
	}
	now := m.nowMs()
	m.g.setEdge(EdgeDerived, b.ID, a.ID, 1, SrcObserved, now, Evidence{Kind: "strom", Text: "made from “" + a.Name + "” in Strom", Time: now})
	m.dirty = true
}

// syncMetadata pulls Spotlight attributes (last used, use count, where
// froms) for recently used files and builds cross-app co-use sessions.
func (m *Mind) syncMetadata(since time.Time) {
	md := m.opts.Metadata
	roots := m.Roots()
	recent := md.RecentlyUsed(bg(), roots, since)
	m.mu.RLock()
	var paths []string
	for _, p := range recent {
		if n := m.g.byPathNode(p); n != nil && n.Kind == KindFile {
			paths = append(paths, p)
		}
	}
	m.mu.RUnlock()
	if len(paths) == 0 {
		return
	}
	attrs := md.Attrs(bg(), paths)
	type used struct {
		n *Node
		t time.Time
	}
	var us []used
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range paths {
		a, ok := attrs[p]
		n := m.g.byPathNode(p)
		if !ok || n == nil {
			continue
		}
		if len(a.WhereFroms) > 0 {
			n.WhereFroms = a.WhereFroms
		}
		if a.UseCount > n.UseCount {
			n.UseCount = a.UseCount
		}
		if !a.LastUsed.IsZero() && a.LastUsed.UnixMilli() > n.LastUsed {
			n.LastUsed = a.LastUsed.UnixMilli()
			us = append(us, used{n, a.LastUsed})
		}
		m.deriveFromWhereLocked(n)
		if n.Conn == nil && len(a.WhereFroms) > 0 {
			m.connApplyLocked(n, nil, m.nowMs()) // saved from a mail: its sender and thread
		}
	}
	sort.Slice(us, func(i, j int) bool { return us[i].t.Before(us[j].t) })
	for i := range us {
		for j := i + 1; j < len(us) && us[j].t.Sub(us[i].t) <= coUseWindow && j-i <= maxCoUsePeer; j++ {
			m.bumpCoUseLocked(us[i].n, us[j].n, us[j].t)
		}
	}
	m.dirty = true
}

// fileKindFor is a short type label (matches fsapi's Finder-style kinds for
// the common types).
func fileKindFor(ext string) string {
	switch ext {
	case "pdf":
		return "PDF document"
	case "txt", "text":
		return "Plain text"
	case "md", "markdown":
		return "Markdown document"
	case "doc", "docx":
		return "Word document"
	case "xls", "xlsx":
		return "Excel spreadsheet"
	case "ppt", "pptx":
		return "PowerPoint presentation"
	case "key":
		return "Keynote presentation"
	case "pages":
		return "Pages document"
	case "numbers":
		return "Numbers spreadsheet"
	case "csv":
		return "CSV document"
	case "jpg", "jpeg":
		return "JPEG image"
	case "png":
		return "PNG image"
	case "heic":
		return "HEIC image"
	case "zip":
		return "ZIP archive"
	case "json":
		return "JSON document"
	case "html", "htm":
		return "HTML document"
	case "":
		return "Document"
	}
	return strings.ToUpper(ext) + " file"
}
