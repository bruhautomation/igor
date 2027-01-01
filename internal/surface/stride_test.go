package surface

import (
	"math"
	"testing"
)

func TestSnap(t *testing.T) {
	for _, c := range []struct{ was, raw, step, want float64 }{
		{40, 44, 10, 40}, {40, 46, 10, 50}, {0, 97, 20, 100}, {100, -9, 25, 0}, {50, 70, 50, 50}, {50, 80, 50, 100}, {30, 31.4, 1, 31}, {30, 31.4, 0, 31.4},
		{37, 37, 10, 37}, {37, 36, 10, 37}, {37, 34, 10, 30}, {37, 38, 10, 40}, {33, 34, 10, 33}, // from between two, never against the finger
		{3, 1, 5, 0}, {98, 99, 5, 100},
	} {
		if got := Snap(c.was, c.raw, c.step); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
	for _, c := range []struct {
		v, step float64
		up      bool
		want    float64
	}{{37, 10, true, 40}, {37, 10, false, 30}, {40, 10, true, 50}, {40, 10, false, 30}, {95, 20, true, 100}, {5, 20, false, 0}, {100, 5, true, 100}, {0, 5, false, 0}, {29.999999, 10, true, 40}} {
		if got := Next(c.v, c.step, c.up); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}

// Every kind of slider and knob goes in the steps it has, else in the screen's, and shows what the house
// says as it is.
func TestStrides(t *testing.T) {
	t.Parallel()
	light, volume := Item{ID: "light.a", Kind: "light", Dim: true}, Item{ID: "media_player.a", Kind: "volume", Steps: 20}
	fan, blind := Item{ID: "fan.a", Kind: "fan", Steps: 4}, Item{ID: "cover.a", Kind: "blind", Dim: true, Late: true}
	second := Item{ID: "light.b", Kind: "light", Dim: true}
	for _, c := range []struct {
		name   string
		things []Item
		kind   string
		step   float64 // the part's own
		all    float64 // the screen's
		up     float64 // of the way a finger goes
		want   float64
	}{
		{"a slider as ever", []Item{light}, "fader", 0, 1, .14, 51}, {"the screen's steps", []Item{light}, "fader", 0, 10, .14, 50}, {"its own go first", []Item{light}, "fader", 20, 10, .30, 60},
		{"one percent of its own", []Item{light}, "fader", 1, 10, .14, 51}, {"to the top", []Item{light}, "fader", 25, 1, .95, 100}, {"to the bottom", []Item{light}, "fader", 25, 1, -.95, 0},
		{"a volume as ever", []Item{volume}, "fader", 0, 1, .14, 50}, {"a volume", []Item{volume}, "fader", 0, 20, .14, 60}, {"a fine volume", []Item{volume}, "fader", 1, 1, .14, 51},
		{"a fan has speeds", []Item{fan}, "fader", 10, 20, .30, 75}, {"a blind", []Item{blind}, "blind", 20, 1, -.14, 60}, {"several", []Item{light, second}, "fader", 10, 1, .14, 50},
	} {
		of := []string{}
		for _, it := range c.things {
			of = append(of, it.ID)
		}
		s, now := built(t, 1280, 800, Room{Things: c.things, Pages: []Page{{Name: "One", Parts: []Elem{{Kind: c.kind, Name: "X", Of: of, Step: c.step, At: [4]Num{num(100), num(100), num(300), num(500)}}}}}})
		s.Stride = c.all
		for _, id := range of {
			s.SetState(id, State{V: 37})
		}
		*now++
		s.Step()
		if v := s.byID[of[0]].v; v != 37 {
			t.Errorf("%s: what the house says became %v", c.name, v)
		}
		run := 500.
		if f, ok := s.look.parts[0].(*fader); ok {
			run = f.slot.h - f.capH
		}
		s.Down(1, 250, 350)
		for i := 1; i <= 10; i++ {
			s.Move(1, 250, 350-int(run*c.up*float64(i)/10))
			*now += .05
			s.Step()
		}
		s.Up(1, false)
		if v := s.byID[of[0]].v; v < c.want-1 || v > c.want+1 || (c.step > 1 || c.all > 1 && c.step == 0) && v != c.want {
			t.Errorf("%s: %v, not %v", c.name, v, c.want)
		}
	}
}

// A knob, a player's bar and a key for louder have them too.
func TestStridesElsewhere(t *testing.T) {
	t.Parallel()
	p := func(k string, x float64, step float64, press string) Elem {
		return Elem{Kind: k, Name: "X", Of: []string{"media_player.a"}, Step: step, Press: press, At: [4]Num{num(x), num(100), num(350), num(300)}}
	}
	s, now := built(t, 1280, 800, Room{Things: []Item{{ID: "media_player.a", Kind: "volume", Steps: 20}},
		Pages: []Page{{Name: "One", Parts: []Elem{p("dial", 20, 0, ""), p("media", 420, 0, ""), p("key", 820, 0, "volume_up|media_player.a"), p("key", 820, 5, "next|media_player.a")}}}})
	var sent []Command
	s.Send = func(c Command) { sent = append(sent, c) }
	s.Stride = 25
	s.SetState("media_player.a", State{V: 33, M: &Media{Is: "playing"}})
	*now++
	s.Step()
	c, m := s.byID["media_player.a"], s.look.parts[1].(*media)
	x, y := int(m.bar.x+m.bar.w*.8), int(m.bar.y+m.bar.h/2)
	s.Down(1, x, y)
	s.Up(1, false)
	if c.v != 50 {
		t.Errorf("a tap on the bar made it %v", c.v)
	}
	s.Down(1, x, y)
	s.Move(1, x+int(m.bar.w*.2), y)
	s.Up(1, false)
	if c.v != 75 {
		t.Errorf("a finger on the bar made it %v", c.v)
	}
	k := s.look.parts[0].(*dial)
	f := k.grab(s, k.cx, k.cy-60)
	f.move(0, 0, k.cx-60, k.cy-6) // a good quarter back
	f.up()
	if c.v != 50 {
		t.Errorf("the knob made it %v", c.v)
	}
	sent = nil
	s.press(s.room.Pages[0].Parts[2])
	s.press(s.room.Pages[0].Parts[3])
	if len(sent) != 2 || sent[0].Step != 25 || sent[1].Step != 0 {
		t.Errorf("the keys sent %+v", sent)
	}
	s.Stride = 1
	if s.press(s.room.Pages[0].Parts[2]); sent[2].Step != 0 {
		t.Errorf("louder has steps of its own: %+v", sent[2])
	}
}

// A finger on a dynamic slider: quick for far, slow for one percent, in one go.
func TestDynamic(t *testing.T) {
	t.Parallel()
	light, volume := Item{ID: "light.a", Kind: "light", Dim: true}, Item{ID: "media_player.a", Kind: "volume", Steps: 20}
	type leg struct{ way, secs float64 } // so many percent of the slot, in so many seconds
	for _, c := range []struct {
		name     string
		it       Item
		own, all float64
		from     float64
		legs     []leg
		low, top float64
	}{
		{"a quick slide up", light, 0, 0, 20, []leg{{50, .3}}, 70, 70},
		{"and down", light, 0, 0, 80, []leg{{-50, .3}}, 30, 30},
		{"all the way", light, 0, 0, 0, []leg{{100, .4}}, 100, 100},
		{"and off", light, 0, 0, 100, []leg{{-100, .4}}, 0, 0},
		{"unhurried", light, 0, 0, 40, []leg{{40, .8}}, 70, 80},
		{"slowly", light, 0, 0, 50, []leg{{10, 1}}, 53, 55},
		{"slowly down", light, 0, 0, 50, []leg{{-10, 1}}, 45, 47},
		{"quick, then slowly on", light, 0, 0, 20, []leg{{50, .3}, {0, .3}, {5, .6}}, 71, 73},
		{"quick, then slowly back", light, 0, 0, 20, []leg{{50, .3}, {0, .3}, {-5, .6}}, 67, 69},
		{"slowly, then all the way", light, 0, 0, 50, []leg{{-20, 1.5}, {75, .4}}, 100, 100},
		{"quick at the bottom", light, 0, 0, 2, []leg{{5, .04}}, 3, 8},
		{"back from beyond the end", light, 0, 0, 80, []leg{{40, .2}, {0, .3}, {-10, .1}}, 85, 95},
		{"one percent was chosen", light, 0, 1, 20, []leg{{47, .3}}, 67, 67},
		{"or for this one", light, 1, 0, 20, []leg{{47, .3}}, 67, 67},
		{"a volume is not", volume, 0, 0, 20, []leg{{50, .3}}, 70, 70},
		{"unless it is chosen", volume, Dynamic, 10, 50, []leg{{10, 1}}, 53, 55},
	} {
		for _, kind := range []string{"fader", "several", "dial"} {
			things, of := []Item{c.it}, []string{c.it.ID}
			if kind == "several" {
				second := c.it
				second.ID += "2"
				things, of = append(things, second), append(of, second.ID)
			}
			e := Elem{Kind: map[bool]string{true: "dial", false: "fader"}[kind == "dial"], Name: "X", Of: of, Step: c.own, At: [4]Num{num(100), num(100), num(300), num(500)}}
			s, now := built(t, 1280, 800, Room{Things: things, Pages: []Page{{Name: "One", Parts: []Elem{e}}}})
			if s.Stride = c.all; c.all == 0 {
				s.Stride = Dynamic
			}
			for _, id := range of {
				s.SetState(id, State{V: c.from})
			}
			*now++
			s.Step()
			thing := s.byID[of[0]]
			var move func(way float64)
			way, was := 0., thing.v
			if kind == "dial" {
				k := s.look.parts[0].(*dial)
				at := func() (int, int) {
					a := way * 2.7 * math.Pi / 180
					return int(math.Round(k.cx + 90*math.Sin(a))), int(math.Round(k.cy - 90*math.Cos(a)))
				}
				x, y := at()
				s.Down(1, x, y)
				move = func(d float64) { way += d; x, y := at(); s.Move(1, x, y) }
			} else {
				f := s.look.parts[0].(*fader)
				s.Down(1, 250, 400)
				move = func(d float64) { way += d; s.Move(1, 250, 400-int(math.Round((f.slot.h-f.capH)*way/100))) }
			}
			for _, l := range c.legs {
				n := int(math.Round(l.secs / .01))
				for range n {
					*now += .01
					move(l.way / float64(n))
					if l.way*(thing.v-was) < 0 {
						t.Errorf("%s, %s: it goes from %v to %v against the finger", c.name, kind, was, thing.v)
					}
					was = thing.v
				}
			}
			s.Up(1, false)
			if v := math.Round(thing.v); v < c.low || v > c.top {
				t.Errorf("%s, %s: %v, not %v to %v", c.name, kind, thing.v, c.low, c.top)
			}
		}
	}
}
