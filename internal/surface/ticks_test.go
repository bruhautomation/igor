package surface

import (
	"slices"
	"testing"
)

func TestEveryNotchClicks(t *testing.T) {
	var got []float64
	s := &Surface{Heard: func(what string, k float64) {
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
		{"no notch passed", func() { s.ticks(41.5, 44, 0) }, nil},
		{"a slow slide", func() {
			for v := 40.; v < 60; v++ {
				s.ticks(v, v+1, 0)
			}
		}, []float64{.5, .5}},
		{"in steps of five, felt every ten", func() { s.ticks(40, 45, 5); s.ticks(45, 50, 5) }, []float64{.5}},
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
