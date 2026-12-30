package surface

import (
	"testing"
	"time"
)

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

// An alarm is not turned off by a swipe to another page, only by its bolt.
func TestTheBoltHasToBeTaken(t *testing.T) {
	sent := 0
	now := 0.0
	s := New(720, 1280)
	s.seconds = func() float64 { return now }
	s.Send = func(Command) { sent++ }
	s.SetRoom(Room{Things: []Item{{ID: "alarm.a", Name: "Alarm", Kind: "alarm"}},
		Pages: []Page{{Name: "Alarm", Parts: []Elem{{Kind: "slide", Of: []string{"alarm.a"}, At: [4]Num{num(58), num(300), num(1164), num(120)}}}}}})
	for i := 0; i < 500 && s.Building(); i++ {
		s.Step()
		time.Sleep(5 * time.Millisecond)
	}
	s.SetState("alarm.a", State{V: 1})
	still := func() {
		for i := 0; i < 200; i++ {
			now += .05
			s.Step()
		}
	}
	still()
	var b *slide
	for _, p := range s.look.parts {
		if is, ok := p.(*slide); ok {
			b = is
		}
	}
	if b == nil {
		t.Fatal("no bolt")
	}
	across := func(x0, x1 float64) {
		y := int(b.at.y + b.at.h/2)
		s.Down(1, int(x0), y)
		for i := 1; i <= 20; i++ {
			s.Move(1, int(x0+(x1-x0)*float64(i)/20), y)
		}
		s.Up(1, false)
		still()
	}
	across(b.at.x+b.at.w/2, b.at.x+b.at.w)
	across(b.at.x+b.at.w-5, b.at.x)
	if sent != 0 {
		t.Fatal("a swipe turned the alarm off")
	}
	at, _, _ := b.state(s)
	across(float64(at)+b.gripW/2, b.at.x+b.at.w)
	if sent == 0 {
		t.Error("the bolt does nothing")
	}
}
