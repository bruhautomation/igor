package kin

import (
	"context"
	"math"
	"strings"
	"sync"
	"testing"
	"time"
)

// house makes n devices that know each other, all on this machine.
func house(t *testing.T, n int) []*Kin {
	t.Helper()
	ctx, stop := context.WithCancel(context.Background())
	t.Cleanup(stop)
	var all []*Kin
	var peers []Peer
	for i := range n {
		id := string(rune('a' + i))
		k, err := Open(t.TempDir(), id, "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, k)
		peers = append(peers, Peer{ID: id, Name: "Device " + id, Room: "Room " + id, Address: k.conn.LocalAddr().String(), Mic: true, Speaker: true})
	}
	for _, k := range all {
		if err := k.Told(House{Key: strings.Repeat("5a", 32), Peers: peers}); err != nil {
			t.Fatal(err)
		}
		k.Call.Ask = func(all bool) Answer {
			if all {
				return AtOnce
			}
			return Ask
		}
		go k.Run(ctx)
	}
	return all
}

func until(t *testing.T, what string, f func() bool) {
	t.Helper()
	for range 400 {
		if f() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("it did not happen: " + what)
}

func TestOneAnswers(t *testing.T) {
	all := house(t, 3)
	for round, s := range [][3]float64{{20, 31, 12}, {9, 9, 9}, {30, 2, 29.9}} {
		won := []int{}
		var out [3]<-chan bool
		for i, k := range all { // they do not hear it at the same moment
			out[i] = k.Claim(s[i])
			time.Sleep(60 * time.Millisecond)
		}
		for i, c := range out {
			if <-c {
				won = append(won, i)
			}
		}
		if want := []int{1, 0, 0}[round]; len(won) != 1 || won[0] != want {
			t.Errorf("of %v, %v answer", s, won)
		}
		time.Sleep(1700 * time.Millisecond)
	}
	// One that hears it only after another has begun to answer stays silent.
	if !<-all[0].Claim(5) || <-all[1].Claim(50) {
		t.Error("the late one answered too")
	}
}

func TestAloneOrStranger(t *testing.T) {
	k, err := Open(t.TempDir(), "x", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	if k.Claim(1) != nil {
		t.Error("there is nobody to ask")
	}
	all := house(t, 2)
	_ = all[1].Told(House{Key: strings.Repeat("11", 32), Peers: all[1].now().Peers})
	a, b := all[0].Claim(5), all[1].Claim(9)
	if !<-a || !<-b {
		t.Error("another house's key was listened to")
	}
	var h heard
	if !h.fresh(100) || h.fresh(100) || !h.fresh(99) || !h.fresh(uint64(time.Hour)) || h.fresh(98) {
		t.Error("a message counts once, and an old one not at all")
	}
}

func TestCall(t *testing.T) {
	all := house(t, 3)
	a, b, c := all[0].Call, all[1].Call, all[2].Call
	got := make(chan float64, 1000)
	var once sync.Once // the first call is listened to
	b.Voice = func(read func([]float32) (int, error), _ func()) {
		go func() {
			f := make([]float32, frame)
			for {
				n, err := read(f)
				if err != nil {
					once.Do(func() { close(got) })
					return
				}
				sum := 0.
				for _, v := range f[:n] {
					sum += math.Abs(float64(v))
				}
				select {
				case got <- sum / float64(n):
				default:
				}
			}
		}()
	}
	p, ok := all[0].Peer("room B")
	if !ok {
		t.Fatal("it is not found by its room")
	}
	a.Start(p)
	until(t, "it rings", func() bool { return b.State().Phase == Ringing && b.State().With.ID == "a" })
	c.Start(Peer{ID: "b", Name: "Device b", Address: p.Address})
	until(t, "a second call is refused", func() bool { return c.State().Note == "Device b is busy" })
	b.Accept()
	until(t, "they talk", func() bool { return a.State().Phase == Talking && b.State().Phase == Talking })
	s := make([]int16, frame)
	for i := range s {
		s[i] = int16(1000 * (1 - i/16%2*2)) // 500 a second
	}
	for range calm + 10 { // the chimes come first
		a.Say(s, s, 0)
		time.Sleep(5 * time.Millisecond)
	}
	until(t, "what is said comes, and louder", func() bool { return <-got > 1000 })
	a.End()
	until(t, "both hang up", func() bool { return a.State().Phase == Off && b.State().Phase == Off })
	for range got { // the voice ends too
	}

	a.Everyone()
	until(t, "everyone hears", func() bool { return b.State().Phase == Hearing && c.State().Phase == Hearing })
	c.End() // one has enough of it, and is not asked again
	time.Sleep(1200 * time.Millisecond)
	if c.State().Phase != Off || b.State().Phase != Hearing || a.State().Phase != Telling {
		t.Error("one that stops listening is not the end of it")
	}
	a.End()
	until(t, "it ends", func() bool { return b.State().Phase == Off })

	b.Ask = func(bool) Answer { return Never }
	a.Start(p)
	until(t, "it is refused", func() bool { return a.State().Note == "Device b did not answer" })
}

func TestQueueKeepsUp(t *testing.T) {
	q := &queue{more: make(chan struct{}, 1), over: make(chan struct{})}
	for range 50 {
		q.put(make([]float32, frame))
	}
	if len(q.wait) > most {
		t.Errorf("%d wait; the voice lags", len(q.wait))
	}
}

func TestAsked(t *testing.T) {
	k := &Kin{}
	k.house.Peers = []Peer{{ID: "a", Name: "Vizio 2", Room: "Kitchen", Speaker: true}, {ID: "b", Name: "Dot", Room: "Living Room", Speaker: true}, {ID: "c", Name: "Quiet", Room: "Attic"}}
	for said, want := range map[string]string{"Call the kitchen.": "a", "talk to vizio two": "a", "Please call the living room": "b", "intercom Dot, please": "b", "Talk to everyone!": "everyone",
		"intercom": "", "call mom": "-", "Turn on the kitchen": "-", "call the attic": "-", "call": "-", "": "-"} {
		who, is := k.Asked(said)
		if !is {
			who = "-"
		}
		if who != want {
			t.Errorf("%q is for %q", said, who)
		}
	}
}
