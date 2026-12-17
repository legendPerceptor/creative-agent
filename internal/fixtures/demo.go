// Package fixtures creates synthetic diagnostic scenes for repeatable smoke tests.
package fixtures

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"

	"creative-runtime/photo"
)

var palettes = [][5]uint32{
	{0x8fc1d3, 0xf4d5b0, 0xf7edc4, 0x557877, 0x243f42},
	{0xef8671, 0xfcb669, 0xfdf1a8, 0x9e4e47, 0x402b3a},
	{0x47568d, 0xe4909f, 0xf7ceac, 0x393460, 0x1e203d},
	{0xa1bab1, 0xe1e4cf, 0xfffbdb, 0x607d6c, 0x284b3e},
	{0x216684, 0x9ddce1, 0xfdedc7, 0x234565, 0x162e47},
	{0xcb8061, 0xf1cf93, 0xf9e6bf, 0xc26840, 0x743424},
	{0x25385c, 0x626480, 0xf6f2d8, 0x323552, 0x16192e},
	{0xc6d3e2, 0xf6dac6, 0xffffef, 0x8190a7, 0x3d4b62},
}

func channel(v uint32, shift int) float64 { return float64((v >> shift) & 255) }
func blend(a, b uint32, t float64) uint32 {
	var c uint32
	for _, s := range []int{16, 8, 0} {
		c |= uint32(channel(a, s)*(1-t)+channel(b, s)*t) << s
	}
	return c
}
func Scene(seed, variant, w, h int) *image.RGBA {
	p := palettes[seed%len(palettes)]
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	s := float64(seed)
	for x := 0; x < w; x++ {
		u := float64(x) / float64(w)
		horizon := .63 + .04*math.Cos(s)
		var ridges [4]float64
		for i := range ridges {
			k := float64(i)
			ridges[i] = .46 + .088*k + .1*math.Sin(5*u+s+k) + .055*math.Cos(11*u+2*k+s) + .02*math.Sin(28*u+s*3+k) + .004*math.Cos(115*u+s)
		}
		for y := 0; y < h; y++ {
			v := float64(y) / float64(h)
			c := blend(p[0], p[1], min(1, v/horizon))
			dx := (u - .5 - .265*math.Cos(s*1.5)) * float64(w) / float64(h)
			dy := v - .28 - .065*math.Sin(s)
			if dx*dx+dy*dy < .012 {
				c = p[2]
			}
			for i, r := range ridges {
				if v > r {
					c = blend(p[3], p[4], float64(i)/3)
				}
			}
			if seed%2 == 0 && v > horizon {
				c = blend(p[0], p[4], (v-horizon)*1.6)
				if math.Abs(dx) < .05+.07*math.Sin(210*v)+.05*math.Cos(360*v+u) && y%5 == 1 {
					c = p[2]
				}
				if v > ridges[3]+.11 && math.Abs(u-.5) > .28 {
					c = p[4]
				}
			}
			noise := float64(((x*131 + y*113 + (x*y)%137) % 13) - 6)
			adjust := func(shift int) uint8 {
				value := channel(c, shift) + noise*.65
				if variant == 1 {
					value *= .92
				}
				if variant == 2 {
					value *= .08
				}
				return uint8(max(0, min(255, value)))
			}
			im.SetRGBA(x, y, color.RGBA{adjust(16), adjust(8), adjust(0), 255})
		}
	}
	return im
}
func Demo(dir string) error {
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	for i := range palettes {
		for v := 0; v < 2; v++ {
			b, err := photo.JPEG(Scene(i, v, 900, 600), 93)
			if err != nil {
				return err
			}
			name := fmt.Sprintf("Scene_%02d_%c.jpg", i+1, 'A'+v)
			if err := os.WriteFile(filepath.Join(dir, name), b, 0600); err != nil {
				return err
			}
		}
	}
	return nil
}
