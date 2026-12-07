package platform

// Staging (adverse-storage#1, #5). Copies, moves across volumes,
// replacements, compression and extraction write new content under a
// hidden temp name next to its destination (.strom-tmp-*, .strom-x-*) and
// rename it into place only when it is complete. So a paused or stalled
// job, a crash, a kill or a pulled drive never leaves a partial item under
// the real name, where it looked complete (and newer than its source) to
// sync, folder rules and the user. Rules, compare / sync and Strom Mind
// skip these names.
//
// In-process cleanup removes a temp name after a failure; a crash skips
// that, and the hidden leftover would keep using space unseen. So every
// temp name is listed in the staging journal (a small file in the data
// folder) while it exists, and the next start deals with what an earlier
// run left: only those exact paths, never a sweep across the disk.

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Prefixes of Strom's hidden temp names.
const (
	StagingPrefix    = ".strom-tmp-" // TempSibling
	StagingDirPrefix = ".strom-x-"   // MkdirStaging (extraction)
)

// IsStagingName reports whether name is one of the temp names this file
// manages (only those are ever removed at start-up).
func IsStagingName(name string) bool {
	return strings.HasPrefix(name, StagingPrefix) || strings.HasPrefix(name, StagingDirPrefix)
}

// StagingEntry is a temp name listed in the journal.
type StagingEntry struct {
	Path string
	// Origin is where the content was moved from (a replace by move): the
	// temp name then holds the only copy, so it is put back, never removed.
	// Empty for a copy (the source still exists).
	Origin string
	Added  time.Time
}

// stagingKeep is how long an entry whose folder is missing (a volume that
// is not mounted) is kept for a later start.
const stagingKeep = 30 * 24 * time.Hour

type stagingRecord struct {
	Op     string `json:"op"` // "add" | "done"
	Path   string `json:"path"`
	Origin string `json:"origin,omitempty"`
	T      int64  `json:"t,omitempty"` // add: Unix seconds
}

// StagingJournal lists the temp names that exist right now. Lines are
// appended without fsync: a process crash keeps them (they are in the
// kernel's cache), only a power cut may lose the newest, which then leaks
// as before. Syncing every line would make a sync of many small files
// much slower. The file exists only while a temp name is listed (after a
// crash: until the next start; an entry on a volume that is not mounted:
// up to stagingKeep), and is rewritten with only the listed names when
// the appended lines far outnumber them, so it stays small however long
// an entry stays listed.
type StagingJournal struct {
	mu     sync.Mutex
	path   string
	f      *os.File
	live   map[string]StagingEntry
	lines  int // lines in the file
	closed bool
}

// stagingCompactSlack is how many lines beyond twice the listed names the
// file may hold before it is rewritten.
const stagingCompactSlack = 256

// OpenStagingJournal opens the journal at path and returns the entries an
// earlier run left (temp names it never finished). They stay listed until
// Recover deals with them, so a crash during recovery loses nothing.
func OpenStagingJournal(path string) (*StagingJournal, []StagingEntry, error) {
	j := &StagingJournal{path: path, live: map[string]StagingEntry{}}
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return j, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var order []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		var r stagingRecord
		if json.Unmarshal(sc.Bytes(), &r) != nil || r.Path == "" {
			continue // a torn last line
		}
		switch r.Op {
		case "add":
			if _, ok := j.live[r.Path]; !ok {
				order = append(order, r.Path)
			}
			j.live[r.Path] = StagingEntry{Path: r.Path, Origin: r.Origin, Added: time.Unix(r.T, 0)}
		case "done":
			delete(j.live, r.Path)
		}
	}
	f.Close()
	var left []StagingEntry
	for _, p := range order {
		if e, ok := j.live[p]; ok {
			left = append(left, e)
		}
	}
	if err := j.rewrite(left); err != nil {
		return nil, nil, err
	}
	j.lines = len(left)
	return j, left, nil
}

// rewrite replaces the file with the entries still to be dealt with.
func (j *StagingJournal) rewrite(left []StagingEntry) error {
	if len(left) == 0 {
		if err := os.Remove(j.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	var b []byte
	for _, e := range left {
		line, _ := json.Marshal(stagingRecord{Op: "add", Path: e.Path, Origin: e.Origin, T: e.Added.Unix()})
		b = append(append(b, line...), '\n')
	}
	// durable before it replaces the file: a power cut right after the
	// rename must not bring back an empty file that lost the entries still
	// listed (a move's content held under a temp name among them)
	tmp := j.path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync() // F_FULLFSYNC on macOS
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, j.path)
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	if d, err := os.Open(filepath.Dir(j.path)); err == nil {
		d.Sync() // best effort: makes the rename durable
		d.Close()
	}
	return nil
}

func (j *StagingJournal) writeLocked(r stagingRecord) {
	if j.f == nil {
		f, err := os.OpenFile(j.path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
		if err != nil {
			return // best effort: without the journal a crash leaks the temp, as before
		}
		j.f = f
	}
	line, _ := json.Marshal(r)
	j.f.Write(append(line, '\n'))
	j.lines++
}

// compactLocked rewrites the file with only the listed names once the
// appended lines far outnumber them (an entry kept for an unmounted volume,
// or a temp name a pulled drive would not let go, keeps the file from
// being removed; every later copy still adds two lines).
func (j *StagingJournal) compactLocked() {
	if j.lines <= 2*len(j.live)+stagingCompactSlack {
		return
	}
	if j.f != nil {
		j.f.Close()
		j.f = nil
	}
	left := make([]StagingEntry, 0, len(j.live))
	for _, e := range j.live {
		left = append(left, e)
	}
	j.rewrite(left) // on failure the old file stays valid and is appended to
	j.lines = len(left)
}

func (j *StagingJournal) add(e StagingEntry) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed {
		return
	}
	j.live[e.Path] = e
	j.writeLocked(stagingRecord{Op: "add", Path: e.Path, Origin: e.Origin, T: e.Added.Unix()})
}

func (j *StagingJournal) done(p string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if _, ok := j.live[p]; !ok || j.closed {
		return
	}
	delete(j.live, p)
	if len(j.live) == 0 {
		// nothing in flight: no file in the data folder
		if j.f != nil {
			j.f.Close()
			j.f = nil
		}
		os.Remove(j.path)
		j.lines = 0
		return
	}
	j.writeLocked(stagingRecord{Op: "done", Path: p})
	j.compactLocked()
}

// Close stops recording. Entries still listed stay in the file for the
// next start.
func (j *StagingJournal) Close() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.closed = true
	if j.f != nil {
		j.f.Close()
		j.f = nil
	}
}

// Recover deals with the entries an earlier run left and returns the
// folders whose listing changed:
//   - a partial copy (no Origin, or its Origin lies inside another such
//     copy, e.g. extracted content) is removed;
//   - content moved into a temp name goes back to its Origin when that is
//     free, else it becomes visible next to its destination under a free
//     name ("report 2.pdf"): it may be the only copy, so it is never
//     removed;
//   - an entry whose folder is missing (a volume that is not mounted) or
//     that can't be handled now stays listed for a later start, for at
//     most 30 days.
//
// Only names that IsStagingName accepts are ever touched.
func (j *StagingJournal) Recover(entries []StagingEntry) []string {
	var changed []string
	copies := map[string]bool{}
	for _, e := range entries {
		if e.Origin == "" {
			copies[e.Path] = true
		}
	}
	derived := func(origin string) bool {
		for c := range copies {
			if origin == c || strings.HasPrefix(origin, c+"/") {
				return true
			}
		}
		return false
	}
	for _, e := range entries {
		if !IsStagingName(filepath.Base(e.Path)) {
			j.done(e.Path) // not ours: never touched
			continue
		}
		fi, err := os.Lstat(e.Path)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) && isDir(filepath.Dir(e.Path)) {
				j.done(e.Path) // finished or cleaned up in time
			} else if time.Since(e.Added) > stagingKeep {
				j.done(e.Path) // gave up on that volume; nothing was touched
			}
			continue
		}
		dir := filepath.Dir(e.Path)
		if e.Origin == "" || derived(e.Origin) {
			if os.RemoveAll(e.Path) == nil {
				j.done(e.Path)
			}
			continue
		}
		if _, err := os.Lstat(e.Origin); errors.Is(err, fs.ErrNotExist) && isDir(filepath.Dir(e.Origin)) {
			if MovePath(e.Path, e.Origin) == nil {
				j.done(e.Path)
				changed = append(changed, filepath.Dir(e.Origin), dir)
				continue
			}
		}
		visible := UniquePath(dir, filepath.Base(e.Origin), fi.IsDir())
		if RenameNoReplace(e.Path, visible) == nil {
			j.done(e.Path)
			changed = append(changed, dir)
		}
	}
	return changed
}

// stagingJournal is the journal of this process (one engine per process).
var stagingJournal atomic.Pointer[StagingJournal]

// SetStagingJournal makes j the journal of this process (nil: none) and
// returns a function that removes it again if it is still the current one.
func SetStagingJournal(j *StagingJournal) (unset func()) {
	stagingJournal.Store(j)
	return func() { stagingJournal.CompareAndSwap(j, nil) }
}

// StageBegin lists the temp name tmp before it is created. origin is set
// when content is moved there (see StagingEntry).
func StageBegin(tmp, origin string) {
	if j := stagingJournal.Load(); j != nil {
		j.add(StagingEntry{Path: tmp, Origin: origin, Added: time.Now()})
	}
}

// StageEnd takes tmp off the journal: it was renamed into place or removed.
func StageEnd(tmp string) {
	if j := stagingJournal.Load(); j != nil {
		j.done(tmp)
	}
}

// RemoveStaging removes the temp name tmp and takes it off the journal.
// When the removal fails (a pulled drive) it stays listed for the next
// start.
func RemoveStaging(tmp string) error {
	err := os.RemoveAll(tmp)
	if err == nil {
		StageEnd(tmp)
	}
	return err
}

// MkdirStaging creates a new hidden temp folder (.strom-x-*) in dir and
// lists it in the journal. Remove it with RemoveStaging.
func MkdirStaging(dir string) (string, error) {
	for i := 0; ; i++ {
		var b [6]byte
		if _, err := rand.Read(b[:]); err != nil {
			binaryFallback(b[:], i)
		}
		p := filepath.Join(dir, StagingDirPrefix+hex.EncodeToString(b[:]))
		StageBegin(p, "")
		err := os.Mkdir(p, 0o700)
		if err == nil {
			return p, nil
		}
		StageEnd(p)
		if !errors.Is(err, fs.ErrExist) || i >= 100 {
			return "", err
		}
	}
}
