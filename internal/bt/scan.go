package bt

import (
	"context"
	"encoding/binary"
	"errors"
	"sync"
	"time"
)

// Report is something a device said to everybody.
type Report struct {
	Addr   Addr
	Kind   byte // of the address
	What   byte // of saying it: 0 can be connected, 4 is an answer
	Signal int  // dBm
	Data   []byte
}

type scanning struct {
	mu     sync.Mutex
	want   bool // somebody wants to hear
	on     bool // the radio listens
	active bool
	every  time.Duration
	long   time.Duration
}

// address gives the radio the one this program made up, for asking and connecting: some have none of their own.
func (h *Host) address() error {
	_, err := h.do(op(8, 5), h.keys.Own().back())
	return err
}

// Listen begins to hear what devices say to everybody. With ask it asks them for the rest as well, which they
// have to answer. every and long are how often it listens and for how long: the rest of the time is for Wi-Fi.
func (h *Host) Listen(ask bool, every, long time.Duration, f func(Report)) error {
	h.mu.Lock()
	h.heard = f
	h.mu.Unlock()
	s := &h.scan
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := h.listening(false); err != nil {
		return err
	}
	s.want, s.active, s.every, s.long = true, ask, every, long
	return h.listening(true)
}

// Deaf ends Listen.
func (h *Host) Deaf() error {
	h.scan.mu.Lock()
	defer h.scan.mu.Unlock()
	h.scan.want = false
	return h.listening(false)
}

// listening tells the radio, with the lock held.
func (h *Host) listening(on bool) error {
	s := &h.scan
	if s.on == on {
		return nil
	}
	if on {
		p := make([]byte, 0, 7)
		if s.active {
			p = append(p, 1)
		} else {
			p = append(p, 0)
		}
		units := func(d time.Duration) uint16 { return uint16(min(max(d/(625*time.Microsecond), 4), 0x4000)) }
		p = binary.LittleEndian.AppendUint16(p, units(s.every))
		p = binary.LittleEndian.AppendUint16(p, min(units(s.long), units(s.every)))
		p = append(p, 1, 0) // with the address it made up, everybody
		if _, err := h.do(op(8, 0x0b), p); err != nil {
			return err
		}
	}
	p := []byte{0, 0} // the second: the same again is news too
	if on {
		p[0] = 1
	}
	_, err := h.do(op(8, 0x0c), p)
	if err != nil && !on && errors.Is(err, Fault(0x0c)) { // it was not listening
		err = nil
	}
	if err == nil {
		s.on = on
	}
	return err
}

func (h *Host) reports(b []byte) {
	h.mu.Lock()
	f := h.heard
	h.mu.Unlock()
	if f == nil || len(b) < 1 {
		return
	}
	n, b := int(b[0]), b[1:]
	for range n {
		if len(b) < 9 || len(b) < 10+int(b[8]) {
			return
		}
		l := int(b[8])
		f(Report{What: b[0], Kind: b[1], Addr: back(b[2:]), Data: append([]byte(nil), b[9:9+l]...), Signal: int(int8(b[9+l]))})
		b = b[10+l:]
	}
}

// Connect connects to a Low Energy device. Only one at a time can be waited for.
func (h *Host) Connect(ctx context.Context, a Addr, kind byte) (*Link, error) {
	// Older radios cannot listen to everybody and wait for one device at once.
	h.scan.mu.Lock()
	defer func() {
		if h.scan.want && h.ctx.Err() == nil {
			if err := h.listening(true); err != nil {
				h.log.Warn("Bluetooth does not listen again", "err", err)
			}
		}
		h.scan.mu.Unlock()
	}()
	if err := h.listening(false); err != nil {
		return nil, err
	}
	news := make(chan linked, 1)
	h.mu.Lock()
	h.dialing = news
	h.mu.Unlock()
	defer func() { h.mu.Lock(); h.dialing = nil; h.mu.Unlock() }()
	p := []byte{0x60, 0, 0x60, 0, 0, kind & 1}
	p = append(append(p, a.back()...), 1)
	p = append(p, 24, 0, 40, 0, 0, 0, 0xf4, 1, 0, 0, 0, 0) // 30 to 50 ms apart, given up after 5 s of silence
	if _, err := h.do(op(8, 0x0d), p); err != nil {
		return nil, err
	}
	var r linked
	select {
	case r = <-news:
	case <-h.ctx.Done():
		return nil, h.Why()
	case <-ctx.Done():
		_, _ = h.do(op(8, 0x0e), nil)
		select { // it says so once more, or had just connected
		case r = <-news:
			if r.link != nil {
				_ = r.link.Close()
			}
		case <-time.After(2 * time.Second):
		}
		return nil, ctx.Err()
	}
	if r.status != 0 {
		return nil, r.status
	}
	return r.link, nil
}

// signals answers what a Low Energy device asks about the connection itself.
func (h *Host) signals(l *Link) {
	l.hear(5, func(b []byte) {
		if len(b) < 4 {
			return
		}
		id, body := b[1], b[4:]
		switch b[0] {
		case 0x12: // it would like another timing
			ok := byte(1)
			if len(body) >= 8 {
				least, most := binary.LittleEndian.Uint16(body), binary.LittleEndian.Uint16(body[2:])
				if least >= 6 && least <= most && most <= 3200 {
					ok = 0
					go l.Timing(least, most, binary.LittleEndian.Uint16(body[4:]), binary.LittleEndian.Uint16(body[6:]))
				}
			}
			go l.send(5, []byte{0x13, id, 2, 0, ok, 0})
		case 0x01, 0x13:
		default:
			go l.send(5, []byte{0x01, id, 2, 0, 0, 0}) // not understood
		}
	})
}

// Timing sets how often the two sides speak: least and most in 1.25 ms, patience in 10 ms.
func (l *Link) Timing(least, most, skip, patience uint16) error {
	p := binary.LittleEndian.AppendUint16(nil, l.at)
	for _, v := range []uint16{least, most, skip, patience, 0, 0} {
		p = binary.LittleEndian.AppendUint16(p, v)
	}
	_, err := l.host.do(op(8, 0x13), p)
	return err
}
