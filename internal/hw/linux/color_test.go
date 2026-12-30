package linux

import "testing"

func TestColorLux(t *testing.T) {
	// the same light has to come out the same at every amplification
	a, b := colorLux(9200, 2500, 3500, 3200, 16, .278), colorLux(36800, 10000, 14000, 12800, 64, .278)
	if a < 100 || a > 1000 || a-b > .01 || b-a > .01 {
		t.Error(a, b)
	}
	if colorLux(0, 0, 0, 0, 1, .278) != 0 || colorLux(1, 1, 1, 90, 1, .278) != 0 || colorLux(1, 1, 1, 1, 1, 0) != 0 {
		t.Error("darkness has to be 0")
	}
	gains := []float64{1, 4, 16, 64}
	for _, c := range [][3]float64{{60000, 16, 4}, {100, 16, 64}, {20000, 16, 16}, {65535, 1, 1}, {0, 64, 64}, {5, 3, 3}} {
		if g := gainFor(c[0], c[1], gains); g != c[2] {
			t.Error(c, g)
		}
	}
}
