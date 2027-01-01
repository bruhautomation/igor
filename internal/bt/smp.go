package bt

import (
	"context"
	"crypto/aes"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"
)

// Pairing with Low Energy devices. This side has neither keys nor a display for a number, as the devices that
// are paired this way do not either: whoever listens in at that very moment could learn the key.

const security = 6 // its channel

type pairing struct {
	l   *Link
	one sync.Mutex
	in  chan []byte
}

func newPairing(l *Link) *pairing {
	p := &pairing{l: l, in: make(chan []byte, 12)}
	l.hear(security, func(b []byte) {
		if len(b) == 0 {
			return
		}
		if b[0] == 0x0b { // it would like to be safe
			go func() {
				ctx, stop := context.WithTimeout(context.Background(), 30*time.Second)
				defer stop()
				if err := l.Pair(ctx); err != nil {
					l.host.log.Info("Bluetooth pairing did not work", "with", l.Addr, "err", err)
				}
			}()
			return
		}
		select {
		case p.in <- b:
		default:
		}
	})
	return p
}

func turned(b []byte) []byte {
	b = slices.Clone(b)
	slices.Reverse(b)
	return b
}

func block(key, b []byte) []byte {
	c, err := aes.NewCipher(key)
	if err != nil {
		panic(err) // a key of another length: a mistake in this file
	}
	out := make([]byte, 16)
	c.Encrypt(out, b)
	return out
}

func mixed(a, b []byte) []byte {
	out := make([]byte, len(a))
	subtle.XORBytes(out, a, b)
	return out
}

// cmac is AES-CMAC, RFC 4493.
func cmac(key, m []byte) []byte {
	double := func(b []byte) []byte {
		out := make([]byte, 16)
		over := byte(0)
		for i := 15; i >= 0; i-- {
			out[i] = b[i]<<1 | over
			over = b[i] >> 7
		}
		out[15] ^= over * 0x87
		return out
	}
	k1 := double(block(key, make([]byte, 16)))
	n := (len(m) + 15) / 16
	last := make([]byte, 16)
	if n == 0 {
		n = 1
	}
	if rest := m[(n-1)*16:]; len(rest) == 16 {
		last = mixed(rest, k1)
	} else {
		copy(last, rest)
		last[len(rest)] = 0x80
		last = mixed(last, double(k1))
	}
	x := make([]byte, 16)
	for i := range n - 1 {
		x = block(key, mixed(x, m[i*16:i*16+16]))
	}
	return block(key, mixed(x, last))
}

// The standard's own functions, with its names. All take the highest byte first.
func c1(k, r, preq, pres []byte, iat byte, ia Addr, rat byte, ra Addr) []byte {
	p1 := slices.Concat(pres, preq, []byte{rat, iat})
	p2 := slices.Concat(make([]byte, 4), ia[:], ra[:])
	return block(k, mixed(block(k, mixed(r, p1)), p2))
}

func s1(k, r1, r2 []byte) []byte { return block(k, slices.Concat(r1[8:], r2[8:])) }

func f4(u, v, x []byte, z byte) []byte { return cmac(x, slices.Concat(u, v, []byte{z})) }

func f5(w, n1, n2, a1, a2 []byte) (mac, ltk []byte) {
	t := cmac([]byte{0x6c, 0x88, 0x83, 0x91, 0xaa, 0xf5, 0xa5, 0x38, 0x60, 0x37, 0x0b, 0xdb, 0x5a, 0x60, 0x83, 0xbe}, w)
	part := func(n byte) []byte {
		return cmac(t, slices.Concat([]byte{n}, []byte("btle"), n1, n2, a1, a2, []byte{1, 0}))
	}
	return part(0), part(1)
}

func f6(w, n1, n2, r, io, a1, a2 []byte) []byte { return cmac(w, slices.Concat(n1, n2, r, io, a1, a2)) }

// Pair makes the connection secret: with the key both have, or by pairing.
func (l *Link) Pair(ctx context.Context) error {
	if !l.low {
		return errors.New("bluetooth: not this way")
	}
	p := l.pairs
	p.one.Lock()
	defer p.one.Unlock()
	if l.Safe() {
		return nil
	}
	if k, ok := l.host.keys.Get(l.Addr); ok && len(k.Low) == 16 {
		err := l.encrypt(ctx, k)
		if err == nil || !errors.Is(err, Fault(0x06)) {
			return err
		}
		l.host.keys.Drop(l.Addr) // it has forgotten us
	}
	return p.pair(ctx)
}

// encrypt has the radio use a key.
func (l *Link) encrypt(ctx context.Context, k Key) error {
	wait := make(chan error, 1)
	l.mu.Lock()
	l.safely = wait
	l.mu.Unlock()
	b := binary.LittleEndian.AppendUint16(nil, l.at)
	salt := k.Salt
	if len(salt) != 8 {
		salt = make([]byte, 8)
	}
	b = binary.LittleEndian.AppendUint16(append(b, salt...), k.Mark)
	if _, err := l.host.do(op(8, 0x19), append(b, k.Low...)); err != nil {
		return err
	}
	select {
	case err := <-wait:
		return err
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(10 * time.Second):
		return errors.New("bluetooth: the connection does not become secret")
	}
}

func (p *pairing) next(ctx context.Context, kind byte, n int) ([]byte, error) {
	late := time.NewTimer(30 * time.Second)
	defer late.Stop()
	select {
	case b := <-p.in:
		if b[0] == 0x05 {
			why := byte(0)
			if len(b) > 1 {
				why = b[1]
			}
			return nil, refused(why)
		}
		if b[0] != kind || len(b) != n+1 {
			_ = p.l.send(security, []byte{0x05, 0x08})
			return nil, fmt.Errorf("bluetooth: pairing: %#02x came instead of %#02x", b[0], kind)
		}
		return b[1:], nil
	case <-p.l.done:
		return nil, p.l.Why()
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-late.C:
		return nil, errors.New("bluetooth: pairing: the device does not answer")
	}
}

func refused(why byte) error {
	switch why {
	case 0x01, 0x03:
		return errors.New("bluetooth: this device wants a number typed for pairing, which cannot be done here")
	case 0x05:
		return errors.New("bluetooth: this device does not pair")
	case 0x09:
		return errors.New("bluetooth: this device wants to be left alone after so many tries: wait a little")
	}
	return fmt.Errorf("bluetooth: pairing: the device refuses (%#02x)", why)
}

func (p *pairing) pair(ctx context.Context) error {
	for len(p.in) > 0 {
		<-p.in
	}
	l := p.l
	const wants = 1 | 8 // to be remembered, and the newer way if it can
	preq := []byte{0x01, 3, 0, wants, 16, 0, 3}
	if err := l.send(security, preq); err != nil {
		return err
	}
	b, err := p.next(ctx, 0x02, 6)
	if err != nil {
		return err
	}
	pres := append([]byte{0x02}, b...)
	if size := pres[4]; size < 7 || size > 16 {
		_ = l.send(security, []byte{0x05, 0x06})
		return errors.New("bluetooth: pairing: the device's keys are too short")
	}
	if pres[6]&^preq[6] != 0 || pres[5]&^preq[5] != 0 {
		_ = l.send(security, []byte{0x05, 0x0a})
		return errors.New("bluetooth: pairing: the device answers what was not asked")
	}
	var k Key
	if newer := pres[3]&8 != 0; newer {
		k, err = p.modern(ctx, preq, pres)
	} else {
		k, err = p.legacy(ctx, preq, pres)
	}
	if err != nil {
		return err
	}
	if pres[3]&1 != 0 && len(k.Low) == 16 {
		l.host.keys.Put(l.Addr, k)
	}
	return nil
}

func (p *pairing) legacy(ctx context.Context, preq, pres []byte) (k Key, err error) {
	l, none := p.l, make([]byte, 16)
	mine := make([]byte, 16)
	_, _ = rand.Read(mine)
	own := l.host.keys.Own()
	sum := func(r []byte) []byte { return c1(none, r, turned(preq), turned(pres), 1, own, l.Kind&1, l.Addr) }
	if err = l.send(security, append([]byte{0x03}, turned(sum(mine))...)); err != nil {
		return k, err
	}
	promise, err := p.next(ctx, 0x03, 16)
	if err != nil {
		return k, err
	}
	if err = l.send(security, append([]byte{0x04}, turned(mine)...)); err != nil {
		return k, err
	}
	theirs, err := p.next(ctx, 0x04, 16)
	if err != nil {
		return k, err
	}
	if subtle.ConstantTimeCompare(turned(sum(turned(theirs))), promise) != 1 {
		_ = l.send(security, []byte{0x05, 0x04})
		return k, errors.New("bluetooth: pairing: the device's word does not hold")
	}
	first := turned(s1(none, turned(theirs), mine))
	clear(first[pres[4]:])
	if err = l.encrypt(ctx, Key{Low: first}); err != nil {
		return k, err
	}
	if err = p.gather(ctx, pres[6], &k); err != nil {
		return k, err
	}
	return k, nil
}

func (p *pairing) modern(ctx context.Context, preq, pres []byte) (k Key, err error) {
	l := p.l
	mine, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return k, err
	}
	pub := mine.PublicKey().Bytes()[1:]
	if err = l.send(security, slices.Concat([]byte{0x0c}, turned(pub[:32]), turned(pub[32:]))); err != nil {
		return k, err
	}
	b, err := p.next(ctx, 0x0c, 64)
	if err != nil {
		return k, err
	}
	their := slices.Concat([]byte{4}, turned(b[:32]), turned(b[32:]))
	other, err := ecdh.P256().NewPublicKey(their)
	if err != nil || slices.Equal(their[1:33], pub[:32]) {
		_ = l.send(security, []byte{0x05, 0x0b})
		return k, errors.New("bluetooth: pairing: the device's key is none")
	}
	shared, err := mine.ECDH(other)
	if err != nil {
		return k, err
	}
	promise, err := p.next(ctx, 0x03, 16)
	if err != nil {
		return k, err
	}
	na := make([]byte, 16)
	_, _ = rand.Read(na)
	if err = l.send(security, append([]byte{0x04}, turned(na)...)); err != nil {
		return k, err
	}
	if b, err = p.next(ctx, 0x04, 16); err != nil {
		return k, err
	}
	nb := turned(b)
	if subtle.ConstantTimeCompare(turned(f4(their[1:33], pub[:32], nb, 0)), promise) != 1 {
		_ = l.send(security, []byte{0x05, 0x04})
		return k, errors.New("bluetooth: pairing: the device's word does not hold")
	}
	own := l.host.keys.Own()
	a, z := append([]byte{1}, own[:]...), append([]byte{l.Kind & 1}, l.Addr[:]...)
	mac, ltk := f5(shared, na, nb, a, z)
	none := make([]byte, 16)
	if err = l.send(security, append([]byte{0x0d}, turned(f6(mac, na, nb, none, []byte{preq[3], preq[2], preq[1]}, a, z))...)); err != nil {
		return k, err
	}
	if b, err = p.next(ctx, 0x0d, 16); err != nil {
		return k, err
	}
	if subtle.ConstantTimeCompare(turned(f6(mac, nb, na, none, []byte{pres[3], pres[2], pres[1]}, z, a)), b) != 1 {
		_ = l.send(security, []byte{0x05, 0x0b})
		return k, errors.New("bluetooth: pairing: the two do not have the same key")
	}
	k.Low = turned(ltk)
	clear(k.Low[pres[4]:])
	if err = l.encrypt(ctx, k); err != nil {
		return k, err
	}
	var rest Key
	return k, p.gather(ctx, pres[6]&^1, &rest)
}

// gather takes the keys the device gives once the connection is secret.
func (p *pairing) gather(ctx context.Context, which byte, k *Key) error {
	if which&1 != 0 {
		b, err := p.next(ctx, 0x06, 16)
		if err != nil {
			return err
		}
		k.Low = b
		if b, err = p.next(ctx, 0x07, 10); err != nil {
			return err
		}
		k.Mark, k.Salt = binary.LittleEndian.Uint16(b), b[2:]
	}
	if which&2 != 0 { // who it is behind changing addresses: not used here
		if _, err := p.next(ctx, 0x08, 16); err != nil {
			return err
		}
		if _, err := p.next(ctx, 0x09, 7); err != nil {
			return err
		}
	}
	return nil
}
