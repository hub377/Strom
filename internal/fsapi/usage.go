package fsapi

// Disk usage map (DESIGN §17.7).
//
//   GET /api/usage?path=P&depth=3[&refresh=1]
//   → {"path","name","size","items":n,"dir":bool,"children":[UsageNode…],
//      "truncated":bool,"elapsedMs":n,"cached":bool}
//
// UsageNode: {"name","path","size","items","dir":bool,"package"?:true,"children"?:[…]}
//
// size = allocated bytes (st_blocks*512, like Finder / du; logical size on
// systems without block counts); hard-linked files are counted once.
// items = number of entries in the subtree (the item itself excluded for
// folders; a package counts as one item). The walk never follows symlinks
// (a link counts with its own size) and never crosses into another volume
// (mount points are left out). Packages (.app, .photoslibrary, …) are
// sized fully but reported as one leaf with "dir":false,"package":true.
// Hidden items are included. children are sorted by size (largest first)
// and nested down to depth levels (1–10, default 3); folders below that
// have no "children". A folder with more than 1000 children reports the
// 1000 largest plus one {"name":"N more items","other":true,"path":""}
// node holding the rest. Budget: 30 s or 2 000 000 entries →
// "truncated":true with the sizes counted so far. Results are cached per
// path and depth for 60 s (refresh=1 bypasses the cache). The walk stops
// when the client disconnects.

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	usageBudget     = 30 * time.Second
	usageMaxEntries = int64(2_000_000)
	usageCacheTTL   = 60 * time.Second
)

const (
	usageDefDepth    = 3
	usageMaxDepth    = 10
	usageMaxChildren = 1000
	usageCacheMax    = 32
)

func init() {
	RegisterExtension(func(a *API, get, post func(string, http.HandlerFunc)) {
		get("/api/usage", a.usage)
	})
}

// UsageNode is one item of the usage tree.
type UsageNode struct {
	Name     string       `json:"name"`
	Path     string       `json:"path"`
	Size     int64        `json:"size"`
	Items    int64        `json:"items"`
	Dir      bool         `json:"dir"`
	Package  bool         `json:"package,omitempty"`
	Other    bool         `json:"other,omitempty"`
	Children []*UsageNode `json:"children,omitempty"`
}

type usageResult struct {
	root      *UsageNode
	truncated bool
	elapsed   time.Duration
}

type usageCacheEntry struct {
	at  time.Time
	res usageResult
}

type usageCache struct {
	mu sync.Mutex
	m  map[string]usageCacheEntry
}

func (a *API) usageCache() *usageCache {
	return a.State("usage", func() any { return &usageCache{m: map[string]usageCacheEntry{}} }).(*usageCache)
}

type usageWalker struct {
	ctx      context.Context
	deadline time.Time
	rootDev  uint64
	devOK    bool
	entries  int64
	stopped  bool
	seen     map[[2]uint64]bool // hard links
}

func (w *usageWalker) stop() bool {
	if w.stopped {
		return true
	}
	if w.entries >= usageMaxEntries || (w.entries%256 == 0 && (time.Now().After(w.deadline) || w.ctx.Err() != nil)) {
		w.stopped = true
	}
	return w.stopped
}

// account returns the allocated size of fi, 0 for repeated hard links.
func (w *usageWalker) account(fi os.FileInfo) (int64, uint64, bool) {
	alloc, dev, ino, nlink, ok := usageStat(fi)
	if ok && nlink > 1 && !fi.IsDir() {
		k := [2]uint64{dev, ino}
		if w.seen[k] {
			return 0, dev, ok
		}
		w.seen[k] = true
	}
	return alloc, dev, ok
}

// walk sizes the directory p (already accounted by the caller). level is
// the depth of p's children in the output tree; keep = whether p's
// children are reported.
func (w *usageWalker) walk(p string, node *UsageNode, level, depth int) {
	keep := level <= depth
	f, err := os.Open(p)
	if err != nil {
		return
	}
	defer f.Close()
	var kids []*UsageNode
	for !w.stop() {
		batch, err := f.ReadDir(512)
		for _, de := range batch {
			if w.stop() {
				break
			}
			fi, ierr := de.Info() // lstat
			if ierr != nil {
				continue
			}
			alloc, dev, ok := w.account(fi)
			if fi.IsDir() && ok && w.devOK && dev != w.rootDev {
				continue // another volume mounted here
			}
			w.entries++
			name := de.Name()
			child := &UsageNode{Name: name, Path: filepath.Join(p, name), Size: alloc, Items: 1}
			if fi.IsDir() {
				pkg := isPackageName(name)
				child.Dir = !pkg
				child.Package = pkg
				child.Items = 0
				if pkg {
					w.walk(child.Path, child, depth+1, depth) // sized, children not kept
					child.Items = 1
				} else {
					w.walk(child.Path, child, level+1, depth)
				}
			}
			node.Size += child.Size
			node.Items += child.Items
			if fi.IsDir() && !child.Package {
				node.Items++ // the folder itself
			}
			if keep {
				kids = append(kids, child)
			}
		}
		if err != nil || len(batch) == 0 {
			break
		}
	}
	if !keep {
		return
	}
	sort.Slice(kids, func(i, j int) bool {
		if kids[i].Size != kids[j].Size {
			return kids[i].Size > kids[j].Size
		}
		return kids[i].Name < kids[j].Name
	})
	if len(kids) > usageMaxChildren {
		rest := &UsageNode{Other: true}
		for _, k := range kids[usageMaxChildren:] {
			rest.Size += k.Size
			rest.Items += k.Items
		}
		n := len(kids) - usageMaxChildren
		rest.Name = strconv.Itoa(n) + " more items"
		kids = append(kids[:usageMaxChildren:usageMaxChildren], rest)
	}
	if kids == nil {
		kids = []*UsageNode{}
	}
	node.Children = kids
}

// computeUsage sizes p down to depth levels.
func computeUsage(ctx context.Context, p string, depth int) (usageResult, error) {
	start := time.Now()
	fi, err := os.Lstat(p)
	if err != nil {
		return usageResult{}, err
	}
	w := &usageWalker{ctx: ctx, deadline: start.Add(usageBudget), seen: map[[2]uint64]bool{}}
	alloc, dev, ok := w.account(fi)
	w.rootDev, w.devOK = dev, ok
	name := filepath.Base(p)
	root := &UsageNode{Name: name, Path: p, Size: alloc}
	if fi.IsDir() {
		root.Dir = true
		w.walk(p, root, 1, depth)
	} else {
		root.Items = 1
	}
	return usageResult{root: root, truncated: w.stopped, elapsed: time.Since(start)}, nil
}

func (a *API) usage(w http.ResponseWriter, r *http.Request) {
	p, err := a.queryPath(r)
	if err != nil {
		fail(w, err)
		return
	}
	depth := usageDefDepth
	if s := r.URL.Query().Get("depth"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > usageMaxDepth {
			fail(w, badRequest("Invalid depth (1–%d)", usageMaxDepth))
			return
		}
		depth = n
	}
	if isVirtualPath(p) || toolsInArchive(p) {
		fail(w, badRequest(toolsMsgArchiveUnsupp))
		return
	}
	key := p + "\x00" + strconv.Itoa(depth)
	c := a.usageCache()
	if !queryBool(r, "refresh") {
		c.mu.Lock()
		e, ok := c.m[key]
		c.mu.Unlock()
		if ok && time.Since(e.at) < usageCacheTTL {
			writeUsage(w, e.res, true)
			return
		}
	}
	res, err := computeUsage(r.Context(), p, depth)
	if err != nil {
		fail(w, err)
		return
	}
	if r.Context().Err() != nil {
		return // client gone; don't cache a cut-short walk
	}
	c.mu.Lock()
	now := time.Now()
	for k, e := range c.m {
		if now.Sub(e.at) >= usageCacheTTL {
			delete(c.m, k)
		}
	}
	if len(c.m) >= usageCacheMax {
		var oldest string
		var ot time.Time
		for k, e := range c.m {
			if oldest == "" || e.at.Before(ot) {
				oldest, ot = k, e.at
			}
		}
		delete(c.m, oldest)
	}
	c.m[key] = usageCacheEntry{at: now, res: res}
	c.mu.Unlock()
	writeUsage(w, res, false)
}

func writeUsage(w http.ResponseWriter, res usageResult, cached bool) {
	n := res.root
	children := n.Children
	if children == nil {
		children = []*UsageNode{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path": n.Path, "name": n.Name, "size": n.Size, "items": n.Items, "dir": n.Dir,
		"children": children, "truncated": res.truncated,
		"elapsedMs": res.elapsed.Milliseconds(), "cached": cached,
	})
}

// invalidateUsage drops cached results that contain one of dirs (called on
// NotifyChanged, so Move to Trash from the map refreshes it).
func (a *API) invalidateUsage(dirs []string) {
	v, ok := a.lookupState("usage")
	if !ok {
		return
	}
	c := v.(*usageCache)
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.m {
		root, _, _ := strings.Cut(k, "\x00")
		for _, d := range dirs {
			if isWithin(d, root) || isWithin(root, d) {
				delete(c.m, k)
				break
			}
		}
	}
}

func init() {
	RegisterChangeHook(func(a *API, dirs []string) { a.invalidateUsage(dirs) })
}
