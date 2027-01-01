package surface

import "testing"

// The plates, keys and holes of the looks for the day are gray, not beige or brown, and can be read.
func TestGray(t *testing.T) {
	for _, name := range []string{"day", "evening", "medium"} {
		k := themes[name]
		for what, c := range map[string]rgb{"plate": k.body, "light edge": k.lip, "dark edge": k.dip, "hole": k.slot, "text": k.txt, "quiet": k.dim, "key": k.key, "key below": k.key2} {
			if c.r > c.b || c.b-c.r > 16 {
				t.Errorf("%s: its %s is %v", name, what, c)
			}
		}
	}
}

// What a light fills its fader with is gray too, however warm the light is.
func TestGrayLight(t *testing.T) {
	t.Parallel()
	s, now := built(t, 1280, 800, Room{Theme: "medium", Things: []Item{{ID: "light.a", Kind: "light", Dim: true, Warm: true}}, Pages: []Page{{Name: "One", Parts: []Elem{{Kind: "fader", Name: "X", Of: []string{"light.a"}, At: [4]Num{num(100), num(100), num(165), num(446)}}}}}})
	w := 1.
	s.SetState("light.a", State{V: 60, W: &w})
	for range 200 {
		*now += .016
		s.Step()
	}
	f := s.look.parts[0].(*fader)
	c := s.Canvas.RGBAAt(int(f.slot.x+f.slot.w/2), int(f.slot.y+f.slot.h*.9))
	if c.R > c.B+4 || c.R < 90 {
		t.Errorf("it is %v", c)
	}
}
