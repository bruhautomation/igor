package ui

import (
	"image"
	"math"
	"time"

	"github.com/bruhautomation/openigor/internal/paint"
)

// The splash: the bent i of the logo walks in, stops at its place and nods, and the rest of the word is
// there. It is over in under four seconds. The sound of the start goes with it: a heart beats twice while the i
// comes, on the first note it stands, and on the second one the word is there.

const (
	arrives = 1.75 // seconds
	soundAt = arrives - .52
	dubAt   = soundAt + .2
	wordAt  = arrives + .24
	lineAt  = 2.7
	splashT = 3.9

	// in the logo's own units, in which a letter is 100 high
	strokeW = 21.
	comesBy = 290.
	stride  = 116. // two steps
)

type splash struct {
	began time.Time
	last  *paint.Canvas
	back  *paint.Canvas
	word  *paint.Canvas // the ground with the letters that do not walk
	over  time.Time
	alive bool
	lost  bool
}

func newSplash(now time.Time) *splash { return &splash{began: now} }

func smooth(a, b, x float64) float64 {
	t := min(max((x-a)/(b-a), 0), 1)
	return t * t * (3 - 2*t)
}

// curve is a piece of a Bézier curve, from one of its places to another, in n steps.
func curve(p [4][2]float64, from, to float64, n int) (out [][2]float64) {
	for i := range n + 1 {
		t := from + (to-from)*float64(i)/float64(n)
		a, b, c, d := (1-t)*(1-t)*(1-t), 3*(1-t)*(1-t)*t, 3*(1-t)*t*t, t*t*t
		out = append(out, [2]float64{a*p[0][0] + b*p[1][0] + c*p[2][0] + d*p[3][0], a*p[0][1] + b*p[1][1] + c*p[2][1] + d*p[3][1]})
	}
	return out
}

// The i from its foot up, as in docs/logo. Up to the hip it is a leg.
var (
	bentI = [4][2]float64{{8, 100}, {-6, 72}, {-6, 36}, {17, 8}}
	iHip  = .4
	iBody = curve(bentI, iHip, 1, 9)
	iLeg  = curve(bentI, iHip, 0, 5)
	iHead = [2]float64{35, -27}
)

// letters are the g, the o and the r, and where each of them begins and ends.
var letters = [][2]float64{{47, 185}, {185, 323}, {323, 400}}

func drawLetters(c *paint.Canvas, x, y, k float32, in paint.Ink) {
	put := func(at float64, pts [][2]float64) {
		out := make([][2]float32, len(pts))
		for i, p := range pts {
			out[i] = [2]float32{x + float32(at+p[0])*k, y + float32(p[1])*k}
		}
		c.Lines(out, strokeW*k, in)
	}
	ring := func(at float64) { c.Arc(x+float32(at+50)*k, y+50*k, 50*k, strokeW*k, 0, 360, in) }
	ring(60)
	hook := [][2]float64{{100, 50}}
	for a := 4.6; a <= 147.5; a += 7 {
		hook = append(hook, [2]float64{50.2 + 50*math.Cos(a*math.Pi/180), 98.2 + 48*math.Sin(a*math.Pi/180)})
	}
	put(60, hook)
	ring(198)
	put(336, append([][2]float64{{0, 100}}, curve([4][2]float64{{0, 46}, {0, 18}, {18, 1}, {44, 1}}, 0, 1, 12)...))
}

// place is where the word's corner is, and how large one of its units.
func (p *splash) place(s *Shell) (x, y, k float32) {
	k = 1.35 * s.u
	return float32(s.w)/2 - 189*k, float32(s.h)/2 - 78*k, k
}

// walker draws the i at a time: how far it has come, and what its legs do meanwhile.
func walker(c *paint.Canvas, x, y, k float32, t float64, ground, body, head paint.Ink) (hx, hy float32) {
	// at an even pace, and slower for the last step
	u := min(t/arrives, 1)
	const ease = .28
	way := u / (1 - ease/2)
	if u > 1-ease {
		r := 1 - u
		way = 1 - r*r/(2*ease)/(1-ease/2)
	}
	left := comesBy * (1 - way)
	goes := smooth(0, .3, (1-u)*arrives) // 1 while it walks, 0 when it stands
	step := left / stride * 2 * math.Pi
	bob := -7 * math.Abs(math.Cos(step)) * goes
	lean := .05 * math.Sin(2*step) * goes
	// the nod: down, and up again a little too far
	nod := 0.
	if n := (t - arrives) / .55; n > 0 && n < 1 {
		nod = math.Sin(n*math.Pi*2) * (1 - n)
	}
	lean += .07 * nod
	at := func(q [2]float64) [2]float32 {
		dx, dy := q[0]-8, q[1]-100
		return [2]float32{x + float32(8+dx-dy*lean-left)*k, y + float32(100+dy+bob)*k}
	}
	leg := func(phase float64, in paint.Ink) {
		out := make([][2]float32, len(iLeg))
		for i, q := range iLeg {
			f := float64(i) / float64(len(iLeg)-1)
			q[0] -= stride / 4 * math.Sin(step+phase) * f * goes
			q[1] -= (13*max(math.Cos(step+phase), 0)*goes + bob) * f // the foot that swings forward is off the floor
			out[i] = at(q)
		}
		c.Lines(out, strokeW*k, in)
	}
	leg(math.Pi, paint.Mix(ground, body, .55))
	leg(0, body)
	out := make([][2]float32, len(iBody))
	for i, q := range iBody {
		out[i] = at(q)
	}
	c.Lines(out, strokeW*k, body)
	h := at(iHead)
	h[1] += float32(3*math.Cos(2*step-.9)*goes+9*nod) * k
	c.Disc(h[0], h[1], 15.5*k, head)
	return h[0], h[1]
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
	look, u := looks["green"], s.u
	x, y, k := p.place(s)
	if p.back == nil || p.back.W() != s.w || p.back.H() != s.h {
		p.back, p.word = paint.New(s.w, s.h), paint.New(s.w, s.h)
		p.back.Fill(p.back.Rect, look.low)
		p.word.Fill(p.word.Rect, look.low)
		drawLetters(p.word, x, y, k, look.text)
		p.lost = true
	}
	if t > soundAt && !p.alive {
		p.alive = true
		s.Do.Sound("sound.start")
	}
	on := c
	if s.shown == c.RGBA && !p.lost {
		on = c.In(p.dirty(s)[0])
	}
	p.lost = false
	on.Copy(p.back.RGBA, 0, 0)
	for i, l := range letters {
		from := wordAt + .07*float64(i)
		if a := float32(smooth(from, from+.35, t)); a > 0 {
			on.In(s.box(x+float32(l[0])*k, y-20*k, float32(l[1]-l[0])*k, 200*k).Intersect(on.Clip)).Blend(p.word.RGBA, 0, 0, a)
		}
	}
	in := float32(smooth(0, .35, t))
	hx, hy := walker(on, x, y, k, t, look.low, paint.Mix(look.low, look.text, in), paint.Mix(look.low, look.accent, in))
	for _, at := range []float64{soundAt, dubAt} { // the heart
		if b := smooth(at, at+.05, t) * (1 - smooth(at+.05, at+.2, t)); b > 0 {
			on.Glow(hx, hy, 40*k, look.accent.At(.4*float32(b)))
		}
	}
	if f := smooth(arrives, arrives+.9, t); f > 0 && f < 1 {
		on.Glow(hx, hy, (30+45*float32(f))*k, look.accent.At(.34*float32(f*(1-f)*4)))
	}
	if a := float32(smooth(lineAt, lineAt+.6, t)); a > 0 {
		on.Text(plain, 27*u, "It’s alive!", float32(s.w)/2, y+215*k, .5, look.dim.At(a))
	}
	return true
}

// dirty is what a picture may have changed.
func (p *splash) dirty(s *Shell) []image.Rectangle {
	x, y, k := p.place(s)
	return []image.Rectangle{s.box(x-(comesBy+45)*k, y-110*k, (comesBy+45+410)*k, 345*k).Intersect(image.Rect(0, 0, s.w, s.h))}
}

// fade is how far what comes after it has come through.
func (p *splash) fade(now time.Time) float32 {
	return float32(smooth(0, .5, now.Sub(p.over).Seconds()))
}
