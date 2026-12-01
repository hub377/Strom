package fsapi

// Stdlib thumbnail pipeline: decode png/jpeg/gif (80 MP guard), area-average
// downscale, apply the JPEG EXIF orientation, encode JPEG q80 or PNG when
// the image has transparency.

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
)

// thumbMaxPixels refuses to decode images above 80 megapixels.
const thumbMaxPixels = 80_000_000

var errNoThumb = errors.New("no thumbnail available")

// thumbDecodable lists the extensions decoded with the standard library.
var thumbDecodable = map[string]bool{"png": true, "jpg": true, "jpeg": true, "jpe": true, "gif": true}

// thumbFromReader decodes an image from rs and returns encoded thumbnail
// bytes plus the extension ("jpg" or "png").
func thumbFromReader(rs io.ReadSeeker, size int) ([]byte, string, error) {
	cfg, format, err := image.DecodeConfig(bufio.NewReader(rs))
	if err != nil {
		return nil, "", errNoThumb
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > thumbMaxPixels {
		return nil, "", errNoThumb
	}
	if _, err := rs.Seek(0, io.SeekStart); err != nil {
		return nil, "", err
	}
	orientation := 1
	var src image.Image
	switch format {
	case "jpeg":
		head := make([]byte, 128<<10)
		n, _ := io.ReadFull(rs, head)
		orientation = jpegOrientation(head[:n])
		if _, err := rs.Seek(0, io.SeekStart); err != nil {
			return nil, "", err
		}
		src, err = jpeg.Decode(bufio.NewReader(rs))
	case "png":
		src, err = png.Decode(bufio.NewReader(rs))
	case "gif":
		src, err = gif.Decode(bufio.NewReader(rs))
	default:
		return nil, "", errNoThumb
	}
	if err != nil || src == nil {
		return nil, "", errNoThumb
	}
	dst, alpha := downscale(src, size)
	if orientation != 1 {
		dst = orient(dst, orientation)
	}
	return encodeThumb(dst, alpha)
}

func encodeThumb(img *image.RGBA, alpha bool) ([]byte, string, error) {
	var buf bytes.Buffer
	if alpha {
		enc := png.Encoder{CompressionLevel: png.BestSpeed}
		if err := enc.Encode(&buf, img); err != nil {
			return nil, "", err
		}
		return buf.Bytes(), "png", nil
	}
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80}); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), "jpg", nil
}

// thumbDims fits w×h into a size×size box without upscaling.
func thumbDims(w, h, size int) (int, int) {
	if w <= size && h <= size {
		return w, h
	}
	if w >= h {
		return size, max(1, int(int64(h)*int64(size)/int64(w)))
	}
	return max(1, int(int64(w)*int64(size)/int64(h))), size
}

// downscale returns an area-averaged copy of src that fits in size×size
// (premultiplied RGBA) and whether any pixel is not fully opaque.
func downscale(src image.Image, size int) (*image.RGBA, bool) {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	dw, dh := thumbDims(sw, sh, size)
	xmap := make([]int, sw)
	for x := range xmap {
		xmap[x] = x * dw / sw
	}
	acc := make([]uint64, dw*dh*4)
	cnt := make([]uint32, dw*dh)
	row := make([]uint8, sw*4)
	conv := newRowConverter(src)
	for y := 0; y < sh; y++ {
		conv(y, row)
		dy := y * dh / sh
		base := dy * dw
		for x := 0; x < sw; x++ {
			c := base + xmap[x]
			o := c * 4
			p := row[x*4 : x*4+4 : x*4+4]
			acc[o] += uint64(p[0])
			acc[o+1] += uint64(p[1])
			acc[o+2] += uint64(p[2])
			acc[o+3] += uint64(p[3])
			cnt[c]++
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	alpha := false
	for c, n := range cnt {
		if n == 0 {
			continue
		}
		o := c * 4
		half := uint64(n) / 2
		for k := 0; k < 4; k++ {
			dst.Pix[o+k] = uint8((acc[o+k] + half) / uint64(n))
		}
		if dst.Pix[o+3] != 255 {
			alpha = true
		}
	}
	return dst, alpha
}

// newRowConverter returns a function that fills row (len = 4×width) with
// premultiplied RGBA pixels of source row y (relative to the bounds).
func newRowConverter(src image.Image) func(y int, row []uint8) {
	b := src.Bounds()
	w := b.Dx()
	switch img := src.(type) {
	case *image.YCbCr:
		return func(y int, row []uint8) {
			sy := b.Min.Y + y
			for x := 0; x < w; x++ {
				sx := b.Min.X + x
				yi, ci := img.YOffset(sx, sy), img.COffset(sx, sy)
				r, g, bb := color.YCbCrToRGB(img.Y[yi], img.Cb[ci], img.Cr[ci])
				row[x*4], row[x*4+1], row[x*4+2], row[x*4+3] = r, g, bb, 255
			}
		}
	case *image.RGBA:
		return func(y int, row []uint8) {
			o := img.PixOffset(b.Min.X, b.Min.Y+y)
			copy(row, img.Pix[o:o+w*4])
		}
	case *image.NRGBA:
		return func(y int, row []uint8) {
			o := img.PixOffset(b.Min.X, b.Min.Y+y)
			for x := 0; x < w; x++ {
				p := img.Pix[o+x*4 : o+x*4+4 : o+x*4+4]
				a := uint32(p[3])
				row[x*4] = uint8((uint32(p[0])*a + 127) / 255)
				row[x*4+1] = uint8((uint32(p[1])*a + 127) / 255)
				row[x*4+2] = uint8((uint32(p[2])*a + 127) / 255)
				row[x*4+3] = p[3]
			}
		}
	case *image.Gray:
		return func(y int, row []uint8) {
			o := img.PixOffset(b.Min.X, b.Min.Y+y)
			for x := 0; x < w; x++ {
				v := img.Pix[o+x]
				row[x*4], row[x*4+1], row[x*4+2], row[x*4+3] = v, v, v, 255
			}
		}
	case *image.Paletted:
		pal := make([][4]uint8, 256)
		for i := range pal {
			if i < len(img.Palette) {
				r, g, bb, a := img.Palette[i].RGBA()
				pal[i] = [4]uint8{uint8(r >> 8), uint8(g >> 8), uint8(bb >> 8), uint8(a >> 8)}
			}
		}
		return func(y int, row []uint8) {
			o := img.PixOffset(b.Min.X, b.Min.Y+y)
			for x := 0; x < w; x++ {
				p := pal[img.Pix[o+x]]
				copy(row[x*4:x*4+4], p[:])
			}
		}
	}
	return func(y int, row []uint8) {
		for x := 0; x < w; x++ {
			r, g, bb, a := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
			row[x*4], row[x*4+1], row[x*4+2], row[x*4+3] = uint8(r>>8), uint8(g>>8), uint8(bb>>8), uint8(a>>8)
		}
	}
}

// orient applies an EXIF orientation (2–8) to img.
func orient(img *image.RGBA, o int) *image.RGBA {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			var sx, sy int
			switch o {
			case 2:
				sx, sy = w-1-x, y
			case 3:
				sx, sy = w-1-x, h-1-y
			case 4:
				sx, sy = x, h-1-y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, h-1-x
			case 7:
				sx, sy = w-1-y, h-1-x
			case 8:
				sx, sy = w-1-y, x
			default:
				sx, sy = x, y
			}
			copy(dst.Pix[dst.PixOffset(x, y):dst.PixOffset(x, y)+4], img.Pix[img.PixOffset(sx, sy):img.PixOffset(sx, sy)+4])
		}
	}
	return dst
}

// jpegOrientation reads the EXIF Orientation tag (1 when absent).
func jpegOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 1
	}
	i := 2
	for i+4 <= len(data) {
		if data[i] != 0xFF {
			return 1
		}
		marker := data[i+1]
		if marker == 0xFF { // fill byte
			i++
			continue
		}
		if marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			i += 2
			continue
		}
		if marker == 0xDA || marker == 0xD9 {
			return 1
		}
		segLen := int(data[i+2])<<8 | int(data[i+3])
		if segLen < 2 {
			return 1
		}
		end := min(i+2+segLen, len(data))
		seg := data[i+4 : end]
		if marker == 0xE1 && len(seg) >= 14 && string(seg[:6]) == "Exif\x00\x00" {
			return tiffOrientation(seg[6:])
		}
		i += 2 + segLen
	}
	return 1
}

func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 1
	}
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 1
	}
	if bo.Uint16(t[2:4]) != 42 {
		return 1
	}
	ifd := int(bo.Uint32(t[4:8]))
	if ifd < 8 || ifd+2 > len(t) {
		return 1
	}
	n := int(bo.Uint16(t[ifd : ifd+2]))
	for k := 0; k < n; k++ {
		e := ifd + 2 + k*12
		if e+12 > len(t) {
			return 1
		}
		if bo.Uint16(t[e:e+2]) == 0x0112 {
			v := int(bo.Uint16(t[e+8 : e+10]))
			if v >= 1 && v <= 8 {
				return v
			}
			return 1
		}
	}
	return 1
}
