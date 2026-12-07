package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"
)

// VersionKey is the field of every versioned store that holds its format
// version. A file without it is version 0 (written before AD-3).
const VersionKey = "version"

// keepCorrupt is how many quarantined copies of one store are kept.
const keepCorrupt = 3

// maxStoreSize caps what LoadJSON reads (a config store is small).
const maxStoreSize = 64 << 20

// Spec describes one versioned JSON store.
type Spec struct {
	// Name is the label shown in the banner ("Pinned items").
	Name string
	// Version is the current format version (≥ 1).
	Version int
	// Migrate upgrades doc in place from version from to from+1. It is
	// called for every step between the version on disk and Version; nil
	// means no step changes the content (only the version is added).
	Migrate func(from int, doc map[string]json.RawMessage) error
	// Perm is the file mode (0 means 0600).
	Perm os.FileMode
	// Indent writes indented JSON (files people may read).
	Indent bool
	// NoBackup keeps no previous generation (<name>.bak), for files whose
	// old content must not outlive a change (secrets).
	NoBackup bool
	// FailClosed is for a store whose loss must not read as "never
	// written" because its defaults are less strict than what the owner
	// chose (the privacy settings). A missing file next to its previous
	// generation or a quarantined copy was moved aside after damage and
	// not replaced: a crash or failed write between the two steps, or a
	// restart before the owner chose what to do. Load and Peek then use
	// the previous generation, or report the store as damaged when only
	// quarantined copies are left, so the decision survives a restart.
	FailClosed bool
}

// Result tells what Load found.
type Result struct {
	// Found is true when a file (or its backup) was read.
	Found bool
	// Version is the version on disk (0: no version field).
	Version int
	// Migrated is true when the content was upgraded to Spec.Version.
	Migrated bool
	// Recovered is true when the file was unusable and <name>.bak was used.
	Recovered bool
	// Quarantined is the path the unusable file was moved to.
	Quarantined string
	// ReadOnly is true when the store must not be written (a newer version,
	// or a file that exists but can't be read).
	ReadOnly bool
}

var (
	// ErrCorrupt means the file and its backup are unusable; the caller
	// starts from its defaults (privacy fails closed).
	ErrCorrupt = errors.New("store: file is damaged and no usable backup exists")
	// ErrUnreadable means the file exists but can't be read (permissions,
	// I/O error) and no backup could be used. The store is read-only.
	ErrUnreadable = errors.New("store: file can't be read")
	// ErrNewer means the file was written by a newer Strom and its content
	// could not be used; it is never overwritten.
	ErrNewer = errors.New("store: file was written by a newer version of Strom")
	// ErrReadOnly is returned by Save for a store that runs read-only.
	ErrReadOnly = errors.New("store: read-only (written by a newer version of Strom, or unreadable)")
)

// BackupPath is the previous generation of path.
func BackupPath(path string) string { return path + ".bak" }

// LoadJSON reads path into v (a pointer). v keeps its current values for
// fields the file does not set; on failure v is left unchanged. A missing
// file is not an error (Result.Found is false).
func LoadJSON(path string, spec Spec, v any) (Result, error) {
	return Load(path, spec, decodeInto(v))
}

// decodeInto returns a decoder that unmarshals into a copy of *v and stores
// the copy only on success, so a damaged file never leaves v half-filled.
func decodeInto(v any) func([]byte) error {
	return func(b []byte) error {
		rv := reflect.ValueOf(v)
		if rv.Kind() != reflect.Pointer || rv.IsNil() {
			return json.Unmarshal(b, v) // reports the misuse
		}
		cp := reflect.New(rv.Elem().Type())
		cp.Elem().Set(rv.Elem())
		if err := json.Unmarshal(b, cp.Interface()); err != nil {
			return err
		}
		rv.Elem().Set(cp.Elem())
		return nil
	}
}

// Load reads path, checks and migrates it and passes the document (a JSON
// object without the version field) to decode. A decode error counts as a
// damaged file. See the package comment for what happens then.
func Load(path string, spec Spec, decode func(body []byte) error) (Result, error) {
	e := reg.entry(path, spec.Name)
	e.mu.Lock()
	defer e.mu.Unlock()
	cleanTemps(path)
	b, err := readSmall(path)
	if errors.Is(err, fs.ErrNotExist) {
		if spec.FailClosed {
			if res, ok, err := loadMissing(path, spec, decode); ok {
				return res, err
			}
		}
		reg.setReadOnly(path, false)
		reg.clearStale(path)
		return Result{}, nil
	}
	if err != nil {
		// exists but can't be read: never overwrite it; try the backup
		res := Result{ReadOnly: true}
		reg.setReadOnly(path, true)
		if r2, ok := loadBackup(path, spec, decode); ok {
			res.Found, res.Recovered, res.Version, res.Migrated = true, true, r2.Version, r2.Migrated
			reg.setIssue(path, spec, Issue{Kind: KindUnreadable, Message: fmt.Sprintf("%s can't be read (%v); the previous copy is used and changes aren't saved.", spec.label(path), errText(err))})
			return res, nil
		}
		reg.setIssue(path, spec, Issue{Kind: KindUnreadable, Message: fmt.Sprintf("%s can't be read (%v); defaults are used and changes aren't saved.", spec.label(path), errText(err))})
		return res, fmt.Errorf("%w: %v", ErrUnreadable, err)
	}
	body, ver, perr := parse(b, spec)
	switch {
	case errors.Is(perr, ErrNewer):
		res := Result{Found: true, Version: ver, ReadOnly: true}
		reg.setReadOnly(path, true)
		reg.setIssue(path, spec, Issue{Kind: KindNewer, Version: ver,
			Message: fmt.Sprintf("%s was saved by a newer version of Strom (format %d). It is used read-only and changes aren't saved.", spec.label(path), ver)})
		// best effort: unknown fields are ignored, known ones are used
		if derr := decode(body); derr != nil {
			return res, ErrNewer
		}
		return res, nil
	case perr == nil:
		if derr := decode(body); derr == nil {
			reg.setReadOnly(path, false)
			reg.clearStale(path)
			return Result{Found: true, Version: ver, Migrated: ver < spec.Version}, nil
		} else {
			perr = derr
		}
	}
	// damaged: move it aside, use the previous generation
	q, qerr := Quarantine(path)
	res := Result{Quarantined: q}
	if qerr != nil {
		// could not move it: don't overwrite what we couldn't keep
		res.ReadOnly = true
		reg.setReadOnly(path, true)
	} else {
		reg.setReadOnly(path, false)
	}
	if r2, ok := loadBackup(path, spec, decode); ok {
		res.Found, res.Recovered, res.Version, res.Migrated = true, true, r2.Version, r2.Migrated
		if qerr == nil {
			// put the previous copy back in place, so the next load (and a
			// reader that does not know about .bak) sees it too
			if b, err := readSmall(BackupPath(path)); err == nil {
				_ = writeAtomic(path, spec.Perm, func(w io.Writer) error { _, err := w.Write(b); return err }, nil)
			}
		}
		reg.setIssue(path, spec, Issue{Kind: KindRecovered, Quarantined: filepath.Base(q),
			Message: fmt.Sprintf("%s was damaged and has been restored from the previous copy. The damaged file was kept as %s.", spec.label(path), filepath.Base(q))})
		return res, nil
	}
	reg.setIssue(path, spec, Issue{Kind: KindReset, Quarantined: filepath.Base(q),
		Message: fmt.Sprintf("%s was damaged and no previous copy could be used; defaults are used. The damaged file was kept as %s.", spec.label(path), filepath.Base(q))})
	return res, fmt.Errorf("%w (%s: %v)", ErrCorrupt, filepath.Base(path), perr)
}

// loadMissing loads a FailClosed store whose file is missing (see
// Spec.FailClosed). ok is false when neither a previous generation nor a
// quarantined copy is there: the store was never written.
func loadMissing(path string, spec Spec, decode func([]byte) error) (res Result, ok bool, err error) {
	_, berr := os.Lstat(BackupPath(path))
	q := corruptCopies(path)
	if berr != nil && len(q) == 0 {
		return Result{}, false, nil
	}
	reg.setReadOnly(path, false)
	if r2, ok := loadBackup(path, spec, decode); ok {
		// put the previous copy back in place; if that fails, the next load
		// finds the same state and uses the backup again
		if b, err := readSmall(BackupPath(path)); err == nil {
			_ = writeAtomic(path, spec.Perm, func(w io.Writer) error { _, err := w.Write(b); return err }, nil)
		}
		reg.setIssue(path, spec, Issue{Kind: KindRecovered,
			Message: fmt.Sprintf("%s was missing and has been restored from the previous copy.", spec.label(path))})
		return Result{Found: true, Recovered: true, Version: r2.Version, Migrated: r2.Migrated}, true, nil
	}
	is := Issue{Kind: KindReset, Message: fmt.Sprintf("%s is missing and no previous copy could be used; defaults are used.", spec.label(path))}
	if len(q) > 0 {
		is.Quarantined = filepath.Base(q[len(q)-1])
		is.Message += " The damaged file was kept as " + is.Quarantined + "."
	}
	reg.setIssue(path, spec, is)
	return Result{}, true, fmt.Errorf("%w (%s is missing after earlier damage)", ErrCorrupt, filepath.Base(path))
}

// loadBackup reads <path>.bak (never modified here).
func loadBackup(path string, spec Spec, decode func([]byte) error) (Result, bool) {
	b, err := readSmall(BackupPath(path))
	if err != nil {
		return Result{}, false
	}
	body, ver, perr := parse(b, spec)
	if perr != nil {
		return Result{}, false
	}
	if decode(body) != nil {
		return Result{}, false
	}
	return Result{Found: true, Version: ver, Migrated: ver < spec.Version}, true
}

// Peek reads path (or, when it is unusable, its backup) without changing
// anything on disk or in the issue list: for a second reader of a file that
// another part of the engine owns. ok is false when neither could be used;
// exists tells whether the file is there at all.
func Peek(path string, spec Spec, decode func(body []byte) error) (exists, ok bool) {
	b, err := readSmall(path)
	if errors.Is(err, fs.ErrNotExist) {
		if _, berr := os.Lstat(BackupPath(path)); berr != nil {
			// a fail-closed store moved aside after damage is not "no file"
			if spec.FailClosed && len(corruptCopies(path)) > 0 {
				return true, false
			}
			return false, false
		}
		// the file is gone but a backup is there (damaged file moved aside)
		_, ok := loadBackup(path, spec, decode)
		return true, ok
	}
	if err == nil {
		if body, _, perr := parse(b, spec); (perr == nil || errors.Is(perr, ErrNewer)) && decode(body) == nil {
			return true, true
		}
	}
	_, ok = loadBackup(path, spec, decode)
	return true, ok
}

func readSmall(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxStoreSize+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxStoreSize {
		return nil, errors.New("file is too large")
	}
	return b, nil
}

// parse checks the document, reads its version and migrates it. body is
// the document without the version field. err is ErrNewer (body set) for a
// newer version, another error for a damaged one.
func parse(b []byte, spec Spec) (body []byte, ver int, err error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, 0, err
	}
	if doc == nil {
		return nil, 0, errors.New("not a JSON object")
	}
	if raw, ok := doc[VersionKey]; ok {
		if err := json.Unmarshal(raw, &ver); err != nil || ver < 0 {
			return nil, 0, fmt.Errorf("invalid %q field", VersionKey)
		}
	}
	delete(doc, VersionKey)
	if ver > spec.Version {
		body, _ = json.Marshal(doc)
		return body, ver, ErrNewer
	}
	for from := ver; from < spec.Version; from++ {
		if spec.Migrate != nil {
			if err := spec.Migrate(from, doc); err != nil {
				return nil, ver, fmt.Errorf("migrating from format %d: %w", from, err)
			}
		}
	}
	delete(doc, VersionKey) // a migration must not set it
	body, err = json.Marshal(doc)
	return body, ver, err
}

// SaveJSON writes v (which must marshal to a JSON object) to path with the
// version field, keeping the current file as <path>.bak unless
// spec.NoBackup. A read-only store is not written (ErrReadOnly).
func SaveJSON(path string, spec Spec, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return Save(path, spec, b)
}

// Save is SaveJSON for an already marshalled object.
func Save(path string, spec Spec, body []byte) error {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(body, &doc); err != nil || doc == nil {
		return fmt.Errorf("store: %s: content must be a JSON object", filepath.Base(path))
	}
	doc[VersionKey] = json.RawMessage(strconv.Itoa(spec.Version))
	out, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	if spec.Indent {
		out, err = indent(out)
		if err != nil {
			return err
		}
	}
	out = append(out, '\n')
	e := reg.entry(path, spec.Name)
	e.mu.Lock()
	defer e.mu.Unlock()
	if reg.readOnly(path) {
		return fmt.Errorf("%w: %s", ErrReadOnly, filepath.Base(path))
	}
	var before func()
	if !spec.NoBackup {
		before = func() { keepBackup(path) }
	}
	return writeAtomic(path, spec.Perm, func(w io.Writer) error {
		_, err := w.Write(out)
		return err
	}, before)
}

func indent(b []byte) ([]byte, error) {
	var buf bytes.Buffer
	if err := json.Indent(&buf, b, "", "  "); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// keepBackup makes the current file the previous generation (a hard link,
// or a copy where links are not possible). Best effort.
func keepBackup(path string) {
	if _, err := os.Lstat(path); err != nil {
		return // nothing to keep (first save, or the file was moved aside)
	}
	bak := BackupPath(path)
	tmp := bak + tempInfix + strconv.FormatInt(time.Now().UnixNano(), 36)
	if err := os.Link(path, tmp); err != nil {
		if err := copyFile(path, tmp); err != nil {
			os.Remove(tmp)
			return
		}
	}
	if err := os.Rename(tmp, bak); err != nil {
		os.Remove(tmp)
	}
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, DefaultPerm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// Quarantine moves path aside as <path>.corrupt-<timestamp> and keeps only
// the newest three such copies. It returns the new name.
func Quarantine(path string) (string, error) {
	stamp := time.Now().Format("20060102-150405")
	dst := path + ".corrupt-" + stamp
	for i := 2; ; i++ {
		if _, err := os.Lstat(dst); errors.Is(err, fs.ErrNotExist) {
			break
		}
		dst = path + ".corrupt-" + stamp + "-" + strconv.Itoa(i)
	}
	if err := os.Rename(path, dst); err != nil {
		return "", err
	}
	syncDir(filepath.Dir(path))
	pruneCorrupt(path)
	return dst, nil
}

// corruptCopies lists the quarantined copies of path, oldest first.
func corruptCopies(path string) []string {
	m, _ := filepath.Glob(globEscape(path) + ".corrupt-*")
	sort.Slice(m, func(i, j int) bool { return corruptKey(m[i]) < corruptKey(m[j]) })
	return m
}

// corruptKey orders "x.corrupt-20261205-101010" before "…-101010-2".
func corruptKey(p string) string {
	i := strings.LastIndex(p, ".corrupt-")
	s := p[i+len(".corrupt-"):]
	n := 1
	if len(s) > 15 && s[15] == '-' {
		n, _ = strconv.Atoi(s[16:])
		s = s[:15]
	}
	return fmt.Sprintf("%s-%06d", s, n)
}

func pruneCorrupt(path string) {
	m := corruptCopies(path)
	for len(m) > keepCorrupt {
		os.Remove(m[0])
		m = m[1:]
	}
}

func globEscape(p string) string {
	r := strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`)
	return r.Replace(p)
}

// IsCopyName reports whether name (a base name) is the previous generation
// (<base>.bak) or a quarantined copy (<base>.corrupt-*) of the store named
// base.
func IsCopyName(name, base string) bool {
	return name == base+".bak" || strings.HasPrefix(name, base+".corrupt-")
}

// DropCopies deletes a store's previous generation (.bak) and quarantined
// copies, keeping the store itself: after "Forget this folder" no older
// copy may bring back what was forgotten when it is restored.
func DropCopies(path string) error {
	var first error
	for _, p := range append([]string{BackupPath(path)}, corruptCopies(path)...) {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) && first == nil {
			first = err
		}
	}
	return first
}

// Remove deletes a store with its previous generation and quarantined
// copies (for "Delete Strom Mind data": nothing of it may stay behind) and
// forgets its issue.
func Remove(path string) error {
	var first error
	for _, p := range append([]string{path, BackupPath(path)}, corruptCopies(path)...) {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) && first == nil {
			first = err
		}
	}
	reg.forget(path)
	return first
}

func (s Spec) label(path string) string {
	if s.Name != "" {
		return s.Name + " (" + filepath.Base(path) + ")"
	}
	return filepath.Base(path)
}

func errText(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}
