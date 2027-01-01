// Package beam makes one good microphone out of several poor ones. It learns how the room sounds between the
// microphones when nobody speaks to the device, a television in the corner for one, and how the voice that speaks up
// now arrives at each of them. From both it finds, for each pitch, the mix that keeps that voice as it is and lets the
// least of the room through: the MVDR beamformer, with the voice's way in found from what is new in the room, so that
// nobody has to measure where the microphones sit.
//
// Just adding the microphones up, which is what comes out before it knows better, loses a voice's upper half: a ring
// as wide as a hand hears one side of a consonant while the other side hears its opposite.
package beam

import (
	"math"
	"math/cmplx"
	"slices"
)

const (
	size = 512 // samples looked at together
	// Hop is how many samples a step is. What goes into Process is a whole number of them.
	Hop  = 160
	bins = size/2 + 1
	// Delay is how many samples later sound comes out than it went in.
	Delay = size - Hop

	second = 16000 / Hop // steps
	behind = second      // the room is learnt from what is this old, so that a word is not taken for the room
	most   = 16          // microphones

	roomFor = 3.  // seconds over which the room is learnt
	nowFor  = .25 // and what is new in it
	need    = 1.5 // how much louder than the room that has to be, to be listened to
	load    = .01 // how far the microphones are trusted to be alike: less means more noise of their own
	keep    = .64 // how much of the weights stays from one time to the next
)

// Beam is for one set of microphones.
type Beam struct {
	n    int
	win  [size]float32
	back [size]float32 // the same for the way back
	tw   [size / 2]complex64
	rev  [size]int
	in   [][]float32 // the last size samples of each microphone
	out  [size]float32
	spec [][]complex64 // what each microphone hears now, by bin, and microphone in that
	past [][]complex64 // the same for the last second: behind steps of bins times n
	at   int
	seen int

	room  [][]complex64 // by bin: how the microphones go together in the room, n times n
	now   [][]complex64 // and now
	mix   [][]complex64 // the weights, by bin
	plain []complex64   // and those of the plain average
	hold  bool
	ref   int         // the microphone whose voice is kept as it is
	loud  []float32   // how much each of them gives
	a, b  []complex64 // to work in
	buf   [size]complex64
}

// New is for n microphones, at 16000 samples a second. nil for fewer than two, or for more than it can take.
func New(n int) *Beam {
	if n < 2 || n > most {
		return nil
	}
	b := &Beam{n: n}
	hann := func(i int) float64 { return .5 - .5*math.Cos(2*math.Pi*(float64(i)+.5)/size) }
	for i := range b.win {
		b.win[i] = float32(math.Sqrt(hann(i)))
		sum := 0.
		for j := i % Hop; j < size; j += Hop {
			sum += hann(j)
		}
		b.back[i] = float32(math.Sqrt(hann(i)) / sum / size) // so that the steps add up to what went in
	}
	for i := range b.tw {
		b.tw[i] = complex64(cmplx.Exp(complex(0, -2*math.Pi*float64(i)/size)))
	}
	for i := 1; i < size; i++ {
		b.rev[i] = b.rev[i>>1]>>1 | i&1*(size/2)
	}
	grid := func(w int) [][]complex64 {
		all, g := make([]complex64, bins*w), make([][]complex64, bins)
		for k := range g {
			g[k] = all[k*w : (k+1)*w : (k+1)*w]
		}
		return g
	}
	b.spec, b.room, b.now, b.mix = grid(n), grid(n*n), grid(n*n), grid(n)
	b.past = make([][]complex64, behind)
	for i := range b.past {
		b.past[i] = make([]complex64, bins*n)
	}
	b.in = make([][]float32, n)
	for i := range b.in {
		b.in[i] = make([]float32, size)
	}
	for range n {
		b.plain = append(b.plain, complex(1/float32(n), 0))
	}
	for k := range b.mix {
		copy(b.mix[k], b.plain)
	}
	b.a, b.b = make([]complex64, n*n), make([]complex64, n*n)
	b.ref, b.loud = n-1, make([]float32, n)
	return b
}

// Hold keeps the beam where it is, while somebody is being listened to: the voice that said the wake word goes on
// being the one that is heard, however long it speaks.
func (b *Beam) Hold(on bool) { b.hold = on }

// Process takes the same stretch of each microphone and puts what they hear together into out.
func (b *Beam) Process(in [][]float32, out []float32) {
	for at := 0; at+Hop <= len(out); at += Hop {
		for m, s := range b.in {
			copy(s, s[Hop:])
			copy(s[size-Hop:], in[m][at:at+Hop])
		}
		b.step()
		copy(out[at:at+Hop], b.out[:Hop])
		copy(b.out[:], b.out[Hop:])
		clear(b.out[size-Hop:])
	}
}

func (b *Beam) step() {
	n := b.n
	// Two microphones go through one transform, as its real and its imaginary part.
	for m := 0; m < n; m += 2 {
		one := b.in[m]
		if m+1 < n {
			two := b.in[m+1]
			for i, w := range b.win {
				b.buf[b.rev[i]] = complex(one[i]*w, two[i]*w)
			}
		} else {
			for i, w := range b.win {
				b.buf[b.rev[i]] = complex(one[i]*w, 0)
			}
		}
		b.fft()
		for k := range bins {
			p, q := b.buf[k], b.buf[(size-k)%size]
			q = complex(real(q), -imag(q))
			b.spec[k][m] = (p + q) / 2
			if m+1 < n {
				d := p - q
				b.spec[k][m+1] = complex(imag(d)/2, -real(d)/2)
			}
		}
	}
	old := b.past[b.at]
	if !b.hold {
		b.learn(old)
		for k, s := range b.spec {
			copy(old[k*n:], s)
		}
		b.at = (b.at + 1) % behind
		b.seen++
	}

	for k, s := range b.spec {
		v := complex64(0)
		for m, w := range b.mix[k] {
			v += w * s[m]
		}
		if k == 0 || k == size/2 {
			v = complex(real(v), 0)
		}
		// The inverse is the same transform on the conjugates, and only the real part is wanted.
		b.buf[b.rev[k]] = complex(real(v), -imag(v))
		if k > 0 && k < size/2 {
			b.buf[b.rev[size-k]] = v
		}
	}
	b.fft()
	for i, w := range b.back {
		b.out[i] += real(b.buf[i]) * w
	}
}

func (b *Beam) fft() {
	a := &b.buf
	for half := 1; half < size; half *= 2 {
		stride := size / 2 / half
		for i := 0; i < size; i += 2 * half {
			p, q := a[i:i+half], a[i+half:i+2*half]
			for k := range p {
				w, y := b.tw[k*stride], q[k]
				v := complex(real(w)*real(y)-imag(w)*imag(y), real(w)*imag(y)+imag(w)*real(y))
				u := p[k]
				p[k], q[k] = u+v, u-v
			}
		}
	}
}

// learn brings what is known up to date.
func (b *Beam) learn(old []complex64) {
	n := b.n
	slow := float32(1 / min(float64(max(b.seen-behind, 0)/2+1), roomFor*second/2))
	fast := float32(1 / (nowFor * second / 2))
	if b.seen >= 2*behind && b.seen%second == 0 {
		b.pick()
	}
	for k := b.seen % 2; k < bins; k += 2 { // every other step is enough for a bin, and every fourth for its weights
		s := b.spec[k]
		room, now := b.room[k], b.now[k]
		gather(now, s, fast)
		if b.seen < behind {
			continue
		}
		gather(room, old[k*n:(k+1)*n], slow)
		if b.seen < 2*behind || k%4 != b.seen%4 {
			continue
		}
		b.aim(k)
	}
}

// pick finds the microphone to go by: one that is as loud as most are, for one may be covered or broken. It is asked
// only when the one it has is far from the others, so that it does not move about.
func (b *Beam) pick() {
	for m := range b.loud {
		sum := float32(0)
		for k := bins / 16; k < bins/2; k++ {
			sum += real(b.room[k][m*b.n+m])
		}
		b.loud[m] = sum
	}
	all := slices.Clone(b.loud)
	slices.Sort(all)
	if mid, is := all[b.n/2], b.loud[b.ref]; is < mid/8 || is > mid*8 {
		b.ref = slices.Index(b.loud, mid)
	}
}

// gather moves a covariance towards x times itself.
func gather(r, x []complex64, by float32) {
	n := len(x)
	for i, p := range x {
		row := r[i*n : i*n+n]
		for j := i; j < n; j++ {
			q := x[j]
			v := complex(real(p)*real(q)+imag(p)*imag(q), imag(p)*real(q)-real(p)*imag(q))
			row[j] += complex(by*(real(v)-real(row[j])), by*(imag(v)-imag(row[j])))
		}
	}
}

// aim finds the weights of one bin.
func (b *Beam) aim(k int) {
	n := b.n
	room, now, l := b.room[k], b.now[k], b.a
	tr, tn := float32(0), float32(0)
	for i := range n {
		tr += real(room[i*n+i])
		tn += real(now[i*n+i])
	}
	if tr < 1e-12 {
		return
	}
	if tn < need*tr { // nothing is new here
		return
	}
	// the Cholesky factor of the room
	least := tr / float32(n) * load
	for i := range n {
		for j := 0; j <= i; j++ {
			v := room[j*n+i]
			v = complex(real(v), -imag(v)) // the lower half
			if i == j {
				v += complex(least, 0)
			}
			for m := range j {
				p, q := l[i*n+m], l[j*n+m]
				v -= p * complex(real(q), -imag(q))
			}
			if i == j {
				l[i*n+i] = complex(float32(math.Sqrt(float64(max(real(v), least*.01)))), 0)
			} else {
				l[i*n+j] = v / complex(real(l[j*n+j]), 0)
			}
		}
	}
	// room^-1 * (now - room): column by column, for the trace and for the mean of the columns
	trace := float32(0)
	w, x := b.b[:n], b.b[n:2*n]
	for c := range n {
		for i := range n {
			var v complex64
			if i <= c {
				v = now[i*n+c] - room[i*n+c]
			} else {
				v = now[c*n+i] - room[c*n+i]
				v = complex(real(v), -imag(v))
			}
			for m := range i {
				v -= l[i*n+m] * x[m]
			}
			x[i] = v / complex(real(l[i*n+i]), 0)
		}
		for i := n - 1; i >= 0; i-- {
			v := x[i]
			for m := i + 1; m < n; m++ {
				q := l[m*n+i]
				v -= complex(real(q), -imag(q)) * x[m]
			}
			x[i] = v / complex(real(l[i*n+i]), 0)
		}
		trace += real(x[c])
		if c == b.ref {
			copy(w, x)
		}
	}
	if trace < .1 {
		return
	}
	for i, v := range w {
		v = complex(real(v)/trace, -imag(v)/trace)
		o := b.mix[k][i]
		b.mix[k][i] = complex(keep*real(o)+(1-keep)*real(v), keep*imag(o)+(1-keep)*imag(v))
	}
}
