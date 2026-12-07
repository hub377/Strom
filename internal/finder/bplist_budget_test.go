package finder

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// aliasBplist builds a hostile plist whose offset table points k object
// indexes at one shared array of m refs, with a top array listing those k
// objects. Each index used to be decoded again, so the work grew with k*m
// while the input grew with k+m.
func aliasBplist(k, m int) []byte {
	b := []byte("bplist00")
	refs := func(n int) []byte { // array header with an extended count
		h := []byte{0xAF, 0x13}
		c := make([]byte, 8)
		binary.BigEndian.PutUint64(c, uint64(n))
		return append(h, c...)
	}
	num := k + 2 // 0 = top, 1..k = aliases, k+1 = the string
	topOff := len(b)
	b = append(b, refs(k)...)
	for i := 1; i <= k; i++ {
		b = binary.BigEndian.AppendUint16(b, uint16(i))
	}
	sharedOff := len(b)
	b = append(b, refs(m)...)
	for i := 0; i < m; i++ {
		b = binary.BigEndian.AppendUint16(b, uint16(k+1))
	}
	strOff := len(b)
	b = append(b, 0x51, 'x')
	table := len(b)
	b = binary.BigEndian.AppendUint32(b, uint32(topOff))
	for i := 1; i <= k; i++ {
		b = binary.BigEndian.AppendUint32(b, uint32(sharedOff))
	}
	b = binary.BigEndian.AppendUint32(b, uint32(strOff))
	tr := make([]byte, 32)
	tr[6], tr[7] = 4, 2
	binary.BigEndian.PutUint64(tr[8:], uint64(num))
	binary.BigEndian.PutUint64(tr[24:], uint64(table))
	return append(b, tr...)
}

func TestBplistAliasedObjectsAreBounded(t *testing.T) {
	data := aliasBplist(1000, 2000) // about 10 KB
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	_, err := ParseBplist(data)
	runtime.ReadMemStats(&after)
	if err == nil {
		t.Fatal("a plist that decodes the same bytes again and again was accepted")
	}
	if got := after.TotalAlloc - before.TotalAlloc; got > 8<<20 {
		t.Fatalf("a %d-byte plist allocated %d MiB", len(data), got>>20)
	}
	if _, err := DecodeTags(data); err == nil {
		t.Fatal("DecodeTags accepted the hostile value")
	}
}

func TestBplistHugeDictCountDoesNotPanic(t *testing.T) {
	// A dict whose count is 2^63: twice the count wrapped to 0 refs and
	// the key loop then indexed past the end.
	b := []byte("bplist00")
	b = append(b, 0xDF, 0x13)
	b = binary.BigEndian.AppendUint64(b, 1<<63)
	table := len(b)
	b = append(b, 8)
	tr := make([]byte, 32)
	tr[6], tr[7] = 1, 1
	binary.BigEndian.PutUint64(tr[8:], 1)
	binary.BigEndian.PutUint64(tr[24:], uint64(table))
	b = append(b, tr...)
	if _, err := ParseBplist(b); err == nil {
		t.Fatal("accepted")
	}
}

func TestBplistSharedRefsStillParse(t *testing.T) {
	// Real writers unique equal values, so many collections refer to the
	// same objects. That is cheap (each object is decoded once) and must
	// stay accepted: three arrays of eight refs to two shared strings.
	b := []byte("bplist00")
	var offs []uint32
	offs = append(offs, uint32(len(b)))
	b = append(b, 0xA3, 1, 2, 3)
	for i := 0; i < 3; i++ {
		offs = append(offs, uint32(len(b)))
		b = append(b, 0xA8, 4, 5, 4, 5, 4, 5, 4, 5)
	}
	offs = append(offs, uint32(len(b)))
	b = append(b, 0x51, 'a')
	offs = append(offs, uint32(len(b)))
	b = append(b, 0x51, 'b')
	table := len(b)
	for _, o := range offs {
		b = append(b, byte(o))
	}
	tr := make([]byte, 32)
	tr[6], tr[7] = 1, 1
	binary.BigEndian.PutUint64(tr[8:], uint64(len(offs)))
	binary.BigEndian.PutUint64(tr[24:], uint64(table))
	b = append(b, tr...)
	v, err := ParseBplist(b)
	if err != nil {
		t.Fatal(err)
	}
	if arr := v.([]any); len(arr) != 3 || len(arr[2].([]any)) != 8 {
		t.Fatalf("%#v", v)
	}
}
func TestReadTagsRefusesOversizedAttribute(t *testing.T) {
	dir := xattrDir(t)
	old := tagMaxXattr
	tagMaxXattr = 512 // ext4 keeps values below about 4 KB
	defer func() { tagMaxXattr = old }()
	f := filepath.Join(dir, "big.txt")
	os.WriteFile(f, nil, 0o644)
	big := make([]byte, 1024)
	copy(big, "bplist00")
	if err := setxattr(f, TagAttrName(), big); err != nil {
		t.Skipf("cannot store a 1 KB attribute: %v", err)
	}
	if _, err := ReadTags(f); !errors.Is(err, ErrTagsTooLarge) {
		t.Fatalf("err %v", err)
	}
	// ChangeTags must not overwrite a value it refused to read.
	if _, err := ChangeTags(f, []Tag{{"Red", "red"}}, nil); err == nil {
		t.Fatal("ChangeTags replaced an attribute it could not read")
	}
	if got, _ := getxattr(f, TagAttrName(), 1<<20); len(got) != 1024 {
		t.Fatalf("attribute changed: %d bytes", len(got))
	}
}
