package audio

import (
	"math"
	"testing"

	"github.com/bruhautomation/openigor/internal/hw"
)

// A voice from another device comes out as strong as it came in, and with nothing beside it.
func TestTalk(t *testing.T) {
	for _, hz := range []float64{200, 1000, 3000, 6000} {
		n, k := 0, &talk{}
		k.next = func(p []float32) bool {
			for i := range p {
				p[i] = float32(8000 * math.Sin(2*math.Pi*hz*float64(n)/hw.MicRate))
				n++
			}
			return true
		}
		var all []float64
		for range 20 {
			mix := make([]float32, piece)
			if _, on := k.add(mix); !on {
				t.Fatal("it ended")
			}
			for i := 0; i < len(mix); i += 2 {
				all = append(all, float64(mix[i]))
			}
		}
		all = all[960:]
		var a, b, sum float64
		for i, v := range all {
			w := 2 * math.Pi * hz * float64(i) / hw.Rate
			a, b, sum = a+v*math.Cos(w), b+v*math.Sin(w), sum+v*v
		}
		tone := 2 * math.Hypot(a, b) / float64(len(all))
		rest := math.Sqrt(max(2*sum/float64(len(all))-tone*tone, 0))
		t.Logf("%.0f Hz: %.0f of 8000, and %.0f beside it", hz, tone, rest)
		if tone < 7000 || tone > 8400 || rest > 250 {
			t.Error("it is not the same")
		}
	}
	m := New(nil)
	told := make(chan bool, 1)
	m.Talker(func([]float32) bool { return true }, func(whole bool) { told <- whole })
	m.StopSpeech()
	if <-told {
		t.Error("it did not end by itself")
	}
}
