package fsapi

// POST /api/duplicates — find duplicate files below a folder (feature G).
// Files are bucketed by size, then by SHA-256 of the first 64 KiB, then by
// full SHA-256. Symlinks and package contents are skipped.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"strom/internal/platform"
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		post("/api/duplicates", a.duplicates)
	})
}

// dupBudget is the scan time budget (tests may lower it).
var dupBudget = 60 * time.Second

// dupMaxFiles caps the number of files considered.
const dupMaxFiles = 500000

const dupPartial = 64 << 10

type dupGroup struct {
	Size  int64    `json:"size"`
	Hash  string   `json:"hash"`
	Paths []string `json:"paths"`
}

type dupFile struct {
	path string
	size int64
	dev  uint64
	ino  uint64
}

func (a *API) duplicates(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path    string `json:"path"`
		Hidden  bool   `json:"hidden"`
		MinSize *int64 `json:"minSize"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	root, err := a.cleanPath(req.Path)
	if err != nil {
		fail(w, err)
		return
	}
	if toolsInArchive(root) {
		writeErr(w, http.StatusBadRequest, toolsMsgArchiveUnsupp)
		return
	}
	if err := requireDir(root); err != nil {
		fail(w, err)
		return
	}
	minSize := int64(1)
	if req.MinSize != nil && *req.MinSize > 1 {
		minSize = *req.MinSize
	}
	groups, scanned, truncated, skipped := findDuplicatesEx(r.Context(), root, req.Hidden, minSize, dupBudget)
	if r.Context().Err() != nil {
		return
	}
	resp := map[string]any{"groups": groups, "scanned": scanned, "truncated": truncated, "skippedCloud": skipped}
	if skipped > 0 {
		resp["skippedNote"] = skippedCloudText(skipped) // A-01
	}
	writeJSON(w, http.StatusOK, resp)
}

func findDuplicates(ctx context.Context, root string, hidden bool, minSize int64, budget time.Duration) ([]dupGroup, int, bool) {
	g, s, t, _ := findDuplicatesEx(ctx, root, hidden, minSize, budget)
	return g, s, t
}

// findDuplicatesEx also returns how many cloud-only files were skipped
// (never read, A-01).
func findDuplicatesEx(ctx context.Context, root string, hidden bool, minSize int64, budget time.Duration) ([]dupGroup, int, bool, int) {
	skippedCloud := 0
	deadline := time.Now().Add(budget)
	ctx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	truncated := false
	scanned := 0
	bySize := map[int64][]dupFile{}

	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			truncated = true
			return fs.SkipAll
		}
		if err != nil {
			if d != nil && d.IsDir() && p != root {
				return fs.SkipDir
			}
			return nil
		}
		name := d.Name()
		if p != root {
			if !hidden && strings.HasPrefix(name, ".") {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() && isPackageName(name) {
				return fs.SkipDir
			}
		}
		if d.IsDir() || !d.Type().IsRegular() { // symlinks, devices, ...
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if platform.IsDataless(info) {
			skippedCloud++
			return nil
		}
		scanned++
		if scanned > dupMaxFiles {
			truncated = true
			return fs.SkipAll
		}
		if info.Size() < minSize {
			return nil
		}
		f := dupFile{path: p, size: info.Size()}
		if st, ok := info.Sys().(*syscall.Stat_t); ok {
			f.dev, f.ino = uint64(st.Dev), uint64(st.Ino)
		}
		bySize[f.size] = append(bySize[f.size], f)
		return nil
	})

	var groups []dupGroup
	sizes := make([]int64, 0, len(bySize))
	for s, list := range bySize {
		if len(list) > 1 {
			sizes = append(sizes, s)
		}
	}
	sort.Slice(sizes, func(i, j int) bool { return sizes[i] > sizes[j] })

	for _, size := range sizes {
		files := dupUniqueInodes(bySize[size])
		if len(files) < 2 {
			continue
		}
		if ctx.Err() != nil {
			truncated = true
			break
		}
		// partial hash
		byPartial := map[string][]dupFile{}
		for _, f := range files {
			h, err := dupHash(ctx, f.path, dupPartial)
			if err != nil {
				continue
			}
			byPartial[h] = append(byPartial[h], f)
		}
		for ph, cand := range byPartial {
			if len(cand) < 2 {
				continue
			}
			byFull := map[string][]string{}
			if size <= dupPartial {
				for _, f := range cand {
					byFull[ph] = append(byFull[ph], f.path)
				}
			} else {
				for _, f := range cand {
					h, err := dupHash(ctx, f.path, -1)
					if err != nil {
						continue
					}
					byFull[h] = append(byFull[h], f.path)
				}
			}
			for h, paths := range byFull {
				if len(paths) < 2 {
					continue
				}
				sort.Strings(paths)
				groups = append(groups, dupGroup{Size: size, Hash: h, Paths: paths})
			}
		}
		if ctx.Err() != nil {
			truncated = true
			break
		}
	}
	sort.SliceStable(groups, func(i, j int) bool {
		if groups[i].Size != groups[j].Size {
			return groups[i].Size > groups[j].Size
		}
		return groups[i].Paths[0] < groups[j].Paths[0]
	})
	if groups == nil {
		groups = []dupGroup{}
	}
	return groups, scanned, truncated, skippedCloud
}

// dupUniqueInodes drops hard links to an already listed file.
func dupUniqueInodes(files []dupFile) []dupFile {
	seen := map[[2]uint64]bool{}
	out := files[:0:0]
	for _, f := range files {
		if f.ino != 0 {
			k := [2]uint64{f.dev, f.ino}
			if seen[k] {
				continue
			}
			seen[k] = true
		}
		out = append(out, f)
	}
	return out
}

// dupHash returns the SHA-256 of the first limit bytes (limit < 0: all).
func dupHash(ctx context.Context, p string, limit int64) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var rd io.Reader = toolsCtxReader{ctx, f}
	if limit >= 0 {
		rd = io.LimitReader(rd, limit)
	}
	h := sha256.New()
	if _, err := io.Copy(h, rd); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
