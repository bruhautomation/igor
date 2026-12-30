package ui

import (
	"fmt"
	"os"
	"testing"
	"time"
)

// The i walks in, and the word is whole at the end. With WALK set to a folder every picture is kept there.
func TestWalksIn(t *testing.T) {
	b := newBench(t, 1280, 800, false)
	n := 0
	for b.at.Sub(b.splash.began).Seconds() < splashT-.05 {
		b.run(time.Nanosecond) // one picture
		if os.Getenv("WALK") != "" {
			b.shoot(fmt.Sprintf("walk-%03d", n))
		}
		n++
	}
	x, y, k := b.splash.place(b.Shell)
	lit := func(px, py float64) bool { return b.shown.RGBAAt(int(x+float32(px)*k), int(y+float32(py)*k)).R > 200 }
	for _, p := range [][2]float64{{8, 100}, {110, 0}, {160, 100}, {248, 0}, {336, 60}} {
		if !lit(p[0], p[1]) {
			t.Errorf("the word is not whole at %v", p)
		}
	}
	if lit(-150, 50) {
		t.Error("something stayed behind where it walked")
	}
}

// The sliders of the aurora and the stars: still stands still, fast moves more, and strong is brighter.
func TestSaverSliders(t *testing.T) {
	for _, kind := range []string{"aurora", "stars"} {
		see := func(speed, strong float64) (moved, light float64) {
			b := newBench(t, 640, 360, false)
			b.set("saver.kind", kind)
			b.set("saver.info", "none")
			b.set(kind+".speed", speed)
			b.set(kind+".strength", strong)
			b.run(6 * time.Second)
			b.Saver()
			b.run(2 * time.Second)
			b.shoot(fmt.Sprintf("%s-%.0f-%.0f", kind, speed, strong))
			was := append([]uint8(nil), b.glass.Pix...)
			b.run(1500 * time.Millisecond)
			for i, v := range b.glass.Pix {
				light += float64(v)
				if d := int(v) - int(was[i]); d > 12 || d < -12 {
					moved++
				}
			}
			return
		}
		still, usual := first(see(0, 100)), first(see(100, 100))
		quick := first(see(400, 100))
		if kind == "aurora" && still != 0 || still >= usual || usual >= quick {
			t.Errorf("%s: moved %v still, %v as usual, %v fast", kind, still, usual, quick)
		}
		_, faint := see(100, 20)
		_, strong := see(100, 200)
		if faint >= strong {
			t.Errorf("%s: %v faint, %v strong", kind, faint, strong)
		}
	}
}

func first(a, _ float64) float64 { return a }
