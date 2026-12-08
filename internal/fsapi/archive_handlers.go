package fsapi

// Read-only endpoint implementations for paths inside archives. Each
// function returns false when p is an ordinary path (the caller continues
// with the normal implementation) and true when it wrote a response.

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"strom/internal/platform"
	"sync"
	"time"
)

func archParent(ix *archIndex, n *archNode) string {
	if n == ix.root {
		return filepath.Dir(ix.ref.Archive)
	}
	return archVPath(ix.ref.Archive, strings.TrimPrefix(path.Dir("/"+n.inner), "/"))
}

func (a *API) archList(w http.ResponseWriter, r *http.Request, p string) bool {
	ix, n, ok, err := a.archLookup(p)
	if !ok {
		return false
	}
	if err != nil {
		fail(w, err)
		return true
	}
	defer ix.release()
	if !n.isDir {
		fail(w, badRequest("Not a folder: %s", p))
		return true
	}
	showHidden := queryBool(r, "hidden")
	if queryBool(r, "recursive") {
		limit, err := branchLimit(r)
		if err != nil {
			fail(w, err)
			return true
		}
		out := []branchEntry{}
		truncated := false
		var visit func(d *archNode, rel string)
		visit = func(d *archNode, rel string) {
			es := make([]*archNode, 0, len(d.children))
			for _, c := range d.children {
				if showHidden || !c.hidden() {
					es = append(es, c)
				}
			}
			sort.Slice(es, func(i, j int) bool { return lessName(es[i].name, es[j].name) })
			for _, c := range es {
				if truncated {
					return
				}
				if !c.isDir {
					if len(out) >= limit {
						truncated = true
						return
					}
					out = append(out, branchEntry{ix.entry(c), rel})
				}
			}
			for _, c := range es {
				if c.isDir && !truncated {
					visit(c, path.Join(rel, c.name))
				}
			}
		}
		visit(n, "")
		writeJSON(w, http.StatusOK, map[string]any{"path": ix.vpath(n), "parent": archParent(ix, n),
			"entries": out, "truncated": truncated, "recursive": true})
		return true
	}
	entries := make([]Entry, 0, len(n.children))
	for _, c := range n.children {
		if showHidden || !c.hidden() {
			entries = append(entries, ix.entry(c))
		}
	}
	sortEntries(entries)
	a.markStorage(entries) // an archive's items live where the archive does
	writeJSON(w, http.StatusOK, map[string]any{"path": ix.vpath(n), "parent": archParent(ix, n), "entries": entries,
		"stored": a.storedOf(ix.vpath(n), false)})
	return true
}

func (a *API) archTree(w http.ResponseWriter, r *http.Request, p string) bool {
	ix, n, ok, err := a.archLookup(p)
	if !ok {
		return false
	}
	if err != nil {
		fail(w, err)
		return true
	}
	defer ix.release()
	if !n.isDir {
		fail(w, badRequest("Not a folder: %s", p))
		return true
	}
	showHidden := queryBool(r, "hidden")
	children := []treeNode{}
	for _, c := range n.children {
		if !c.isDir || (!showHidden && c.hidden()) {
			continue
		}
		has := false
		for _, g := range c.children {
			if g.isDir && (showHidden || !g.hidden()) {
				has = true
				break
			}
		}
		children = append(children, treeNode{c.name, ix.vpath(c), has})
	}
	sort.SliceStable(children, func(i, j int) bool { return lessName(children[i].Name, children[j].Name) })
	writeJSON(w, http.StatusOK, map[string]any{"path": ix.vpath(n), "children": children})
	return true
}

func (a *API) archSearch(w http.ResponseWriter, r *http.Request, p, q string, showHidden bool, limit int) bool {
	ix, n, ok, err := a.archLookup(p)
	if !ok {
		return false
	}
	if err != nil {
		fail(w, err)
		return true
	}
	defer ix.release()
	ql := foldName(q)
	out := []Entry{}
	truncated := false
	n.walk(func(c *archNode) bool {
		if truncated || (c != n && !showHidden && c.hidden()) {
			return false
		}
		if c != n && strings.Contains(foldName(c.name), ql) {
			if len(out) >= limit {
				truncated = true
				return false
			}
			out = append(out, ix.entry(c))
		}
		return true
	})
	writeJSON(w, http.StatusOK, map[string]any{"path": ix.vpath(n), "q": q, "entries": out, "truncated": truncated, "engine": engineWalk})
	return true
}

func (a *API) archText(w http.ResponseWriter, p string, limit int) bool {
	ix, n, ok, err := a.archLookup(p)
	if !ok {
		return false
	}
	if err != nil {
		fail(w, err)
		return true
	}
	defer ix.release()
	rc, err := ix.open(n)
	if err != nil {
		fail(w, errArchive(err))
		return true
	}
	defer rc.Close()
	buf := make([]byte, max(limit, binarySniffLen)+1)
	cnt, err := io.ReadFull(rc, buf)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		fail(w, errArchive(err))
		return true
	}
	data := buf[:cnt]
	resp := textResp{Path: p, Encoding: "utf-8"}
	if looksBinary(data, cnt == len(buf)) {
		resp.Binary = true
		writeJSON(w, http.StatusOK, resp)
		return true
	}
	if len(data) > limit {
		data = trimPartialRune(data[:limit])
		resp.Truncated = true
	}
	resp.Text = string(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	writeJSON(w, http.StatusOK, resp)
	return true
}

func (a *API) archRaw(w http.ResponseWriter, r *http.Request, p string) bool {
	ix, n, ok, err := a.archLookup(p)
	if !ok {
		return false
	}
	if err != nil {
		fail(w, err)
		return true
	}
	defer ix.release()
	rs, cleanup, err := ix.seeker(n)
	if err != nil {
		fail(w, errArchive(err))
		return true
	}
	defer cleanup()
	ct := RawContentType(n.name)
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("Content-Disposition", "inline; filename*=UTF-8''"+url.PathEscape(n.name))
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	if ct != "application/pdf" {
		h.Set("Content-Security-Policy", sandboxCSP)
	}
	http.ServeContent(w, r, n.name, n.mtime, rs)
	return true
}

func (a *API) archInfo(w http.ResponseWriter, p string) bool {
	ix, n, ok, err := a.archLookup(p)
	if !ok {
		return false
	}
	if err != nil {
		fail(w, err)
		return true
	}
	defer ix.release()
	resp := infoResp{Entry: ix.entry(n)}
	if n.isDir {
		n.walk(func(c *archNode) bool {
			if c != n {
				resp.Items++
				if !c.isDir {
					resp.Size += c.size
				}
			}
			return true
		})
	} else {
		resp.Items, resp.Size = 1, n.size
	}
	resp.Stored = a.storedOf(p, false)
	resp.Entry.Storage = storageKind(resp.Stored)
	writeJSON(w, http.StatusOK, resp)
	return true
}

// archOpen opens a file inside an archive with the default application by
// extracting it into a private temp folder first.
func (a *API) archOpen(p string) (bool, error) {
	ix, n, ok, err := a.archLookup(p)
	if !ok || err != nil {
		return ok, err
	}
	defer ix.release()
	if n.isDir {
		return true, badRequest("A folder inside an archive can't be opened in an app: %s", n.name)
	}
	dir, err := os.MkdirTemp("", openTempPrefix)
	if err != nil {
		return true, err
	}
	platform.ApplyQuarantine(dir, platform.Quarantine(ix.ref.Archive))
	target, err := ix.copyFromArchive(n, dir)
	if err != nil {
		os.RemoveAll(dir)
		return true, errArchive(err)
	}
	a.trackOpenTemp(dir)
	return true, a.opts.Platform.Open(target)
}

// openTempPrefix names the private temp folders of files opened from
// archives. They must outlive the request (the app reads the file later),
// so they are removed on clean shutdown (API.Close) and swept at start-up
// when older than openTempMaxAge (QA2-19). The copies Quick Look shows
// (quicklookTempPrefix) are tracked and swept the same way.
const openTempPrefix = "strom-open-"

const openTempMaxAge = 24 * time.Hour

type openTemps struct {
	mu   sync.Mutex
	dirs []string
}

func (a *API) openTempState() *openTemps {
	return a.State("openTemps", func() any { return &openTemps{} }).(*openTemps)
}

func (a *API) trackOpenTemp(dir string) {
	t := a.openTempState()
	t.mu.Lock()
	t.dirs = append(t.dirs, dir)
	t.mu.Unlock()
}

// dropOpenTemps removes tracked temp folders that are no longer needed
// before shutdown (the Quick Look panel that showed them closed).
func (a *API) dropOpenTemps(dirs []string) {
	if len(dirs) == 0 {
		return
	}
	t := a.openTempState()
	t.mu.Lock()
	t.dirs = slices.DeleteFunc(t.dirs, func(d string) bool { return slices.Contains(dirs, d) })
	t.mu.Unlock()
	for _, d := range dirs {
		os.RemoveAll(d)
	}
}

// Close releases resources at clean shutdown: it removes the temp folders
// of files opened from archives during this run. Call it from main before
// exiting.
func (a *API) Close() {
	a.closing.Store(true)
	// the temp folders are removed beside the close hooks: a hook can wait
	// longer than the shutdown budget (Strom Mind's loops finish the file
	// they are on) and the engine exits once the budget is spent, while a
	// large extracted folder must not delay Strom Mind's save either (§12.4)
	t := a.openTempState()
	t.mu.Lock()
	dirs := t.dirs
	t.dirs = nil
	t.mu.Unlock()
	removed := make(chan struct{})
	go func() {
		defer close(removed)
		for _, d := range dirs {
			os.RemoveAll(d)
		}
	}()
	for _, h := range closeHooks {
		h(a)
	}
	<-removed
}

// SweepOpenTemps removes strom-open-* and strom-ql-* folders in tmpDir
// ("" = os.TempDir()) last modified more than maxAge ago, and returns how
// many were removed. Thumbnails use strom-ql-* folders too, for the moment
// of one qlmanage run; a folder that old is a leftover either way.
func SweepOpenTemps(tmpDir string, maxAge time.Duration) int {
	if tmpDir == "" {
		tmpDir = os.TempDir()
	}
	des, err := os.ReadDir(tmpDir)
	if err != nil {
		return 0
	}
	n := 0
	cutoff := time.Now().Add(-maxAge)
	for _, de := range des {
		if !de.IsDir() || !strings.HasPrefix(de.Name(), openTempPrefix) && !strings.HasPrefix(de.Name(), quicklookTempPrefix) {
			continue
		}
		info, err := de.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		if os.RemoveAll(filepath.Join(tmpDir, de.Name())) == nil {
			n++
		}
	}
	return n
}
