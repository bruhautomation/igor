package hw

import "testing"

func TestWays(t *testing.T) {
	for _, size := range [][2]int{{800, 1280}, {1280, 800}} {
		seen := map[string]bool{}
		for turn := Turn(0); turn < 360; turn += 90 {
			way := turn.Way(size[0], size[1])
			seen[way] = true
			if back, ok := TurnTo(way, size[0], size[1]); !ok || back != turn {
				t.Errorf("%v: %s leads to %d, not %d", size, way, back, turn)
			}
			lies := (turn%180 == 0) == (size[0] > size[1])
			if lies != (way == "landscape" || way == "landscape-flipped") {
				t.Errorf("%v turned by %d is no %s", size, turn, way)
			}
		}
		if len(seen) != 4 {
			t.Errorf("%v has %d ways", size, len(seen))
		}
	}
	if _, ok := TurnTo("auto", 1, 2); ok {
		t.Error("auto is no way of its own")
	}
}
