package surface

import "testing"

// A finger across an upright slider is a swipe and leaves it alone; one that goes up holds it, and goes
// on holding it however far it strays.
func TestAcrossASlider(t *testing.T) {
	moved := 0
	s := &Surface{seconds: func() float64 { return 0 }, look: &look{u: 1}, fingers: map[int]*finger{}}
	put := func(id int, upright bool) {
		s.fingers[id] = &finger{x: 100, y: 100, upright: upright, move: func(_, _, _, _ float64) { moved++ }}
	}
	put(1, true)
	s.Move(1, 160, 110)
	if _, moves := s.Held(1); moves || moved != 0 {
		t.Error("a swipe moved the slider")
	}
	s.Up(1, true)
	put(2, true)
	s.Move(2, 102, 60)
	s.Move(2, 200, 60)
	if _, moves := s.Held(2); !moves || moved != 2 {
		t.Error("the slider let go of a finger that had moved it")
	}
	put(3, false)
	s.Move(3, 160, 100)
	if _, moves := s.Held(3); !moves || moved != 3 {
		t.Error("a control that goes sideways did not")
	}
}
