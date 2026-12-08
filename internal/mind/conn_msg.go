package mind

// Outlook .msg files (Local connections, DESIGN §19.21). A .msg is an OLE
// compound file (MS-CFB): a small FAT file system inside one file, whose
// streams hold the message's MAPI properties (MS-OXMSG). This is a bounded,
// stdlib-only reader for exactly what Strom Mind needs: subject, sender,
// recipients, dates, the internet message ids, attachment names and the
// body (plain, HTML or compressed RTF).
//
// Everything is read from one byte slice that the caller has already
// limited. Every chain walk, directory walk and decompression is bounded:
// a sector or directory entry is visited at most once (loops in a crafted
// file end the walk), streams are cut at maxMsgStream, the directory at
// maxMsgDirEntries entries, the compressed RTF at its declared size and
// at 4 × MaxExtractText, and an embedded message (an attachment that is
// itself a .msg) is never descended into.

import (
	"encoding/binary"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// Bounds of the .msg reader (variables so tests can lower them).
var (
	maxMsgDirEntries = 1 << 16 // directory entries read
	maxMsgStream     = 8 << 20 // bytes read from one stream
	maxMsgRecipients = 500
	maxMsgAttach     = 200
)

var cfbMagic = []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}

const (
	cfbFree      = 0xFFFFFFFF
	cfbEnd       = 0xFFFFFFFE
	cfbMaxRegSec = 0xFFFFFFFA
	cfbNoStream  = 0xFFFFFFFF
)

var errNotCFB = errors.New("not an Outlook message (no compound file header)")

type cfbEntry struct {
	name               string
	typ                byte // 1 storage, 2 stream, 5 root
	left, right, child uint32
	start              uint32
	size               uint64
}

type cfbFile struct {
	b         []byte
	secSize   int
	miniSize  int
	cutoff    uint64
	fat       []uint32
	minifat   []uint32
	dir       []cfbEntry
	ministrm  []byte
	nsect     int
	miniReady bool
}

// openCFB parses the header, the FAT and the directory of b.
func openCFB(b []byte) (*cfbFile, error) {
	if len(b) < 512 || string(b[:8]) != string(cfbMagic) {
		return nil, errNotCFB
	}
	le := binary.LittleEndian
	shift := le.Uint16(b[30:])
	mshift := le.Uint16(b[32:])
	if shift != 9 && shift != 12 {
		return nil, errors.New("compound file: bad sector size")
	}
	if mshift != 6 {
		return nil, errors.New("compound file: bad mini sector size")
	}
	c := &cfbFile{b: b, secSize: 1 << shift, miniSize: 1 << mshift, cutoff: uint64(le.Uint32(b[56:]))}
	if c.cutoff == 0 || c.cutoff > 1<<20 {
		c.cutoff = 4096
	}
	c.nsect = (len(b) - c.secSize) / c.secSize
	if len(b) < c.secSize {
		c.nsect = 0
	}
	if c.nsect <= 0 {
		return nil, errors.New("compound file: no sectors")
	}
	// the FAT sectors: 109 in the header, then the DIFAT chain
	var fatSecs []uint32
	seen := map[uint32]bool{}
	addFat := func(s uint32) {
		if s <= cfbMaxRegSec && int(s) < c.nsect && !seen[s] && len(fatSecs) < c.nsect {
			seen[s] = true
			fatSecs = append(fatSecs, s)
		}
	}
	for i := 0; i < 109; i++ {
		addFat(le.Uint32(b[76+4*i:]))
	}
	per := c.secSize/4 - 1
	dif := le.Uint32(b[68:])
	difSeen := map[uint32]bool{}
	for dif <= cfbMaxRegSec && int(dif) < c.nsect && !difSeen[dif] && len(difSeen) < c.nsect {
		difSeen[dif] = true
		sec := c.sector(dif)
		for i := 0; i < per; i++ {
			addFat(le.Uint32(sec[4*i:]))
		}
		dif = le.Uint32(sec[4*per:])
	}
	c.fat = make([]uint32, 0, min(len(fatSecs)*c.secSize/4, c.nsect+c.secSize/4))
	for _, s := range fatSecs {
		sec := c.sector(s)
		for i := 0; i+4 <= len(sec) && len(c.fat) < c.nsect+c.secSize/4; i += 4 {
			c.fat = append(c.fat, le.Uint32(sec[i:]))
		}
	}
	// the directory
	dirData := c.readChain(le.Uint32(b[48:]), uint64(maxMsgDirEntries)*128)
	for i := 0; i+128 <= len(dirData) && len(c.dir) < maxMsgDirEntries; i += 128 {
		d := dirData[i : i+128]
		nl := int(le.Uint16(d[64:]))
		if nl > 64 {
			nl = 64
		}
		c.dir = append(c.dir, cfbEntry{
			name: utf16Name(d[:nl]), typ: d[66],
			left: le.Uint32(d[68:]), right: le.Uint32(d[72:]), child: le.Uint32(d[76:]),
			start: le.Uint32(d[116:]), size: le.Uint64(d[120:]),
		})
	}
	if len(c.dir) == 0 || c.dir[0].typ != 5 {
		return nil, errors.New("compound file: no root entry")
	}
	if le.Uint16(b[26:]) == 3 {
		for i := range c.dir {
			c.dir[i].size &= 0xFFFFFFFF // version 3 keeps only 32 bits
		}
	}
	return c, nil
}

func utf16Name(b []byte) string {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		v := uint16(b[i]) | uint16(b[i+1])<<8
		if v == 0 {
			break
		}
		u = append(u, v)
	}
	return string(utf16.Decode(u))
}

// sector returns sector s (a short slice at the end of a truncated file).
func (c *cfbFile) sector(s uint32) []byte {
	off := (int(s) + 1) * c.secSize
	if off < 0 || off >= len(c.b) {
		return make([]byte, c.secSize)
	}
	end := min(off+c.secSize, len(c.b))
	if end-off < c.secSize {
		out := make([]byte, c.secSize)
		copy(out, c.b[off:end])
		return out
	}
	return c.b[off:end]
}

// readChain reads the FAT chain from start, at most limit bytes; each
// sector at most once.
func (c *cfbFile) readChain(start uint32, limit uint64) []byte {
	var out []byte
	seen := map[uint32]bool{}
	for s := start; s <= cfbMaxRegSec && int(s) < len(c.fat) && int(s) < c.nsect && !seen[s] && uint64(len(out)) < limit; s = c.fat[s] {
		seen[s] = true
		out = append(out, c.sector(s)...)
	}
	if uint64(len(out)) > limit {
		out = out[:limit]
	}
	return out
}

func (c *cfbFile) loadMini() {
	if c.miniReady {
		return
	}
	c.miniReady = true
	le := binary.LittleEndian
	root := c.dir[0]
	c.ministrm = c.readChain(root.start, min(root.size, uint64(MaxExtractFile)))
	mf := c.readChain(le.Uint32(c.b[60:]), uint64(len(c.ministrm)/c.miniSize+c.secSize)*4)
	for i := 0; i+4 <= len(mf); i += 4 {
		c.minifat = append(c.minifat, le.Uint32(mf[i:]))
	}
}

// stream returns the content of stream entry e (at most limit bytes).
func (c *cfbFile) stream(e cfbEntry, limit int) []byte {
	size := min(e.size, uint64(limit))
	if e.size >= c.cutoff {
		b := c.readChain(e.start, size)
		return b[:min(uint64(len(b)), size)]
	}
	c.loadMini()
	var out []byte
	seen := map[uint32]bool{}
	for s := e.start; s <= cfbMaxRegSec && int(s) < len(c.minifat) && !seen[s] && uint64(len(out)) < size; s = c.minifat[s] {
		seen[s] = true
		off := int(s) * c.miniSize
		if off < 0 || off+c.miniSize > len(c.ministrm) {
			break
		}
		out = append(out, c.ministrm[off:off+c.miniSize]...)
	}
	return out[:min(uint64(len(out)), size)]
}

// children lists the entries below storage idx (in-order walk of its
// red-black tree; each entry at most once over the whole file).
func (c *cfbFile) children(idx int, visited []bool) []int {
	if idx < 0 || idx >= len(c.dir) {
		return nil
	}
	var out []int
	stack := []uint32{c.dir[idx].child}
	for len(stack) > 0 && len(out) < len(c.dir) {
		s := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if s == cfbNoStream || int(s) >= len(c.dir) || visited[s] {
			continue
		}
		visited[s] = true
		out = append(out, int(s))
		stack = append(stack, c.dir[s].left, c.dir[s].right)
	}
	sort.Ints(out)
	return out
}

// ------------------------------------------------------------- MSG properties

// msgProps are the properties of one storage (message, recipient or
// attachment): variable-length ones by "IIII" + "TTTT" hex tag, fixed ones
// from the __properties_version1.0 stream by id.
type msgProps struct {
	str   map[uint16]string
	bin   map[uint16][]byte
	fixed map[uint16]uint64
}

func (c *cfbFile) props(storage int, headerLen int, visited []bool) (msgProps, []int) {
	p := msgProps{str: map[uint16]string{}, bin: map[uint16][]byte{}, fixed: map[uint16]uint64{}}
	var subs []int
	for _, k := range c.children(storage, visited) {
		e := c.dir[k]
		switch {
		case e.typ == 1:
			subs = append(subs, k)
		case e.typ == 2 && strings.HasPrefix(e.name, "__substg1.0_") && len(e.name) == 20:
			tag, err := strconv.ParseUint(e.name[12:], 16, 32)
			if err != nil {
				continue
			}
			id, typ := uint16(tag>>16), uint16(tag)
			switch typ {
			case 0x001F:
				p.str[id] = utf16LE(c.stream(e, maxMsgStream))
			case 0x001E:
				p.str[id] = decodeText(trimNUL(c.stream(e, maxMsgStream)))
			case 0x0102:
				p.bin[id] = c.stream(e, maxMsgStream)
			}
		case e.typ == 2 && e.name == "__properties_version1.0":
			b := c.stream(e, 1<<20)
			for i := headerLen; i+16 <= len(b); i += 16 {
				tag := binary.LittleEndian.Uint32(b[i:])
				p.fixed[uint16(tag>>16)] = binary.LittleEndian.Uint64(b[i+8:])
			}
		}
	}
	return p, subs
}

func utf16LE(b []byte) string {
	s := decodeUTF16(b, false)
	return strings.TrimRight(s, "\x00")
}

func trimNUL(b []byte) []byte {
	for len(b) > 0 && b[len(b)-1] == 0 {
		b = b[:len(b)-1]
	}
	return b
}

// MAPI property ids used here.
const (
	pidSubject        = 0x0037
	pidHeaders        = 0x007D
	pidSenderName     = 0x0C1A
	pidSenderEmail    = 0x0C1F
	pidSentRepEmail   = 0x0065
	pidDisplayTo      = 0x0E04
	pidDisplayCc      = 0x0E03
	pidSubmitTime     = 0x0039
	pidDeliveryTime   = 0x0E06
	pidBody           = 0x1000
	pidRTFCompressed  = 0x1009
	pidBodyHTML       = 0x1013
	pidMessageID      = 0x1035
	pidReferences     = 0x1039
	pidInReplyTo      = 0x1042
	pidSenderSMTP     = 0x5D01
	pidRecipType      = 0x0C15
	pidRecipName      = 0x3001
	pidRecipEmail     = 0x3003
	pidRecipSMTP      = 0x39FE
	pidAttachName     = 0x3704
	pidAttachLongName = 0x3707
)

// parseMSG reads an Outlook message from b.
func parseMSG(b []byte) (*connMail, error) {
	c, err := openCFB(b)
	if err != nil {
		return nil, err
	}
	visited := make([]bool, len(c.dir))
	visited[0] = true
	top, subs := c.props(0, 32, visited)
	m := &connMail{}
	// the transport headers (mail that came over the internet) carry the
	// ids, the addresses and the date in RFC 5322 form
	if h := top.str[pidHeaders]; h != "" {
		if hm, err := parseMailHeaders([]byte(h + "\r\n\r\n")); err == nil {
			*m = *hm
		}
	}
	m.Subject = firstNonEmpty(top.str[pidSubject], m.Subject)
	if v := top.str[pidMessageID]; v != "" && m.MsgID == "" {
		m.MsgID = normMsgID(v)
	}
	if len(m.Refs) == 0 {
		m.Refs = msgRefs(top.str[pidReferences], top.str[pidInReplyTo])
	}
	if m.Date.IsZero() {
		for _, id := range []uint16{pidSubmitTime, pidDeliveryTime} {
			if t := filetime(top.fixed[id]); !t.IsZero() {
				m.Date = t
				break
			}
		}
	}
	if !hasRole(m.People, "from") {
		email := ""
		for _, v := range []string{top.str[pidSenderSMTP], top.str[pidSenderEmail], top.str[pidSentRepEmail]} {
			if e := normEmail(v); e != "" {
				email = e
				break
			}
		}
		if email != "" {
			m.People = append(m.People, connPerson{Email: email, Name: cleanName(top.str[pidSenderName], email), Role: "from"})
		}
	}
	m.FromName = firstNonEmpty(m.FromName, top.str[pidSenderName])
	recips, attach := 0, 0
	haveTo := hasRole(m.People, "to") || hasRole(m.People, "cc")
	for _, k := range subs {
		name := c.dir[k].name
		switch {
		case strings.HasPrefix(name, "__recip_version1.0_") && recips < maxMsgRecipients:
			recips++
			rp, _ := c.props(k, 8, visited)
			if haveTo {
				continue
			}
			email := ""
			for _, v := range []string{rp.str[pidRecipSMTP], rp.str[pidRecipEmail]} {
				if e := normEmail(v); e != "" {
					email = e
					break
				}
			}
			if email == "" {
				continue
			}
			role := "to"
			switch rp.fixed[pidRecipType] & 0xFF {
			case 2:
				role = "cc"
			case 3:
				continue // Bcc: not part of the conversation others see
			}
			m.People = append(m.People, connPerson{Email: email, Name: cleanName(rp.str[pidRecipName], email), Role: role})
		case strings.HasPrefix(name, "__attach_version1.0_") && attach < maxMsgAttach:
			attach++
			ap, _ := c.props(k, 8, visited) // an embedded message below is not read
			if n := firstNonEmpty(ap.str[pidAttachLongName], ap.str[pidAttachName]); n != "" {
				m.Attach = append(m.Attach, truncateUTF8(strings.TrimSpace(n), 255))
			}
		}
	}
	m.DisplayTo, m.DisplayCc = top.str[pidDisplayTo], top.str[pidDisplayCc]
	switch {
	case strings.TrimSpace(top.str[pidBody]) != "":
		m.Body = top.str[pidBody]
	case len(top.bin[pidBodyHTML]) > 0 || top.str[pidBodyHTML] != "":
		h := top.str[pidBodyHTML]
		if h == "" {
			h = decodeText(top.bin[pidBodyHTML])
		}
		m.Body = htmlToText(htmlDropRe.ReplaceAllString(h, " "))
	case len(top.bin[pidRTFCompressed]) > 0:
		if r, err := decompressRTF(top.bin[pidRTFCompressed], 4*MaxExtractText); err == nil {
			m.Body = RTFText(r)
		}
	}
	m.People = dedupPeople(m.People)
	return m, nil
}

// filetime converts a Windows FILETIME (100 ns since 1601) to time.
func filetime(v uint64) time.Time {
	const epochDiff = 116444736000000000
	if v <= epochDiff || v > epochDiff+uint64(400*365*24*3600)*10000000 {
		return time.Time{}
	}
	return time.Unix(0, int64(v-epochDiff)*100).UTC()
}

// ------------------------------------------------------------- compressed RTF (MS-OXRTFCP)

const rtfPrebuf = "{\\rtf1\\ansi\\mac\\deff0\\deftab720{\\fonttbl;}{\\f0\\fnil \\froman \\fswiss \\fmodern \\fscript \\fdecor MS Sans SerifSymbolArialTimes New RomanCourier{\\colortbl\\red0\\green0\\blue0\r\n\\par \\pard\\plain\\f0\\fs20\\b\\i\\u\\tab\\tx"

// decompressRTF decodes PR_RTF_COMPRESSED, at most limit bytes of output.
func decompressRTF(b []byte, limit int) ([]byte, error) {
	if len(b) < 16 {
		return nil, errors.New("compressed RTF: too short")
	}
	le := binary.LittleEndian
	raw := int(le.Uint32(b[4:]))
	kind := le.Uint32(b[8:])
	data := b[16:]
	if cs := int(le.Uint32(b[0:])); cs >= 12 && cs-12 < len(data) {
		data = data[:cs-12]
	}
	if raw < 0 || raw > limit {
		raw = limit
	}
	switch kind {
	case 0x414C454D: // "MELA": stored
		return data[:min(len(data), raw)], nil
	case 0x75465A4C: // "LZFu"
	default:
		return nil, errors.New("compressed RTF: unknown format")
	}
	var dict [4096]byte
	copy(dict[:], rtfPrebuf)
	wp := len(rtfPrebuf)
	out := make([]byte, 0, min(raw, 1<<20))
	i := 0
	for i < len(data) && len(out) < raw {
		ctl := data[i]
		i++
		for bit := 0; bit < 8 && i < len(data) && len(out) < raw; bit++ {
			if ctl&(1<<bit) == 0 {
				c := data[i]
				i++
				out = append(out, c)
				dict[wp] = c
				wp = (wp + 1) % 4096
				continue
			}
			if i+1 >= len(data) {
				return out, nil
			}
			ref := int(data[i])<<8 | int(data[i+1])
			i += 2
			off, n := ref>>4, ref&0xF+2
			if off == wp {
				return out, nil // end marker
			}
			for k := 0; k < n && len(out) < raw; k++ {
				c := dict[(off+k)%4096]
				out = append(out, c)
				dict[wp] = c
				wp = (wp + 1) % 4096
			}
		}
	}
	return out, nil
}
