package setup

import (
	"math"
	"slices"
	"time"
)

// Hold is what has to be held, and for how long.
type Hold struct {
	Names []string
	Quiet time.Duration // nothing is said until then: both volume buttons are also touched by accident
	Long  time.Duration

	down  []string
	since time.Time
}

// HoldOf is that for a device with these buttons. Two at once are not held by accident; where there is only one,
// it has to be for longer.
func HoldOf(has []string) Hold {
	h := Hold{Names: []string{"volume-up", "volume-down"}, Quiet: 2 * time.Second, Long: 12 * time.Second}
	for _, n := range h.Names {
		if !slices.Contains(has, n) {
			h.Names, h.Quiet, h.Long = nil, 10*time.Second, 25*time.Second
		}
	}
	if h.Names == nil && slices.Contains(has, "action") {
		h.Names = []string{"action"}
	}
	return h
}

// Key is told what the buttons do.
func (h *Hold) Key(name string, down bool, now time.Time) {
	if !slices.Contains(h.Names, name) {
		return
	}
	h.down = slices.DeleteFunc(h.down, func(n string) bool { return n == name })
	if h.since = (time.Time{}); down {
		if h.down = append(h.down, name); len(h.down) == len(h.Names) {
			h.since = now
		}
	}
}

// Left is how many seconds they still have to be held, 0 while there is nothing to say, and whether it was enough.
func (h *Hold) Left(now time.Time) (int, bool) {
	if h.since.IsZero() {
		return 0, false
	}
	d := now.Sub(h.since)
	if d < h.Quiet {
		return 0, false
	}
	if d >= h.Long {
		h.since, h.down = time.Time{}, nil
		return 0, true
	}
	return int(math.Ceil((h.Long - d).Seconds())), false
}
