package mind

// Crafted connection files (§19.20): malformed .msg, .eml, .ics, .vcf and
// .vtt never crash the engine and stay bounded in time and memory.

import (
	"bytes"
	"context"
	"encoding/binary"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// parseAllKinds runs every connection parser and text extractor on b.
func parseAllKinds(b []byte) {
	for _, ext := range ConnKinds {
		r, err := connParseBytes(b, ext, "x 2026-03-04."+ext, 1)
		if err == nil && r != nil {
			switch ext {
			case "msg":
				msgSegments(r.Mail)
			case "ics":
				icsSegments(r.Events)
			case "vcf":
				vcfSegments(r.Cards)
			}
		}
	}
	extractEML(b)
}

// bounded fails when f takes longer than d or allocates more than maxAlloc.
func bounded(t *testing.T, name string, d time.Duration, maxAlloc uint64, f func()) {
	t.Helper()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("%s: panic: %v", name, r)
			}
		}()
		f()
	}()
	if el := time.Since(start); el > d {
		t.Errorf("%s: took %v (limit %v)", name, el, d)
	}
	runtime.ReadMemStats(&after)
	if a := after.TotalAlloc - before.TotalAlloc; a > maxAlloc {
		t.Errorf("%s: allocated %d MB (limit %d MB)", name, a>>20, maxAlloc>>20)
	}
}

func TestConnCraftedMSG(t *testing.T) {
	base := sampleMSG("Hello")
	le := binary.LittleEndian
	mod := func(f func(b []byte) []byte) []byte {
		b := append([]byte{}, base...)
		return f(b)
	}
	cases := map[string][]byte{
		"empty":     nil,
		"magic":     cfbMagic,
		"header":    base[:512],
		"truncated": base[:len(base)/2],
		"fat loop": mod(func(b []byte) []byte { // every FAT entry points at sector 0
			fat := b[512 : 512+512]
			for i := 0; i < 128; i++ {
				le.PutUint32(fat[4*i:], 0)
			}
			return b
		}),
		"dir cycle": mod(func(b []byte) []byte { // every entry's child, left, right = 1
			dirStart := le.Uint32(b[48:])
			d := b[(int(dirStart)+1)*512:]
			for i := 0; i+128 <= len(d) && i < 512*4; i += 128 {
				le.PutUint32(d[i+68:], 1)
				le.PutUint32(d[i+72:], 1)
				le.PutUint32(d[i+76:], 1)
			}
			return b
		}),
		"huge sizes": mod(func(b []byte) []byte {
			dirStart := le.Uint32(b[48:])
			d := b[(int(dirStart)+1)*512:]
			for i := 0; i+128 <= len(d) && i < 512*4; i += 128 {
				le.PutUint64(d[i+120:], 1<<62)
			}
			return b
		}),
		"difat loop": mod(func(b []byte) []byte {
			le.PutUint32(b[68:], 0)
			le.PutUint32(b[72:], 1<<30)
			return b
		}),
		"sector shift": mod(func(b []byte) []byte { le.PutUint16(b[30:], 30); return b }),
		"rtf bomb": buildCFB([]cfbItem{{name: propStream(pidRTFCompressed, 0x0102), parent: -1,
			data: append([]byte{0xFF, 0xFF, 0xFF, 0x7F, 0xFF, 0xFF, 0xFF, 0x7F, 0x4C, 0x5A, 0x46, 0x75, 0, 0, 0, 0}, bytes.Repeat([]byte{0xFF, 0x00, 0x0F}, 3000)...)}}),
	}
	for name, b := range cases {
		bounded(t, "msg "+name, 2*time.Second, 256<<20, func() { parseMSG(b); parseAllKinds(b) })
	}
	// random corruption of a valid file
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 300; i++ {
		b := append([]byte{}, base...)
		for k := 0; k < 1+rng.Intn(20); k++ {
			b[rng.Intn(len(b))] = byte(rng.Intn(256))
		}
		if rng.Intn(4) == 0 {
			b = b[:rng.Intn(len(b))]
		}
		bounded(t, "msg random", 2*time.Second, 256<<20, func() { parseMSG(b) })
	}
}

func TestConnCraftedText(t *testing.T) {
	big := strings.Repeat("A", 8<<20)
	cases := map[string]string{
		"eml huge header":   "Subject: " + big + "\r\nFrom: a@example.com\r\n\r\nbody",
		"eml many headers":  strings.Repeat("X-Junk: 1\r\n", 200000) + "From: a@example.com\r\n\r\n",
		"eml many addrs":    "From: a@example.com\r\nTo: " + strings.Repeat("b@example.com, ", 100000) + "\r\n\r\n",
		"eml bad encodings": "From: =?x-unknown?B?////?= <a@example.com>\r\nSubject: =?UTF-8?Q?=FF=FE?= \xff\xfe\r\nReferences: " + strings.Repeat("<a@b> ", 100000) + "\r\n\r\n",
		"eml deep mime":     "Content-Type: multipart/mixed; boundary=b\r\n\r\n" + strings.Repeat("--b\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n", 20000),
		"ics deep nesting":  "BEGIN:VCALENDAR\r\n" + strings.Repeat("BEGIN:VEVENT\r\n", 200000) + "SUMMARY:x\r\n" + strings.Repeat("END:VEVENT\r\n", 200000),
		"ics huge line":     "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nSUMMARY:" + big + "\r\nDESCRIPTION:x\r\n" + strings.Repeat(" folded\r\n", 100000) + "END:VEVENT\r\nEND:VCALENDAR\r\n",
		"ics many events":   "BEGIN:VCALENDAR\r\n" + strings.Repeat("BEGIN:VEVENT\r\nSUMMARY:x\r\nDTSTART:20260101T000000Z\r\nATTENDEE:mailto:a@example.com\r\nEND:VEVENT\r\n", 50000),
		"ics bad dates":     "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nDTSTART;TZID=" + strings.Repeat("/", 100) + ":2026\r\nDTEND:99999999T999999Z\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n",
		"ics params":        "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nATTENDEE" + strings.Repeat(";X=\"a:b;c\"", 50000) + ":mailto:a@example.com\r\nEND:VEVENT\r\n",
		"vcf nested":        strings.Repeat("BEGIN:VCARD\r\n", 100000) + "FN:x\r\n",
		"vcf qp junk":       "BEGIN:VCARD\r\nFN;ENCODING=QUOTED-PRINTABLE;CHARSET=x:" + strings.Repeat("=ZZ=", 100000) + "\r\nEMAIL:" + big[:1000] + "@example.com\r\nEND:VCARD\r\n",
		"vtt junk":          "WEBVTT\n\n" + strings.Repeat("99:99:99.999 --> x\n<v "+strings.Repeat("<", 1000)+">\n", 20000),
		"binary":            string(bytes.Repeat([]byte{0, 0xFF, '\n', ':', ';', '"'}, 1<<20)),
	}
	for name, s := range cases {
		b := []byte(s)
		bounded(t, name, 5*time.Second, 1<<30, func() { parseAllKinds(b) })
	}
	// caps hold
	evs, _ := parseICS([]byte(cases["ics many events"]))
	if len(evs) != maxConnEvents {
		t.Errorf("events kept: %d", len(evs))
	}
	m, _ := parseMailHeaders([]byte(cases["eml many addrs"]))
	if m != nil && len(m.People) > maxConnPeople {
		t.Errorf("people kept: %d", len(m.People))
	}
}

// The engine reads a crafted file through its normal path: bounded, with
// the panic guard and the timeout.
func TestConnCraftedThroughEngine(t *testing.T) {
	dir := t.TempDir()
	rng := rand.New(rand.NewSource(2))
	for i, ext := range ConnKinds {
		b := make([]byte, 64<<10)
		rng.Read(b)
		p := filepath.Join(dir, "crafted"+string(rune('a'+i))+"."+ext)
		os.WriteFile(p, b, 0o644)
		bounded(t, "engine "+ext, 5*time.Second, 512<<20, func() {
			connParseFile(context.Background(), p, ext, 0)
			extractWith(context.Background(), p, nil, nil)
		})
	}
	f := newFix(t)
	f.write("Documents/x.msg", string(sampleMSG("x")[:700]), 0)
	f.write("Documents/y.ics", "BEGIN:VCALENDAR\r\n"+strings.Repeat("BEGIN:VEVENT\r\n", 10000), 0)
	f.write("Documents/z.eml", "\x00\x01garbage", 0)
	f.index() // no panic, the files stay plain files
}

func FuzzConnParse(f *testing.F) {
	f.Add([]byte(sampleEML))
	f.Add([]byte(sampleICS))
	f.Add([]byte("BEGIN:VCARD\nFN:A\nEMAIL:a@example.com\nEND:VCARD\n"))
	f.Add([]byte("WEBVTT\n\n00:00:01.000 --> 00:00:02.000\n<v A>hi\n"))
	f.Add(sampleMSG("hello"))
	f.Fuzz(func(t *testing.T, b []byte) {
		parseAllKinds(b)
	})
}
