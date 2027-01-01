package bt

import (
	"context"
	"encoding/binary"
	"slices"
	"strings"
	"sync"
	"time"
)

// Speaker is what a phone finds: something that plays its music.
type Speaker struct {
	Name  string
	Late  time.Duration              // from getting sound to hearing it, so that a film's picture can wait for it
	Begin func(from string)          // music begins,
	Sound func(pcm []int16, hz int)  // goes on, in two channels,
	End   func()                     // and ends
	Track func(title, artist string) // what it is
	Level func(v float64)            // the phone's own volume buttons, 0 to 1
	News  func()                     // who is connected or paired changed
}

// Air is this radio as a speaker.
type Air struct {
	h *Host
	s Speaker

	mu      sync.Mutex
	visible bool
	off     bool
	level   float64
	on      map[Addr]*caller
}

// caller is one phone.
type caller struct {
	a      *Air
	l      *Link
	w      *wires
	talk   *pipe // about the sound
	sound  *pipe
	press  *pipe
	set    []byte // the way it packs its sound
	theirs byte   // its number for the stream
	delays bool
	count  byte
	plays  bool
	dec    SBC
	watch  int // the question about our volume that waits for an answer, or -1
}

// Play lets phones play here. It is as loud as level.
func (h *Host) Play(s Speaker, level float64) (*Air, error) {
	a := &Air{h: h, s: s, level: level, on: map[Addr]*caller{}}
	name := make([]byte, 248)
	copy(name[:247], s.Name)
	first := s.Name[:min(len(s.Name), 200)]
	about := make([]byte, 241)
	copy(about[1:], slices.Concat([]byte{byte(len(first) + 1), 9}, []byte(first), []byte{7, 3, 0x0b, 0x11, 0x0c, 0x11, 0x0e, 0x11}))
	h.mu.Lock()
	h.air = a
	h.mu.Unlock()
	for _, c := range []struct {
		op uint16
		b  []byte
	}{
		{op(3, 0x13), name},
		{op(3, 0x24), []byte{0x14, 0x04, 0x24}}, // a loudspeaker
		{op(3, 0x56), []byte{1}},                // pairing without a number to type
		{op(3, 0x52), about},
		{op(2, 0x0f), []byte{5, 0}}, // the phone may let the radio rest between two pieces
	} {
		if _, err := h.do(c.op, c.b); err != nil {
			return nil, err
		}
	}
	return a, a.doors()
}

// doors lets in those that know this device, and shows it to others for as long as somebody wants that.
func (a *Air) doors() error {
	a.mu.Lock()
	open := byte(0)
	if !a.off {
		if a.visible {
			open = 3
		} else if len(Paired(a.h.keys)) > 0 {
			open = 2
		}
	}
	a.mu.Unlock()
	_, err := a.h.do(op(3, 0x1a), []byte{open})
	return err
}

// Visible lets new phones find this device and pair with it, or no longer.
func (a *Air) Visible(on bool) error {
	a.mu.Lock()
	a.visible = on
	a.mu.Unlock()
	return a.doors()
}

// Shows says whether new phones can find it.
func (a *Air) Shows() bool { a.mu.Lock(); defer a.mu.Unlock(); return a.visible }

// Stop lets no phone in any more.
func (a *Air) Stop() {
	a.mu.Lock()
	a.off = true
	var all []*caller
	for _, c := range a.on {
		all = append(all, c)
	}
	a.mu.Unlock()
	_ = a.doors()
	for _, c := range all {
		_ = c.l.Close()
	}
	a.h.mu.Lock()
	if a.h.air == a {
		a.h.air = nil
	}
	a.h.mu.Unlock()
}

// Forget ends the pairing with a phone.
func (a *Air) Forget(who Addr) {
	a.mu.Lock()
	c := a.on[who]
	a.mu.Unlock()
	a.h.keys.Drop(who)
	if c != nil {
		_ = c.l.Close()
	}
	_ = a.doors()
	a.news()
}

// Phone is one that is paired.
type Phone struct {
	Addr Addr
	Name string
	Here bool // connected now
}

// Phones are those that are paired, the last used first.
func (a *Air) Phones() (out []Phone) {
	for _, p := range Paired(a.h.keys) {
		k, _ := a.h.keys.Get(p)
		a.mu.Lock()
		_, here := a.on[p]
		a.mu.Unlock()
		out = append(out, Phone{Addr: p, Name: k.Name, Here: here})
	}
	return out
}

func (a *Air) news() {
	if a.s.News != nil {
		go a.s.News()
	}
}

func (a *Air) event(code byte, b []byte) {
	addr := func(at int) (Addr, bool) {
		if len(b) < at+6 {
			return Addr{}, false
		}
		return back(b[at:]), true
	}
	do := func(o uint16, p ...[]byte) {
		go func() {
			if _, err := a.h.do(o, slices.Concat(p...)); err != nil {
				a.h.log.Info("Bluetooth sound", "command", o, "err", err)
			}
		}()
	}
	switch code {
	case 0x04: // somebody knocks
		who, ok := addr(0)
		if !ok || len(b) < 10 {
			return
		}
		_, known := a.h.keys.Get(who)
		a.mu.Lock()
		in := !a.off && (a.visible || known) && b[9] == 1
		a.mu.Unlock()
		if in {
			do(op(1, 9), who.back(), []byte{1})
		} else {
			do(op(1, 0x0a), who.back(), []byte{0x0d})
		}
	case 0x03: // connected
		who, ok := addr(3)
		if !ok || len(b) < 11 || b[9] != 1 {
			return
		}
		if b[0] != 0 {
			a.h.log.Info("A phone did not get through", "err", Fault(b[0]))
			return
		}
		at := binary.LittleEndian.Uint16(b[1:]) & 0xfff
		l := newLink(a.h, at, who, 0, false)
		c := &caller{a: a, l: l, watch: -1}
		c.w = newWires(l, c.opens)
		a.h.mu.Lock()
		a.h.links[at] = l
		a.h.mu.Unlock()
		a.mu.Lock()
		a.on[who] = c
		a.mu.Unlock()
		a.h.flushEarly(at)
		do(op(1, 0x19), who.back(), []byte{1, 0, 0, 0}) // its name
		a.news()
		go func() {
			<-l.done
			c.quiet()
			a.mu.Lock()
			if a.on[who] == c {
				delete(a.on, who)
			}
			a.mu.Unlock()
			a.h.log.Info("A phone is gone", "why", l.Why())
			a.news()
		}()
	case 0x07: // a name
		who, ok := addr(1)
		if !ok || b[0] != 0 {
			return
		}
		name, _, _ := strings.Cut(string(b[7:]), "\x00")
		a.mu.Lock()
		c := a.on[who]
		a.mu.Unlock()
		if c != nil {
			c.l.mu.Lock()
			c.l.name = name
			c.l.mu.Unlock()
		}
		if k, ok := a.h.keys.Get(who); ok && k.Name != name && name != "" {
			k.Name = name
			a.h.keys.Put(who, k)
			a.news()
		}
	case 0x17: // do we know each other?
		if who, ok := addr(0); ok {
			if k, ok := a.h.keys.Get(who); ok && len(k.Classic) == 16 {
				do(op(1, 0x0b), who.back(), k.Classic)
			} else {
				do(op(1, 0x0c), who.back())
			}
		}
	case 0x16: // a number to type, as very old ones want
		if who, ok := addr(0); ok {
			do(op(1, 0x0e), who.back())
		}
	case 0x31: // how can people tell that it is really this device
		if who, ok := addr(0); ok {
			if a.Shows() {
				do(op(1, 0x2b), who.back(), []byte{3, 0, 4}) // no keys and no screen for that; the pairing is kept
			} else {
				do(op(1, 0x34), who.back(), []byte{0x18})
			}
		}
	case 0x33:
		if who, ok := addr(0); ok {
			if a.Shows() {
				do(op(1, 0x2c), who.back())
			} else {
				do(op(1, 0x2d), who.back())
			}
		}
	case 0x18: // paired
		who, ok := addr(0)
		if !ok || len(b) < 23 || b[22] == 3 {
			return
		}
		k, _ := a.h.keys.Get(who)
		k.Classic, k.Sort, k.Used = slices.Clone(b[6:22]), b[22], time.Now().Unix()
		a.mu.Lock()
		if c := a.on[who]; c != nil && k.Name == "" {
			c.l.mu.Lock()
			k.Name = c.l.name
			c.l.mu.Unlock()
		}
		a.visible = false // one is let in at a time
		a.mu.Unlock()
		a.h.keys.Put(who, k)
		a.h.log.Info("A phone is paired")
		go a.doors()
		a.news()
	}
}

// opens is asked who hears a channel the phone opens.
func (c *caller) opens(p *pipe) bool {
	switch p.service {
	case askServices:
		var rest []byte
		p.hear = func(b []byte) {
			if m := answerServices(b, min(p.size, 600), &rest); m != nil {
				p.say(m)
			}
		}
	case carrySound:
		switch {
		case c.talk == nil:
			c.talk = p
			p.hear, p.gone = c.about, func() { c.talk, c.set = nil, nil; c.quiet() }
		case c.sound == nil && c.set != nil:
			c.sound = p
			p.hear, p.gone = c.hears, func() { c.sound = nil; c.quiet() }
		default:
			return false
		}
	case pressButtons:
		if c.press != nil {
			return false
		}
		c.presses(p)
	default:
		return false
	}
	return true
}

func (c *caller) name() string {
	c.l.mu.Lock()
	defer c.l.mu.Unlock()
	return c.l.name
}

func (c *caller) quiet() {
	c.a.mu.Lock()
	was := c.plays
	c.plays = false
	c.a.mu.Unlock()
	if was && c.a.s.End != nil {
		c.a.s.End()
	}
}

func (c *caller) begins() {
	a := c.a
	a.mu.Lock()
	was := c.plays
	c.plays = true
	var other []*caller
	for _, o := range a.on {
		if o != c && o.plays {
			other = append(other, o)
		}
	}
	a.mu.Unlock()
	if was {
		return
	}
	for _, o := range other { // the last one to play is heard
		o.quiet()
		o.button(0x46)
	}
	if k, ok := a.h.keys.Get(c.l.Addr); ok {
		k.Used = time.Now().Unix()
		a.h.keys.Put(c.l.Addr, k)
	}
	if a.s.Begin != nil {
		a.s.Begin(c.name())
	}
	go c.reach()
}

// The one stream there is, and the ways of packing sound it takes: SBC at 44.1 or 48 kHz, in every shape.
const stream = 1

var packs = []byte{0x01, 0x00, 0x07, 0x06, 0x00, 0x00, 0x3f, 0xff, 2, 53}

// about answers what the phone says about the sound.
func (c *caller) about(b []byte) {
	if len(b) < 2 || b[0]>>2&3 != 0 { // in one piece; nobody needs more
		return
	}
	id, kind, code := b[0]&0xf0, b[0]&3, b[1]&0x3f
	if kind != 0 { // an answer to us
		return
	}
	body, p := b[2:], c.talk
	yes := func(more ...byte) { p.say(append([]byte{id | 2, code}, more...)) }
	no := func(more ...byte) { p.say(append([]byte{id | 3, code}, more...)) }
	switch code {
	case 0x01:
		used := byte(0)
		if c.set != nil {
			used = 2
		}
		yes(stream<<2|used, 0x08)
	case 0x02:
		yes(packs...)
	case 0x0c:
		yes(append(slices.Clone(packs), 0x08, 0x00)...)
	case 0x03: // this is how it will be
		if len(body) < 2 || body[0]>>2 != stream {
			no(0, 0x12)
			return
		}
		if c.set != nil {
			no(0, 0x13)
			return
		}
		set, delays, bad := read(body[2:])
		if bad != 0 {
			no(7, bad)
			return
		}
		c.set, c.delays, c.theirs = set, delays, body[1]>>2
		yes()
		if delays && c.a.s.Late > 0 {
			late := uint16(min(c.a.s.Late/(100*time.Microsecond), 60000))
			c.count++
			p.say([]byte{c.count << 4, 0x0d, c.theirs << 2, byte(late >> 8), byte(late)})
		}
	case 0x05: // another way
		if len(body) < 1 || c.plays {
			no(0, 0x31)
			return
		}
		set, _, bad := read(body[1:])
		if bad != 0 {
			no(7, bad)
			return
		}
		c.set = set
		yes()
	case 0x04:
		if c.set == nil {
			no(0x31)
			return
		}
		yes(append([]byte{0x01, 0x00}, c.set...)...)
	case 0x06:
		if c.set == nil {
			no(0x31)
			return
		}
		yes()
	case 0x07:
		if c.set == nil || c.sound == nil {
			no(stream<<2, 0x31)
			return
		}
		yes()
		c.begins()
	case 0x09:
		yes()
		c.quiet()
	case 0x08, 0x0a:
		yes()
		c.set = nil
		c.quiet()
	default:
		p.say([]byte{id | 1, code})
	}
}

// read finds how the sound is packed among what is set, and whether the phone wants to know how late it is heard.
func read(b []byte) (set []byte, delays bool, bad byte) {
	for len(b) >= 2 && len(b) >= 2+int(b[1]) {
		v := b[:2+int(b[1])]
		switch v[0] {
		case 7:
			if len(v) != 8 || v[2] != 0 || v[3] != 0 {
				return nil, false, 0xc1
			}
			set = slices.Clone(v)
		case 8:
			delays = true
		}
		b = b[len(v):]
	}
	if set == nil {
		return nil, false, 0x29
	}
	return set, delays, 0
}

// hears is a packet of sound.
func (c *caller) hears(b []byte) {
	if len(b) < 13 || !c.plays {
		return
	}
	at := 12 + 4*int(b[0]&15)
	if b[0]&0x10 != 0 {
		if len(b) < at+4 {
			return
		}
		at += 4 + 4*int(binary.BigEndian.Uint16(b[at+2:]))
	}
	if len(b) <= at || b[at]&0x80 != 0 {
		return
	}
	for n, b := int(b[at]&15), b[at+1:]; n > 0 && len(b) > 0; n-- {
		pcm, used, hz, err := c.dec.Next(b)
		if err != nil {
			return
		}
		c.a.s.Sound(pcm, hz)
		b = b[used:]
	}
}

// reach opens the channel for buttons and volume when the phone does not.
func (c *caller) reach() {
	select {
	case <-time.After(2 * time.Second):
	case <-c.l.done:
		return
	}
	c.a.mu.Lock()
	there := c.press != nil
	c.a.mu.Unlock()
	if there {
		return
	}
	ctx, stop := context.WithTimeout(context.Background(), patience)
	defer stop()
	if _, err := c.w.dial(ctx, pressButtons, c.presses); err != nil {
		c.a.h.log.Info("The phone has no buttons", "err", err)
	}
}
