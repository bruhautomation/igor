package bt

import (
	"crypto/ecdh"
	"crypto/rand"
	"slices"
)

// partner is the other side of a pairing.
type partner struct {
	own        Addr // the address of who asks
	kind       byte // of that address
	me         Addr
	newer      bool
	preq, pres []byte
	mine       []byte
	key        []byte
	priv       *ecdh.PrivateKey
	pub, their []byte
	mac        []byte
	first      []byte // the key of the older kind for the first encryption
}

func (p *partner) answer(b []byte) [][]byte {
	none := make([]byte, 16)
	send := func(kind byte, b []byte) []byte { return append([]byte{kind}, turned(b)...) }
	mine := byte(1)
	if p.me == (Addr{}) || p.me == there {
		p.me, p.kind, mine = there, 1, 0
	}
	a, z := append([]byte{p.kind}, p.own[:]...), append([]byte{mine}, p.me[:]...)
	switch b[0] {
	case 1:
		p.preq, p.mine = b, make([]byte, 16)
		_, _ = rand.Read(p.mine)
		p.pres = []byte{2, 3, 0, 1, 16, 0, 1}
		if p.newer {
			p.pres[3], p.pres[6] = 9, 2
		}
		return [][]byte{p.pres}
	case 0x0c:
		p.priv, _ = ecdh.P256().GenerateKey(rand.Reader)
		p.pub = p.priv.PublicKey().Bytes()[1:]
		p.their = slices.Concat(turned(b[1:33]), turned(b[33:65]))
		return [][]byte{slices.Concat([]byte{0x0c}, turned(p.pub[:32]), turned(p.pub[32:])), send(3, f4(p.pub[:32], p.their[:32], p.mine, 0))}
	case 3:
		return [][]byte{send(3, c1(none, p.mine, turned(p.preq), turned(p.pres), p.kind, p.own, mine, p.me))}
	case 4:
		if p.newer {
			k, err := ecdh.P256().NewPublicKey(append([]byte{4}, p.their...))
			if err != nil {
				panic(err)
			}
			w, _ := p.priv.ECDH(k)
			var ltk []byte
			p.mac, ltk = f5(w, turned(b[1:]), p.mine, a, z)
			p.key, p.their = turned(ltk), turned(b[1:])
		}
		if !p.newer {
			p.first = s1(none, p.mine, turned(b[1:]))
		}
		return [][]byte{send(4, p.mine)}
	case 0x0d:
		if !slices.Equal(turned(b[1:]), f6(p.mac, p.their, p.mine, none, []byte{p.preq[3], p.preq[2], p.preq[1]}, a, z)) {
			return [][]byte{{5, 0x0b}}
		}
		return [][]byte{send(0x0d, f6(p.mac, p.mine, p.their, none, []byte{p.pres[3], p.pres[2], p.pres[1]}, z, a))}
	}
	return nil
}

func (p *partner) gives() [][]byte {
	if p.newer {
		return [][]byte{append([]byte{8}, make([]byte, 16)...), append([]byte{9}, make([]byte, 7)...)}
	}
	p.key = make([]byte, 16)
	_, _ = rand.Read(p.key)
	return [][]byte{append([]byte{6}, p.key...), {7, 0x34, 0x12, 1, 2, 3, 4, 5, 6, 7, 8}}
}

// short is the key for the first encryption, the way the radio wants it.
func (p *partner) short() []byte {
	if p.newer {
		return p.key
	}
	return turned(p.first)
}
