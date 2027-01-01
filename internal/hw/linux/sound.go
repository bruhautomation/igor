package linux

import (
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/bruhautomation/igor/internal/hw"
)

// The kernel's own sound interface, without a library, read and written by the clock.
// It asks the driver how much is waiting rather than relying on its interrupts, because phone chips'
// drivers have one long buffer and wake their reader late.

type pcm struct {
	f     *os.File
	size  int // the driver's buffer, in frames
	frame int // bytes in one

	constant bool // it does not stop when it runs dry
}

// The kernel's structures have numbers as wide as the processor's.
const (
	word         = int(unsafe.Sizeof(uintptr(0)))
	hwParamsSize = 600 + word
	swParamsSize = 72 + 8*word
	elemSize     = 200 + 128*word
)

func putWord(b []byte, v uint64) {
	if word == 8 {
		binary.LittleEndian.PutUint64(b, v)
	} else {
		binary.LittleEndian.PutUint32(b, uint32(v))
	}
}

func ctl(f *os.File, req uintptr, arg unsafe.Pointer) error {
	for {
		_, _, no := unix.Syscall(unix.SYS_IOCTL, f.Fd(), req, uintptr(arg))
		if no == unix.EINTR {
			continue
		}
		if no != 0 {
			return no
		}
		return nil
	}
}

func openPCM(path string, w Wire) (*pcm, error) {
	fd, err := unix.Open(path, unix.O_RDWR|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", path, err)
	}
	p := &pcm{f: os.NewFile(uintptr(fd), path), frame: w.Format.bytes() * w.Channels}
	// struct snd_pcm_hw_params: flags, 3+5 masks of 32 bytes, 12+9 intervals of 12 bytes, then results.
	h := make([]byte, hwParamsSize)
	le := binary.LittleEndian
	for i := 4; i < 4+3*32; i++ {
		h[i] = 0xff
	}
	mask := func(n int, bit uint) {
		m := h[4+32*n : 4+32*n+32]
		clear(m)
		le.PutUint32(m[bit/32*4:], 1<<(bit%32))
	}
	mask(0, 3) // interleaved, by read and write calls
	mask(1, w.Format.mask())
	mask(2, 0)
	const iv = 4 + 8*32
	for i := 0; i < 12; i++ {
		le.PutUint32(h[iv+12*i+4:], math.MaxUint32)
	}
	interval := func(n, v int) { // counted from SAMPLE_BITS
		at := h[iv+12*n:]
		le.PutUint32(at, uint32(v))
		le.PutUint32(at[4:], uint32(v))
		le.PutUint32(at[8:], 1<<2)
	}
	between := func(n, least, most int) {
		at := h[iv+12*n:]
		le.PutUint32(at, uint32(least))
		if most > 0 {
			le.PutUint32(at[4:], uint32(most))
		}
	}
	interval(2, w.Channels)
	interval(3, w.Rate)
	if w.Period > 0 {
		interval(5, w.Period)
	}
	between(9, w.Buffer[0], w.Buffer[1])
	le.PutUint32(h[iv+12*21:], math.MaxUint32)   // rmask
	le.PutUint32(h[iv+12*21+8:], math.MaxUint32) // info
	if err := ctl(p.f, iowr('A', 0x11, uintptr(hwParamsSize)), unsafe.Pointer(&h[0])); err != nil {
		p.f.Close()
		return nil, fmt.Errorf("%s takes no %d Hz with %d channels of %s: %w", path, w.Rate, w.Channels, w.Format, err)
	}
	p.size = int(le.Uint32(h[iv+12*9:])) // BUFFER_SIZE
	// struct snd_pcm_sw_params
	sw := make([]byte, swParamsSize)
	most := uint64(math.MaxInt64)
	if word == 4 {
		most = math.MaxInt32
	}
	bound := uint64(p.size)
	for bound*2 <= most-uint64(p.size) {
		bound *= 2
	}
	at := func(n int) []byte { return sw[(12+word-1)/word*word+n*word:] } // after three 32-bit numbers
	le.PutUint32(sw[4:], 1)                                               // period_step
	putWord(at(0), 1)                                                     // avail_min
	putWord(at(2), bound)                                                 // start_threshold: we start it ourselves
	putWord(at(3), uint64(p.size))                                        // stop_threshold
	putWord(at(6), bound)                                                 // boundary
	setup := func() error { return ctl(p.f, iowr('A', 0x13, uintptr(swParamsSize)), unsafe.Pointer(&sw[0])) }
	if w.Constant { // it goes on when nothing comes in time, and the driver fills in silence
		putWord(at(3), bound)
		putWord(at(5), bound) // silence_size: all that is not written
		if p.constant = setup() == nil; !p.constant {
			putWord(at(3), uint64(p.size))
			putWord(at(5), 0)
		}
	}
	if p.constant {
		return p, p.prepare()
	}
	if err := setup(); err != nil {
		p.f.Close()
		return nil, fmt.Errorf("setting up %s: %w", path, err)
	}
	return p, p.prepare()
}

func (p *pcm) prepare() error { return ctl(p.f, 'A'<<8|0x40, nil) }
func (p *pcm) start() error   { return ctl(p.f, 'A'<<8|0x42, nil) }

// delay is how many frames wait between here and the ear, or the mouth and here.
func (p *pcm) delay() (int, error) {
	var n int // as wide as the kernel's
	err := ctl(p.f, 2<<30|uintptr(word)<<16|'A'<<8|0x21, unsafe.Pointer(&n))
	return n, err
}

// skip leaves out frames that should have been heard already.
func (p *pcm) skip(frames int) error {
	n := uint(frames)
	return ctl(p.f, 1<<30|uintptr(word)<<16|'A'<<8|0x49, unsafe.Pointer(&n))
}

type xfer struct {
	result int
	buf    unsafe.Pointer
	frames uint
}

func (p *pcm) write(b []byte) (int, error) {
	x := xfer{buf: unsafe.Pointer(&b[0]), frames: uint(len(b) / p.frame)}
	err := ctl(p.f, 1<<30|unsafe.Sizeof(x)<<16|'A'<<8|0x50, unsafe.Pointer(&x))
	return x.result, err
}

func (p *pcm) read(b []byte) (int, error) {
	if err := ctl(p.f, 'A'<<8|0x22, nil); err != nil {
		return 0, err
	}
	x := xfer{buf: unsafe.Pointer(&b[0]), frames: uint(len(b) / p.frame)}
	err := ctl(p.f, 2<<30|unsafe.Sizeof(x)<<16|'A'<<8|0x51, unsafe.Pointer(&x))
	return x.result, err
}

// Volume is how a sound chip's own volume is set.
type Volume struct {
	Card     string   // /dev/snd/controlC0
	Controls []string // the mixer's names
	Full     int      // the number for full
	RangeDB  int      // how far down the lowest step is, one a decibel
}

func (v Volume) set(level float64) error {
	if len(v.Controls) == 0 {
		return nil
	}
	f, err := os.OpenFile(v.Card, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	n := 0
	if level > 0 {
		n = v.Full - int(math.Round(float64(v.RangeDB)*(1-min(level, 1))))
	}
	for _, name := range v.Controls {
		err = errors.Join(err, Knob{Name: name, Value: n}.turn(f))
	}
	return err
}

type speaker struct {
	mu              sync.Mutex
	path            string
	vol             Volume
	wire            Wire
	before, playing []Knob // turned before it is opened, and once sound runs
	gain            float32
	sieve           [2]*sieve
	from            [2][]float32
	to              [2][]float32
	out             []byte
	queue           int // frames kept waiting: the sound's whole delay
	p               *pcm
	going           bool
	at              time.Time
	turned          time.Time
	dry             int // how often nothing had come in time
	jack            *Jack
}

// Constant says that it wants silence too. Some amplifiers are set up anew each time sound begins, which takes
// longer than a short sound.
func (s *speaker) Constant() bool { return s.wire.Constant }

// Late is how often sound came too late.
func (s *speaker) Late() int { s.mu.Lock(); defer s.mu.Unlock(); return s.dry }

// catchUp goes on after sound came too late, without the stop that would have the amplifier set up anew. behind is
// how many frames of silence were heard in its place.
func (s *speaker) catchUp(behind, piece int) (int, error) {
	if s.dry++; s.dry == 1 || s.dry%50 == 0 {
		slog.Info("Sound came late", "ms", behind*1000/s.wire.Rate, "times", s.dry)
	}
	if err := s.p.skip(behind); err != nil {
		return 0, err
	}
	pad := make([]byte, max(s.queue-2*piece, piece)*s.p.frame)
	_, err := s.p.write(pad)
	return len(pad) / s.p.frame, err
}

// OpenSpeaker plays on a sound card's output. With no card there the sound is taken at the same pace
// and dropped, so everything else goes on working.
func OpenSpeaker(path string, w Wire, queue int, v Volume, before, playing []Knob) hw.Speaker {
	if queue <= 0 {
		queue = 4 * hw.Piece
	}
	w = w.or(hw.Rate, 2)
	s := &speaker{path: path, wire: w, vol: v, queue: queue * w.Rate / hw.Rate, before: before, playing: playing, gain: 1}
	s.sieve = [2]*sieve{newSieve(w.Rate / hw.Rate), newSieve(w.Rate / hw.Rate)}
	return s
}

func (s *speaker) Volume(v float64) error {
	if len(s.vol.Controls) > 0 {
		return s.vol.set(v)
	}
	down := float64(s.vol.RangeDB)
	if down == 0 {
		down = 45
	}
	s.mu.Lock()
	s.gain = loudness(v, down)
	s.mu.Unlock()
	return nil
}

// pack puts sound into the device's own form.
func (s *speaker) pack(b []int16) []byte {
	w := s.wire
	if w.Format == S16 && w.Channels == 2 && w.Rate == hw.Rate && s.gain == 1 && !w.Swap {
		return unsafe.Slice((*byte)(unsafe.Pointer(&b[0])), 2*len(b))
	}
	for c := range 2 {
		s.from[c] = s.from[c][:0]
		for i := c; i < len(b); i += 2 {
			s.from[c] = append(s.from[c], float32(b[i])/(1<<15)*s.gain)
		}
		s.to[c] = s.sieve[c].up(s.from[c], s.to[c][:0])
	}
	size := w.Format.bytes()
	n := len(s.to[0]) * size * w.Channels
	if cap(s.out) < n {
		s.out = make([]byte, n)
	}
	s.out = s.out[:n]
	for i := range s.to[0] {
		l, r := s.to[0][i], s.to[1][i]
		if w.Swap {
			l, r = r, l
		}
		if w.Channels == 1 {
			l = (l + r) / 2
		}
		for c := range w.Channels {
			v := l
			if c%2 == 1 {
				v = r
			}
			w.Format.put(s.out[(i*w.Channels+c)*size:], v)
		}
	}
	return s.out
}

// began turns what must wait until sound runs, as an amplifier that would click.
func (s *speaker) began() {
	knobs := s.playing
	if s.jack != nil && s.jack.In() {
		knobs = s.jack.Plugged
	}
	if len(knobs) > 0 {
		go turn(s.vol.Card, knobs)
	}
}

func (s *speaker) Write(b []int16) (time.Time, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.p == nil {
		if len(s.before) > 0 && (s.turned.IsZero() || time.Since(s.turned) > 10*time.Second) {
			turn(s.vol.Card, s.before)
			s.turned = time.Now()
		}
		p, err := openPCM(s.path, s.wire)
		if err != nil {
			now := time.Now()
			if s.at.Before(now.Add(-time.Second)) {
				s.at = now
			}
			s.at = s.at.Add(time.Second / 50)
			time.Sleep(time.Until(s.at))
			return s.at, err
		}
		s.p, s.going = p, false
	}
	piece, rate := hw.Piece*s.wire.Rate/hw.Rate, time.Duration(s.wire.Rate)
	data := s.pack(b)
	late := false
	waits := 0
	for s.going {
		q, err := s.p.delay()
		if err == nil && q < 0 && s.p.constant {
			q, err = s.catchUp(-q, piece)
		}
		if late = err != nil; late || q <= s.queue-piece {
			waits = q
			break
		}
		time.Sleep(time.Duration(q-(s.queue-piece)) * time.Second / rate)
	}
	if late {
		s.going = false
	}
	if !s.going {
		if q, err := s.p.delay(); late || err != nil {
			if err := s.p.prepare(); err != nil {
				s.shut()
				return time.Now(), err
			}
		} else {
			waits = q
		}
	}
	if _, err := s.p.write(data); err != nil {
		s.going, waits = false, 0
		if err := s.p.prepare(); err != nil {
			s.shut()
			return time.Now(), err
		}
		if _, err := s.p.write(data); err != nil {
			s.shut()
			return time.Now(), err
		}
	}
	if !s.going && waits+piece >= s.queue-piece {
		if err := s.p.start(); err != nil {
			s.shut()
			return time.Now(), err
		}
		s.going = true
		s.began()
	}
	return time.Now().Add(time.Duration(waits) * time.Second / rate), nil
}

func (s *speaker) shut() {
	s.p.f.Close()
	s.p, s.going = nil, false
}

func (s *speaker) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.p != nil {
		s.shut()
	}
	return nil
}

type mic struct {
	path   string
	wire   Wire
	gain   float32
	skip   time.Duration
	p      *pcm
	drop   int
	raw    []byte
	card   string
	before []Knob
	ears   []ear // each of its microphones
	each   [][]float32
}

// ear is one microphone of a mic.
type ear struct {
	raw   []float32
	sieve *sieve
	ready []float32
	rest  float32 // what the chip gives in silence
	out   []float32
}

// OpenMic listens on a sound card's input. skip is how long the chip thumps after it is started, and
// gain what a sample is multiplied by before it is cut to 16 bits.
func OpenMic(path string, w Wire, gain float64, skip time.Duration, card string, before []Knob) (hw.Mic, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	w = w.or(hw.MicRate, 1)
	if len(w.Use) == 0 {
		for c := range w.Channels {
			w.Use = append(w.Use, c)
		}
	}
	m := &mic{path: path, wire: w, gain: float32(max(gain, 1)), skip: skip, card: card, before: before, ears: make([]ear, len(w.Use)), each: make([][]float32, len(w.Use))}
	for i := range m.ears {
		m.ears[i].sieve = newSieve(w.Rate / hw.MicRate)
	}
	return m, nil
}

// unpack adds frames in the device's form to what is ready.
func (m *mic) unpack(b []byte) {
	w := m.wire
	size := w.Format.bytes()
	for n, c := range w.Use {
		e := &m.ears[n]
		e.raw = e.raw[:0]
		for i := 0; i+size*w.Channels <= len(b); i += size * w.Channels {
			e.raw = append(e.raw, w.Format.value(b[i+c*size:]))
		}
		had := len(e.ready)
		e.ready = e.sieve.down(e.raw, e.ready)
		for i, v := range e.ready[had:] {
			e.rest += (v - e.rest) * .002
			e.ready[had+i] = (v - e.rest) * m.gain * (1 << 15)
		}
	}
}

// waiting is how much is ready to be read.
func (m *mic) waiting() int { return len(m.ears[0].ready) }

// take gives the average of the next len(b) samples, and keeps what each microphone heard of them.
func (m *mic) take(b []int16) {
	for n := range m.ears {
		e := &m.ears[n]
		e.out = append(e.out[:0], e.ready[:len(b)]...)
		e.ready = e.ready[:copy(e.ready, e.ready[len(b):])]
		m.each[n] = e.out
	}
	k := 1 / float32(len(m.each))
	for i := range b {
		v := float32(0)
		for _, e := range m.each {
			v += e[i]
		}
		b[i] = int16(max(min(v*k, 1<<15-1), -1<<15))
	}
}

func (m *mic) Count() int        { return len(m.ears) }
func (m *mic) Each() [][]float32 { return m.each }

func (m *mic) Read(b []int16) (time.Time, error) {
	if m.p == nil {
		if len(m.before) > 0 {
			turn(m.card, m.before)
		}
		p, err := openPCM(m.path, m.wire)
		if err != nil {
			return time.Now(), err
		}
		if err := p.start(); err != nil {
			p.f.Close()
			return time.Now(), err
		}
		m.p, m.drop = p, int(m.skip*time.Duration(m.wire.Rate)/time.Second)
		for n := range m.ears {
			m.ears[n].ready = m.ears[n].ready[:0]
		}
		m.raw = make([]byte, p.frame*m.wire.Rate/100) // 10 ms
	}
	for m.waiting() < len(b) {
		n, err := m.p.read(m.raw)
		switch {
		case errors.Is(err, unix.EAGAIN):
			time.Sleep(5 * time.Millisecond)
			continue
		case err != nil: // it ran over: begin again
			if m.p.prepare() != nil || m.p.start() != nil {
				m.p.f.Close()
				m.p = nil
				return time.Now(), err
			}
			continue
		}
		if m.drop > 0 {
			m.drop -= n
			continue
		}
		m.unpack(m.raw[:n*m.p.frame])
	}
	m.take(b)
	left, _ := m.p.delay()
	behind := time.Duration(max(left, 0))*time.Second/time.Duration(m.wire.Rate) + time.Duration(m.waiting())*time.Second/hw.MicRate
	if m.ears[0].sieve.by > 1 {
		behind += reach * time.Second / hw.MicRate
	}
	return time.Now().Add(-behind), nil
}

func (m *mic) Close() error {
	if m.p != nil {
		m.p.f.Close()
		m.p = nil
	}
	return nil
}
