package ui

import (
	"math"

	"github.com/bruhautomation/openigor/internal/paint"
	"github.com/bruhautomation/openigor/internal/voice"
)

// bars are five strokes that show a conversation: they move with the voice while it listens and while
// it answers, and a wave goes through them while it thinks.
type bars struct {
	tall [5]float64 // 0 is a dot, 1 as high as they get
	lit  [5]float64
	t    float64
}

var reach = [5]float64{.52, .82, 1, .74, .46}

func (b *bars) step(dt float64, p voice.Phase, level float64, ringing bool) {
	b.t += dt
	for i := range b.tall {
		tall, lit := 0., 1.
		x := float64(i)
		switch {
		case ringing:
			tall = .30 + .45*reach[i]*math.Pow(math.Max(0, math.Sin(b.t*5)), 2)
		case p == voice.Listening:
			tall = .05 + math.Min(level*1.5, 1)*reach[i]*(.72+.28*math.Sin(b.t*(9+x*1.7)+x*2))
		case p == voice.Replying:
			tall = .05 + math.Min(level*1.2, 1)*reach[i]*(.78+.22*math.Sin(b.t*(6+x)+x*1.8))
		case p == voice.Thinking:
			w := math.Sin(b.t*4.2 - x*.85)
			tall, lit = .10*math.Max(w, 0), .45+.55*math.Max(w, 0)
		default:
			lit = .4
		}
		k := math.Min(dt*18, 1)
		b.tall[i] += (tall - b.tall[i]) * k
		b.lit[i] += (lit - b.lit[i]) * k
	}
}

func (b *bars) key() string {
	k := make([]byte, 0, 10)
	for i := range b.tall {
		k = append(k, byte(b.tall[i]*120), byte(b.lit[i]*40))
	}
	return string(k)
}

// draw puts them around a middle; size is how wide they are, and how high at most.
func (b *bars) draw(c *paint.Canvas, cx, cy, size float32, k paint.Ink) {
	w := size * .105
	for i := range b.tall {
		h := w + (size-w)*float32(b.tall[i])
		x := cx + (float32(i)-2)*size*.215
		c.Round(x-w/2, cy-h/2, w, h, w/2, k.At(k.A*float32(b.lit[i])))
	}
}

// mark is the logo: a ring that is open at the top, and a dot in the opening. on is how much of the ring
// is there, from the bottom up.
func mark(c *paint.Canvas, cx, cy, size, on float32, ring, dot paint.Ink) {
	r, w := size*.42, size*.105
	if half := 148 * on; half > .5 {
		c.Arc(cx, cy, r, w, 180-half, 180+half, ring)
	}
	if dot.A > .003 {
		c.Disc(cx, cy-r, w*.78, dot)
	}
}
