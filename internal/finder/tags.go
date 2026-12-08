package finder

// Finder tags: the extended attribute com.apple.metadata:_kMDItemUserTags
// holds a binary plist array of strings "Name\nColorIndex" (index 0–7, the
// "\n<index>" suffix is omitted for colourless tags). The attribute is read
// and written with getxattr/setxattr (no xattr CLI), on the item itself: a
// symbolic link is never followed.
//
// On non-darwin systems, and in --test mode (SetTagTestMode), the attribute
// is stored as "user.com.apple.metadata:_kMDItemUserTags" because Linux only
// allows user.* attributes for unprivileged processes and tests must never
// touch real Finder tags.

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// Tag is a Finder tag.
type Tag struct {
	Name  string `json:"name"`
	Color string `json:"color"` // none|gray|green|purple|blue|yellow|red|orange
}

// TagColors lists the colour names by Finder's colour index.
var TagColors = []string{"none", "gray", "green", "purple", "blue", "yellow", "red", "orange"}

// DefaultTags are Finder's seven colour tags (English names, Finder order).
var DefaultTags = []Tag{
	{"Red", "red"}, {"Orange", "orange"}, {"Yellow", "yellow"}, {"Green", "green"},
	{"Blue", "blue"}, {"Purple", "purple"}, {"Gray", "gray"},
}

// TagXattr is the real attribute name.
const TagXattr = "com.apple.metadata:_kMDItemUserTags"

var tagTestMode atomic.Bool

// SetTagTestMode switches ReadTags/WriteTags to the user.* attribute name.
func SetTagTestMode(on bool) { tagTestMode.Store(on) }

// TagAttrName returns the attribute name in use.
func TagAttrName() string {
	if runtime.GOOS != "darwin" || tagTestMode.Load() {
		return "user." + TagXattr
	}
	return TagXattr
}

// ErrXattrUnsupported is returned when the platform or file system has no
// extended attribute support.
var ErrXattrUnsupported = errors.New("extended attributes are not supported here")

// ErrTagsOnSymlink is returned where the system keeps no tags on a symbolic
// link itself (Linux). Tags are never written to a link's target instead.
var ErrTagsOnSymlink = errors.New("tags can't be set on a symbolic link here")

// ErrTagsTooLarge is returned for a tag attribute above tagMaxXattr, and
// for one whose names add up to more than it can hold (see DecodeTags).
var ErrTagsTooLarge = errors.New("the tags attribute is too large")

// tagMaxXattr caps the tag attribute ReadTags accepts. Finder writes well
// under 1 KB even for many tags; the value travels with files from outside
// (archives with AppleDouble data, external disks, shares), so a crafted
// one must not cost more than a small, fixed amount to look at.
var tagMaxXattr = 64 << 10

func colorIndex(c string) int {
	c = strings.ToLower(strings.TrimSpace(c))
	if c == "grey" {
		c = "gray"
	}
	for i, n := range TagColors {
		if n == c {
			return i
		}
	}
	return 0
}

func colorName(i int) string {
	if i < 0 || i >= len(TagColors) {
		return "none"
	}
	return TagColors[i]
}

// NormalizeTag trims the name and canonicalizes the colour.
func NormalizeTag(t Tag) Tag {
	return Tag{Name: strings.TrimSpace(strings.ReplaceAll(t.Name, "\n", " ")), Color: colorName(colorIndex(t.Color))}
}

// tagNameBytesPerByte bounds the names DecodeTags returns by the size of
// the attribute. Writers share equal strings, so the top array may refer
// to one string object many times: 16,000 refs to one 32 KB string fit in
// 64 KB and would come out as 16,000 tags of 32 KB, written out again on
// every listing. A name stored once gives at most 1.5 output bytes per
// stored byte (ASCII one, UTF-16 two stored bytes for at most three UTF-8
// bytes), so twice the attribute size never refuses a value Finder writes.
const tagNameBytesPerByte = 2

// DecodeTags parses the attribute value. Names are unique, compared
// case-insensitively like Finder (the first one wins), and their bytes,
// duplicates included, add up to at most twice the size of data; a value
// past that is refused with ErrTagsTooLarge.
func DecodeTags(data []byte) ([]Tag, error) {
	if len(data) == 0 {
		return []Tag{}, nil
	}
	pl, err := ParsePlist(data)
	if err != nil {
		return nil, err
	}
	arr, ok := pl.([]any)
	if !ok {
		return nil, fmt.Errorf("tags: expected an array, got %T", pl)
	}
	budget := tagNameBytesPerByte * len(data)
	seen := map[string]bool{}
	out := make([]Tag, 0, min(len(arr), 64))
	for _, e := range arr {
		s, ok := e.(string)
		if !ok {
			continue
		}
		// Charged before anything else is done with the name, so a
		// repeated long name costs no more than its share of the budget.
		if budget -= len(s); budget < 0 {
			return nil, fmt.Errorf("%w: the names add up to more than the attribute holds", ErrTagsTooLarge)
		}
		name, idx := s, 0
		if i := strings.LastIndexByte(s, '\n'); i >= 0 {
			name = s[:i]
			idx, _ = strconv.Atoi(s[i+1:])
		}
		k := strings.ToLower(name)
		if name == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, Tag{Name: name, Color: colorName(idx)})
	}
	return out, nil
}

// EncodeTags builds the attribute value.
func EncodeTags(tags []Tag) ([]byte, error) {
	arr := make([]any, 0, len(tags))
	for _, t := range tags {
		t = NormalizeTag(t)
		if t.Name == "" {
			continue
		}
		s := t.Name
		if i := colorIndex(t.Color); i != 0 {
			s += "\n" + strconv.Itoa(i)
		}
		arr = append(arr, s)
	}
	return MarshalBplist(arr)
}

// tagLocks serialise the read-modify-write of an item's tags inside Strom:
// the API, folder rules and Shortcuts would otherwise interleave and the
// last writer would drop the other's tags. Striped by the item's device
// and inode, so that every spelling of its path takes the same stripe (a
// rule on a folder the user browses through a symlink, another case on a
// case-insensitive volume, a hard link); by the cleaned path when the item
// cannot be looked up, in which case reading its tags fails anyway. Two
// items that share a stripe only wait for each other a little.
var tagLocks [64]sync.Mutex

func tagLock(path string) *sync.Mutex {
	h := fnv.New64a()
	if dev, ino, ok := itemID(path); ok {
		var b [16]byte
		binary.LittleEndian.PutUint64(b[:8], dev)
		binary.LittleEndian.PutUint64(b[8:], ino)
		h.Write(b[:])
	} else {
		h.Write([]byte(filepath.Clean(path)))
	}
	return &tagLocks[h.Sum64()%uint64(len(tagLocks))]
}

// ReadTags returns the Finder tags of path (empty slice when none).
func ReadTags(path string) ([]Tag, error) {
	data, err := getxattr(path, TagAttrName(), tagMaxXattr)
	if err != nil {
		if errors.Is(err, errNoAttr) {
			if _, serr := os.Lstat(path); serr != nil {
				return nil, serr
			}
			return []Tag{}, nil
		}
		return nil, &os.PathError{Op: "getxattr", Path: path, Err: err}
	}
	return DecodeTags(data)
}

// WriteTags replaces the Finder tags of path. An empty list removes the
// attribute. Duplicate names (case-insensitive, like Finder) keep the first.
func WriteTags(path string, tags []Tag) error {
	mu := tagLock(path)
	mu.Lock()
	defer mu.Unlock()
	return writeTags(path, tags)
}

// cleanTags is the list writeTags stores: names normalised, empty and
// duplicate names (case-insensitive, like Finder) dropped, the first one
// winning.
func cleanTags(tags []Tag) []Tag {
	seen := map[string]bool{}
	clean := make([]Tag, 0, len(tags))
	for _, t := range tags {
		t = NormalizeTag(t)
		k := strings.ToLower(t.Name)
		if t.Name == "" || seen[k] {
			continue
		}
		seen[k] = true
		clean = append(clean, t)
	}
	return clean
}

func writeTags(path string, tags []Tag) error {
	clean := cleanTags(tags)
	if _, err := os.Lstat(path); err != nil {
		return err
	}
	if len(clean) == 0 {
		err := removexattr(path, TagAttrName())
		if err != nil && !errors.Is(err, errNoAttr) {
			return &os.PathError{Op: "removexattr", Path: path, Err: err}
		}
		return nil
	}
	data, err := EncodeTags(clean)
	if err != nil {
		return err
	}
	if err := setxattr(path, TagAttrName(), data); err != nil {
		return &os.PathError{Op: "setxattr", Path: path, Err: err}
	}
	return nil
}

// ChangeTags adds (or recolours) and removes tags on path and returns the
// resulting list. Removal matches names case-insensitively.
func ChangeTags(path string, add []Tag, remove []string) ([]Tag, error) {
	_, after, err := UpdateTags(path, add, remove)
	return after, err
}

// UpdateTags is ChangeTags that also returns the list before the change,
// read under the same lock (for undo). after is the list as stored. When
// nothing changes, nothing is written and after equals before.
func UpdateTags(path string, add []Tag, remove []string) (before, after []Tag, err error) {
	mu := tagLock(path)
	mu.Lock()
	defer mu.Unlock()
	cur, err := ReadTags(path)
	if err != nil {
		return nil, nil, err
	}
	rm := map[string]bool{}
	for _, n := range remove {
		rm[strings.ToLower(strings.TrimSpace(n))] = true
	}
	next := []Tag{}
	for _, t := range cur {
		if !rm[strings.ToLower(t.Name)] {
			next = append(next, t)
		}
	}
	for _, a := range add {
		a = NormalizeTag(a)
		if a.Name == "" {
			continue
		}
		found := false
		for i := range next {
			if strings.EqualFold(next[i].Name, a.Name) {
				next[i].Color, found = a.Color, true
			}
		}
		if !found {
			next = append(next, a)
		}
	}
	if TagsEqual(cur, next) {
		return cur, cur, nil
	}
	next = cleanTags(next)
	if err := writeTags(path, next); err != nil {
		return nil, nil, err
	}
	return cur, next, nil
}

// AddTags adds the tags path does not have yet (names compared
// case-insensitively) and leaves every tag it already has exactly as it is,
// its colour included (UpdateTags would recolour it). It returns the list
// before and after, read under one lock; when nothing is missing nothing is
// written and after equals before.
func AddTags(path string, add []Tag) (before, after []Tag, err error) {
	mu := tagLock(path)
	mu.Lock()
	defer mu.Unlock()
	cur, err := ReadTags(path)
	if err != nil {
		return nil, nil, err
	}
	next := append([]Tag{}, cur...)
	for _, a := range add {
		a = NormalizeTag(a)
		if a.Name == "" {
			continue
		}
		if _, there := findTag(next, a.Name); !there {
			next = append(next, a)
		}
	}
	if len(next) == len(cur) {
		return cur, cur, nil
	}
	next = cleanTags(next)
	if err := writeTags(path, next); err != nil {
		return nil, nil, err
	}
	return cur, next, nil
}

// TagsEqual reports whether a and b hold the same tags in the same order.
func TagsEqual(a, b []Tag) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func findTag(list []Tag, name string) (Tag, bool) {
	for _, t := range list {
		if strings.EqualFold(t.Name, name) {
			return t, true
		}
	}
	return Tag{}, false
}

// RevertTags undoes the change from before to after on path and keeps what
// changed since: a tag the change added is removed if it is still there, a
// tag it removed is put back if it is missing, and a tag it recoloured gets
// its old colour back if it still has the new one. Writing the whole old
// list instead would drop tags set in the meantime.
func RevertTags(path string, before, after []Tag) error {
	mu := tagLock(path)
	mu.Lock()
	defer mu.Unlock()
	cur, err := ReadTags(path)
	if err != nil {
		return err
	}
	next := make([]Tag, 0, len(cur)+len(before))
	for _, t := range cur {
		b, inBefore := findTag(before, t.Name)
		a, inAfter := findTag(after, t.Name)
		switch {
		case inAfter && !inBefore:
			continue // added by the change
		case inAfter && inBefore && a.Color != b.Color && t.Color == a.Color:
			t.Color = b.Color // recoloured by the change, not since
		}
		next = append(next, t)
	}
	for _, b := range before {
		if _, inAfter := findTag(after, b.Name); inAfter {
			continue
		}
		if _, there := findTag(next, b.Name); !there {
			next = append(next, b) // removed by the change
		}
	}
	if TagsEqual(cur, next) {
		return nil
	}
	return writeTags(path, next)
}

// KnownTags returns the user's tag list from
// ~/Library/SyncedPreferences/com.apple.finder.plist (FinderTagDict →
// FinderTags: [{"n":name,"l":colorIndex}]), else DefaultTags.
func KnownTags(home string) []Tag {
	data, err := os.ReadFile(filepath.Join(home, "Library", "SyncedPreferences", "com.apple.finder.plist"))
	if err == nil {
		if tags := knownTagsFrom(data); len(tags) > 0 {
			return tags
		}
	}
	return append([]Tag(nil), DefaultTags...)
}

func knownTagsFrom(data []byte) []Tag {
	pl, err := ParsePlist(data)
	if err != nil {
		return nil
	}
	var found []any
	visits := 0
	var walk func(v any, depth int)
	walk = func(v any, depth int) {
		visits++
		if found != nil || depth > 16 || visits > 100000 {
			return
		}
		switch x := v.(type) {
		case map[string]any:
			if arr, ok := x["FinderTags"].([]any); ok {
				found = arr
				return
			}
			for _, c := range x {
				walk(c, depth+1)
			}
		case []any:
			for _, c := range x {
				walk(c, depth+1)
			}
		}
	}
	walk(pl, 0)
	var out []Tag
	seen := map[string]bool{}
	for _, e := range found {
		m, ok := e.(map[string]any)
		if !ok {
			continue
		}
		n, _ := m["n"].(string)
		if n == "" || seen[strings.ToLower(n)] {
			continue
		}
		seen[strings.ToLower(n)] = true
		idx, _ := m["l"].(int64)
		out = append(out, Tag{Name: n, Color: colorName(int(idx))})
	}
	return out
}
