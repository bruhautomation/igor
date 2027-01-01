package surface

import (
	"image"
	"math"
)

// Strides are the steps a slider or a knob can go in, in percent.
var Strides = []float64{1, 5, 10, 20, 25, 50}

// Usual is the step where nobody chose one.
const Usual = 10.

// chosen is the step somebody chose: for this part, or for the whole screen. 0 is none, or as fine as each thing is by itself.
func (s *Surface) chosen(e Elem) float64 {
	switch {
	case e.Step > 0:
		return e.Step
	case s.Stride > 1:
		return s.Stride
	}
	return 0
}

// stride is what a part's controls go in under a finger.
func (s *Surface) stride(e Elem) float64 {
	if s.Stride <= 0 && e.Step <= 0 {
		return Usual
	}
	return s.chosen(e)
}

const (
	aside  = 48. // units a finger goes sideways until it is fine
	back   = 28. // and how near it comes again until it is not
	finely = .3  // how far a fine finger brings a control, of its own way
	edge   = 12. // pixels a finger cannot use at the edge of the glass
)

// feel is a finger on a control. It goes in the control's steps and arrives where it points. One that moves a little to the
// side goes in ones, for which it has to go three times as far, until it is back. What it makes is counted from where that
// last changed, so nothing jumps.
type feel struct {
	stride    float64
	in, raw   float64 // where the finger pointed then, and what there was
	low, high float64 // where it points at the two edges of the glass
	down, up  float64 // how far it brings a control each way
	fine      bool
	rests     bool // it was fine: what it made stays until it has gone half a step
	never     bool // what it moves has a few steps of its own
}

// feel is a finger at a place along a glass of so many pixels. The way there is run pixels long, and less than none where more
// is further along. A way of none goes round, and has no end.
func (s *Surface) feel(stride, v, run, at, glass float64) *feel {
	f := &feel{stride: stride, in: v, raw: v, low: math.Inf(-1), high: math.Inf(1)}
	if run != 0 {
		a, b := v-(glass-edge-at)/run*100, v+(at-edge)/run*100
		f.low, f.high = min(a, b), max(a, b)
	}
	return f
}

// at is where a finger that points at in, 0 to 100, and is off by so many units has something that shows was, and the steps
// it goes in there.
func (f *feel) at(in, off, was float64) (raw, step float64) {
	switch {
	case f.never:
		return in, f.stride
	case !f.fine && off > aside:
		f.fine = true
		f.from(in, was)
	case f.fine && off < back:
		f.fine, f.rests = false, true
		f.from(in, was)
	}
	d := in - f.in
	if !f.fine {
		if f.rests && math.Abs(d) < f.stride/2 {
			return was, f.stride
		}
		f.rests = false
		return f.raw + d, f.stride
	}
	if raw = f.raw + d*f.up; d < 0 {
		raw = f.raw + d*f.down
	}
	if raw < 0 || raw > 100 { // back from beyond the end it moves at once
		raw = min(max(raw, 0), 100)
		f.from(in, raw)
	}
	return raw, 1
}

// from counts from here. What is left of the glass has to do for what is left of the way.
func (f *feel) from(in, v float64) {
	f.in, f.raw = in, v
	f.down = min(max(v/max(in-f.low, 1), finely), 1)
	f.up = min(max((100-v)/max(f.high-in, 1), finely), 1)
}

// felt keeps how a finger moves a part, for as long as it is there, so that the part can show it.
func (s *Surface) felt(id string, g *finger) *finger {
	if g == nil || g.feel == nil || s.feels[id] != nil {
		return g
	}
	s.feels[id] = g.feel
	up := g.up
	g.up = func() { delete(s.feels, id); up() }
	return g
}

// fine says whether a finger on a part goes in ones.
func (s *Surface) fine(id string) bool { return s.feels[id] != nil && s.feels[id].fine }

// over is what can be read on a color.
func over(c rgb) rgb {
	if 2*int(c.r)+5*int(c.g)+int(c.b) > 8*140 {
		return rgb{20, 22, 24}
	}
	return rgb{255, 255, 255}
}

// ones says that a finger goes in ones: a label in the color of what is held, in the middle of x, and no wider than room.
func (l *look) ones(on *image.RGBA, x, y, room float64) {
	u := l.u
	text, size := "1% steps", 23*u
	if l.words.width(text, size, true) > room-24*u {
		text = "1%"
	}
	w := l.words.width(text, size, true) + 26*u
	b := box{math.Round(x - w/2), math.Round(y - 19*u), math.Round(w), math.Round(38 * u)}
	fill(on, b, round(b, b.h/2), flat(l.t.hot, 1))
	l.words.say(on, word{text, size, true, over(l.t.hot)}, x, y, .5, on.Rect)
}

// flipped is a path from right to left, which cuts a hole in the one it lies in.
type flipped struct {
	pen
	x float32
}

func (p flipped) MoveTo(x, y float32) { p.pen.MoveTo(p.x-x, y) }
func (p flipped) LineTo(x, y float32) { p.pen.LineTo(p.x-x, y) }
func (p flipped) CubeTo(a, b, c, d, e, f float32) {
	p.pen.CubeTo(p.x-a, b, p.x-c, d, p.x-e, f)
}

// brink is the edge of a box, so many pixels wide.
func brink(b box, r, wide float64) path {
	in := b.in(wide)
	return func(z pen, ox, oy float64) {
		round(b, r)(z, ox, oy)
		round(in, r-wide)(flipped{z, float32(2*(in.x-ox) + in.w)}, ox, oy)
	}
}

// strides says whether a thing goes by percent: a lamp that only turns on, a fan with speeds and a
// thermostat with degrees have steps of their own.
func (c *control) strides() bool {
	return c.Kind == "volume" || c.Dim && (c.Kind == "light" || c.Kind == "blind")
}

// few says whether a thing has so few steps that a finger needs no help with them.
func (c *control) few() bool { return c.plain() || !c.strides() && c.Steps > 0 && c.Steps <= 10 }

// plain says whether a thing is only on or off.
func (c *control) plain() bool {
	return c.Steps == 0 && !c.Dim && c.Kind != "volume" && c.Kind != "climate"
}

// Snap is the step next to raw for something that was at was, 0 to 100. What stands between two steps,
// because the house put it there, never goes against the finger.
func Snap(was, raw, step float64) float64 {
	raw = min(max(raw, 0), 100)
	if step <= 0 {
		return raw
	}
	v := min(math.Round(raw/step)*step, 100)
	if (v-was)*(raw-was) < 0 || raw == was {
		return was
	}
	return v
}

// Next is one step up or down from anywhere.
func Next(v, step float64, up bool) float64 {
	if step <= 0 {
		return v
	}
	if up {
		return min(math.Floor(v/step+1.01)*step, 100)
	}
	return max(math.Ceil(v/step-1.01)*step, 0)
}
