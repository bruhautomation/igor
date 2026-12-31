package surface

import (
	"fmt"
	"hash/fnv"
	"image"
	"math"
	"strings"
)

// A finger holds the control it came down on until it leaves the glass. Nothing jumps to a finger:
// a control moves by as much as the finger has.
type finger struct {
	x, y  float64
	moved bool
	// upright is a control that only goes up and down: a finger that sets out sideways means the page.
	upright bool
	which   int  // the place it is on
	grip    bool // it has a slider or a knob
	move    func(dx, dy, x, y float64)
	tap     func()
	up      func()
}

const start = 5 // units a finger goes before it is a drag and not a tap

// Down, Move and Up are a finger on the glass, in the canvas's pixels. Up with lost is a finger the
// device took away: it is no tap.
func (s *Surface) Down(id, px, py int) {
	if s.look == nil || s.fingers[id] != nil {
		return
	}
	s.now = s.seconds()
	x, y := float64(px), float64(py)
	s.gripped = false
	f := s.grab(x, y)
	if f == nil {
		return
	}
	f.x, f.y, f.which, f.grip = x, y, s.which, s.gripped
	s.gripped = false
	s.fingers[id] = f
}

func (s *Surface) Move(id, px, py int) {
	f := s.fingers[id]
	if f == nil {
		return
	}
	s.now, s.which = s.seconds(), f.which
	x, y := float64(px), float64(py)
	dx, dy := x-f.x, y-f.y
	if !f.moved {
		if math.Hypot(dx, dy) < start*s.look.u {
			return
		}
		if f.upright && math.Abs(dx) > math.Abs(dy) {
			return
		}
		f.moved = true
	}
	if f.move != nil {
		f.move(dx, dy, x, y)
	}
}

func (s *Surface) Up(id int, lost bool) {
	f := s.fingers[id]
	if f == nil {
		return
	}
	s.now, s.which = s.seconds(), f.which
	delete(s.fingers, id)
	s.gripped = f.grip
	if f.tap != nil && !f.moved && !lost {
		f.tap()
	}
	if f.up != nil {
		f.up()
	}
	if s.gripped = false; f.grip && !lost {
		s.Lift()
	}
}

// Touched says whether a finger is on a control.
func (s *Surface) Touched() bool { return len(s.fingers) > 0 }

// grab finds what is under a finger, the top one first; nil is the bare plate.
func (s *Surface) grab(x, y float64) *finger {
	for i := len(s.look.parts) - 1; i >= 0; i-- {
		s.which = s.look.place(s.look.parts[i])
		if f := s.look.parts[i].grab(s, x, y); f != nil {
			return f
		}
	}
	return nil
}

// place is a number for where a part is on its page. What is in the same place on every page, such as the tabs, has the
// same one on each of them.
func (l *look) place(p part) int {
	at, h := p.area(), fnv.New32a()
	fmt.Fprint(h, math.Round(float64(at.Min.X)/l.u/4), math.Round(float64(at.Min.Y)/l.u/4))
	return int(h.Sum32() >> 1 % 9973)
}

// Click is heard as the part that the finger is on.
func (s *Surface) Click(what string, k float64) {
	switch {
	case what == Grip:
		s.gripped = true
	case what == Tap && s.gripped: // it was heard as the finger took it
		return
	}
	s.Heard(what, s.which, k)
}

// Held says whether a finger is on a control, and whether that control moves with it. One that does not,
// a key or a slider that a finger has only gone across, can be left to turn the page.
func (s *Surface) Held(id int) (held, moves bool) {
	f := s.fingers[id]
	return f != nil, f != nil && f.move != nil && (f.moved || !f.upright)
}

// Taps says whether a finger has pressed what it is on, or taken hold of it: it has not gone anywhere.
func (s *Surface) Taps(id int) bool {
	f := s.fingers[id]
	return f != nil && (f.tap != nil || f.grip) && !f.moved
}

// Slides says whether a finger moves a slider or a knob.
func (s *Surface) Slides(id int) bool {
	f := s.fingers[id]
	return f != nil && f.grip && f.moved
}

// At is the page that is up, and Order the pages a swipe comes by. Of a page under another, At is itself
// and Home the one it is under.
func (s *Surface) At() int { return s.page }

func (s *Surface) Home(n int) int {
	if n >= 0 && n < len(s.room.Pages) && s.room.Pages[n].Under > 0 {
		return s.room.Pages[n].Under - 1
	}
	return n
}

func (s *Surface) Order() (out []int) {
	for i, p := range s.room.Pages {
		if p.Under == 0 {
			out = append(out, i)
		}
	}
	return out
}

// Picture is a page as it is now, whether or not it is up; nil while that page is still being made. Only
// what changed since it was last asked for is drawn, so that a finger can pull it in at any time.
func (s *Surface) Picture(n int) *image.RGBA {
	l := s.looks[n]
	if l == nil || l.key != s.wanted {
		return nil
	}
	look, page := s.look, s.page
	s.look, s.page = l, n
	for _, p := range l.parts {
		p.step(s, .004)
	}
	s.renew(l)
	s.look, s.page = look, page
	return l.pic
}

// Ahead draws one page that nobody has seen yet, and says whether there was one.
func (s *Surface) Ahead() bool {
	for n, l := range s.looks {
		if l.pic == nil {
			return s.Picture(n) != nil
		}
	}
	return false
}

func catch(v float64) float64 {
	for _, c := range []float64{0, 25, 50, 75, 100} {
		if math.Abs(v-c) < 2.2 {
			return c
		}
	}
	return v
}

// Fine is how far the notches along a slider are from each other, in hundredths of the way: a device that can shake
// lets them be felt.
const Fine = 10.

// ticks tells of a notch that something slides past, stronger at the ends. A finger that passes several between two
// pictures makes one of them. steps is how far it moves at a time, 0 for freely.
func (s *Surface) ticks(a, b, steps float64) {
	n := max(steps, Fine)
	from, to := math.Round(a/n), math.Round(b/n)
	switch {
	case from == to:
	case b <= 0 || b >= 100:
		s.Heard(Notch, int(to), 1)
	default:
		s.Heard(Notch, int(to), .5)
	}
}

// press sends a key's press, or turns the page.
func (s *Surface) press(e Elem) {
	if e.Wait > 0 && s.count == nil {
		s.count = &count{e: e, till: s.now + float64(e.Wait), which: s.which}
		return
	}
	for id, v := range e.Set {
		if c := s.byID[id]; c != nil {
			if c.Kind == "light" && !c.Dim && v > 0 {
				v = 100
			}
			s.set(c, v)
		}
	}
	s.match(e.Match)
	if e.Page > 0 {
		s.Page(e.Page - 1)
	}
	if e.Press == "" {
		return
	}
	s.lit = e.Press
	for _, c := range s.things { // what follows is the house's doing: let it show at once
		c.calm = 0
	}
	cmd := Command{ID: e.Press, Press: true}
	if strings.HasPrefix(e.Press, "volume_") {
		cmd.Step = s.stride(e)
	}
	s.Send(cmd)
}
