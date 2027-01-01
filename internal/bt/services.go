package bt

import (
	"bytes"
	"encoding/binary"
	"slices"
)

// Before a phone plays, it asks what this device can do: a small list of services, each with a few facts.

type fact struct {
	id    uint16
	value []byte
}

// The kinds of value.
func u16(v uint16) []byte { return []byte{0x09, byte(v >> 8), byte(v)} }
func u32(v uint32) []byte { return binary.BigEndian.AppendUint32([]byte{0x0a}, v) }
func id16(v uint16) []byte {
	return []byte{0x19, byte(v >> 8), byte(v)}
}
func text(s string) []byte { return append([]byte{0x25, byte(len(s))}, s...) }
func list(parts ...[]byte) []byte {
	b := slices.Concat(parts...)
	if len(b) < 256 {
		return append([]byte{0x35, byte(len(b))}, b...)
	}
	return append([]byte{0x36, byte(len(b) >> 8), byte(len(b))}, b...)
}

func service(handle uint32, name string, kinds []uint16, over uint16, carries, version, profile, profileVersion, can uint16) []fact {
	var k [][]byte
	for _, v := range kinds {
		k = append(k, id16(v))
	}
	return []fact{
		{0x0000, u32(handle)},
		{0x0001, list(k...)},
		{0x0004, list(list(id16(0x0100), u16(over)), list(id16(carries), u16(version)))},
		{0x0005, list(id16(0x1002))},
		{0x0009, list(list(id16(profile), u16(profileVersion)))},
		{0x0100, text(name)},
		{0x0311, u16(can)},
	}
}

var services = [][]fact{
	service(0x10001, "Music", []uint16{0x110b}, carrySound, 0x0019, 0x0103, 0x110d, 0x0103, 2),
	service(0x10002, "Buttons", []uint16{0x110e, 0x110f}, pressButtons, 0x0017, 0x0104, 0x110e, 0x0106, 1),
	service(0x10003, "Volume", []uint16{0x110c}, pressButtons, 0x0017, 0x0104, 0x110e, 0x0106, 2),
}

// answerServices answers one question. rest is what did not fit into the last answer.
func answerServices(b []byte, size int, rest *[]byte) []byte {
	if len(b) < 5 {
		return nil
	}
	id := b[1:3]
	reply := func(code byte, body []byte) []byte {
		out := append([]byte{code}, id...)
		return append(binary.BigEndian.AppendUint16(out, uint16(len(body))), body...)
	}
	fail := func(why uint16) []byte { return reply(1, binary.BigEndian.AppendUint16(nil, why)) }
	q := b[5:]
	// part gives as much as fits, and says how to ask for the rest.
	part := func(code byte, whole []byte, most int, again []byte, keep func(n int) []byte) []byte {
		if len(again) > 1 {
			whole = *rest
		}
		n := min(len(whole), most, size-20)
		*rest = slices.Clone(whole[n:])
		body := append(keep(n), whole[:n]...)
		if len(*rest) > 0 {
			return reply(code, append(body, 2, 0, 1))
		}
		return reply(code, append(body, 0))
	}
	length := func(n int) []byte { return binary.BigEndian.AppendUint16(nil, uint16(n)) }
	switch b[0] {
	case 2: // which services are there
		want, q := ids(q)
		if len(q) < 3 {
			return fail(3)
		}
		var out []byte
		n := uint16(0)
		for _, s := range services {
			if fits(s, want) {
				out = append(out, s[0].value[1:]...)
				n++
			}
		}
		body := binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16(nil, n), n)
		return reply(3, append(append(body, out...), 0))
	case 4: // all about one
		if len(q) < 7 {
			return fail(3)
		}
		handle, most := q[:4], int(binary.BigEndian.Uint16(q[4:]))
		want, again := spans(q[6:])
		for _, s := range services {
			if bytes.Equal(s[0].value[1:], handle) {
				return part(5, about(s, want), most, again, length)
			}
		}
		return fail(2)
	case 6: // both at once
		want, q := ids(q)
		if len(q) < 3 {
			return fail(3)
		}
		most := int(binary.BigEndian.Uint16(q))
		which, again := spans(q[2:])
		var all [][]byte
		for _, s := range services {
			if fits(s, want) {
				all = append(all, about(s, which))
			}
		}
		return part(7, list(all...), most, again, length)
	}
	return fail(3)
}

func about(s []fact, want [][2]uint16) []byte {
	var out [][]byte
	for _, f := range s {
		if slices.ContainsFunc(want, func(w [2]uint16) bool { return f.id >= w[0] && f.id <= w[1] }) {
			out = append(out, u16(f.id), f.value)
		}
	}
	return list(out...)
}

// fits says whether all that is wanted is somewhere in a service.
func fits(s []fact, want []uint16) bool {
	for _, w := range want {
		if !slices.ContainsFunc(s, func(f fact) bool { return bytes.Contains(f.value, id16(w)) }) {
			return false
		}
	}
	return len(want) > 0
}

// inside opens a list.
func inside(b []byte) (in, after []byte) {
	switch {
	case len(b) >= 2 && b[0] == 0x35 && len(b) >= 2+int(b[1]):
		return b[2 : 2+int(b[1])], b[2+int(b[1]):]
	case len(b) >= 3 && b[0] == 0x36 && len(b) >= 3+int(binary.BigEndian.Uint16(b[1:])):
		n := 3 + int(binary.BigEndian.Uint16(b[1:]))
		return b[3:n], b[n:]
	}
	return nil, nil
}

func ids(b []byte) (out []uint16, after []byte) {
	in, after := inside(b)
	for len(in) > 0 {
		switch {
		case in[0] == 0x19 && len(in) >= 3:
			out, in = append(out, binary.BigEndian.Uint16(in[1:])), in[3:]
		case in[0] == 0x1a && len(in) >= 5:
			out, in = append(out, binary.BigEndian.Uint16(in[3:])), in[5:]
		case in[0] == 0x1c && len(in) >= 17:
			v := binary.BigEndian.Uint16(in[3:])
			if !bytes.Equal(in[5:17], []byte{0, 0, 0x10, 0, 0x80, 0, 0, 0x80, 0x5f, 0x9b, 0x34, 0xfb}) {
				v = 0xffff // somebody's own: not here
			}
			out, in = append(out, v), in[17:]
		default:
			return out, after
		}
	}
	return out, after
}

func spans(b []byte) (out [][2]uint16, after []byte) {
	in, after := inside(b)
	for len(in) > 0 {
		switch {
		case in[0] == 0x09 && len(in) >= 3:
			v := binary.BigEndian.Uint16(in[1:])
			out, in = append(out, [2]uint16{v, v}), in[3:]
		case in[0] == 0x0a && len(in) >= 5:
			out, in = append(out, [2]uint16{binary.BigEndian.Uint16(in[1:]), binary.BigEndian.Uint16(in[3:])}), in[5:]
		default:
			return out, after
		}
	}
	return out, after
}
