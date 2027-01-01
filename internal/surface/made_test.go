package surface

import "testing"

// A control that is tapped and sets lights is on while they are as it says.
func TestControlSets(t *testing.T) {
	t.Parallel()
	light := func(id string) Item { return Item{ID: id, Name: id, Kind: "light", Dim: true} }
	s, now := built(t, 1280, 800, Room{Things: []Item{light("light.a"), light("light.b")},
		Pages: []Page{{Name: "One", Parts: []Elem{{Kind: "control", Name: "Evening", By: "tap", Light: "set", Set: map[string]float64{"light.a": 60, "light.b": 0},
			At: [4]Num{num(100), num(100), num(200), num(100)}, Size: [2]float64{200, 100},
			Parts: []Elem{{Kind: "box", At: [4]Num{num(0), num(0), num(200), num(100)}, Show: "on"}}}}}}})
	s.Send = func(Command) {}
	s.SetState("light.a", State{V: 20})
	s.SetState("light.b", State{V: 50})
	*now++
	s.Step()
	m := s.look.parts[0].(*made)
	if _, on, _, _, _ := m.state(s); on {
		t.Error("it is on before anybody tapped it")
	}
	x, y := m.at.mid()
	s.Down(1, int(x), int(y))
	s.Up(1, false)
	*now++
	s.Step()
	if _, on, _, _, _ := m.state(s); !on || s.byID["light.a"].v != 60 || s.byID["light.b"].v != 0 {
		t.Errorf("after a tap it is on: %v, with the lights at %v and %v", on, s.byID["light.a"].v, s.byID["light.b"].v)
	}
}
