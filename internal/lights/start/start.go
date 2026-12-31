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
	// Bright is the most light it makes, 0 to 1: a device also starts by itself at night, after a power cut.
	Bright = .6
	// Ends is how long the end takes, in seconds: the whole ring lights up once and goes out.
	Ends = 1.3
	// Every is the time between two pictures.
	Every = 33 * time.Millisecond

	rises = .4 // of the end, until the ring is at its brightest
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

// Frame is what n lights show t seconds after the power came on. The first light is the one at the front. From
// there the ring fills along both sides, quickly at first and then ever more slowly, and a spark runs ahead on
// each. done is how many seconds ago the device got ready, or below 0 when it is not; over says that this was the end.
func Frame(color [3]uint8, bright, t, done float64, n int) (out [][3]uint8, over bool) {
	out = make([][3]uint8, n)
	if done >= Ends {
		return out, true
	}
	bright = min(max(bright, 0), Bright)
	for i := range out {
		k := reach(i, n, t)
		if done >= 0 {
			if done < rises {
				k += (1 - k) * done / rises
			} else {
				k = 1 - (done-rises)/(Ends-rises)
			}
		}
		k *= bright
		k *= k // the eye sees the square root
		for j := range color {
			out[i][j] = uint8(math.Round(float64(color[j]) * k))
		}
	}
	return out, false
}

// reach is how bright light number i is while the ring fills, 0 to 1.
func reach(i, n int, t float64) float64 {
	if n < 3 { // there is no way round
		return .3 + .5*(.5-.5*math.Cos(2*math.Pi*t/2))
	}
	away := float64(min(i, n-i)) / (float64(n) / 2) // from the front, 1 at the back
	step := 2 / float64(n)
	full := 1 - math.Exp(-max(t, 0)/9)
	glow := .6 * min(max((full-away)/step+1, 0), 1)
	at := math.Mod(max(t, 0)/1.5, 1)
	spark := max(1-math.Abs(away-at*(full+step))/(1.6*step), 0) * min(1, 5*at, 4*(1-at))
	return max(glow, spark)
}
