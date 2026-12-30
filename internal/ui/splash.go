package ui

import (
	"image"
	"time"

	"github.com/bruhautomation/openigor/internal/paint"
)

// The splash: the logo comes up, one soft pulse of light goes out from it, and the name is there. It is
// over in three seconds.

const (
	pulseAt = .75 // seconds
	nameAt  = 1.0
	splashT = 3.1
)

type splash struct {
	began time.Time
	first bool
	last  *paint.Canvas
	back  *paint.Canvas
	over  time.Time
	alive bool
	lost  bool
}

func newSplash(now time.Time, first bool) *splash { return &splash{began: now, first: first} }

func smooth(a, b, x float64) float64 {
	t := min(max((x-a)/(b-a), 0), 1)
	return t * t * (3 - 2*t)
}

// where the logo stands, and how large it is.
func (p *splash) place(s *Shell) (cx, cy, size float32) {
	return float32(s.w) / 2, float32(s.h)/2 - 70*s.u, 150 * s.u
}

// draw puts the next picture on c; false when it is over.
func (p *splash) draw(s *Shell, c *paint.Canvas) bool {
	t := s.now.Sub(p.began).Seconds()
	if t > splashT {
		if p.last == nil {
			p.last = paint.New(s.w, s.h)
			p.last.Copy(c.RGBA, 0, 0)
			p.over = s.now
		}
		return false
	}
	k, u := looks["green"], s.u
	if p.back == nil || p.back.W() != s.w || p.back.H() != s.h {
		p.back = paint.New(s.w, s.h)
		p.back.Fill(p.back.Rect, k.low)
		p.lost = true
	}
	if t > pulseAt && !p.alive {
		p.alive = true
		if p.first {
			s.Do.Sound("hello")
		}
	}
	on := c
	if s.shown == c.RGBA && !p.lost {
		on = c.In(p.dirty(s)[0])
	}
	p.lost = false
	on.Copy(p.back.RGBA, 0, 0)
	cx, cy, size := p.place(s)

	// the pulse, and the light that stays after it
	if f := smooth(pulseAt, pulseAt+1.1, t); f > 0 {
		on.Glow(cx, cy, size*(.9+.9*float32(f)), k.accent.At(.30*float32(f*(1-f)*4)+.07*float32(f)))
		if f < 1 {
			r := size * (.42 + .62*float32(f))
			on.Edge(cx-r, cy-r, 2*r, 2*r, r, 2.5*u, k.accent.At(.55*float32((1-f)*(1-f))))
		}
	}
	mark(on, cx, cy, size, float32(smooth(0, .8, t)), k.text.At(float32(smooth(0, .4, t))), k.accent.At(float32(smooth(pulseAt-.2, pulseAt+.1, t))))
	if a := float32(smooth(nameAt, nameAt+.6, t)); a > 0 {
		on.Text(plain, 62*u, "OpenIgor", cx, cy+size*.5+88*u, .5, k.text.At(a))
	}
	if a := float32(smooth(nameAt+.45, nameAt+1.05, t)); a > 0 {
		on.Text(plain, 27*u, "It’s alive.", cx, cy+size*.5+146*u, .5, k.dim.At(a))
	}
	return true
}

// dirty is what a picture may have changed.
func (p *splash) dirty(s *Shell) []image.Rectangle {
	cx, cy, size := p.place(s)
	r := size * 1.85
	return []image.Rectangle{s.box(cx-r, cy-r, 2*r, 2*r).Intersect(image.Rect(0, 0, s.w, s.h))}
}

// fade is how far what comes after it has come through.
func (p *splash) fade(now time.Time) float32 {
	return float32(smooth(0, .5, now.Sub(p.over).Seconds()))
}
