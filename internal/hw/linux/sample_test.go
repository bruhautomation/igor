package linux

import (
	"math"
	"testing"
)

func TestFormats(t *testing.T) {
	for _, f := range []Format{S16, S24in3, S32, S24low} {
		b := make([]byte, 4)
		for _, v := range []float32{0, .5, -.5, 1, -1, .001, -.001} {
			f.put(b, v)
			if got := f.value(b[:f.bytes()]); math.Abs(float64(got-v)) > 1./30000 {
				t.Errorf("%s: %v came back as %v", f, v, got)
			}
		}
	}
	// A quiet 24-bit sample, as the chips send it.
	if v := S24in3.value([]byte{0xff, 0xff, 0xff}); v != -1./(1<<23) {
		t.Error("the smallest negative one is", v)
	}
	if v := S24low.value([]byte{0xff, 0xff, 0xff, 0x00}); v != -1./(1<<23) {
		t.Error("with the top byte empty it is", v)
	}
}

func tone(hz float64, rate, n int) []float32 {
	b := make([]float32, n)
	for i := range b {
		b[i] = float32(math.Sin(2 * math.Pi * hz * float64(i) / float64(rate)))
	}
	return b
}

func loud(b []float32) float64 {
	s := 0.
	for _, v := range b {
		s += float64(v) * float64(v)
	}
	return math.Sqrt(s / float64(len(b)) * 2)
}

// Speech goes through a change of rate as it was, what the lower rate cannot hold does not, and
// pieces give what the whole gives.
func TestRates(t *testing.T) {
	for _, by := range []int{2, 3, 6} {
		const low = 16000
		for hz, want := range map[float64]float64{300: 1, 3000: 1, 6000: 1, 9500: 0, 12000: 0} {
			if hz >= float64(low*by)/2 {
				continue
			}
			in := tone(hz, low*by, low*by/4)
			whole := newSieve(by).down(in, nil)
			if got := loud(whole[100:]); math.Abs(got-want) > .03 {
				t.Errorf("down by %d, %v Hz: %.3f, want %v", by, hz, got, want)
			}
			s, pieces := newSieve(by), []float32(nil)
			for i := 0; i < len(in); i += 137 {
				pieces = s.down(in[i:min(i+137, len(in))], pieces)
			}
			if len(pieces) != len(whole) || len(whole) != len(in)/by {
				t.Fatalf("down by %d: %d and %d samples of %d", by, len(pieces), len(whole), len(in))
			}
			for i := range whole {
				if whole[i] != pieces[i] {
					t.Fatalf("down by %d: sample %d differs in pieces", by, i)
				}
			}
		}
		in := tone(3000, low, low/4)
		s, out := newSieve(by), []float32(nil)
		for i := 0; i < len(in); i += 320 {
			out = s.up(in[i:min(i+320, len(in))], out)
		}
		if len(out) != len(in)*by {
			t.Fatalf("up by %d: %d of %d", by, len(out), len(in))
		}
		want := tone(3000, low*by, len(out))
		worst := 0.
		for i := 200 * by; i < len(out); i++ {
			worst = max(worst, math.Abs(float64(out[i]-want[i-reach*by])))
		}
		if worst > .02 {
			t.Errorf("up by %d: off by %.3f", by, worst)
		}
	}
}

func TestWire(t *testing.T) {
	for _, w := range []Wire{{Format: "s20"}, {Rate: 44100}, {Channels: 4, Use: []int{4}}, {Buffer: [2]int{4096, 512}}} {
		if w.Check(16000) == nil {
			t.Errorf("%+v passed", w)
		}
	}
	for _, w := range []Wire{{}, {Format: S24in3, Channels: 9, Use: []int{0, 6}}, {Format: S32, Rate: 96000, Channels: 4}} {
		if err := w.Check(16000); err != nil {
			t.Error(err)
		}
	}
}

// Each microphone of several is told apart, at the device's rate and at a higher one, and together they give their
// average. A channel that is no microphone is left out.
func TestArray(t *testing.T) {
	for _, by := range []int{1, 6} {
		m := &mic{wire: Wire{Format: S32, Rate: 16000 * by, Channels: 3, Use: []int{0, 2}}, gain: 1, ears: make([]ear, 2), each: make([][]float32, 2)}
		for i := range m.ears {
			m.ears[i].sieve = newSieve(by)
		}
		a, z := tone(500, 16000*by, 3200*by), tone(1500, 16000*by, 3200*by)
		raw := make([]byte, 12*len(a))
		for i := range a {
			S32.put(raw[12*i:], a[i]/2)
			S32.put(raw[12*i+4:], .9)
			S32.put(raw[12*i+8:], z[i]/4)
		}
		for ; len(raw) > 0; raw = raw[min(len(raw), 12*160*by):] {
			m.unpack(raw[:min(len(raw), 12*160*by)])
		}
		b := make([]int16, 3200)
		m.take(b)
		one, two := loud(m.Each()[0][200:])/32768, loud(m.Each()[1][200:])/32768
		if math.Abs(one-.5) > .02 || math.Abs(two-.25) > .02 || m.waiting() != 0 || m.Count() != 2 {
			t.Errorf("at %d times the rate they give %.3f and %.3f", by, one, two)
		}
		for i, v := range b {
			if want := (m.Each()[0][i] + m.Each()[1][i]) / 2; math.Abs(float64(float32(v)-want)) > 1 {
				t.Fatalf("sample %d is %d, not %v", i, v, want)
			}
		}
	}
}
