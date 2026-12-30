// Package lights says with a ring, a bar or a single light what a screen would say with a picture. It
// knows how many lights there are and nothing else of the device.
package lights

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"github.com/bruhautomation/openigor/internal/hw"
	"github.com/bruhautomation/openigor/internal/voice"
)

// State is what there is to show.
type State struct {
	Phase   voice.Phase
	Ringing bool
	Muted   bool
	Lost    bool // Home Assistant is not there
	Color   [3]uint8
	Bright  float64 // 0 to 1; 0 is off, but for what must be seen
}

// Lights shows it.
type Lights struct {
	Ring  hw.Ring
	Level func() float64 // how loud it is, 0 to 1

	mu     sync.Mutex
	is     State
	since  time.Time
	volume float64
	till   time.Time // the volume is shown until then
	wake   chan struct{}
	round  float64
}

// Setup makes it ready to run.
func (l *Lights) Setup() { l.wake, l.since = make(chan struct{}, 1), time.Now() }

func (l *Lights) poke() {
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

// Is says what to show from now on.
func (l *Lights) Is(f func(*State)) {
	l.mu.Lock()
	was := l.is
	f(&l.is)
	if was.Phase != l.is.Phase || was.Ringing != l.is.Ringing {
		l.since = time.Now()
	}
	l.mu.Unlock()
	l.poke()
}

// Volume shows how loud it was set, 0 to 1, for a moment.
func (l *Lights) Volume(v float64) {
	l.mu.Lock()
	l.volume, l.till = v, time.Now().Add(1500*time.Millisecond)
	l.mu.Unlock()
	l.poke()
}

// Run shows until ctx is done, and then puts the lights out. Lights that stand still take no work.
func (l *Lights) Run(ctx context.Context) {
	n := l.Ring.Count()
	was := make([][3]uint8, n)
	first, failed := true, false
	for {
		now := time.Now()
		l.mu.Lock()
		s, t := l.is, now.Sub(l.since).Seconds()
		v := -1.
		if now.Before(l.till) {
			v = l.volume
		}
		l.mu.Unlock()
		level := 0.
		if s.Phase == voice.Replying || s.Phase == voice.Listening {
			level = l.Level()
		}
		is, wait := Frame(s, v, t, level, n)
		if first || !same(is, was) {
			if err := l.Ring.Set(is); err != nil && !failed {
				failed = true
				slog.Warn("The lights could not be set", "err", err)
			} else if err == nil {
				failed = false
			}
			copy(was, is)
			first = false
		}
		var tick <-chan time.Time
		if v >= 0 {
			wait = min(wait, 100*time.Millisecond)
		}
		if wait < time.Hour {
			tick = time.After(wait)
		}
		select {
		case <-ctx.Done():
			_ = l.Ring.Set(make([][3]uint8, n))
			return
		case <-l.wake:
		case <-tick:
		}
	}
}

func same(a, b [][3]uint8) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

const still, moving = time.Hour, 33 * time.Millisecond

var red = [3]uint8{255, 24, 12}

// Frame is what n lights show at t seconds into a state, and how long that stays right. volume is -1
// unless it is being set. The first light is the one at the front.
func Frame(s State, volume, t, level float64, n int) ([][3]uint8, time.Duration) {
	out := make([][3]uint8, n)
	if n == 0 {
		return out, still
	}
	put := func(i int, c [3]uint8, k float64) {
		k = min(max(k, 0), 1) * s.Bright
		k *= k // the eye sees the square root
		for j := range c {
			out[i][j] = uint8(math.Round(float64(c[j]) * k))
		}
	}
	all := func(c [3]uint8, k float64) {
		for i := range out {
			put(i, c, k)
		}
	}
	// away is how far a light is from a place on the ring, 0 to 1 at the opposite side.
	away := func(i int, at float64) float64 {
		d := math.Abs(math.Mod(float64(i)/float64(n)-at, 1))
		return 2 * min(d, 1-d)
	}
	switch {
	case s.Ringing:
		s.Bright = max(s.Bright, .4)
		all(s.Color, .25+.75*(.5+.5*math.Cos(2*math.Pi*t)))
		return out, moving
	case volume >= 0:
		s.Bright = max(s.Bright, .25)
		lit := volume * float64(n)
		for i := range out {
			put(i, s.Color, min(max(lit-float64(i), 0), 1))
		}
		return out, still
	case s.Phase == voice.Listening:
		// It gathers at the front and then breathes with the voice.
		in := min(t/.3, 1)
		for i := range out {
			put(i, s.Color, min((1-away(i, 0)*(1-in*.75))*in, 1)*(.55+.45*min(level*1.6, 1)))
		}
		return out, moving
	case s.Phase == voice.Thinking:
		at := math.Mod(t*.8, 1)
		for i := range out {
			k := 1 - away(i, at)
			if n < 3 {
				k = .5 + .5*math.Sin(t*5)
			}
			put(i, s.Color, .12+.88*k*k*k)
		}
		return out, moving
	case s.Phase == voice.Replying:
		all(s.Color, .35+.65*min(level*1.4, 1))
		return out, moving
	case s.Muted:
		s.Bright = max(s.Bright*.5, .18) // that nobody listens is always to be seen
		all(red, 1)
		return out, still
	case s.Lost:
		put(0, [3]uint8{255, 120, 0}, .5)
		return out, still
	}
	return out, still
}
