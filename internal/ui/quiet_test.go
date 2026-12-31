package ui

import (
	"bytes"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/hw"
	"github.com/bruhautomation/openigor/internal/surface"
)

func crop(m *image.RGBA, r image.Rectangle) (out []byte) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		out = append(out, m.Pix[m.PixOffset(r.Min.X, y):m.PixOffset(r.Max.X, y)]...)
	}
	return
}

// Nothing on the home page sounds, in any of its styles. What can be touched lights up instead: while a finger rests on
// it, and for a moment after a tap, however short. A swipe that begins there does not make it flash.
func TestHomeIsQuiet(t *testing.T) {
	t.Parallel()
	const ms = time.Millisecond
	b := newBench(t, 1280, 800)
	b.Agenda = sampleAgenda(b.time())
	b.run(6 * time.Second)
	var got []string
	b.Do.Tick = func(what string, _ int, _ float64) { got = append(got, what) }
	b.Do.Lift = func(time.Duration) { got = append(got, "up") }
	seen := map[string]bool{}
	for style := range styles {
		b.set("home.style", style)
		b.Show("home")
		b.run(2 * time.Second)
		var ids []string
		for _, p := range b.home.parts {
			if p.tap != nil && p.id != "media" && p.id != "media2" {
				ids = append(ids, p.id)
			}
		}
		for _, id := range ids {
			seen[strings.TrimRight(id, "0123456789")] = true
			b.Show("home")
			b.run(2 * time.Second)
			var p part
			for _, q := range b.home.parts {
				if q.id == id {
					p = q
				}
			}
			x, y, was := (p.r.Min.X+p.r.Max.X)/2, (p.r.Min.Y+p.r.Max.Y)/2, p.key
			look := func() (lit bool, changed int) {
				for _, q := range b.home.parts {
					if q.id == id {
						return q.key != was, 0
					}
				}
				return
			}
			dark := crop(b.home.out.RGBA, p.r)
			b.finger(hw.Down, x, y)
			b.run(20 * ms)
			if lit, _ := look(); lit {
				t.Errorf("%s, %s: it flashes before it is clear that this is no swipe", style, id)
			}
			b.run(150 * ms)
			if lit, _ := look(); !lit {
				t.Errorf("%s, %s: nothing is seen while a finger is on it", style, id)
			}
			if bytes.Equal(dark, crop(b.home.out.RGBA, p.r)) {
				t.Errorf("%s, %s: it looks the same with a finger on it", style, id)
			}
			b.finger(hw.Up, x, y)
			b.run(600 * ms)
			b.setting.set(0)
			if len(got) > 0 {
				t.Errorf("%s, %s: heard %v", style, id, got)
			}
			got = nil
		}
	}
	for _, id := range []string{"date", "weather", "list", "days", "event"} {
		if !seen[id] {
			t.Errorf("%s was not there to try: %v", id, seen)
		}
	}
	b.click(surface.Tap, 1)
	if len(got) != 1 {
		t.Error("the bench would not have heard it")
	}
}

// A room's panel is one dot, whatever is in it.
func TestOneDotForARoom(t *testing.T) {
	b := newBench(t, 1280, 800)
	b.run(6 * time.Second)
	for _, c := range []struct {
		kinds string
		at    float64
		want  string
	}{{"weather home", 1, "2 1"}, {"weather home room", 2, "3 2"}, {"calendar weather home room room room", 5, "4 3"}, {"calendar weather home room room room", 3, "4 3"}, {"home room room", 0, "2 0"}} {
		b.pages = nil
		for i, k := range strings.Fields(c.kinds) {
			b.pages = append(b.pages, page{k, i})
		}
		b.strip.set(c.at)
		if got := b.dots().key; got != c.want {
			t.Errorf("%s at %v: %s, not %s", c.kinds, c.at, got, c.want)
		}
	}
}
