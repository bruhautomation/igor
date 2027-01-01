package surface

import (
	"image"
	"math"
	"strconv"
)

// Zooming, in place of a stride, has a slider open up at its low end. Above twenty percent all of its slot is 0 to 100 and it
// goes in fives. A finger that goes below has the lowest twenty percent of it on all of the slot, and goes in ones, until it
// is above again. That is where one percent of light is a lot.
const Zooming = -2.

const (
	below   = 20. // percent, up to where the slot is open
	coarse  = 5.  // what it goes in above
	resting = 4.  // percent of the way in a second: a finger that is slower rests
	edge    = 12. // pixels a finger cannot use at the edge of the glass
	beyond  = .35 // of its way, that a finger goes on below the slot before the light is off
)

// zoom is a finger on such a slider. What it makes is counted from where the scale last changed, so nothing jumps to it.
type zoom struct {
	on       bool    // the slot is open
	v, y     float64 // what it had, and where the finger was, as the scale changed
	per      float64 // pixels to a percent
	has      float64 // what it has now
	last     float64 // where the finger is
	went, t  float64 // how far down it went a moment ago, and when that was
	run, end float64 // how long its way is, and how far down a finger comes
}

func (s *Surface) zoom(f *fader, v, y float64) *zoom {
	z := &zoom{v: v, y: y, has: v, last: y, t: s.now, run: f.slot.h - f.capH}
	z.end = min(f.slot.y+f.slot.h-f.capH/2+z.run*beyond, float64(s.Canvas.Rect.Dy())-edge)
	if z.per = z.run / 100; v > 0 && v < below {
		z.open(v, y)
	}
	return z
}

// open and shut change the scale under the finger. It is somewhere on the glass by then, and what is left of its way has to
// do for what is left of the scale.
func (z *zoom) open(v, y float64) {
	z.on, z.v, z.y = true, v, y
	z.per = max(min(z.run/below, (z.end-y)/max(v, 1)), z.run/100)
}

func (z *zoom) shut(v, y float64) {
	z.on, z.v, z.y = false, v, y
	z.per = max(min(z.run/100, (y-edge)/max(100-v, 1)), z.run/400)
}

// at is where a finger at y has it, and the steps it goes in there. One that is quick goes past, all the way to off.
func (z *zoom) at(y, now float64) (raw, step float64) {
	d := (y - z.last) / z.run * 100
	z.last = y
	z.went = z.went*math.Exp(-max(now-z.t, 0)/moment) + d
	z.t = now
	raw = z.v + (z.y-y)/z.per
	switch {
	case z.on && raw > below+1:
		z.shut(below, y+(raw-below)*z.per)
	case !z.on && raw > 0 && raw < below-coarse/2 && z.went > 0 && z.went/moment < swift:
		if z.has >= below {
			z.open(below, y-(below-raw)*z.per)
		} else {
			z.open(z.has, y)
		}
	}
	raw = z.v + (z.y-y)/z.per
	if raw < 0 || raw > 100 { // back from beyond the end it moves at once
		raw = min(max(raw, 0), 100)
		z.v, z.y = raw, y
	}
	if z.on {
		return min(raw, below), 1
	}
	return raw, coarse
}

// rest opens the slot for a finger that came to rest low, and says whether that may still come.
func (z *zoom) rest(now float64) bool {
	if z.on || z.has <= 0 || z.has >= below {
		return false
	}
	if math.Abs(z.went)*math.Exp(-(now-z.t)/moment)/moment < resting {
		z.open(z.has, z.last)
	}
	return true
}

// zooms says whether a slider is one of these: what it moves has to go by percent.
func (f *fader) zooms(s *Surface, of []*control) bool {
	if s.stride(f.e) != Zooming {
		return false
	}
	for _, c := range of {
		if c.strides() {
			return true
		}
	}
	return false
}

// zoomed is how far the slot is open, 0 to 1.
func (f *fader) zoomed(s *Surface) float64 { return min(max(s.place(f.id+"/zoom").x, 0), 1) }

// open moves it there. A slider that nobody holds is open while what it has is low.
func (f *fader) open(s *Surface, v, dt float64) bool {
	to, more := 0., false
	if z := s.zooms[f.id]; z != nil {
		more = z.rest(s.now)
		if z.on {
			to = 1
		}
	} else if v > 0 && v < below && f.zooms(s, f.of(s)) {
		to = 1
	}
	return s.place(f.id+"/zoom").go_(to, dt, false, 220) || more
}

// along is how far up the slot v percent is.
func along(v, open float64) float64 { return v/100*(1-open) + v/below*open }

// rule draws the scale: every ten percent, and every one as well while the slot is open.
func (f *fader) rule(s *Surface, on *image.RGBA, open float64, foot int) {
	l, u, r := s.look, s.look.u, f.slot.rect()
	line := func(v, from, to, much float64) {
		if p := along(v, open); p < 1.001 {
			y := int(math.Round(f.slot.y + f.slot.h - f.capH/2 - p*(f.slot.h-f.capH)))
			w := float64(r.Dx())
			tint(on, image.Rect(r.Min.X+int(w*from), y-int(math.Ceil(u)), r.Min.X+int(math.Round(w*to)), y+int(u)), rgb{}, much)
		}
	}
	for v := 0.; v <= 100; v += 10 {
		line(v, 0, 1, .2)
	}
	if open <= 0 {
		return
	}
	for v := 1.; v < below; v++ {
		switch {
		case math.Mod(v, 10) == 0:
		case math.Mod(v, 5) == 0:
			line(v, 0, 1, .2*open)
		default:
			line(v, 0, .16, .2*open)
			if v != 11 { // the number is there
				line(v, .84, 1, .2*open)
			}
		}
	}
	if open > .5 {
		for v := 10.; v <= below; v += 10 {
			y := f.slot.y + f.slot.h - f.capH/2 - along(v, open)*(f.slot.h-f.capH)
			if math.Abs(y-13*u-float64(foot)) < f.capH/2+9*u { // it would be half behind the cap
				continue
			}
			l.words.say(on, word{strconv.Itoa(int(v)), 17 * u, true, l.t.onSlot}, f.slot.x+f.slot.w-9*u, y-13*u, 1, r)
		}
	}
}
