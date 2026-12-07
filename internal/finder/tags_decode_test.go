package finder

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// sharedNameBplist builds a tag value whose top array holds k one-byte
// refs to one string of n bytes. The offset table is padded with entries
// that point at the string, so that the reader accepts k refs. Writers
// share equal strings, so the parser accepts this; the input grows with
// k+n while the decoded tags used to grow with k*n.
func sharedNameBplist(k, n int) []byte {
	b := []byte("bplist00")
	strOff := len(b)
	b = append(b, 0x5F, 0x11)
	b = binary.BigEndian.AppendUint16(b, uint16(n))
	b = append(b, bytes.Repeat([]byte("a"), n)...)
	topOff := len(b)
	b = append(b, 0xAF, 0x11)
	b = binary.BigEndian.AppendUint16(b, uint16(k))
	b = append(b, bytes.Repeat([]byte{1}, k)...) // every ref names object 1
	num := k/2 + 2
	table := len(b)
	b = binary.BigEndian.AppendUint32(b, uint32(topOff))
	for i := 1; i < num; i++ {
		b = binary.BigEndian.AppendUint32(b, uint32(strOff))
	}
	tr := make([]byte, 32)
	tr[6], tr[7] = 4, 1
	binary.BigEndian.PutUint64(tr[8:], uint64(num))
	binary.BigEndian.PutUint64(tr[24:], uint64(table))
	return append(b, tr...)
}

func nameBytes(tags []Tag) int {
	n := 0
	for _, t := range tags {
		n += len(t.Name)
	}
	return n
}

// What DecodeTags returns is bounded by the size of the value: listings,
// the Tree and smart folders write every name out again.
func TestDecodeTagsOutputIsBoundedByInput(t *testing.T) {
	data := sharedNameBplist(2000, 4000) // about 10 KB
	tags, err := DecodeTags(data)
	if err == nil {
		js, _ := json.Marshal(tags)
		if nameBytes(tags) > 2*len(data) || len(js) > 4*len(data) {
			t.Fatalf("a %d-byte value decoded to %d tags, %d name bytes, %d bytes of JSON",
				len(data), len(tags), nameBytes(tags), len(js))
		}
	} else if !errors.Is(err, ErrTagsTooLarge) {
		t.Fatalf("err %v", err)
	}

	// Real values still decode. Shared and case-insensitively equal names
	// come out once, the first one winning, as WriteTags stores them.
	shared := []byte("bplist00\xA3\x01\x01\x02\x55Red\n6\x55red\n2")
	table := len(shared)
	shared = append(shared, 8, 12, 18)
	tr := make([]byte, 32)
	tr[6], tr[7] = 1, 1
	binary.BigEndian.PutUint64(tr[8:], 3)
	binary.BigEndian.PutUint64(tr[24:], uint64(table))
	shared = append(shared, tr...)
	if got, err := DecodeTags(shared); err != nil || !reflect.DeepEqual(got, []Tag{{"Red", "red"}}) {
		t.Fatalf("shared names: %v %v", got, err)
	}
	// A long name in UTF-16 decodes to more UTF-8 bytes than it is stored
	// in, and must not be refused.
	long := strings.Repeat("漢", 300)
	b, err := MarshalBplist([]any{long + "\n4", "Work"})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := DecodeTags(b); err != nil || !reflect.DeepEqual(got, []Tag{{long, "blue"}, {"Work", "none"}}) {
		t.Fatalf("UTF-16 name: %d tags, %v", len(got), err)
	}

	// The same through ReadTags, with a value small enough for ext4.
	dir := xattrDir(t)
	f := filepath.Join(dir, "invoice.pdf")
	os.WriteFile(f, nil, 0o644)
	small := sharedNameBplist(600, 1200) // about 3 KB, 720 KB of names
	if err := setxattr(f, TagAttrName(), small); err != nil {
		t.Skipf("cannot store a %d-byte attribute: %v", len(small), err)
	}
	if got, err := ReadTags(f); err == nil && nameBytes(got) > 2*len(small) {
		t.Fatalf("ReadTags: a %d-byte value gave %d tags, %d name bytes", len(small), len(got), nameBytes(got))
	} else if err != nil && !errors.Is(err, ErrTagsTooLarge) {
		t.Fatalf("ReadTags: %v", err)
	}
	// A value Strom refused to read is never replaced by a change.
	if _, err := ChangeTags(f, []Tag{{"Red", "red"}}, nil); err == nil {
		t.Fatal("ChangeTags replaced a value it could not read")
	}
	if got, _ := getxattr(f, TagAttrName(), 1<<20); !bytes.Equal(got, small) {
		t.Fatalf("attribute changed: %d bytes", len(got))
	}
}
