// Package bt is a Bluetooth host: the half of Bluetooth that is a program. The other half is the radio's own, and
// the two speak in packets over a line that a driver gives. It needs nothing from the kernel but that line, so it
// is the same on every device, on those too whose kernel knows no Bluetooth.
package bt

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Addr is a device's address, written as people do: the first byte first.
type Addr [6]byte

func (a Addr) String() string {
	return fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X", a[0], a[1], a[2], a[3], a[4], a[5])
}

// Number is the address as one number, the way Home Assistant writes it.
func (a Addr) Number() (n uint64) {
	for _, b := range a {
		n = n<<8 | uint64(b)
	}
	return n
}

// AddrOf is the address of a number.
func AddrOf(n uint64) (a Addr) {
	for i := range a {
		a[5-i] = byte(n >> (8 * i))
	}
	return a
}

// ParseAddr reads an address as people write it.
func ParseAddr(s string) (a Addr, err error) {
	b, err := hex.DecodeString(strings.ReplaceAll(s, ":", ""))
	if err != nil || len(b) != len(a) {
		return a, errors.New("not a Bluetooth address")
	}
	return Addr(b), nil
}

// The radio has an address's last byte first.
func back(b []byte) (a Addr) {
	for i := range a {
		a[i] = b[5-i]
	}
	return a
}

func (a Addr) back() []byte { return []byte{a[5], a[4], a[3], a[2], a[1], a[0]} }

// Fault is what the radio or the other side answered instead of doing it.
type Fault byte

var faults = map[Fault]string{
	0x01: "the radio does not know this command", 0x02: "no such connection", 0x04: "the other device does not answer", 0x05: "the pairing is not valid any more",
	0x06: "the other device has forgotten the pairing", 0x07: "the radio's memory is full", 0x08: "the connection was lost", 0x09: "the radio has no room for another connection", 0x0b: "it is connected already",
	0x0c: "not now", 0x0d: "refused, no room", 0x0e: "refused, not safe enough", 0x11: "the radio cannot do that", 0x12: "the radio does not take these values", 0x13: "the other device ended it", 0x16: "ended here",
	0x18: "the other device allows no pairing", 0x1f: "unknown reason", 0x22: "the other device did not answer in time", 0x3b: "the other device does not take this timing", 0x3c: "nothing heard in time", 0x3e: "the connection did not come about",
}

func (f Fault) Error() string {
	if s := faults[f]; s != "" {
		return "bluetooth: " + s
	}
	return fmt.Sprintf("bluetooth: fault %#02x", byte(f))
}

// ErrClosed says that the radio is gone.
var ErrClosed = errors.New("bluetooth: the radio is off")

// The kinds of packet on the line.
const (
	command = 1
	data    = 2
	event   = 4
)

// Op is a command to the radio: its group and its number in it.
func op(group, number uint16) uint16 { return group<<10 | number }

type answer struct {
	op     uint16
	status Fault
	body   []byte
	done   bool // the whole answer, and not only word that it began
}

// Host is one radio.
type Host struct {
	line io.ReadWriteCloser
	log  *slog.Logger

	Addr    Addr // the radio's own
	Classic bool // it can do more than Low Energy: sound
	version byte

	one     sync.Mutex // one command at a time
	writing sync.Mutex
	answers chan answer
	ctx     context.Context
	stop    context.CancelCauseFunc

	le, br *room // the radio's own memory for packets on their way out

	mu      sync.Mutex
	links   map[uint16]*Link
	early   map[uint16][][]byte // packets of a link that came before word of the link itself
	dialing chan linked
	heard   func(Report)
	scan    scanning
	keys    Keys
	air     *Air // sound, when somebody wants that
}

// room counts the packets the radio can still take.
type room struct {
	size int
	free chan struct{}
}

func newRoom(size, n int) *room {
	r := &room{size: size, free: make(chan struct{}, n)}
	for range n {
		r.free <- struct{}{}
	}
	return r
}

func (r *room) back(n int) {
	for range n {
		select {
		case r.free <- struct{}{}:
		default:
		}
	}
}

// Open starts the radio behind a line. keys is where pairings are kept.
// own is the unit's own address, for radios that wake with one they all have; nothing when it is not known.
func Open(line io.ReadWriteCloser, own Addr, keys Keys, log *slog.Logger) (*Host, error) {
	if keys == nil {
		keys = &Memory{}
	}
	ctx, stop := context.WithCancelCause(context.Background())
	h := &Host{line: line, log: log, answers: make(chan answer, 4), ctx: ctx, stop: stop, links: map[uint16]*Link{}, early: map[uint16][][]byte{}, keys: keys}
	go h.read()
	if err := h.begin(own); err != nil {
		h.fail(err)
		return nil, err
	}
	return h, nil
}

// Done is closed when the radio is gone. Why says how it ended.
func (h *Host) Done() <-chan struct{} { return h.ctx.Done() }
func (h *Host) Why() error            { return context.Cause(h.ctx) }

// Close turns the radio off.
func (h *Host) Close() error {
	if h.ctx.Err() == nil {
		_, _ = h.do(op(3, 3), nil) // so that it does not go on by itself
	}
	h.fail(ErrClosed)
	return nil
}

func (h *Host) fail(why error) {
	if h.ctx.Err() != nil {
		return
	}
	h.stop(why)
	_ = h.line.Close()
	h.mu.Lock()
	all := h.links
	h.links = map[uint16]*Link{}
	h.mu.Unlock()
	for _, l := range all {
		l.end(why)
	}
}

// name gives the radio its address. Every maker has a word of its own for that.
func (h *Host) name(own Addr, maker uint16) {
	var err error
	switch b := own.back(); maker {
	case 70: // MediaTek
		_, err = h.do(op(0x3f, 0x1a), b)
	case 29: // Qualcomm
		_, err = h.do(op(0x3f, 0x14), append([]byte{1, 2, 6}, b...))
	default:
		h.log.Info("Nobody knows how to give this radio its address", "maker", maker)
	}
	if err != nil {
		h.log.Warn("The radio does not take its address", "err", err)
	}
}

func (h *Host) begin(own Addr) error {
	var err error
	for range 3 { // a radio that just woke can miss the first word
		if _, err = h.do(op(3, 3), nil); err == nil {
			break
		}
	}
	if err != nil {
		return fmt.Errorf("the radio does not answer: %w", err)
	}
	b, err := h.do(op(4, 1), nil)
	if err != nil {
		return err
	}
	if len(b) > 0 {
		h.version = b[0]
	}
	if len(b) >= 6 && own != (Addr{}) {
		h.name(own, binary.LittleEndian.Uint16(b[4:]))
	}
	if b, err = h.do(op(4, 9), nil); err != nil {
		return err
	}
	if len(b) >= 6 {
		h.Addr = back(b)
	}
	can, err := h.do(op(4, 3), nil)
	if err != nil {
		return err
	}
	low := len(can) >= 8 && can[4]&0x40 != 0
	h.Classic = len(can) >= 8 && can[4]&0x20 == 0
	if !low && !h.Classic {
		return errors.New("bluetooth: the radio can do nothing this program knows")
	}
	if b, err = h.do(op(4, 5), nil); err != nil {
		return err
	}
	if len(b) >= 7 {
		if size, n := int(binary.LittleEndian.Uint16(b)), int(binary.LittleEndian.Uint16(b[3:])); n > 0 {
			h.br = newRoom(size, n)
		}
	}
	// Everything the radio could tell, and of Low Energy what is understood here.
	if _, err = h.do(op(3, 1), []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xbf, 0x3d}); err != nil {
		return err
	}
	if low {
		if _, err = h.do(op(3, 0x6d), []byte{1, 0}); err != nil {
			h.log.Debug("The radio needs not be told of Low Energy", "err", err)
		}
		if _, err = h.do(op(8, 1), []byte{0x1f, 0, 0, 0, 0, 0, 0, 0}); err != nil {
			return err
		}
		if b, err = h.do(op(8, 2), nil); err != nil {
			return err
		}
		if len(b) >= 3 {
			if size, n := int(binary.LittleEndian.Uint16(b)), int(b[2]); size > 0 && n > 0 {
				h.le = newRoom(size, n)
			}
		}
		if err = h.address(); err != nil {
			return err
		}
	}
	if h.le == nil { // the two share
		h.le = h.br
	}
	if h.le == nil {
		return errors.New("bluetooth: the radio has no room for packets")
	}
	if h.br == nil {
		h.br = h.le
	}
	return nil
}

// do sends a command and waits for the radio to have done it, or, for what takes long, to have begun.
func (h *Host) do(what uint16, with []byte) ([]byte, error) {
	h.one.Lock()
	defer h.one.Unlock()
	for len(h.answers) > 0 { // of a command that was given up
		<-h.answers
	}
	if err := h.write(append([]byte{command, byte(what), byte(what >> 8), byte(len(with))}, with...)); err != nil {
		return nil, err
	}
	late := time.NewTimer(4 * time.Second)
	defer late.Stop()
	for {
		select {
		case a := <-h.answers:
			if a.op != what {
				continue
			}
			if a.status != 0 {
				return a.body, a.status
			}
			return a.body, nil
		case <-late.C:
			return nil, fmt.Errorf("bluetooth: command %#04x: no answer", what)
		case <-h.ctx.Done():
			return nil, h.Why()
		}
	}
}

func (h *Host) write(b []byte) error {
	h.writing.Lock()
	defer h.writing.Unlock()
	for try := 0; ; try++ {
		if h.ctx.Err() != nil {
			return h.Why()
		}
		_, err := h.line.Write(b)
		if err == nil {
			return nil
		}
		// Some drivers say that they are full instead of waiting.
		if !(errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EAGAIN)) || try > 200 {
			return err
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (h *Host) read() {
	r := bufio.NewReaderSize(h.line, 1024) // some drivers complain when they are asked for more
	for {
		if err := h.next(r); err != nil {
			h.fail(fmt.Errorf("bluetooth: the line to the radio ended: %w", err))
			return
		}
	}
}

// next takes one packet from the line.
func (h *Host) next(r *bufio.Reader) error {
	kind, err := r.ReadByte()
	if err != nil {
		return err
	}
	head := map[byte]int{data: 4, 3: 3, event: 2}[kind]
	if head == 0 {
		return fmt.Errorf("a packet of the kind %#02x", kind)
	}
	b := make([]byte, head, 300)
	if _, err = io.ReadFull(r, b); err != nil {
		return err
	}
	n := int(b[head-1])
	if kind == data {
		n = int(binary.LittleEndian.Uint16(b[2:]))
	}
	body := make([]byte, n)
	if _, err = io.ReadFull(r, body); err != nil {
		return err
	}
	switch kind {
	case event:
		h.event(b[0], body)
	case data:
		at := binary.LittleEndian.Uint16(b)
		h.packet(at&0xfff, at>>12&3 != 1, body)
	}
	return nil
}

// event is news from the radio. Nothing here may wait: what has to goes on beside it.
func (h *Host) event(code byte, b []byte) {
	short := func(n int) bool { return len(b) < n }
	switch code {
	case 0x0e: // done
		if short(4) {
			return
		}
		h.answered(answer{op: binary.LittleEndian.Uint16(b[1:]), status: Fault(b[3]), body: b[4:], done: true})
	case 0x0f: // begun, or refused
		if short(4) {
			return
		}
		h.answered(answer{op: binary.LittleEndian.Uint16(b[2:]), status: Fault(b[0])})
	case 0x13: // packets are on the air
		if short(1) {
			return
		}
		for i := 0; i < int(b[0]) && len(b) >= 1+(i+1)*4; i++ {
			at, n := binary.LittleEndian.Uint16(b[1+i*4:])&0xfff, int(binary.LittleEndian.Uint16(b[3+i*4:]))
			if l := h.link(at); l != nil {
				l.sent(n)
			}
		}
	case 0x05: // a connection ended
		if short(4) || b[0] != 0 {
			return
		}
		at := binary.LittleEndian.Uint16(b[1:]) & 0xfff
		h.mu.Lock()
		l := h.links[at]
		delete(h.links, at)
		delete(h.early, at)
		h.mu.Unlock()
		if l != nil {
			l.end(Fault(b[3]))
		}
	case 0x08, 0x30: // it is secret now, or not
		if short(3) {
			return
		}
		if l := h.link(binary.LittleEndian.Uint16(b[1:]) & 0xfff); l != nil {
			var err error
			if b[0] != 0 {
				err = Fault(b[0])
			}
			l.secret(err == nil && (code == 0x30 || len(b) > 3 && b[3] != 0), err)
		}
	case 0x3e:
		if !short(1) {
			h.low(b[0], b[1:])
		}
	default:
		h.mu.Lock()
		a := h.air
		h.mu.Unlock()
		if a != nil {
			a.event(code, b)
		}
	}
}

func (h *Host) answered(a answer) {
	select {
	case h.answers <- a:
	default:
	}
}

func (h *Host) link(at uint16) *Link {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.links[at]
}

// low is news about Low Energy.
func (h *Host) low(code byte, b []byte) {
	switch code {
	case 1: // connected, or not
		if len(b) < 18 {
			return
		}
		r := linked{status: Fault(b[0]), at: binary.LittleEndian.Uint16(b[1:]) & 0xfff, first: b[3] == 0, kind: b[4], addr: back(b[5:])}
		h.mu.Lock()
		want := h.dialing
		if r.status == 0 && want != nil {
			r.link = newLink(h, r.at, r.addr, r.kind, true)
			h.signals(r.link)
			r.link.gatt = newGatt(r.link)
			r.link.pairs = newPairing(r.link)
			h.links[r.at] = r.link
		}
		h.mu.Unlock()
		if want != nil {
			select {
			case want <- r:
			default:
			}
		} else if r.status == 0 {
			go h.hang(r.at, 0x13)
		}
		h.flushEarly(r.at)
	case 2:
		h.reports(b)
	case 5: // the key for an encryption the other side began
		if len(b) >= 2 {
			at := binary.LittleEndian.Uint16(b)
			go h.do(op(8, 0x1b), []byte{byte(at), byte(at >> 8)}) // it never does: this side always begins
		}
	}
}

func (h *Host) flushEarly(at uint16) {
	h.mu.Lock()
	early := h.early[at]
	delete(h.early, at)
	h.mu.Unlock()
	for _, p := range early {
		h.packet(at, p[0] == 1, p[1:])
	}
}

// packet is a piece of what came over a connection.
func (h *Host) packet(at uint16, first bool, b []byte) {
	l := h.link(at)
	if l == nil {
		h.mu.Lock()
		if len(h.early[at]) < 8 && len(h.early) < 8 {
			mark := byte(0)
			if first {
				mark = 1
			}
			h.early[at] = append(h.early[at], append([]byte{mark}, b...))
		}
		h.mu.Unlock()
		return
	}
	l.piece(first, b)
}

func (h *Host) hang(at uint16, why byte) error {
	_, err := h.do(op(1, 6), []byte{byte(at), byte(at >> 8), why})
	return err
}
