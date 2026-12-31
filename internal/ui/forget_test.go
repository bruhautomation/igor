package ui

import (
	"testing"
	"time"
)

// Home Assistant is only forgotten by two touches, soon after each other.
func TestForget(t *testing.T) {
	for _, size := range [][2]int{{1280, 800}, {480, 800}} {
		b := newBench(t, size[0], size[1], false)
		n := 0
		b.Do.Forget = func() { n++ }
		b.run(5 * time.Second)
		b.open("about")
		b.run(time.Second)
		// It is at the very end of the list, below the last thing.
		b.roll = 1e6
		b.run(2 * time.Second)
		find := func() (int, int) {
			for _, v := range []*view{&b.sets} {
				for _, p := range v.parts {
					if p.id == "forget" {
						return (p.r.Min.X + p.r.Max.X) / 2, (p.r.Min.Y + p.r.Max.Y) / 2
					}
				}
			}
			t.Fatal("it is not there")
			return 0, 0
		}
		x, y := find()
		b.shoot("forget")
		b.tap(x, y)
		b.run(300 * time.Millisecond)
		b.shoot("forget-sure")
		if n != 0 {
			t.Fatal("one touch was enough")
		}
		b.run(8 * time.Second)
		x, y = find()
		b.tap(x, y)
		b.run(300 * time.Millisecond)
		if n != 0 {
			t.Fatal("the first touch was long ago")
		}
		b.tap(x, y)
		b.run(300 * time.Millisecond)
		if n != 1 {
			t.Fatalf("forgotten %d times", n)
		}
	}
}
