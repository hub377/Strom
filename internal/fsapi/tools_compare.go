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

// walk compares directory l and r (both existing) at relative path rel.
func (s *cmpState) walk(l, r, rel string) {
	ln, rn := s.cmpNames(l), s.cmpNames(r)
	names := make([]string, 0, len(ln)+len(rn))
	for n := range ln {
		names = append(names, n)
	}
	for n := range rn {
		if !ln[n] {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	for _, n := range names {
		if s.ctx.Err() != nil || s.truncated {
			s.truncated = true
			return
		}
		itemRel := path.Join(rel, n)
		var le, re *Entry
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
				s.walk(filepath.Join(l, n), filepath.Join(r, n), itemRel)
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
