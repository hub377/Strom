package fsapi

// Minimal EXIF reader (stdlib only) for the metadata fallbacks of §17.8:
// DateTimeOriginal (falling back to DateTimeDigitized, then IFD0
// DateTime), Model, Artist and, for TIFF files, ImageWidth/ImageLength.
// JPEG: the "Exif\0\0" APP1 segment; TIFF: the file itself.

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"time"
)

const (
	exifMaxIFDEntries = 1000
	exifMaxJPEGScan   = 1 << 20 // bytes of a JPEG scanned for APP1
)

// exifInfo is what the reader extracts.
type exifInfo struct {
	taken         time.Time // local wall time (EXIF has no zone)
	model, artist string
	width, height int // TIFF IFD0 dimensions (0 = unknown)
}

var errNoExif = errors.New("no EXIF data")

// readJPEGExif finds the EXIF APP1 segment of a JPEG stream.
func readJPEGExif(r io.Reader) (exifInfo, error) {
	br := io.LimitReader(r, exifMaxJPEGScan)
	var hdr [2]byte
	if _, err := io.ReadFull(br, hdr[:]); err != nil || hdr[0] != 0xFF || hdr[1] != 0xD8 {
		return exifInfo{}, errNoExif
	}
	for {
		var m [2]byte
		if _, err := io.ReadFull(br, m[:]); err != nil {
			return exifInfo{}, errNoExif
		}
		if m[0] != 0xFF {
			return exifInfo{}, errNoExif
		}
		marker := m[1]
		for marker == 0xFF { // fill bytes
			var b [1]byte
			if _, err := io.ReadFull(br, b[:]); err != nil {
				return exifInfo{}, errNoExif
			}
			marker = b[0]
		}
		if marker == 0xD8 || (marker >= 0xD0 && marker <= 0xD7) || marker == 0x01 {
			continue // no length
		}
		if marker == 0xDA || marker == 0xD9 { // start of scan / end: no EXIF before the image data
			return exifInfo{}, errNoExif
		}
		var l [2]byte
		if _, err := io.ReadFull(br, l[:]); err != nil {
			return exifInfo{}, errNoExif
		}
		n := int(binary.BigEndian.Uint16(l[:])) - 2
		if n < 0 {
			return exifInfo{}, errNoExif
		}
		seg := make([]byte, n)
		if _, err := io.ReadFull(br, seg); err != nil {
			return exifInfo{}, errNoExif
		}
		if marker == 0xE1 && len(seg) > 6 && string(seg[:6]) == "Exif\x00\x00" {
			return parseTIFFExif(bytes.NewReader(seg[6:]), int64(len(seg)-6))
		}
	}
}

// parseTIFFExif reads a TIFF structure (byte order header, IFD0, Exif IFD).
func parseTIFFExif(r io.ReaderAt, size int64) (exifInfo, error) {
	var info exifInfo
	var h [8]byte
	if size < 8 {
		return info, errNoExif
	}
	if _, err := r.ReadAt(h[:], 0); err != nil {
		return info, errNoExif
	}
	var bo binary.ByteOrder
	switch string(h[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return info, errNoExif
	}
	if bo.Uint16(h[2:4]) != 42 {
		return info, errNoExif
	}
	t := &tiffReader{r: r, size: size, bo: bo}
	ifd0 := t.readIFD(int64(bo.Uint32(h[4:8])))
	if ifd0 == nil {
		return info, errNoExif
	}
	info.model = t.ascii(ifd0[0x0110])
	info.artist = t.ascii(ifd0[0x013B])
	info.width = t.uint(ifd0[0x0100])
	info.height = t.uint(ifd0[0x0101])
	var dt string
	if e, ok := ifd0[0x8769]; ok {
		if exif := t.readIFD(int64(t.uint(e))); exif != nil {
			dt = t.ascii(exif[0x9003])
			if dt == "" {
				dt = t.ascii(exif[0x9004])
			}
		}
	}
	if dt == "" {
		dt = t.ascii(ifd0[0x0132])
	}
	info.taken = parseExifTime(dt)
	return info, nil
}

// parseExifTime parses "2006:01:02 15:04:05" as local wall time.
func parseExifTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if len(s) < 19 {
		return time.Time{}
	}
	t, err := time.ParseInLocation("2006:01:02 15:04:05", s[:19], time.Local)
	if err != nil || t.Year() < 1800 {
		return time.Time{}
	}
	return t
}

type tiffEntry struct {
	typ   uint16
	count uint32
	value [4]byte // inline value or offset
}

type tiffReader struct {
	r    io.ReaderAt
	size int64
	bo   binary.ByteOrder
}

func (t *tiffReader) readIFD(off int64) map[uint16]tiffEntry {
	if off < 8 || off+2 > t.size {
		return nil
	}
	var nb [2]byte
	if _, err := t.r.ReadAt(nb[:], off); err != nil {
		return nil
	}
	n := int(t.bo.Uint16(nb[:]))
	if n == 0 || n > exifMaxIFDEntries || off+2+int64(n)*12 > t.size {
		return nil
	}
	buf := make([]byte, n*12)
	if _, err := t.r.ReadAt(buf, off+2); err != nil {
		return nil
	}
	out := make(map[uint16]tiffEntry, n)
	for i := 0; i < n; i++ {
		e := buf[i*12 : i*12+12]
		var te tiffEntry
		te.typ = t.bo.Uint16(e[2:4])
		te.count = t.bo.Uint32(e[4:8])
		copy(te.value[:], e[8:12])
		out[t.bo.Uint16(e[0:2])] = te
	}
	return out
}

// ascii returns an ASCII (type 2) value without the trailing NULs.
func (t *tiffReader) ascii(e tiffEntry) string {
	if e.typ != 2 || e.count == 0 || e.count > 4096 {
		return ""
	}
	var data []byte
	if e.count <= 4 {
		data = e.value[:e.count]
	} else {
		off := int64(t.bo.Uint32(e.value[:]))
		if off < 0 || off+int64(e.count) > t.size {
			return ""
		}
		data = make([]byte, e.count)
		if _, err := t.r.ReadAt(data, off); err != nil {
			return ""
		}
	}
	if i := bytes.IndexByte(data, 0); i >= 0 {
		data = data[:i]
	}
	return strings.TrimSpace(strings.ToValidUTF8(string(data), ""))
}

// uint returns a SHORT (3) or LONG (4) single value.
func (t *tiffReader) uint(e tiffEntry) int {
	if e.count != 1 {
		return 0
	}
	switch e.typ {
	case 3:
		return int(t.bo.Uint16(e.value[:2]))
	case 4:
		v := t.bo.Uint32(e.value[:])
		if v > 1<<30 {
			return 0
		}
		return int(v)
	}
	return 0
}
