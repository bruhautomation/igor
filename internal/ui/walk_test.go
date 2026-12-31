package ui

import (
	"fmt"
	"math"
	"os"
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/paint"
)

// The i walks in, and the word is whole at the end. With WALK set to a folder every picture is kept there.
func TestWalksIn(t *testing.T) {
	b := newBench(t, 1280, 800)
	n := 0
	var heard []string
	b.Do.Sound = func(key string) {
		heard = append(heard, fmt.Sprintf("%s at %.1f s", key, b.at.Sub(b.splash.began).Seconds()))
	}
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
	if len(heard) != 1 || heard[0] != "sound.start at 1.2 s" && heard[0] != "sound.start at 1.3 s" {
		t.Errorf("it sounds like %v", heard)
	}
}

// The sliders of the aurora and the stars: still stands still, fast moves more, and strong is brighter.
func TestSaverSliders(t *testing.T) {
	for _, kind := range []string{"aurora", "stars"} {
		see := func(speed, strong float64) (moved, light float64) {
			b := newBench(t, 640, 360)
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
		if kind == "aurora" && still != 0 || still >= usual/2 {
			t.Errorf("%s: moved %v still, %v as usual", kind, still, usual)
		}
		_, faint := see(100, 20)
		_, strong := see(100, 200)
		if faint >= strong {
			t.Errorf("%s: %v faint, %v strong", kind, faint, strong)
		}
	}
}

// Four times as fast is four times as far, in the same time.
func TestSaverSpeed(t *testing.T) {
	b := newBench(t, 640, 360)
	b.run(5 * time.Second)
	far := func(speed float64) (sum float64) {
		b.set("stars.speed", speed)
		p, c := &stars{}, paint.New(640, 360)
		p.draw(b.Shell, c, true)
		for i := range p.at {
			p.at[i] = [3]float32{0, 0, .9} // in the middle, where none leaves the screen
		}
		for range 5 {
			p.draw(b.Shell, c, false)
		}
		return .9 - float64(p.at[0][2])
	}
	if one, four, none := far(100), far(400), far(0); none > 1e-6 || one <= 0 || math.Abs(four/one-4) > .01 {
		t.Errorf("stars: %v as usual, %v four times as fast, %v still", one, four, none)
	}
	// At night they go at a speed of their own, unless night shows what the day does.
	b.night = true
	b.set("night.stars.speed", 0.)
	b.set("night.saver", "stars")
	if v := far(400); v > 1e-6 {
		t.Errorf("stars that stand still at night went %v", v)
	}
	b.set("night.saver", "same")
	if v := far(400); v <= 0 {
		t.Error("the day's speed does not count at night")
	}
	b.night = false
	f, at := flow{}, time.Unix(1000, 0)
	was := f.at(at, 1)
	if now := f.at(at.Add(100*time.Millisecond), 4); math.Abs(now-was-.4) > 1e-6 {
		t.Errorf("a new speed jumps by %v", now-was)
	}
}

func first(a, _ float64) float64 { return a }
