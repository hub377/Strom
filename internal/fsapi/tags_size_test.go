package fsapi

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"strom/internal/finder"
	"strom/internal/platform"
)

// sharedNameTags builds a tag value whose top array holds k one-byte refs
// to one n-byte name (the offset table is padded so that the reader
// accepts k refs). It is a few KB; written out once per ref it is
// hundreds of KB.
func sharedNameTags(k, n int) []byte {
	b := []byte("bplist00")
	strOff := len(b)
	b = append(b, 0x5F, 0x11)
	b = binary.BigEndian.AppendUint16(b, uint16(n))
	b = append(b, bytes.Repeat([]byte("a"), n)...)
	topOff := len(b)
	b = append(b, 0xAF, 0x11)
	b = binary.BigEndian.AppendUint16(b, uint16(k))
	b = append(b, bytes.Repeat([]byte{1}, k)...)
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

// Showing a folder asks for the tags of every visible file. A tag value
// that refers to one long name many times must not come back as that
// name once per reference.
func TestTagsListingOfSharedNameValueStaysSmall(t *testing.T) {
	f := newFixture(t)
	requireXattrs(t, f.root)
	finder.SetTagTestMode(true)
	p := f.write("Downloads/invoice.pdf", "x")
	val := sharedNameTags(600, 1200) // about 3 KB
	// the name ReadTags reads: the user.* name in test mode, on a Mac too
	if err := platform.SetXattr(p, finder.TagAttrName(), val); err != nil {
		t.Skipf("cannot store a %d-byte attribute: %v", len(val), err)
	}
	body, _ := json.Marshal(map[string]any{"paths": []string{p}})
	rec := httptest.NewRecorder()
	f.api.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/tags", bytes.NewReader(body)))
	if rec.Code != 200 {
		t.Fatalf("status %d", rec.Code)
	}
	if rec.Body.Len() > 4*len(val) {
		t.Fatalf("a %d-byte tag value gave a %d-byte response", len(val), rec.Body.Len())
	}
	var out struct {
		Tags   map[string][]finder.Tag `json:"tags"`
		Errors map[string]string       `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Errors[p] == "" {
		t.Fatalf("no error for the refused value: %s", rec.Body.String())
	}
}
