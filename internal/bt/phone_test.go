package bt

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// phone is the other side of a Speaker: it finds one, pairs, and plays.
type phone struct {
	h    *Host
	a    *Air
	c    *caller
	talk *pipe
	said chan []byte
	ctx  context.Context
}

func dialPhone(ctx context.Context, h *Host, to Addr) (*phone, error) {
	a, err := h.Play(Speaker{Name: "Phone"}, .5)
	if err != nil {
		return nil, err
	}
	p := &phone{h: h, a: a, ctx: ctx, said: make(chan []byte, 20)}
	a.mu.Lock()
	a.visible = true // it is allowed to pair, though nobody finds it
	a.mu.Unlock()
	if _, err := h.do(op(1, 5), slices.Concat(to.back(), []byte{0x18, 0xcc, 1, 0, 0, 0, 1})); err != nil {
		return nil, err
	}
	until := func(what string, f func() bool) error {
		for !f() {
			select {
			case <-ctx.Done():
				return errors.New("no " + what)
			case <-time.After(10 * time.Millisecond):
			}
		}
		return nil
	}
	if err := until("connection", func() bool { a.mu.Lock(); defer a.mu.Unlock(); p.c = a.on[to]; return p.c != nil }); err != nil {
		return nil, err
	}
	at := []byte{byte(p.c.l.at), byte(p.c.l.at >> 8)}
	if _, err := h.do(op(1, 0x11), at); err != nil {
		return nil, err
	}
	if err := until("pairing", func() bool { k, _ := h.keys.Get(to); return len(k.Classic) == 16 }); err != nil {
		return nil, err
	}
	time.Sleep(200 * time.Millisecond)
	if _, err := h.do(op(1, 0x13), append(at, 1)); err != nil {
		return nil, err
	}
	return p, until("secret line", p.c.l.Safe)
}

func (p *phone) hears(b []byte) { p.said <- slices.Clone(b) }

func (p *phone) answer() []byte {
	select {
	case b := <-p.said:
		return b
	case <-p.ctx.Done():
		return nil
	}
}

// does says something about the sound, and wants a yes.
func (p *phone) does(code byte, b ...byte) ([]byte, error) {
	p.talk.say(append([]byte{0x30, code}, b...))
	for {
		r := p.answer()
		if len(r) >= 2 && r[1] == 0x0d && r[0]&3 == 0 { // how late it is heard
			p.talk.say([]byte{r[0] | 2, 0x0d})
			continue
		}
		if len(r) < 2 || r[0] != 0x32 || r[1] != code {
			return nil, errors.New("the speaker says no")
		}
		return r[2:], nil
	}
}

// plays opens the stream and sends frames at the pace they are for.
func (p *phone) plays(frames [][]byte, hz int, each time.Duration, whole time.Duration) error {
	ask, err := p.c.w.dial(p.ctx, askServices, func(q *pipe) { q.hear = p.hears })
	if err != nil {
		return err
	}
	ask.say([]byte{6, 0, 1, 0, 0x0f, 0x35, 3, 0x19, 0x11, 0x0b, 2, 0, 0x35, 5, 0x0a, 0, 0, 0xff, 0xff, 0})
	if b := p.answer(); len(b) < 20 || b[0] != 7 || !bytes.Contains(b, []byte{0x19, 0x11, 0x0b}) || !bytes.Contains(b, []byte{0x09, 0, 0x19}) {
		return errors.New("not a speaker")
	}
	p.c.w.signal(6, 99, ask.theirs, ask.mine)
	if p.talk, err = p.c.w.dial(p.ctx, carrySound, func(q *pipe) { q.hear = p.hears }); err != nil {
		return err
	}
	b, err := p.does(1)
	if err != nil {
		return err
	}
	if len(b) != 2 || b[1] != 8 {
		return errors.New("no stream")
	}
	seid := b[0] & 0xfc
	if _, err = p.does(0x0c, seid); err != nil {
		return err
	}
	rate := map[int]byte{44100: 0x20, 48000: 0x10}[hz]
	if _, err = p.does(3, seid, 5<<2, 1, 0, 7, 6, 0, 0, rate|1, 0x15, 2, 53, 8, 0); err != nil {
		return err
	}
	if _, err = p.does(6, seid); err != nil {
		return err
	}
	media, err := p.c.w.dial(p.ctx, carrySound, func(*pipe) {})
	if err != nil {
		return err
	}
	if _, err = p.does(7, seid); err != nil {
		return err
	}
	began := time.Now()
	per := min(15, (media.size-13)/len(frames[0]))
	for i, n := 0, 0; time.Since(began) < whole; i++ {
		b := append([]byte{0x80, 0x60, byte(i >> 8), byte(i), 0, 0, 0, 0, 0, 0, 0, 1}, byte(per))
		for range per {
			b = append(b, frames[n%len(frames)]...)
			n++
		}
		if err := p.c.l.send(media.theirs, b); err != nil {
			return err
		}
		if d := time.Until(began.Add(time.Duration(n) * each)); d > 60*time.Millisecond {
			time.Sleep(d - 60*time.Millisecond)
		}
	}
	return nil
}

func song(t *testing.T) (frames [][]byte) {
	b, err := os.ReadFile("testdata/a.sbc")
	if err != nil {
		t.Skip(err)
	}
	for len(b) > 0 {
		var d SBC
		_, n, _, err := d.Next(b)
		if err != nil {
			t.Fatal(err)
		}
		frames, b = append(frames, b[:n]), b[n:]
	}
	return frames
}

// ether is the air between two radios that are not there.
type ether struct {
	mu   sync.Mutex
	side [2]*half
	cap  bool
}

type half struct {
	e    *ether
	me   int
	addr Addr
	in   *io.PipeReader
	out  *io.PipeWriter
	says chan []byte
	scan byte
}

func newEther() (*half, *half) {
	e := &ether{}
	for i := range e.side {
		r, w := io.Pipe()
		h := &half{e: e, me: i, addr: Addr{2, 0, 0, 0, 0, byte(i + 1)}, in: r, out: w, says: make(chan []byte, 1000)}
		go func() {
			for b := range h.says {
				if _, err := w.Write(b); err != nil {
					return
				}
			}
		}()
		e.side[i] = h
	}
	return e.side[0], e.side[1]
}

func (h *half) Read(b []byte) (int, error) { return h.in.Read(b) }
func (h *half) Close() error               { return h.out.Close() }
func (h *half) event(code byte, b ...[]byte) {
	m := slices.Concat(b...)
	h.says <- append([]byte{4, code, byte(len(m))}, m...)
}

func (h *half) Write(b []byte) (int, error) {
	h.e.mu.Lock()
	defer h.e.mu.Unlock()
	o := h.e.side[1-h.me]
	at := []byte{0x40, 0}
	if b[0] == data {
		m := slices.Clone(b)
		if m[2]>>4&3 != 2 && m[2]>>4&3 != 1 {
			panic("a wrong mark")
		}
		h.event(0x13, []byte{1, 0x40, 0, 1, 0})
		o.says <- m
		return len(b), nil
	}
	c := binary.LittleEndian.Uint16(b[1:])
	body := b[4:]
	done := func(r ...byte) { h.event(0x0e, []byte{1, b[1], b[2], 0}, r) }
	begun := func() { h.event(0x0f, []byte{0, 1, b[1], b[2]}) }
	switch c {
	case op(4, 1):
		done(6, 0, 0, 6, 0, 0, 0, 0)
	case op(4, 9):
		done(h.addr.back()...)
	case op(4, 3):
		done(0, 0, 0, 0, 0x40, 0, 0, 0)
	case op(4, 5):
		done(0xfd, 3, 0, 8, 0, 0, 0)
	case op(8, 2):
		done(27, 0, 4)
	case op(3, 0x1a):
		h.scan = body[0]
		done()
	case op(1, 5):
		begun()
		if o.scan&2 == 0 {
			h.event(0x03, []byte{4, 0, 0}, body[:6], []byte{1, 0})
			break
		}
		o.event(0x04, h.addr.back(), []byte{0, 0, 0, 1})
	case op(1, 9):
		begun()
		h.event(0x03, []byte{0}, at, o.addr.back(), []byte{1, 0})
		o.event(0x03, []byte{0}, at, h.addr.back(), []byte{1, 0})
	case op(1, 0x0a):
		begun()
		o.event(0x03, []byte{0x0d}, at, h.addr.back(), []byte{1, 0})
	case op(1, 0x19):
		begun()
		h.event(0x07, []byte{0}, o.addr.back(), []byte("Somebody's phone\x00"), make([]byte, 100))
	case op(1, 0x11):
		begun()
		h.event(0x17, o.addr.back())
	case op(1, 0x0b), op(1, 0x0c):
		done(body[:6]...)
		if c == op(1, 0x0c) {
			h.event(0x31, o.addr.back())
			break
		}
		h.event(0x06, []byte{0}, at)
	case op(1, 0x2b):
		done(body[:6]...)
		if h.e.cap {
			h.event(0x33, o.addr.back(), []byte{1, 2, 3, 0})
			break
		}
		h.e.cap = true
		o.event(0x31, h.addr.back())
	case op(1, 0x34):
		done(body[:6]...)
		o.event(0x06, []byte{0x18}, at)
	case op(1, 0x2c):
		done(body[:6]...)
		k := bytes.Repeat([]byte{7}, 16)
		h.event(0x18, o.addr.back(), k, []byte{4})
		o.event(0x18, h.addr.back(), k, []byte{4})
	case op(1, 0x13):
		begun()
		h.event(0x08, []byte{0}, at, []byte{1})
		o.event(0x08, []byte{0}, at, []byte{1})
	case op(1, 6):
		begun()
		h.event(0x05, []byte{0}, at, []byte{0x16})
		o.event(0x05, []byte{0}, at, []byte{0x13})
	default:
		done()
	}
	return len(b), nil
}

// shows is a Speaker that writes down what happens to it.
type shows struct {
	mu         sync.Mutex
	from       string
	n, hz      int
	loudest    int16
	ended      int
	level      float64
	longest    time.Duration
	last       time.Time
	begin, end chan struct{}
}

func (s *shows) speaker() Speaker {
	s.begin, s.end = make(chan struct{}, 9), make(chan struct{}, 9)
	return Speaker{Name: "Kitchen", Late: 150 * time.Millisecond,
		Begin: func(from string) { s.mu.Lock(); s.from = from; s.mu.Unlock(); s.begin <- struct{}{} },
		Sound: func(pcm []int16, hz int) {
			s.mu.Lock()
			defer s.mu.Unlock()
			if !s.last.IsZero() {
				s.longest = max(s.longest, time.Since(s.last))
			}
			s.last = time.Now()
			s.n += len(pcm) / 2
			s.hz, s.loudest = hz, max(s.loudest, slices.Max(pcm))
		},
		End:   func() { s.end <- struct{}{} },
		Level: func(v float64) { s.mu.Lock(); s.level = v; s.mu.Unlock() }}
}

func quietly() *slog.Logger { return slog.New(slog.DiscardHandler) }

func TestPhonePlays(t *testing.T) {
	ctx, stop := context.WithTimeout(t.Context(), 20*time.Second)
	defer stop()
	x, y := newEther()
	keys := &Memory{}
	h, err := Open(x, Addr{}, keys, quietly())
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	o, err := Open(y, Addr{}, nil, quietly())
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	var s shows
	a, err := h.Play(s.speaker(), .5)
	if err != nil {
		t.Fatal(err)
	}
	if x.scan != 0 {
		t.Fatal("it lets somebody in that nobody asked for")
	}
	if err := a.Visible(true); err != nil || x.scan != 3 {
		t.Fatal(err, x.scan)
	}
	p, err := dialPhone(ctx, o, h.Addr)
	if err != nil {
		t.Fatal(err)
	}
	if a.Shows() {
		t.Error("it still shows itself after a phone was let in")
	}
	if err := p.plays(song(t), 44100, 128*time.Second/44100, 600*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	<-s.begin
	s.mu.Lock()
	if s.from != "Somebody's phone" || s.hz != 44100 || s.n < 20000 || s.loudest < 10000 {
		t.Errorf("%q %d Hz, %d samples, up to %d", s.from, s.hz, s.n, s.loudest)
	}
	s.mu.Unlock()
	if f := a.Phones(); len(f) != 1 || f[0].Name != "Somebody's phone" || !f[0].Here {
		t.Errorf("%+v", f)
	}
	// the volume, both ways
	if err := p.c.w.l.Why(); err != nil {
		t.Fatal(err)
	}
	if _, err := p.c.w.dial(ctx, pressButtons, p.c.presses); err != nil {
		t.Fatal(err)
	}
	p.c.vendor(0, 0x50, []byte{0x7f})
	p.c.vendor(3, 0x31, []byte{0x0d, 0, 0, 0, 0})
	for {
		s.mu.Lock()
		v := s.level
		s.mu.Unlock()
		if v == 1 {
			break
		}
		if ctx.Err() != nil {
			t.Fatal("the phone's volume does not arrive")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !a.Press(Pause) {
		t.Error("the phone cannot be paused")
	}
	if _, err := p.does(9, stream<<2); err != nil {
		t.Fatal(err)
	}
	<-s.end
	a.Forget(o.Addr)
	if len(a.Phones()) != 0 || x.scan != 0 {
		t.Error("a forgotten phone still gets in", x.scan)
	}
}

// A phone nobody asked for stays outside.
func TestStranger(t *testing.T) {
	ctx, stop := context.WithTimeout(t.Context(), time.Second)
	defer stop()
	x, y := newEther()
	keys := &Memory{}
	keys.Put(Addr{9}, Key{Classic: make([]byte, 16)}) // so that the door is open for somebody else
	h, _ := Open(x, Addr{}, keys, quietly())
	defer h.Close()
	o, _ := Open(y, Addr{}, nil, quietly())
	defer o.Close()
	if _, err := h.Play((&shows{}).speaker(), .5); err != nil {
		t.Fatal(err)
	}
	if _, err := dialPhone(ctx, o, h.Addr); err == nil {
		t.Fatal("it got in")
	}
}

// Real radios: BT_ROLE=speaker or phone on two devices, BT_LINE the driver's file, BT_TO the speaker's address.
func TestRadios(t *testing.T) {
	role := os.Getenv("BT_ROLE")
	if role == "" {
		t.Skip("for real devices")
	}
	line, err := lineFor(os.Getenv("BT_LINE"))
	if err != nil {
		t.Fatal(err)
	}
	if role == "thermometer" {
		thermometer(t, line, time.Now().Add(25*time.Second))
		return
	}
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
	own, _ := ParseAddr(strings.Trim(os.Getenv("BT_OWN"), " \n\x00"))
	keys := &Memory{}
	h, err := Open(line, own, keys, log)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	t.Log("on", h.Classic)
	ctx, stop := context.WithTimeout(t.Context(), 50*time.Second)
	defer stop()
	if role == "reader" {
		reader(ctx, t, h, keys)
		return
	}
	if role == "speaker" {
		var s shows
		a, err := h.Play(s.speaker(), .5)
		if err != nil {
			t.Fatal(err)
		}
		if err := a.Visible(true); err != nil {
			t.Fatal(err)
		}
		select {
		case <-s.begin:
		case <-ctx.Done():
			t.Fatal("nobody came")
		}
		began := time.Now()
		select {
		case <-s.end:
		case <-ctx.Done():
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		t.Logf("from %q: %.1f s of sound in %.1f s, %d Hz, loudest %d, longest wait %v", s.from, float64(s.n)/float64(s.hz), time.Since(began).Seconds(), s.hz, s.loudest, s.longest)
		return
	}
	to, err := ParseAddr(os.Getenv("BT_TO"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := dialPhone(ctx, h, to)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.plays(song(t), 44100, 128*time.Second/44100, 15*time.Second); err != nil {
		t.Fatal(err)
	}
	_ = p.c.l.Close()
}
