package voice

import "testing"

// What is fed is heard on top of the room, once, and never wraps around when it is loud.
func TestFeed(t *testing.T) {
	var e Engine
	e.Feed([]int16{100, 32000, -32000})
	b := []int16{1, 2000}
	e.feed(b)
	if b[0] != 101 || b[1] != 32767 {
		t.Error(b)
	}
	b = []int16{-2000, 7}
	e.feed(b)
	if b[0] != -32768 || b[1] != 7 {
		t.Error(b)
	}
	e.feed(b)
	if b[1] != 7 {
		t.Error("it is heard twice")
	}
}
