package finder

// Apple bookmark data ("book" blobs, as produced by
// -[NSURL bookmarkDataWithOptions:...] and stored in .sfl2/.sfl3 items).
//
// IMPORTANT: Apple does not document this format. The layout below follows
// public reverse-engineering (e.g. the mac_alias project's bookmark.py and
// forensic write-ups of .sfl2 files) and must be validated against real
// files on a Mac. The darwin build cross-checks the result with
// NSURL bookmark APIs through JXA (see favorites_darwin.go).
//
//	header (little-endian):
//	  0  "book"            magic ("alis" also accepted)
//	  4  uint32 total size
//	  8  uint32 version    (0x10040000)
//	 12  uint32 header size (data area starts here, normally 48)
//	data area (offsets below are relative to its start):
//	  0  uint32 offset of the first TOC
//	  items:  uint32 length, uint32 type, payload, padded to 4 bytes
//	  TOC:    uint32 size, uint32 magic 0xFFFFFFFE, uint32 id,
//	          uint32 next TOC offset (0 = last), uint32 count,
//	          count × {uint32 key, uint32 item offset, uint32 reserved}
//	          (key with the high bit set = offset of a string item)
//
// Item types: 0x0101 UTF-8 string, 0x0201 data, 0x03xx number (low byte =
// CFNumberType), 0x0400 date (big-endian float64 seconds since 2001),
// 0x0500/0x0501 false/true, 0x0601 array of item offsets, 0x0701 dict
// (key/value offset pairs), 0x0801 UUID, 0x0901 absolute URL, 0x0902
// relative URL (base, relative offsets), 0x0A01 null.

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strings"
	"time"
)

// Bookmark TOC keys (subset).
const (
	BmkPath            = 0x1004 // array of path components
	BmkCNIDPath        = 0x1005
	BmkFileProperties  = 0x1010
	BmkVolumePath      = 0x2002
	BmkVolumeURL       = 0x2005
	BmkVolumeName      = 0x2010
	BmkVolumeUUID      = 0x2011
	BmkVolumeIsRoot    = 0x2030
	BmkCreationOptions = 0xD010
	BmkDisplayName     = 0xF017
	// BmkURL is where this package's encoder stores the URL of URL-only
	// bookmarks. Real files may use other keys, so the decoder scans every
	// TOC value of URL type.
	BmkURL = 0xF080
)

const (
	bmString  = 0x0100
	bmData    = 0x0200
	bmNumber  = 0x0300
	bmDate    = 0x0400
	bmBool    = 0x0500
	bmArray   = 0x0600
	bmDict    = 0x0700
	bmUUID    = 0x0800
	bmURL     = 0x0900
	bmNull    = 0x0A00
	bmTOCMag  = 0xFFFFFFFE
	bmMaxSize = 16 << 20
)

// BookmarkURL is a URL value inside bookmark data.
type BookmarkURL string

// Bookmark is the decoded subset of an Apple bookmark.
type Bookmark struct {
	Path         string // POSIX path from the 0x1004 components ("" if absent)
	URL          string // first URL value found (URL-only bookmarks)
	DisplayName  string
	VolumePath   string
	VolumeName   string
	VolumeIsRoot bool
	// Items holds every decoded TOC value of the first TOC, keyed by
	// numeric key (string keys are not included).
	Items map[uint32]any
}

type bmReader struct {
	data  []byte // data area
	items int    // values decoded so far (shared sub-items count each time)
}

// bmMaxItems bounds the work per bookmark: arrays may reference the same
// item many times, which would otherwise blow up exponentially.
const bmMaxItems = 1 << 16

// ParseBookmark decodes Apple bookmark data.
func ParseBookmark(b []byte) (*Bookmark, error) {
	if len(b) < 16 {
		return nil, errors.New("bookmark: too short")
	}
	if len(b) > bmMaxSize {
		return nil, errors.New("bookmark: too large")
	}
	magic := string(b[0:4])
	if magic != "book" && magic != "alis" {
		return nil, fmt.Errorf("bookmark: bad magic %q", magic)
	}
	size := binary.LittleEndian.Uint32(b[4:8])
	hdr := binary.LittleEndian.Uint32(b[12:16])
	if size >= 16 && int(size) <= len(b) {
		b = b[:size]
	}
	if hdr < 16 || int(hdr)+4 > len(b) {
		return nil, fmt.Errorf("bookmark: bad header size %d", hdr)
	}
	r := &bmReader{data: b[hdr:]}
	tocOff := binary.LittleEndian.Uint32(r.data[0:4])
	bm := &Bookmark{Items: map[uint32]any{}}
	seen := map[uint32]bool{}
	first := true
	for tocOff != 0 {
		if seen[tocOff] || len(seen) > 64 {
			return nil, errors.New("bookmark: TOC loop")
		}
		seen[tocOff] = true
		if uint64(tocOff)+20 > uint64(len(r.data)) {
			return nil, fmt.Errorf("bookmark: TOC offset %d out of range", tocOff)
		}
		t := r.data[tocOff:]
		if binary.LittleEndian.Uint32(t[4:8]) != bmTOCMag {
			return nil, errors.New("bookmark: bad TOC magic")
		}
		next := binary.LittleEndian.Uint32(t[12:16])
		count := binary.LittleEndian.Uint32(t[16:20])
		if uint64(count)*12 > uint64(len(t))-20 {
			return nil, errors.New("bookmark: TOC overruns data")
		}
		for i := uint32(0); i < count; i++ {
			e := t[20+12*i:]
			key := binary.LittleEndian.Uint32(e[0:4])
			off := binary.LittleEndian.Uint32(e[4:8])
			if key&0x80000000 != 0 {
				continue // string-keyed entry (not used here)
			}
			v, err := r.item(off, 0)
			if err != nil {
				// One bad value must not hide the path; record and go on.
				continue
			}
			if _, dup := bm.Items[key]; dup && !first {
				continue
			}
			bm.Items[key] = v
		}
		first = false
		tocOff = next
	}
	if len(bm.Items) == 0 {
		return nil, errors.New("bookmark: no TOC entries")
	}
	if comps, ok := bm.Items[BmkPath].([]any); ok {
		parts := make([]string, 0, len(comps))
		for _, c := range comps {
			s, ok := c.(string)
			if !ok {
				return nil, errors.New("bookmark: non-string path component")
			}
			parts = append(parts, s)
		}
		bm.Path = "/" + strings.Join(parts, "/")
	}
	bm.DisplayName, _ = bm.Items[BmkDisplayName].(string)
	bm.VolumeName, _ = bm.Items[BmkVolumeName].(string)
	switch v := bm.Items[BmkVolumePath].(type) {
	case string:
		bm.VolumePath = v
	case BookmarkURL:
		bm.VolumePath = fileURLPath(string(v))
	}
	if bm.VolumePath == "" {
		if u, ok := bm.Items[BmkVolumeURL].(BookmarkURL); ok {
			bm.VolumePath = fileURLPath(string(u))
		}
	}
	bm.VolumeIsRoot, _ = bm.Items[BmkVolumeIsRoot].(bool)
	// URL: prefer our own key, then any URL-typed value that is not a volume URL.
	if u, ok := bm.Items[BmkURL].(BookmarkURL); ok {
		bm.URL = string(u)
	} else {
		keys := make([]int, 0, len(bm.Items))
		for k := range bm.Items {
			keys = append(keys, int(k))
		}
		sort.Ints(keys)
		for _, k := range keys {
			if k == BmkVolumeURL || k == BmkVolumePath {
				continue
			}
			if u, ok := bm.Items[uint32(k)].(BookmarkURL); ok {
				bm.URL = string(u)
				break
			}
		}
	}
	if bm.Path == "" && bm.URL == "" {
		return nil, errors.New("bookmark: neither path nor URL")
	}
	return bm, nil
}

// fileURLPath converts a file:// URL to a POSIX path ("" for other URLs).
func fileURLPath(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "file" {
		return ""
	}
	p := u.Path
	if len(p) > 1 {
		p = strings.TrimRight(p, "/")
	}
	return p
}

func (r *bmReader) item(off uint32, depth int) (any, error) {
	if depth > 32 {
		return nil, errors.New("bookmark: nesting too deep")
	}
	r.items++
	if r.items > bmMaxItems {
		return nil, errors.New("bookmark: too many items")
	}
	if uint64(off)+8 > uint64(len(r.data)) {
		return nil, fmt.Errorf("bookmark: item offset %d out of range", off)
	}
	n := binary.LittleEndian.Uint32(r.data[off : off+4])
	typ := binary.LittleEndian.Uint32(r.data[off+4 : off+8])
	if uint64(off)+8+uint64(n) > uint64(len(r.data)) {
		return nil, fmt.Errorf("bookmark: item at %d overruns data", off)
	}
	p := r.data[off+8 : off+8+n]
	switch typ & 0xFFFFFF00 {
	case bmString:
		return string(p), nil
	case bmData:
		return append([]byte(nil), p...), nil
	case bmNumber:
		switch typ & 0xFF {
		case 1:
			if n >= 1 {
				return int64(int8(p[0])), nil
			}
		case 2:
			if n >= 2 {
				return int64(int16(binary.LittleEndian.Uint16(p))), nil
			}
		case 3, 9: // SInt32, CFIndex on 32-bit
			if n >= 4 {
				return int64(int32(binary.LittleEndian.Uint32(p))), nil
			}
		case 4, 10, 11: // SInt64, CFIndex, NSInteger
			if n >= 8 {
				return int64(binary.LittleEndian.Uint64(p)), nil
			}
		case 5:
			if n >= 4 {
				return float64(math.Float32frombits(binary.LittleEndian.Uint32(p))), nil
			}
		case 6:
			if n >= 8 {
				return math.Float64frombits(binary.LittleEndian.Uint64(p)), nil
			}
		}
		return nil, fmt.Errorf("bookmark: unsupported number type 0x%x", typ)
	case bmDate:
		if n < 8 {
			return nil, errors.New("bookmark: short date")
		}
		return plistDate(math.Float64frombits(binary.BigEndian.Uint64(p))), nil
	case bmBool:
		return typ&0xFF == 1, nil
	case bmArray:
		out := make([]any, 0, n/4)
		for i := uint32(0); i+4 <= n; i += 4 {
			v, err := r.item(binary.LittleEndian.Uint32(p[i:]), depth+1)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	case bmDict:
		m := map[string]any{}
		for i := uint32(0); i+8 <= n; i += 8 {
			k, err := r.item(binary.LittleEndian.Uint32(p[i:]), depth+1)
			if err != nil {
				return nil, err
			}
			v, err := r.item(binary.LittleEndian.Uint32(p[i+4:]), depth+1)
			if err != nil {
				return nil, err
			}
			m[fmt.Sprint(k)] = v
		}
		return m, nil
	case bmUUID:
		if n != 16 {
			return nil, errors.New("bookmark: bad UUID")
		}
		return formatUUID(p), nil
	case bmURL:
		if typ&0xFF == 2 { // relative: base + relative
			if n < 8 {
				return nil, errors.New("bookmark: short relative URL")
			}
			base, err := r.item(binary.LittleEndian.Uint32(p[0:4]), depth+1)
			if err != nil {
				return nil, err
			}
			rel, err := r.item(binary.LittleEndian.Uint32(p[4:8]), depth+1)
			if err != nil {
				return nil, err
			}
			bs := fmt.Sprint(base)
			rs := fmt.Sprint(rel)
			if bu, err := url.Parse(bs); err == nil {
				if ru, err := url.Parse(rs); err == nil {
					return BookmarkURL(bu.ResolveReference(ru).String()), nil
				}
			}
			return BookmarkURL(bs + rs), nil
		}
		return BookmarkURL(string(p)), nil
	case bmNull:
		return nil, nil
	}
	return nil, fmt.Errorf("bookmark: unknown item type 0x%x", typ)
}

// ---------------------------------------------------------------- encoder

// BookmarkSpec describes a bookmark for BuildBookmark (test fixtures and
// the --test mode fixture generator; the app never writes bookmarks into
// Finder's files).
type BookmarkSpec struct {
	Path         string // absolute POSIX path; "" for URL-only bookmarks
	URL          string // stored under BmkURL when set
	DisplayName  string
	VolumePath   string
	VolumeName   string
	VolumeIsRoot bool
	Created      time.Time
}

type bmWriter struct {
	buf bytes.Buffer // data area
}

func (w *bmWriter) put(typ uint32, payload []byte) uint32 {
	off := uint32(w.buf.Len())
	var h [8]byte
	binary.LittleEndian.PutUint32(h[0:], uint32(len(payload)))
	binary.LittleEndian.PutUint32(h[4:], typ)
	w.buf.Write(h[:])
	w.buf.Write(payload)
	for w.buf.Len()%4 != 0 {
		w.buf.WriteByte(0)
	}
	return off
}

func (w *bmWriter) offsets(offs []uint32) []byte {
	b := make([]byte, 4*len(offs))
	for i, o := range offs {
		binary.LittleEndian.PutUint32(b[4*i:], o)
	}
	return b
}

// BuildBookmark encodes spec in the layout ParseBookmark reads.
func BuildBookmark(spec BookmarkSpec) []byte {
	w := &bmWriter{}
	w.buf.Write([]byte{0, 0, 0, 0}) // first TOC offset, patched below
	type entry struct{ key, off uint32 }
	var toc []entry
	if spec.Path != "" {
		var offs []uint32
		for _, c := range strings.Split(strings.Trim(spec.Path, "/"), "/") {
			if c == "" {
				continue
			}
			offs = append(offs, w.put(bmString|1, []byte(c)))
		}
		toc = append(toc, entry{BmkPath, w.put(bmArray|1, w.offsets(offs))})
		// CNID path with fake inode numbers, like real bookmarks carry.
		var cn []uint32
		for i := range offs {
			var v [8]byte
			binary.LittleEndian.PutUint64(v[:], uint64(1000+i))
			cn = append(cn, w.put(bmNumber|4, v[:]))
		}
		toc = append(toc, entry{BmkCNIDPath, w.put(bmArray|1, w.offsets(cn))})
	}
	if !spec.Created.IsZero() {
		var v [8]byte
		binary.BigEndian.PutUint64(v[:], math.Float64bits(spec.Created.Sub(appleEpoch).Seconds()))
		toc = append(toc, entry{0x1040, w.put(bmDate, v[:])})
	}
	if spec.VolumePath != "" {
		toc = append(toc, entry{BmkVolumePath, w.put(bmString|1, []byte(spec.VolumePath))})
		u := (&url.URL{Scheme: "file", Path: strings.TrimRight(spec.VolumePath, "/") + "/"}).String()
		toc = append(toc, entry{BmkVolumeURL, w.put(bmURL|1, []byte(u))})
	}
	if spec.VolumeName != "" {
		toc = append(toc, entry{BmkVolumeName, w.put(bmString|1, []byte(spec.VolumeName))})
	}
	if spec.VolumeIsRoot {
		toc = append(toc, entry{BmkVolumeIsRoot, w.put(bmBool|1, nil)})
	}
	{
		var v [4]byte
		binary.LittleEndian.PutUint32(v[:], 0x20000200)
		toc = append(toc, entry{BmkCreationOptions, w.put(bmNumber|3, v[:])})
	}
	if spec.DisplayName != "" {
		toc = append(toc, entry{BmkDisplayName, w.put(bmString|1, []byte(spec.DisplayName))})
	}
	if spec.URL != "" {
		toc = append(toc, entry{BmkURL, w.put(bmURL|1, []byte(spec.URL))})
	}
	sort.Slice(toc, func(i, j int) bool { return toc[i].key < toc[j].key })
	tocOff := uint32(w.buf.Len())
	var t [20]byte
	binary.LittleEndian.PutUint32(t[0:], uint32(12+12*len(toc)))
	binary.LittleEndian.PutUint32(t[4:], bmTOCMag)
	binary.LittleEndian.PutUint32(t[8:], 1)
	binary.LittleEndian.PutUint32(t[12:], 0)
	binary.LittleEndian.PutUint32(t[16:], uint32(len(toc)))
	w.buf.Write(t[:])
	for _, e := range toc {
		var r [12]byte
		binary.LittleEndian.PutUint32(r[0:], e.key)
		binary.LittleEndian.PutUint32(r[4:], e.off)
		w.buf.Write(r[:])
	}
	data := w.buf.Bytes()
	binary.LittleEndian.PutUint32(data[0:], tocOff)
	const hdr = 48
	out := make([]byte, hdr, hdr+len(data))
	copy(out, "book")
	binary.LittleEndian.PutUint32(out[4:], uint32(hdr+len(data)))
	binary.LittleEndian.PutUint32(out[8:], 0x10040000)
	binary.LittleEndian.PutUint32(out[12:], hdr)
	return append(out, data...)
}
