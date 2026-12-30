package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/hw"
)

// Several fingers tap and swipe; two that slide set the brightness, and two that tap do not.
func TestFingers(t *testing.T) {
	ways := map[string]string{"gesture.two.tap": "mute", "gesture.three.tap": "play", "gesture.four.tap": "stop",
		"gesture.three.up": "talk", "gesture.three.down": "mute", "gesture.three.left": "play", "gesture.three.right": "stop"}
	for _, c := range []struct {
		n, dx, dy int
		after     time.Duration // between one finger and the next
		want      string
		bright    bool
	}{
		{2, 0, 0, 30 * time.Millisecond, "mute", false}, {3, 0, 0, 40 * time.Millisecond, "play", false}, {4, 3, 2, 40 * time.Millisecond, "stop", false}, {5, 0, 0, 0, "stop", false},
		{3, 0, -200, 30 * time.Millisecond, "talk", false}, {3, 0, 200, 0, "mute", false}, {3, -200, 20, 0, "play", false}, {3, 200, 20, 0, "stop", false},
		{2, 0, 200, 0, "", true},
	} {
		b := newBench(t, 1280, 800, false)
		b.run(6 * time.Second)
		for k, v := range ways {
			b.set(k, v)
		}
		b.did = nil
		told := false
		b.Set.Watch(func(k string) { told = told || k == "bright.level" })
		at := func(p hw.Phase, i int, k float64) {
			b.touch(hw.Touch{Phase: p, ID: i, X: 400 + 90*i + int(float64(c.dx)*k), Y: 380 + int(float64(c.dy)*k), At: b.at})
		}
		for i := range c.n {
			at(hw.Down, i, 0)
			b.run(max(c.after, time.Millisecond))
		}
		for f := 1; f <= 6; f++ {
			for i := range c.n {
				at(hw.Move, i, float64(f)/6)
			}
			b.run(20 * time.Millisecond)
		}
		for i := range c.n {
			at(hw.Up, i, 1)
			b.run(10 * time.Millisecond)
		}
		b.run(time.Second)
		if want := []string{c.want}; c.want == "" && len(b.did) != 0 || c.want != "" && !slices.Equal(b.did, want) {
			t.Errorf("%d fingers by %d,%d did %v, not %q", c.n, c.dx, c.dy, b.did, c.want)
		}
		if told != c.bright {
			t.Errorf("%d fingers by %d,%d: the brightness changed: %v", c.n, c.dx, c.dy, told)
		}
		if s := b.many; s != (many{}) || len(b.fingers) != 0 {
			t.Errorf("%d fingers left something behind: %+v", c.n, s)
		}
	}
}
