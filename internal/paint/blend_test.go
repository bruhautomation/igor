package paint

import (
	"image"
	"math/rand/v2"
	"testing"
)

// A fade has to be right to within one step of each color, at any place and width, and touch nothing else.
func TestCross(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	noise := func(w, h int) *image.RGBA {
		m := image.NewRGBA(image.Rect(0, 0, w, h))
		for i := range m.Pix {
			m.Pix[i] = uint8(r.IntN(256)) | map[bool]uint8{true: 255}[i%4 == 3]
		}
		return m
	}
	for range 300 {
		w, h := 1+r.IntN(70), 1+r.IntN(6)
		c := On(noise(w, h))
		was := append([]uint8(nil), c.Pix...)
		a, b := noise(w+3, h+2), noise(w+5, h+1)
		ax, bx, by := -r.IntN(4), -r.IntN(6), -r.IntN(2)
		in := image.Rect(r.IntN(w), 0, w, h)
		k := r.Float32() * .99
		n := int(k*256 + .5)
		c.In(in).Cross(a, ax, 0, b, bx, by, k)
		for y := range h {
			for x := range w {
				for i := range 4 {
					got := int(c.Pix[y*c.Stride+x*4+i])
					if !image.Pt(x, y).In(in) {
						if got != int(was[y*c.Stride+x*4+i]) {
							t.Fatalf("%d,%d is outside and changed", x, y)
						}
						continue
					}
					p, q := int(a.Pix[a.PixOffset(x-ax, y)+i]), int(b.Pix[b.PixOffset(x-bx, y-by)+i])
					if want := (p*(256-n) + q*n) >> 8; got-want > 1 || want-got > 1 {
						t.Fatalf("%d,%d of %dx%d at %v: %d, not %d", x, y, w, h, k, got, want)
					}
				}
			}
		}
	}
}

func BenchmarkCross(b *testing.B) {
	c, m, n := New(1280, 720), New(1280, 720), New(1280, 720)
	for range b.N {
		c.Cross(m.RGBA, 0, 0, n.RGBA, 0, 0, .4)
	}
}
