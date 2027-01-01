package surface

import (
	"math"
	"slices"
)

// Strides are the steps a slider or a knob can go in, in percent.
var Strides = []float64{1, 5, 10, 20, 25, 50}

// Dynamic, in place of one of them, has the finger choose: see feel.
const Dynamic = -1.

// stride is what a part's controls go in: its own steps, or those of the whole screen. 0 is as each
// thing is by itself. Where nobody chose anything a slider of lights opens up at its low end, and a knob of one is dynamic.
func (s *Surface) stride(e Elem) float64 {
	own := func(stride float64) float64 {
		if stride == Zooming && e.Kind != "fader" {
			return Dynamic
		}
		return stride
	}
	switch {
	case e.Step != 0:
		return own(e.Step)
	case s.Stride > 1:
		return s.Stride
	case s.Stride <= 0 && len(e.Of) > 0 && !slices.ContainsFunc(e.Of, func(id string) bool { c := s.byID[id]; return c == nil || c.Kind != "light" }):
		if s.Stride == Dynamic {
			return Dynamic
		}
		return own(Zooming)
	}
	return 0
}

// feel is a finger on a control. On a dynamic one a quick finger goes in steps of ten and arrives where it points, one that
// takes its time goes in fives, and a slow one in ones, for which it has to go two and a half times as far. The lowest tenth
// always goes in ones: that is where one percent of light is a lot.
type feel struct {
	stride  float64
	in      float64 // where the finger was, in percent of the way
	raw     float64 // what that made
	behind  float64 // how far that is from where the finger points
	went, t float64 // how far it went a moment ago, and when that was
	step    float64
}

const (
	moment = .08 // seconds over which a finger's speed is taken
	calmly = 25. // percent of the way in a second, up to which it is slow
	swift  = 90. // and from which it is quick
	finely = .4  // how far a slow finger brings a control, of its own way
)

func (s *Surface) feel(stride, v float64) *feel {
	return &feel{stride: stride, in: v, raw: v, t: s.now, step: 1}
}

// at is where a finger that points at in, 0 to 100, has something that shows was, and the steps it goes in there.
func (f *feel) at(in, was, now float64) (raw, step float64) {
	if f.stride != Dynamic {
		return in, f.stride
	}
	d := in - f.in
	f.in = in
	f.went = f.went*math.Exp(-max(now-f.t, 0)/moment) + d
	f.t = now
	speed := math.Abs(f.went) / moment
	step = f.step
	switch { // it has to be well past where the steps change, so that they do not go back and forth
	case speed > swift, speed > swift*.6 && f.step == 10:
		step = 10
	case speed > calmly*1.5, speed > calmly && f.step >= 5:
		step = 5
	default:
		step = 1
	}
	if step < f.step { // it goes on from what is seen
		f.behind += f.raw - was
		f.raw = was
	}
	f.step = step
	go_ := d * min(max(finely+(1-finely)*(speed-calmly)/calmly, finely), 1)
	f.behind += d - go_
	if step == 10 && f.behind*d > 0 { // it catches up
		more := math.Copysign(min(math.Abs(f.behind), math.Abs(d)), d)
		go_ += more
		f.behind -= more
	}
	f.raw += go_
	if f.raw <= 0 || f.raw >= 100 {
		f.raw, f.behind = min(max(f.raw, 0), 100), 0
	}
	if f.raw < 10 || f.raw == 10 && was < 10 {
		step = 1
	}
	return f.raw, step
}

// strides says whether a thing goes by percent: a lamp that only turns on, a fan with speeds and a
// thermostat with degrees have steps of their own.
func (c *control) strides() bool {
	return c.Kind == "volume" || c.Dim && (c.Kind == "light" || c.Kind == "blind")
}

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
