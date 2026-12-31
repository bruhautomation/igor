package bt

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"os"
	"testing"
	"time"
)

// thermometer makes a real radio the device that bt_test.go pretends: BT_ROLE=thermometer on one device, and
// BT_ROLE=reader with BT_TO on the other.
func thermometer(t *testing.T, line io.ReadWriteCloser, until time.Time) {
	f := newFake()
	f.locked = true
	var other *partner
	var got []byte
	do := func(o uint16, b ...byte) {
		if _, err := line.Write(append([]byte{1, byte(o), byte(o >> 8), byte(len(b))}, b...)); err != nil {
			t.Error(err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	send := func(ch uint16, m []byte) {
		b := binary.LittleEndian.AppendUint16(nil, uint16(len(m)))
		b = append(binary.LittleEndian.AppendUint16(b, ch), m...)
		for i, mark := 0, byte(0); i < len(b); i, mark = i+27, 0x10 {
			p := b[i:min(i+27, len(b))]
			_, _ = line.Write(append([]byte{2, byte(f.at), byte(f.at>>8) | mark, byte(len(p)), 0}, p...))
		}
	}
	go func() {
		r := bufio.NewReaderSize(line, 1024)
		for {
			kind, err := r.ReadByte()
			if err != nil {
				return
			}
			head := make([]byte, map[byte]int{2: 4, 4: 2}[kind])
			_, _ = io.ReadFull(r, head)
			n := int(head[len(head)-1])
			if kind == 2 {
				n = int(binary.LittleEndian.Uint16(head[2:]))
			}
			b := make([]byte, n)
			_, _ = io.ReadFull(r, b)
			switch {
			case kind == 4 && head[0] == 0x3e && b[0] == 1 && b[1] == 0:
				f.at = binary.LittleEndian.Uint16(b[2:]) & 0xfff
				other = &partner{own: back(b[6:]), kind: b[5], me: Addr{0xc4, 0xc1, 0x38, 1, 2, 3}, newer: os.Getenv("BT_OLD") == ""}
			case kind == 4 && head[0] == 0x3e && b[0] == 5: // the key, please
				go do(op(8, 0x1a), append([]byte{byte(f.at), byte(f.at >> 8)}, other.short()...)...)
			case kind == 4 && head[0] == 0x08:
				f.locked = false
				for _, m := range other.gives() {
					send(security, m)
				}
			case kind == 2:
				if head[1]>>4&3 != 1 {
					got = nil
				}
				if got = append(got, b...); len(got) < 4 || len(got) < 4+int(binary.LittleEndian.Uint16(got)) {
					continue
				}
				m := got[4:]
				switch binary.LittleEndian.Uint16(got[2:]) {
				case attribute:
					if a := f.answer(m); a != nil {
						send(attribute, a)
					}
					if m[0] == 0x12 && m[1] == 9 {
						send(attribute, []byte{0x1b, 8, 0, 0x16, 0x09})
					}
				case security:
					for _, a := range other.answer(m) {
						send(security, a)
					}
				}
			}
		}
	}()
	do(op(3, 3))
	time.Sleep(300 * time.Millisecond)
	do(op(3, 1), 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xbf, 0x3d)
	do(op(3, 0x6d), 1, 0)
	do(op(8, 1), 0x1f, 0, 0, 0, 0, 0, 0, 0)
	do(op(8, 5), 3, 2, 1, 0x38, 0xc1, 0xc4) // a made-up address
	do(op(8, 6), 0xa0, 0, 0xa0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 7, 0)
	do(op(8, 8), append([]byte{9, 2, 1, 6, 5, 9, 'I', 'g', 'o', 'r'}, make([]byte, 22)...)...)
	do(op(8, 0x0a), 1)
	time.Sleep(time.Until(until))
}

func reader(ctx context.Context, t *testing.T, h *Host, keys Keys) {
	to := Addr{0xc4, 0xc1, 0x38, 1, 2, 3}
	heard := make(chan Report, 100)
	if err := h.Listen(true, 100*time.Millisecond, 60*time.Millisecond, func(r Report) {
		if r.Addr == to {
			select {
			case heard <- r:
			default:
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	var r Report
	select {
	case r = <-heard:
	case <-ctx.Done():
		t.Fatal("not heard")
	}
	t.Logf("heard at %d dBm", r.Signal)
	began := time.Now()
	l, err := h.Connect(ctx, r.Addr, r.Kind)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("connected after", time.Since(began))
	g := l.GATT()
	if err := g.Agree(ctx); err != nil {
		t.Fatal(err)
	}
	all, err := g.Services(ctx)
	if err != nil || len(all) != 2 {
		t.Fatalf("%+v %v", all, err)
	}
	if b, err := g.Read(ctx, 3); err != nil || !bytes.Equal(b, long) {
		t.Fatalf("%q %v", b, err)
	}
	told := make(chan []byte, 3)
	g.Told(func(_ uint16, b []byte) { told <- b })
	if err := g.Write(ctx, 9, []byte{1, 0}, true); err != nil {
		t.Fatal(err)
	}
	if b := <-told; !bytes.Equal(b, []byte{0x16, 9}) {
		t.Fatal(b)
	}
	if b, err := g.Read(ctx, 8); err != nil || !bytes.Equal(b, []byte{0x15, 9}) || !l.Safe() { // it wants pairing first
		t.Fatal(b, err, l.Safe())
	}
	k, ok := keys.Get(to)
	t.Log("services, a long value, being told, pairing: all fine after", time.Since(began), "kept a key:", ok && len(k.Low) == 16)
	select {
	case <-heard:
	case <-time.After(300 * time.Millisecond):
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
}
