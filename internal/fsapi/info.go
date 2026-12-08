package fsapi

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type infoResp struct {
	Entry     Entry `json:"entry"`
	Items     int64 `json:"items"`
	Size      int64 `json:"size"`
	Truncated bool  `json:"truncated"`
	// Stored says where the item's data lives (storage.go).
	Stored storedDesc `json:"stored"`
}

func (a *API) info(w http.ResponseWriter, r *http.Request) {
	p, err := a.queryPath(r)
	if err != nil {
		fail(w, err)
		return
	}
	if a.archInfo(w, p) {
		return
	}
	resp, err := boundedFor(a, r.Context(), p, func() (infoResp, error) {
		if _, err := os.Lstat(p); err != nil {
			return infoResp{}, err
		}
		e := makeEntry(filepath.Dir(p), filepath.Base(p))
		e.Path = p
		if e.Cloud == "" && a.inCloudDrive(p) {
			e.Cloud = cloudLocal
		}
		k, l := a.newStorageClassifier().classify(p, e.Cloud == cloudNotDownloaded, e.IsSymlink)
		e.Storage = k
		resp := infoResp{Entry: e, Stored: storedDesc{Kind: "local"}}
		if k != "" {
			resp.Stored = storedDesc{Kind: k, Label: l}
		}
		fi, err := os.Stat(p) // the requested item itself may be a symlink
		if err == nil && fi.IsDir() {
			resp.Items, resp.Size, resp.Truncated = dirUsage(r.Context(), p, a.opts.InfoBudget)
		} else {
			resp.Items = 1
			if err == nil {
				resp.Size = fi.Size()
			}
		}
		return resp, nil
	})
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// dirUsage counts all items below root (files, dirs, symlinks, package
// contents) and sums the sizes of regular files. Symlinks are counted but
// never followed. Unreadable subdirectories are skipped. It stops with
// truncated=true when budget elapses or ctx is cancelled.
func dirUsage(ctx context.Context, root string, budget time.Duration) (items, size int64, truncated bool) {
	deadline := time.Now().Add(budget)
	stack := []string{root}
	for len(stack) > 0 {
		dir := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if time.Now().After(deadline) || ctx.Err() != nil {
			return items, size, true
		}
		f, err := os.Open(dir)
		if err != nil {
			continue
		}
		for {
			batch, err := f.ReadDir(512)
			for _, de := range batch {
				items++
				t := de.Type()
				switch {
				case t.IsDir():
					stack = append(stack, filepath.Join(dir, de.Name()))
				case t.IsRegular():
					if fi, err := de.Info(); err == nil {
						size += fi.Size()
					}
				}
			}
			if err != nil || len(batch) == 0 {
				break
			}
			if time.Now().After(deadline) {
				f.Close()
				return items, size, true
			}
		}
		f.Close()
	}
	return items, size, false
}
