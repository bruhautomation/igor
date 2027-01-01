package ui

import (
	"fmt"
	"image"
	"math"
	"slices"

	"github.com/bruhautomation/openigor/internal/hw"
	"github.com/bruhautomation/openigor/internal/paint"
	"github.com/bruhautomation/openigor/internal/surface"
)

// The quick panel comes down from the top edge, over whatever is there.

func (s *Shell) sheetHeight() int {
	if s.wide() {
		return int(560 * s.u)
	}
	return int(850 * s.u)
}

// darkened is what an overlay lies on: the picture below it, with less light.
func (s *Shell) darkened(l layer, c *paint.Canvas, much float32) {
	if b := s.under[l]; b != nil && b.W() == c.W() {
		c.Copy(b.RGBA, 0, 0)
	}
	c.Fill(c.Rect, ink(0).At(much))
}

func (s *Shell) slider(id, icon string, x, y, w float32, v float64, to func(v float64, done bool)) part {
	k, u := s.look, s.u
	h := 86 * u
	return part{id: id, r: s.box(x, y, w, h), key: fmt.Sprint(math.Round(v*200), icon, s.pressed == id), draw: func(c *paint.Canvas) {
		c.Round(x, y, w, h, 28*u, k.text.At(.10))
		fill := max(w*float32(v), 64*u)
		c.In(s.box(x, y, fill, h)).RoundFade(x, y, w, h, 28*u, k.accent, k.accent)
		c.Icon(icon, x+44*u, y+h/2, 40*u, k.on)
		say := fmt.Sprintf("%.0f", v*100)
		col := k.text
		if w-fill < 90*u {
			col = k.on
		}
		c.Text(bold, 28*u, say, x+w-30*u, y+h/2, 1, col)
	}, slide: func(p hw.Phase, px, _ float32) {
		s.pressed = id
		if p == hw.Down {
			s.slid = v
		}
		was := s.slid
		s.slid = s.snap(was, float64((px-x)/w))
		if p != hw.Down { // press has made the sound of taking hold of it
			s.notches(was, s.slid)
		}
		to(s.slid, p == hw.Up)
	}}
}

// notches is what a slider feels like on its way from one place to another, the same as those on a dashboard.
func (s *Shell) notches(from, to float64) {
	a, b := math.Round(from*100/surface.Fine), math.Round(to*100/surface.Fine)
	switch {
	case a == b:
	case to <= 0 || to >= 1:
		s.click(surface.Notch, 1)
	default:
		s.click(surface.Notch, .5)
	}
}

type tile struct {
	id, icon, name string
	on             bool
	tap            func()
}

func (s *Shell) drawPanel() []image.Rectangle {
	k, u, w := s.look, s.u, float32(s.w)
	h := float32(s.sheetHeight())
	var parts []part
	solid := paint.Mix(k.top, k.text, .035)

	now, half := s.clockText()
	head := s.time().Format("Mon, Jan 2")
	parts = append(parts, part{id: "head", r: s.box(40*u, 22*u, w-80*u, 60*u), key: now + half + head + s.status(), draw: func(c *paint.Canvas) {
		x := 48 * u
		x += c.Text(bold, 34*u, now+" "+half, x, 52*u, 0, k.text) + 22*u
		c.Text(plain, 26*u, head, x, 52*u, 0, k.dim)
		c.Text(plain, 24*u, s.status(), w-48*u, 52*u, 1, k.dim)
	}})

	x0, y, cw := 44*u, 100*u, w-88*u
	sw := cw
	if s.wide() {
		sw = (cw - 20*u) / 2
	}
	parts = append(parts, s.slider("bright", "sun", x0, y, sw, max(s.light.now, 0), func(v float64, _ bool) { s.brightness(max(v, .02)) }))
	vx, vy := x0+sw+20*u, y
	if !s.wide() {
		vx, vy = x0, y+104*u
	}
	if s.dev.Speaker != nil {
		parts = append(parts, s.slider("volume", "volume", vx, vy, sw, s.Set.Num("sound.level")/100, func(v float64, done bool) {
			_ = s.Set.Set("sound.level", v*100)
			if done {
				s.stepped()
			}
		}))
	}
	y = vy + 112*u

	mute := s.Set.Is("voice.mute")
	tiles := []tile{
		{"mic", map[bool]string{true: "micoff", false: "mic"}[mute], map[bool]string{true: "Mic is off", false: "Mic is on"}[mute], !mute, func() { _ = s.Set.Set("voice.mute", !mute) }},
		{"talk", "voice", "Talk", false, func() { s.panel.to = 0; s.Do.Talk() }},
		{"night", "moon", "Night mode", s.night, func() { s.Set.Nightfall(!s.night) }},
		{"auto", "sun", "Follow light", s.Set.Is("bright.auto"), func() { _ = s.Set.Set("bright.auto", !s.Set.Is("bright.auto")) }},
		{"saver", "image", "Screensaver", false, func() { s.Saver() }},
		{"off", "power", "Screen off", false, func() { s.panel.set(0); s.Off() }},
		{"home", "home", "Home", false, func() { s.Show("home") }},
		{"call", "call", "Intercom", false, func() { s.Pick() }},
		{"settings", "gear", "Settings", false, func() { s.open("") }},
	}
	if s.dev.Light == nil {
		tiles = append(tiles[:3], tiles[4:]...)
	}
	if len(s.Others) == 0 || len(tiles) > 8 { // eight fit
		out := "call"
		if len(s.Others) > 0 {
			out = "home"
		}
		tiles = slices.DeleteFunc(tiles, func(t tile) bool { return t.id == out })
	}
	if s.dev.Mic == nil {
		tiles = tiles[2:]
	}
	cols, gap := 4, 18*u
	tw := (cw - gap*float32(cols-1)) / float32(cols)
	th := 116 * u
	if !s.wide() {
		th = 140 * u
	}
	for i, t := range tiles {
		t := t
		x, ty := x0+float32(i%cols)*(tw+gap), y+float32(i/cols)*(th+gap)
		parts = append(parts, part{id: t.id, r: s.box(x, ty, tw, th), key: fmt.Sprint(t.on, t.name, s.lit(t.id)), tap: t.tap, draw: func(c *paint.Canvas) {
			fill, fg := k.text.At(.08), k.text
			if t.on {
				fill, fg = k.accent.At(.22), k.accent
			}
			c.Round(x, ty, tw, th, 28*u, s.press_(fill, t.id))
			if s.wide() {
				c.Icon(t.icon, x+46*u, ty+th/2, 44*u, fg)
				size, room := 26*u, tw-96*u
				size *= min(max(room/paint.Width(plain, size, t.name), .8), 1)
				c.Text(plain, size, paint.Fit(plain, size, t.name, room), x+82*u, ty+th/2, 0, k.text)
				return
			}
			c.Icon(t.icon, x+tw/2, ty+50*u, 46*u, fg)
			lines := paint.Wrap(plain, 21*u, t.name, tw-10*u, 2)
			c.Block(plain, 21*u, lines, x+tw/2, ty+103*u, .5, 24*u, k.text)
		}})
	}
	if m := s.Media; (m.Playing || m.Paused) && !s.wide() {
		my := y + 2*(th+gap) + 4*u
		title := m.Title
		if title == "" {
			title = "Playing"
		}
		icon, to := "pause", "pause"
		if m.Paused {
			icon, to = "play", "play"
		}
		parts = append(parts, part{id: "media", r: s.box(x0, my, cw, 96*u), key: title + icon + s.lit("media"), tap: func() { s.Do.Music(to) }, draw: func(c *paint.Canvas) {
			c.Round(x0, my, cw, 96*u, 28*u, s.press_(k.text.At(.08), "media"))
			c.Disc(x0+52*u, my+48*u, 30*u, k.accent)
			c.Icon(icon, x0+52*u, my+48*u, 34*u, k.on)
			c.Text(bold, 28*u, paint.Fit(bold, 28*u, title, cw-130*u), x0+100*u, my+48*u, 0, k.text)
		}})
	}
	key := fmt.Sprint(s.lookName, s.underNo)
	return s.sheet.show(s.w, s.h, key, func(c *paint.Canvas) {
		s.darkened(onPanel, c, .62)
		c.Shadow(0, -60*u, w, h+60*u, 44*u, 40*u, ink(0).At(.6))
		c.Round(0, -60*u, w, h+60*u, 44*u, solid)
		c.Fill(image.Rect(0, int(h), s.w, s.h), ink(0).At(0))
		c.Round(w/2-44*u, h-22*u, 88*u, 7*u, 4*u, k.text.At(.28))
	}, parts)
}

// status is how things are, in a few words.
func (s *Shell) status() string {
	out := "Connected"
	switch {
	case s.NoNetwork:
		out = "No Wi-Fi"
	case !s.House:
		out = "No Home Assistant"
	}
	if b := s.Battery; b != nil && b.Percent >= 0 {
		out += fmt.Sprintf("  ·  %d%%", b.Percent)
		if b.Charging {
			out += " charging"
		} else if b.Care == "held" {
			out += " resting"
		}
	}
	return out
}
