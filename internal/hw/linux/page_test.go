package linux

import (
	"image"
	"math/rand/v2"
	"testing"

	"github.com/bruhautomation/openigor/internal/hw"
)

// Every way up, and any rectangle, each pixel lands where it belongs and nothing else is touched.
func TestTurn(t *testing.T) {
	const pw, ph, stride = 72, 128, 80
	for _, turn := range []hw.Turn{0, 90, 180, 270} {
		w, h := pw, ph
		if turn%180 != 0 {
			w, h = ph, pw
		}
		c := image.NewRGBA(image.Rect(0, 0, w, h))
		for i := range c.Pix {
			c.Pix[i] = byte(rand.IntN(256))
		}
		for n := range 300 {
			r := image.Rect(rand.IntN(w), rand.IntN(h), rand.IntN(w+1), rand.IntN(h+1))
			if n == 0 {
				r = c.Rect
			}
			swap := n%2 == 0
			p := &page{pix: make([]uint32, stride*ph), stride: stride, turn: turn, stale: []image.Rectangle{r}}
			p.paint(c, pw, ph, swap)
			src := words32(c.Pix)
			for y := range h {
				for x := range w {
					at := y*stride + x
					switch turn {
					case 90:
						at = x*stride + pw - 1 - y
					case 180:
						at = (ph-1-y)*stride + pw - 1 - x
					case 270:
						at = (ph-1-x)*stride + y
					}
					want := uint32(0)
					if image.Pt(x, y).In(r) {
						if want = src[y*w+x]; swap {
							want = want&0xff00ff00 | want>>16&0xff | want&0xff<<16
						}
					}
					if p.pix[at] != want {
						t.Fatalf("turned %d, %v: (%d, %d) is %08x and not %08x", turn, r, x, y, p.pix[at], want)
					}
				}
			}
		}
	}
}

func BenchmarkTurn(b *testing.B) {
	c := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	p := &page{pix: make([]uint32, 720*1280), stride: 720, turn: 90}
	for b.Loop() {
		p.whole = true
		p.paint(c, 720, 1280, true)
	}
}
