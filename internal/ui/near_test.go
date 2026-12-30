package ui

import (
	"slices"
	"testing"
	"time"
)

// Something close ends the screensaver or turns the screen on, as far as it was told to.
func TestNear(t *testing.T) {
	for _, c := range []struct {
		wake            string
		off, night      bool // whether it may
		asleep, evening bool // and how it is
		awake           bool
		did             []string
	}{
		{wake: "nothing", off: true, night: true}, {wake: "wake", awake: true}, {wake: "talk", awake: true, did: []string{"talk"}},
		{wake: "wake", asleep: true}, {wake: "wake", off: true, asleep: true, awake: true},
		{wake: "wake", evening: true}, {wake: "wake", night: true, evening: true, awake: true},
	} {
		b := newBench(t, 1280, 800, false)
		b.run(6 * time.Second)
		b.set("saver.kind", "clock")
		b.set("night.saver", "same")
		b.set("near.wake", c.wake)
		b.set("near.off", c.off)
		b.set("near.night", c.night)
		b.night = c.evening
		if b.Saver(); c.asleep {
			b.Off()
		}
		b.did = nil
		if b.Near(); (!b.sleeping && b.saved.to == 0) != c.awake || !slices.Equal(b.did, c.did) {
			t.Errorf("%+v: sleeping %v, screensaver %v, did %v", c, b.sleeping, b.saved.to, b.did)
		}
	}
}
