package audio

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/hw"
	"github.com/bruhautomation/openigor/internal/settings"
	"github.com/bruhautomation/openigor/internal/third_party/aec"
)

func makeWAV(rate, ch int, secs float64, size uint32) []byte {
	var b bytes.Buffer
	n := int(float64(rate) * secs)
	b.WriteString("RIFF\xff\xff\xff\xffWAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(ch), uint32(rate), uint32(rate * ch * 2), uint16(ch * 2), uint16(16)} {
		_ = binary.Write(&b, binary.LittleEndian, v)
	}
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, size)
	for i := range n {
		for range ch {
			_ = binary.Write(&b, binary.LittleEndian, int16(10000*math.Sin(2*math.Pi*440*float64(i)/float64(rate))))
		}
	}
	return b.Bytes()
}

// Whatever comes, what goes out has the right length and pitch.
func TestDecode(t *testing.T) {
	for _, c := range []struct {
		rate, ch int
		size     uint32
	}{{48000, 2, 0}, {48000, 1, 0xffffffff}, {44100, 2, 44100 * 4}, {16000, 1, 16000 * 2}, {22050, 1, 0}} {
		s, err := Decode(bytes.NewReader(makeWAV(c.rate, c.ch, 1, c.size)))
		if err != nil {
			t.Fatal(err)
		}
		var all []int16
		p := make([]int16, 1920)
		for {
			n, err := s.Read(p)
			all = append(all, p[:n]...)
			if err == io.EOF {
				break
			} else if err != nil {
				t.Fatal(err)
			}
		}
		if n := len(all) / 2; n < 47900 || n > 48010 {
			t.Errorf("%+v: %d frames", c, n)
		}
		cross := 0
		for i := 2; i < len(all); i += 2 {
			if all[i-2] < 0 && all[i] >= 0 {
				cross++
			}
		}
		if cross < 437 || cross > 441 {
			t.Errorf("%+v: %d Hz", c, cross)
		}
	}
	if _, err := Decode(bytes.NewReader([]byte("<html>not a sound</html>"))); err == nil {
		t.Error("a web page was played")
	}
}

type tape struct {
	mu   sync.Mutex
	got  []int16
	at   time.Time
	pace time.Duration
}

func (s *tape) Write(b []int16) (time.Time, error) {
	if s.at.IsZero() {
		s.at = time.Now()
	}
	h := s.at.Add(80 * time.Millisecond)
	s.mu.Lock()
	s.got = append(s.got, b...)
	s.mu.Unlock()
	s.at = s.at.Add(time.Second / 50)
	time.Sleep(time.Until(s.at))
	return h, nil
}
func (s *tape) Volume(float64) error { return nil }
func (s *tape) Close() error         { return nil }

func open(t *testing.T, secs float64) Source {
	s, err := Decode(bytes.NewReader(makeWAV(48000, 2, secs, 0)))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Music goes quiet under speech and comes back, and each ending is told once.
func TestMixer(t *testing.T) {
	out := &tape{}
	m := New(out)
	ends := make(chan string, 4)
	m.Music(open(t, 30), func(whole bool) { ends <- map[bool]string{true: "music ended", false: "music stopped"}[whole] })
	time.Sleep(300 * time.Millisecond)
	m.Speech(open(t, .4), func(whole bool) { ends <- map[bool]string{true: "speech ended", false: "speech stopped"}[whole] })
	if e := <-ends; e != "speech ended" {
		t.Fatal(e)
	}
	if !m.Sounding() {
		t.Error("nothing sounds")
	}
	m.StopMusic()
	if e := <-ends; e != "music stopped" {
		t.Fatal(e)
	}
	time.Sleep(900 * time.Millisecond)
	if m.Sounding() {
		t.Error("still sounding")
	}
}

// steady is timed music that is as loud all the time, and remembers what it was asked for.
type steady struct {
	on atomic.Bool
	at []time.Time
}

func (s *steady) Fill(p []int16, at time.Time) bool {
	clear(p)
	if !s.on.Load() {
		return false
	}
	for i := range p {
		p[i] = 10000
	}
	s.at = append(s.at, at)
	return true
}

// Timed music is asked for the moment it will be heard, goes quiet under speech, and is silent while there
// is other music.
func TestTimed(t *testing.T) {
	t.Parallel()
	out, s := &tape{}, &steady{}
	m := New(out)
	m.Timed(s)
	time.Sleep(400 * time.Millisecond) // it falls asleep
	out.at = time.Time{}
	s.on.Store(true)
	m.Wake()
	time.Sleep(400 * time.Millisecond)
	quiet := make([]int16, piece*20)
	m.Speech(&still{quiet}, nil)
	time.Sleep(600 * time.Millisecond)
	m.Music(&still{make([]int16, piece*20)}, nil)
	time.Sleep(700 * time.Millisecond)
	s.on.Store(false)
	time.Sleep(400 * time.Millisecond)
	m.mu.Lock()
	defer m.mu.Unlock()
	got := out.got[len(out.got)-len(s.at)*piece-10*piece-piece:]
	var loud []int
	for i := 0; i+piece <= len(got); i += piece {
		loud = append(loud, int(got[i+piece-1]))
	}
	has := func(from, to int) (n int) {
		for _, v := range loud {
			if v >= from && v <= to {
				n++
			}
		}
		return n
	}
	if has(9900, 10000) < 15 || has(1400, 1700) < 8 || has(0, 50) < 10 {
		t.Errorf("%v", loud)
	}
	for i := 5; i < len(s.at); i++ {
		if d := s.at[i].Sub(s.at[i-1]) - 20*time.Millisecond; d > 2*time.Millisecond || d < -2*time.Millisecond {
			t.Errorf("piece %d is asked for %v too late", i, d)
		}
	}
}

type still struct{ s []int16 }

func (s *still) Read(p []int16) (int, error) {
	n := copy(p, s.s)
	if s.s = s.s[n:]; n == 0 {
		return 0, io.EOF
	}
	return n, nil
}
func (s *still) Close() error { return nil }

// What the speaker played is taken out of what the microphone hears. The times are made up, so that
// it goes the same way each time: the canceller needs some seconds to learn a room.
func TestEcho(t *testing.T) {
	for _, off := range []int{0, 100, 170} { // where the microphone's pieces lie against the speaker's
		m := &Mixer{}
		f, _ := aec.NewFreq(2048, hw.MicRate)
		base, out := time.Now(), make([]int16, piece)
		ref, late := make([]int16, 320), make([]int16, 320)
		var all []int16
		x, y, played := uint32(1), 0., 0
		for n := range 400 {
			for ; played < n+8; played++ {
				for i := 0; i < len(out); i += 2 {
					x = x*1664525 + 1013904223
					y += (float64(int32(x))/float64(1<<31)*9000 - y) * .5
					out[i], out[i+1] = int16(y), int16(y)
				}
				m.remember(out, base.Add(time.Duration(played)*20*time.Millisecond), true)
			}
			end := base.Add(time.Duration(n+2)*20*time.Millisecond + time.Duration(off)*time.Second/hw.MicRate + 13*time.Microsecond)
			m.Played(ref, end)
			m.Played(late, end.Add(-9*time.Millisecond)) // the room's way from speaker to microphone
			all = append(all, ref...)
			if at := len(all) - 320 - 144; n > 2 && !slices.Equal(all[at:at+320], late) {
				t.Fatalf("offset %d, piece %d: what was played is not remembered where it was", off, n)
			}
			if _, err := f.Process(late, ref); err != nil {
				t.Fatal(err)
			}
		}
		if got := f.ERLE(); got < 14 {
			t.Errorf("offset %d: only %.1f dB of the echo went", off, got)
		}
	}
}

// share is how much of a sound is between two frequencies.
func share(tap []int16, from, to float64) float64 {
	n, in, all := len(tap)/2, 0., 0.
	for hz := 50.; hz < 12000; hz += 50 {
		a, b := 0., 0.
		for i := range n {
			s, c := math.Sincos(2 * math.Pi * hz * float64(i) / hw.Rate)
			a += float64(tap[2*i]) * c
			b += float64(tap[2*i]) * s
		}
		if all += a*a + b*b; hz >= from && hz < to {
			in += a*a + b*b
		}
	}
	return in / all
}

// Every touch sound that can be chosen is there, begins at once, is short, is made of what a small
// speaker can play, and is a little different each time; the old choices have become new ones.
func TestTaps(t *testing.T) {
	for _, d := range settings.List {
		if d.Key != "sound.tap" {
			continue
		}
		if len(d.Options) != len(Taps) {
			t.Errorf("%d can be chosen, %d are made", len(d.Options), len(Taps))
		}
		for _, now := range d.Was {
			if Taps[now] == nil {
				t.Errorf("an old choice has become %q", now)
			}
		}
		for _, o := range d.Options {
			for i, tap := range Taps[o.Value] {
				top, early := 0, 0
				for j, v := range tap {
					top = max(top, int(v), -int(v))
					if j < 2*hw.Rate/250 {
						early = top
					}
				}
				if n := len(tap) / 2; n == 0 || n > hw.Rate*6/100 || top < 3000 || top > 14000 || early < top/3 {
					t.Errorf("%s: %d samples, %d at the loudest, %d in the first 4 ms", o.Name, n, top, early)
				}
				if i > 0 && slices.Equal(tap, Taps[o.Value][i-1]) {
					t.Errorf("%s sounds like a machine", o.Name)
				}
			}
			tap := Taps[o.Value][0]
			body, click := share(tap, 300, 1000), share(tap, 1000, 6000)
			t.Logf("%s: %.0f%% body, %.0f%% click", o.Name, 100*body, 100*click)
			if body+click < .85 || click < .12 {
				t.Errorf("%s would be lost on a small speaker", o.Name)
			}
			if a, b := Tap(o.Value, 1), Tap(o.Value, .5); len(a) == 0 || slices.Equal(a, b) || slices.Max(b) >= slices.Max(a) {
				t.Errorf("%s is not softer when touched softly", o.Name)
			}
		}
	}
	if Tap("nonsense", 1) != nil {
		t.Error("nonsense sounds")
	}
}

type awake struct{ tape }

func (*awake) Constant() bool { return true }
func (*awake) Late() int      { return 0 }

// A speaker that must not stop gets silence before and after a sound, and the whole sound.
func TestConstant(t *testing.T) {
	out := &awake{}
	m := New(out)
	time.Sleep(500 * time.Millisecond)
	e := make([]int16, 3*piece)
	for i := range e {
		e[i] = 1000
	}
	m.Effect(e)
	time.Sleep(700 * time.Millisecond)
	if m.Sounding() {
		t.Error("silence sounds")
	}
	m.mu.Lock()
	n := len(m.heard)
	m.mu.Unlock()
	out.mu.Lock()
	defer out.mu.Unlock()
	loud := 0
	for _, v := range out.got {
		if v == 1000 {
			loud++
		}
	}
	if loud != len(e) || len(out.got) < 45*piece || out.got[len(out.got)-1] != 0 || n < 40 {
		t.Error(loud, len(out.got)/piece, n)
	}
}

// Chimes and voices are told from music, at the moment they are heard: the intercom waits for them.
func TestSaid(t *testing.T) {
	m, mix, out := &Mixer{}, make([]float32, piece), make([]int16, piece)
	music := &stream{buf: make(chan []int16, 4), stop: make(chan struct{}), gain: 1}
	loud := make([]int16, piece)
	for i := range loud {
		loud[i] = 5000
	}
	music.buf <- loud
	music.buf <- loud
	m.music = music
	at := time.Now()
	for i := range 2 {
		if i == 1 {
			m.effects = append(m.effects, Heard)
		}
		m.remember(out, at.Add(time.Duration(i)*20*time.Millisecond), m.fill(mix))
	}
	if first, then := m.Said(at.Add(20*time.Millisecond)), m.Said(at.Add(40*time.Millisecond)); first != 0 || then < 500 {
		t.Error(first, then)
	}
}
