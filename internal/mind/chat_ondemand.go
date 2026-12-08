package mind

// 1.1.1 (DESIGN §20.11): answers about files that aren't indexed yet.
//
//   - On-demand indexing: before retrieval, the files of an explicit scope
//     (folder, selection, attachments) and files the question names are
//     extracted synchronously — bounded by OnDemandMaxFiles / OnDemandBudget,
//     the rest continues in the background — also outside the watched
//     folders. Privacy as everywhere: "off" is never read; outside the
//     watched folders the inherited level applies (default local). Roots
//     outside the watched folders are remembered (passage store "Extra") so
//     the background worker and the reconcile keep their passages.
//   - File-name targeting: a question that names a file (fuzzy on the stem,
//     case- and diacritics-insensitive) boosts that file and, when retrieval
//     finds little in it, includes its first passages ("summarize X").
//   - Explanations instead of an empty answer (off folder, unreadable file,
//     no text, unsupported type, still reading).
//   - Suggestions for the empty chat, built only from the user's own data.

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// On-demand indexing limits.
var (
	OnDemandMaxFiles   = 200              // files indexed synchronously per question
	OnDemandBudget     = 20 * time.Second // time spent indexing synchronously per question
	onDemandWalkFiles  = 5000             // extractable files considered per question
	onDemandWalkEntry  = 50000            // directory entries visited per question
	onDemandWalkBudget = 3 * time.Second
	maxExtraRoots      = 200
	maxNamedTargets    = 3
)

// IndexProgress is the SSE "indexing" event.
type IndexProgress struct {
	Done       int    `json:"done"`
	Total      int    `json:"total"`
	Current    string `json:"current"`              // file name being read ("" at the end)
	Background int    `json:"background,omitempty"` // files left to the background worker
}

// ChatAction is an action offered with an answer (e.g. "Index this folder").
type ChatAction struct {
	Action string `json:"action"` // index-folder
	Path   string `json:"path"`
	Label  string `json:"label"`
}

// ------------------------------------------------------------- scope of the store

// inIndexScope: inside a watched folder (and not ignored) or inside an
// on-demand root.
func (m *Mind) inIndexScope(p string) bool {
	if m.InScope(p) {
		return true
	}
	m.ps.mu.RLock()
	defer m.ps.mu.RUnlock()
	return m.ps.isExtraLocked(p)
}

func (m *Mind) inIndexScopeLocked(p string) bool { return m.InScope(p) || m.ps.isExtraLocked(p) }

func (ps *passageStore) isExtraLocked(p string) bool {
	for r := range ps.extra {
		if within(p, r) {
			return true
		}
	}
	return false
}

// addExtraRoots remembers on-demand roots outside the watched folders
// (oldest dropped beyond maxExtraRoots).
func (m *Mind) addExtraRoots(roots []string) {
	ps := m.passages()
	now := m.nowMs()
	ps.mu.Lock()
	defer ps.mu.Unlock()
	for _, r := range roots {
		if r == "" || m.InScope(r) || ps.isExtraLocked(r) {
			continue
		}
		for old := range ps.extra { // a new root above older ones replaces them
			if within(old, r) {
				delete(ps.extra, old)
			}
		}
		ps.extra[r] = now
		ps.dirty = true
	}
	for len(ps.extra) > maxExtraRoots {
		oldest, ot := "", int64(0)
		for k, v := range ps.extra {
			if oldest == "" || v < ot || (v == ot && k < oldest) {
				oldest, ot = k, v
			}
		}
		delete(ps.extra, oldest)
	}
}

// acquire marks path as being indexed (waits while another worker indexes
// it); false when ctx ended first.
func (ps *passageStore) acquire(ctx context.Context, path string) bool {
	for {
		ps.flightMu.Lock()
		ch, busy := ps.inflight[path]
		if !busy {
			ps.inflight[path] = make(chan struct{})
			ps.flightMu.Unlock()
			return true
		}
		ps.flightMu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
			return false
		}
	}
}

func (ps *passageStore) release(path string) {
	ps.flightMu.Lock()
	if ch, ok := ps.inflight[path]; ok {
		close(ch)
		delete(ps.inflight, path)
	}
	ps.flightMu.Unlock()
}

// addPassageVectors embeds the stored passages of a file indexed on demand.
func (m *Mind) addPassageVectors(ctx context.Context, path string, mtime, size int64) {
	ps := m.ps
	passes := ps.texts(path)
	vecs, failed := m.embedPassagesTry(ctx, path, passes)
	ps.mu.Lock()
	defer ps.mu.Unlock()
	meta := ps.files[path]
	if meta == nil || meta.Mtime != mtime || meta.Size != size {
		return
	}
	meta.NoVec = failed // a model failure: tried again later (WP G)
	if vecs != nil {
		ps.vecs[path] = vecs
	}
	ps.dirty = true
}

// IndexFolder ("Index this folder") remembers dir as an on-demand root when
// it is outside the watched folders and queues its files in the background.
// Returns the number of queued files; ErrOff when dir is "off".
func (m *Mind) IndexFolder(dir string) (int, error) {
	dir = filepath.Clean(dir)
	if filepath.IsAbs(dir) {
		dir = m.scopeSpelling(dir, nil) // not stored again under a typed spelling (path-identity#1)
	}
	if ai, _, _ := m.allowedReal(dir); !ai {
		return 0, ErrOff
	}
	fi, err := os.Stat(dir)
	if err != nil {
		return 0, ErrNotFound
	}
	if !fi.IsDir() {
		dir = filepath.Dir(dir)
	}
	m.addExtraRoots([]string{dir})
	n := m.queueUnder(dir)
	select {
	case m.ps.wake <- struct{}{}:
	default:
	}
	return n, nil
}

// ErrOff: the folder's privacy level is "off".
var ErrOff = errors.New("this folder is set to Off")

// ------------------------------------------------------------- planning

// onDemandPlan is what one question needs before retrieval.
type onDemandPlan struct {
	roots       []string          // folders/files of the scope (+ named files outside it)
	files       []string          // extractable, allowed files in the roots (walk order = path order)
	need        []string          // files to index, in the order they are indexed
	named       []string          // files the question names (best first)
	off         int               // files/folders of the scope that are "off"
	offRoots    []string          // scope roots that are off
	unsupported []string          // named or attached files Strom can't read
	folder      string            // the folder to offer "Index this folder" for
	truncated   bool              // the walk stopped at a limit
	skipped     map[string]string // scope roots / named files left out, with the reason ("private folder" for a link into an Off folder)
}

func (pl *onDemandPlan) skip(path, reason string) {
	if pl.skipped == nil {
		pl.skipped = map[string]string{}
	}
	pl.skipped[path] = reason
}

// planOnDemand walks the scope roots (bounded), finds named files and the
// files whose passages are missing or stale.
func (m *Mind) planOnDemand(q string, sc ChatScope, hint string) onDemandPlan {
	var pl onDemandPlan
	models := m.getModels()
	_, ost := m.getExtractors()
	switch sc.Kind {
	case "folder":
		if sc.Value != "" {
			pl.roots = []string{filepath.Clean(sc.Value)}
			pl.folder = pl.roots[0]
		}
	case "selection":
		for _, p := range sc.Paths {
			pl.roots = append(pl.roots, filepath.Clean(p))
		}
		if sc.Value != "" {
			pl.roots = append(pl.roots, filepath.Clean(sc.Value))
		}
		if len(pl.roots) > 0 {
			pl.folder = commonDir(pl.roots)
		}
	}
	if hint != "" && pl.folder == "" {
		pl.folder = filepath.Clean(hint)
	}
	// walk the roots; for "all" the hint folder is walked only to find named files
	walkRoots := pl.roots
	nameOnly := false
	if len(walkRoots) == 0 && hint != "" && sc.Kind != "entity" && sc.Kind != "cluster" && sc.Kind != "ask" {
		walkRoots, nameOnly = []string{filepath.Clean(hint)}, true
	}
	set := m.GetSettings()
	start := time.Now()
	entries := 0
	seen := map[string]bool{}
	var allFiles []string // every regular file seen (for name matching, also unsupported ones)
	for _, root := range walkRoots {
		if ai, _, linked := m.allowedReal(root); !ai {
			if !nameOnly {
				pl.offRoots = append(pl.offRoots, root)
				pl.off += countUnder(root)
				if linked {
					pl.skip(root, ReasonPrivateFolder)
				}
			}
			continue
		}
		fi, err := os.Stat(root)
		if err != nil {
			continue
		}
		if !fi.IsDir() {
			if !seen[root] {
				seen[root] = true
				allFiles = append(allFiles, root)
				if PassageExtractable(extOf(root), ost != nil) {
					pl.files = append(pl.files, root)
				} else if !nameOnly {
					pl.unsupported = append(pl.unsupported, root)
				}
			}
			continue
		}
		// The walk never follows links: filepath.WalkDir does not descend a
		// linked folder and the file test below drops linked files, so
		// nothing outside the requested folder is reached through a link.
		// (Links the user names explicitly are decided above, on the real
		// path.)
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if d != nil && d.IsDir() && p != root {
					return filepath.SkipDir
				}
				return nil
			}
			entries++
			if entries > onDemandWalkEntry || len(pl.files) >= onDemandWalkFiles || time.Since(start) > onDemandWalkBudget {
				pl.truncated = true
				return filepath.SkipAll
			}
			if p != root && walkSkipped(set, d.Name()) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				if p != root && nameOnly && strings.Count(strings.TrimPrefix(p, root), string(filepath.Separator)) > 1 {
					return filepath.SkipDir // scope "all": only the folder in view and its subfolders are searched for names
				}
				if p != root {
					if ai, _ := models.Allowed(p); !ai {
						if !nameOnly {
							pl.off += countUnder(p)
						}
						return filepath.SkipDir
					}
				}
				return nil
			}
			if !d.Type().IsRegular() || seen[p] {
				return nil
			}
			seen[p] = true
			allFiles = append(allFiles, p)
			if !PassageExtractable(extOf(p), ost != nil) {
				return nil
			}
			if ai, _ := models.Allowed(p); !ai {
				if !nameOnly {
					pl.off++
				}
				return nil
			}
			pl.files = append(pl.files, p)
			return nil
		})
	}
	// named files: in the walked files, or (scope all) among the indexed ones
	cands := allFiles
	if len(walkRoots) == 0 || nameOnly {
		ps := m.passages()
		ps.mu.RLock()
		for p := range ps.files {
			if !seen[p] {
				cands = append(cands, p)
			}
		}
		ps.mu.RUnlock()
	}
	for _, p := range namedFiles(q, cands) {
		if ai, _, linked := m.allowedReal(p); !ai {
			pl.off++
			if linked {
				pl.skip(p, ReasonPrivateFolder)
			}
			continue
		}
		pl.named = append(pl.named, p)
		if !PassageExtractable(extOf(p), ost != nil) && !containsStr(pl.unsupported, p) {
			pl.unsupported = append(pl.unsupported, p)
		}
	}
	if nameOnly {
		pl.files = nil
		for _, p := range pl.named {
			if PassageExtractable(extOf(p), ost != nil) {
				pl.files = append(pl.files, p)
				pl.roots = append(pl.roots, p) // remembered as an on-demand root when outside the watched folders
			}
		}
	}
	// what needs indexing: missing or stale, not failed with the same signature
	ps := m.passages()
	type cand struct {
		p     string
		named bool
		mtime int64
	}
	var need []cand
	namedSet := map[string]bool{}
	for _, p := range pl.named {
		namedSet[p] = true
	}
	ps.mu.RLock()
	for _, p := range pl.files {
		fi, err := os.Stat(p)
		if err != nil {
			continue
		}
		mt, sz := fi.ModTime().UnixMilli(), fi.Size()
		if meta := ps.files[p]; meta != nil && meta.Mtime == mt && meta.Size == sz {
			continue
		}
		if f := ps.failed[p]; f != nil && f.Mtime == mt && f.Size == sz {
			continue
		}
		need = append(need, cand{p, namedSet[p], mt})
	}
	ps.mu.RUnlock()
	// named files first, then the newest, then by path (deterministic)
	sort.SliceStable(need, func(i, j int) bool {
		if need[i].named != need[j].named {
			return need[i].named
		}
		if need[i].mtime != need[j].mtime {
			return need[i].mtime > need[j].mtime
		}
		return need[i].p < need[j].p
	})
	for _, c := range need {
		pl.need = append(pl.need, c.p)
	}
	return pl
}

// countUnder counts regular files under an off folder (bounded; names
// only, nothing is read).
func countUnder(p string) int {
	fi, err := os.Stat(p)
	if err != nil {
		return 0
	}
	if !fi.IsDir() {
		return 1
	}
	n := 0
	filepath.WalkDir(p, func(x string, d fs.DirEntry, err error) error {
		if err != nil || n >= 10000 {
			if n >= 10000 {
				return filepath.SkipAll
			}
			return nil
		}
		if d.Type().IsRegular() {
			n++
		}
		return nil
	})
	return n
}

// walkSkipped: hidden entries and the ignore globs without "/" (node_modules…).
func walkSkipped(s Settings, name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	for _, pat := range s.Ignores {
		if strings.Contains(pat, "/") {
			continue
		}
		if ok, _ := filepath.Match(pat, name); ok {
			return true
		}
	}
	return false
}

func commonDir(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	dirOf := func(p string) string {
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			return p
		}
		return filepath.Dir(p)
	}
	c := dirOf(paths[0])
	for _, p := range paths[1:] {
		d := dirOf(p)
		for !within(d, c) {
			parent := filepath.Dir(c)
			if parent == c {
				return c
			}
			c = parent
		}
	}
	return c
}

func containsStr(xs []string, v string) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

// runOnDemand indexes plan.need synchronously (no vectors; the background
// worker adds them) within the limits; the rest goes to the background
// queue. Returns files indexed now and files left to the background.
func (m *Mind) runOnDemand(ctx context.Context, pl onDemandPlan, onProg func(IndexProgress)) (int, int) {
	if len(pl.roots) > 0 {
		var outside []string
		for _, r := range pl.roots {
			if ai, _, _ := m.allowedReal(r); ai && !m.InScope(r) {
				outside = append(outside, r)
			}
		}
		m.addExtraRoots(outside)
	}
	if len(pl.need) == 0 {
		return 0, 0
	}
	total := len(pl.need)
	now := pl.need
	var later []string
	if len(now) > OnDemandMaxFiles {
		now, later = pl.need[:OnDemandMaxFiles], pl.need[OnDemandMaxFiles:]
	}
	start := time.Now()
	done := 0
	prog := func(cur string, bgN int) {
		if onProg != nil {
			onProg(IndexProgress{Done: done, Total: total, Current: cur, Background: bgN})
		}
	}
	for i, p := range now {
		if ctx.Err() != nil {
			later = append(append([]string(nil), now[i:]...), later...)
			break
		}
		if time.Since(start) > OnDemandBudget {
			later = append(append([]string(nil), now[i:]...), later...)
			break
		}
		prog(filepath.Base(p), 0)
		m.indexPassageFileOpt(ctx, p, false)
		done++
	}
	for _, p := range now[:done] { // vectors later, in the background
		m.ps.mu.RLock()
		meta := m.ps.files[p]
		noVec := meta != nil && meta.NoVec
		m.ps.mu.RUnlock()
		if noVec {
			m.ps.q.push(p, PriorityBacklog)
		}
	}
	for _, p := range later {
		m.ps.q.push(p, PriorityNew)
	}
	prog("", len(later))
	m.ps.save(false)
	m.emitIndex()
	return done, len(later)
}

// ------------------------------------------------------------- file names

// namedFiles returns the files the question explicitly names (best first,
// ≤ maxNamedTargets). Only strong signals make a file the exclusive subject
// of the question (B2-11):
//   - a name in quotes ("Offer", «notes.txt», “Zpráva”): the whole name, its
//     stem, or all of its stem's words;
//   - a token that looks like a file name with an extension and equals the
//     name of a candidate ("what's in notes.txt").
//
// A bare word that merely equals a file's base name ("budget" for
// Budget.txt) is not enough: it only raises that file's rank
// (fileNameBoost). Attachments and an explicit file scope are handled by the
// caller (they are the subject by definition).
func namedFiles(q string, cands []string) []string {
	qf := Fold(q)
	quoted := quotedNames(q)
	if len(quoted) == 0 && len(extensionTokens(qf)) == 0 {
		return nil
	}
	type hit struct {
		p     string
		score float64
	}
	var hits []hit
	for _, p := range cands {
		base := filepath.Base(p)
		nf := Fold(base)
		best := 0.0
		if hasExtension(nf) && containsWord(qf, nf) {
			best = 2 // the whole name, extension included, is in the question
		}
		for _, qs := range quoted {
			if s := nameScore(qs, ContentTokens(qs), base); s > best {
				best = s
			}
			if qs == nf && best < 2 {
				best = 2
			}
			if len([]rune(qs)) >= 3 && best < 1.5 && containsWord(strings.TrimSuffix(nf, "."+extOf(base)), qs) {
				best = 1.5 // a quoted part of the name
			}
		}
		if best > 0 {
			hits = append(hits, hit{p, best})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		bi, bj := len(filepath.Base(hits[i].p)), len(filepath.Base(hits[j].p))
		if bi != bj {
			return bi > bj // the more specific name
		}
		return hits[i].p < hits[j].p
	})
	var out []string
	for _, h := range hits {
		if len(out) >= maxNamedTargets || (len(out) > 0 && h.score < hits[0].score*0.8) {
			break
		}
		out = append(out, h.p)
	}
	return out
}

// quoteRe finds quoted text: "…", “…”, „…“, «…», ‘…’, '…' (the single
// straight quote only when it is not an apostrophe inside a word).
var quoteRe = regexp.MustCompile(`"([^"\n]{1,120})"|“([^”\n]{1,120})”|„([^“”\n]{1,120})[“”]|«([^»\n]{1,120})»|‘([^’\n]{1,120})’|(?:^|[\s(\[])'([^'\n]{1,120})'`)

// quotedNames returns the folded quoted parts of q.
func quotedNames(q string) []string {
	var out []string
	for _, m := range quoteRe.FindAllStringSubmatch(q, 8) {
		for _, g := range m[1:] {
			if g = strings.TrimSpace(g); g != "" {
				out = append(out, Fold(g))
			}
		}
	}
	return out
}

var extTokenRe = regexp.MustCompile(`[\p{L}\p{N}_\-+()&.]+\.[\p{L}\p{N}]{1,5}`)

// extensionTokens returns tokens of the (folded) question that look like a
// file name with an extension; names with spaces are matched whole by the
// caller through containsWord on the candidate name.
func extensionTokens(qf string) []string {
	var out []string
	for _, t := range extTokenRe.FindAllString(qf, 8) {
		out = append(out, strings.Trim(t, ".-+()&"))
	}
	return out
}

func hasExtension(nf string) bool {
	i := strings.LastIndex(nf, ".")
	return i > 0 && i < len(nf)-1 && len(nf)-i-1 <= 5
}

// nameScore: 0 = not named; higher = more certain.
func nameScore(qf string, qt []string, name string) float64 {
	nf := Fold(name)
	stem := nf
	if i := strings.LastIndex(nf, "."); i > 0 {
		stem = nf[:i]
	}
	if len([]rune(stem)) >= 3 && containsWord(qf, nf) {
		return 2
	}
	if len([]rune(stem)) >= 4 && containsWord(qf, stem) {
		return 1.8
	}
	// the stem's words of ≥ 3 letters must all be in the question (one may
	// be missing when the name has ≥ 4 of them): "payroll go-live with Examplecorp"
	// does not name "Examplecorp Go-Live Minutes.docx", "the go-live minutes from
	// Examplecorp" does
	var st []string
	for _, x := range ContentTokens(stem) {
		if len([]rune(x)) >= 3 {
			st = append(st, x)
		}
	}
	if len(st) == 0 {
		return 0
	}
	matched, sig := 0, 0
	for _, s := range st {
		for _, t := range qt {
			if tokenMatch(s, t) {
				matched++
				if len([]rune(s)) >= 3 && !allDigits(s) {
					sig++
				}
				break
			}
		}
	}
	if sig == 0 {
		return 0
	}
	if len(st) == 1 && len([]rune(st[0])) < 4 {
		return 0
	}
	if matched == len(st) || (len(st) >= 4 && matched >= len(st)-1) {
		return float64(matched) / float64(len(st))
	}
	return 0
}

// containsWord: needle occurs in hay at word boundaries.
func containsWord(hay, needle string) bool {
	if needle == "" {
		return false
	}
	for i := 0; ; {
		j := strings.Index(hay[i:], needle)
		if j < 0 {
			return false
		}
		a, b := i+j, i+j+len(needle)
		okA := a == 0 || !isWordByte(hay[a-1])
		okB := b == len(hay) || !isWordByte(hay[b])
		if okA && okB {
			return true
		}
		i = a + 1
		if i >= len(hay) {
			return false
		}
	}
}

func isWordByte(c byte) bool {
	return c >= 0x80 || c == '_' || unicode.IsLetter(rune(c)) || unicode.IsDigit(rune(c))
}

func allDigits(s string) bool {
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return s != ""
}

func tokenMatch(a, b string) bool {
	if a == b || sameWordForm(a, b) { // forms of one word (E4): "Rechnungen" names "Rechnung.pdf"
		return true
	}
	la, lb := len([]rune(a)), len([]rune(b))
	if la >= 4 && lb >= 4 && (strings.HasPrefix(a, b) || strings.HasPrefix(b, a)) {
		return true
	}
	if la >= 5 && lb >= 5 && !allDigits(a) && levenshtein1(a, b) {
		return true
	}
	return false
}

// levenshtein1: edit distance ≤ 1.
func levenshtein1(a, b string) bool {
	ra, rb := []rune(a), []rune(b)
	if len(ra) < len(rb) {
		ra, rb = rb, ra
	}
	if len(ra)-len(rb) > 1 {
		return false
	}
	i, j, edits := 0, 0, 0
	for i < len(ra) && j < len(rb) {
		if ra[i] == rb[j] {
			i++
			j++
			continue
		}
		edits++
		if edits > 1 {
			return false
		}
		if len(ra) == len(rb) {
			i++
			j++
		} else {
			i++
		}
	}
	return edits+(len(ra)-i)+(len(rb)-j) <= 1
}

// fileNameBoost multiplies the score of passages from files whose name
// contains query terms. A bare word that equals a file name only raises that
// file's rank: ×1.01 per term, ≤ ×1.03, less than the gap between two
// neighbouring ranks, so it settles near-ties but never pushes a better
// answer down (B2-11).
func fileNameBoost(name string, tm *termMatcher) float64 {
	if tm == nil || len(tm.exact) == 0 {
		return 1
	}
	nf := Fold(name)
	if i := strings.LastIndex(nf, "."); i > 0 {
		nf = nf[:i]
	}
	n := 0
	seen := map[string]bool{}
	for _, t := range ContentTokens(nf) {
		// a word of the name that is a question word or one of its forms (E4)
		if !seen[t] && len([]rune(t)) >= 3 && !allDigits(t) && tm.match(t) {
			seen[t] = true
			n++
		}
	}
	if n == 0 {
		return 1
	}
	return min(1.03, 1+0.01*float64(n))
}

// ------------------------------------------------------------- explanations

// emptyExplanation explains why an answer has no sources (and what to do).
func (m *Mind) emptyExplanation(sc ChatScope, pl onDemandPlan, targets []string, background int, off int) (string, string, []ChatAction) {
	ps := m.passages()
	var actions []ChatAction
	indexAction := func() {
		if pl.folder != "" {
			if ai, _, _ := m.allowedReal(pl.folder); ai {
				actions = append(actions, ChatAction{Action: "index-folder", Path: pl.folder, Label: "Index this folder"})
			}
		}
	}
	// a folder (or every selected item) that is off
	if len(pl.offRoots) > 0 && len(pl.offRoots) == len(pl.roots) {
		if sc.Kind == "folder" {
			return "This folder is set to Off in Strom's privacy settings, so Strom doesn't read its files. Change it in Settings › Intelligence › Privacy (or in the folder's Get Info) to ask about it.", "off", nil
		}
		return "These items are in a folder set to Off in Strom's privacy settings, so Strom doesn't read them.", "off", nil
	}
	// the files the question is about
	var why []string
	kind := ""
	for _, p := range targets {
		name := filepath.Base(p)
		if ai, _, linked := m.allowedReal(p); !ai {
			if linked {
				why = append(why, name+" is a link into a folder set to Off in Strom's privacy settings, so Strom doesn't read it.")
				kind = "off"
				continue
			}
			why = append(why, name+" is in a folder set to Off in Strom's privacy settings, so Strom doesn't read it.")
			kind = "off"
			continue
		}
		if containsStr(pl.unsupported, p) {
			ext := extOf(p)
			if ext == "" {
				why = append(why, "Strom can't read the contents of "+name+" (unknown file type).")
			} else {
				why = append(why, "Strom can't read the contents of "+name+" (."+ext+" files aren't supported).")
			}
			kind = "unsupported"
			continue
		}
		ps.mu.RLock()
		f := ps.failed[p]
		meta := ps.files[p]
		ps.mu.RUnlock()
		switch {
		case f != nil && isNoText(f.Reason):
			why = append(why, "No text found in "+name+" — it may be a scanned PDF or an image without a text layer.")
			kind = "notext"
		case f != nil:
			why = append(why, "Strom couldn't read "+name+" ("+f.Reason+").")
			kind = "unreadable"
		case meta != nil && meta.N == 0:
			why = append(why, "No text found in "+name+".")
			kind = "notext"
		case meta == nil && background > 0:
			why = append(why, "Strom is still reading "+name+" — ask again in a moment.")
			kind = "pending"
		}
	}
	if len(why) > 0 {
		if kind == "pending" {
			indexAction()
		}
		return strings.Join(why, " "), kind, actions
	}
	if background > 0 {
		indexAction()
		return "Strom is still reading " + strconv.Itoa(background) + " " + plural(background, "file", "files") + " here — ask again in a moment for a complete answer.", "pending", actions
	}
	if (sc.Kind == "folder" || sc.Kind == "selection") && len(pl.files) == 0 && len(pl.roots) > 0 {
		if off > 0 {
			return "The files here are in folders set to Off in Strom's privacy settings, so Strom doesn't read them.", "off", nil
		}
		// everything unreadable?
		return "There are no documents here that Strom can read (it reads PDF, Word, Excel, PowerPoint, OpenDocument, RTF, HTML, e-mail and text files).", "empty", nil
	}
	if sc.Kind == "folder" || sc.Kind == "selection" {
		failed, total := 0, 0
		ps.mu.RLock()
		var reasons []string
		for _, p := range pl.files {
			total++
			if f := ps.failed[p]; f != nil {
				failed++
				if len(reasons) < 2 {
					reasons = append(reasons, filepath.Base(p)+" ("+f.Reason+")")
				}
			}
		}
		ps.mu.RUnlock()
		if total > 0 && failed == total {
			return "Strom couldn't read the files here: " + strings.Join(reasons, ", ") + ".", "unreadable", nil
		}
	}
	indexAction()
	return NotFoundAnswer, "notfound", actions
}

func isNoText(reason string) bool {
	r := strings.ToLower(reason)
	return strings.Contains(r, "no text")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// ------------------------------------------------------------- suggestions

// ChatSuggestion is one entry of GET /api/mind/chat/suggestions.
type ChatSuggestion struct {
	Text  string    `json:"text"`
	Scope ChatScope `json:"scope"`
	Kind  string    `json:"kind"`            // generic | learned
	Fill  bool      `json:"fill,omitempty"`  // a template: put into the input, don't send ("…" marks the gap)
	Label string    `json:"label,omitempty"` // display label of the scope
}

// ChatSuggestions returns ≤ 4 deterministic suggestions for the empty chat:
// generic ones first, then ones learned from the user's own activity
// (selection, current folder, recently used files, top entities of the
// folder or of everything). Nothing from "off" folders or invisible paths.
func (m *Mind) ChatSuggestions(folder string, paths []string, vis Visible) []ChatSuggestion {
	models := m.getModels()
	ok := func(p string) bool {
		if p == "" || (vis != nil && !vis(p)) {
			return false
		}
		ai, _ := models.Allowed(p)
		return ai
	}
	if folder != "" {
		folder = filepath.Clean(folder)
		if !ok(folder) {
			folder = ""
		}
	}
	var sel []string
	for _, p := range paths {
		if p = filepath.Clean(p); filepath.IsAbs(p) && ok(p) {
			sel = append(sel, p)
		}
	}
	isDir := func(p string) bool { fi, err := os.Stat(p); return err == nil && fi.IsDir() }
	selScope := func(ps []string) ChatScope { return ChatScope{Kind: "selection", Paths: ps} }
	folderScope := ChatScope{Kind: "all"}
	if folder != "" {
		folderScope = ChatScope{Kind: "folder", Value: folder}
	}
	var generic, learned []ChatSuggestion
	seenText := map[string]bool{}
	add := func(list *[]ChatSuggestion, s ChatSuggestion) {
		if seenText[s.Text] {
			return
		}
		seenText[s.Text] = true
		*list = append(*list, s)
	}
	// generic
	switch {
	case len(sel) == 1 && !isDir(sel[0]):
		add(&generic, ChatSuggestion{Text: "Summarize this file", Scope: selScope(sel), Kind: "generic"})
	case len(sel) == 1:
		add(&generic, ChatSuggestion{Text: "What is this folder about?", Scope: selScope(sel), Kind: "generic"})
	case len(sel) > 1:
		add(&generic, ChatSuggestion{Text: "Summarize the selected files", Scope: selScope(sel), Kind: "generic"})
	case folder != "":
		add(&generic, ChatSuggestion{Text: "What is this folder about?", Scope: folderScope, Kind: "generic"})
	}
	add(&generic, ChatSuggestion{Text: "Find where … is mentioned", Scope: folderScope, Kind: "generic", Fill: true})

	// learned: recently used files (in the folder when one is shown and it has some)
	type rec struct {
		path string
		at   int64
		uses int
	}
	var recent, recentIn []rec
	type ent struct {
		name  string
		count int
		id    string
	}
	var ents, entsIn []ent
	m.mu.RLock()
	offFile := map[string]bool{}
	for _, n := range m.g.Nodes {
		if n.Kind != KindFile || n.Gone != 0 {
			continue
		}
		if !ok(n.Path) {
			offFile[n.ID] = true
			continue
		}
		if n.LastUsed > 0 {
			r := rec{n.Path, n.LastUsed, n.UseCount}
			recent = append(recent, r)
			if folder != "" && within(n.Path, folder) {
				recentIn = append(recentIn, r)
			}
		}
	}
	for _, n := range m.g.Nodes {
		if n.Kind != KindEntity || n.Hidden || n.Type == TypeYear || n.Type == TypeDoctype {
			continue
		}
		files := m.g.filesOf(n.ID, 0)
		cnt, cntIn, tainted := 0, 0, false
		for _, f := range files {
			if offFile[f] {
				tainted = true // learned (also) from an off folder: never suggest it
				break
			}
			fn := m.g.Nodes[f]
			if fn == nil || !ok(fn.Path) {
				continue
			}
			cnt++
			if folder != "" && within(fn.Path, folder) {
				cntIn++
			}
		}
		if tainted || cnt < 2 || len([]rune(n.DisplayName())) < 2 {
			continue
		}
		ents = append(ents, ent{n.DisplayName(), cnt, n.ID})
		if cntIn >= 2 {
			entsIn = append(entsIn, ent{n.DisplayName(), cntIn, n.ID})
		}
	}
	m.mu.RUnlock()
	byRecent := func(rs []rec) {
		sort.Slice(rs, func(i, j int) bool {
			if rs[i].at != rs[j].at {
				return rs[i].at > rs[j].at
			}
			return rs[i].path < rs[j].path
		})
	}
	byCount := func(es []ent) {
		sort.Slice(es, func(i, j int) bool {
			if es[i].count != es[j].count {
				return es[i].count > es[j].count
			}
			return es[i].id < es[j].id
		})
	}
	byRecent(recent)
	byRecent(recentIn)
	byCount(ents)
	byCount(entsIn)
	rs := recent
	if folder != "" {
		rs = recentIn // a folder is shown: learn from what's used there
	}
	es := ents
	if folder != "" {
		es = entsIn
	}
	if folder != "" && len(sel) == 0 {
		name := filepath.Base(folder)
		if name != "" && name != "/" && name != "." {
			add(&learned, ChatSuggestion{Text: "What's in " + name + "?", Scope: folderScope, Kind: "learned", Label: name})
		}
	}
	for _, r := range rs {
		if len(sel) == 1 && r.path == sel[0] {
			continue
		}
		if _, err := os.Stat(r.path); err != nil {
			continue
		}
		name := filepath.Base(r.path)
		add(&learned, ChatSuggestion{Text: "Summarize " + name, Scope: selScope([]string{r.path}), Kind: "learned", Label: name})
		break
	}
	if len(es) > 0 {
		add(&learned, ChatSuggestion{Text: "What do my files say about " + es[0].name + "?", Scope: folderScope, Kind: "learned"})
	}
	// ≤ 4: at least one generic, generic first
	maxLearned := 4 - min(len(generic), 2)
	if len(learned) > maxLearned {
		learned = learned[:maxLearned]
	}
	out := append(generic, learned...)
	if len(out) > 4 {
		out = out[:4]
	}
	return out
}

// ------------------------------------------------------------- attachments

// AttachmentInfo describes a file or folder attached to the chat (chip).
type AttachmentInfo struct {
	Path     string `json:"path"`
	Name     string `json:"name"`
	IsDir    bool   `json:"isDir"`
	Files    int    `json:"files"`    // files inside (folders, recursive, bounded)
	Readable int    `json:"readable"` // of those, files Strom can read the text of
	More     bool   `json:"more"`     // the count stopped at the limit
	Off      bool   `json:"off"`      // privacy Off: never read
}

// AttachmentInfo counts the (readable) files of an attachment; names only,
// nothing is read.
func (m *Mind) AttachmentInfo(p string) (AttachmentInfo, error) {
	p = filepath.Clean(p)
	fi, err := os.Stat(p)
	if err != nil {
		return AttachmentInfo{}, ErrNotFound
	}
	_, ost := m.getExtractors()
	ai, _, _ := m.allowedReal(p)
	info := AttachmentInfo{Path: p, Name: filepath.Base(p), IsDir: fi.IsDir(), Off: !ai}
	if !fi.IsDir() {
		info.Files = 1
		if PassageExtractable(extOf(p), ost != nil) {
			info.Readable = 1
		}
		return info, nil
	}
	set := m.GetSettings()
	start := time.Now()
	filepath.WalkDir(p, func(x string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() && x != p {
				return filepath.SkipDir
			}
			return nil
		}
		if info.Files >= onDemandWalkFiles || time.Since(start) > onDemandWalkBudget {
			info.More = true
			return filepath.SkipAll
		}
		if x != p && walkSkipped(set, d.Name()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() {
			info.Files++
			if PassageExtractable(extOf(x), ost != nil) {
				info.Readable++
			}
		}
		return nil
	})
	return info, nil
}
