package ui

import (
	"fmt"
	"strings"

	"github.com/bruhautomation/igor/internal/paint"
	"github.com/bruhautomation/igor/internal/setup"
)

// The network is chosen on the screen itself, where there is one to touch. What a phone can do in the device's own
// network, this does through the same page.

// wanted is the network whose name or password is being written.
type wanted struct {
	name  string
	named bool // the name is known: now comes the password
	other bool // nobody saw it, so nobody knows whether it has one
	show  bool // the password can be read
	here  bool // it was chosen in the settings, while the device is in a network
}

func (n *wanted) title() string {
	if n.named {
		return "Password for “" + n.name + "”"
	}
	return "Name of the network"
}

func (n *wanted) help() string {
	switch {
	case !n.named:
		return "Exactly as it is written elsewhere, with its capitals."
	case n.other:
		return "Leave it empty if the network has none."
	}
	return "It has at least 8 characters."
}

func (n *wanted) good(text string) bool {
	if !n.named {
		return strings.TrimSpace(text) != "" && setup.Choice{Name: text}.Good() == nil
	}
	return (text != "" || n.other) && setup.Choice{Name: n.name, Password: text}.Good() == nil
}

// type_ is a key for it. Every sign counts, blanks too.
func (w *writing) type_(k string) {
	most := 64
	if !w.net.named {
		most = 32
	}
	if k == "back" {
		w.text = w.text[:max(len(w.text)-1, 0)]
	} else if len(string(w.text))+len(k) <= most {
		w.text = append(w.text, []rune(k)...)
	}
	w.big = false
}

// want opens the keyboard for a network, or joins it when there is nothing to write.
func (s *Shell) want(n *wanted, lock bool) {
	if n.named && !lock {
		s.join(setup.Choice{Name: n.name}, n.here)
		return
	}
	s.typing = &writing{net: n}
	s.roll, s.fling, s.rollMost = 0, 0, 0
	s.setting.to = 1
	if s.Do.Networks != nil && !n.here {
		s.Do.Networks(false) // somebody is here: it does not go looking for others meanwhile
	}
}

// answered is the key at the end of the keyboard.
func (s *Shell) answered() {
	w := s.typing
	if !w.net.named {
		s.want(&wanted{name: strings.TrimSpace(string(w.text)), named: true, other: true, here: w.net.here}, true)
		return
	}
	c := setup.Choice{Name: w.net.name, Password: string(w.text)}
	here := w.net.here
	s.unwrite()
	s.join(c, here)
}

// unwrite puts the keyboard away. The one for a network goes down as it is, without what was written.
func (s *Shell) unwrite() {
	if s.typing == nil || s.typing.net == nil || s.typing.net.here {
		s.typing = nil
		return
	}
	s.typing.text, s.setting.to = nil, 0
}

func (s *Shell) join(c setup.Choice, here bool) {
	if here {
		s.roams = false
		s.net(setup.Joining, c)
		return
	}
	s.Joins.Phase, s.Joins.To, s.Joins.Trouble = setup.Joining, c.Name, "" // it is told so in a moment anyway
	s.Do.Join(c)
}

// choosing is whether the network can be chosen here.
func (s *Shell) choosing() bool { return s.Do.Join != nil && s.dev.Touch != nil }

// strength is how strong a network is, 1 to 4.
func strength(dbm int) int {
	switch {
	case dbm > -55:
		return 4
	case dbm > -67:
		return 3
	case dbm > -78:
		return 2
	}
	return 1
}

// drawNetwork is one of them in a list. say stands in place of whether it wants a password.
func (s *Shell) drawNetwork(c *paint.Canvas, n setup.Network, id, say string, x, y, wide, tall float32) {
	k, u := s.look, s.u
	c.Round(x, y, wide, tall, 22*u, s.press_(k.card, id))
	room := wide - 110*u
	if say == "" && !n.Lock {
		say = "No password"
	}
	if say != "" {
		room -= paint.Width(plain, 22*u, say) + 30*u
		c.Text(plain, 22*u, say, x+wide-76*u, y+tall/2, 1, k.dim)
	}
	c.Text(plain, 29*u, paint.Fit(plain, 29*u, n.Name, room), x+26*u, y+tall/2, 0, k.text)
	s.signal(c, n.Signal, x+wide-58*u, y+tall/2+13*u, 1, k.text)
}

// signal shows how strong a network is, standing on y.
func (s *Shell) signal(c *paint.Canvas, dbm int, x, y, k float32, full paint.Ink) {
	u := s.u * k
	for b := range 4 {
		high := float32(8+6*b) * u
		ink := full
		if dbm == 0 || b >= strength(dbm) {
			ink = s.look.text.At(.22)
		}
		c.Round(x+float32(b)*9*u, y-high, 6*u, high, 2*u, ink)
	}
}

// drawNetworks is the list of networks, and the code for a phone beside or below it.
func (s *Shell) drawNetworks() []part {
	k, u, w, h, is := s.look, s.u, float32(s.w), float32(s.h), s.Joins
	var parts []part
	pad := 44 * u
	x, y, wide, end := pad, 44*u, w*.60-pad, h-36*u
	side := min(250*u, w*.4-2*pad)
	cx, cy := w*.60+(w*.40-side)/2, (h-side)/2-90*u
	if !s.wide() {
		side = 190 * u
		foot := side
		if is.Known {
			foot += 92 * u
		}
		wide, end = w-2*pad, h-foot-76*u
		cx, cy = pad, h-foot-36*u
	}
	text := func(id string, f paint.Face, size float32, text string, x, y, wide, at float32, most int, ink paint.Ink) float32 {
		p, next := s.words(id, f, size, text, x, y, wide, at, most, ink)
		parts = append(parts, p)
		return next
	}
	top := wide
	if !s.wide() {
		top -= 130 * u // the signs are up there
	}
	y = text("title", bold, 40*u, "Choose your Wi-Fi", x, y+20*u, top, 0, 1, k.text)
	if is.Trouble != "" {
		y = text("trouble", plain, 25*u, is.Trouble, x, y+2*u, wide, 0, 2, k.hot)
	}
	y += 2 * u

	button := func(id, icon, label string, x, y, w, h float32, tap func()) {
		parts = append(parts, part{id: id, r: s.box(x, y, w, h), key: label + s.lit(id), tap: tap, draw: func(c *paint.Canvas) {
			c.Round(x, y, w, h, 22*u, s.press_(k.text.At(.09), id))
			if label == "" {
				c.Icon(icon, x+w/2, y+h/2, 30*u, k.text)
				return
			}
			c.Text(plain, 25*u, paint.Fit(plain, 25*u, label, w-16*u), x+w/2, y+h/2, .5, k.text)
		}})
	}
	tall, gap := 72*u, 9*u
	rows := max(int((end-y+gap)/(tall+gap))-1, 1) // the last one is for the buttons
	tall = min((end-y+gap)/float32(rows+1)-gap, 84*u)
	pages := max((len(s.Nets)+rows-1)/rows, 1)
	s.nearAt %= pages
	for i, n := range s.Nets[min(s.nearAt*rows, len(s.Nets)):min((s.nearAt+1)*rows, len(s.Nets))] {
		y, id := y+float32(i)*(tall+gap), fmt.Sprint("net", i)
		parts = append(parts, part{id: id, r: s.box(x, y, wide, tall), key: fmt.Sprint(n.Name, n.Lock, strength(n.Signal), y, tall, s.lit(id)),
			tap: func() { s.want(&wanted{name: n.Name, named: true}, n.Lock) }, draw: func(c *paint.Canvas) {
				s.drawNetwork(c, n, id, "", x, y, wide, tall)
			}})
	}
	if len(s.Nets) == 0 {
		text("none", plain, 27*u, "No network was seen.", x, y+40*u, wide, 0, 1, k.dim)
	}
	by, bx, bw := y+float32(rows)*(tall+gap), x, wide
	if is.Looks {
		button("look", "restart", "", x+wide-tall, by, tall, tall, func() { s.Joins.Phase = setup.Looking; s.Do.Networks(true) })
		bw -= tall + gap
	}
	if pages > 1 {
		bw = (bw - gap) / 2
		button("more", "", "More networks", bx, by, bw, tall, func() { s.nearAt++ })
		bx += bw + gap
	}
	button("other", "", "Another network", bx, by, bw, tall, func() { s.want(&wanted{}, true) })

	if p, ok := s.code(cx, cy, side); ok {
		parts = append(parts, p)
	}
	line := "Scan the code, or join “" + is.Network + "” in the phone’s Wi-Fi settings."
	if s.wide() {
		mid, tw := w*.80, w*.40-pad
		y := text("phone", bold, 27*u, "Or use your phone", mid, cy+side+42*u, tw, .5, 1, k.text)
		y = text("how", plain, 23*u, line, mid, y+16*u, tw, .5, 3, k.dim)
		text("page", plain, 21*u, "Its page: "+strings.TrimPrefix(is.Page, "http://"), mid, y+4*u, tw, .5, 1, k.dim)
	} else {
		left := cx + side + 28*u
		y := text("phone", bold, 26*u, "Or use your phone", left, cy+24*u, w-pad-left, 0, 1, k.text)
		y = text("how", plain, 22*u, line, left, y+14*u, w-pad-left, 0, 3, k.dim)
		text("page", plain, 20*u, "Its page: "+strings.TrimPrefix(is.Page, "http://"), left, y+2*u, w-pad-left, 0, 1, k.dim)
	}
	return parts
}
