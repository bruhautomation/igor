package surface

import "math"

// Strides are the steps a slider or a knob can go in, in percent.
var Strides = []float64{1, 5, 10, 20, 25, 50}

// stride is what a part's controls go in: its own steps, or those of the whole screen. 0 is as each
// thing is by itself.
func (s *Surface) stride(e Elem) float64 {
	if e.Step > 0 {
		return e.Step
	}
	if s.Stride > 1 {
		return s.Stride
	}
	return 0
}

// strides says whether a thing goes by percent: a lamp that only turns on, a fan with speeds and a
// thermostat with degrees have steps of their own.
func (c *control) strides() bool {
	return c.Kind == "volume" || c.Dim && (c.Kind == "light" || c.Kind == "blind")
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
