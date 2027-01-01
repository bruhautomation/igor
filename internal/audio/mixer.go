// Package audio plays: music, speech over it, and short sounds over both. It remembers what it played
// and when it was heard, so that the microphone's side can take it out again.
package audio

import (
	"io"
	"log/slog"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bruhautomation/openigor/internal/hw"
)

// Source gives sound as 48 kHz stereo. Read fills p as far as it can; io.EOF ends it.
type Source interface {
	Read(p []int16) (n int, err error)
	Close() error
}

// Timed is music that comes with the moment each piece of it is for, as when several devices play the same.
// Fill gives what is to be heard from at on, and says whether anything plays.
type Timed interface {
	Fill(p []int16, at time.Time) bool
}

const piece = hw.Piece * 2 // samples in one Write, both channels

var quiet = make([]int16, piece)

// stream reads ahead of what is heard.
type stream struct {
	buf    chan []int16
	stop   chan struct{}
	once   sync.Once
	done   func(whole bool)
	paused bool
	gain   float64
	part   []int16
}

func newStream(s Source, ahead int, done func(bool)) *stream {
	t := &stream{buf: make(chan []int16, ahead), stop: make(chan struct{}), done: done, gain: 1}
	go func() {
		defer close(t.buf)
		defer s.Close()
		for {
			b := make([]int16, piece)
			n := 0
			var err error
			for n < len(b) && err == nil {
				var k int
				k, err = s.Read(b[n:])
				n += k
			}
			if n > 0 {
				select {
				case t.buf <- b:
				case <-t.stop:
					return
				}
			}
			if err != nil {
				if err != io.EOF {
					slog.Warn("Sound ended early", "err", err)
				}
				return
			}
		}
	}()
	return t
}

func (t *stream) end() { t.once.Do(func() { close(t.stop) }) }

// Mixer is everything that plays.
type Mixer struct {
	out  hw.Speaker
	mu   sync.Mutex
	wake chan struct{}
	over atomic.Bool

	music, speech *stream
	talk          *talk
	timed         Timed
	timedGain     float64
	timedBuf      []int16
	effects       [][]int16
	trial         []int16 // what somebody tries
	loop          []int16 // an alarm, for as long as it is there
	loopAt        int
	duck          float64 // music's share while somebody talks
	ducked        bool
	level         float64 // how loud speech is this moment, for the face
	busyTill      time.Time
	said          float64 // how loud the piece in the making is without music

	heard []heardPiece
	next  time.Time
	ahead time.Duration // from writing a piece to hearing it
}

type heardPiece struct {
	at   time.Time
	s    [hw.Piece / 3]int16 // 16 kHz mono
	said float64
}

// New starts a mixer. out may be nil: then sound is taken and goes nowhere.
func New(out hw.Speaker) *Mixer {
	m := &Mixer{out: out, wake: make(chan struct{}, 1), duck: .15}
	go m.run()
	return m
}

// End has it play nothing more, for good.
func (m *Mixer) End() {
	m.over.Store(true)
	m.nudge()
}

// Wake has it ask what plays, when it was asleep.
func (m *Mixer) Wake() { m.nudge() }

func (m *Mixer) nudge() {
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

// Volume is the whole device's, 0 to 1.
func (m *Mixer) Volume(v float64) {
	if m.out != nil {
		if err := m.out.Volume(v); err != nil {
			slog.Warn("The volume could not be set", "err", err)
		}
	}
}

// Duck sets music's share while somebody talks.
func (m *Mixer) Duck(share float64) { m.mu.Lock(); m.duck = share; m.mu.Unlock() }

// Hush quiets the music, or lets it be.
func (m *Mixer) Hush(on bool) { m.mu.Lock(); m.ducked = on; m.mu.Unlock() }

// Music plays in place of what played. done is told when it ended, and whether by itself.
func (m *Mixer) Music(s Source, done func(whole bool)) {
	m.mu.Lock()
	old := m.music
	m.music = newStream(s, 60, done)
	m.mu.Unlock()
	stopped(old)
	m.nudge()
}

func stopped(s *stream) {
	if s != nil {
		s.end()
		if s.done != nil {
			go s.done(false)
		}
	}
}

// Timed plays too whenever there is no other music.
func (m *Mixer) Timed(t Timed) {
	m.mu.Lock()
	m.timed, m.timedGain, m.timedBuf = t, 1, make([]int16, piece)
	m.mu.Unlock()
}

// Has says whether there is music, other than what is timed, and whether it is held.
func (m *Mixer) Has() (music, paused bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.music != nil, m.music != nil && m.music.paused
}

// Speech plays over music.
func (m *Mixer) Speech(s Source, done func(whole bool)) {
	m.mu.Lock()
	old := m.speech
	m.speech = newStream(s, 40, done)
	t := m.talk
	m.talk = nil
	m.mu.Unlock()
	stopped(old)
	t.stopped()
	m.nudge()
}

// Talker plays a voice as it comes, in place of speech: next gives 20 ms of 16 kHz sound when they are due, until it
// answers false.
func (m *Mixer) Talker(next func([]float32) bool, done func(whole bool)) {
	m.mu.Lock()
	old, t := m.speech, m.talk
	m.speech, m.talk = nil, &talk{next: next, done: done}
	m.mu.Unlock()
	stopped(old)
	t.stopped()
	m.nudge()
}

// Pause holds the music, or lets it go on.
func (m *Mixer) Pause(on bool) {
	m.mu.Lock()
	if m.music != nil {
		m.music.paused = on
	}
	m.mu.Unlock()
	m.nudge()
}

// StopMusic and StopSpeech end them.
func (m *Mixer) StopMusic() {
	m.mu.Lock()
	old := m.music
	m.music = nil
	m.mu.Unlock()
	stopped(old)
}

func (m *Mixer) StopSpeech() {
	m.mu.Lock()
	old, t := m.speech, m.talk
	m.speech, m.talk = nil, nil
	m.mu.Unlock()
	stopped(old)
	t.stopped()
}

// Effect plays a short sound at once.
func (m *Mixer) Effect(s []int16) {
	m.mu.Lock()
	if len(m.effects) < 6 {
		m.effects = append(m.effects, s)
	}
	m.mu.Unlock()
	m.nudge()
}

// Try plays a sound in place of the one that was tried before.
func (m *Mixer) Try(s []int16) { m.mu.Lock(); m.trial = s; m.mu.Unlock(); m.nudge() }

// Alarm repeats a sound until it is given nil.
func (m *Mixer) Alarm(s []int16) {
	m.mu.Lock()
	m.loop, m.loopAt = s, 0
	m.mu.Unlock()
	m.nudge()
}

// Level is how loud speech is now, 0 to 1.
func (m *Mixer) Level() float64 { m.mu.Lock(); defer m.mu.Unlock(); return m.level }

// Sounding says whether anything is heard now, or was a moment ago.
func (m *Mixer) Sounding() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return time.Now().Before(m.busyTill)
}

func (m *Mixer) run() {
	out := make([]int16, piece)
	mix := make([]float32, piece)
	silent := 0
	c, constant := m.out.(hw.Constant)
	constant = constant && c.Constant()
	for !m.over.Load() {
		some := m.fill(mix)
		if !some {
			// A little silence after the last sound, so the end of it is not cut off.
			if silent++; silent > 10 {
				m.mu.Lock()
				m.level = 0
				m.mu.Unlock()
				if constant { // some amplifiers would miss the beginning of the next sound
					at, _ := m.out.Write(quiet)
					m.remember(quiet, at, false)
					continue
				}
				<-m.wake
				silent = 0
				continue
			}
		} else {
			silent = 0
		}
		for i, v := range mix {
			// Loud sums bend over rather than break.
			if v > 28000 || v < -28000 {
				a := float32(math.Abs(float64(v))) - 28000
				a = 28000 + 4767*(1-float32(math.Exp(-float64(a)/4767)))
				v = float32(math.Copysign(float64(a), float64(v)))
			}
			out[i] = int16(v)
		}
		if m.out == nil {
			time.Sleep(time.Second / 50)
			m.remember(out, time.Now(), some)
			continue
		}
		at, _ := m.out.Write(out)
		m.remember(out, at, some)
	}
}

// fill mixes the next piece and says whether there is anything in it.
func (m *Mixer) fill(mix []float32) bool {
	clear(mix)
	m.mu.Lock()
	defer m.mu.Unlock()
	some := false
	own := 0.
	if s := m.speech; s != nil {
		select {
		case b, ok := <-s.buf:
			if ok {
				sum := 0.
				for i, v := range b {
					mix[i] += float32(v)
					sum += float64(v) * float64(v)
				}
				own += sum
				m.level += (min(math.Sqrt(sum/float64(len(b)))/6000, 1) - m.level) * .5
			} else {
				m.speech, m.level = nil, 0
				if s.done != nil {
					go s.done(true)
				}
			}
		default: // it has not come yet
		}
		some = true
	}
	if t := m.talk; t != nil {
		if sum, on := t.add(mix); on {
			own += sum
			m.level += (min(math.Sqrt(sum/float64(len(mix)))/6000, 1) - m.level) * .5
		} else {
			m.talk, m.level = nil, 0
			if t.done != nil {
				go t.done(true)
			}
		}
		some = true
	}
	talks := m.speech != nil || m.talk != nil
	if s := m.music; s != nil && !s.paused {
		want := 1.
		if m.ducked || talks || m.loop != nil {
			want = m.duck
		}
		select {
		case b, ok := <-s.buf:
			if ok {
				g, step := s.gain, (want-s.gain)/float64(len(b))*.35
				for i, v := range b {
					mix[i] += float32(float64(v) * g)
					g += step
				}
				s.gain = g
			} else {
				m.music = nil
				if s.done != nil {
					go s.done(true)
				}
			}
		default:
		}
		some = true
	}
	if m.timed != nil {
		// Where the next piece will be heard. After silence nothing was written, and that is not known.
		at := m.next
		if now := time.Now(); at.Before(now) {
			at = now.Add(m.ahead)
		}
		if m.timed.Fill(m.timedBuf, at) {
			want := 1.
			if m.music != nil && !m.music.paused {
				want = 0
			} else if m.ducked || talks || m.loop != nil {
				want = m.duck
			}
			g, step := m.timedGain, (want-m.timedGain)/float64(piece)*.35
			for i, v := range m.timedBuf {
				mix[i] += float32(float64(v) * g)
				g += step
			}
			m.timedGain = g
			some = true
		} else {
			m.timedGain = 1
		}
	}
	for i := 0; i < len(m.effects); i++ {
		e := m.effects[i]
		n := min(len(e), len(mix))
		for j, v := range e[:n] {
			mix[j] += float32(v)
			own += float64(v) * float64(v)
		}
		if m.effects[i] = e[n:]; n == len(e) {
			m.effects = append(m.effects[:i], m.effects[i+1:]...)
			i--
		}
		some = true
	}
	if n := min(len(m.trial), len(mix)); n > 0 {
		for j, v := range m.trial[:n] {
			mix[j] += float32(v)
			own += float64(v) * float64(v)
		}
		m.trial, some = m.trial[n:], true
	}
	if len(m.loop) > 0 {
		for j := range mix {
			v := m.loop[m.loopAt]
			mix[j] += float32(v)
			own += float64(v) * float64(v)
			m.loopAt = (m.loopAt + 1) % len(m.loop)
		}
		some = true
	}
	m.said = math.Sqrt(own / float64(len(mix)))
	return some
}

// low lets through what a 16 kHz microphone can hear.
var low = func() (h [25]float32) {
	sum := 0.
	for i := range h {
		t := float64(i - 12)
		v := 1.
		if t != 0 {
			x := math.Pi * t * 7000 * 2 / hw.Rate
			v = math.Sin(x) / x
		}
		v *= .54 + .46*math.Cos(math.Pi*t/13)
		h[i] = float32(v)
		sum += v
	}
	for i := range h {
		h[i] /= float32(sum)
	}
	return h
}()

func (m *Mixer) remember(out []int16, at time.Time, some bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ahead = max(time.Until(at), 0)
	// The sound card's clock is steady and the reading of it is not.
	if d := at.Sub(m.next); d > -8*time.Millisecond && d < 8*time.Millisecond {
		at = m.next.Add(d / 32)
	}
	m.next = at.Add(time.Second / 50)
	p := heardPiece{at: at}
	if some {
		p.said = m.said
	}
	for i := range p.s {
		if !some {
			break
		}
		sum := float32(0)
		for k, h := range low {
			if j := i*3 + k - 12; j >= 0 && j < hw.Piece {
				sum += h * (float32(out[2*j]) + float32(out[2*j+1])) / 2
			}
		}
		p.s[i] = int16(max(min(sum, 32767), -32768))
	}
	if m.heard = append(m.heard, p); len(m.heard) > 60 {
		m.heard = append(m.heard[:0], m.heard[len(m.heard)-50:]...)
	}
	if some {
		m.busyTill = at.Add(time.Second / 2)
	}
}

// Played fills ref with what was heard while the microphone took len(ref) samples ending at end.
// It answers false when that was silence.
func (m *Mixer) Played(ref []int16, end time.Time) bool {
	clear(ref)
	m.mu.Lock()
	defer m.mu.Unlock()
	from := end.Add(-time.Duration(len(ref)) * time.Second / hw.MicRate)
	some := false
	for _, p := range m.heard {
		at := int(math.Round(p.at.Sub(from).Seconds() * hw.MicRate))
		if at >= len(ref) || at+len(p.s) <= 0 {
			continue
		}
		for i, v := range p.s {
			if j := at + i; j >= 0 && j < len(ref) {
				ref[j] = v
				some = some || v != 0
			}
		}
	}
	return some
}

// Said is how loud voices and chimes were, without music, in the 20 ms that end then.
func (m *Mixer) Said(end time.Time) (loud float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.heard {
		if d := end.Sub(p.at); d > 0 && d < time.Second/25 {
			loud = max(loud, p.said)
		}
	}
	return
}
