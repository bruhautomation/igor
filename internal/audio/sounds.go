package audio

import (
	"math"

	"github.com/bruhautomation/openigor/internal/hw"
)

// The device's own sounds are made here: soft bells, a little off, as he is.

type note struct{ hz, at, long, loud float64 }

// drop is a drop of water: a short tone that rises.
func drop(total, from, to, long, loud float64) []int16 {
	out, w := make([]float64, int(total*hw.Rate)), 0.
	for i := range out {
		t := float64(i) / hw.Rate
		w += 2 * math.Pi * (from + (to-from)*min(t/(long*2), 1)) / hw.Rate
		out[i] = loud * math.Exp(-t/long) * min(t/.003, 1) * math.Sin(w)
	}
	return both(out)
}

func bells(total float64, notes ...note) []int16 {
	out := make([]float64, int(total*hw.Rate))
	for _, n := range notes {
		from := int(n.at * hw.Rate)
		for i := from; i < len(out); i++ {
			t := float64(i-from) / hw.Rate
			if t > n.long*5 {
				break
			}
			env := math.Exp(-t/n.long) * min(t/.004, 1)
			w := 2 * math.Pi * n.hz * t
			out[i] += n.loud * env * (math.Sin(w) + .32*math.Sin(2.01*w)*math.Exp(-t/n.long*1.5) + .14*math.Sin(3.98*w)*math.Exp(-t/n.long*3))
		}
	}
	return both(out)
}

// both makes it the same on the left and the right, and ends it softly.
func both(out []float64) []int16 {
	b := make([]int16, 2*len(out))
	fade := hw.Rate / 100
	for i, v := range out {
		v *= min(float64(len(out)-i)/float64(fade), 1)
		s := int16(max(min(v, .95), -.95) * 32000)
		b[2*i], b[2*i+1] = s, s
	}
	return b
}

var (
	// Heard says that he listens now; Done that he has it; Sorry that it went wrong.
	Heard = bells(.42, note{587.3, 0, .09, .22}, note{880, .085, .12, .24})
	Done  = bells(.36, note{880, 0, .07, .15}, note{698.5, .075, .1, .15})
	Sorry = bells(.6, note{330, 0, .14, .24}, note{277.2, .16, .18, .24})
	// Ring is a timer's: four notes and a rest.
	Ring = bells(1.9, note{659.3, 0, .16, .3}, note{880, .16, .16, .3}, note{784, .32, .16, .3}, note{1046.5, .48, .3, .34})
	// Call is the intercom's: two notes, twice, and a rest.
	Call = bells(2.6, note{587.3, 0, .2, .24}, note{740, .2, .24, .24}, note{587.3, .7, .2, .2}, note{740, .9, .24, .2})
	// Taps are what a touch may sound like, by the setting sound.tap.
	Taps = map[string][]int16{
		"click": bells(.03, note{1900, 0, .0035, .16}),
		"soft":  bells(.08, note{330, 0, .013, .22}),
		"wood":  bells(.05, note{760, 0, .006, .2}, note{2060, 0, .0025, .1}),
		"drop":  drop(.09, 480, 1150, .018, .17),
		"glass": bells(.2, note{2349, 0, .032, .06}, note{3520, 0, .018, .025}),
	}
	// Hello is the first start's: two soft notes.
	Hello = bells(1.6, note{392, 0, .5, .5}, note{587.3, .16, .9, .5})
)
