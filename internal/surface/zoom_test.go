package surface

import (
	"math"
	"testing"
)

// A light's slider opens up below twenty percent, under a finger and by itself.
func TestZoom(t *testing.T) {
	t.Parallel()
	light := Item{ID: "light.a", Kind: "light", Dim: true}
	second := Item{ID: "light.b", Kind: "light", Dim: true}
	type leg struct{ way, secs float64 } // so many percent of the slot, up, in so many seconds
	for _, c := range []struct {
		name     string
		from     float64
		grab     float64 // where on the glass, in pixels from the top; 0 is on the cap
		legs     []leg
		low, top float64
		open     bool // at the end, while the finger is still there
	}{
		{"fives above", 50, 0, []leg{{12, .5}}, 60, 60, false},
		{"down to twenty", 60, 0, []leg{{-40, 1}}, 20, 20, false},
		{"below it opens", 60, 0, []leg{{-45, 1}}, 15, 19, true},
		{"and goes in ones", 60, 0, []leg{{-44, 1}, {-10, 1}}, 12, 16, true},
		{"all the way down in one go", 50, 0, []leg{{-86, 2.5}}, 0, 0, true},
		{"a quick one is off", 80, 0, []leg{{-85, .3}}, 0, 0, false},
		{"and back above it shuts", 30, 0, []leg{{-20, .7}, {40, .8}}, 25, 60, false},
		{"open from the start", 10, 0, []leg{{25, .6}}, 15, 15, true},
		{"one percent", 10, 0, []leg{{5, .3}}, 11, 11, true},
		{"from there to the top", 10, 0, []leg{{50, .5}, {30, .4}}, 50, 100, false},
		{"from off", 0, 0, []leg{{50, .5}}, 50, 50, false},
		{"from off and it rests", 0, 0, []leg{{12, .3}, {0, .5}}, 10, 10, true},
	} {
		for _, n := range []int{1, 2} {
			things, of := []Item{light, second}[:n], []string{"light.a", "light.b"}[:n]
			s, now := built(t, 1280, 800, Room{Things: things, Pages: []Page{{Name: "One", Parts: []Elem{{Kind: "fader", Name: "X", Of: of, At: [4]Num{num(100), num(100), num(165), num(446)}}}}}})
			s.Stride = 0
			for _, id := range of {
				s.SetState(id, State{V: c.from})
			}
			for range 100 {
				*now += .016
				s.Step()
			}
			f, c0 := s.look.parts[0].(*fader), s.byID["light.a"]
			_, foot, _, _, _, _, open := f.state(s)
			if want := c.from > 0 && c.from < 20; (open == 1) != want || open != 0 && open != 1 {
				t.Errorf("%s: at rest it is open %v", c.name, open)
			}
			y, was := float64(foot), c0.v
			s.Down(1, 180, int(y))
			for _, l := range c.legs {
				n := int(math.Round(l.secs / .01))
				for range n {
					*now += .01
					if y -= l.way / float64(n) * (f.slot.h - f.capH) / 100; l.way != 0 {
						s.Move(1, 180, int(math.Round(y)))
					}
					s.Step()
					if l.way*(c0.v-was) < 0 {
						t.Errorf("%s: it goes from %v to %v against the finger", c.name, was, c0.v)
					}
					if d := math.Abs(c0.v - was); d > 15 {
						t.Errorf("%s: it jumps from %v to %v", c.name, was, c0.v)
					}
					was = c0.v
				}
			}
			if z := s.zooms[f.id]; z == nil || z.on != c.open {
				t.Errorf("%s: open is not %v", c.name, c.open)
			}
			s.Up(1, false)
			if c0.v < c.low || c0.v > c.top {
				t.Errorf("%s, %d: %v, not %v to %v", c.name, n, c0.v, c.low, c.top)
			}
			if len(s.zooms) > 0 {
				t.Errorf("%s: the finger is still there", c.name)
			}
			for range 200 {
				*now += .016
				s.Step()
			}
			if _, more := s.Step(); more {
				t.Errorf("%s: it never comes to rest", c.name)
			}
			if open := f.zoomed(s); (open == 1) != (c0.v > 0 && c0.v < 20) {
				t.Errorf("%s: with %v it is open %v afterwards", c.name, c0.v, open)
			}
		}
	}
}

// Only what goes by percent opens, and only where it was chosen or nobody chose.
func TestZoomWhere(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		it   Item
		own  float64
		all  float64
		want bool
	}{
		{"a light", Item{Kind: "light", Dim: true}, 0, 0, true}, {"a lamp that is on or off", Item{Kind: "light"}, 0, 0, false},
		{"a volume", Item{Kind: "volume", Steps: 20}, 0, 0, false}, {"a volume that was chosen", Item{Kind: "volume", Steps: 20}, Zooming, 0, true},
		{"a fan", Item{Kind: "fan", Steps: 4}, Zooming, 0, false}, {"the screen has steps", Item{Kind: "light", Dim: true}, 0, 10, false},
		{"by speed", Item{Kind: "light", Dim: true}, 0, Dynamic, false}, {"its own go first", Item{Kind: "light", Dim: true}, Zooming, 10, true},
	} {
		c.it.ID = "x.a"
		s, now := built(t, 1280, 800, Room{Things: []Item{c.it}, Pages: []Page{{Name: "One", Parts: []Elem{{Kind: "fader", Name: "X", Of: []string{"x.a"}, Step: c.own, At: [4]Num{num(100), num(100), num(165), num(446)}}}}}})
		s.Stride = c.all
		s.SetState("x.a", State{V: 12})
		for range 100 {
			*now += .016
			s.Step()
		}
		if got := s.look.parts[0].(*fader).zoomed(s) == 1; got != c.want {
			t.Errorf("%s: open is %v", c.name, got)
		}
	}
}
