package store

import (
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// Issue kinds.
const (
	// KindNewer: written by a newer Strom; the store is read-only.
	KindNewer = "newer"
	// KindRecovered: the file was damaged; the previous copy is used.
	KindRecovered = "recovered"
	// KindReset: the file was damaged and no backup could be used.
	KindReset = "reset"
	// KindUnreadable: the file exists but can't be read; read-only.
	KindUnreadable = "unreadable"
	// KindFailClosed: the privacy settings could not be read; Strom Mind is
	// paused and agents see nothing (set by the owner of privacy.json).
	KindFailClosed = "failClosed"
	// KindWriteFailed: the last save of the file failed (full disk, a
	// read-only data folder); changes are kept in memory and saved again
	// later. Set and cleared by the owner of the file (the Strom Mind index).
	KindWriteFailed = "writeFailed"
)

// Issue is one problem with a store, for the banner and diagnostics.
type Issue struct {
	// Name is the store's label ("Pinned items").
	Name string `json:"name"`
	// File is the file name with its folder ("mind/privacy.json"), never the
	// full path.
	File string `json:"file"`
	Kind string `json:"kind"`
	// Version is the format version found on disk (KindNewer).
	Version int `json:"version,omitempty"`
	// Quarantined is the name the damaged file was kept under.
	Quarantined string `json:"quarantined,omitempty"`
	Message     string `json:"message"`
	// ReadOnly is true while changes to this store are not saved.
	ReadOnly bool  `json:"readOnly"`
	At       int64 `json:"at"`
}

type entry struct {
	mu       sync.Mutex // serializes Load/Save of one file
	name     string
	readOnly bool
	issue    *Issue
}

type registry struct {
	mu sync.Mutex
	m  map[string]*entry
}

var reg = &registry{m: map[string]*entry{}}

func key(path string) string {
	if a, err := filepath.Abs(path); err == nil {
		return a
	}
	return filepath.Clean(path)
}

func (r *registry) entry(path, name string) *entry {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := key(path)
	e := r.m[k]
	if e == nil {
		e = &entry{name: name}
		r.m[k] = e
	}
	if name != "" {
		e.name = name
	}
	return e
}

func (r *registry) setReadOnly(path string, ro bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if e := r.m[key(path)]; e != nil {
		e.readOnly = ro
		if e.issue != nil {
			e.issue.ReadOnly = ro
		}
	}
}

func (r *registry) readOnly(path string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	e := r.m[key(path)]
	return e != nil && e.readOnly
}

func (r *registry) setIssue(path string, spec Spec, is Issue) {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := key(path)
	e := r.m[k]
	if e == nil {
		e = &entry{name: spec.Name}
		r.m[k] = e
	}
	if is.Name == "" {
		is.Name = e.name
	}
	is.File = shortName(path)
	is.ReadOnly = e.readOnly
	if old := e.issue; old != nil && old.Kind == is.Kind && old.Version == is.Version && is.Quarantined == "" {
		// the same problem seen again (a store read on every request): keep
		// it as it was, so a dismissed banner stays dismissed
		old.ReadOnly = is.ReadOnly
		return
	}
	is.At = time.Now().UnixMilli()
	e.issue = &is
	if f, _ := onIssue.Load().(func()); f != nil {
		go f()
	}
}

// onIssue is called (in its own goroutine) whenever an issue is recorded.
var onIssue atomic.Value

// SetOnIssue installs the function told about every new issue (the engine
// sends an event so open windows show the banner). nil removes it.
func SetOnIssue(f func()) {
	if f == nil {
		f = func() {}
	}
	onIssue.Store(f)
}

// clearStale drops a newer/unreadable issue once the file loads normally.
func (r *registry) clearStale(path string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if e := r.m[key(path)]; e != nil && e.issue != nil && (e.issue.Kind == KindNewer || e.issue.Kind == KindUnreadable) {
		e.issue = nil
	}
}

func (r *registry) forget(path string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if e := r.m[key(path)]; e != nil {
		e.issue = nil
		e.readOnly = false
	}
}

// shortName is the file name with its parent folder ("mind/privacy.json").
func shortName(path string) string {
	return filepath.Join(filepath.Base(filepath.Dir(path)), filepath.Base(path))
}

// Issues returns the current problems, oldest first.
func Issues() []Issue {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	out := []Issue{}
	for _, e := range reg.m {
		if e.issue != nil {
			out = append(out, *e.issue)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].At != out[j].At {
			return out[i].At < out[j].At
		}
		return out[i].File < out[j].File
	})
	return out
}

// IssueOf returns the issue of path, if any.
func IssueOf(path string) (Issue, bool) {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	if e := reg.m[key(path)]; e != nil && e.issue != nil {
		return *e.issue, true
	}
	return Issue{}, false
}

// ReadOnly reports whether Save refuses path.
func ReadOnly(path string) bool { return reg.readOnly(path) }

// Report records an issue for a file this package does not load (the Strom
// Mind index, privacy fail-closed). readOnly makes Save refuse the file.
func Report(path, name string, readOnly bool, is Issue) {
	reg.entry(path, name)
	reg.setReadOnly(path, readOnly)
	reg.setIssue(path, Spec{Name: name}, is)
}

// Clear forgets the issue of path and makes it writable again (after the
// user chose to start over, for example).
func Clear(path string) { reg.forget(path) }
