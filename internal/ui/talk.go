package ui

import (
	"fmt"
	"image"

	"github.com/bruhautomation/openigor/internal/paint"
	"github.com/bruhautomation/openigor/internal/voice"
)

// drawVoice is the conversation: light or bars that move with it, and the words. A timer that rings has the same screen.
func (s *Shell) drawVoice() []image.Rectangle {
	k, u, w, h := s.look, s.u, float32(s.w), float32(s.h)
	if s.night && s.Set.Is("night.red") {
		k = looks["night"]
	}
	s.lively = true
	v := s.Voice
	bx, by, size := w/2, h*.36, 190*u
	words := h * .66
	if !s.wide() {
		by, words = h*.36, h*.56
	}
	how, dark := s.Set.Str("voice.look"), float32(.95)
	if how == "edge" { // what was on the screen stays to be seen, and the words are in its middle
		words, dark = h*.5, .93
	}
	parts := s.talking(k, how, bx, by, size)

	title, line, small := "", "", ""
	switch v.Phase {
	case voice.Listening:
		if title = "Listening"; v.Say != "" {
			title, line, small = "", v.Say, "Say this now"
		}
	case voice.Thinking:
		line = v.Heard
	case voice.Replying:
		if s.Set.Is("voice.words") {
			line, small = v.Reply, v.Heard
		}
	case voice.Failed:
		line = v.Note
	}
	if s.Ringing != "" {
		title, line, small = s.Ringing, "", ""
		if title == "Timer" {
			title = "Time is up"
		} else {
			title += " is done"
		}
	}
	parts = append(parts, part{id: "words", r: s.box(40*u, words-150*u, w-80*u, 300*u), key: title + "\n" + line + "\n" + small, draw: func(c *paint.Canvas) {
		if title != "" {
			c.Text(plain, 46*u, paint.Fit(plain, 46*u, title, w-120*u), w/2, words, .5, k.text)
		}
		if line == "" {
			return
		}
		size, most := 42*u, 4
		lines := paint.Wrap(plain, size, line, w-150*u, most)
		if len(lines) > 2 {
			size = 34 * u
			lines = paint.Wrap(plain, size, line, w-150*u, 5)
		}
		gap := size * 1.34
		top := words
		if small != "" {
			y := words - gap*float32(len(lines)-1)/2 - 62*u
			c.Text(plain, 26*u, paint.Fit(plain, 26*u, small, w-160*u), w/2, y, .5, k.dim)
			top += 10 * u
		}
		c.Block(plain, size, lines, w/2, top, .5, gap, k.text)
	}})
	if s.Ringing != "" {
		bw, sy := 320*u, h-150*u
		parts = append(parts, part{id: "stop", r: s.box(w/2-bw/2, sy, bw, 100*u), key: s.lit("stop"), tap: s.hush, draw: func(c *paint.Canvas) {
			c.Round(w/2-bw/2, sy, bw, 100*u, 50*u, s.press_(k.accent.At(.95), "stop"))
			c.Text(bold, 38*u, "Stop", w/2, sy+50*u, .5, k.on)
		}})
	}
	return s.talk.show(s.w, s.h, fmt.Sprint(s.lookName, s.underNo, how), func(c *paint.Canvas) {
		if k.light {
			k.backdrop(c)
			return
		}
		s.darkened(onVoice, c, dark)
	}, parts)
}
