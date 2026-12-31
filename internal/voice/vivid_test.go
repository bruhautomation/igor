package voice

import (
	"math"
	"math/rand/v2"
	"testing"
)

// A voice shows with a weak microphone as with a strong one, and a room by itself does not.
func TestVivid(t *testing.T) {
	for _, gain := range []float64{1, 30, 300} {
		r := rand.New(rand.NewPCG(1, 2))
		var v vivid
		room := func() float64 { return gain * (2 + r.Float64()) }
		most := 0.
		for i := range 500 {
			if k := v.hear(room()); i > 100 {
				most = max(most, k)
			}
		}
		if most > .15 {
			t.Errorf("gain %v: the room alone shows as %.2f", gain, most)
		}
		high, low, sum := 0., 1., 0.
		for i := range 250 { // five seconds, four syllables in each
			k := v.hear(room() + gain*40*math.Pow(math.Max(0, math.Sin(float64(i)*2*math.Pi/12.5)), 2))
			sum += k
			if i > 10 {
				high, low = max(high, k), min(low, k)
			}
		}
		if high < .7 || low > .4 || sum/250 < .25 {
			t.Errorf("gain %v: speech goes from %.2f to %.2f, %.2f on average", gain, low, high, sum/250)
		}
		for range 50 {
			v.hear(room())
		}
		if v.now > .15 {
			t.Errorf("gain %v: %.2f a second after", gain, v.now)
		}
	}
}
