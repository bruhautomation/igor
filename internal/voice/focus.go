package voice

import (
	"math"

	"github.com/bruhautomation/igor/internal/beam"
	"github.com/bruhautomation/igor/internal/hw"
)

// focus has several microphones listen as one: see package beam. While the device makes sound itself it stands aside,
// because the echo canceller has to know the way from the speaker to what it listens to, and that way changes whenever
// the beam does.
type focus struct {
	mic  hw.Array // nil where there is only one
	beam *beam.Beam
	on   bool    // the beam is what is heard now
	warm int     // for how many pieces it has been at work: it looks at more than one at a time
	out  []int16 // what turn gives
	got  []float32
	late []int16 // the plain sound, held back for as long as the beam takes
}

// Several says whether that is more than one microphone that can be told apart.
func Several(m hw.Mic) bool {
	a, is := m.(hw.Array)
	return is && a.Count() > 1
}

func newFocus(m hw.Mic) *focus {
	f := &focus{}
	if Several(m) {
		a := m.(hw.Array)
		if f.beam = beam.New(a.Count()); f.beam != nil {
			f.mic = a
			f.late = make([]int16, beam.Delay)
		}
	}
	return f
}

func (f *focus) count() int {
	if f.mic == nil {
		return 1
	}
	return f.mic.Count()
}

// listen lets a test add to what was heard, and every microphone hear that too.
func (f *focus) listen(b []int16, add func([]int16)) {
	if f.mic == nil {
		add(b)
		return
	}
	f.out = append(f.out[:0], b...)
	add(b)
	for i, was := range f.out {
		if d := float32(int(b[i]) - int(was)); d != 0 {
			for _, e := range f.mic.Each() {
				e[i] += d
			}
		}
	}
}

// turn takes the plain sound and gives what to listen to. want is whether the owner wants the beam, still whether the
// device is silent, and hold keeps the beam on whoever speaks.
func (f *focus) turn(in []int16, want, still, hold bool) []int16 {
	if f.mic == nil {
		return in
	}
	n := len(in)
	f.late = append(f.late, in...)
	f.out = append(f.out[:0], f.late[:n]...)
	f.late = f.late[:copy(f.late, f.late[n:])]
	run := want && still
	if !run && !f.on {
		f.warm = 0
		return f.out
	}
	f.warm++
	to := run && f.warm > 2
	if len(f.got) != n {
		f.got = make([]float32, n)
	}
	f.beam.Hold(hold || !run)
	f.beam.Process(f.mic.Each(), f.got)
	for i, v := range f.got {
		k := float32(0)
		if to {
			k = 1
		}
		if to != f.on { // from one to the other without a click
			k += (1 - 2*k) * (1 - float32(i+1)/float32(n))
		}
		if k > 0 {
			f.out[i] = int16(max(min(k*v+(1-k)*float32(f.out[i]), math.MaxInt16), math.MinInt16))
		}
	}
	f.on = to
	return f.out
}
