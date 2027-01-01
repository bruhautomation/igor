package audio

import (
	"math"
	"sync"
	"time"
)

// Loose is music from somebody whose clock is not ours, such as a phone: it comes as it comes. A little of it is
// kept waiting, and it plays a trace faster or slower so that this stays about the same.
type Loose struct {
	mu    sync.Mutex
	on    bool
	hz    int
	buf   []float32 // both channels
	at    float64   // where in buf it plays, in samples of one channel
	goes  bool      // enough is there
	level float64   // how much waits, on average, in seconds
	bend  float64
}

const (
	cushion = .12 // seconds kept waiting
	flood   = .6
	taps    = 16
	phases  = 256
)

// kernels are how the values between two samples are found: a short filter for each place between them.
var kernels = func() (k [phases + 1][taps]float32) {
	for p := range k {
		sum := 0.
		var row [taps]float64
		for i := range row {
			x := float64(i) - taps/2 + 1 - float64(p)/phases
			w := .5 + .5*math.Cos(math.Pi*x/(taps/2+1))
			row[i] = w * .94
			if x != 0 {
				row[i] = w * math.Sin(math.Pi*x*.94) / (math.Pi * x)
			}
			sum += row[i]
		}
		for i := range row {
			k[p][i] = float32(row[i] / sum)
		}
	}
	return k
}()

// Begin and End are the beginning and the end of music.
func (l *Loose) Begin() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.on, l.buf, l.at, l.goes, l.level, l.bend = true, l.buf[:0], taps, false, cushion, 1
}

func (l *Loose) End() { l.mu.Lock(); l.on, l.buf = false, l.buf[:0]; l.mu.Unlock() }

// Late is how long after it came sound is played.
func (l *Loose) Late() time.Duration { return time.Duration(cushion * float64(time.Second)) }

// Put adds sound, in two channels.
func (l *Loose) Put(pcm []int16, hz int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.on {
		return
	}
	if hz != l.hz {
		l.hz, l.buf, l.at, l.goes = hz, l.buf[:0], taps, false
	}
	if len(l.buf) == 0 {
		l.buf = append(l.buf, make([]float32, 2*taps)...)
	}
	for _, v := range pcm {
		l.buf = append(l.buf, float32(v))
	}
	if over := float64(len(l.buf)/2) - l.at - flood*float64(hz); over > 0 { // far too much: what is old goes
		l.at += over + (flood-cushion)*float64(hz)
	}
}

// Fill gives what is to be heard now, and says whether music plays.
func (l *Loose) Fill(p []int16, _ time.Time) bool {
	clear(p)
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.on {
		return false
	}
	if l.hz == 0 {
		return true
	}
	have := (float64(len(l.buf)/2) - l.at) / float64(l.hz)
	if !l.goes {
		if have < cushion {
			return true
		}
		l.goes, l.level = true, have
	}
	l.level += (have - l.level) * .01
	l.bend += (1 + max(-.004, min(.004, (l.level-cushion)*.05)) - l.bend) * .02
	step := float64(l.hz) / 48000 * l.bend
	for i := 0; i < len(p); i += 2 {
		n := int(l.at)
		if n+taps/2+1 > len(l.buf)/2 { // it ran dry
			l.goes = false
			break
		}
		k := &kernels[int((l.at-float64(n))*phases+.5)]
		var a, b float32
		s := l.buf[2*(n-taps/2+1):]
		s = s[:2*taps]
		for j, w := range k {
			a += w * s[2*j]
			b += w * s[2*j+1]
		}
		p[i], p[i+1] = clip(a), clip(b)
		l.at += step
	}
	if drop := int(l.at) - taps; drop > 2048 {
		l.buf = l.buf[:copy(l.buf, l.buf[2*drop:])]
		l.at -= float64(drop)
	}
	return true
}

func clip(v float32) int16 { return int16(max(-32768, min(32767, math.Round(float64(v))))) }

// Either is the first of several that plays.
type Either []Timed

func (e Either) Fill(p []int16, at time.Time) bool {
	for _, t := range e {
		if t.Fill(p, at) {
			return true
		}
	}
	return false
}
