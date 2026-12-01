package finder

import (
	"bytes"
	"encoding/hex"
	"math/rand"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Generated with Python's plistlib (an independent implementation):
// plistlib.dumps({...}, fmt=FMT_BINARY, sort_keys=True); see TestBplistPythonVector.
const pythonVector = "62706c6973743030dd0102030405060708090a0b0c0d0e232425262728292a2e2f3031536172725362696754646174615464617465516652666153696e74536e6567566e65737465645373747251745375696453756e69af10140f101112131415161718191a1b1c1d1e1f2021221000100110021003100410051006100710081009100a100b100c100d100e100f1010101110121013130000010000000000430001023341c5f45cac800000233ff800000000000008102a13fffffffffffffff9d12b2c516ba2102d51785568656c6c6f0980036f10110044006f006b0075006d0065006e0074007900202013002001580065030c006b00610823272b3035373a3e42494d4f53576e70727476787a7c7e80828486888a8c8e909294969fa3acb5b6b8c1c4c6c9cbd1d2d400000000000001010000000000000032000000000000000000000000000000f9"

func TestBplistPythonVector(t *testing.T) {
	data, _ := hex.DecodeString(pythonVector)
	v, err := ParseBplist(data)
	if err != nil {
		t.Fatal(err)
	}
	m := v.(map[string]any)
	arr := make([]any, 20)
	for i := range arr {
		arr[i] = int64(i)
	}
	want := map[string]any{
		"str": "hello", "uni": "Dokumenty – Řěka", "int": int64(42), "neg": int64(-7),
		"big": int64(1 << 40), "f": 1.5, "t": true, "fa": false, "data": []byte{0, 1, 2},
		"date": time.Date(2024, 5, 6, 7, 8, 9, 0, time.UTC), "arr": arr,
		"nested": map[string]any{"k": []any{int64(1), "x"}}, "uid": UID(3),
	}
	if !reflect.DeepEqual(m, want) {
		t.Fatalf("got %#v\nwant %#v", m, want)
	}
	// Our writer must produce something our reader maps back identically.
	out, err := MarshalBplist(m)
	if err != nil {
		t.Fatal(err)
	}
	back, err := ParseBplist(out)
	if err != nil || !reflect.DeepEqual(back, want) {
		t.Fatalf("roundtrip: %v %#v", err, back)
	}
}

func TestBplistRoundtripLarge(t *testing.T) {
	// > 255 objects (2-byte refs) and > 64 KiB (offset size 4 bytes).
	var arr []any
	for i := 0; i < 700; i++ {
		arr = append(arr, strings.Repeat("x", 100)+string(rune('a'+i%26)), int64(-i), float64(i)/3)
	}
	d := &Dict{}
	d.Set("arr", arr)
	d.Set("set", Set{"a", "b"})
	d.Set("u", uint64(1<<63+5))
	d.Set("f32", float32(2.5))
	data, err := MarshalBplist(d)
	if err != nil {
		t.Fatal(err)
	}
	v, err := ParseBplist(data)
	if err != nil {
		t.Fatal(err)
	}
	m := v.(map[string]any)
	if !reflect.DeepEqual(m["arr"], arr) {
		t.Fatal("array mismatch")
	}
	if !reflect.DeepEqual(m["set"], Set{"a", "b"}) || m["f32"] != 2.5 {
		t.Fatalf("got %#v %#v", m["set"], m["f32"])
	}
	if m["u"] != int64(-9223372036854775803) { // low 64 bits kept
		t.Fatalf("u = %v", m["u"])
	}
}

func TestBplistCorruptNoPanic(t *testing.T) {
	good, _ := hex.DecodeString(pythonVector)
	if _, err := ParseBplist(good[:20]); err == nil {
		t.Fatal("truncated file accepted")
	}
	if _, err := ParseBplist([]byte("bplist01xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx")); err == nil {
		t.Fatal("bad header accepted")
	}
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 5000; i++ {
		b := append([]byte(nil), good...)
		for j := 0; j < 1+rng.Intn(4); j++ {
			b[8+rng.Intn(len(b)-8)] = byte(rng.Intn(256))
		}
		_, _ = ParseBplist(b) // must not panic or hang
		_, _ = ParseBplist(b[:8+rng.Intn(len(b)-8)])
	}
	// Self-referencing array: object 0 = array containing ref 0.
	cyc := []byte("bplist00\xa1\x00\x08")
	tr := make([]byte, 32)
	tr[6], tr[7], tr[15], tr[31] = 1, 1, 1, 10
	cyc = append(cyc, tr...)
	if _, err := ParseBplist(cyc); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("cycle: %v", err)
	}
}

const xmlDefaults = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>AppleShowAllFiles</key>
	<true/>
	<key>FXPreferredViewStyle</key>
	<string>clmv</string>
	<key>NewWindowTarget</key>
	<string>PfLo</string>
	<key>NewWindowTargetPath</key>
	<string>file:///Users/h/Projekty%20%C5%99/</string>
	<key>Count</key>
	<integer>-12</integer>
	<key>Ratio</key>
	<real>0.25</real>
	<key>When</key>
	<date>2025-01-02T03:04:05Z</date>
	<key>Blob</key>
	<data>
	AAEC
	Aw==
	</data>
	<key>List</key>
	<array><string>a &amp; b</string><false/><dict/></array>
	<key>Ref</key>
	<dict><key>CF$UID</key><integer>7</integer></dict>
</dict>
</plist>
`

func TestXMLPlist(t *testing.T) {
	v, err := ParsePlist([]byte(xmlDefaults))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"AppleShowAllFiles": true, "FXPreferredViewStyle": "clmv", "NewWindowTarget": "PfLo",
		"NewWindowTargetPath": "file:///Users/h/Projekty%20%C5%99/", "Count": int64(-12), "Ratio": 0.25,
		"When": time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC), "Blob": []byte{0, 1, 2, 3},
		"List": []any{"a & b", false, map[string]any{}}, "Ref": UID(7),
	}
	if !reflect.DeepEqual(v, want) {
		t.Fatalf("got %#v", v)
	}
	for _, bad := range []string{"", "<plist>", "<plist><dict><string>x</string></dict></plist>", "<plist><integer>zz</integer></plist>", "<plist><blah/></plist>"} {
		if _, err := ParseXMLPlist([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestKeyedArchiveRoundtrip(t *testing.T) {
	k := NewKeyedArchiver()
	d := &Dict{}
	d.Set("name", "Přílohy")
	d.Set("n", int64(5))
	d.Set("ok", true)
	d.Set("data", []byte{1, 2})
	d.Set("mdata", MutableData{3})
	d.Set("url", URLString("file:///tmp/"))
	d.Set("list", []any{"a", nil, map[string]any{"z": 1.5}})
	var u UUIDBytes
	u[0] = 0xAB
	d.Set("uuid", u)
	bin, err := MarshalBplist(k.Archive(k.Encode(d)))
	if err != nil {
		t.Fatal(err)
	}
	pl, err := ParseBplist(bin)
	if err != nil {
		t.Fatal(err)
	}
	v, err := DecodeKeyedArchive(pl)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"name": "Přílohy", "n": int64(5), "ok": true, "data": []byte{1, 2}, "mdata": []byte{3},
		"url": "file:///tmp/", "list": []any{"a", nil, map[string]any{"z": 1.5}},
		"uuid": "AB000000-0000-0000-0000-000000000000",
	}
	if !reflect.DeepEqual(v, want) {
		t.Fatalf("got %#v", v)
	}
}

func TestKeyedArchiveXMLAndUnknownClass(t *testing.T) {
	x := `<plist version="1.0"><dict>
<key>$archiver</key><string>NSKeyedArchiver</string>
<key>$version</key><integer>100000</integer>
<key>$top</key><dict><key>root</key><dict><key>CF$UID</key><integer>1</integer></dict></dict>
<key>$objects</key><array>
  <string>$null</string>
  <dict><key>$class</key><dict><key>CF$UID</key><integer>3</integer></dict>
        <key>name</key><dict><key>CF$UID</key><integer>2</integer></dict>
        <key>order</key><integer>4</integer></dict>
  <string>Work</string>
  <dict><key>$classname</key><string>SFLListItem</string><key>$classes</key><array><string>SFLListItem</string><string>NSObject</string></array></dict>
</array></dict></plist>`
	pl, err := ParsePlist([]byte(x))
	if err != nil {
		t.Fatal(err)
	}
	v, err := DecodeKeyedArchive(pl)
	if err != nil {
		t.Fatal(err)
	}
	o, ok := v.(*ArchivedObject)
	if !ok || o.Class != "SFLListItem" || o.Fields["name"] != "Work" || o.Fields["order"] != int64(4) {
		t.Fatalf("got %#v", v)
	}
	// Cycles and bad UIDs are errors, not panics.
	bad := map[string]any{"$top": map[string]any{"root": UID(1)}, "$objects": []any{"$null",
		map[string]any{"$class": UID(2), "NS.objects": []any{UID(1)}},
		map[string]any{"$classname": "NSArray"}}}
	if _, err := DecodeKeyedArchive(bad); err == nil {
		t.Fatal("cycle accepted")
	}
	bad["$top"] = map[string]any{"root": UID(99)}
	if _, err := DecodeKeyedArchive(bad); err == nil {
		t.Fatal("bad UID accepted")
	}
	if _, err := DecodeKeyedArchive([]any{}); err == nil {
		t.Fatal("non-dict accepted")
	}
}

func TestBplistWriterDeterministic(t *testing.T) {
	a, _ := MarshalBplist(map[string]any{"b": 1, "a": "x"})
	b, _ := MarshalBplist(map[string]any{"a": "x", "b": 1})
	if !bytes.Equal(a, b) {
		t.Fatal("map encoding not deterministic")
	}
}
