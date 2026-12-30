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

func TestFrame(t *testing.T) {
	green := [3]uint8{80, 220, 160}
	for _, n := range []int{0, 1, 7, 12, 24} {
		for _, p := range []voice.Phase{voice.Idle, voice.Listening, voice.Thinking, voice.Replying} {
			for at := 0.; at < 3; at += .1 {
				if f, wait := Frame(State{Phase: p, Color: green, Bright: 1}, -1, at, .5, n); len(f) != n || n > 0 && (wait == still) != (p == voice.Idle) {
					t.Fatalf("%d lights, phase %v: %d of them, still %v", n, p, len(f), wait == still)
				}
			}
		}
	}
	idle, _ := Frame(State{Color: green, Bright: 1}, -1, 0, 0, 12)
	if lit(idle) != 0 {
		t.Error("they are lit with nothing to say")
	}
	for v, want := range map[float64]int{0: 0, .5: 6, 1: 12} {
		if f, _ := Frame(State{Color: green, Bright: 1}, v, 0, 0, 12); lit(f) != want {
			t.Errorf("volume %v lights %d, not %d", v, lit(f), want)
		}
	}
	// Turned off, they still say that the microphone is, and that something rings.
	if f, _ := Frame(State{Muted: true}, -1, 0, 0, 12); lit(f) != 12 || f[0][0] <= f[0][1] {
		t.Errorf("a closed microphone shows %v", f[0])
	}
	if f, _ := Frame(State{Ringing: true, Color: green}, -1, 0, 0, 12); lit(f) != 12 {
		t.Error("an alarm is not to be seen")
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
	l.Is(func(s *State) { s.Bright, s.Color, s.Phase = 1, [3]uint8{0, 255, 0}, voice.Thinking })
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
