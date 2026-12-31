package linux

import (
	"errors"
	"image"
	"testing"
	"unsafe"

	"github.com/bruhautomation/openigor/internal/hw"
)

type fbFake struct {
	at     uint32
	level  uintptr
	pans   int
	closed bool
	broken bool
}

func (f *fbFake) pan(v *fbVar) error {
	if f.broken {
		return errors.New("no")
	}
	f.at, f.pans = v.y, f.pans+1
	return nil
}
func (f *fbFake) blank(l uintptr) error { f.level = l; return nil }
func (f *fbFake) close() error          { f.closed = true; return nil }

func fbLook(w, h, all, red uint32) fbVar {
	return fbVar{w: w, h: h, allW: w, allH: all, bits: 32, red: fbBits{red, 8, 0}, green: fbBits{8, 8, 0}, blue: fbBits{16 - red, 8, 0}}
}

func TestFramebufferLayout(t *testing.T) {
	if n := unsafe.Sizeof(fbVar{}); n != 160 {
		t.Errorf("what is asked is %d bytes", n)
	}
	if n, want := unsafe.Sizeof(fbFix{}), 48+4*unsafe.Sizeof(uintptr(0)); n != want {
		t.Errorf("what is told is %d bytes and not %d", n, want)
	}
}

// Whatever changes, what shows is the whole canvas: in turn on two pictures, and on the one there is.
func TestFramebuffer(t *testing.T) {
	const w, h, line = 30, 20, 32 * 4 // lines are longer than what shows of them
	for _, all := range []uint32{h, 2 * h, 3 * h} {
		for _, red := range []uint32{0, 16} {
			card, mem := &fbFake{}, make([]byte, line*int(all))
			f, err := newFB(card, fbLook(w, h, all, red), line, mem)
			if err != nil {
				t.Fatal(err)
			}
			c := image.NewRGBA(image.Rect(0, 0, w, h))
			seen := map[uint32]bool{}
			shows := func(what string) {
				t.Helper()
				seen[card.at] = true
				for y := range h {
					for x := range w {
						at, p := (int(card.at)+y)*line+x*4, c.PixOffset(x, y)
						if mem[at+int(red)/8] != c.Pix[p] || mem[at+1] != c.Pix[p+1] || mem[at+2-int(red)/8] != c.Pix[p+2] {
							t.Fatalf("%s, %d lines, red at %d: (%d, %d) is wrong", what, all, red, x, y)
						}
					}
				}
			}
			for n := range 6 {
				<-f.Ready()
				r := image.Rect(n, n, n+9, n+7)
				for y := r.Min.Y; y < r.Max.Y; y++ {
					for x := r.Min.X; x < r.Max.X; x++ {
						p := c.PixOffset(x, y)
						c.Pix[p], c.Pix[p+1], c.Pix[p+2] = byte(n*40+x), byte(y), byte(200-n)
					}
				}
				if err := f.Show(c, []image.Rectangle{r}, hw.Turn(0)); err != nil {
					t.Fatal(err)
				}
				shows("painted")
			}
			if want := min(int(all)/h, 2); len(seen) != want {
				t.Errorf("%d pictures took turns and not %d", len(seen), want)
			}
			// Dark, nothing is shown, but what is painted there shows once it is lit and painted again.
			if err := f.Power(false); err != nil || card.level != 4 {
				t.Fatal(err, card.level)
			}
			<-f.Ready()
			pans := card.pans
			c.Pix[0] = 99
			if err := f.Show(c, []image.Rectangle{image.Rect(0, 0, 1, 1)}, 0); err != nil || card.pans != pans {
				t.Fatal("it showed something in the dark", err)
			}
			if err := f.Power(true); err != nil || card.level != 0 || card.pans != pans+1 {
				t.Fatal(err, card.level)
			}
			<-f.Ready()
			if err := f.Show(c, nil, 0); err != nil {
				t.Fatal(err)
			}
			shows("lit again")
			card.broken = true
			if f.Show(c, nil, 0) == nil {
				t.Error("a frame that did not show was not told")
			}
			if f.Close(); !card.closed {
				t.Error("it stayed open")
			}
		}
	}
}

func TestFramebufferRefuses(t *testing.T) {
	good := fbLook(30, 20, 40, 16)
	few, odd := good, good
	few.bits, odd.green.offset = 16, 5
	for what, f := range map[string]func() (*fb, error){
		"16 bits":        func() (*fb, error) { return newFB(&fbFake{}, few, 128, make([]byte, 5120)) },
		"other colors":   func() (*fb, error) { return newFB(&fbFake{}, odd, 128, make([]byte, 5120)) },
		"short lines":    func() (*fb, error) { return newFB(&fbFake{}, good, 100, make([]byte, 5120)) },
		"too little":     func() (*fb, error) { return newFB(&fbFake{}, good, 128, make([]byte, 2000)) },
		"nothing at all": func() (*fb, error) { return newFB(&fbFake{}, fbLook(0, 0, 0, 16), 128, make([]byte, 5120)) },
	} {
		if _, err := f(); err == nil {
			t.Error("taken all the same:", what)
		}
	}
	if _, err := OpenFB("/dev/null"); err == nil {
		t.Error("/dev/null is a panel")
	}
}
