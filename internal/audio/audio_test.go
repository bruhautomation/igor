package audio

import (
	"bytes"
	"encoding/binary"
	"fmt"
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

func peak(s []int16) (top int) {
	for _, v := range s {
		top = max(top, int(v), -int(v))
	}
	return top
}

// Every key that can be chosen goes down and comes up: at once, shortly, heard on a small speaker, softer coming
// up than going down, and a little different each time.
func TestKeys(t *testing.T) {
	l := Shelf("")
	for _, d := range settings.List {
		if d.Key != "sound.tap" {
			continue
		}
		d.Options = slices.DeleteFunc(slices.Clone(d.Options), func(o settings.Option) bool { return o.Value == settings.AsTheme || o.Value == "none" })
		for _, now := range d.Was {
			if l.Press(now, 0, 1) == nil {
				t.Errorf("an old choice has become %q", now)
			}
		}
		for _, o := range d.Options {
			takes := l.takes(o.Value)
			if len(takes) < 8 {
				t.Errorf("%s: only %d takes", o.Name, len(takes))
				continue
			}
			for i, s := range takes {
				top, early := peak(s), peak(s[:2*hw.Rate/50])
				if top < 1000 || top > 20000 || early < top/2 {
					t.Errorf("%s, take %d: %d at the loudest, %d in the first 20 ms", o.Name, i, top, early)
				}
				if i > 1 && slices.Equal(s, takes[i-2]) {
					t.Errorf("%s sounds like a machine", o.Name)
				}
			}
			body, click := share(takes[0], 200, 1000), share(takes[0], 1000, 12000)
			t.Logf("%s: %d takes, %.0f%% body, %.0f%% click", o.Name, len(takes)/2, 100*body, 100*click)
			if body+click < .5 {
				t.Errorf("%s would be lost on a small speaker", o.Name)
			}
			if peak(l.Press(o.Value, 0, .4)) >= peak(takes[0])*8/10 {
				t.Errorf("%s is not softer when touched softly", o.Name)
			}
			if up := l.Release("same", o.Value); up == nil || l.Release(o.Value, "") == nil {
				t.Errorf("%s does not come up", o.Name)
			}
		}
	}
	if l.Press("nonsense", 0, 1) != nil || l.Release("none", "clicky") != nil || l.Release("same", "own-0123456789") != nil {
		t.Error("nothing sounds")
	}
}

// Every choice there is has a sound, one that can be heard and does not go on for ever.
func TestSounds(t *testing.T) {
	l := Shelf("")
	n := 0
	for _, d := range settings.List {
		if d.Sound != settings.Tone && d.Sound != settings.Loop {
			continue
		}
		n++
		for _, o := range d.Options {
			if o.Value == "none" || o.Value == "home" || o.Value == "tap" || o.Value == settings.AsTheme {
				continue
			}
			s := l.Sound(o.Value)
			b, kind := l.File(o.Value)
			most := 4 * time.Second
			if d.Sound == settings.Loop {
				most = Longest
			}
			if top, long := peak(s), Long(s); top < 1500 || top > 32000 || long < 40*time.Millisecond || long > most || len(b) == 0 || kind == "" {
				t.Errorf("%s, %s: %d at the loudest, %v, %q", d.Key, o.Name, top, long, kind)
			}
		}
		if is, _ := d.Default.(string); !slices.ContainsFunc(d.Options, func(o settings.Option) bool { return o.Value == is }) {
			t.Errorf("%s begins with %q, which is no choice", d.Key, is)
		}
	}
	if n < 15 {
		t.Errorf("only %d moments have a sound", n)
	}
	if b, _ := l.File("../keys/clicky"); b != nil {
		t.Error("a file from elsewhere")
	}
}

// The owner's own are kept, found again, named anew and let go.
func TestOwn(t *testing.T) {
	dir := t.TempDir()
	l := Shelf(dir)
	s := make([]int16, 2*hw.Rate/5)
	for i := range s {
		s[i] = int16(8000 * math.Sin(float64(i/2)*2*math.Pi*600/hw.Rate))
	}
	const id = "own-0123456789"
	for _, c := range []struct {
		id, name string
		b        []byte
	}{{"../x", "X", Wav(s)}, {"wake", "X", Wav(s)}, {id, "", Wav(s)}, {id, "X", []byte("RIFFnonsense")}, {id, "X", []byte("fLaC")}, {id, "X", nil}} {
		if l.Learn(c.id, c.name, c.b) == nil {
			t.Errorf("%s, %q was taken in", c.id, c.name)
		}
	}
	if err := l.Learn(id, "Ding", Wav(s)); err != nil {
		t.Fatal(err)
	}
	if err := l.Learn(id, "Dong", nil); err != nil {
		t.Fatal(err)
	}
	l = Shelf(dir)
	if l.Own()[id] != "Dong" || len(l.Sound(id)) < len(s)-100 || len(l.Loop(id)) <= len(l.Sound(id)) {
		t.Error("it was not kept:", l.Own())
	}
	if l.Press(id, 0, .5) == nil || l.Both(id) == nil || l.Release(id, "") == nil {
		t.Error("it cannot be a key")
	}
	if err := l.Forget(id); err != nil || l.Sound(id) != nil || len(Shelf(dir).Own()) != 0 {
		t.Error("it is still there", err)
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

// Every theme has a sound for everything that can have one, no two themes have the same, and all are about as loud
// as each other on a small speaker, so that another theme never comes as a shock.
func TestThemes(t *testing.T) {
	l := Shelf("")
	loud := func(s []int16, ms int) float64 { // the loudest stretch, above 350 Hz
		k, y, was, most, sum := math.Exp(-2*math.Pi*350/hw.Rate), 0., 0., 0., 0.
		n := hw.Rate * ms / 1000
		q := make([]float64, len(s)/2)
		for i := range q {
			v := float64(s[2*i]) / 32768
			y = k * (y + v - was)
			was = v
			q[i] = y * y
			if sum += q[i]; i >= n {
				sum -= q[i-n]
			}
			most = max(most, sum/float64(n))
		}
		return math.Sqrt(most)
	}
	for _, d := range settings.List {
		if d.Sound == "" || d.Sound == settings.Theme || d.Sound == settings.Release {
			continue
		}
		low, high, seen := math.Inf(1), 0., map[string]bool{}
		for _, th := range settings.Themes {
			id := th.Value + "-" + settings.Part(d.Key)
			if !slices.ContainsFunc(d.Options, func(o settings.Option) bool { return o.Value == id }) {
				t.Errorf("%s cannot be chosen for %s", id, d.Key)
			}
			var s []int16
			ms := 100
			switch d.Sound {
			case settings.Press, settings.Notch, settings.Swipe:
				ms = 10
				s = l.Press(id, 0, 1)
				if n := len(l.takes(id)); n < 4 {
					t.Errorf("%s: only %d takes", id, n)
				} else if slices.Equal(l.Press(id, 0, 1), l.Press(id, 1, 1)) {
					t.Errorf("%s: every key sounds the same", id)
				} else {
					for which := range 9 { // one key keeps its sound, down and up, whatever was pressed before it
						down, up := l.Press(id, which, 1), l.Release("same", id)
						l.Press(id, which+1, 1)
						if !slices.Equal(down, l.Press(id, which, 1)) || !slices.Equal(up, l.Release("same", id)) {
							t.Errorf("%s: key %d does not keep its sound", id, which)
						}
					}
				}
				if len(l.Both(id)) <= len(s)/2 {
					t.Errorf("%s cannot be tried", id)
				}
			case settings.Loop:
				if s = l.Loop(id); len(s) > 0 && Long(s) < time.Second {
					t.Errorf("%s leaves no rest between its rounds", id)
				}
			default:
				if s = l.Sound(id); Long(s) > 3*time.Second {
					t.Errorf("%s takes %v", id, Long(s))
				}
			}
			if len(s) == 0 {
				t.Errorf("there is no %s", id)
				continue
			}
			if p := peak(s); p > 30000 {
				t.Errorf("%s is close to clipping: %d", id, p)
			}
			if h := fmt.Sprint(s[:min(len(s), 4000)]); seen[h] {
				t.Errorf("%s is like another theme's", id)
			} else {
				seen[h] = true
			}
			v := loud(s, ms)
			low, high = min(low, v), max(high, v)
		}
		if t.Logf("%s: %.3f to %.3f loud", d.Key, low, high); high > 1.8*low {
			t.Errorf("%s is from %.3f to %.3f loud", d.Key, low, high)
		}
	}
	for _, th := range settings.Themes {
		if s := l.Taste(th.Value); Long(s) < 3*time.Second || Long(s) > 6*time.Second {
			t.Errorf("the taste of %s takes %v", th.Name, Long(s))
		}
		if s := l.Release("same", th.Value+"-press"); s == nil {
			t.Errorf("%s does not come up again", th.Name)
		}
	}
	if l.Release("same", "felt-notch") != nil {
		t.Error("a notch came up again")
	}
}
