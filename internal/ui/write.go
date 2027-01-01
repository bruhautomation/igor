package ui

import (
	"fmt"
	"image"
	"strings"

	"github.com/bruhautomation/igor/internal/hw"
	"github.com/bruhautomation/igor/internal/paint"
	"github.com/bruhautomation/igor/internal/settings"
)

// Words are written on the screen itself: a field, what there is to choose from, and a keyboard.

// writing is what is being written; nil when nothing is.
type writing struct {
	def   settings.Def
	text  []rune
	fresh bool // nothing was typed yet: the first key replaces what is there
	big   bool // the next letter is a capital
	signs bool // digits and signs instead of letters
	more  bool // the rarer signs
	net   *wanted
}

// letterKeys and signKeys are the keyboard's rows. What stands beside the last one is added where it is drawn.
var (
	letterKeys = []string{"qwertyuiop", "asdfghjkl", "zxcvbnm"}
	signKeys   = []string{"1234567890", "-_/.,:;&@", "!?'()+#"}
	moreKeys   = []string{"1234567890", "\"$%*=<>[]", "{}\\|~^`"}
)

const longest = 60 // letters of a name

// write opens the keyboard for a setting.
func (s *Shell) write(d settings.Def) {
	s.typing = &writing{def: d, text: []rune(s.Set.Str(d.Key)), fresh: true, big: named(d.Key), signs: d.Key == "device.home"}
	s.roll, s.fling, s.rollMost = 0, 0, 0
	if d.Key == "device.room" && s.Do.Rooms != nil {
		s.Do.Rooms()
	}
}

// type_ is a key: a letter, or "back".
func (s *Shell) type_(k string) {
	w := s.typing
	if w.net != nil {
		w.type_(k)
		return
	}
	switch {
	case k == "back" && w.fresh:
		w.text = nil
	case k == "back":
		w.text = w.text[:max(len(w.text)-1, 0)]
	case w.fresh:
		w.text = []rune(strings.TrimLeft(k, " "))
	case len(w.text) < longest && !(k == " " && (len(w.text) == 0 || w.text[len(w.text)-1] == ' ')):
		w.text = append(w.text, []rune(k)...)
	}
	w.fresh = false
	w.big = s.titled() && (len(w.text) == 0 || w.text[len(w.text)-1] == ' ')
}

// titled is whether what is written begins its words with capitals, as names do, and addresses do not.
func (s *Shell) titled() bool { return named(s.typing.def.Key) }

// named is whether a setting is what the device is called or where it is.
func named(key string) bool { return strings.HasPrefix(key, "device.") && key != "device.home" }

// wrote is whether it can be kept as it stands.
func (s *Shell) wrote() bool {
	if n := s.typing.net; n != nil {
		return n.good(string(s.typing.text))
	}
	return s.typing.def.Key != "device.name" || strings.TrimSpace(string(s.typing.text)) != ""
}

// keep has the setting be what was written.
func (s *Shell) keep(text string) {
	d := s.typing.def
	s.typing = nil
	if text = strings.Join(strings.Fields(text), " "); text == s.Set.Str(d.Key) {
		return
	}
	if err := s.Set.Set(d.Key, text); err != nil {
		s.Say("info", err.Error())
		return
	}
	if named(d.Key) && s.Do.Named != nil && s.Signed {
		s.Do.Named()
	}
}

func (s *Shell) drawWriting() []image.Rectangle {
	k, u, w, h, is := s.look, s.u, float32(s.w), float32(s.h), s.typing
	var parts []part
	pad, wide := 28*u, min(w, 1240*u)
	left := (w-wide)/2 + pad
	wide -= 2 * pad

	title := is.def.Name
	if is.net != nil {
		title = is.net.title()
	}
	parts = append(parts, part{id: "title", r: s.box(0, 0, w-110*u, 96*u), key: title, draw: func(c *paint.Canvas) {
		c.Text(bold, 40*u, paint.Fit(bold, 40*u, title, w-110*u-left), left, 50*u, 0, k.text)
	}}, part{id: "close", r: s.box(w-90*u, 16*u, 68*u, 68*u), key: s.lit("close"), tap: s.unwrite, draw: func(c *paint.Canvas) {
		c.Disc(w-56*u, 50*u, 32*u, s.press_(k.text.At(.09), "close"))
		c.Icon("close", w-56*u, 50*u, 32*u, k.text)
	}})

	// the field
	y, fh := 100*u, 84*u
	text, room := string(is.text), wide
	if is.net != nil && is.net.named {
		room -= 150 * u
		if !is.net.show {
			text = strings.Repeat("•", len(is.text))
		}
		word := map[bool]string{false: "Show", true: "Hide"}[is.net.show]
		x := left + wide - 146*u
		parts = append(parts, part{id: "show", r: s.box(x, y, 146*u, fh), key: word + s.lit("show"), tap: func() { is.net.show = !is.net.show }, draw: func(c *paint.Canvas) {
			c.Round(x+4*u, 100*u, 142*u, fh, 24*u, s.press_(k.card, "show"))
			c.Text(plain, 28*u, word, x+75*u, 100*u+fh/2, .5, k.accent)
		}})
	}
	parts = append(parts, part{id: "field", r: s.box(left, y, room, fh), key: fmt.Sprint(text, is.fresh), draw: func(c *paint.Canvas) {
		c.Round(left, 100*u, room, fh, 24*u, k.card)
		shown, size := text, 34*u
		for paint.Width(plain, size, shown) > room-70*u { // its end is what is being written
			shown = shown[len(string([]rune(shown)[:1])):]
		}
		x := left + 26*u
		long := paint.Width(plain, size, shown)
		if is.fresh && shown != "" {
			c.Round(x-6*u, 100*u+16*u, long+12*u, fh-32*u, 10*u, k.accent.At(.28))
		} else {
			c.Round(x+long+4*u, 100*u+20*u, 3*u, fh-40*u, 1.5*u, k.accent)
		}
		c.Text(plain, size, shown, x, 100*u+fh/2, 0, k.text)
	}})
	y += fh + 14*u

	// the keyboard, at the bottom
	gap := 8 * u
	kh := min(88*u, (h-y-90*u)/4-gap)
	top := h - 4*(kh+gap) - 14*u
	rows := letterKeys
	if is.signs {
		if rows = signKeys; is.more {
			rows = moreKeys
		}
	}
	one := (wide - 9*gap) / 10
	key := func(id, label, icon string, x, y, w float32, strong bool, press func()) {
		fill, fg := k.card, k.text
		if strong {
			fill, fg = k.accent, k.on
		}
		if press == nil {
			fill, fg = k.card, k.dim
		}
		p := part{id: "k" + id, r: s.box(x, y, w, kh), key: fmt.Sprint(label, strong, press == nil, s.lit("k"+id)), draw: func(c *paint.Canvas) {
			c.Round(x, y, w, kh, 16*u, s.press_(fill, "k"+id))
			if icon != "" {
				c.Icon(icon, x+w/2, y+kh/2, 34*u, fg)
				return
			}
			c.Text(plain, 32*u, label, x+w/2, y+kh/2, .5, fg)
		}}
		if press != nil { // at once when a finger comes down, so that quick typing loses nothing
			p.slide = func(f hw.Phase, _, _ float32) {
				if f == hw.Down {
					press()
				}
			}
		}
		parts = append(parts, p)
	}
	for i, r := range rows {
		n := float32(len(r))
		x, ky := left+(wide-n*one-(n-1)*gap)/2, top+float32(i)*(kh+gap)
		for j, l := range r {
			ch := string(l)
			if is.big && !is.signs {
				ch = strings.ToUpper(ch)
			}
			key(fmt.Sprint(i, j), ch, "", x+float32(j)*(one+gap), ky, one, false, func() { s.type_(ch) })
		}
		if i == 2 {
			side := x - left - gap
			if !is.signs {
				key("shift", "", "up", left, ky, side, is.big, func() { is.big = !is.big })
			} else {
				key("more", map[bool]string{false: "{ }", true: "! ?"}[is.more], "", left, ky, side, false, func() { is.more = !is.more })
			}
			key("back", "", "erase", left+wide-side, ky, side, false, func() { s.type_("back") })
		}
	}
	ky := top + 3*(kh+gap)
	ends := 1.8*one + gap
	other := "123"
	if is.signs {
		other = "ABC"
	}
	key("signs", other, "", left, ky, ends, false, func() { is.signs = !is.signs })
	key("space", "Space", "", left+ends+gap, ky, wide-2*ends-2*gap, false, func() { s.type_(" ") })
	save, does := func() { s.keep(string(is.text)) }, "Save"
	if is.net != nil {
		save, does = s.answered, "Join"
		if !is.net.named {
			does = "Next"
		}
	}
	if !s.wrote() {
		save = nil
	}
	key("save", does, "", left+wide-ends, ky, ends, true, save)

	// between them: the rooms there are, and who gets to know
	say := ""
	switch {
	case is.net != nil:
		say = is.net.help()
	case is.def.Key == "device.home":
		say = is.def.Tip()
	case !s.titled():
		say = is.def.Help
	case s.Signed:
		say = "Home Assistant gets it too."
	default:
		say = "Only on this device, until you sign in to Home Assistant at " + s.Address
	}
	if is.def.Key == "device.room" {
		x := left
		for _, r := range s.Rooms {
			if !is.fresh && !strings.Contains(strings.ToLower(r), strings.ToLower(strings.TrimSpace(text))) {
				continue
			}
			long := paint.Width(plain, 27*u, r) + 44*u
			if x+long > left+wide {
				x, y = left, y+70*u
			}
			if y+60*u > top-50*u {
				break
			}
			x0, y0, id, on := x, y, "room"+r, strings.EqualFold(r, strings.TrimSpace(text))
			parts = append(parts, part{id: id, r: s.box(x0, y0, long, 60*u), key: fmt.Sprint(on, s.lit(id)), tap: func() { s.keep(r) }, draw: func(c *paint.Canvas) {
				fill, fg := k.card, k.text
				if on {
					fill, fg = k.accent, k.on
				}
				c.Round(x0, y0, long, 60*u, 30*u, s.press_(fill, id))
				c.Text(plain, 27*u, r, x0+long/2, y0+30*u, .5, fg)
			}})
			x += long + 12*u
		}
		if len(s.Rooms) > 0 {
			y += 70 * u
		}
	}
	if y+40*u <= top {
		y0 := y
		parts = append(parts, part{id: "say", r: s.box(left, y0, wide, 40*u), key: say, draw: func(c *paint.Canvas) {
			c.Text(plain, 23*u, paint.Fit(plain, 23*u, say, wide), left, y0+18*u, 0, k.dim)
		}})
	}
	return s.sets.show(s.w, s.h, "writing"+s.lookName+fmt.Sprint(is.signs, is.more, is.net != nil && is.net.named), func(c *paint.Canvas) { k.backdrop(c) }, parts)
}
