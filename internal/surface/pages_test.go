package surface

import (
	"bytes"
	"testing"
	"time"
)

// A page that kept its picture while the house changed looks the same as one that is drawn fresh, and
// turning to it draws only what changed.
func TestPagesKeepTheirPictures(t *testing.T) {
	at := func(x, y, w, h float64) [4]Num { return [4]Num{num(x), num(y), num(w), num(h)} }
	room := Room{Name: "Test", Things: []Item{{ID: "light.a", Name: "A", Kind: "light", Dim: true}, {ID: "light.b", Name: "B", Kind: "light", Dim: true}},
		Pages: []Page{
			{Name: "One", Parts: []Elem{{Kind: "fader", Of: []string{"light.a"}, At: at(58, 120, 200, 500)}}},
			{Name: "Two", Parts: []Elem{{Kind: "fader", Of: []string{"light.a"}, At: at(58, 120, 200, 500)}, {Kind: "fader", Of: []string{"light.b"}, At: at(600, 120, 200, 500)}}},
		}}
	now := 0.0
	make := func() *Surface {
		s := New(1280, 720)
		s.seconds = func() float64 { return now }
		s.SetRoom(room)
		for i := 0; i < 500 && (s.Building() || s.looks[1] == nil); i++ {
			s.Step()
			time.Sleep(5 * time.Millisecond)
		}
		return s
	}
	settle := func(s *Surface) {
		for i := 0; i < 400; i++ {
			now += .02
			s.Step()
			s.Picture(1)
		}
	}
	old := make()
	settle(old)
	kept := old.Picture(1)
	if kept == nil || kept == old.Canvas {
		t.Fatal("a page has no picture of its own")
	}
	before := bytes.Clone(kept.Pix)
	now += 60
	for _, s := range []float64{80, 30, 65} {
		old.SetState("light.b", State{V: s})
		settle(old)
	}
	if bytes.Equal(before, kept.Pix) {
		t.Error("the page did not follow the house")
	}
	fresh := make()
	fresh.SetState("light.b", State{V: 65})
	settle(fresh)
	if !bytes.Equal(old.Picture(1).Pix, fresh.Picture(1).Pix) {
		t.Error("a page that was kept is not what a fresh one is")
	}
	old.Page(1)
	if d, _ := old.Step(); old.Canvas != kept || len(d) != 1 || d[0] != kept.Rect {
		t.Errorf("turning the page gave %v", d)
	}
	if d := old.renew(old.look); len(d) != 0 {
		t.Errorf("a page at rest was drawn again: %v", d)
	}
}
