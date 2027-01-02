package photos

import (
	"bytes"
	"image"
	"image/jpeg"
	"math"

	"github.com/bruhautomation/igor/internal/paint"
)

// Filling is a photo cut to fill a screen this large.
func Filling(m *image.RGBA, w, h int) *image.RGBA {
	c := paint.New(w, h)
	fill(c, m, c.Rect)
	return c.RGBA
}

// Painted is a made-up photo of hills in the evening; every other one is upright.
func Painted(i int) []byte {
	w, h := 900, 600
	if i%2 == 1 {
		w, h = 600, 900
	}
	sky := [][2]uint32{{0x27466e, 0xf2b27a}, {0x1d5c6e, 0xe9d6a0}, {0x4a3a6e, 0xf09a8a}, {0x2f6b8f, 0xdfe9d0}}[i%4]
	c := paint.New(w, h)
	c.Fade(c.Rect, paint.Hex(sky[0]), paint.Hex(sky[1]))
	c.Glow(float32(w)*.7, float32(h)*.55, float32(w)*.5, paint.Hex(0xfff0c8).At(.5))
	c.Disc(float32(w)*.7, float32(h)*.55, float32(h)*.05, paint.Hex(0xfff6e0))
	for k, col := range []uint32{0x5a6f86, 0x3c5468, 0x243848, 0x14222c} {
		for x := 0; x < w; x += 2 {
			t := float64(x) / float64(w) * 6
			y := float64(h) * (.6 + .1*float64(k) - .06*math.Sin(t*(.8+float64(k)*.4)+float64(i*2+k)) - .02*math.Sin(t*3.1+float64(k*3)))
			c.Fill(image.Rect(x, int(y), x+2, h), paint.Hex(col))
		}
	}
	var o bytes.Buffer
	_ = jpeg.Encode(&o, c.RGBA, &jpeg.Options{Quality: 90})
	return o.Bytes()
}
