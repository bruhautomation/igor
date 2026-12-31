package audio

import (
	"math"
	"math/rand"
	"sync/atomic"

	"github.com/bruhautomation/openigor/internal/hw"
)

// What a touch sounds like: the keys of keyboards. A key is a short knock on something that rings for a few
// thousandths of a second: its small parts high, the case around it low. The better ones knock twice, going
// down and coming up.

type tone struct{ hz, long, loud float64 }

type knock struct {
	at, loud float64
	hard     float64 // how long the knock itself is: the shorter, the sharper
	tones    []tone
}

type key struct {
	long, loud float64
	knocks     []knock
}

// keys go by the setting sound.tap.
var keys = map[string]key{
	"clicky": {.05, .3, []knock{
		{0, 1, .0003, []tone{{2700, .0028, 1}, {4200, .0018, .8}, {1350, .004, .5}, {430, .007, .35}}},
		{.024, .42, .00025, []tone{{3300, .002, 1}, {4900, .0014, .7}, {1700, .003, .35}}},
	}},
	"tactile": {.055, .27, []knock{
		{0, 1, .0006, []tone{{1250, .0045, 1}, {2150, .003, .7}, {480, .009, .6}, {3300, .0012, .25}}},
		{.03, .28, .0005, []tone{{1700, .003, 1}, {2600, .002, .5}}},
	}},
	"thock": {.06, .34, []knock{
		{0, 1, .001, []tone{{340, .011, .8}, {610, .007, .9}, {1150, .0045, .9}, {2300, .002, .5}}},
		{.034, .16, .0008, []tone{{720, .005, 1}, {1300, .003, .6}}},
	}},
	"laptop": {.025, .15, []knock{
		{0, 1, .0005, []tone{{1900, .0018, 1}, {3000, .0012, .6}, {820, .003, .5}}},
	}},
	"typewriter": {.06, .3, []knock{
		{0, .55, .0005, []tone{{900, .005, 1}, {1600, .003, .7}}},
		{.012, 1, .0002, []tone{{3500, .0045, 1}, {2350, .009, .5}, {5300, .002, .5}, {620, .007, .4}}},
	}},
}

// press makes one press of a key. No two are the same, or a quick row of them would rattle like a machine.
func (k key) press(r *rand.Rand) []int16 {
	out := make([]float64, int(k.long*hw.Rate))
	pitch := 1 + .035*(2*r.Float64()-1)
	for _, n := range k.knocks {
		from := int((n.at + .0015*r.Float64()*min(n.at*100, 1)) * hw.Rate)
		hit := make([]float64, len(out)-from)
		for i := range hit {
			hit[i] = (r.NormFloat64() + 1) * math.Exp(-float64(i)/hw.Rate/n.hard)
		}
		one, top := make([]float64, len(hit)), 0.
		for _, t := range n.tones {
			w := 2 * math.Pi * t.hz * pitch * (1 + .015*(2*r.Float64()-1)) / hw.Rate
			q := math.Exp(-1 / (t.long * hw.Rate))
			y, y1, y2, most := make([]float64, len(hit)), 0., 0., 0.
			for i, x := range hit {
				if i > 1 {
					x -= hit[i-2] // nothing of it below the tone: a small speaker would only rattle
				}
				v := x + 2*q*math.Cos(w)*y1 - q*q*y2
				y2, y1, y[i] = y1, v, v
				most = max(most, math.Abs(v))
			}
			for i, v := range y {
				one[i] += v / most * t.loud
			}
		}
		for _, v := range one {
			top = max(top, math.Abs(v))
		}
		loud := k.loud * n.loud / top * math.Pow(10, .06*(2*r.Float64()-1))
		for i, v := range one {
			out[from+i] += v * loud
		}
	}
	return both(out)
}

// Taps are some presses of each key there is.
var Taps = func() map[string][][]int16 {
	r, all := rand.New(rand.NewSource(1)), map[string][][]int16{}
	for _, name := range []string{"clicky", "tactile", "thock", "laptop", "typewriter"} {
		for range 8 {
			all[name] = append(all[name], keys[name].press(r))
		}
	}
	return all
}()

var pressed atomic.Uint32

// Tap is the next press of a key, 0 to 1 loud; nil when there is no such key.
func Tap(name string, loud float64) []int16 {
	all := Taps[name]
	if all == nil {
		return nil
	}
	tap := all[pressed.Add(3)%uint32(len(all))]
	out := make([]int16, len(tap))
	for i, v := range tap {
		out[i] = int16(float64(v) * min(max(loud, 0), 1))
	}
	return out
}
