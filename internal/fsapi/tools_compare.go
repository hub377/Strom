package fsapi

// POST /api/compare — compare two folders (feature F).

import (
	"context"
	"crypto/sha256"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		post("/api/compare", a.compare)
	})
}

const (
	cmpTolerance = 2 * time.Second // FAT / zip timestamp granularity
	cmpMaxItems  = 100000
)

// cmpBudget bounds the whole comparison (tests may lower it).
var cmpBudget = 60 * time.Second

type cmpItem struct {
	Rel    string `json:"rel"`
	Left   *Entry `json:"left"`
	Right  *Entry `json:"right"`
	Status string `json:"status"`
}

type cmpReq struct {
	Left      string `json:"left"`
	Right     string `json:"right"`
	Recursive *bool  `json:"recursive"`
	Content   bool   `json:"content"`
	Hidden    bool   `json:"hidden"`
}

func (a *API) compare(w http.ResponseWriter, r *http.Request) {
	var req cmpReq
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	left, err := a.cleanPath(req.Left)
	if err != nil {
		fail(w, err)
		return
	}
	right, err := a.cleanPath(req.Right)
	if err != nil {
		fail(w, err)
		return
	}
	if toolsInArchive(left) || toolsInArchive(right) {
		writeErr(w, http.StatusBadRequest, toolsMsgArchiveUnsupp)
		return
	}
	for _, d := range []string{left, right} {
		if err := requireDir(d); err != nil {
			fail(w, err)
			return
		}
	}
	recursive := req.Recursive == nil || *req.Recursive
	items, truncated, skipped := compareDirsEx(r.Context(), left, right, recursive, req.Content, req.Hidden, cmpBudget)
	if r.Context().Err() != nil {
		return
	}
	resp := map[string]any{"items": items, "truncated": truncated, "skippedCloud": skipped}
	if skipped > 0 {
		resp["skippedNote"] = skippedCloudText(skipped)
	}
	writeJSON(w, http.StatusOK, resp)
}

type cmpState struct {
	ctx       context.Context
	content   bool
	hidden    bool
	recursive bool
	items     []cmpItem
	truncated bool
	// skippedCloud counts files whose content was not compared because
	// they are cloud-only (A-01).
	skippedCloud int
}

func compareDirs(ctx context.Context, left, right string, recursive, content, hidden bool, budget time.Duration) ([]cmpItem, bool) {
	items, truncated, _ := compareDirsEx(ctx, left, right, recursive, content, hidden, budget)
	return items, truncated
}

func compareDirsEx(ctx context.Context, left, right string, recursive, content, hidden bool, budget time.Duration) ([]cmpItem, bool, int) {
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	s := &cmpState{ctx: ctx, content: content, hidden: hidden, recursive: recursive}
	s.walk(left, right, "")
	sort.Slice(s.items, func(i, j int) bool { return s.items[i].Rel < s.items[j].Rel })
	if s.items == nil {
		s.items = []cmpItem{}
	}
	return s.items, s.truncated, s.skippedCloud
}

// cmpNames lists dir's entry names (hidden filtered). Missing dir → none.
func (s *cmpState) cmpNames(dir string) map[string]bool {
	out := map[string]bool{}
	if dir == "" {
		return out
	}
	des, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, de := range des {
		if !s.hidden && strings.HasPrefix(de.Name(), ".") {
			continue
		}
		// Strom's own temp names (a copy still being written, a staged
		// extraction): never compared, copied or deleted by a sync
		if strings.HasPrefix(de.Name(), ".strom-") {
			continue
		}
		if de.Name() == ".DS_Store" {
			continue
		}
		out[de.Name()] = true
	}
	return out
}

func (s *cmpState) add(it cmpItem) bool {
	if len(s.items) >= cmpMaxItems {
		s.truncated = true
		return false
	}
	s.items = append(s.items, it)
	return true
}

// fileKey identifies a file system object (device and inode).
type fileKey struct{ dev, ino uint64 }

func fileKeyOf(fi os.FileInfo) (fileKey, bool) {
	if fi == nil {
		return fileKey{}, false
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return fileKey{}, false
	}
	return fileKey{uint64(st.Dev), uint64(st.Ino)}, true
}

// cmpTwin is a left name and a different right name that are one item: a
// volume that ignores case or Unicode normalisation (APFS, HFS+, exFAT)
// resolves "Report.pdf" to "report.pdf". rel is the name both sides resolve.
type cmpTwin struct{ left, right, rel string }

// twins pairs names listed on one side only with names listed on the other
// side only when one side resolves both to the same item. Unpaired, a
// case-only rename looked like one item only on the left and another only
// on the right, and a mirror sync deleted the backup's only copy. Pairs are
// keyed by rel; a twin's names are taken out of ln and rn.
func (s *cmpState) twins(l, r string, ln, rn map[string]bool) map[string]cmpTwin {
	var onlyL, onlyR []string
	for n := range ln {
		if !rn[n] {
			onlyL = append(onlyL, n)
		}
	}
	for n := range rn {
		if !ln[n] {
			onlyR = append(onlyR, n)
		}
	}
	if len(onlyL) == 0 || len(onlyR) == 0 || l == "" || r == "" {
		return nil
	}
	sort.Strings(onlyL)
	sort.Strings(onlyR)
	index := func(dir string, names []string) map[fileKey]string {
		m := map[fileKey]string{}
		for _, n := range names {
			if fi, err := os.Lstat(filepath.Join(dir, n)); err == nil {
				if k, ok := fileKeyOf(fi); ok {
					m[k] = n
				}
			}
		}
		return m
	}
	out := map[string]cmpTwin{}
	// pair looks up the names probe (only on the other side) in dir, whose
	// own unmatched names are own; a hit that is one of those is a twin.
	pair := func(dir string, probe, own []string, leftProbe bool) {
		var byKey map[fileKey]string // built on the first hit only
		for _, n := range probe {
			if !ln[n] && !rn[n] {
				continue // paired already
			}
			fi, err := os.Lstat(filepath.Join(dir, n))
			if err != nil {
				continue // the usual case: no such name here
			}
			if byKey == nil {
				byKey = index(dir, own)
			}
			k, ok := fileKeyOf(fi)
			m, found := byKey[k]
			if !ok || !found || m == n || (!ln[m] && !rn[m]) {
				continue
			}
			tw := cmpTwin{left: n, right: m, rel: n}
			if !leftProbe {
				tw = cmpTwin{left: m, right: n, rel: n}
			}
			out[tw.rel] = tw
			delete(ln, tw.left)
			delete(rn, tw.right)
		}
	}
	// does the right side resolve a left name to a right-only item, or the
	// left side a right name to a left-only item?
	pair(r, onlyL, onlyR, true)
	pair(l, onlyR, onlyL, false)
	return out
}

// walk compares directory l and r (both existing) at relative path rel.
func (s *cmpState) walk(l, r, rel string) {
	ln, rn := s.cmpNames(l), s.cmpNames(r)
	tw := s.twins(l, r, ln, rn)
	names := make([]string, 0, len(ln)+len(rn)+len(tw))
	for n := range ln {
		names = append(names, n)
	}
	for n := range rn {
		if !ln[n] {
			names = append(names, n)
		}
	}
	for n := range tw {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if s.ctx.Err() != nil || s.truncated {
			s.truncated = true
			return
		}
		itemRel := path.Join(rel, n)
		ldir, rdir := filepath.Join(l, n), filepath.Join(r, n)
		var le, re *Entry
		if t, ok := tw[n]; ok {
			e, f := makeEntry(l, t.left), makeEntry(r, t.right)
			le, re = &e, &f
			ldir, rdir = filepath.Join(l, t.left), filepath.Join(r, t.right)
		}
		if ln[n] {
			e := makeEntry(l, n)
			le = &e
		}
		if rn[n] {
			e := makeEntry(r, n)
			re = &e
		}
		switch {
		case le == nil:
			s.add(cmpItem{Rel: itemRel, Right: re, Status: "only-right"})
		case re == nil:
			s.add(cmpItem{Rel: itemRel, Left: le, Status: "only-left"})
		case le.IsDir && re.IsDir:
			if s.recursive && !le.IsSymlink && !re.IsSymlink {
				s.walk(ldir, rdir, itemRel)
			} else {
				// contents not compared
				s.add(cmpItem{Rel: itemRel, Left: le, Right: re, Status: "same"})
			}
		case le.IsDir != re.IsDir:
			s.add(cmpItem{Rel: itemRel, Left: le, Right: re, Status: "differ"})
		default:
			s.add(cmpItem{Rel: itemRel, Left: le, Right: re, Status: s.fileStatus(le, re)})
		}
	}
}

func (s *cmpState) fileStatus(le, re *Entry) string {
	dt := time.Duration(le.Mtime-re.Mtime) * time.Millisecond
	sameTime := dt <= cmpTolerance && dt >= -cmpTolerance
	sameSize := le.Size == re.Size
	if s.content && sameSize && !le.IsPackage && !re.IsPackage {
		if le.Cloud == cloudNotDownloaded || re.Cloud == cloudNotDownloaded {
			s.skippedCloud++
		}
		eq, err := cmpSameContent(s.ctx, le.Path, re.Path)
		if err == nil {
			if eq {
				return "same"
			}
			if sameTime {
				return "differ"
			}
		}
	}
	switch {
	case sameTime && sameSize:
		return "same"
	case sameTime:
		return "differ"
	case dt > 0:
		return "newer-left"
	default:
		return "newer-right"
	}
}

func cmpSameContent(ctx context.Context, a, b string) (bool, error) {
	ha, err := toolsHashFile(ctx, a, sha256.New)
	if err != nil {
		return false, err
	}
	hb, err := toolsHashFile(ctx, b, sha256.New)
	if err != nil {
		return false, err
	}
	return ha == hb, nil
}
