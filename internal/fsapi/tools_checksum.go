package fsapi

// POST /api/checksum — MD5 / SHA-1 / SHA-256 of files (feature H).

import (
	"context"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"hash"
	"io"
	"net/http"
	"os"
	"strings"

	"strom/internal/platform"
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		post("/api/checksum", a.checksum)
	})
}

type ckResult struct {
	Path  string `json:"path"`
	Hash  string `json:"hash"`
	Error string `json:"error,omitempty"`
}

func ckNewHash(algo string) (func() hash.Hash, bool) {
	switch strings.ToLower(strings.TrimSpace(algo)) {
	case "md5":
		return md5.New, true
	case "sha1", "sha-1":
		return sha1.New, true
	case "", "sha256", "sha-256":
		return sha256.New, true
	}
	return nil, false
}

// toolsHashFile streams the regular file p through h and returns hex.
func toolsHashFile(ctx context.Context, p string, mk func() hash.Hash) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return "", err
	}
	if fi.IsDir() {
		return "", badRequest("Not a file: %s", p)
	}
	if platform.IsDataless(fi) { // A-01: never download to hash
		return "", errCloudOnly
	}
	if !fi.Mode().IsRegular() {
		return "", badRequest("Not a regular file: %s", p)
	}
	h := mk()
	if _, err := io.Copy(h, toolsCtxReader{ctx, f}); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (a *API) checksum(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Paths []string `json:"paths"`
		Algo  string   `json:"algo"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	mk, ok := ckNewHash(req.Algo)
	if !ok {
		writeErr(w, http.StatusBadRequest, "Unknown algorithm: "+req.Algo+" (md5, sha1, sha256)")
		return
	}
	if len(req.Paths) == 0 {
		writeErr(w, http.StatusBadRequest, "Paths are missing")
		return
	}
	paths := make([]string, len(req.Paths))
	for i, p := range req.Paths {
		cp, err := a.cleanPath(p)
		if err != nil {
			fail(w, err)
			return
		}
		if toolsInArchive(cp) {
			writeErr(w, http.StatusBadRequest, toolsMsgArchiveUnsupp)
			return
		}
		paths[i] = cp
	}
	results := make([]ckResult, len(paths))
	for i, p := range paths {
		results[i].Path = p
		h, err := toolsHashFile(r.Context(), p, mk)
		if err != nil {
			if r.Context().Err() != nil {
				return // client gone
			}
			results[i].Error = errMessage(err)
			continue
		}
		results[i].Hash = h
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}
