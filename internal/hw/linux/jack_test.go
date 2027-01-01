package linux

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestJack(t *testing.T) {
	f := filepath.Join(t.TempDir(), "state")
	put := func(s string) {
		if err := os.WriteFile(f, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put("0\n")
	j := &Jack{State: f, Plugged: []Knob{{Name: "in"}}, Unplugged: []Knob{{Name: "out"}}}
	s := &speaker{before: []Knob{{Name: "before"}}, jack: j}
	got := make(chan string, 5)
	go s.watch(j, time.Millisecond, func(k []Knob) { got <- k[0].Name })
	time.Sleep(10 * time.Millisecond)
	put("2\n")
	if g := <-got; g != "in" {
		t.Error(g)
	}
	put("0\n")
	if g := <-got; g != "before" {
		t.Error("nothing plays, but it turned", g)
	}
	s.mu.Lock()
	s.p, s.going = &pcm{}, true
	s.mu.Unlock()
	put("1")
	if g := <-got; g != "in" {
		t.Error(g)
	}
	put("0")
	if g := <-got; g != "out" {
		t.Error(g)
	}
}
