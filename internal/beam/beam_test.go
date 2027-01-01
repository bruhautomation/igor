package beam

import (
	"math"
	"math/rand/v2"
	"testing"
)

// Before it knows better, and while nothing is new, what comes out is the plain average, whole and a little later.
func TestPlain(t *testing.T) {
	for _, n := range []int{2, 3, 7} {
		b, r := New(n), rand.New(rand.NewPCG(1, 2))
		b.Hold(true)
		in, want, got := make([][]float32, n), make([]float32, 4800), make([]float32, 4800)
		for m := range in {
			in[m] = make([]float32, len(want))
			for i := range want {
				in[m][i] = float32(r.NormFloat64())
				want[i] += in[m][i] / float32(n)
			}
		}
		b.Process(in, got)
		for i := 2 * size; i < len(got); i++ {
			if d := math.Abs(float64(got[i] - want[i-Delay])); d > 1e-4 {
				t.Fatalf("%d microphones: sample %d is %v, not %v", n, i, got[i], want[i-Delay])
			}
		}
	}
	if New(1) != nil || New(most+1) != nil {
		t.Error("a beam of one microphone, or of too many")
	}
}

// from is a sound that comes from an angle, as a ring of microphones hears it: whole waves, each later by its way.
func from(r *rand.Rand, angle float64, at [][2]float64, n int, loud func(i int) float64) [][]float32 {
	type wave struct{ w, p float64 }
	var all []wave
	for range 25 {
		all = append(all, wave{2 * math.Pi * (300 + 5500*r.Float64()) / 16000, 7 * r.Float64()})
	}
	out := make([][]float32, len(at))
	for m, p := range at {
		late := (p[0]*math.Cos(angle) + p[1]*math.Sin(angle)) / 343 * 16000
		out[m] = make([]float32, n)
		for i := range out[m] {
			l := loud(i)
			if l == 0 {
				continue
			}
			v := 0.
			for _, w := range all {
				v += math.Sin(w.w*(float64(i)+late) + w.p)
			}
			out[m][i] = float32(l * v)
		}
	}
	return out
}

// noise is how much of got is not the voice, in decibels below it, whatever the voice's level has become.
func noise(got, voice []float32) float64 {
	var gv, vv, gg float64
	for i, v := range voice {
		gv, vv, gg = gv+float64(got[i])*float64(v), vv+float64(v)*float64(v), gg+float64(got[i])*float64(got[i])
	}
	is := gv * gv / vv
	return 10 * math.Log10(is/(gg-is))
}

// A voice that speaks up is heard over a noise that was there before, far better than the average hears it: also
// while it is held, and also when a microphone is dead, be it the one that it goes by.
func TestVoice(t *testing.T) {
	ring := [][2]float64{{0, 0}}
	for i := range 6 {
		s, c := math.Sincos(float64(i) * math.Pi / 3)
		ring = append(ring, [2]float64{.036 * c, .036 * s})
	}
	square := [][2]float64{{.03, .03}, {-.03, .03}, {-.03, -.03}, {.03, -.03}}
	const second, n = 16000, 5 * 16000
	for _, c := range []struct {
		name string
		at   [][2]float64
		dead int
		hold bool
		more float64
	}{{"two", square[:2], -1, false, 6}, {"square", square, -1, false, 8}, {"ring", ring, -1, false, 8}, {"ring, held", ring, -1, true, 8}, {"ring, one dead", ring, 2, false, 8}, {"ring, its own dead", ring, 6, false, 8}} {
		r := rand.New(rand.NewPCG(3, 4))
		voice := from(r, .4, c.at, n, func(i int) float64 {
			if i < 3*second {
				return 0
			}
			return 1
		})
		in := from(r, 2.3, c.at, n, func(int) float64 { return .7 })
		for m := range in {
			for i := range in[m] {
				if in[m][i] += voice[m][i] + float32(r.NormFloat64()*.05); m == c.dead {
					in[m][i] = 0
				}
			}
		}
		b, got, plain := New(len(c.at)), make([]float32, n), make([]float32, n)
		for i := 0; i < n; i += 320 {
			piece := make([][]float32, len(in))
			for m := range in {
				piece[m] = in[m][i : i+320]
				for j, v := range piece[m] {
					plain[i+j] += v
				}
			}
			b.Hold(c.hold && i > 3*second+second*3/4)
			b.Process(piece, got[i:i+320])
		}
		at := 4 * second
		// the voice is as the microphone it goes by hears it
		one := noise(plain[at:n-Delay], voice[b.ref][at:n-Delay])
		is := noise(got[at+Delay:], voice[b.ref][at:n-Delay])
		t.Logf("%s: %.1f dB with the beam, %.1f dB with the average", c.name, is, one)
		if is < one+c.more {
			t.Errorf("%s: %.1f dB with the beam, %.1f dB with the average", c.name, is, one)
		}
		if b.ref == c.dead {
			t.Errorf("%s: it goes by a dead microphone", c.name)
		}
	}
}

func BenchmarkBeam(b *testing.B) { // 20 ms with seven microphones
	s, in, out, x := New(7), make([][]float32, 7), make([]float32, 320), uint32(1)
	for m := range in {
		in[m] = make([]float32, 320)
	}
	for b.Loop() {
		for m := range in {
			for i := range in[m] {
				x = x*1664525 + 1013904223
				in[m][i] = float32(int32(x)) / (1 << 31) * float32(1+s.seen/20%2*3)
			}
		}
		s.Process(in, out)
	}
}
