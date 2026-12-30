package ui

import "github.com/bruhautomation/openigor/internal/paint"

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

var looks = map[string]look{
	"green":  dusk(0x161a19, 0x0c0e0e, 0x4fd6a0, 0x05140e),
	"blue":   dusk(0x15181d, 0x0c0e11, 0x7fb0ff, 0x071226),
	"amber":  dusk(0x1b1815, 0x100e0c, 0xffb066, 0x221103),
	"violet": dusk(0x19171d, 0x0f0d12, 0xc3a0ff, 0x170a2b),
	"light": {ink(0xf7f7f5), ink(0xeeeeeb), ink(0xffffff), ink(0x1a1c1b).At(.08), ink(0x1c1f1e), ink(0x666d6a),
		ink(0x0b7d58), ink(0xffffff), ink(0xb3311d), ink(0xa85c00), true},
	// night is what every look turns to when warm colors are wanted at night.
	"night": {ink(0x0c0706), ink(0x050202), ink(0xff9a70).At(.06), ink(0xff9a70).At(.07), ink(0xd99a80), ink(0x8c5c4b),
		ink(0xcf7048), ink(0x1a0703), ink(0xd9604a), ink(0xd98a4a), false},
}

// backdrop is the background of every page of ours.
func (k look) backdrop(c *paint.Canvas) { c.Fade(c.Rect, k.top, k.low) }
