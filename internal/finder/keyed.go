package finder

// NSKeyedArchiver decoding (and a small encoder used to build test
// fixtures). An archive is a plist dictionary:
//
//	{"$archiver":"NSKeyedArchiver","$version":100000,
//	 "$top":{"root":UID(1)}, "$objects":["$null", obj1, obj2, ...]}
//
// Objects reference each other through UIDs (indexes into $objects). Class
// objects are dicts {"$classname":"NSArray","$classes":["NSArray","NSObject"]}
// referenced by an object's "$class" UID.

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

// ArchivedObject is an instance of a class the decoder does not know. Its
// fields are resolved recursively.
type ArchivedObject struct {
	Class  string
	Fields map[string]any
}

type kaDecoder struct {
	objects []any
	memo    map[uint64]any
	inProg  map[uint64]bool
}

// DecodeKeyedArchive resolves an NSKeyedArchiver plist (already parsed by
// ParseBplist / ParseXMLPlist) into plain Go values: NSDictionary →
// map[string]any, NSArray/NSSet → []any, NSString → string, NSData → []byte,
// NSNumber → int64/float64/bool, NSUUID → string, NSDate → time.Time,
// NSURL → string. Returns the "root" top object (or the only top object).
func DecodeKeyedArchive(pl any) (any, error) {
	root, ok := pl.(map[string]any)
	if !ok {
		return nil, errors.New("keyed archive: top level is not a dictionary")
	}
	if a, _ := root["$archiver"].(string); a != "" && a != "NSKeyedArchiver" {
		return nil, fmt.Errorf("keyed archive: unsupported archiver %q", a)
	}
	objs, ok := root["$objects"].([]any)
	if !ok {
		return nil, errors.New("keyed archive: missing $objects")
	}
	top, ok := root["$top"].(map[string]any)
	if !ok {
		return nil, errors.New("keyed archive: missing $top")
	}
	var ref any
	if r, ok := top["root"]; ok {
		ref = r
	} else if len(top) == 1 {
		for _, r := range top {
			ref = r
		}
	} else {
		return nil, errors.New("keyed archive: no root object in $top")
	}
	d := &kaDecoder{objects: objs, memo: map[uint64]any{}, inProg: map[uint64]bool{}}
	return d.value(ref, 0)
}

// value resolves v: UIDs are dereferenced, everything else passes through.
func (d *kaDecoder) value(v any, depth int) (any, error) {
	if depth > bpMaxDepth {
		return nil, errors.New("keyed archive: nesting too deep")
	}
	switch x := v.(type) {
	case UID:
		return d.object(uint64(x), depth+1)
	case map[string]any:
		// A CF$UID dictionary (XML plists encode UIDs this way).
		if u, ok := uidOf(x); ok {
			return d.object(u, depth+1)
		}
		return x, nil
	}
	return v, nil
}

func uidOf(m map[string]any) (uint64, bool) {
	if len(m) != 1 {
		return 0, false
	}
	n, ok := m["CF$UID"].(int64)
	return uint64(n), ok && n >= 0
}

func asUID(v any) (uint64, bool) {
	switch x := v.(type) {
	case UID:
		return uint64(x), true
	case map[string]any:
		return uidOf(x)
	}
	return 0, false
}

func (d *kaDecoder) object(idx uint64, depth int) (any, error) {
	if idx >= uint64(len(d.objects)) {
		return nil, fmt.Errorf("keyed archive: UID %d out of range", idx)
	}
	if v, ok := d.memo[idx]; ok {
		return v, nil
	}
	if d.inProg[idx] {
		return nil, fmt.Errorf("keyed archive: reference cycle at UID %d", idx)
	}
	d.inProg[idx] = true
	defer delete(d.inProg, idx)
	v, err := d.decodeObject(d.objects[idx], depth)
	if err != nil {
		return nil, err
	}
	d.memo[idx] = v
	return v, nil
}

func (d *kaDecoder) className(m map[string]any) string {
	u, ok := asUID(m["$class"])
	if !ok || u >= uint64(len(d.objects)) {
		return ""
	}
	cls, _ := d.objects[u].(map[string]any)
	name, _ := cls["$classname"].(string)
	return name
}

func (d *kaDecoder) list(v any, depth int) ([]any, error) {
	arr, ok := v.([]any)
	if !ok {
		if v == nil {
			return []any{}, nil
		}
		return nil, fmt.Errorf("keyed archive: expected array, got %T", v)
	}
	out := make([]any, len(arr))
	for i, e := range arr {
		r, err := d.value(e, depth)
		if err != nil {
			return nil, err
		}
		out[i] = r
	}
	return out, nil
}

func (d *kaDecoder) decodeObject(o any, depth int) (any, error) {
	switch x := o.(type) {
	case string:
		if x == "$null" {
			return nil, nil
		}
		return x, nil
	case map[string]any:
		cls := d.className(x)
		switch cls {
		case "NSDictionary", "NSMutableDictionary":
			keys, err := d.list(x["NS.keys"], depth)
			if err != nil {
				return nil, err
			}
			vals, err := d.list(x["NS.objects"], depth)
			if err != nil {
				return nil, err
			}
			if len(keys) != len(vals) {
				return nil, fmt.Errorf("keyed archive: dictionary with %d keys and %d values", len(keys), len(vals))
			}
			m := make(map[string]any, len(keys))
			for i, k := range keys {
				ks, ok := k.(string)
				if !ok {
					ks = fmt.Sprint(k)
				}
				m[ks] = vals[i]
			}
			return m, nil
		case "NSArray", "NSMutableArray", "NSSet", "NSMutableSet", "NSOrderedSet", "NSMutableOrderedSet":
			return d.list(x["NS.objects"], depth)
		case "NSString", "NSMutableString":
			if s, ok := x["NS.string"].(string); ok {
				return s, nil
			}
			if b, ok := x["NS.bytes"].([]byte); ok {
				return string(b), nil
			}
			return "", nil
		case "NSData", "NSMutableData":
			if b, ok := x["NS.data"].([]byte); ok {
				return b, nil
			}
			r, err := d.value(x["NS.data"], depth)
			if err != nil {
				return nil, err
			}
			b, _ := r.([]byte)
			return b, nil
		case "NSUUID":
			b, _ := x["NS.uuidbytes"].([]byte)
			if len(b) == 16 {
				return formatUUID(b), nil
			}
			return "", nil
		case "NSNumber":
			for _, k := range []string{"NS.intval", "NS.dblval", "NS.boolval", "NS.number"} {
				if v, ok := x[k]; ok {
					return v, nil
				}
			}
			return int64(0), nil
		case "NSDate":
			if f, ok := x["NS.time"].(float64); ok {
				return plistDate(f), nil
			}
			return time.Time{}, nil
		case "NSURL":
			base, err := d.value(x["NS.base"], depth)
			if err != nil {
				return nil, err
			}
			rel, err := d.value(x["NS.relative"], depth)
			if err != nil {
				return nil, err
			}
			rs, _ := rel.(string)
			if bs, _ := base.(string); bs != "" {
				return bs + rs, nil
			}
			return rs, nil
		case "":
			// Not an archived object (e.g. a class description).
			return x, nil
		}
		fields := map[string]any{}
		for k, v := range x {
			if k == "$class" {
				continue
			}
			r, err := d.value(v, depth)
			if err != nil {
				return nil, err
			}
			fields[k] = r
		}
		return &ArchivedObject{Class: cls, Fields: fields}, nil
	}
	return o, nil // NSNumber / bool / data stored inline
}

func formatUUID(b []byte) string {
	return fmt.Sprintf("%X-%X-%X-%X-%X", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// ---------------------------------------------------------------- encoder

// KeyedArchiver builds NSKeyedArchiver plists (used for test fixtures; the
// app never writes .sfl files — see DESIGN 11.2).
type KeyedArchiver struct {
	objects []any
	classes map[string]UID
}

// NewKeyedArchiver returns an encoder with $objects[0] = "$null".
func NewKeyedArchiver() *KeyedArchiver {
	return &KeyedArchiver{objects: []any{"$null"}, classes: map[string]UID{}}
}

func (k *KeyedArchiver) push(v any) UID {
	k.objects = append(k.objects, v)
	return UID(len(k.objects) - 1)
}

func (k *KeyedArchiver) class(name string, supers ...string) UID {
	if u, ok := k.classes[name]; ok {
		return u
	}
	cl := append([]any{name}, toAny(supers)...)
	cl = append(cl, "NSObject")
	u := k.push(map[string]any{"$classname": name, "$classes": cl})
	k.classes[name] = u
	return u
}

func toAny(s []string) []any {
	out := make([]any, len(s))
	for i, v := range s {
		out[i] = v
	}
	return out
}

// Encode archives a Go value and returns its UID. Supported: nil, string,
// bool, ints, float64, []byte (NSData), MutableData, URLString (NSURL),
// []any (NSArray), map[string]any and *Dict (NSDictionary; *Dict keeps key
// order), UUIDBytes (NSUUID).
func (k *KeyedArchiver) Encode(v any) UID {
	switch x := v.(type) {
	case nil:
		return 0
	case string:
		return k.push(x)
	case bool, int, int64, float64:
		return k.push(x)
	case []byte:
		// NSKeyedArchiver stores immutable NSData inline as a plist data object.
		return k.push(x)
	case MutableData:
		u := k.push(nil)
		k.objects[u] = map[string]any{"NS.data": []byte(x), "$class": k.class("NSMutableData")}
		return u
	case URLString:
		u := k.push(nil)
		rel := k.Encode(string(x))
		k.objects[u] = map[string]any{"NS.base": UID(0), "NS.relative": rel, "$class": k.class("NSURL")}
		return u
	case UUIDBytes:
		u := k.push(nil)
		k.objects[u] = map[string]any{"NS.uuidbytes": []byte(x[:]), "$class": k.class("NSUUID")}
		return u
	case []any:
		u := k.push(nil)
		refs := make([]any, len(x))
		for i, e := range x {
			refs[i] = k.Encode(e)
		}
		k.objects[u] = map[string]any{"NS.objects": refs, "$class": k.class("NSArray")}
		return u
	case map[string]any:
		d := &Dict{}
		for _, key := range sortedKeys(x) {
			d.Set(key, x[key])
		}
		return k.Encode(d)
	case *Dict:
		u := k.push(nil)
		keys := make([]any, len(x.Keys))
		vals := make([]any, len(x.Values))
		for i, key := range x.Keys {
			keys[i] = k.Encode(key)
		}
		for i, val := range x.Values {
			vals[i] = k.Encode(val)
		}
		k.objects[u] = map[string]any{"NS.keys": keys, "NS.objects": vals, "$class": k.class("NSDictionary")}
		return u
	}
	panic(fmt.Sprintf("KeyedArchiver: unsupported %T", v))
}

// MutableData is archived as an NSMutableData object ({"NS.data":...}).
type MutableData []byte

// URLString is archived as an NSURL object.
type URLString string

// UUIDBytes is archived as NSUUID.
type UUIDBytes [16]byte

// Archive returns the NSKeyedArchiver plist with root = rootUID.
func (k *KeyedArchiver) Archive(root UID) map[string]any {
	return map[string]any{
		"$archiver": "NSKeyedArchiver",
		"$version":  int64(100000),
		"$top":      map[string]any{"root": root},
		"$objects":  k.objects,
	}
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
