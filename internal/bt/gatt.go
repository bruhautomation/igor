package bt

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"time"
)

// UUID names a kind of service or value. The short ones are written out in full.
type UUID [16]byte

var base = UUID{0, 0, 0, 0, 0, 0, 0x10, 0, 0x80, 0, 0, 0x80, 0x5f, 0x9b, 0x34, 0xfb}

// Short is the UUID of a short name.
func Short(n uint32) UUID {
	u := base
	binary.BigEndian.PutUint32(u[:], n)
	return u
}

func (u UUID) String() string {
	return fmt.Sprintf("%x-%x-%x-%x-%x", u[:4], u[4:6], u[6:8], u[8:10], u[10:])
}

// Halves is the UUID as two numbers.
func (u UUID) Halves() []uint64 {
	return []uint64{binary.BigEndian.Uint64(u[:]), binary.BigEndian.Uint64(u[8:])}
}

func uuid(b []byte) (u UUID) {
	switch len(b) {
	case 2:
		return Short(uint32(binary.LittleEndian.Uint16(b)))
	case 4:
		return Short(binary.LittleEndian.Uint32(b))
	case 16:
		for i := range u {
			u[i] = b[15-i]
		}
	}
	return u
}

// Service is a part of what a device offers, and Value is something in it to read, write or be told of.
type Service struct {
	UUID       UUID
	Handle, To uint16
	Values     []Value
}

type Value struct {
	UUID   UUID
	Handle uint16
	Can    byte // 2 read, 4 write without an answer, 8 write, 16 tell, 32 tell and be answered
	More   []Descriptor
}

type Descriptor struct {
	UUID   UUID
	Handle uint16
}

// Refusal is the other device's reason for not answering a question about its values.
type Refusal byte

func (r Refusal) Error() string {
	switch r {
	case 0x01:
		return "bluetooth: there is no such value"
	case 0x02:
		return "bluetooth: this value cannot be read"
	case 0x03:
		return "bluetooth: this value cannot be written"
	case 0x05, 0x08, 0x0c, 0x0f:
		return "bluetooth: only for paired devices"
	case 0x0a:
		return "bluetooth: nothing found"
	}
	return fmt.Sprintf("bluetooth: the device refuses (%#02x)", byte(r))
}

// needsPairing are the refusals that pairing can cure.
func (r Refusal) needsPairing() bool { return r == 0x05 || r == 0x08 || r == 0x0c || r == 0x0f }

const (
	attribute = 4   // its channel
	most      = 517 // the longest message
)

// GATT asks a Low Energy device for its values.
type GATT struct {
	l   *Link
	one sync.Mutex

	mu    sync.Mutex
	mtu   int
	reply chan []byte
	tells func(handle uint16, b []byte)
}

func newGatt(l *Link) *GATT {
	g := &GATT{l: l, mtu: 23, reply: make(chan []byte, 1)}
	l.hear(attribute, g.take)
	return g
}

// GATT is the way to the device's values.
func (l *Link) GATT() *GATT { return l.gatt }

// Told sets who hears what the device tells by itself.
func (g *GATT) Told(f func(handle uint16, b []byte)) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.tells = f
}

// MTU is the longest message both sides take.
func (g *GATT) MTU() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.mtu
}

func (g *GATT) take(b []byte) {
	if len(b) == 0 {
		return
	}
	switch b[0] {
	case 0x1b, 0x1d: // it tells something, and wants to know in the second case that it was heard
		if len(b) >= 3 {
			g.mu.Lock()
			f := g.tells
			g.mu.Unlock()
			if f != nil {
				f(binary.LittleEndian.Uint16(b[1:]), b[3:])
			}
		}
		if b[0] == 0x1d {
			go g.l.send(attribute, []byte{0x1e})
		}
	case 0x01, 0x03, 0x05, 0x07, 0x09, 0x0b, 0x0d, 0x0f, 0x11, 0x13, 0x17, 0x19:
		select {
		case g.reply <- b:
		default:
		}
	case 0x02: // how long may messages be
		go g.l.send(attribute, []byte{0x03, most & 0xff, most >> 8})
		if len(b) >= 3 {
			g.agree(int(binary.LittleEndian.Uint16(b[1:])))
		}
	default: // it asks for something of ours: there is nothing
		if b[0]&0x40 == 0 && b[0]&1 == 0 && b[0] != 0x1e {
			no := []byte{0x01, b[0], 0, 0, 0x06}
			if len(b) >= 3 && (b[0] == 0x04 || b[0] == 0x06 || b[0] == 0x08 || b[0] == 0x0a || b[0] == 0x0c || b[0] == 0x10 || b[0] == 0x12) {
				no[2], no[3], no[4] = b[1], b[2], 0x0a
				if b[0] == 0x0a || b[0] == 0x0c || b[0] == 0x12 {
					no[4] = 0x01
				}
			}
			go g.l.send(attribute, no)
		}
	}
}

func (g *GATT) agree(theirs int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.mtu = max(23, min(theirs, most))
}

// ask sends one question and gives the answer, whose kind has to be the question's plus one.
func (g *GATT) ask(ctx context.Context, q []byte) ([]byte, error) {
	g.one.Lock()
	defer g.one.Unlock()
	select {
	case <-g.reply: // to a question nobody waits for any more
	default:
	}
	if err := g.l.send(attribute, q); err != nil {
		return nil, err
	}
	late := time.NewTimer(30 * time.Second) // what the standard says
	defer late.Stop()
	for {
		select {
		case b := <-g.reply:
			if b[0] == 0x01 && len(b) >= 5 && b[1] == q[0] {
				return nil, Refusal(b[4])
			}
			if b[0] == q[0]+1 {
				return b[1:], nil
			}
		case <-g.l.done:
			return nil, g.l.Why()
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-late.C:
			go g.l.Close() // nothing may be asked after this
			return nil, errors.New("bluetooth: the device does not answer")
		}
	}
}

// curing asks, and once more after pairing when the device wants that first.
func (g *GATT) curing(ctx context.Context, q []byte) ([]byte, error) {
	b, err := g.ask(ctx, q)
	var no Refusal
	if errors.As(err, &no) && no.needsPairing() && !g.l.Safe() {
		if perr := g.l.Pair(ctx); perr != nil {
			return nil, fmt.Errorf("%w, and pairing failed: %w", err, perr)
		}
		return g.ask(ctx, q)
	}
	return b, err
}

// Agree finds out how long messages may be. A device that does not know the question keeps to the shortest.
func (g *GATT) Agree(ctx context.Context) error {
	b, err := g.ask(ctx, []byte{0x02, most & 0xff, most >> 8})
	var no Refusal
	if errors.As(err, &no) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(b) >= 2 {
		g.agree(int(binary.LittleEndian.Uint16(b)))
	}
	return nil
}

func span(q byte, from, to uint16, kind uint16) []byte {
	b := binary.LittleEndian.AppendUint16([]byte{q}, from)
	b = binary.LittleEndian.AppendUint16(b, to)
	if kind != 0 {
		b = binary.LittleEndian.AppendUint16(b, kind)
	}
	return b
}

// walk asks the same question for the next handles until there are none. each gets an entry and says up to where
// it goes.
func (g *GATT) walk(ctx context.Context, q byte, from, to, kind uint16, each func(b []byte) (last uint16, err error)) error {
	for {
		b, err := g.curing(ctx, span(q, from, to, kind))
		if errors.Is(err, Refusal(0x0a)) || errors.Is(err, Refusal(0x01)) {
			return nil
		}
		if err != nil {
			return err
		}
		if len(b) < 1 {
			return errors.New("bluetooth: an empty answer")
		}
		size, b := int(b[0]), b[1:]
		if q == 0x04 { // here it says the kind of name instead
			size = map[int]int{1: 4, 2: 18}[size]
		}
		if size < 4 || len(b) < size {
			return errors.New("bluetooth: an answer that makes no sense")
		}
		last := uint16(0)
		for ; len(b) >= size; b = b[size:] {
			if last, err = each(b[:size]); err != nil {
				return err
			}
		}
		if last < from || last >= to { // the end, or a device that goes backwards
			return nil
		}
		from = last + 1
	}
}

// Services is everything the device offers.
func (g *GATT) Services(ctx context.Context) (out []Service, err error) {
	err = g.walk(ctx, 0x10, 1, 0xffff, 0x2800, func(b []byte) (uint16, error) {
		s := Service{Handle: binary.LittleEndian.Uint16(b), To: binary.LittleEndian.Uint16(b[2:]), UUID: uuid(b[4:])}
		out = append(out, s)
		return s.To, nil
	})
	if err != nil {
		return nil, err
	}
	for i := range out {
		s := &out[i]
		err = g.walk(ctx, 0x08, s.Handle, s.To, 0x2803, func(b []byte) (uint16, error) {
			if len(b) < 7 {
				return 0, errors.New("bluetooth: an answer that makes no sense")
			}
			s.Values = append(s.Values, Value{Can: b[2], Handle: binary.LittleEndian.Uint16(b[3:]), UUID: uuid(b[5:])})
			return binary.LittleEndian.Uint16(b), nil
		})
		if err != nil {
			return nil, err
		}
		for j := range s.Values {
			v, to := &s.Values[j], s.To
			if j+1 < len(s.Values) {
				to = s.Values[j+1].Handle - 2 // the one before the next value's own entry
			}
			if v.Handle >= to {
				continue
			}
			err = g.walk(ctx, 0x04, v.Handle+1, to, 0, func(b []byte) (uint16, error) {
				d := Descriptor{Handle: binary.LittleEndian.Uint16(b), UUID: uuid(b[2:])}
				if d.UUID != Short(0x2803) {
					v.More = append(v.More, d)
				}
				return d.Handle, nil
			})
			if err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// Read reads a value or a descriptor, however long.
func (g *GATT) Read(ctx context.Context, handle uint16) ([]byte, error) {
	b, err := g.curing(ctx, binary.LittleEndian.AppendUint16([]byte{0x0a}, handle))
	if err != nil {
		return nil, err
	}
	out := append([]byte(nil), b...)
	for len(b) == g.MTU()-1 && len(out) < 512 {
		q := binary.LittleEndian.AppendUint16([]byte{0x0c}, handle)
		b, err = g.ask(ctx, binary.LittleEndian.AppendUint16(q, uint16(len(out))))
		var no Refusal
		if errors.As(err, &no) { // it was exactly that long
			break
		}
		if err != nil {
			return nil, err
		}
		out = append(out, b...)
	}
	return out, nil
}

// Write writes a value or a descriptor. Without answer nobody learns whether it arrived.
func (g *GATT) Write(ctx context.Context, handle uint16, b []byte, answer bool) error {
	if !answer {
		if len(b) > g.MTU()-3 {
			return errors.New("bluetooth: too long to write without an answer")
		}
		return g.l.send(attribute, append(binary.LittleEndian.AppendUint16([]byte{0x52}, handle), b...))
	}
	if len(b) <= g.MTU()-3 {
		_, err := g.curing(ctx, append(binary.LittleEndian.AppendUint16([]byte{0x12}, handle), b...))
		return err
	}
	for at := 0; at < len(b); {
		n := min(len(b)-at, g.MTU()-5)
		q := binary.LittleEndian.AppendUint16([]byte{0x16}, handle)
		q = append(binary.LittleEndian.AppendUint16(q, uint16(at)), b[at:at+n]...)
		if _, err := g.curing(ctx, q); err != nil {
			_, _ = g.ask(ctx, []byte{0x18, 0})
			return err
		}
		at += n
	}
	_, err := g.ask(ctx, []byte{0x18, 1})
	return err
}
