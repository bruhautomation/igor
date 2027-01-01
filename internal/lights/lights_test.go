package lights

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/voice"
)

func lit(f [][3]uint8) (n int) {
	for _, c := range f {
		if c != [3]uint8{} {
			n++
		}
	}
	return n
}

// dressed is a state with every style set.
func dressed(show string, c [3]uint8) State {
	y := Style{show, c}
	return State{Color: c, Bright: 1, Dim: 1, Listen: y, Think: y, Reply: y, Ring: y, Mute: Style{"all", [3]uint8{255, 24, 12}}, Idle: Style{Show: "off"}}
}

func TestFrame(t *testing.T) {
	green := [3]uint8{80, 220, 160}
	// Every movement is seen at some time, on any number of lights, and never brighter than its color.
	for _, show := range []string{"gather", "voice", "breathe", "spin", "wave", "sparkle", "pulse", "flash", "steady"} {
		for _, n := range []int{0, 1, 7, 12, 24} {
			for _, p := range []voice.Phase{voice.Listening, voice.Thinking, voice.Replying} {
				seen := false
				for at := 0.; at < 3; at += .1 {
					s := dressed(show, green)
					s.Phase = p
					f, wait := Frame(s, -1, at, .5, n)
					if len(f) != n || n > 0 && (wait == still) != (show == "steady") {
						t.Fatalf("%s, %d lights: %d of them, still %v", show, n, len(f), wait == still)
					}
					for _, c := range f {
						seen = seen || c[1] > 60
						if c[0] > green[0] || c[1] > green[1] || c[2] > green[2] {
							t.Fatalf("%s: %v is more than %v", show, c, green)
						}
					}
				}
				if !seen && n > 0 {
					t.Errorf("%s on %d lights is not to be seen", show, n)
				}
			}
		}
	}
	idle, wait := Frame(dressed("spin", green), -1, 0, 0, 12)
	if lit(idle) != 0 || wait != still {
		t.Error("they are lit with nothing to say")
	}
	for v, want := range map[float64]int{0: 0, .5: 6, 1: 12} {
		if f, _ := Frame(dressed("spin", green), v, 0, 0, 12); lit(f) != want {
			t.Errorf("volume %v lights %d, not %d", v, lit(f), want)
		}
	}
	// Turned off, they still say that the microphone is, and that something rings.
	off := dressed("pulse", green)
	off.Bright, off.Muted, off.Lost = 0, true, true
	if f, _ := Frame(off, -1, 0, 0, 12); lit(f) != 12 || f[0][0] <= f[0][1] {
		t.Errorf("a closed microphone shows %v", f[0])
	}
	off.Mute.Show = "front"
	if f, _ := Frame(off, -1, 0, 0, 12); lit(f) != 1 || lit(f[:1]) != 1 {
		t.Errorf("one light for a closed microphone is %v", f)
	}
	off.Ringing = true
	if f, _ := Frame(off, -1, 0, 0, 12); lit(f) != 12 {
		t.Error("an alarm is not to be seen")
	}
	off.Muted, off.Ringing, off.Idle.Show = false, false, "rainbow"
	if f, _ := Frame(off, -1, 0, 0, 12); lit(f) != 0 {
		t.Error("they glow though they are turned off")
	}
	off.Bright = 1
	if f, _ := Frame(off, -1, 0, 0, 12); lit(f) != 1 {
		t.Error("Home Assistant being away is not shown")
	}
	off.Lost = false
	f, _ := Frame(off, -1, 0, 0, 12)
	if lit(f) != 12 || f[0] == f[4] || f[4] == f[8] {
		t.Errorf("all colors are %v", f)
	}
}

type ring struct {
	mu  sync.Mutex
	n   int
	was [][3]uint8
}

func (r *ring) Count() int { return 12 }
func (r *ring) Set(c [][3]uint8) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.n++
	r.was = append([][3]uint8(nil), c...)
	return nil
}
func (r *ring) seen() (int, int) { r.mu.Lock(); defer r.mu.Unlock(); return r.n, lit(r.was) }

func TestRun(t *testing.T) {
	r := &ring{}
	l := &Lights{Ring: r, Level: func() float64 { return .5 }}
	l.Setup()
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan bool)
	go func() { l.Run(ctx); close(done) }()
	time.Sleep(60 * time.Millisecond)
	if n, _ := r.seen(); n > 1 {
		t.Errorf("set %d times while nothing happened", n)
	}
	l.Is(func(s *State) { *s = dressed("spin", [3]uint8{0, 255, 0}); s.Phase = voice.Thinking })
	time.Sleep(200 * time.Millisecond)
	if n, on := r.seen(); n < 4 || on == 0 {
		t.Errorf("thinking: %d frames, %d lit", n, on)
	}
	stop()
	<-done
	if _, on := r.seen(); on != 0 {
		t.Error("they stay on after the end")
	}
}

// The start goes on until the device is ready, ends by itself, and gives way to whatever there is to say.
func TestStart(t *testing.T) {
	color := [3]uint8{14, 240, 120}
	now := time.Now()
	begin := func(ago time.Duration) (*Lights, State) {
		l := &Lights{}
		l.Setup()
		l.Start(now.Add(-ago))
		s := dressed("steady", color)
		return l, s
	}
	l, s := begin(20 * time.Second)
	if f := l.starting(now, s, false, 12); lit(f) < 10 {
		t.Errorf("after 20 s it shows %v", f)
	}
	l.ready = now
	if f := l.starting(now.Add(1400*time.Millisecond), s, false, 12); lit(f) != 12 {
		t.Errorf("when it is ready it shows %v", f)
	}
	if l.starting(now.Add(3*time.Second), s, false, 12) != nil || l.starting(now, s, false, 12) != nil {
		t.Error("it does not end, or begins again")
	}
	for what, change := range map[string]func(*State){
		"a conversation":      func(s *State) { s.Phase = voice.Listening },
		"an alarm":            func(s *State) { s.Ringing = true },
		"microphones off":     func(s *State) { s.Muted = true },
		"lights that are off": func(s *State) { s.Bright = 0 },
	} {
		l, s := begin(20 * time.Second)
		change(&s)
		if l.starting(now, s, false, 12) != nil {
			t.Errorf("%s: it still shows the start", what)
		}
	}
	if l, s := begin(20 * time.Second); l.starting(now, s, true, 12) != nil {
		t.Error("it hides the volume")
	}
	if l, s := begin(76 * time.Second); lit(l.starting(now, s, false, 12)) == 0 || l.starting(now.Add(3*time.Second), s, false, 12) != nil {
		t.Error("nothing gets ready, and it does not end")
	}
	l = &Lights{}
	l.Setup()
	if l.starting(now, s, false, 12) != nil {
		t.Error("a program that begins anew shows a start")
	}
}
