// Package start is what a ring shows from the moment the device has power until it can answer. Two programs
// show it one after the other: the start-up system's first one, and igord once it runs. Both work it out from
// the time since the power came on, so nobody sees where one ends and the other goes on.
package start

import (
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	// Longest is how long after the power came on it ends by itself, whatever is or is not there by then.
	Longest = 75 * time.Second
	// Bright is the most light it makes while it waits, 0 to 1: a device also starts by itself at night, after a
	// power cut. Its end is a little brighter, for a moment.
	Bright, top = .6, .8
	// Every is the time between two pictures.
	Every = 33 * time.Millisecond

	// Sound is when, in seconds after the device got ready, the sound of the start begins. The ring moves with it: two
	// beats of a heart, a first note on which two lights set out from the front, and a second one on which they meet.
	Sound       = .3
	lub, dub    = Sound, Sound + .2
	leave, meet = Sound + .52, Sound + .76
	full, shut  = meet + .22, meet + 1.45 // the whole ring is lit; it has closed again
	// Ends is how long the end takes.
	Ends = shut + .35

	every, second = 1.4, .24 // of the heart while it waits: from beat to beat, and from the first half of one to the other
)

// On is when the device got its power.
func On() (time.Time, bool) { return on("/proc/uptime") }

func on(path string) (time.Time, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return time.Time{}, false
	}
	s, _, _ := strings.Cut(string(b), " ")
	up, err := strconv.ParseFloat(s, 64)
	if err != nil || up < 0 {
		return time.Time{}, false
	}
	return time.Now().Add(-time.Duration(up * float64(time.Second))), true
}

// Frame is what n lights show t seconds after the power came on. The first light is the one at the front. A heart
// beats there, and each beat sends light round both sides, farther and farther as the start goes on. done is how
// many seconds ago the device got ready, or below 0 when it is not; over says that this was the end.
func Frame(color [3]uint8, bright, t, done float64, n int) (out [][3]uint8, over bool) {
	out = make([][3]uint8, n)
	if done >= Ends {
		return out, true
	}
	bright = min(max(bright, 0), 1)
	for i := range out {
		away := float64(min(i, n-i)) / max(float64(n)/2, 1) // from the front, 1 at the back
		k, white := waits(away, n, t)*min(bright, Bright), 0.
		if done >= 0 {
			e, w := ends(away, n, done)
			in := min(done/Sound, 1)
			k = k*(1-in)*(1-in) + e*min(bright, top)
			white = w
		}
		k = min(k, top)
		k *= k // the eye sees the square root
		for j := range color {
			c := float64(color[j])
			out[i][j] = uint8(math.Round((c + (255-c)*white) * k))
		}
	}
	return out, false
}

// beat is one half of a heartbeat x seconds after it began: there at once, and slower to go.
func beat(x float64) float64 {
	if x <= 0 {
		return 0
	}
	return smooth(x/.1) * math.Exp(-max(x-.1, 0)/.17)
}

func smooth(x float64) float64 { x = min(max(x, 0), 1); return x * x * (3 - 2*x) }

// waits is how bright a light is while the device starts.
func waits(away float64, n int, t float64) float64 {
	t = max(t, 0)
	step := 2 / max(float64(n), 2)
	reach := 1.15 * (1 - math.Exp(-t/10)) // how far round the light gets by now
	in := smooth((reach-away)/step + 1)   // whether this one is on its way
	k := .16 + .1*(1-away)
	x := math.Mod(t, every)
	for _, part := range [][2]float64{{0, 1}, {second, .7}} { // each half runs outwards from the front
		at := x - part[0] - .32*away
		if at < 0 && t > every { // the beat before this one has not arrived everywhere yet
			at += every
		}
		k = max(k, part[1]*beat(at)*(1-.35*away))
	}
	return k * in
}

// ends is how bright a light is, and how white, done seconds after the device got ready.
func ends(away float64, n int, done float64) (k, white float64) {
	step := 2 / max(float64(n), 2)
	k = max(.75*beat(done-lub)*smooth((.2-away)/step+1), beat(done-dub)*smooth((.4-away)/step+1))
	if done >= leave && done < full { // the two lights and what they leave behind, faster and faster
		x := min((done-leave)/(meet-leave), 1)
		at := x * x * (1 + step)
		if d := at - away; d > -step {
			head := smooth((d + step) / step)
			k = max(k, head*(.45+.55*math.Exp(-max(d, 0)/.3)))
		}
	}
	if done >= meet { // they meet at the back, and from there the whole ring lights up
		since := done - meet
		lit := smooth((since/(full-meet)*(1+step) - (1 - away)) / step)
		k = max(k, lit)
		white = .55 * math.Exp(-since/.16) * smooth((away-.45)/.4)
		if done > full+.25 { // it closes like an eye, from the back to the front, and the front goes last
			shuts := (done - full - .25) / (shut - full - .25)
			k *= smooth((1 + 2*step - away - smooth(shuts)*(1+2*step)) / (2 * step))
			k = max(k, .8*(1-away)*smooth((step*.5-away)/step+.5)*(1-smooth((done-shut)/(Ends-shut))))
		}
	}
	return k, white
}
