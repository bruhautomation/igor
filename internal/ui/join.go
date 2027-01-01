package ui

import (
	"fmt"
	"image"
	"strings"

	"rsc.io/qr"

	"github.com/bruhautomation/igor/internal/paint"
	"github.com/bruhautomation/igor/internal/setup"
)

// Setting is told how the device comes into a Wi-Fi network, or is taken back to how it came.
func (s *Shell) Setting(is setup.State) {
	was := s.Joins
	s.Joins = is
	if is.Phase != setup.Open && s.typing != nil && s.typing.net != nil && !s.typing.net.here { // it is too late for what is being written
		s.unwrite()
	}
	if is.Phase != was.Phase && is.Phase != setup.Looking || is.Trouble != was.Trouble && is.Trouble != "" {
		if was.Phase == setup.Off || is.Trouble != "" {
			s.later = false
		}
		if is.Phase != setup.Off && !s.later {
			s.Show("home")
			s.picking = false
		}
	}
	switch {
	case is.Erasing && !was.Erasing:
		s.Wake()
		s.Say("restart", "Erasing everything")
	case is.Reset > 0:
		s.Wake()
		s.Say("restart", fmt.Sprintf("Keep holding to erase everything: %d", is.Reset))
	case was.Reset > 0 && !is.Erasing:
		s.Say("check", "Nothing was erased")
	}
}

// joining is whether that is what the first page shows.
func (s *Shell) joining() bool {
	return !s.later && (s.Joins.Phase == setup.Open || s.Joins.Phase == setup.Joining || s.Joins.Phase == setup.Looking && s.Joins.Network != "")
}

// invite is what a phone's camera reads to join a network without a password.
func invite(name string) string {
	return "WIFI:T:nopass;S:" + strings.NewReplacer(`\`, `\\`, `;`, `\;`, `,`, `\,`, `:`, `\:`, `"`, `\"`).Replace(name) + ";;"
}

// words is a text over some lines, and where the next one begins.
func (s *Shell) words(id string, f paint.Face, size float32, text string, x, y, wide, at float32, most int, ink paint.Ink) (part, float32) {
	u := s.u
	lines := paint.Wrap(f, size, text, wide, most)
	gap := size * 1.36
	left := x
	if at > 0 {
		left = x - wide/2
	}
	return part{id: id, r: s.box(left-4*u, y-gap, wide+8*u, gap*float32(len(lines)+1)), key: text, draw: func(c *paint.Canvas) {
		c.Block(f, size, lines, x, y, at, gap, ink)
	}}, y + gap*float32(len(lines))
}

// code is the one a phone's camera reads.
func (s *Shell) code(x, y, side float32) (part, bool) {
	code, err := qr.Encode(invite(s.Joins.Network), qr.M)
	if err != nil {
		return part{}, false
	}
	edge := side * .085
	return part{id: "code", r: s.box(x, y, side, side), key: s.Joins.Network, draw: func(c *paint.Canvas) {
		c.Round(x, y, side, side, side/15, paint.Hex(0xffffff))
		dot := (side - 2*edge) / float32(code.Size)
		for j := range code.Size {
			for i := range code.Size {
				if code.Black(i, j) {
					x0, y0 := int(x+edge+dot*float32(i)+.5), int(y+edge+dot*float32(j)+.5)
					x1, y1 := int(x+edge+dot*float32(i+1)+.5), int(y+edge+dot*float32(j+1)+.5)
					c.Fill(image.Rect(x0, y0, x1, y1), paint.Hex(0))
				}
			}
		}
	}}, true
}

// drawJoin is the page that brings the device into a network: here, or with a phone.
func (s *Shell) drawJoin() []image.Rectangle {
	k, u, w, h, is := s.look, s.u, float32(s.w), float32(s.h), s.Joins
	var parts []part
	words := func(id string, f paint.Face, size float32, text string, x, y, wide, at float32, most int, ink paint.Ink) float32 {
		p, next := s.words(id, f, size, text, x, y, wide, at, most, ink)
		parts = append(parts, p)
		return next
	}
	if is.Phase == setup.Open && s.choosing() {
		parts = s.drawNetworks()
	} else if is.Phase == setup.Open {
		side := 330 * u
		x, y, tx, ty, tw, at := 70*u, (h-side)/2, 70*u+side+60*u, (h-side)/2+24*u, w-side-200*u, float32(0)
		if !s.wide() {
			x, y, tx, ty, tw, at = (w-side)/2, h*.18, w/2, h*.18+side+80*u, w-100*u, .5
		}
		if p, ok := s.code(x, y, side); ok {
			parts = append(parts, p)
		}
		ty = words("title", bold, 40*u, "Connect me to your Wi-Fi", tx, ty, tw, at, 2, k.text) + 18*u
		if is.Trouble != "" {
			ty = words("trouble", plain, 26*u, is.Trouble, tx, ty, tw, at, 2, k.hot) + 22*u
		}
		ty = words("how", plain, 27*u, "Scan the code with your phone, or choose this network in its Wi-Fi settings:", tx, ty, tw, at, 3, k.dim) + 6*u
		ty = words("name", bold, 34*u, is.Network, tx, ty, tw, at, 1, k.accent) + 10*u
		words("page", plain, 23*u, "Then a page opens. If it does not, go to "+strings.TrimPrefix(is.Page, "http://"), tx, ty, tw, at, 2, k.dim)
	} else {
		title, line := "Joining “"+is.To+"”", "This takes up to a minute."
		if is.Phase == setup.Looking {
			title, line = "Looking for networks", "This takes a moment."
			if is.Known {
				title, line = "Looking for your Wi-Fi", "The networks I know are tried once more."
			}
		}
		words("title", bold, 42*u, title, w/2, h*.42, w-120*u, .5, 2, k.text)
		words("line", plain, 28*u, line, w/2, h*.42+78*u, w-120*u, .5, 2, k.dim)
	}
	if is.Known {
		bw, bh := 250*u, 74*u
		x, y := w-bw-44*u, h-bh-36*u
		if !s.wide() {
			x = (w - bw) / 2
		}
		parts = append(parts, part{id: "later", r: s.box(x, y, bw, bh), key: s.lit("later"), tap: func() { s.later = true }, draw: func(c *paint.Canvas) {
			c.Round(x, y, bw, bh, bh/2, s.press_(k.text.At(.1), "later"))
			c.Text(plain, 27*u, "Not now", x+bw/2, y+bh/2, .5, k.text)
		}})
	}
	return s.home.show(s.w, s.h, s.lookName+" join "+is.Phase, s.look.backdrop, append(parts, s.signs()))
}
