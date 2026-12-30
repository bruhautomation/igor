package settings

import (
	"math"
	"testing"
)

// The sliders over time: every minute to 10, every fifth to an hour, every tenth to three hours.
func TestStops(t *testing.T) {
	s := Memory(map[string]any{})
	for _, c := range []struct{ put, is float64 }{{0, 0}, {1, 1}, {7, 7}, {10, 10}, {12, 10}, {13, 15}, {58, 60}, {66, 70}, {180, 180}, {500, 180}} {
		if err := s.Set("saver.off_after", c.put); err != nil || s.Num("saver.off_after") != c.is {
			t.Errorf("%v became %v, not %v (%v)", c.put, s.Num("saver.off_after"), c.is, err)
		}
	}
	d := *s.def("saver.off_after")
	for v, want := range map[float64]string{0: "Never", 1: "1 min", 45: "45 min", 60: "1 h", 90: "1 h 30 min", 180: "3 h"} {
		if got := d.Say(v); got != want {
			t.Errorf("%v is said as %q, not %q", v, got, want)
		}
	}
	for _, d := range s.Defs() {
		if d.Kind != Range {
			continue
		}
		v := d.Default.(float64)
		if got, _ := d.clean(v); got != v {
			t.Errorf("%s: its default %v is no stop of its own", d.Key, v)
		}
		if back := d.At(d.Along(v)); math.Abs(back-v) > 1e-6 {
			t.Errorf("%s: %v comes back as %v from its slider", d.Key, v, back)
		}
	}
	p := *s.def("photos.every")
	if p.Say(90) != "1 min 30 s" || p.Say(3600) != "1 h" || p.Say(20) != "20 s" {
		t.Error(p.Say(90), p.Say(3600), p.Say(20))
	}
}
