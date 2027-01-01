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

// A finger goes in big steps, in ones while it is a little to the side, and nothing jumps in between.
func TestAside(t *testing.T) {
	t.Parallel()
	light, volume := Item{ID: "light.a", Kind: "light", Dim: true}, Item{ID: "media_player.a", Kind: "volume", Steps: 20}
	blind, fan := Item{ID: "cover.a", Kind: "blind", Dim: true, Late: true}, Item{ID: "fan.a", Kind: "fan", Steps: 4}
	warm := Item{ID: "light.a", Kind: "light", Dim: true, Warm: true}
	half := .5
	type leg struct{ way, off float64 } // so many percent of the way, and to so many units beside it
	for _, c := range []struct {
		name      string
		it        Item
		own, all  float64
		from      float64
		legs      []leg
		low, top  float64
		most      float64 // the largest step on the last leg
		fine      bool    // at the end
		only, not string  // kinds
	}{
		{"big steps", light, 0, 0, 50, []leg{{22, 0}}, 70, 70, 10, false, "", ""},
		{"from between two", light, 0, 0, 37, []leg{{10, 0}}, 50, 50, 10, false, "", ""},
		{"a finger that wanders", light, 0, 0, 50, []leg{{22, 30}}, 70, 70, 10, false, "", ""},
		{"to the top", light, 0, 0, 50, []leg{{60, 0}}, 100, 100, 10, false, "", ""},
		{"off", light, 0, 0, 50, []leg{{-60, 0}}, 0, 0, 10, false, "", ""},
		{"going aside moves nothing", light, 0, 0, 50, []leg{{20, 0}, {0, 70}}, 70, 70, 0, true, "", ""},
		{"to the other side too", light, 0, 0, 50, []leg{{20, 0}, {0, -70}}, 70, 70, 0, true, "", "dial"},
		{"then ones", light, 0, 0, 50, []leg{{20, 0}, {0, 70}, {10, 70}}, 72, 74, 1, true, "", ""},
		{"and down", light, 0, 0, 50, []leg{{20, 0}, {0, 70}, {-10, 70}}, 62, 68, 1, true, "", ""},
		{"back keeps it", light, 0, 0, 50, []leg{{20, 0}, {0, 70}, {10, 70}, {0, 0}}, 72, 74, 0, false, "", ""},
		{"a little further keeps it", light, 0, 0, 50, []leg{{20, 0}, {0, 70}, {10, 70}, {0, 0}, {3, 0}}, 72, 74, 0, false, "", ""},
		{"then big steps again", light, 0, 0, 50, []leg{{20, 0}, {0, 70}, {10, 70}, {0, 0}, {17, 0}}, 90, 90, 10, false, "", ""},
		{"fine all the way to off", light, 0, 0, 30, []leg{{-10, 0}, {0, 70}, {-80, 70}}, 0, 0, 1, true, "fader", ""},
		{"back from beyond the end", light, 0, 0, 90, []leg{{10, 0}, {0, 70}, {20, 70}, {-10, 70}}, 90, 98, 1, true, "", ""},
		{"a step that was chosen", light, 25, 0, 50, []leg{{20, 0}, {0, 70}, {10, 70}}, 77, 79, 1, true, "", ""},
		{"or for the screen", light, 0, 5, 50, []leg{{7, 0}}, 55, 55, 5, false, "", ""},
		{"ones all along", light, 1, 0, 20, []leg{{47, 0}}, 67, 67, 2, false, "", ""},
		{"what older layouts say", light, -2, 0, 50, []leg{{22, 0}}, 70, 70, 10, false, "", ""},
		{"a volume", volume, 0, 0, 50, []leg{{22, 0}}, 70, 70, 10, false, "", ""},
		{"a fine volume", volume, 0, 0, 50, []leg{{20, 0}, {0, 70}, {10, 70}}, 72, 74, 1, true, "", ""},
		{"a blind", blind, 0, 0, 50, []leg{{22, 0}}, 70, 70, 10, false, "fader", ""},
		{"a fine blind", blind, 0, 0, 50, []leg{{20, 0}, {0, 70}, {10, 70}}, 72, 75, 1, true, "fader", ""},
		{"a light with warmth", warm, 0, 0, 50, []leg{{20, 0}, {0, 70}, {10, 70}}, 72, 74, 1, true, "fader", ""},
		{"a fan keeps its speeds", fan, 0, 0, 50, []leg{{10, 0}, {0, 70}, {20, 70}}, 75, 75, 25, false, "", "several"},
	} {
		for _, kind := range []string{"fader", "several", "dial"} {
			if c.only != "" && c.only != kind || c.not == kind {
				continue
			}
			things, of := []Item{c.it}, []string{c.it.ID}
			if kind == "several" {
				second := c.it
				second.ID += "2"
				things, of = append(things, second), append(of, second.ID)
			}
			e := Elem{Kind: map[bool]string{true: "dial", false: "fader"}[kind == "dial"], Name: "X", Of: of, Step: c.own, At: [4]Num{num(300), num(100), num(300), num(500)}}
			s, now := built(t, 1280, 800, Room{Things: things, Pages: []Page{{Name: "One", Parts: []Elem{e}}}})
			s.Stride = c.all
			for _, id := range of {
				s.SetState(id, State{V: c.from, W: &half})
			}
			*now++
			s.Step()
			thing := s.byID[of[0]]
			w, way, off, was := thing.w, 0., 0., thing.v
			var at func() (int, int)
			if kind == "dial" {
				k := s.look.parts[0].(*dial)
				rim := k.at.w / 2
				at = func() (int, int) {
					a := way * 2.7 * math.Pi / 180
					return int(math.Round(k.cx + (rim+off)*math.Sin(a))), int(math.Round(k.cy - (rim+off)*math.Cos(a)))
				}
			} else {
				f := s.look.parts[0].(*fader)
				y := f.slot.y + f.slot.h - f.capH/2 - c.from/100*(f.slot.h-f.capH)
				at = func() (int, int) {
					return 450 + int(math.Round(off)), int(math.Round(y - (f.slot.h-f.capH)*way/100))
				}
			}
			x, y := at()
			s.Down(1, x, y)
			for i, l := range c.legs {
				from := off
				for n := 1; n <= 100; n++ {
					*now += .005
					way += l.way / 100
					off = from + (l.off-from)*float64(n)/100
					x, y := at()
					s.Move(1, x, y)
					s.Step()
					d := thing.v - was
					if l.way*d < 0 || l.way == 0 && math.Abs(d) > .01 {
						t.Errorf("%s, %s: on leg %d it goes from %v to %v", c.name, kind, i+1, was, thing.v)
					}
					if i == len(c.legs)-1 && math.Abs(d) > c.most+.01 && math.Mod(was, max(c.most, 1)) == 0 {
						t.Errorf("%s, %s: it jumps from %v to %v", c.name, kind, was, thing.v)
					}
					was = thing.v
				}
			}
			id := ""
			switch p := s.look.parts[0].(type) {
			case *fader:
				id = p.id
			case *dial:
				id = p.id
			}
			if s.fine(id) != c.fine {
				t.Errorf("%s, %s: fine is not %v", c.name, kind, c.fine)
			}
			s.Up(1, false)
			if v := math.Round(thing.v); v < c.low || v > c.top {
				t.Errorf("%s, %s: %v, not %v to %v", c.name, kind, thing.v, c.low, c.top)
			}
			if len(s.feels) > 0 || math.Abs(thing.w-w) > .001 {
				t.Errorf("%s, %s: a finger is left, or the warmth went from %v to %v", c.name, kind, w, thing.w)
			}
			for range 200 {
				*now += .016
				s.Step()
			}
			if _, more := s.Step(); more {
				t.Errorf("%s, %s: it never comes to rest", c.name, kind)
			}
		}
	}
}

// What was set finely comes back after a tap off and on.
func TestTapKeeps(t *testing.T) {
	t.Parallel()
	s, now := built(t, 1280, 800, Room{Things: []Item{{ID: "light.a", Kind: "light", Dim: true}}, Pages: []Page{{Name: "One", Parts: []Elem{{Kind: "fader", Name: "X", Of: []string{"light.a"}, At: [4]Num{num(100), num(100), num(165), num(446)}}}}}})
	s.SetState("light.a", State{V: 37})
	*now++
	s.Step()
	for _, want := range []float64{0, 37} {
		s.Down(1, 180, 400)
		s.Up(1, false)
		if v := s.byID["light.a"].v; v != want {
			t.Errorf("%v, not %v", v, want)
		}
	}
}

// A finger that sets out sideways on a light means the page: neither how bright nor how warm the light is changes.
func TestSidewaysIsNoWarmth(t *testing.T) {
	t.Parallel()
	half := .5
	s, now := built(t, 1280, 800, Room{Things: []Item{{ID: "light.a", Kind: "light", Dim: true, Warm: true}}, Pages: []Page{{Name: "One", Parts: []Elem{{Kind: "fader", Name: "X", Of: []string{"light.a"}, At: [4]Num{num(300), num(100), num(165), num(446)}}}}}})
	s.SetState("light.a", State{V: 50, W: &half})
	*now++
	s.Step()
	c := s.byID["light.a"]
	w := c.w
	s.Down(1, 380, 320)
	for i := 1; i <= 40; i++ {
		*now += .01
		s.Move(1, 380+5*i, 320)
		s.Step()
	}
	if _, moves := s.Held(1); moves {
		t.Error("the page cannot turn under the finger")
	}
	s.Up(1, true)
	if c.v != 50 || c.w != w {
		t.Errorf("it went to %v, and from %v to %v warm", c.v, w, c.w)
	}
}

// A slider that lies on its side goes with a finger that goes sideways, and is fine for one above or below it.
func TestLyingDown(t *testing.T) {
	t.Parallel()
	for _, by := range []string{"right", "left"} {
		for _, it := range []Item{{ID: "media_player.a", Kind: "volume", Steps: 20}, {ID: "light.a", Kind: "light", Dim: true, Warm: true}} {
			s, now := built(t, 1280, 800, Room{Things: []Item{it}, Pages: []Page{{Name: "One", Parts: []Elem{{Kind: "control", Of: []string{it.ID}, By: by, Span: 400, Size: [2]float64{400, 100}, At: [4]Num{num(300), num(300), num(400), num(100)}}}}}})
			s.SetState(it.ID, State{V: 50})
			*now++
			s.Step()
			c, way := s.byID[it.ID], map[string]int{"right": 1, "left": -1}[by]
			s.Down(1, 500, 350)
			for i := 1; i <= 17; i++ {
				s.Move(1, 500+5*i*way, 350)
			}
			if c.v != 70 {
				t.Errorf("%s, %s: %v, not 70", by, it.ID, c.v)
			}
			for i := 1; i <= 70; i++ {
				s.Move(1, 500+85*way, 350+i)
			}
			for i := 1; i <= 40; i++ {
				s.Move(1, 500+(85+i)*way, 420)
			}
			fine := false
			for _, f := range s.feels {
				fine = fine || f.fine
			}
			if !fine {
				t.Errorf("%s, %s: it does not show that it is fine", by, it.ID)
			}
			s.Up(1, false)
			if c.v < 72 || c.v > 74 {
				t.Errorf("%s, %s: a fine finger made it %v", by, it.ID, c.v)
			}
		}
	}
}

// Each kind of control looks another way while a finger is fine, and as before when it is not.
func TestFineShows(t *testing.T) {
	t.Parallel()
	s, now := built(t, 1280, 800, Room{Things: []Item{{ID: "light.a", Kind: "light", Dim: true}, {ID: "light.b", Kind: "light", Dim: true}, {ID: "cover.a", Kind: "blind", Dim: true, Late: true}, {ID: "media_player.a", Kind: "volume", Steps: 20}},
		Pages: []Page{{Name: "One", Parts: []Elem{
			{Kind: "fader", Name: "A", Of: []string{"light.a"}, At: [4]Num{num(60), num(60), num(165), num(560)}},
			{Kind: "dial", Name: "B", Of: []string{"light.b"}, At: [4]Num{num(640), num(60), num(220), num(220)}},
			{Kind: "blind", Name: "C", Of: []string{"cover.a"}, At: [4]Num{num(900), num(60), num(320), num(240)}},
			{Kind: "media", Name: "D", Of: []string{"media_player.a"}, At: [4]Num{num(640), num(340), num(580), num(300)}},
		}}}})
	for _, id := range []string{"light.a", "light.b", "cover.a"} {
		s.SetState(id, State{V: 50})
	}
	s.SetState("media_player.a", State{V: 50, M: &Media{Is: "playing"}})
	rest := func() {
		for range 200 {
			*now += .016
			s.Step()
		}
	}
	rest()
	for _, p := range s.look.parts {
		id, x, y, ax, ay := "", 0, 0, 0, 0
		switch p := p.(type) {
		case *fader:
			id, x, y, ax = p.id, 140, 340, 70
		case *dial:
			id, x, y, ay = p.id, int(p.cx), int(p.at.y)+2, -58
		case *blind:
			id, x, y, ax = p.id, 1000, 180, 70
		case *media:
			id, x, y, ay = p.id, int(p.bar.x+p.bar.w/2), int(p.bar.y), 70
		default:
			continue
		}
		s.Down(1, x, y)
		if ay == 70 {
			s.Move(1, x+8, y)
			s.Move(1, x, y)
		} else {
			s.Move(1, x, y+8)
			s.Move(1, x, y)
		}
		rest()
		big := p.looks(s)
		s.Move(1, x+ax, y+ay)
		if rest(); !s.fine(id) || p.looks(s) == big {
			t.Errorf("%T: nothing is seen of it", p)
		}
		s.Move(1, x, y)
		if rest(); s.fine(id) || p.looks(s) != big {
			t.Errorf("%T: it still looks fine", p)
		}
		s.Up(1, false)
	}
}
