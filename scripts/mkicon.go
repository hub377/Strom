//go:build ignore

// mkicon generates the Strom app icon (yellow folder on a blue rounded
// square) as an .icns file containing PNG images. Usage:
//
//	go run scripts/mkicon.go out.icns [out.png]
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
)

type rgba struct{ r, g, b, a float64 }

// roundRect reports whether (x,y) lies in the rounded rectangle.
func roundRect(x, y, x0, y0, x1, y1, rad float64) bool {
	if x < x0 || x > x1 || y < y0 || y > y1 {
		return false
	}
	cx := math.Max(x0+rad, math.Min(x, x1-rad))
	cy := math.Max(y0+rad, math.Min(y, y1-rad))
	return (x-cx)*(x-cx)+(y-cy)*(y-cy) <= rad*rad
}

// shade returns the color at normalized coords (u,v in 0..1).
func shade(u, v float64) rgba {
	var c rgba
	// background: blue gradient rounded square
	if roundRect(u, v, 0.08, 0.08, 0.92, 0.92, 0.18) {
		t := v
		c = rgba{0.20 - 0.12*t, 0.55 - 0.20*t, 0.98 - 0.10*t, 1}
	}
	// folder back + tab
	back := rgba{0.93, 0.68, 0.10, 1}
	front := rgba{1.00, 0.80, 0.25, 1}
	if roundRect(u, v, 0.22, 0.30, 0.48, 0.42, 0.04) || roundRect(u, v, 0.22, 0.36, 0.78, 0.74, 0.04) {
		c = back
	}
	// paper
	if roundRect(u, v, 0.27, 0.40, 0.73, 0.60, 0.02) {
		c = rgba{0.97, 0.97, 0.97, 1}
	}
	// folder front
	if roundRect(u, v, 0.22, 0.46, 0.78, 0.74, 0.04) {
		c = front
	}
	// tree branches on the front (Strom = tree)
	line := func(ax, ay, bx, by, w float64) bool {
		dx, dy := bx-ax, by-ay
		t := math.Max(0, math.Min(1, ((u-ax)*dx+(v-ay)*dy)/(dx*dx+dy*dy)))
		px, py := ax+t*dx-u, ay+t*dy-v
		return px*px+py*py <= w*w
	}
	ink := rgba{0.55, 0.36, 0.02, 1}
	if line(0.36, 0.53, 0.36, 0.67, 0.012) || line(0.36, 0.57, 0.46, 0.57, 0.012) ||
		line(0.36, 0.665, 0.46, 0.665, 0.012) || line(0.46, 0.57, 0.62, 0.57, 0.012) ||
		line(0.46, 0.665, 0.62, 0.665, 0.012) {
		c = ink
	}
	return c
}

func render(size int) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	const ss = 4
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var acc rgba
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					u := (float64(x) + (float64(sx)+0.5)/ss) / float64(size)
					v := (float64(y) + (float64(sy)+0.5)/ss) / float64(size)
					c := shade(u, v)
					acc.r += c.r * c.a
					acc.g += c.g * c.a
					acc.b += c.b * c.a
					acc.a += c.a
				}
			}
			n := float64(ss * ss)
			a := acc.a / n
			if a > 0 {
				img.SetNRGBA(x, y, color.NRGBA{
					uint8(math.Round(acc.r / acc.a * 255)),
					uint8(math.Round(acc.g / acc.a * 255)),
					uint8(math.Round(acc.b / acc.a * 255)),
					uint8(math.Round(a * 255)),
				})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		log.Fatal(err)
	}
	return buf.Bytes()
}

func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: mkicon out.icns [out.png]")
	}
	// icns entries with embedded PNG data: ic07=128, ic08=256, ic09=512, ic10=1024.
	types := []struct {
		code string
		size int
	}{{"ic07", 128}, {"ic08", 256}, {"ic09", 512}, {"ic10", 1024}}
	var body bytes.Buffer
	var big []byte
	for _, t := range types {
		data := render(t.size)
		if t.size == 512 {
			big = data
		}
		body.WriteString(t.code)
		binary.Write(&body, binary.BigEndian, uint32(len(data)+8))
		body.Write(data)
	}
	var out bytes.Buffer
	out.WriteString("icns")
	binary.Write(&out, binary.BigEndian, uint32(body.Len()+8))
	out.Write(body.Bytes())
	if err := os.WriteFile(os.Args[1], out.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
	if len(os.Args) > 2 {
		if err := os.WriteFile(os.Args[2], big, 0o644); err != nil {
			log.Fatal(err)
		}
	}
}
