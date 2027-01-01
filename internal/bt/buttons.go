package bt

import (
	"encoding/binary"
	"math"
	"slices"
)

// Beside the sound goes a channel for buttons: ours for the phone (play, pause, the next song), the phone's for our
// volume, and what is playing.

const (
	Resume   = 0x44
	Pause    = 0x46
	Next     = 0x4b
	Previous = 0x4c
)

var who = []byte{0x00, 0x19, 0x58} // whose words these are: Bluetooth's own

func (c *caller) presses(p *pipe) {
	c.a.mu.Lock()
	c.press = p
	c.a.mu.Unlock()
	p.hear = c.button1
	p.gone = func() {
		c.a.mu.Lock()
		c.press, c.watch = nil, -1
		c.a.mu.Unlock()
	}
	go func() {
		select {
		case <-p.ready:
			c.askTrack()
			c.vendor(3, 0x31, []byte{2, 0, 0, 0, 0}) // tell when the song changes
		case <-c.l.done:
		}
	}()
}

func (c *caller) pipe() *pipe { c.a.mu.Lock(); defer c.a.mu.Unlock(); return c.press }

// tell sends a word of the buttons' language: with a number of ours for a question, with theirs for an answer.
func (c *caller) tell(head byte, b ...byte) {
	if p := c.pipe(); p != nil {
		p.say(append([]byte{head, 0x11, 0x0e}, b...))
	}
}

func (c *caller) number() byte {
	c.a.mu.Lock()
	defer c.a.mu.Unlock()
	c.count++
	return c.count << 4
}

func (c *caller) vendor(kind, word byte, body []byte) {
	c.tell(c.number(), vendor(kind, word, body)...)
}

func vendor(kind, word byte, body []byte) []byte {
	b := append([]byte{kind, 0x48, 0x00}, who...)
	b = binary.BigEndian.AppendUint16(append(b, word, 0), uint16(len(body)))
	return append(b, body...)
}

func (c *caller) button(which byte) {
	for _, up := range []byte{0, 0x80} {
		c.tell(c.number(), 0x00, 0x48, 0x7c, which|up, 0)
	}
}

func (c *caller) askTrack() {
	b := make([]byte, 9, 20)
	b[8] = 2
	c.vendor(1, 0x20, append(b, 0, 0, 0, 1, 0, 0, 0, 2))
}

// Press presses a button on the phone that plays, or else on the last one that is here.
func (a *Air) Press(which byte) bool {
	a.mu.Lock()
	var to *caller
	for _, c := range a.on {
		if to == nil || c.plays {
			to = c
		}
	}
	a.mu.Unlock()
	if to == nil || to.pipe() == nil {
		return false
	}
	to.button(which)
	return true
}

// Level tells the phones how loud it is here, so that their own slider moves along.
func (a *Air) Level(v float64) {
	a.mu.Lock()
	if math.Abs(v-a.level) < .008 {
		a.mu.Unlock()
		return
	}
	a.level = v
	var all []*caller
	var ids []int
	for _, c := range a.on {
		if c.watch >= 0 {
			all, ids = append(all, c), append(ids, c.watch)
			c.watch = -1
		}
	}
	a.mu.Unlock()
	for i, c := range all {
		c.tell(byte(ids[i])|2, vendor(0x0d, 0x31, []byte{0x0d, seventh(v)})...)
	}
}

func seventh(v float64) byte { return byte(math.Round(max(0, min(1, v)) * 127)) }

func (c *caller) button1(b []byte) {
	if len(b) < 6 || b[0]>>2&3 != 0 {
		return
	}
	id, answer, m := b[0]&0xf0, b[0]&2 != 0, b[3:]
	if b[1] != 0x11 || b[2] != 0x0e {
		if !answer {
			c.pipe().say([]byte{id | 3, b[1], b[2]}) // nobody here of that kind
		}
		return
	}
	if answer {
		if m[2] == 0 {
			c.told(m)
		}
		return
	}
	say := func(kind byte, more ...byte) { c.tell(id|2, append([]byte{kind, m[1], m[2]}, more...)...) }
	switch m[2] {
	case 0x30:
		c.tell(id|2, append([]byte{0x0c, 0xff, 0x30, 0x07, 0x48}, who...)...)
	case 0x31:
		c.tell(id|2, 0x0c, 0xff, 0x31, 0x07, 0x48, 0xff, 0xff, 0xff)
	case 0x7c:
		kind := byte(0x08)
		if len(m) >= 5 && (m[3]&0x7f == 0x41 || m[3]&0x7f == 0x42) { // louder, quieter
			kind = 0x09
			if m[3]&0x80 == 0 && c.a.s.Level != nil {
				c.a.mu.Lock()
				v := c.a.level + map[bool]float64{true: .05, false: -.05}[m[3]&0x7f == 0x41]
				c.a.mu.Unlock()
				go c.a.s.Level(max(0, min(1, v)))
			}
		}
		say(kind, m[3:]...)
	case 0x00:
		if len(m) < 10 || !slices.Equal(m[3:6], who) {
			say(0x08, m[3:]...)
			return
		}
		c.asked(id, m[6], m[10:])
	default:
		say(0x08, m[3:]...)
	}
}

// asked is a question of the phone's about the volume.
func (c *caller) asked(id, word byte, b []byte) {
	say := func(kind byte, body ...byte) { c.tell(id|2, vendor(kind, word, body)...) }
	c.a.mu.Lock()
	level := seventh(c.a.level)
	c.a.mu.Unlock()
	switch {
	case word == 0x10 && len(b) > 0 && b[0] == 2:
		say(0x0c, append([]byte{2, 1}, who...)...)
	case word == 0x10 && len(b) > 0 && b[0] == 3:
		say(0x0c, 3, 1, 0x0d)
	case word == 0x31 && len(b) > 0 && b[0] == 0x0d:
		c.a.mu.Lock()
		c.watch = int(id)
		c.a.mu.Unlock()
		say(0x0f, 0x0d, level)
	case word == 0x50 && len(b) > 0:
		v := b[0] & 0x7f
		c.a.mu.Lock()
		c.a.level = float64(v) / 127
		c.a.mu.Unlock()
		say(0x09, v)
		if c.a.s.Level != nil {
			go c.a.s.Level(float64(v) / 127)
		}
	default:
		say(0x0a, 0)
	}
}

// told is an answer of the phone's.
func (c *caller) told(m []byte) {
	if len(m) < 10 || !slices.Equal(m[3:6], who) || m[7]&3 != 0 {
		return
	}
	kind, word, b := m[0], m[6], m[10:]
	switch {
	case word == 0x31 && kind == 0x0d && len(b) > 0 && b[0] == 2: // another song
		c.askTrack()
		c.vendor(3, 0x31, []byte{2, 0, 0, 0, 0})
	case word == 0x20 && kind == 0x0c && len(b) > 0:
		var title, artist string
		for b = b[1:]; len(b) >= 8; {
			n := int(binary.BigEndian.Uint16(b[6:]))
			if len(b) < 8+n {
				break
			}
			switch binary.BigEndian.Uint32(b) {
			case 1:
				title = string(b[8 : 8+n])
			case 2:
				artist = string(b[8 : 8+n])
			}
			b = b[8+n:]
		}
		if c.a.s.Track != nil {
			go c.a.s.Track(title, artist)
		}
	}
}
