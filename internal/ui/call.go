package ui

import (
	"fmt"
	"image"

	"github.com/bruhautomation/igor/internal/kin"
	"github.com/bruhautomation/igor/internal/paint"
	"github.com/bruhautomation/igor/internal/voice"
)

// Pick opens the list of whom to talk to.
func (s *Shell) Pick() {
	s.Wake()
	if len(s.Others) == 0 {
		s.Say("call", "There is no other device yet")
		return
	}
	s.panel.to, s.setting.to = 0, 0
	s.picking = true
}

// Called is told how the intercom goes.
func (s *Shell) Called(c kin.CallState) {
	if c.Phase != kin.Off {
		s.picking = false
	} else if c.Note != "" {
		s.Say("call", c.Note)
	}
	s.Call = c
}

// drawCall is the intercom: whom to call, and the call.
func (s *Shell) drawCall() []image.Rectangle {
	k, u, w, h := s.look, s.u, float32(s.w), float32(s.h)
	if s.night && s.Set.Is("night.red") {
		k = looks["night"]
	}
	var parts []part
	button := func(id, name string, x, y, bw float32, strong bool, tap func()) {
		parts = append(parts, part{id: id, r: s.box(x, y, bw, 100*u), key: name + s.lit(id), tap: tap, draw: func(c *paint.Canvas) {
			fill, fg := k.text.At(.1), k.text
			if strong {
				fill, fg = k.accent.At(.95), k.on
			}
			c.Round(x, y, bw, 100*u, 50*u, s.press_(fill, id))
			c.Text(bold, 34*u, name, x+bw/2, y+50*u, .5, fg)
		}})
	}
	if s.Call.Phase == kin.Off {
		parts = append(parts, part{id: "title", r: s.box(40*u, 30*u, w-80*u, 80*u), draw: func(c *paint.Canvas) {
			c.Text(bold, 42*u, "Talk to", w/2, 70*u, .5, k.text)
		}})
		type who struct {
			id, name, room string
			tap            func()
		}
		all := []who{{"all", "Everyone", "One way", func() { s.Do.Call("everyone", "") }}}
		for _, p := range s.Others {
			room := p.Room
			if room == p.Name {
				room = ""
			}
			all = append(all, who{p.ID, p.Name, room, func() { s.Do.Call("call", p.ID) }})
		}
		cols, gap := 2, 18*u
		if s.wide() {
			cols = 3
		}
		tw := (w - 88*u - gap*float32(cols-1)) / float32(cols)
		rows := int((h - 290*u) / (118*u + gap))
		all = all[:min(len(all), cols*rows)]
		for i, p := range all {
			x, y := 44*u+float32(i%cols)*(tw+gap), 130*u+float32(i/cols)*(118*u+gap)
			id := "to-" + p.id
			parts = append(parts, part{id: id, r: s.box(x, y, tw, 118*u), key: p.name + "\n" + p.room + s.lit(id), tap: p.tap, draw: func(c *paint.Canvas) {
				fill, fg := k.text.At(.08), k.text
				icon := "call"
				if p.id == "all" {
					fill, fg, icon = k.accent.At(.2), k.accent, "everyone"
				}
				c.Round(x, y, tw, 118*u, 28*u, s.press_(fill, id))
				c.Icon(icon, x+50*u, y+59*u, 44*u, fg)
				ty := y + 59*u
				if p.room != "" {
					ty = y + 42*u
					c.Text(plain, 23*u, paint.Fit(plain, 23*u, p.room, tw-120*u), x+92*u, y+80*u, 0, k.dim)
				}
				c.Text(bold, 30*u, paint.Fit(bold, 30*u, p.name, tw-120*u), x+92*u, ty, 0, k.text)
			}})
		}
		button("close", "Close", w/2-160*u, h-140*u, 320*u, false, func() { s.picking = false })
	} else {
		title, line, how := "", "", ""
		name := s.Call.With.Name
		phase := voice.Listening
		switch s.Call.Phase {
		case kin.Calling:
			title, line, phase = name, "Calling", voice.Thinking
		case kin.Ringing:
			title, line, phase = name, "is calling", voice.Thinking
		case kin.Talking:
			title, line = name, "You can talk"
			if s.Call.Deaf {
				line = "Their microphone is off"
			}
			if s.Set.Is("voice.mute") {
				line = "Your microphone is off"
			}
		case kin.Telling:
			title, line = "Everyone", "They can hear you"
			if s.Set.Is("voice.mute") {
				line = "Your microphone is off"
			}
		case kin.Hearing:
			title, line, phase = name, "to everyone", voice.Replying
		}
		if s.Set.Is("intercom.stop") && !s.Set.Is("voice.mute") {
			how = map[kin.Phase]string{kin.Calling: "Say “stop” to cancel", kin.Talking: "Say “stop” to hang up", kin.Telling: "Say “stop” when you are done", kin.Hearing: "Say “stop” to end it here"}[s.Call.Phase]
		}
		s.lively = true
		s.glow.step(s.dt, phase, s.level, false)
		s.bars.step(s.dt, phase, &s.glow, false)
		parts = append(parts, s.talking(k, s.Set.Str("voice.look"), w/2, h*.3, 180*u)...)
		parts = append(parts,
			part{id: "words", r: s.box(40*u, h*.53-50*u, w-80*u, 180*u), key: title + "\n" + line + "\n" + how, draw: func(c *paint.Canvas) {
				c.Text(bold, 48*u, paint.Fit(bold, 48*u, title, w-120*u), w/2, h*.53, .5, k.text)
				c.Text(plain, 30*u, line, w/2, h*.53+58*u, .5, k.dim)
				c.Text(plain, 26*u, how, w/2, h*.53+104*u, .5, k.dim)
			}})
		y, end := h-150*u, func() { s.Do.Call("end", "") }
		if s.Call.Phase == kin.Ringing {
			bw := min((w-120*u)/2, 320*u)
			button("no", "Not now", w/2-bw-12*u, y, bw, false, end)
			button("yes", "Answer", w/2+12*u, y, bw, true, func() { s.Do.Call("accept", "") })
		} else {
			what := map[kin.Phase]string{kin.Calling: "Cancel", kin.Talking: "Hang up", kin.Telling: "Done", kin.Hearing: "Stop"}[s.Call.Phase]
			button("end", what, w/2-160*u, y, 320*u, true, end)
		}
	}
	return s.calls.show(s.w, s.h, fmt.Sprint(s.lookName, s.underNo, s.Call.Phase, len(s.Others)), func(c *paint.Canvas) {
		if k.light {
			k.backdrop(c)
			return
		}
		s.darkened(onCall, c, .95)
	}, parts)
}
