package audio

import (
	"math"

	"github.com/bruhautomation/openigor/internal/hw"
)

// talk is somebody's voice as it comes in from another device. Each piece is asked for when it is due, so whoever
// brings it can keep as much waiting as the network needs.
type talk struct {
	next func([]float32) bool // 20 ms at 16 kHz; false at the end
	done func(whole bool)
	in   [hw.Piece / 3]float32
	past [near]float32
}

const near = 16 // of 16 kHz, for each sample at 48 kHz

// between is what makes three samples of one, without the tones that were never said.
var between = func() (h [3][near]float32) {
	for p := range h {
		sum := 0.
		for k := range h[p] {
			t := float64(k) - near/2 + 1 - float64(p)/3
			v := .92
			if t != 0 {
				v = math.Sin(math.Pi*t*.92) / (math.Pi * t)
			}
			v *= .5 + .5*math.Cos(math.Pi*t/(near/2+.5))
			h[p][k] = float32(v)
			sum += v
		}
		for k := range h[p] {
			h[p][k] /= float32(sum)
		}
	}
	return
}()

// add puts the next piece on both channels of mix, and says how strong it is. on is false at the end.
func (t *talk) add(mix []float32) (sum float64, on bool) {
	if !t.next(t.in[:]) {
		return 0, false
	}
	for i, v := range t.in {
		copy(t.past[:], t.past[1:])
		t.past[near-1] = v
		for p := range between {
			o := float32(0)
			for k, h := range between[p] {
				o += h * t.past[k]
			}
			j := 2 * (3*i + p)
			mix[j] += o
			mix[j+1] += o
			sum += 2 * float64(o) * float64(o)
		}
	}
	return sum, true
}

// stopped tells that something else took its place.
func (t *talk) stopped() {
	if t != nil && t.done != nil {
		go t.done(false)
	}
}
