package bt

import (
	"context"
	"encoding/binary"
	"errors"
	"sync"
	"time"
)

// Over a connection of the older kind go channels, each to a service with a number. What sets them up is itself
// spoken on channel 1.

// The services there are.
const (
	askServices  = 0x01 // what a device can do
	pressButtons = 0x17 // play, pause, volume
	carrySound   = 0x19
)

const largest = 1017 // the longest message taken

type pipe struct {
	w            *wires
	service      uint16
	mine, theirs uint16
	size         int // the longest message the other side takes
	first        bool

	agreed, agrees bool // our wishes, and theirs
	ready          chan struct{}
	hear           func([]byte)
	gone           func()
}

type post struct {
	channel uint16
	b       []byte
}

// wires are the channels of one connection.
type wires struct {
	l    *Link
	out  chan post
	mu   sync.Mutex
	id   byte
	next uint16
	all  map[uint16]*pipe // by our number
	wait map[byte]*pipe
	// open is asked who hears a new channel. False refuses it.
	open func(*pipe) bool
}

func newWires(l *Link, open func(*pipe) bool) *wires {
	w := &wires{l: l, open: open, out: make(chan post, 100), next: 0x40, all: map[uint16]*pipe{}, wait: map[byte]*pipe{}}
	l.hear(1, w.signals)
	go func() { // what hears must not wait, so what it says goes out here
		for {
			select {
			case m := <-w.out:
				if l.send(m.channel, m.b) != nil {
					return
				}
			case <-l.done:
				w.mu.Lock()
				all := w.all
				w.all = map[uint16]*pipe{}
				w.mu.Unlock()
				for _, p := range all {
					p.over()
				}
				return
			}
		}
	}()
	return w
}

func (w *wires) say(channel uint16, b []byte) {
	select {
	case w.out <- post{channel, b}:
	default:
		w.l.host.log.Warn("The other device does not take what is said")
	}
}

func (w *wires) signal(code, id byte, v ...uint16) { w.signalWith(code, id, nil, v...) }

func (w *wires) signalWith(code, id byte, more []byte, v ...uint16) {
	b := []byte{code, id}
	b = binary.LittleEndian.AppendUint16(b, uint16(2*len(v)+len(more)))
	for _, x := range v {
		b = binary.LittleEndian.AppendUint16(b, x)
	}
	w.say(1, append(b, more...))
}

func (p *pipe) say(b []byte) { p.w.say(p.theirs, b) }

func (p *pipe) over() {
	p.w.l.hear(p.mine, nil)
	if p.gone != nil {
		p.gone()
	}
}

// begin makes a channel's number and hears on it.
func (w *wires) begin(service, theirs uint16) *pipe {
	p := &pipe{w: w, service: service, theirs: theirs, mine: w.next, size: 672, ready: make(chan struct{})}
	w.next++
	w.all[p.mine] = p
	w.l.hear(p.mine, func(b []byte) {
		if p.hear != nil {
			p.hear(b)
		}
	})
	return p
}

func (w *wires) number() byte {
	if w.id++; w.id == 0 {
		w.id = 1
	}
	return w.id
}

// dial opens a channel to a service of the other side. set is called before anything can come over it.
func (w *wires) dial(ctx context.Context, service uint16, set func(*pipe)) (*pipe, error) {
	w.mu.Lock()
	p := w.begin(service, 0)
	p.first = true
	set(p)
	id := w.number()
	w.wait[id] = p
	w.mu.Unlock()
	w.signal(2, id, service, p.mine)
	select {
	case <-p.ready:
		return p, nil
	case <-w.l.done:
		return nil, w.l.Why()
	case <-ctx.Done():
	}
	w.drop(p)
	return nil, errors.New("bluetooth: the other device does not open the channel")
}

func (w *wires) drop(p *pipe) {
	w.mu.Lock()
	_, had := w.all[p.mine]
	delete(w.all, p.mine)
	w.mu.Unlock()
	if had {
		p.over()
	}
}

// wish tells the other side how long a message may be.
func (w *wires) wish(p *pipe) {
	b := binary.LittleEndian.AppendUint16([]byte{1, 2}, largest)
	w.signalWith(4, w.number(), b, p.theirs, 0)
}

func (w *wires) settled(p *pipe) {
	if p.agreed && p.agrees {
		select {
		case <-p.ready:
		default:
			close(p.ready)
		}
	}
}

func (w *wires) signals(b []byte) {
	for len(b) >= 4 {
		n := int(binary.LittleEndian.Uint16(b[2:]))
		if len(b) < 4+n {
			return
		}
		w.one(b[0], b[1], b[4:4+n])
		b = b[4+n:]
	}
}

func (w *wires) one(code, id byte, b []byte) {
	v := func(i int) uint16 {
		if len(b) < 2*i+2 {
			return 0
		}
		return binary.LittleEndian.Uint16(b[2*i:])
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	switch code {
	case 0x01: // not understood
	case 0x02: // it wants a channel
		service, theirs := v(0), v(1)
		if service != askServices && !w.l.Safe() {
			w.signal(3, id, 0, theirs, 3, 0) // not before nobody else can listen in
			return
		}
		p := w.begin(service, theirs)
		if !w.open(p) {
			delete(w.all, p.mine)
			w.l.hear(p.mine, nil)
			w.signal(3, id, 0, theirs, 2, 0)
			return
		}
		w.signal(3, id, p.mine, theirs, 0, 0)
		w.wish(p)
	case 0x03:
		p := w.wait[id]
		if p == nil || v(2) == 1 { // it is still thinking
			return
		}
		delete(w.wait, id)
		if v(2) != 0 {
			delete(w.all, p.mine)
			p.over()
			return
		}
		p.theirs = v(0)
		w.wish(p)
	case 0x04: // its wishes
		p := w.all[v(0)]
		if p == nil {
			w.signalWith(1, id, []byte{2, 0, 0, 0, 0, 0})
			return
		}
		more := v(1) & 1
		var no []byte
		for o := b[min(4, len(b)):]; len(o) >= 2 && len(o) >= 2+int(o[1]); o = o[2+int(o[1]):] {
			switch val := o[2 : 2+int(o[1])]; {
			case o[0]&0x7f == 1 && len(val) == 2:
				p.size = int(binary.LittleEndian.Uint16(val))
			case o[0]&0x7f == 4 && len(val) == 9 && val[0] != 0: // the plain way is the only one here
				no = append([]byte{4, 9}, make([]byte, 9)...)
			}
		}
		if no != nil {
			w.signalWith(5, id, no, p.theirs, 0, 1)
			return
		}
		w.signalWith(5, id, nil, p.theirs, more, 0)
		if more == 0 {
			p.agrees = true
			w.settled(p)
		}
	case 0x05:
		if p := w.all[v(0)]; p != nil && v(2) == 0 {
			p.agreed = true
			w.settled(p)
		}
	case 0x06: // it closes a channel
		p := w.all[v(0)]
		w.signal(7, id, v(0), v(1))
		if p != nil {
			delete(w.all, p.mine)
			p.over()
		}
	case 0x07:
	case 0x08:
		w.signalWith(9, id, b)
	case 0x09, 0x0b:
	case 0x0a: // what else is known here
		switch v(0) {
		case 2:
			w.signalWith(0x0b, id, []byte{0x80, 0, 0, 0}, 2, 0) // the fixed channels
		case 3:
			w.signalWith(0x0b, id, []byte{2, 0, 0, 0, 0, 0, 0, 0}, 3, 0)
		default:
			w.signal(0x0b, id, v(0), 1)
		}
	default:
		w.signal(1, id, 0)
	}
}

const patience = 8 * time.Second
