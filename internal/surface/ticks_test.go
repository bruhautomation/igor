package surface

import (
	"slices"
	"testing"
)

func TestEveryNotchClicks(t *testing.T) {
	var got []float64
	s := &Surface{Heard: func(what string, _ int, k float64) {
		if what != Notch {
			t.Errorf("a notch sounds like a %s", what)
		}
		got = append(got, k)
	}}
	for _, c := range []struct {
		name string
		do   func()
		want []float64
	}{
		{"a full slide in one movement", func() { s.ticks(0, 100, 0) }, []float64{1}},
		{"and most of it back", func() { s.ticks(100, 20, 0) }, []float64{.5}},
		{"no notch passed", func() { s.ticks(41.5, 43, 0) }, nil},
		{"a slow slide", func() {
			for v := 40.; v < 60; v++ {
				s.ticks(v, v+1, 0)
			}
		}, []float64{.5, .5, .5, .5, .5, .5, .5, .5}},
		{"in steps of five", func() { s.ticks(40, 45, 5); s.ticks(45, 50, 5) }, []float64{.5, .5}},
		{"a fan of four speeds, off to full", func() { s.stepped_(&control{Steps: 4}, 0, 100, 0) }, []float64{.75, .75, .75, 1}},
		{"down two", func() { s.stepped_(&control{Steps: 4}, 75, 25, 0) }, []float64{.75, .75}},
		{"from between two", func() { s.stepped_(&control{Steps: 4}, 47, 50, 0) }, []float64{.75}},
	} {
		got = nil
		if c.do(); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// A key sounds like itself every time, whatever was touched before it, and so does what is in one place on every page.
func TestAKeyKeepsItsSound(t *testing.T) {
	t.Parallel()
	key := func(x, y float64, press string, page int) Elem {
		return Elem{Kind: "key", Name: "X", Press: press, Page: page, At: [4]Num{num(x), num(y), num(180), num(150)}}
	}
	var one, two []Elem
	for i := range 12 {
		one = append(one, key(20+float64(i%6)*200, 20+float64(i/6)*200, "scene.a", 0))
	}
	one, two = append(one, key(20, 620, "", 2)), append(two, key(600, 20, "scene.b", 0), key(20, 620, "", 2))
	s, now := built(t, 1280, 800, Room{Pages: []Page{{Name: "One", Parts: one}, {Name: "Two", Parts: two}}})
	var got []int
	s.Heard = func(what string, which int, _ float64) {
		if what == Tap {
			got = append(got, which)
		}
	}
	press := func(p part) int {
		got = nil
		r := p.area()
		s.Down(1, (r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2)
		s.Up(1, false)
		*now += .3
		s.Step()
		if len(got) != 1 {
			t.Fatalf("a press is heard %d times", len(got))
		}
		return got[0]
	}
	keys := map[int]bool{}
	var parts []*key_
	for _, p := range s.look.parts {
		if k, is := p.(*key_); is {
			parts = append(parts, k)
		}
	}
	if len(parts) != 13 {
		t.Fatalf("%d keys", len(parts))
	}
	was := map[part]int{}
	for range 3 {
		for _, p := range parts[:12] {
			n := press(p)
			if w, is := was[p]; is && w != n {
				t.Errorf("a key was %d and is %d", w, n)
			}
			was[p], keys[n%6] = n, true
		}
	}
	if len(keys) < 3 {
		t.Errorf("twelve keys have only %d sounds", len(keys))
	}
	tab := press(parts[12])
	if s.At() != 1 {
		t.Fatal("the page did not turn")
	}
	for _, p := range s.look.parts {
		if k, is := p.(*key_); is && k.e.Page == 2 && press(k) != tab {
			t.Error("the same tab sounds otherwise on another page")
		}
	}
}

type key_ = key // the test has a key of its own

// A part whose list is empty is no reason to stop.
func TestEmptyParts(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"thermostats", "chart", "cameras"} {
		s, now := built(t, 1280, 800, Room{Pages: []Page{{Name: "One", Parts: []Elem{{Kind: kind, At: [4]Num{num(100), num(100), num(900), num(600)}}}}}})
		for _, y := range []int{150, 400, 650} {
			s.Down(1, 500, y)
			s.Move(1, 560, y+30)
			s.Up(1, false)
			*now++
			s.Step()
		}
	}
}
