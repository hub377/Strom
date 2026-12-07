package fsapi

// GET /api/thumb?path=P&size=64|128|256|512&t=TOKEN (DESIGN §10.3)
//
// Returns a JPEG (or PNG when the image has transparency) no larger than
// size×size. png/jpeg/gif are decoded with the standard library; on macOS
// everything else (PDF, video, Office, app icons, …) goes through
// `qlmanage -t`. Files inside archives are decoded from the archive reader.
// Results are cached in <Caches>/thumbs (LRU, 200 MB) keyed by
// sha1(path, size, mtime, file size). 204 No Content (empty body) when no
// thumbnail can be made (the UI then shows the type icon); 4xx only for real
// errors: 400 bad path/size, 403 token, 404 missing item or a plain folder.

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"strom/internal/appdirs"
	"strom/internal/execx"
	"strom/internal/platform"
)

// ThumbPath is the thumbnail endpoint (accepts the token as "t", like /api/raw).
const ThumbPath = "/api/thumb"

var (
	// thumbCacheCap is the LRU size limit of the thumbnail cache.
	thumbCacheCap int64 = 200 << 20
	// thumbGOOS selects qlmanage support (tests override).
	thumbGOOS = runtime.GOOS
	// thumbQLBin is Quick Look's command-line tool.
	thumbQLBin = "/usr/bin/qlmanage"
	// thumbQLTimeout bounds one qlmanage run.
	thumbQLTimeout = platform.ExecTimeout("qlmanage-thumb")
)

const (
	thumbConcurrency = 4
	thumbMaxFailures = 5000
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		get(ThumbPath, a.thumbHandler)
	})
}

type thumbEntry struct {
	size int64
	used time.Time
}

type thumbFlight struct {
	done chan struct{}
	name string
	err  error
}

type thumbState struct {
	dir string
	sem chan struct{}

	mu       sync.Mutex
	loaded   bool
	index    map[string]*thumbEntry // file name → entry
	total    int64
	flights  map[string]*thumbFlight
	failures map[string]bool // keys known to have no thumbnail
}

func (a *API) thumbs() *thumbState {
	dir := a.Dirs().Thumbs() // outside State: its lock is not reentrant
	return a.State("thumbs", func() any {
		return &thumbState{
			dir:      dir,
			sem:      make(chan struct{}, thumbConcurrency),
			index:    map[string]*thumbEntry{},
			flights:  map[string]*thumbFlight{},
			failures: map[string]bool{},
		}
	}).(*thumbState)
}

// thumbSize maps the requested size onto the cached steps.
func thumbSize(s string) (int, error) {
	if s == "" {
		return 256, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0, badRequest("invalid size: %s", s)
	}
	for _, step := range []int{64, 128, 256} {
		if n <= step {
			return step, nil
		}
	}
	return 512, nil
}

func thumbKey(parts ...any) string {
	h := sha1.New()
	for _, p := range parts {
		fmt.Fprintf(h, "%v\x00", p)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// loadLocked scans the cache folder once.
func (s *thumbState) loadLocked() {
	if s.loaded {
		return
	}
	s.loaded = true
	des, err := os.ReadDir(s.dir)
	if err != nil {
		return
	}
	for _, de := range des {
		name := de.Name()
		if !strings.HasSuffix(name, ".jpg") && !strings.HasSuffix(name, ".png") {
			if strings.HasPrefix(name, ".tmp-") {
				os.Remove(filepath.Join(s.dir, name))
			}
			continue
		}
		fi, err := de.Info()
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		s.index[name] = &thumbEntry{size: fi.Size(), used: fi.ModTime()}
		s.total += fi.Size()
	}
	s.evictLocked()
}

func (s *thumbState) evictLocked() {
	if s.total <= thumbCacheCap {
		return
	}
	names := make([]string, 0, len(s.index))
	for n := range s.index {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool { return s.index[names[i]].used.Before(s.index[names[j]].used) })
	for _, n := range names {
		if s.total <= thumbCacheCap {
			break
		}
		os.Remove(filepath.Join(s.dir, n))
		s.total -= s.index[n].size
		delete(s.index, n)
	}
}

// lookup returns the cached file name for key ("" when absent).
func (s *thumbState) lookup(key string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadLocked()
	for _, ext := range []string{".jpg", ".png"} {
		name := key + ext
		e, ok := s.index[name]
		if !ok {
			continue
		}
		p := filepath.Join(s.dir, name)
		if _, err := os.Stat(p); err != nil { // purged by the system
			s.total -= e.size
			delete(s.index, name)
			continue
		}
		now := time.Now()
		if now.Sub(e.used) > time.Minute { // persist LRU order cheaply
			os.Chtimes(p, now, now)
		}
		e.used = now
		return name
	}
	return ""
}

// store writes data into the cache and returns the file name.
func (s *thumbState) store(key, ext string, data []byte) (string, error) {
	if err := appdirs.EnsurePrivateDir(s.dir); err != nil {
		return "", err
	}
	name := key + "." + ext
	if err := appdirs.WriteFileAtomic(filepath.Join(s.dir, name), data); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadLocked()
	if old, ok := s.index[name]; ok {
		s.total -= old.size
	}
	s.index[name] = &thumbEntry{size: int64(len(data)), used: time.Now()}
	s.total += int64(len(data))
	s.evictLocked()
	if _, ok := s.index[name]; !ok {
		return "", errNoThumb // larger than the whole cache
	}
	return name, nil
}

// get returns the cached thumbnail for key, generating it at most once
// concurrently (singleflight) and at most thumbConcurrency at a time.
func (s *thumbState) get(key string, gen func() ([]byte, string, error)) (string, error) {
	if name := s.lookup(key); name != "" {
		return name, nil
	}
	s.mu.Lock()
	if s.failures[key] {
		s.mu.Unlock()
		return "", errNoThumb
	}
	if f, ok := s.flights[key]; ok {
		s.mu.Unlock()
		<-f.done
		return f.name, f.err
	}
	f := &thumbFlight{done: make(chan struct{})}
	s.flights[key] = f
	s.mu.Unlock()

	s.sem <- struct{}{}
	data, ext, err := gen()
	<-s.sem
	if err == nil {
		f.name, f.err = s.store(key, ext, data)
	} else {
		f.err = err
	}
	s.mu.Lock()
	delete(s.flights, key)
	if errors.Is(f.err, errNoThumb) {
		if len(s.failures) >= thumbMaxFailures {
			s.failures = map[string]bool{}
		}
		s.failures[key] = true
	}
	s.mu.Unlock()
	close(f.done)
	return f.name, f.err
}

func (a *API) thumbUseQL() bool { return thumbGOOS == "darwin" && !a.actTestMode() }

func (a *API) thumbHandler(w http.ResponseWriter, r *http.Request) {
	p, err := a.queryPath(r)
	if err != nil {
		fail(w, err)
		return
	}
	size, err := thumbSize(r.URL.Query().Get("size"))
	if err != nil {
		fail(w, err)
		return
	}
	var key string
	var gen func() ([]byte, string, error)
	if ix, n, ok, err := a.archLookup(p); ok {
		if err != nil {
			fail(w, err)
			return
		}
		key = thumbKey("archive", p, size, ix.size, ix.mtime.UnixNano(), n.size, n.mtime.UnixNano())
		ix.release()
		gen = func() ([]byte, string, error) { return a.thumbArchive(p, size) }
	} else {
		fi, err := os.Stat(p)
		if err != nil {
			fail(w, err)
			return
		}
		if fi.IsDir() && !isPackageName(filepath.Base(p)) {
			writeErr(w, http.StatusNotFound, errNoThumb.Error())
			return
		}
		if fi.IsDir() && platform.IsDataless(fi) || !fi.IsDir() && !contentReadable(fi) {
			// A-01: never read a cloud-only (or non-regular) file for a
			// thumbnail; the UI shows the type icon and the cloud badge.
			// A package is a folder, so contentReadable does not apply,
			// but an evicted one is cloud-only as a whole and qlmanage
			// opening it would start its download.
			w.WriteHeader(http.StatusNoContent)
			return
		}
		key = thumbKey(p, size, fi.ModTime().UnixNano(), fi.Size())
		gen = func() ([]byte, string, error) { return a.thumbFile(p, fi.IsDir(), size) }
	}
	name, err := a.thumbs().get(key, gen)
	if err != nil {
		if errors.Is(err, errNoThumb) {
			// 204, not 404: browsers log every 404 of an <img>/fetch as a
			// console error; the UI shows the type icon instead.
			w.WriteHeader(http.StatusNoContent)
		} else {
			appLog("thumbnail failed: %v", err)
			writeErr(w, http.StatusInternalServerError, "thumbnail failed")
		}
		return
	}
	f, err := os.Open(filepath.Join(a.thumbs().dir, name))
	if err != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	defer f.Close()
	h := w.Header()
	if strings.HasSuffix(name, ".png") {
		h.Set("Content-Type", "image/png")
	} else {
		h.Set("Content-Type", "image/jpeg")
	}
	// The page asks with its token in the address (an <img> cannot send a
	// header): a browser that stored the answer would write the token to its
	// disk cache. Strom keeps its own thumbnail cache, so nothing is lost.
	h.Set("Cache-Control", "no-store")
	h.Set("ETag", `"`+strings.TrimSuffix(strings.TrimSuffix(name, ".jpg"), ".png")+`"`)
	h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; sandbox")
	http.ServeContent(w, r, "", time.Time{}, f)
}

// thumbFile makes a thumbnail of a real file.
func (a *API) thumbFile(p string, isDir bool, size int) ([]byte, string, error) {
	if !isDir && thumbDecodable[extOf(p)] {
		if f, err := os.Open(p); err == nil {
			data, ext, err := thumbFromReader(f, size)
			f.Close()
			if err == nil {
				return data, ext, nil
			}
		}
	}
	if a.thumbUseQL() {
		return thumbQuickLook(p, size)
	}
	return nil, "", errNoThumb
}

// thumbArchive decodes an image member of an archive.
func (a *API) thumbArchive(p string, size int) ([]byte, string, error) {
	ix, n, _, err := a.archLookup(p)
	if err != nil {
		return nil, "", errNoThumb
	}
	defer ix.release()
	if n.isDir || !thumbDecodable[extOf(n.name)] {
		return nil, "", errNoThumb
	}
	rs, cleanup, err := ix.seeker(n)
	if err != nil {
		return nil, "", errNoThumb
	}
	defer cleanup()
	return thumbFromReader(rs, size)
}

// thumbQuickLook runs `qlmanage -t -s SIZE -o DIR P` and returns its PNG.
func thumbQuickLook(p string, size int) ([]byte, string, error) {
	tmp, err := os.MkdirTemp("", "strom-ql-")
	if err != nil {
		return nil, "", err
	}
	defer os.RemoveAll(tmp)
	if _, err := execx.Run(context.Background(), execx.Spec{Name: thumbQLBin,
		Args: []string{"-t", "-s", strconv.Itoa(size), "-o", tmp, p}, Timeout: thumbQLTimeout}); err != nil {
		var te *execx.TimeoutError
		if errors.As(err, &te) {
			appLog("qlmanage timed out after %s", thumbQLTimeout)
		}
		return nil, "", errNoThumb
	}
	matches, _ := filepath.Glob(filepath.Join(tmp, "*.png"))
	if len(matches) == 0 {
		return nil, "", errNoThumb
	}
	f, err := os.Open(matches[0])
	if err != nil {
		return nil, "", errNoThumb
	}
	defer f.Close()
	// Re-encode through the stdlib pipeline: validates the output, enforces
	// the size and picks JPEG when there is no transparency.
	return thumbFromReader(f, size)
}
