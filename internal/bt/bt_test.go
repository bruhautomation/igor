package bt

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func hx(s string) []byte {
	b, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
	if err != nil {
		panic(err)
	}
	return b
}

// The examples in the Bluetooth standard.
func TestPairingMath(t *testing.T) {
	same := func(name string, got []byte, want string) {
		t.Helper()
		if !bytes.Equal(got, hx(want)) {
			t.Errorf("%s = %x, want %s", name, got, want)
		}
	}
	same("cmac", cmac(hx("2b7e151628aed2a6abf7158809cf4f3c"), nil), "bb1d6929e95937287fa37d129b756746")
	same("cmac 40", cmac(hx("2b7e151628aed2a6abf7158809cf4f3c"), hx("6bc1bee22e409f96e93d7e117393172aae2d8a571e03ac9c9eb76fac45af8e5130c81c46a35ce411")), "dfa66747de9ae63030ca32611497c827")
	a := func(s string) (a Addr) { copy(a[:], hx(s)); return }
	same("c1", c1(make([]byte, 16), hx("5783D52156AD6F0E6388274EC6702EE0"), hx("07071000000101"), hx("05000800000302"), 1, a("a1a2a3a4a5a6"), 0, a("b1b2b3b4b5b6")), "1e1e3fef878988ead2a74dc5bef13b86")
	same("s1", s1(make([]byte, 16), hx("000F0E0D0C0B0A091122334455667788"), hx("010203040506070899AABBCCDDEEFF00")), "9a1fe1f0e8b0f49b5b4216ae796da062")
	n1, n2 := hx("d5cb8454d177733effffb2ec712baeab"), hx("a6e8e7cc25a75f6e216583f7ff3dc4cf")
	same("f4", f4(hx("20b003d2f297be2c5e2c83a7e9f9a5b9eff49111acf4fddbcc0301480e359de6"), hx("55188b3d32f6bb9a900afcfbeed4e72a59cb9ac2f19d7cfb6b4fdd49f47fc5fd"), n1, 0), "f2c916f107a9bd1cf1eda1bea974872d")
	a1, a2 := hx("00561237 37bfce"), hx("00a713702dcfc1")
	mac, ltk := f5(hx("ec0234a357c8ad05341010a60a397d9b99796b13b4f866f1868d34f373bfa698"), n1, n2, a1, a2)
	same("mac", mac, "2965f176a1084a02fd3f6a20ce636e20")
	same("ltk", ltk, "6986791169d7cd23980522b594750a38")
	same("f6", f6(mac, n1, n2, hx("12a3343bb453bb5408da42d20c2d0fc8"), hx("010102"), a1, a2), "e3c473989cd0e8c5d26c0b09da958f61")
}

// fake is a radio with one device in reach, a thermometer.
type fake struct {
	out    *io.PipeWriter
	in     *io.PipeReader
	mu     sync.Mutex
	wrote  map[uint16][]byte // what was written, by handle
	seen   []uint16
	locked bool // it wants pairing before it tells its secret
	pair   func(b []byte) [][]byte
	sleeps bool // it does not answer when somebody connects
	sent   int
	says   chan []byte
	at     uint16
}

func newFake() *fake {
	r, w := io.Pipe()
	f := &fake{out: w, in: r, wrote: map[uint16][]byte{}, says: make(chan []byte, 200)}
	go func() {
		for b := range f.says {
			if _, err := w.Write(b); err != nil {
				return
			}
		}
	}()
	return f
}

func (f *fake) Read(b []byte) (int, error) { return f.in.Read(b) }
func (f *fake) Close() error               { return f.out.Close() }

func (f *fake) say(b ...byte) { f.says <- slices.Clone(b) }

func (f *fake) done(op uint16, b ...byte) {
	f.say(append([]byte{4, 0x0e, byte(4 + len(b)), 1, byte(op), byte(op >> 8), 0}, b...)...)
}

var there = Addr{0xa4, 0xc1, 0x38, 1, 2, 3}

func (f *fake) Write(b []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if b[0] == data {
		f.packet(b[1:])
		return len(b), nil
	}
	o := binary.LittleEndian.Uint16(b[1:])
	f.seen = append(f.seen, o)
	switch o {
	case op(4, 1):
		f.done(o, 9, 0, 0, 9, 0, 0, 0, 0)
	case op(4, 9):
		f.done(o, 6, 5, 4, 3, 2, 1)
	case op(4, 3):
		f.done(o, 0, 0, 0, 0, 0x60, 0, 0, 0)
	case op(4, 5):
		f.done(o, 0xfd, 3, 0, 8, 0, 0, 0)
	case op(8, 2):
		f.done(o, 27, 0, 4)
	case op(8, 0x0c):
		f.done(o)
		if b[4] == 1 {
			f.say(append(append([]byte{4, 0x3e, 15, 2, 1, 0, 0}, there.back()...), 3, 2, 1, 6, 0xc4)...)
		}
	case op(8, 0x0d):
		f.say(4, 0x0f, 4, 0, 1, byte(o), byte(o>>8))
		if !f.sleeps {
			time.AfterFunc(5*time.Millisecond, func() {
				f.say(append(append([]byte{4, 0x3e, 19, 1, 0, 0x40, 0, 0, 0}, there.back()...), 40, 0, 0, 0, 0xf4, 1, 0)...)
			})
		}
	case op(8, 0x0e):
		f.done(o)
		f.say(append(append([]byte{4, 0x3e, 19, 1, 2, 0, 0, 0, 0}, there.back()...), 0, 0, 0, 0, 0, 0, 0)...)
	case op(8, 0x19):
		f.say(4, 0x0f, 4, 0, 1, byte(o), byte(o>>8))
		f.locked = false
		time.AfterFunc(5*time.Millisecond, func() { f.say(4, 0x08, 4, 0, 0x40, 0, 1) })
	case op(1, 6):
		f.say(4, 0x0f, 4, 0, 1, byte(o), byte(o>>8))
		time.AfterFunc(5*time.Millisecond, func() { f.say(4, 0x05, 4, 0, 0x40, 0, 0x16) })
	default:
		f.done(o)
	}
	return len(b), nil
}

var rest []byte

func (f *fake) packet(b []byte) {
	f.sent++
	f.say(4, 0x13, 5, 1, 0x40, 0, 1, 0)
	at := binary.LittleEndian.Uint16(b)
	if at>>12&3 != 1 {
		rest = nil
	}
	rest = append(rest, b[4:]...)
	if len(rest) < 4 || len(rest) < 4+int(binary.LittleEndian.Uint16(rest)) {
		return
	}
	ch, m := binary.LittleEndian.Uint16(rest[2:]), slices.Clone(rest[4:])
	switch ch {
	case attribute:
		if a := f.answer(m); a != nil {
			f.send(ch, a)
		}
	case security:
		for _, a := range f.pair(m) {
			f.send(ch, a)
		}
	}
}

// send speaks in the small pieces of old radios.
func (f *fake) send(ch uint16, m []byte) {
	b := binary.LittleEndian.AppendUint16(nil, uint16(len(m)))
	b = append(binary.LittleEndian.AppendUint16(b, ch), m...)
	var all []byte
	for i, mark := 0, byte(0x20); i < len(b); i, mark = i+27, 0x10 {
		p := b[i:min(i+27, len(b))]
		all = append(append(all, 2, 0x40, mark, byte(len(p)), 0), p...)
	}
	f.say(all...)
}

var long = []byte(strings.Repeat("a long name that does not fit into one message ", 3))

func (f *fake) answer(b []byte) []byte {
	no := func(why byte) []byte { return []byte{1, b[0], b[1], b[2], why} }
	if b[0] == 0x18 {
		return []byte{0x19}
	}
	h := binary.LittleEndian.Uint16(b[1:])
	switch b[0] {
	case 0x02:
		return []byte{3, 50, 0}
	case 0x10:
		switch {
		case h <= 1:
			return []byte{0x11, 6, 1, 0, 5, 0, 0x00, 0x18}
		case h <= 6:
			return append([]byte{0x11, 20, 6, 0, 0xff, 0xff}, turned(hx("ebe0ccb07a0a4b0c8a1a6ff2997da3a6"))...)
		}
		return no(0x0a)
	case 0x08:
		switch {
		case h <= 2:
			return []byte{0x09, 7, 2, 0, 2, 3, 0, 0x00, 0x2a}
		case h > 5 && h <= 7:
			return append([]byte{0x09, 21, 7, 0, 0x1a, 8, 0}, turned(hx("ebe0ccc17a0a4b0c8a1a6ff2997da3a6"))...)
		}
		return no(0x0a)
	case 0x04:
		if h == 9 {
			return []byte{0x05, 1, 9, 0, 0x02, 0x29}
		}
		return no(0x0a)
	case 0x0a:
		if h == 3 {
			return append([]byte{0x0b}, long[:49]...)
		}
		if h == 8 && f.locked {
			return no(0x05)
		}
		return []byte{0x0b, 0x15, 0x09}
	case 0x0c:
		o := int(binary.LittleEndian.Uint16(b[3:]))
		return append([]byte{0x0d}, long[o:min(o+49, len(long))]...)
	case 0x12:
		f.wrote[h] = slices.Clone(b[3:])
		if h == 9 {
			time.AfterFunc(5*time.Millisecond, func() { f.send(attribute, []byte{0x1b, 8, 0, 0x16, 0x09}) })
		}
		return []byte{0x13}
	case 0x16:
		f.wrote[h] = append(f.wrote[h], b[5:]...)
		return append([]byte{0x17}, b[1:]...)
	}
	return nil
}

func open(t *testing.T, f *fake, k Keys) *Host {
	t.Helper()
	h, err := Open(f, Addr{}, k, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Close() })
	return h
}

func TestHearAndRead(t *testing.T) {
	f := newFake()
	h := open(t, f, nil)
	if h.Addr.String() != "01:02:03:04:05:06" || h.Classic {
		t.Fatal(h.Addr, h.Classic)
	}
	heard := make(chan Report, 9)
	if err := h.Listen(false, 300*time.Millisecond, 60*time.Millisecond, func(r Report) { heard <- r }); err != nil {
		t.Fatal(err)
	}
	r := <-heard
	if r.Addr != there || r.Signal != -60 || !bytes.Equal(r.Data, []byte{2, 1, 6}) || AddrOf(r.Addr.Number()) != there {
		t.Fatal(r)
	}
	ctx, stop := context.WithTimeout(t.Context(), 10*time.Second)
	defer stop()
	l, err := h.Connect(ctx, r.Addr, r.Kind)
	if err != nil {
		t.Fatal(err)
	}
	<-heard // it listens again beside the connection
	g := l.GATT()
	if err := g.Agree(ctx); err != nil || g.MTU() != 50 {
		t.Fatal(g.MTU(), err)
	}
	all, err := g.Services(ctx)
	if err != nil || len(all) != 2 || len(all[1].Values) != 1 || len(all[1].Values[0].More) != 1 {
		t.Fatalf("%+v %v", all, err)
	}
	if v := all[1].Values[0]; v.UUID.String() != "ebe0ccc1-7a0a-4b0c-8a1a-6ff2997da3a6" || v.Handle != 8 || v.More[0].UUID != Short(0x2902) || v.More[0].Handle != 9 {
		t.Fatalf("%+v", v)
	}
	if b, err := g.Read(ctx, 3); err != nil || !bytes.Equal(b, long) {
		t.Fatalf("%q %v", b, err)
	}
	told := make(chan []byte, 1)
	g.Told(func(at uint16, b []byte) {
		if at == 8 {
			told <- b
		}
	})
	if err := g.Write(ctx, 9, []byte{1, 0}, true); err != nil {
		t.Fatal(err)
	}
	if b := <-told; !bytes.Equal(b, []byte{0x16, 9}) {
		t.Fatal(b)
	}
	if err := g.Write(ctx, 20, long, true); err != nil || !bytes.Equal(f.wrote[20], long) {
		t.Fatal(err, len(f.wrote[20]))
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Read(ctx, 3); err == nil {
		t.Fatal("read from a connection that ended")
	}
	if n := len(h.le.free); n != 4 {
		t.Fatalf("the radio has room for %d packets instead of 4", n)
	}
}

func TestNobodyThere(t *testing.T) {
	f := newFake()
	f.sleeps = true
	h := open(t, f, nil)
	ctx, stop := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer stop()
	if _, err := h.Connect(ctx, there, 0); err != context.DeadlineExceeded {
		t.Fatal(err)
	}
	if !slices.Contains(f.seen, op(8, 0x0e)) {
		t.Fatal("it goes on trying")
	}
}

func TestPairs(t *testing.T) {
	for _, newer := range []bool{false, true} {
		f, k := newFake(), &Memory{}
		f.locked = true
		other := &partner{own: k.Own(), newer: newer}
		f.pair = other.answer
		h := open(t, f, k)
		ctx, stop := context.WithTimeout(t.Context(), 10*time.Second)
		defer stop()
		l, err := h.Connect(ctx, there, 0)
		if err != nil {
			t.Fatal(err)
		}
		go func() { // what it gives once nobody can listen in
			for !l.Safe() {
				time.Sleep(time.Millisecond)
			}
			for _, b := range other.gives() {
				f.send(security, b)
				time.Sleep(3 * time.Millisecond)
			}
		}()
		if b, err := l.GATT().Read(ctx, 8); err != nil || !bytes.Equal(b, []byte{0x15, 9}) {
			t.Fatal(newer, b, err)
		}
		if got, ok := k.Get(there); !ok || !bytes.Equal(got.Low, other.key) {
			t.Fatalf("newer %v: it keeps %x instead of %x", newer, got.Low, other.key)
		}
	}
}
