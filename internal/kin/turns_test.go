package kin

import (
	"math"
	"math/rand"
	"testing"

	"github.com/bruhautomation/openigor/internal/audio"
	"github.com/bruhautomation/openigor/internal/third_party/aec"
)

// A house without devices: rooms with walls, speakers that are late, microphones that clip. It goes the
// same way each time, and much faster than a real one.

const (
	second = 16000
	lag    = 5 // pieces from writing to hearing
	travel = 3 // pieces a message takes and waits
)

// path is the way of a sound through a room: straight, and by the walls, half a second long.
type path struct {
	at   []int
	gain []float64
}

func way(r *rand.Rand, gain float64, delay int) path {
	p := path{at: []int{delay}, gain: []float64{gain}}
	for range 40 {
		d := 40 + r.Intn(7000)
		p.at = append(p.at, delay+d)
		p.gain = append(p.gain, gain*.3*r.NormFloat64()*math.Exp(-6.9*float64(d)/(.45*second)))
	}
	return p
}

type machine struct {
	line   line
	old    bool // as it was: all is sent, and all is played
	echo   *aec.Freq
	out    [][]float64 // to be heard, by piece
	spoken []float64   // all its speaker gave
	sent   []float64
	inbox  [][]float32
	told   []float64 // with each of them, how clearly the other hears somebody; 0 is nothing
}

type world struct {
	r     *rand.Rand
	all   []*machine
	ways  map[[2]int]path // from a speaker to a microphone
	talk  [][]float64     // what is said at each microphone, by sample
	noise float64
	one   bool // only the first is heard
	t     int
}

func newWorld(old, one bool, n int) *world {
	w := &world{r: rand.New(rand.NewSource(4)), ways: map[[2]int]path{}, noise: 12, one: one}
	for i := range n {
		m := &machine{old: old}
		m.echo, _ = aec.NewFreq(1536, second)
		m.line.begin(i == 0, one && i > 0)
		m.line.here.floor = 15
		for range lag {
			m.out = append(m.out, make([]float64, frame))
		}
		for j := range audio.Heard[:len(audio.Heard)/6] { // the chime, at 16 kHz
			if j%frame == 0 {
				m.out = append(m.out, make([]float64, frame))
			}
			m.out[lag+j/frame][j%frame] = float64(audio.Heard[6*j])
		}
		w.all = append(w.all, m)
		w.talk = append(w.talk, nil)
	}
	return w
}

// run goes on for some time.
func (w *world) run(pieces int) {
	for range pieces {
		for _, m := range w.all { // what is heard now
			if len(m.out) == 0 {
				m.out = append(m.out, make([]float64, frame))
			}
			for _, v := range m.out[0] {
				m.spoken = append(m.spoken, 30000*math.Tanh(v/30000)) // a small speaker bends
			}
			m.out = m.out[1:]
		}
		for i, m := range w.all {
			mic, ref := make([]int16, frame), make([]int16, frame)
			for k := range mic {
				at := w.t*frame + k
				v := w.noise * w.r.NormFloat64()
				if at < len(w.talk[i]) {
					v += w.talk[i][at]
				}
				for j, from := range w.all {
					p := w.ways[[2]int{j, i}]
					for n, d := range p.at {
						if at >= d {
							v += p.gain[n] * from.spoken[at-d]
						}
					}
				}
				mic[k] = int16(max(min(v, 32767), -32768))
				ref[k] = int16(m.spoken[at])
			}
			in, _ := m.echo.Process(mic, ref)
			s := in
			if !m.old {
				s = m.line.say(in, mic, loudness(ref))
			}
			f := make([]float32, frame)
			for k, v := range s {
				f[k] = float32(v)
				m.sent = append(m.sent, float64(v))
			}
			how, tells := m.line.tells()
			if !tells || w.one {
				how = 0
			}
			for j, to := range w.all {
				if j != i && (!w.one || i == 0) {
					to.told = append(to.told, how)
					to.inbox = append(to.inbox, append([]float32(nil), f...))
				}
			}
		}
		for _, m := range w.all {
			if len(m.inbox) == 0 {
				continue
			}
			f := m.inbox[0]
			if m.told[0] > 0 {
				m.line.hears(m.told[0])
			}
			m.inbox, m.told = m.inbox[1:], m.told[1:]
			if !m.old {
				m.line.hear(f, false)
			}
			for len(m.out) < lag+travel {
				m.out = append(m.out, make([]float64, frame))
			}
			for k, v := range f {
				m.out[len(m.out)-1][k] += float64(v)
			}
		}
		w.t++
	}
}

// speech is a made-up voice: a buzz that wanders, through a mouth that moves, in syllables and words.
func speech(seed int64, long, loud float64) []float64 {
	r := rand.New(rand.NewSource(seed))
	out := make([]float64, int(long*second))
	turn, pitch := 0., 90+100*r.Float64()
	f := [3]float64{500, 1500, 2500}
	var y [3][2]float64
	for i := 0; i < len(out); {
		n := int((.12 + .14*r.Float64()) * second)
		to := [3]float64{250 + 600*r.Float64(), 900 + 1300*r.Float64(), 2300 + 800*r.Float64()}
		up, hiss, quiet := pitch*(.85+.3*r.Float64()), r.Float64() < .25, r.Float64() < .15
		for k := 0; k < n && i < len(out); k++ {
			turn += pitch / second
			pitch += (up - pitch) / 2000
			x := .02 * r.NormFloat64()
			if hiss {
				x = .15 * r.NormFloat64()
			} else if turn >= 1 {
				x += 2
			}
			turn -= math.Floor(turn)
			sum := 0.
			for j := range f {
				f[j] += (to[j] - f[j]) / 800
				q := math.Exp(-math.Pi * 90 / second)
				v := (1-q)*x*8 + 2*q*math.Cos(2*math.Pi*f[j]/second)*y[j][0] - q*q*y[j][1]
				y[j][1], y[j][0] = y[j][0], v
				sum += v
			}
			if quiet {
				sum = 0
			}
			out[i] = sum * math.Sin(math.Pi*(float64(k)+.5)/float64(n))
			i++
		}
	}
	sum := 0.
	for _, v := range out {
		sum += v * v
	}
	g := loud / math.Sqrt(sum/float64(len(out)))
	for i := range out {
		out[i] *= g
	}
	return out
}

func rmsOf(s []float64) float64 {
	sum := 0.
	for _, v := range s {
		sum += v * v
	}
	return math.Sqrt(sum / float64(max(len(s), 1)))
}

// say puts words at a microphone from a moment on.
func (w *world) say(who int, at float64, s []float64) {
	from := int(at * second)
	if n := from + len(s) - len(w.talk[who]); n > 0 {
		w.talk[who] = append(w.talk[who], make([]float64, n)...)
	}
	for i, v := range s {
		w.talk[who][from+i] += v
	}
}

// arrives compares what was said from a moment on with what a speaker gave: how alike it is, and how loud.
func arrives(said []float64, at float64, spoken []float64) (like, level float64) {
	var r rumble // it goes out without its lowest tones, and is compared like that
	b := make([]int16, len(said))
	for i, v := range said {
		b[i] = int16(v)
	}
	said = make([]float64, len(b))
	for i, v := range r.off(b) {
		said[i] = float64(v)
	}
	from := int(at * second)
	for d := 0; d < second/2; d += 2 {
		var ab, aa, bb float64
		for i := 0; i < len(said); i += 5 {
			if j := from + d + i; j < len(spoken) {
				ab += said[i] * spoken[j]
				aa += said[i] * said[i]
				bb += spoken[j] * spoken[j]
			}
		}
		if c := ab / math.Sqrt(aa*bb+1); c > like {
			like, level = c, math.Sqrt(bb/aa)
		}
	}
	return
}

func between(s []float64, from, to float64) []float64 {
	return s[int(from*second):min(int(to*second), len(s))]
}

func (w *world) apart(coupling float64) {
	for i := range w.all {
		w.ways[[2]int{i, i}] = way(w.r, coupling, 40)
	}
}

func (w *world) together(a, b int, gain float64) {
	w.ways[[2]int{a, b}] = way(w.r, gain, 90)
	w.ways[[2]int{b, a}] = way(w.r, gain, 90)
}

// Two rooms: what one says comes to the other well, in turn, and neither the chime nor an echo does.
func TestTwoRooms(t *testing.T) {
	t.Parallel()
	for _, coupling := range []float64{.3, 1.6} {
		for _, old := range []bool{true, false} {
			w := newWorld(old, false, 2)
			w.apart(coupling)
			a, b := speech(1, 3, 900), speech(2, 3, 900)
			w.say(0, 1.5, a)
			w.say(1, 5.2, b)
			w.run(11 * 50)
			likeA, levelA := arrives(a, 1.5, w.all[1].spoken)
			likeB, levelB := arrives(b, 5.2, w.all[0].spoken)
			chime := max(rmsOf(between(w.all[0].sent, 0, 1.3)), rmsOf(between(w.all[1].sent, 0, 1.3)))
			rest := max(rmsOf(between(w.all[0].spoken, 9.5, 11)), rmsOf(between(w.all[1].spoken, 9.5, 11)))
			t.Logf("coupling %.1f old %v: A %.2f at %.2f, B %.2f at %.2f, chime sent %.0f, left in the silence %.0f", coupling, old, likeA, levelA, likeB, levelB, chime, rest)
			if old {
				if coupling > 1 && chime < 100 {
					t.Error("the old way is said to send the chime")
				}
				continue
			}
			if likeA < .9 || likeB < .9 || levelA < .85 || levelB < .85 || chime > 0 || rest > 5 {
				t.Error("it does not come through as it should")
			}
		}
	}
}

// One room: each microphone hears the other's speaker.
func TestOneRoom(t *testing.T) {
	t.Parallel()
	for _, gain := range []float64{.7, 1.5, 3} {
		for _, old := range []bool{true, false} {
			w := newWorld(old, false, 2)
			w.apart(1.2)
			w.together(0, 1, gain)
			a, b := speech(1, 3, 700), speech(2, 3, 700)
			for i, share := range []float64{1, .5} { // both hear both
				w.say(i, 1.5, scaled(a, share))
				w.say(1-i, 6.2, scaled(b, share))
			}
			w.run(13 * 50)
			top, rest := 0., 0.
			for _, m := range w.all {
				top = max(top, rmsOf(between(m.spoken, 3.5, 9.5)))
				rest = max(rest, rmsOf(between(m.spoken, 11, 13)))
			}
			t.Logf("gain %.1f old %v: loud %.0f, left in the silence %.0f", gain, old, top, rest)
			if old && gain > 1 && rest < 5000 {
				t.Error("the old way is said to howl")
			}
			if !old && (rest > 5 || top > 6000) {
				t.Error("it howls")
			}
		}
	}
}

func scaled(s []float64, g float64) []float64 {
	out := make([]float64, len(s))
	for i, v := range s {
		out[i] = v * g
	}
	return out
}

// One speaks to all: the second stands in the same room, the third does not and is to hear it well.
func TestEveryoneInEarshot(t *testing.T) {
	t.Parallel()
	for _, deaf := range []bool{false, true} { // the microphone of the one in earshot
		for _, old := range []bool{true, false} {
			w := newWorld(old, true, 3)
			w.apart(1)
			w.together(0, 1, 2)
			a := speech(3, 5, 800)
			w.say(0, 1.2, a)
			if !deaf {
				w.say(1, 1.2, scaled(a, .4))
			}
			w.run(9 * 50)
			like, level := arrives(a[2*second:], 3.2, w.all[2].spoken)
			chime := rmsOf(between(w.all[0].sent, 0, .9))
			rest := rmsOf(between(w.all[2].spoken, 7.7, 9))
			t.Logf("deaf %v old %v: %.2f at %.2f, chime sent %.0f, left in the silence %.0f", deaf, old, like, level, chime, rest)
			if old && rest < 5000 {
				t.Error("the old way is said to howl")
			}
			if !old && (rest > 5 || chime > 0 || like < .6 || level > 3) {
				t.Error("it does not come through as it should")
			}
		}
	}
}

// Where a television never stops at one end, the other end still gets a word in.
func TestWordIn(t *testing.T) {
	t.Parallel()
	for _, c := range [][2]float64{{.3, 1000}, {.8, 1900}, {.8, 2500}, {1.6, 4000}} { // how loud the speaker is at its own microphone, and the voice
		w := newWorld(false, false, 2)
		w.apart(c[0])
		w.say(0, 1, speech(5, 13, 500))
		b := speech(6, 3, c[1])
		w.say(1, 8, b)
		took := 0
		for range 7*50 + 45 { // nobody speaks there yet: what is left of the echo is no voice
			if w.run(1); w.all[1].line.mine {
				took++
			}
		}
		if took > 0 {
			t.Error("it took its own echo for a voice")
		}
		w.run(6*50 + 5)
		like, level := arrives(b, 8, w.all[0].spoken)
		t.Logf("%v: %.2f at %.2f", c, like, level)
		if like < .6 {
			t.Error("nobody can interrupt")
		}
	}
}

// Two that begin at the same moment: one of them has the line, not none, and not both.
func TestAtOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(false, false, 2)
	w.apart(1)
	a, b := speech(1, 3, 900), speech(2, 3, 900)
	w.say(0, 1.5, a)
	w.say(1, 1.52, b)
	w.run(5 * 50)
	like, _ := arrives(a, 1.5, w.all[1].spoken)
	other, _ := arrives(b, 1.52, w.all[0].spoken)
	t.Logf("%.2f and %.2f", like, other)
	if like < .7 {
		t.Error("the first is not heard")
	}
}

// Two rooms with the door open: each device hears a little of the voice in the other room, and of the other's speaker. That
// is no reason to play the call so quietly that nobody understands it.
func TestDoorOpen(t *testing.T) {
	t.Parallel()
	for _, open := range []float64{.02, .05, .1, .2} {
		w := newWorld(false, false, 2)
		w.apart(.8)
		w.together(0, 1, open)
		a, b := speech(1, 6, 500), speech(2, 6, 500)
		w.say(0, 1.5, a)
		w.say(1, 1.5, scaled(a, open))
		w.say(1, 8.5, b)
		w.say(0, 8.5, scaled(b, open))
		w.run(17 * 50)
		there, back := rmsOf(between(w.all[1].spoken, 4, 7.5)), rmsOf(between(w.all[0].spoken, 11, 14.5))
		rest := max(rmsOf(between(w.all[0].spoken, 16.2, 17)), rmsOf(between(w.all[1].spoken, 16.2, 17)))
		t.Logf("open %.2f: %.0f there, %.0f back, left in the silence %.0f", open, there, back, rest)
		if least := map[bool]float64{true: 1000, false: 3 * open * 500}[open < .2]; min(there, back) < least || rest > 5 {
			t.Error("too quiet, or it rings")
		}
	}
}

// However loud somebody is at the microphone, the other end hears them as loud as a reply.
func TestLoudEnough(t *testing.T) {
	t.Parallel()
	for _, loud := range []float64{100, 300, 1000, 4000} {
		w := newWorld(false, false, 2)
		w.apart(.8)
		a := speech(1, 6, loud)
		w.say(0, 1.5, a)
		w.run(9 * 50)
		like, _ := arrives(a[2*second:], 3.5, w.all[1].spoken)
		got := between(w.all[1].spoken, 4, 7.5)
		top := 0.
		for _, v := range got {
			top = max(top, math.Abs(v))
		}
		t.Logf("%.0f at the microphone: %.0f heard, %.0f at most, %.2f alike", loud, rmsOf(got), top, like)
		if l := rmsOf(got); l < 1300 || l > 5000 || like < .85 {
			t.Error("too quiet, too loud, or not the same")
		}
	}
}

// A microphone that hums and hisses gives a voice that is nearly as loud, and gives nothing while nobody speaks.
func TestNoisyMicrophone(t *testing.T) {
	t.Parallel()
	w := newWorld(false, false, 2)
	w.apart(.8)
	w.noise = 110
	hum := make([]float64, 10*second)
	for i := range hum {
		hum[i] = 250 * math.Sin(2*math.Pi*50*float64(i)/second)
	}
	w.say(0, 0, hum)
	for range 500 { // it has listened to the room before
		b := make([]int16, frame)
		for k := range b {
			b[k] = int16(110*w.r.NormFloat64() + 250*math.Sin(2*math.Pi*50*float64(k)/second))
		}
		w.all[0].line.idle(b)
		for k := range b {
			b[k] = int16(110 * w.r.NormFloat64())
		}
		w.all[1].line.idle(b)
	}
	a := speech(1, 5, 900)
	w.say(0, 1.5, a)
	w.run(9 * 50)
	heard, rest := rmsOf(between(w.all[1].spoken, 3, 6)), rmsOf(between(w.all[1].spoken, 7.6, 9))
	t.Logf("%.0f heard, %.0f in the silence", heard, rest)
	if heard < 2000 || rest > 5 {
		t.Error("too quiet, or the noise goes out")
	}
}
