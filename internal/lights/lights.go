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
	"github.com/bruhautomation/openigor/internal/lights/start"
	"github.com/bruhautomation/openigor/internal/settings"
	"github.com/bruhautomation/openigor/internal/voice"
)

// Style is how something is shown: its movement and its color.
type Style struct {
	Show  string // steady, breathe, spin, wave, sparkle, pulse, flash, gather, voice, rainbow, front, off
	Color [3]uint8
}

// State is what there is to show, and how.
type State struct {
	Phase   voice.Phase
	Ringing bool
	Muted   bool
	Lost    bool // Home Assistant is not there

	Color                                  [3]uint8
	Bright                                 float64 // 0 to 1; 0 is off, but for what must be seen
	Dim                                    float64 // of the idle light, on its own
	Speed                                  float64 // 1 when not set
	Listen, Think, Reply, Ring, Mute, Idle Style
}

// Dress takes from the settings how everything is to look.
func (s *State) Dress(set *settings.Store, now time.Time) {
	main, _ := set.Color("lights.color")
	style := func(k string) Style {
		c, ok := set.Color(k + "_color")
		if !ok {
			c = main
		}
		return Style{set.Str(k), c}
	}
	s.Muted, s.Color, s.Bright, s.Dim = set.Is("voice.mute"), main, 0, 0
	s.Speed = map[string]float64{"slow": .5, "normal": 1, "fast": 1.7}[set.Str("lights.speed")]
	s.Listen, s.Think, s.Reply, s.Ring, s.Mute, s.Idle = style("lights.listen"), style("lights.think"), style("lights.reply"), style("lights.ring"), style("lights.mute"), style("lights.idle")
	if set.Is("lights.on") {
		s.Bright, s.Dim = set.Num("lights.bright")/100, set.Num("lights.idle_bright")/100
		if set.Night(now) {
			most := set.Num("lights.night") / 100
			s.Bright, s.Dim = min(s.Bright, most), min(s.Dim, most)
		}
	}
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
	here   time.Time // and that it is this one, until then
	on     time.Time // when the power came on, for as long as the start is shown
	ready  time.Time // when the device could answer
	wake   chan struct{}
	round  float64

	open, tries, erasing bool
	left                 float64
}

// Setup makes it ready to run.
func (l *Lights) Setup() { l.wake, l.since = make(chan struct{}, 1), time.Now() }

func (l *Lights) poke() {
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

// Start goes on with what the ring shows since the power came on, until Ready.
func (l *Lights) Start(on time.Time) { l.on = on }

// Ready says that the device can answer now.
func (l *Lights) Ready() {
	l.mu.Lock()
	if l.ready.IsZero() {
		l.ready = time.Now()
	}
	l.mu.Unlock()
	l.poke()
}

// starting is what the ring shows of the start, or nil when that is over: it ends for whatever there is to say.
func (l *Lights) starting(now time.Time, s State, busy bool, n int) [][3]uint8 {
	if l.on.IsZero() {
		return nil
	}
	if end := l.on.Add(start.Longest); l.ready.IsZero() && now.After(end) {
		l.ready = end
	}
	done := -1.
	if !l.ready.IsZero() {
		done = now.Sub(l.ready).Seconds()
	}
	f, over := start.Frame(s.Color, s.Bright, now.Sub(l.on).Seconds(), done, n)
	if over || busy || s.Phase != voice.Idle || s.Ringing || s.Muted || s.Bright <= 0 {
		l.on = time.Time{}
		return nil
	}
	return f
}

// Is says what to show from now on.
func (l *Lights) Is(f func(*State)) {
	l.mu.Lock()
	was := l.is
	f(&l.is)
	if was.Phase != l.is.Phase || was.Ringing != l.is.Ringing || was.Idle.Show != l.is.Idle.Show {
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

// Here shows for a moment that it is this one, of several that look alike.
func (l *Lights) Here() {
	l.mu.Lock()
	l.here = time.Now().Add(5 * time.Second)
	l.mu.Unlock()
	l.poke()
}

// Ask shows that it waits for somebody to hold a button, until that is over.
func (l *Lights) Ask(on bool) {
	l.mu.Lock()
	l.here = time.Time{}
	if on {
		l.here = time.Now().Add(time.Hour)
	}
	l.mu.Unlock()
	l.poke()
}

// Joins shows that it waits for somebody to bring it into a network, that it is trying to join one, and how long the
// buttons still have to be held until everything is erased.
func (l *Lights) Joins(open, tries bool, left float64, erasing bool) {
	l.mu.Lock()
	l.open, l.tries, l.left, l.erasing = open, tries, left, erasing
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
		if now.Before(l.here) {
			s = State{Ringing: true, Bright: max(s.Bright, .6), Ring: Style{Show: "rainbow"}}
			t = 2 * float64(now.UnixMilli()%60000) / 1000
		}
		blue := [3]uint8{0, 110, 255}
		switch {
		case s.Ringing || s.Phase != voice.Idle:
		case l.open:
			s = State{Bright: .6, Dim: .6, Idle: Style{"breathe", blue}}
		case l.tries:
			s = State{Bright: .6, Dim: .6, Idle: Style{"spin", blue}}
		}
		if l.left > 0 || l.erasing { // the ring empties while the buttons are held
			s, v = State{Bright: 1, Color: [3]uint8{255, 30, 0}}, min(l.left/10, 1)
			if l.erasing {
				s, v = State{Bright: 1, Dim: 1, Idle: Style{"pulse", s.Color}}, -1
			}
		}
		begins := l.starting(now, s, v >= 0 || l.open || l.tries || l.erasing, n)
		l.mu.Unlock()
		level := 0.
		if s.Phase == voice.Replying || s.Phase == voice.Listening {
			level = l.Level()
		}
		is, wait := Frame(s, v, t, level, n)
		if begins != nil {
			is, wait = begins, start.Every
		}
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

// Movement of light number i of n, t seconds after it began, with sound as loud as level: 0 to 1.
func move(show string, i, n int, t, level float64) float64 {
	// away is how far a light is from a place on the ring, 0 to 1 at the opposite side.
	away := func(at float64) float64 {
		d := math.Abs(math.Mod(float64(i)/float64(n)-at, 1))
		return 2 * min(d, 1-d)
	}
	wave := func(every float64) float64 { return .5 - .5*math.Cos(2*math.Pi*t/every) }
	if n < 3 && (show == "spin" || show == "wave" || show == "sparkle") {
		return .15 + .85*wave(1.2) // there is nowhere to run
	}
	switch show {
	case "gather": // it gathers at the front and then follows the voice
		in := min(t/.3, 1)
		return min((1-away(0)*(1-in*.75))*in, 1) * (.55 + .45*min(level*1.6, 1))
	case "voice":
		return .35 + .65*min(level*1.4, 1)
	case "breathe":
		return .25 + .75*wave(3.2)
	case "spin":
		k := 1 - away(math.Mod(t*.8, 1))
		return .12 + .88*k*k*k
	case "wave":
		k := max(1-away(math.Mod(t*.4, 1)), 1-away(math.Mod(t*.4+.5, 1)))
		return .1 + .9*math.Pow(k, 4)
	case "sparkle":
		// Each has a pace and a beginning of its own.
		a, b := math.Mod(float64(i)*.618, 1), math.Mod(float64(i)*.382, 1)
		k := .5 + .5*math.Sin(2*math.Pi*(t*(.5+.6*a)+b))
		return .06 + .94*k*k*k
	case "pulse":
		return .25 + .75*(1-wave(1))
	case "flash":
		if math.Mod(t, .8) < .4 {
			return 1
		}
		return .06
	case "front":
		if i > 0 {
			return 0
		}
	}
	return 1
}

// hue is a full color from around the circle, 0 to 1.
func hue(at float64) (c [3]uint8) {
	for j := range c {
		d := math.Abs(math.Mod(at+float64(j)/3+1, 1) - .5) // 0 is the middle of its reach
		c[j] = uint8(math.Round(255 * min(max(2-6*d, 0), 1)))
	}
	return c
}

// Frame is what n lights show at t seconds into a state, and how long that stays right. volume is -1
// unless it is being set. The first light is the one at the front.
func Frame(s State, volume, t, level float64, n int) ([][3]uint8, time.Duration) {
	out := make([][3]uint8, n)
	if n == 0 {
		return out, still
	}
	if s.Speed == 0 {
		s.Speed = 1
	}
	show := func(y Style, bright float64) ([][3]uint8, time.Duration) {
		for i := range out {
			c := y.Color
			if y.Show == "rainbow" {
				c = hue(float64(i)/float64(n) + t*s.Speed/12)
			}
			at := t * s.Speed
			if y.Show == "gather" {
				at = t // it must be there at once
			}
			k := min(max(move(y.Show, i, n, at, level), 0), 1) * bright
			k *= k // the eye sees the square root
			for j := range c {
				out[i][j] = uint8(math.Round(float64(c[j]) * k))
			}
		}
		if y.Show == "steady" || y.Show == "all" || y.Show == "front" {
			return out, still
		}
		return out, moving
	}
	switch {
	case s.Ringing:
		return show(s.Ring, max(s.Bright, .4))
	case volume >= 0:
		lit := volume * float64(n)
		for i := range out {
			k := min(max(lit-float64(i), 0), 1) * max(s.Bright, .25)
			for j := range s.Color {
				out[i][j] = uint8(math.Round(float64(s.Color[j]) * k * k))
			}
		}
		return out, still
	case s.Phase == voice.Listening:
		return show(s.Listen, s.Bright)
	case s.Phase == voice.Thinking:
		return show(s.Think, s.Bright)
	case s.Phase == voice.Replying:
		return show(s.Reply, s.Bright)
	case s.Muted: // that nobody listens is always to be seen
		return show(s.Mute, max(s.Bright*.5, .18))
	case s.Lost && s.Bright > 0:
		return show(Style{"front", [3]uint8{255, 120, 0}}, s.Bright*.5)
	case s.Idle.Show != "" && s.Idle.Show != "off" && s.Bright > 0:
		return show(s.Idle, s.Dim)
	}
	return out, still
}
