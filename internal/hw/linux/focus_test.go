package linux

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/bruhautomation/openigor/internal/hw"
)

var moving = Lens{Path: "/dev/x", Motor: "X", Far: 100, Near: 800}

// stripes is a raw picture of stripes whose contrast falls the further the lens is from where it is sharp.
func stripes(c Camera, lens, sharp int, contrast float64) []byte {
	d := float64(lens-sharp) / 130
	deep := contrast * 200 / (1 + d*d)
	raw := make([]byte, c.row()*c.Size[1])
	for y := range c.Size[1] {
		for x := 0; x < c.Size[0]; x += 4 {
			var p [4]int
			for i := range p {
				p[i] = c.Black + 250 + rand.IntN(9) - 4
				if (x+i)/16%2 == 0 {
					p[i] += int(deep)
				}
			}
			o := raw[y*c.row()+x/4*5:]
			o[0], o[1], o[2] = byte(p[0]), byte(p[0]>>8|p[1]<<2), byte(p[1]>>6|p[2]<<4)
			o[3], o[4] = byte(p[2]>>4|p[3]<<6), byte(p[3]>>2)
		}
	}
	return raw
}

func TestFocus(t *testing.T) {
	c := Camera{Size: [2]int{320, 240}, First: "gbrg", Black: 64, Lens: moving}
	for _, sharp := range []int{100, 180, 333, 455, 610, 800} {
		at, moves := 0, 0
		f := focuser{Camera: c, move: func(to int) { at = to; moves++ }}
		settle := func(sharp int, contrast float64) int {
			for n := range 60 {
				if f.look(stripes(c, at, sharp, contrast)) && !f.busy {
					return n
				}
			}
			t.Fatal("it finds no end")
			return 0
		}
		f.begin()
		if n := settle(sharp, 1); math.Abs(float64(at-sharp)) > 40 || n > 22 {
			t.Errorf("sharp at %d, but it stands at %d after %d pictures", sharp, at, n)
		}
		was := moves
		for range 30 {
			f.look(stripes(c, at, sharp, 1))
		}
		if moves != was {
			t.Error("it goes on moving")
		}
		f.begin() // the camera was off for a while, and nothing has changed
		if settle(sharp, 1); moves != was+1 {
			t.Error("it looks again for what it knew")
		}
		other := 900 - sharp // somebody carries the device elsewhere
		for range 40 {
			f.look(stripes(c, at, other, 1))
		}
		if math.Abs(float64(at-other)) > 40 && math.Abs(float64(sharp-other)) > 100 {
			t.Errorf("it does not follow from %d to %d: %d", sharp, other, at)
		}
	}
	// a bare wall: somewhere sensible, and calm
	at := 0
	f := focuser{Camera: c, move: func(to int) { at = to }}
	f.begin()
	for range 40 {
		f.look(stripes(c, at, 700, 0))
	}
	if at < moving.Far || at > moving.Near || f.busy {
		t.Error("a bare wall ends at", at, f.busy)
	}
}

func TestUpright(t *testing.T) {
	for _, x := range []struct {
		back     bool
		held, by hw.Turn
	}{{false, 90, 0}, {true, 90, 0}, {false, 180, 90}, {true, 180, 270}, {false, 0, 270}, {true, 0, 90}, {false, 270, 180}, {true, 270, 180}} {
		if by := OpenCamera(Camera{Upright: 90, Turns: true, Back: x.back}).(hw.Upright).Upright(x.held); by != x.by {
			t.Errorf("%+v: %d", x, by)
		}
	}
	if by := OpenCamera(Camera{}).(hw.Upright).Upright(90); by != 0 {
		t.Error("it turns what it knows nothing about")
	}
}

func TestLens(t *testing.T) {
	for _, l := range []Lens{{Path: "/dev/x"}, {Path: "/dev/x", Motor: "X", Far: 500, Near: 100}, {Path: "/dev/x", Motor: "X", Near: 2000}} {
		if l.Check() == nil {
			t.Errorf("%+v is accepted", l)
		}
	}
	if moving.Check() != nil || (Lens{}).Check() != nil {
		t.Error("a good one is refused")
	}
}
