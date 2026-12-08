package mind

import (
	"encoding/binary"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

// ---------------------------------------------------------------- a compound file writer (tests only)

// cfbItem is one directory entry of a test compound file: a storage (data
// nil, storage true) or a stream, below parent (index into the list; the
// root is -1).
type cfbItem struct {
	name    string
	parent  int
	storage bool
	data    []byte
}

// buildCFB writes a version 3 compound file (512-byte sectors, 64-byte mini
// sectors, cutoff 4096) holding items. Children of a storage are chained
// through their right siblings.
func buildCFB(items []cfbItem) []byte {
	const ss, ms = 512, 64
	le := binary.LittleEndian
	// mini stream: small streams; big streams: regular sectors
	var mini []byte
	var minifat []uint32
	starts := make([]uint32, len(items))
	var bigs []int
	for i, it := range items {
		if it.storage {
			starts[i] = cfbEnd
			continue
		}
		if len(it.data) >= 4096 {
			bigs = append(bigs, i)
			continue
		}
		if len(it.data) == 0 {
			starts[i] = cfbEnd
			continue
		}
		n := (len(it.data) + ms - 1) / ms
		first := uint32(len(minifat))
		for k := 0; k < n; k++ {
			if k == n-1 {
				minifat = append(minifat, cfbEnd)
			} else {
				minifat = append(minifat, uint32(len(minifat)+1))
			}
		}
		starts[i] = first
		pad := make([]byte, n*ms)
		copy(pad, it.data)
		mini = append(mini, pad...)
	}
	secs := func(n int) int { return (n + ss - 1) / ss }
	dirBytes := (len(items) + 1) * 128
	nDir := secs(dirBytes)
	nMiniFat := secs(len(minifat) * 4)
	nMini := secs(len(mini))
	nBig := 0
	for _, i := range bigs {
		nBig += secs(len(items[i].data))
	}
	// FAT sectors needed (each holds 128 entries)
	nFat := 1
	for (nFat + nDir + nMiniFat + nMini + nBig) > nFat*128 {
		nFat++
	}
	total := nFat + nDir + nMiniFat + nMini + nBig
	fat := make([]uint32, nFat*128)
	for i := range fat {
		fat[i] = cfbFree
	}
	next := 0
	chain := func(n int) uint32 {
		if n == 0 {
			return cfbEnd
		}
		first := next
		for k := 0; k < n; k++ {
			if k == n-1 {
				fat[next] = cfbEnd
			} else {
				fat[next] = uint32(next + 1)
			}
			next++
		}
		return uint32(first)
	}
	for k := 0; k < nFat; k++ {
		fat[next] = 0xFFFFFFFD
		next++
	}
	dirStart := chain(nDir)
	miniFatStart := chain(nMiniFat)
	miniStart := chain(nMini)
	for _, i := range bigs {
		starts[i] = chain(secs(len(items[i].data)))
	}
	out := make([]byte, ss*(1+total))
	h := out[:512]
	copy(h, cfbMagic)
	le.PutUint16(h[24:], 0x3E)
	le.PutUint16(h[26:], 3)
	le.PutUint16(h[28:], 0xFFFE)
	le.PutUint16(h[30:], 9)
	le.PutUint16(h[32:], 6)
	le.PutUint32(h[44:], uint32(nFat))
	le.PutUint32(h[48:], dirStart)
	le.PutUint32(h[56:], 4096)
	if nMiniFat > 0 {
		le.PutUint32(h[60:], miniFatStart)
	} else {
		le.PutUint32(h[60:], cfbEnd)
	}
	le.PutUint32(h[64:], uint32(nMiniFat))
	le.PutUint32(h[68:], cfbEnd)
	for i := 0; i < 109; i++ {
		v := uint32(cfbFree)
		if i < nFat {
			v = uint32(i)
		}
		le.PutUint32(h[76+4*i:], v)
	}
	sec := func(s uint32) []byte { return out[(int(s)+1)*ss : (int(s)+2)*ss] }
	for k := 0; k < nFat; k++ {
		for j := 0; j < 128; j++ {
			le.PutUint32(sec(uint32(k))[4*j:], fat[k*128+j])
		}
	}
	writeChain := func(start uint32, data []byte) {
		for s, off := start, 0; s != cfbEnd && off < len(data); s, off = fat[s], off+ss {
			copy(sec(s), data[off:min(off+ss, len(data))])
		}
	}
	mf := make([]byte, len(minifat)*4)
	for i, v := range minifat {
		le.PutUint32(mf[4*i:], v)
	}
	writeChain(miniFatStart, mf)
	writeChain(miniStart, mini)
	for _, i := range bigs {
		writeChain(starts[i], items[i].data)
	}
	// directory: entry 0 = root, then items in order (entry i+1)
	dir := make([]byte, nDir*ss)
	putEntry := func(idx int, name string, typ byte, left, right, child, start uint32, size uint64) {
		d := dir[idx*128 : (idx+1)*128]
		u := utf16.Encode([]rune(name))
		for i, c := range u {
			le.PutUint16(d[2*i:], c)
		}
		le.PutUint16(d[64:], uint16(2*len(u)+2))
		d[66], d[67] = typ, 1
		le.PutUint32(d[68:], left)
		le.PutUint32(d[72:], right)
		le.PutUint32(d[76:], child)
		le.PutUint32(d[116:], start)
		le.PutUint64(d[120:], size)
	}
	firstChild := map[int]uint32{}
	nextSib := make([]uint32, len(items))
	last := map[int]int{}
	for i := range items {
		nextSib[i] = cfbNoStream
	}
	for i, it := range items {
		if j, ok := last[it.parent]; ok {
			nextSib[j] = uint32(i + 1)
		} else {
			firstChild[it.parent] = uint32(i + 1)
		}
		last[it.parent] = i
	}
	childOf := func(p int) uint32 {
		if c, ok := firstChild[p]; ok {
			return c
		}
		return cfbNoStream
	}
	rootStart := uint32(cfbEnd)
	if nMini > 0 {
		rootStart = miniStart
	}
	putEntry(0, "Root Entry", 5, cfbNoStream, cfbNoStream, childOf(-1), rootStart, uint64(len(mini)))
	for i, it := range items {
		typ := byte(2)
		if it.storage {
			typ = 1
		}
		putEntry(i+1, it.name, typ, cfbNoStream, nextSib[i], childOf(i), starts[i], uint64(len(it.data)))
	}
	for k := len(items) + 1; k < nDir*ss/128; k++ {
		d := dir[k*128 : (k+1)*128]
		le.PutUint32(d[68:], cfbNoStream)
		le.PutUint32(d[72:], cfbNoStream)
		le.PutUint32(d[76:], cfbNoStream)
	}
	writeChain(dirStart, dir)
	return out
}

func utf16Bytes(s string) []byte {
	u := utf16.Encode([]rune(s))
	b := make([]byte, 2*len(u))
	for i, c := range u {
		binary.LittleEndian.PutUint16(b[2*i:], c)
	}
	return b
}

func propStream(id uint16, typ uint16) string {
	return "__substg1.0_" + strings.ToUpper(hex4(id)+hex4(typ))
}

func hex4(v uint16) string {
	const d = "0123456789ABCDEF"
	return string([]byte{d[v>>12], d[v>>8&15], d[v>>4&15], d[v&15]})
}

// fixedProps builds a __properties_version1.0 stream (header bytes, then
// 16-byte entries).
func fixedProps(header int, props map[uint32]uint64) []byte {
	b := make([]byte, header)
	for tag, v := range props {
		e := make([]byte, 16)
		binary.LittleEndian.PutUint32(e, tag)
		binary.LittleEndian.PutUint32(e[4:], 6)
		binary.LittleEndian.PutUint64(e[8:], v)
		b = append(b, e...)
	}
	return b
}

func toFiletime(t time.Time) uint64 {
	return uint64(t.UnixNano()/100) + 116444736000000000
}

// sampleMSG is an Outlook message from Alice to Bob (cc Carol) with an
// attachment, built without transport headers so the MAPI properties are
// read.
func sampleMSG(body string) []byte {
	sent := time.Date(2026, 3, 4, 9, 30, 0, 0, time.UTC)
	items := []cfbItem{
		{name: propStream(pidSubject, 0x001F), parent: -1, data: utf16Bytes("RE: Project Alpha budget")},
		{name: propStream(pidSenderName, 0x001F), parent: -1, data: utf16Bytes("Alice Example")},
		{name: propStream(pidSenderSMTP, 0x001F), parent: -1, data: utf16Bytes("Alice@Example.com")},
		{name: propStream(pidMessageID, 0x001F), parent: -1, data: utf16Bytes("<m2@example.com>")},
		{name: propStream(pidInReplyTo, 0x001F), parent: -1, data: utf16Bytes("<m1@example.com>")},
		{name: propStream(pidBody, 0x001F), parent: -1, data: utf16Bytes(body)},
		{name: "__properties_version1.0", parent: -1, data: fixedProps(32, map[uint32]uint64{uint32(pidSubmitTime)<<16 | 0x0040: toFiletime(sent)})},
		{name: "__recip_version1.0_#00000000", parent: -1, storage: true},
		{name: "__recip_version1.0_#00000001", parent: -1, storage: true},
		{name: "__attach_version1.0_#00000000", parent: -1, storage: true},
	}
	r0, r1, a0 := 7, 8, 9
	items = append(items,
		cfbItem{name: propStream(pidRecipName, 0x001F), parent: r0, data: utf16Bytes("Bob Example")},
		cfbItem{name: propStream(pidRecipSMTP, 0x001F), parent: r0, data: utf16Bytes("bob@example.com")},
		cfbItem{name: "__properties_version1.0", parent: r0, data: fixedProps(8, map[uint32]uint64{uint32(pidRecipType)<<16 | 0x0003: 1})},
		cfbItem{name: propStream(pidRecipName, 0x001F), parent: r1, data: utf16Bytes("Carol Example")},
		cfbItem{name: propStream(pidRecipEmail, 0x001E), parent: r1, data: []byte("carol@example.com\x00")},
		cfbItem{name: "__properties_version1.0", parent: r1, data: fixedProps(8, map[uint32]uint64{uint32(pidRecipType)<<16 | 0x0003: 2})},
		cfbItem{name: propStream(pidAttachLongName, 0x001F), parent: a0, data: utf16Bytes("Budget 2026.xlsx")},
	)
	return buildCFB(items)
}

func TestParseMSG(t *testing.T) {
	m, err := parseMSG(sampleMSG("Hello Bob,\r\nthe budget is attached."))
	if err != nil {
		t.Fatal(err)
	}
	if m.Subject != "RE: Project Alpha budget" || m.MsgID != "<m2@example.com>" || len(m.Refs) != 1 || m.Refs[0] != "<m1@example.com>" {
		t.Fatalf("headers: %+v", m)
	}
	if !m.Date.Equal(time.Date(2026, 3, 4, 9, 30, 0, 0, time.UTC)) {
		t.Fatalf("date %v", m.Date)
	}
	want := map[string]string{"alice@example.com": "from", "bob@example.com": "to", "carol@example.com": "cc"}
	if len(m.People) != 3 {
		t.Fatalf("people %+v", m.People)
	}
	for _, p := range m.People {
		if want[p.Email] != p.Role {
			t.Fatalf("person %+v", p)
		}
	}
	if len(m.Attach) != 1 || m.Attach[0] != "Budget 2026.xlsx" || !strings.Contains(m.Body, "budget is attached") {
		t.Fatalf("attach/body: %+v %q", m.Attach, m.Body)
	}
	segs := msgSegments(m)
	if !strings.Contains(segs[0].Text, "From: Alice Example <alice@example.com>") || !strings.Contains(segs[0].Text, "Attachments: Budget 2026.xlsx") {
		t.Fatalf("text %q", segs[0].Text)
	}
}

func TestParseMSGBigBodyAndTransportHeaders(t *testing.T) {
	// a body over the mini stream cutoff lives in regular sectors; the
	// transport headers win for ids and addresses
	body := strings.Repeat("Project Alpha minutes. ", 400)
	hdr := "Message-ID: <x9@example.com>\r\nReferences: <root@example.com> <x8@example.com>\r\nFrom: Dave Example <dave@example.com>\r\nTo: erin@example.com\r\nSubject: Minutes\r\nDate: Wed, 04 Mar 2026 10:00:00 +0000\r\n"
	b := buildCFB([]cfbItem{
		{name: propStream(pidHeaders, 0x001F), parent: -1, data: utf16Bytes(hdr)},
		{name: propStream(pidBody, 0x001F), parent: -1, data: utf16Bytes(body)},
	})
	m, err := parseMSG(b)
	if err != nil {
		t.Fatal(err)
	}
	if m.MsgID != "<x9@example.com>" || len(m.Refs) != 2 || m.Refs[0] != "<root@example.com>" || len(m.People) != 2 || m.People[0].Email != "dave@example.com" {
		t.Fatalf("%+v", m)
	}
	if len(m.Body) < len(body)-10 {
		t.Fatalf("body cut: %d", len(m.Body))
	}
}

// lzfuLiterals encodes data as compressed RTF using literals only, ended
// by the end marker.
func lzfuLiterals(data []byte) []byte {
	var out []byte
	wp := len(rtfPrebuf)
	for i := 0; i < len(data); i += 8 {
		end := min(i+8, len(data))
		if end-i == 8 {
			out = append(out, 0)
			out = append(out, data[i:end]...)
			wp = (wp + 8) % 4096
			continue
		}
		// last group: literals then the end marker
		n := end - i
		out = append(out, byte(1<<n))
		out = append(out, data[i:end]...)
		wp = (wp + n) % 4096
		out = append(out, byte(wp>>4), byte(wp<<4))
		data = nil
		break
	}
	if data != nil { // length was a multiple of 8
		out = append(out, 1, byte(wp>>4), byte(wp<<4))
	}
	h := make([]byte, 16)
	binary.LittleEndian.PutUint32(h, uint32(len(out)+12))
	binary.LittleEndian.PutUint32(h[4:], 1<<20)
	binary.LittleEndian.PutUint32(h[8:], 0x75465A4C)
	return append(h, out...)
}

func TestDecompressRTF(t *testing.T) {
	rtf := `{\rtf1\ansi Hello from the {\b Project Alpha} team.\par}`
	got, err := decompressRTF(lzfuLiterals([]byte(rtf)), 1<<20)
	if err != nil || string(got) != rtf {
		t.Fatalf("%q %v", got, err)
	}
	// a back reference into the prebuffer: "{\rtf1" is at offset 0
	ref := []byte{0x01, 0x00, 0x04} // control: 1 reference, offset 0, length 4+2
	h := make([]byte, 16)
	binary.LittleEndian.PutUint32(h, uint32(len(ref)+12))
	binary.LittleEndian.PutUint32(h[4:], 6)
	binary.LittleEndian.PutUint32(h[8:], 0x75465A4C)
	got, _ = decompressRTF(append(h, ref...), 1<<20)
	if string(got) != `{\rtf1` {
		t.Fatalf("reference: %q", got)
	}
	b := buildCFB([]cfbItem{
		{name: propStream(pidSubject, 0x001F), parent: -1, data: utf16Bytes("Notes")},
		{name: propStream(pidRTFCompressed, 0x0102), parent: -1, data: lzfuLiterals([]byte(rtf))},
	})
	m, err := parseMSG(b)
	if err != nil || !strings.Contains(m.Body, "Project Alpha") {
		t.Fatalf("rtf body %q %v", m.Body, err)
	}
}
