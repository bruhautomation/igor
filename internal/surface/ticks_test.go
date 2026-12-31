package surface

import (
	"slices"
	"testing"
)

func TestEveryNotchClicks(t *testing.T) {
	var got []float64
	s := &Surface{Click: func(what string, k float64) {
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
		{"a full slide in one movement", func() { s.ticks(0, 100, 10, 100) }, []float64{.45, .45, .45, .45, .65, .45, .45, .45, .45, 1}},
		{"and back", func() { s.ticks(100, 0, 10, 100) }, []float64{.45, .45, .45, .45, .65, .45, .45, .45, .45, 1}},
		{"no notch passed", func() { s.ticks(41, 44, 10, 100) }, nil},
		{"one", func() { s.ticks(44, 46, 10, 100) }, []float64{.65}},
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
