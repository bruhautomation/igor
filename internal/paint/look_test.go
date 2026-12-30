package paint

import (
	"image/png"
	"os"
	"sort"
	"testing"
)

// With OPENIGOR_SHOTS set, a picture of the icons is left there to be looked at.
func TestLook(t *testing.T) {
	c := New(1280, 720)
	c.Fade(c.Rect, Hex(0x0b1714), Hex(0x050a0c))
	iris := Hex(0x35e0a1)
	names := Icons()
	sort.Strings(names)
	for i, n := range names {
		c.Icon(n, 40+float32(i%20)*62, 120+float32(i/20)*62, 40, Hex(0xe8f2ec))
	}
	c.Text(Regular, 64, "OpenIgor", 40, 665, 0, iris)
	c.Arc(1200, 650, 40, 10, -130, 60, iris)
	if dir := os.Getenv("OPENIGOR_SHOTS"); dir != "" {
		f, err := os.Create(dir + "/icons.png")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		_ = png.Encode(f, c)
	}
}

func TestWrap(t *testing.T) {
	l := Wrap(Regular, 30, "The lights in the attic are off and the front door is locked for the night", 300, 3)
	if len(l) != 3 {
		t.Fatal(l)
	}
	for _, s := range l {
		if Width(Regular, 30, s) > 300 {
			t.Errorf("%q is too wide", s)
		}
	}
}

func BenchmarkDraw(b *testing.B) {
	c, back := New(1280, 720), New(1280, 720)
	green := Hex(0x35e0a1)
	for name, f := range map[string]func(){
		"glow":  func() { c.Glow(640, 360, 280, green) },
		"copy":  func() { c.Copy(back.RGBA, 0, 0) },
		"blend": func() { c.Blend(back.RGBA, 0, 0, .5) },
		"fade":  func() { c.Fade(c.Rect, green, Hex(0)) },
		"scale": func() { c.Scale(back.RGBA, c.Rect, 10, 10, 1200, 700) },
		"round": func() { c.Round(100, 100, 400, 200, 30, green.At(.5)) },
		"arc":   func() { c.Arc(640, 360, 200, 12, 0, 270, green) },
		"text":  func() { c.Text(Bold, 40, "Good evening", 100, 100, 0, green) },
	} {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				f()
			}
		})
	}
}
