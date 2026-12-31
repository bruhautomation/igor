package bt

import (
	"encoding/binary"
	"errors"
	"sync"
	"time"
)

type linked struct {
	status Fault
	at     uint16
	first  bool
	kind   byte
	addr   Addr
	link   *Link
}

// Link is a connection to one device.
type Link struct {
	Addr  Addr
	Kind  byte // of the address, for Low Energy: 0 its maker gave it, 1 it made it up
	host  *Host
	at    uint16
	low   bool
	room  *room
	gatt  *GATT
	pairs *pairing

	mu      sync.Mutex
	out     int // packets the radio has not sent yet
	got     []byte
	want    int
	hears   map[uint16]func([]byte) // by channel
	why     error
	done    chan struct{}
	safe    bool
	safely  chan error
	sending sync.Mutex
	name    string // what it calls itself, when that is known
}

func newLink(h *Host, at uint16, a Addr, kind byte, low bool) *Link {
	l := &Link{Addr: a, Kind: kind, host: h, at: at, low: low, room: h.br, hears: map[uint16]func([]byte){}, done: make(chan struct{})}
	if low {
		l.room = h.le
	}
	return l
}

// Done is closed when the connection has ended, and Why says how.
func (l *Link) Done() <-chan struct{} { return l.done }
func (l *Link) Why() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.why
}

// Close ends the connection.
func (l *Link) Close() error {
	select {
	case <-l.done:
		return nil
	default:
	}
	if err := l.host.hang(l.at, 0x13); err != nil {
		return err
	}
	select {
	case <-l.done:
	case <-time.After(5 * time.Second):
		return errors.New("bluetooth: the connection does not end")
	}
	return nil
}

func (l *Link) end(why error) {
	l.mu.Lock()
	if l.why != nil {
		l.mu.Unlock()
		return
	}
	l.why = why
	out, wait := l.out, l.safely
	l.out, l.safely = 0, nil
	l.mu.Unlock()
	l.room.back(out) // the radio does not count these any more
	if wait != nil {
		wait <- why
	}
	close(l.done)
}

func (l *Link) sent(n int) {
	l.mu.Lock()
	n = min(n, l.out)
	l.out -= n
	l.mu.Unlock()
	l.room.back(n)
}

func (l *Link) secret(on bool, err error) {
	l.mu.Lock()
	l.safe = on
	wait := l.safely
	l.safely = nil
	l.mu.Unlock()
	if wait != nil {
		wait <- err
	}
}

// Safe says whether nobody else can listen in.
func (l *Link) Safe() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.safe
}

func (l *Link) hear(channel uint16, f func([]byte)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if f == nil {
		delete(l.hears, channel)
		return
	}
	l.hears[channel] = f
}

// send puts a message on a channel. It returns when the radio has taken all of it.
func (l *Link) send(channel uint16, b []byte) error {
	if len(b) > 0xffff {
		return errors.New("bluetooth: too long a message")
	}
	l.sending.Lock()
	defer l.sending.Unlock()
	m := binary.LittleEndian.AppendUint16(make([]byte, 0, len(b)+4), uint16(len(b)))
	m = append(binary.LittleEndian.AppendUint16(m, channel), b...)
	mark := uint16(0) // the first piece of a message
	if !l.low {
		mark = 2
	}
	for len(m) > 0 {
		n := min(len(m), l.room.size)
		select {
		case <-l.room.free:
		case <-l.done:
			return l.Why()
		}
		l.mu.Lock()
		if l.why != nil {
			l.mu.Unlock()
			l.room.back(1)
			return l.why
		}
		l.out++
		l.mu.Unlock()
		p := binary.LittleEndian.AppendUint16(make([]byte, 0, n+5), 0)
		p[0] = data
		p = binary.LittleEndian.AppendUint16(p[:1], l.at|mark<<12)
		p = append(binary.LittleEndian.AppendUint16(p, uint16(n)), m[:n]...)
		if err := l.host.write(p); err != nil {
			return err
		}
		m, mark = m[n:], 1
	}
	return nil
}

// piece puts messages together again.
func (l *Link) piece(first bool, b []byte) {
	if first {
		if len(b) < 4 {
			return
		}
		l.want, l.got = 4+int(binary.LittleEndian.Uint16(b)), nil
	} else if l.want == 0 {
		return
	}
	if l.got = append(l.got, b...); len(l.got) < l.want {
		return
	}
	m := l.got[:l.want]
	l.got, l.want = nil, 0
	channel := binary.LittleEndian.Uint16(m[2:])
	l.mu.Lock()
	f := l.hears[channel]
	l.mu.Unlock()
	if f != nil {
		f(m[4:])
	}
}
