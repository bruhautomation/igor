package surface

import (
	"math"
	"testing"
)

// The plates, keys and holes of the looks for the day are gray, not beige or brown, and can be read.
func TestGray(t *testing.T) {
	for _, name := range []string{"day", "evening", "medium"} {
		k := themes[name]
		for what, c := range map[string]rgb{"plate": k.body, "light edge": k.lip, "dark edge": k.dip, "hole": k.slot, "text": k.txt, "quiet": k.dim, "key": k.key, "key below": k.key2} {
			if c.r > c.b || c.b-c.r > 16 {
				t.Errorf("%s: its %s is %v", name, what, c)
			}
		}
	}
}

// A fader has the color of its lights, and plain white when they do not say.
func TestShine(t *testing.T) {
	a, b := &control{wx: 0}, &control{wx: 1}
	a.Kind, a.Warm, b.Kind, b.Warm = "light", true, "light", true
	x, y, both := shine([]*control{a}), shine([]*control{b}), shine([]*control{a, b})
	if x.b <= y.b || math.Abs(float64(both.b)-(float64(x.b)+float64(y.b))/2) > 1 {
		t.Errorf("%v and %v together are %v", x, y, both)
	}
	b.Warm, a.gone = false, true
	if c := shine([]*control{a, b}); c.r > c.b {
		t.Errorf("a light without a color is %v", c)
	}
}
