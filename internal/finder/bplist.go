// Package finder adopts the user's macOS Finder setup: sidebar favorites
// (.sfl2/.sfl3 NSKeyedArchiver files with Apple bookmark data), Finder
// preferences and Finder tags (xattr). Writing to the Finder sidebar is an
// experimental osascript/JXA path (DESIGN 12: no Swift helper).
//
// Everything here is stdlib-only. The binary-plist, NSKeyedArchiver and
// bookmark formats are documented by Apple only partially (bplist: CF
// sources, CFBinaryPList.c); the bookmark layout was reconstructed from
// public reverse-engineering write-ups. See the per-file notes on what must
// be validated on a real Mac.
package finder

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sort"
	"time"
	"unicode/utf16"
)

// Value model shared by the binary and the XML plist readers:
//
//	nil            null ($null)
//	bool
//	int64          integers (unsigned 128-bit values are truncated to their low 64 bits)
//	float64        real
//	time.Time      date
//	[]byte         data
//	string         ASCII / UTF-16 string
//	UID            CF$UID (NSKeyedArchiver object reference)
//	[]any          array
//	Set            set
//	map[string]any dictionary (non-string keys are formatted with %v)

// UID is a bplist UID object (CF$UID), used by NSKeyedArchiver.
type UID uint64

// Set is a bplist set.
type Set []any

// appleEpoch is the reference date of plist dates (2001-01-01 UTC).
var appleEpoch = time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)

// Limits that protect the parser against hostile or corrupt input.
const (
	bpMaxObjects = 1 << 22  // objects in one file
	bpMaxDepth   = 512      // nesting depth
	bpMaxFile    = 64 << 20 // bytes
)

// ErrNotBplist is returned when the data does not start with "bplist00".
var ErrNotBplist = errors.New("bplist: missing bplist00 header")

// IsBplist reports whether data looks like a binary plist.
func IsBplist(data []byte) bool { return bytes.HasPrefix(data, []byte("bplist00")) }

type bpReader struct {
	buf       []byte
	offsets   []uint64
	refSize   int
	cache     map[uint64]any
	inProg    map[uint64]bool
	numObject uint64
	// budget is the decoding work left (see spend).
	budget uint64
}

// bpWorkPerByte bounds the decoding work by the input size. Each object
// is decoded once per object index, but nothing stops the offset table
// from pointing many indexes at the same bytes (or at overlapping
// collections), and every alias is then decoded again: a 100 KB value
// could build gigabytes of slices. A well-formed file spends at most one
// unit per byte (every object takes at least one byte per unit charged);
// twice that leaves room and still caps the output near the input size.
const bpWorkPerByte = 2

var errBplistWork = errors.New("bplist: too much decoding work for the file size (aliased objects)")

// spend charges n units of work (one per object, per collection ref and
// per string or data byte) before the matching allocation.
func (r *bpReader) spend(n uint64) error {
	if n > r.budget {
		return errBplistWork
	}
	r.budget -= n
	return nil
}

// ParseBplist decodes a binary property list ("bplist00").
func ParseBplist(data []byte) (any, error) {
	if !IsBplist(data) {
		return nil, ErrNotBplist
	}
	if len(data) > bpMaxFile {
		return nil, fmt.Errorf("bplist: file too large (%d bytes)", len(data))
	}
	if len(data) < 8+32 {
		return nil, errors.New("bplist: truncated")
	}
	tr := data[len(data)-32:]
	offIntSize := int(tr[6])
	refSize := int(tr[7])
	numObjects := binary.BigEndian.Uint64(tr[8:16])
	top := binary.BigEndian.Uint64(tr[16:24])
	tableOff := binary.BigEndian.Uint64(tr[24:32])
	if offIntSize < 1 || offIntSize > 8 || refSize < 1 || refSize > 8 {
		return nil, fmt.Errorf("bplist: bad trailer sizes (offset %d, ref %d)", offIntSize, refSize)
	}
	if numObjects == 0 || numObjects > bpMaxObjects {
		return nil, fmt.Errorf("bplist: bad object count %d", numObjects)
	}
	if top >= numObjects {
		return nil, fmt.Errorf("bplist: top object %d out of range", top)
	}
	end := uint64(len(data) - 32)
	if tableOff < 8 || tableOff > end || numObjects*uint64(offIntSize) > end-tableOff {
		return nil, errors.New("bplist: offset table out of range")
	}
	r := &bpReader{buf: data[:end], refSize: refSize, numObject: numObjects,
		cache: map[uint64]any{}, inProg: map[uint64]bool{},
		budget: bpWorkPerByte * uint64(len(data))}
	r.offsets = make([]uint64, numObjects)
	for i := uint64(0); i < numObjects; i++ {
		p := tableOff + i*uint64(offIntSize)
		o := readUintBE(data[p : p+uint64(offIntSize)])
		if o < 8 || o >= tableOff {
			return nil, fmt.Errorf("bplist: object %d offset %d out of range", i, o)
		}
		r.offsets[i] = o
	}
	return r.object(top, 0)
}

func readUintBE(b []byte) uint64 {
	var v uint64
	for _, c := range b {
		v = v<<8 | uint64(c)
	}
	return v
}

func (r *bpReader) need(off, n uint64) error {
	if off > uint64(len(r.buf)) || n > uint64(len(r.buf))-off {
		return fmt.Errorf("bplist: object at %d overruns data (%d bytes)", off, n)
	}
	return nil
}

// count reads the length of a variable-length object: low nibble, or 0xF
// followed by an int object. Returns the length and the payload offset.
func (r *bpReader) count(off uint64, marker byte) (uint64, uint64, error) {
	n := uint64(marker & 0x0F)
	p := off + 1
	if n != 0x0F {
		return n, p, nil
	}
	if err := r.need(p, 1); err != nil {
		return 0, 0, err
	}
	m := r.buf[p]
	if m>>4 != 0x1 {
		return 0, 0, fmt.Errorf("bplist: bad extended count marker 0x%02x", m)
	}
	sz := uint64(1) << (m & 0x0F)
	if sz > 8 {
		return 0, 0, errors.New("bplist: extended count too large")
	}
	if err := r.need(p+1, sz); err != nil {
		return 0, 0, err
	}
	return readUintBE(r.buf[p+1 : p+1+sz]), p + 1 + sz, nil
}

func (r *bpReader) refs(p, n uint64) ([]uint64, error) {
	if n > r.numObject*2 { // a dict has 2n refs; never more than objects*2
		return nil, fmt.Errorf("bplist: collection count %d too large", n)
	}
	if err := r.need(p, n*uint64(r.refSize)); err != nil {
		return nil, err
	}
	if err := r.spend(n); err != nil {
		return nil, err
	}
	out := make([]uint64, n)
	for i := range out {
		q := p + uint64(i)*uint64(r.refSize)
		out[i] = readUintBE(r.buf[q : q+uint64(r.refSize)])
		if out[i] >= r.numObject {
			return nil, fmt.Errorf("bplist: object ref %d out of range", out[i])
		}
	}
	return out, nil
}

func (r *bpReader) object(idx uint64, depth int) (any, error) {
	if depth > bpMaxDepth {
		return nil, errors.New("bplist: nesting too deep")
	}
	if v, ok := r.cache[idx]; ok {
		return v, nil
	}
	if r.inProg[idx] {
		return nil, fmt.Errorf("bplist: reference cycle at object %d", idx)
	}
	r.inProg[idx] = true
	defer delete(r.inProg, idx)
	v, err := r.decode(idx, depth)
	if err != nil {
		return nil, err
	}
	r.cache[idx] = v
	return v, nil
}

func (r *bpReader) decode(idx uint64, depth int) (any, error) {
	off := r.offsets[idx]
	if err := r.need(off, 1); err != nil {
		return nil, err
	}
	if err := r.spend(1); err != nil {
		return nil, err
	}
	m := r.buf[off]
	switch m >> 4 {
	case 0x0:
		switch m {
		case 0x00:
			return nil, nil
		case 0x08:
			return false, nil
		case 0x09:
			return true, nil
		case 0x0F:
			return nil, nil
		}
		return nil, fmt.Errorf("bplist: unknown simple marker 0x%02x", m)
	case 0x1:
		sz := uint64(1) << (m & 0x0F)
		if sz > 16 {
			return nil, fmt.Errorf("bplist: int size %d", sz)
		}
		if err := r.need(off+1, sz); err != nil {
			return nil, err
		}
		b := r.buf[off+1 : off+1+sz]
		if sz == 16 {
			b = b[8:] // 128-bit (unsigned 64-bit values): keep the low half
		}
		// 1, 2 and 4 byte ints are unsigned, 8 byte ints signed.
		return int64(readUintBE(b)), nil
	case 0x2:
		sz := uint64(1) << (m & 0x0F)
		if err := r.need(off+1, sz); err != nil {
			return nil, err
		}
		b := r.buf[off+1 : off+1+sz]
		switch sz {
		case 4:
			return float64(math.Float32frombits(binary.BigEndian.Uint32(b))), nil
		case 8:
			return math.Float64frombits(binary.BigEndian.Uint64(b)), nil
		}
		return nil, fmt.Errorf("bplist: real size %d", sz)
	case 0x3:
		if m != 0x33 {
			return nil, fmt.Errorf("bplist: bad date marker 0x%02x", m)
		}
		if err := r.need(off+1, 8); err != nil {
			return nil, err
		}
		return plistDate(math.Float64frombits(binary.BigEndian.Uint64(r.buf[off+1 : off+9]))), nil
	case 0x4:
		n, p, err := r.count(off, m)
		if err != nil {
			return nil, err
		}
		if err := r.need(p, n); err != nil {
			return nil, err
		}
		if err := r.spend(n); err != nil {
			return nil, err
		}
		return append([]byte(nil), r.buf[p:p+n]...), nil
	case 0x5:
		n, p, err := r.count(off, m)
		if err != nil {
			return nil, err
		}
		if err := r.need(p, n); err != nil {
			return nil, err
		}
		if err := r.spend(n); err != nil {
			return nil, err
		}
		return string(r.buf[p : p+n]), nil
	case 0x6:
		n, p, err := r.count(off, m)
		if err != nil {
			return nil, err
		}
		if n > uint64(len(r.buf)) {
			return nil, errors.New("bplist: utf16 string too long")
		}
		if err := r.need(p, 2*n); err != nil {
			return nil, err
		}
		if err := r.spend(2 * n); err != nil {
			return nil, err
		}
		u := make([]uint16, n)
		for i := range u {
			u[i] = binary.BigEndian.Uint16(r.buf[p+2*uint64(i):])
		}
		return string(utf16.Decode(u)), nil
	case 0x8:
		sz := uint64(m&0x0F) + 1
		if err := r.need(off+1, sz); err != nil {
			return nil, err
		}
		return UID(readUintBE(r.buf[off+1 : off+1+sz])), nil
	case 0xA, 0xC:
		n, p, err := r.count(off, m)
		if err != nil {
			return nil, err
		}
		refs, err := r.refs(p, n)
		if err != nil {
			return nil, err
		}
		arr := make([]any, len(refs))
		for i, ref := range refs {
			if arr[i], err = r.object(ref, depth+1); err != nil {
				return nil, err
			}
		}
		if m>>4 == 0xC {
			return Set(arr), nil
		}
		return arr, nil
	case 0xD:
		n, p, err := r.count(off, m)
		if err != nil {
			return nil, err
		}
		if n > r.numObject { // checked before doubling: 2*n must not wrap
			return nil, fmt.Errorf("bplist: dict count %d too large", n)
		}
		refs, err := r.refs(p, 2*n)
		if err != nil {
			return nil, err
		}
		d := make(map[string]any, n)
		for i := uint64(0); i < n; i++ {
			k, err := r.object(refs[i], depth+1)
			if err != nil {
				return nil, err
			}
			v, err := r.object(refs[n+i], depth+1)
			if err != nil {
				return nil, err
			}
			ks, ok := k.(string)
			if !ok {
				ks = fmt.Sprint(k)
			}
			d[ks] = v
		}
		return d, nil
	}
	return nil, fmt.Errorf("bplist: unknown marker 0x%02x", m)
}

func plistDate(sec float64) time.Time {
	if math.IsNaN(sec) || math.IsInf(sec, 0) || math.Abs(sec) > 1e12 {
		return appleEpoch
	}
	whole, frac := math.Modf(sec)
	return appleEpoch.Add(time.Duration(whole) * time.Second).Add(time.Duration(frac * 1e9)).UTC()
}

// ---------------------------------------------------------------- writer

// Dict is an ordered dictionary for the writer (keys are written in the
// given order). Plain map[string]any values are written with sorted keys.
type Dict struct {
	Keys   []string
	Values []any
}

// Set adds or replaces key.
func (d *Dict) Set(k string, v any) {
	for i, kk := range d.Keys {
		if kk == k {
			d.Values[i] = v
			return
		}
	}
	d.Keys = append(d.Keys, k)
	d.Values = append(d.Values, v)
}

// MarshalBplist encodes v as a binary plist. Supported Go types: nil,
// bool, all int/uint kinds, float32/64, time.Time, []byte, string, UID,
// []any, []string, Set, map[string]any, *Dict / Dict.
func MarshalBplist(v any) ([]byte, error) {
	// Flatten into an object list; index 0 = top.
	type node struct {
		marker []byte   // encoded scalar, or collection header
		refs   []uint64 // collection refs (filled in pass 1)
		coll   bool
	}
	var nodes []*node
	var add func(v any, depth int) (uint64, error)
	add = func(v any, depth int) (uint64, error) {
		if depth > bpMaxDepth {
			return 0, errors.New("bplist: nesting too deep")
		}
		idx := uint64(len(nodes))
		n := &node{}
		nodes = append(nodes, n)
		var children []any
		var hdr byte
		switch x := v.(type) {
		case nil:
			n.marker = []byte{0x00}
		case bool:
			if x {
				n.marker = []byte{0x09}
			} else {
				n.marker = []byte{0x08}
			}
		case int:
			n.marker = encInt(int64(x))
		case int8:
			n.marker = encInt(int64(x))
		case int16:
			n.marker = encInt(int64(x))
		case int32:
			n.marker = encInt(int64(x))
		case int64:
			n.marker = encInt(x)
		case uint:
			n.marker = encUint(uint64(x))
		case uint8:
			n.marker = encInt(int64(x))
		case uint16:
			n.marker = encInt(int64(x))
		case uint32:
			n.marker = encInt(int64(x))
		case uint64:
			n.marker = encUint(x)
		case float32:
			b := make([]byte, 5)
			b[0] = 0x22
			binary.BigEndian.PutUint32(b[1:], math.Float32bits(x))
			n.marker = b
		case float64:
			b := make([]byte, 9)
			b[0] = 0x23
			binary.BigEndian.PutUint64(b[1:], math.Float64bits(x))
			n.marker = b
		case time.Time:
			b := make([]byte, 9)
			b[0] = 0x33
			sec := float64(x.Sub(appleEpoch)) / float64(time.Second)
			binary.BigEndian.PutUint64(b[1:], math.Float64bits(sec))
			n.marker = b
		case []byte:
			n.marker = append(encCount(0x40, uint64(len(x))), x...)
		case string:
			n.marker = encString(x)
		case UID:
			u := uint64(x)
			sz := 1
			for sz < 8 && u>>(8*uint(sz)) != 0 {
				sz++
			}
			b := []byte{0x80 | byte(sz-1)}
			for i := sz - 1; i >= 0; i-- {
				b = append(b, byte(u>>(8*uint(i))))
			}
			n.marker = b
		case []any:
			hdr, children = 0xA0, x
		case []string:
			hdr = 0xA0
			for _, s := range x {
				children = append(children, s)
			}
		case Set:
			hdr, children = 0xC0, []any(x)
		case map[string]any:
			keys := make([]string, 0, len(x))
			for k := range x {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			hdr = 0xD0
			for _, k := range keys {
				children = append(children, k)
			}
			for _, k := range keys {
				children = append(children, x[k])
			}
		case *Dict:
			hdr = 0xD0
			for _, k := range x.Keys {
				children = append(children, k)
			}
			children = append(children, x.Values...)
		case Dict:
			return add(&x, depth)
		default:
			return 0, fmt.Errorf("bplist: unsupported type %T", v)
		}
		if hdr != 0 {
			n.coll = true
			cnt := uint64(len(children))
			if hdr == 0xD0 {
				cnt /= 2
			}
			n.marker = encCount(hdr, cnt)
			for _, c := range children {
				ci, err := add(c, depth+1)
				if err != nil {
					return 0, err
				}
				n.refs = append(n.refs, ci)
			}
		}
		return idx, nil
	}
	if _, err := add(v, 0); err != nil {
		return nil, err
	}
	refSize := minBytes(uint64(len(nodes)))
	var out bytes.Buffer
	out.WriteString("bplist00")
	offsets := make([]uint64, len(nodes))
	for i, n := range nodes {
		offsets[i] = uint64(out.Len())
		out.Write(n.marker)
		for _, ref := range n.refs {
			writeUintBE(&out, ref, refSize)
		}
	}
	tableOff := uint64(out.Len())
	offSize := minBytes(tableOff)
	for _, o := range offsets {
		writeUintBE(&out, o, offSize)
	}
	tr := make([]byte, 32)
	tr[6] = byte(offSize)
	tr[7] = byte(refSize)
	binary.BigEndian.PutUint64(tr[8:], uint64(len(nodes)))
	binary.BigEndian.PutUint64(tr[16:], 0)
	binary.BigEndian.PutUint64(tr[24:], tableOff)
	out.Write(tr)
	return out.Bytes(), nil
}

func minBytes(max uint64) int {
	switch {
	case max <= 0xFF:
		return 1
	case max <= 0xFFFF:
		return 2
	case max <= 0xFFFFFFFF:
		return 4
	}
	return 8
}

func writeUintBE(b *bytes.Buffer, v uint64, size int) {
	for i := size - 1; i >= 0; i-- {
		b.WriteByte(byte(v >> (8 * uint(i))))
	}
}

func encInt(v int64) []byte {
	if v < 0 {
		b := make([]byte, 9)
		b[0] = 0x13
		binary.BigEndian.PutUint64(b[1:], uint64(v))
		return b
	}
	return encUint(uint64(v))
}

func encUint(u uint64) []byte {
	var b bytes.Buffer
	switch {
	case u <= 0xFF:
		b.WriteByte(0x10)
		writeUintBE(&b, u, 1)
	case u <= 0xFFFF:
		b.WriteByte(0x11)
		writeUintBE(&b, u, 2)
	case u <= 0xFFFFFFFF:
		b.WriteByte(0x12)
		writeUintBE(&b, u, 4)
	case u <= math.MaxInt64:
		b.WriteByte(0x13)
		writeUintBE(&b, u, 8)
	default: // unsigned > MaxInt64: 16-byte int
		b.WriteByte(0x14)
		writeUintBE(&b, 0, 8)
		writeUintBE(&b, u, 8)
	}
	return b.Bytes()
}

func encCount(hdr byte, n uint64) []byte {
	if n < 15 {
		return []byte{hdr | byte(n)}
	}
	return append([]byte{hdr | 0x0F}, encUint(n)...)
}

func encString(s string) []byte {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		return append(encCount(0x50, uint64(len(s))), s...)
	}
	u := utf16.Encode([]rune(s))
	b := encCount(0x60, uint64(len(u)))
	for _, c := range u {
		b = append(b, byte(c>>8), byte(c))
	}
	return b
}
