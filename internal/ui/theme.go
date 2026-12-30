package ui

import (
	"math"

	"github.com/bruhautomation/openigor/internal/paint"
)

// look is a set of colors: near-neutral ground, and one accent.
type look struct {
	top, low   paint.Ink // the background, from top to bottom
	card, line paint.Ink
	text, dim  paint.Ink
	accent, on paint.Ink // and what is written on it
	bad, hot   paint.Ink
	light      bool
}

func ink(v uint32) paint.Ink { return paint.Hex(v) }

func dusk(top, low, accent, on uint32) look {
	w := ink(0xffffff)
	return look{ink(top), ink(low), w.At(.065), w.At(.07), ink(0xf3f5f4), ink(0x98a09d), ink(accent), ink(on), ink(0xff7f70), ink(0xffb454), false}
}

// bright is how bright a color is to the eye, 0 to 1.
func bright(c [3]uint8) float64 {
	f := func(v uint8) float64 { return math.Pow(float64(v)/255, 2.2) }
	return .2126*f(c[0]) + .7152*f(c[1]) + .0722*f(c[2])
}

// lookOf makes the colors of everything out of the one that was chosen. Whatever it is, it can be read
// on its ground, and words can be read on it.
func lookOf(ground string, c [3]uint8) look {
	of := func(c [3]uint8) paint.Ink { return paint.Ink{R: c[0], G: c[1], B: c[2], A: 1} }
	white, black, a := ink(0xffffff), ink(0x000000), of(c)
	is := func(k paint.Ink) float64 { return bright([3]uint8{k.R, k.G, k.B}) }
	if ground == "light" {
		for i := 0; i < 40 && is(a) > .17; i++ {
			a = paint.Mix(a, black, .06)
		}
		return look{ink(0xf7f7f5), ink(0xeeeeeb), white, ink(0x1a1c1b).At(.08), ink(0x1c1f1e), ink(0x666d6a), a, white, ink(0xb3311d), ink(0xa85c00), true}
	}
	for i := 0; i < 40 && is(a) < .24; i++ {
		a = paint.Mix(a, white, .06)
	}
	k := dusk(0x171919, 0x0d0e0e, 0, 0)
	k.top, k.low = paint.Mix(k.top, a, .02), paint.Mix(k.low, a, .012)
	if ground == "black" {
		k.top, k.low = black, black
	}
	k.accent, k.on = a, paint.Mix(black, a, .08)
	return k
}

var looks = map[string]look{
	"green":  dusk(0x161a19, 0x0c0e0e, 0x4fd6a0, 0x05140e),
	"blue":   dusk(0x15181d, 0x0c0e11, 0x7fb0ff, 0x071226),
	"amber":  dusk(0x1b1815, 0x100e0c, 0xffb066, 0x221103),
	"violet": dusk(0x19171d, 0x0f0d12, 0xc3a0ff, 0x170a2b),
	// night is what every look turns to when warm colors are wanted at night.
	"night": {ink(0x0c0706), ink(0x050202), ink(0xff9a70).At(.06), ink(0xff9a70).At(.07), ink(0xd99a80), ink(0x8c5c4b),
		ink(0xcf7048), ink(0x1a0703), ink(0xd9604a), ink(0xd98a4a), false},
}

// backdrop is the background of every page of ours.
func (k look) backdrop(c *paint.Canvas) { c.Fade(c.Rect, k.top, k.low) }
