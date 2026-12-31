package kin

import (
	"context"
	"encoding/binary"
	"io"
	"log/slog"
	"sync"
	"time"
)

// Phase is where the intercom is.
type Phase int

const (
	Off     Phase = iota
	Calling       // it rings there
	Ringing       // it rings here
	Talking       // both hear each other
	Telling       // everyone hears this one
	Hearing       // this one hears somebody who speaks to everyone
)

func (p Phase) String() string {
	return [...]string{"off", "calling", "ringing", "talking", "telling", "hearing"}[p]
}

// On says that a voice goes over it.
func (p Phase) On() bool { return p >= Talking }

// CallState is what there is to show.
type CallState struct {
	Phase Phase
	With  Peer
	Note  string // why it ended
	Deaf  bool   // the other's microphone is off
}

// Answer is what a device does when it is called.
type Answer int

const (
	Ask Answer = iota
	AtOnce
	Never
)

const (
	frame   = 320 // samples of 16 kHz sound in a message
	first   = 3   // messages to wait for before the first is heard
	most    = 9   // that may wait; more is let go, or the voice would lag behind
	longest = 90 * time.Second
	patient = 35 * time.Second // that it rings
	lost    = 6 * time.Second  // without a sign of the other
)

// Call is the intercom.
type Call struct {
	Tell func(CallState)       // it changed
	Ask  func(all bool) Answer // what to do with one that comes
	Deaf func() bool           // the microphone is off
	// Voice plays what comes from the other, until read ends; over is told when it could not go on.
	Voice func(read func([]float32) (int, error), over func())

	kin   *Kin
	mu    sync.Mutex
	is    CallState
	id    uint32
	since time.Time
	sign  time.Time // of the other's
	quiet time.Time // when this one last said that it is there
	to    []Peer    // who hears this one
	in    *queue
	line  line
	past  uint32 // the last one that ended: whoever still asks for it did not hear so
}

// State is where it is now.
func (c *Call) State() CallState { c.mu.Lock(); defer c.mu.Unlock(); return c.is }

func body(id uint32, more ...byte) []byte {
	return append(binary.BigEndian.AppendUint32(nil, id), more...)
}

// set changes the state and says so. It has c.mu, and lets it go.
func (c *Call) set(s CallState) {
	c.is, c.since, c.sign = s, time.Now(), time.Now()
	var old *queue
	if !s.Phase.On() || s.Phase == Telling {
		old, c.in = c.in, nil
	}
	if s.Phase == Off {
		c.to, c.past = nil, c.id
	} else if s.Phase.On() {
		c.line.begin(s.Phase == Telling || c.kin.ID < s.With.ID, s.Phase == Hearing)
	}
	c.mu.Unlock()
	if old != nil {
		old.Close()
	}
	slog.Info("Intercom", "is", s.Phase, "with", s.With.Name, "note", s.Note)
	if c.Tell != nil {
		c.Tell(s)
	}
}

// Start calls one of the others.
func (c *Call) Start(p Peer) {
	c.mu.Lock()
	if c.is.Phase != Off {
		c.mu.Unlock()
		return
	}
	c.id, c.to = uint32(time.Now().UnixMilli()), []Peer{p}
	c.set(CallState{Phase: Calling, With: p})
	c.invite()
}

// Everyone lets all the others hear this one.
func (c *Call) Everyone() {
	c.mu.Lock()
	var to []Peer
	for _, p := range c.kin.Peers() {
		if p.Speaker {
			to = append(to, p)
		}
	}
	if c.is.Phase != Off || len(to) == 0 {
		c.mu.Unlock()
		return
	}
	c.id, c.to = uint32(time.Now().UnixMilli()), to
	c.set(CallState{Phase: Telling})
	c.invite()
}

func (c *Call) invite() {
	c.mu.Lock()
	id, to, all := c.id, c.to, byte(0)
	if c.is.Phase == Telling {
		all = 1
	}
	c.mu.Unlock()
	for _, p := range to {
		c.kin.send(p, invite, body(id, all))
	}
}

// Accept takes the call that rings here.
func (c *Call) Accept() {
	c.mu.Lock()
	if c.is.Phase != Ringing {
		c.mu.Unlock()
		return
	}
	c.accept()
}

func (c *Call) accept() { // has c.mu
	p, id := c.is.With, c.id
	c.to = []Peer{p}
	q := c.open()
	c.set(CallState{Phase: Talking, With: p})
	c.kin.send(p, accept, body(id))
	c.play(q)
}

func (c *Call) open() *queue {
	c.in = &queue{more: make(chan struct{}, 1), over: make(chan struct{})}
	return c.in
}

func (c *Call) play(q *queue) {
	if c.Voice != nil {
		c.Voice(q.read, func() {
			c.mu.Lock()
			mine := c.in == q
			c.mu.Unlock()
			if mine {
				c.End()
			}
		})
	}
}

// End is hanging up, not answering, or falling silent, whatever fits.
func (c *Call) End() { c.end("") }

func (c *Call) end(note string) {
	c.mu.Lock()
	if c.is.Phase == Off {
		c.mu.Unlock()
		return
	}
	id, to, what := c.id, c.to, byte(bye)
	if c.is.Phase == Ringing {
		to, what = []Peer{c.is.With}, refuse
	}
	if c.is.Phase == Hearing { // the others go on hearing it
		to = nil
	}
	c.set(CallState{Note: note, With: c.is.With})
	for range 2 {
		for _, p := range to {
			c.kin.send(p, what, body(id))
		}
	}
}

// Loudness is how loud the voices of this call, or of the last one, are: at the microphone, as sent, and as they come.
func (c *Call) Loudness() map[string]int {
	c.mu.Lock()
	defer c.mu.Unlock()
	l := &c.line
	return map[string]int{"room": int(l.here.floor), "hiss": int(l.hiss.floor), "mic": int(l.talks.level), "sent": int(l.goes.level), "came": int(l.comes.level)}
}

// Say takes what the microphone hears, 20 ms at a time, always: without the speaker's own sound, as it was,
// and how loud the device's voice and chimes were then. It is sent when there is somebody to hear it and it
// is this one's turn; otherwise silence is, which says that the line is there.
func (c *Call) Say(s, raw []int16, played float64) {
	c.mu.Lock()
	id, to := c.id, c.to
	if !c.is.Phase.On() {
		c.line.idle(s)
	} else if len(s) == frame {
		s = c.line.say(s, raw, played)
	}
	if c.is.Phase != Talking && c.is.Phase != Telling || len(s) != frame {
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()
	b := body(id)
	for _, v := range s {
		b = binary.LittleEndian.AppendUint16(b, uint16(v))
	}
	for _, p := range to {
		c.kin.send(p, sound, b)
	}
}

func (c *Call) hear(p Peer, what byte, b []byte) {
	if len(b) < 4 {
		return
	}
	id, b := binary.BigEndian.Uint32(b), b[4:]
	c.mu.Lock()
	same := c.is.Phase != Off && c.id == id && (c.is.With.ID == p.ID || c.is.Phase == Telling)
	if same {
		c.sign = time.Now()
	}
	switch {
	case what == invite && same: // it asks again because it did not hear the answer
		if c.is.Phase == Talking {
			c.mu.Unlock()
			c.kin.send(p, accept, body(id))
			return
		}
	case what == invite:
		all := len(b) > 0 && b[0] == 1
		if id == c.past {
			c.mu.Unlock()
			if !all {
				c.kin.send(p, refuse, body(id))
			}
			return
		}
		do := Never
		if c.Ask != nil {
			do = c.Ask(all)
		}
		if c.is.Phase != Off || do == Never {
			busy := c.is.Phase != Off
			if !busy {
				c.past = id
			}
			c.mu.Unlock()
			if why := byte(0); !all {
				if busy {
					why = 1
				}
				c.kin.send(p, refuse, body(id, why))
			}
			return
		}
		c.id, c.is.With = id, p
		switch {
		case all:
			q := c.open()
			c.set(CallState{Phase: Hearing, With: p})
			c.play(q)
		case do == AtOnce:
			c.accept()
		default:
			c.set(CallState{Phase: Ringing, With: p})
		}
		return
	case !same:
	case what == accept && c.is.Phase == Calling:
		q := c.open()
		c.set(CallState{Phase: Talking, With: p})
		c.play(q)
		return
	case what == refuse && c.is.Phase == Calling:
		note := p.Name + " did not answer"
		if len(b) > 0 && b[0] == 1 {
			note = p.Name + " is busy"
		}
		c.set(CallState{Note: note, With: p})
		return
	case what == bye && c.is.Phase != Telling:
		c.set(CallState{With: p})
		return
	case what == silence && c.is.Phase == Talking && !c.is.Deaf, what == sound && c.is.Phase == Talking && c.is.Deaf:
		c.is.Deaf = what == silence
		s := c.is
		c.mu.Unlock()
		if c.Tell != nil {
			c.Tell(s)
		}
		return
	case what == sound && c.in != nil && len(b) == 2*frame:
		f := make([]float32, frame)
		for i := range f {
			f[i] = float32(int16(binary.LittleEndian.Uint16(b[2*i:])))
		}
		c.line.hear(f, c.Deaf != nil && c.Deaf())
		c.in.put(f)
	}
	c.mu.Unlock()
}

// run asks again, and ends what has gone on too long or has nobody at the other end.
func (c *Call) run(ctx context.Context) {
	t := time.NewTicker(500 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			c.End()
			return
		case <-t.C:
		}
		c.mu.Lock()
		is, on, sign, to, id := c.is, time.Since(c.since), time.Since(c.sign), c.to, c.id
		c.mu.Unlock()
		switch is.Phase {
		case Calling:
			if on > patient {
				c.end(is.With.Name + " did not answer")
			} else {
				c.invite()
			}
		case Ringing:
			if sign > lost {
				c.end("")
			}
		case Telling:
			if on > longest {
				c.end("")
			} else {
				c.invite()
			}
		case Talking, Hearing:
			if sign > lost {
				c.end("The connection was lost")
			} else if is.Phase == Talking && c.Deaf != nil && c.Deaf() {
				for _, p := range to {
					c.kin.send(p, silence, body(id))
				}
			}
		}
	}
}

// queue evens out how the network brings the sound.
type queue struct {
	mu    sync.Mutex
	wait  [][]float32
	flows bool
	more  chan struct{}
	over  chan struct{}
	once  sync.Once
}

func (q *queue) put(f []float32) {
	q.mu.Lock()
	if q.wait = append(q.wait, f); len(q.wait) > most {
		q.wait = q.wait[len(q.wait)-first:]
	}
	q.mu.Unlock()
	select {
	case q.more <- struct{}{}:
	default:
	}
}

// read waits for the next piece.
func (q *queue) read(out []float32) (int, error) {
	for {
		q.mu.Lock()
		if len(q.wait) == 0 {
			q.flows = false
		}
		if q.flows || len(q.wait) >= first {
			q.flows = true
			n := copy(out, q.wait[0])
			if q.wait[0] = q.wait[0][n:]; len(q.wait[0]) == 0 {
				q.wait = q.wait[1:]
			}
			q.mu.Unlock()
			return n, nil
		}
		q.mu.Unlock()
		select {
		case <-q.over:
			return 0, io.EOF
		case <-q.more:
		}
	}
}

// Close ends it.
func (q *queue) Close() { q.once.Do(func() { close(q.over) }) }
