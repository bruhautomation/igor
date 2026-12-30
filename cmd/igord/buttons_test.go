package main

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/hw"
)

func TestPresses(t *testing.T) {
	type at struct {
		ms   int
		down bool
	}
	tap := func(ms int) []at { return []at{{ms, true}, {ms + 80, false}} }
	for _, c := range []struct {
		name         string
		double, hold string
		keys         []at
		want         []string
	}{
		{"alone, at once", "nothing", "nothing", tap(100), []string{"100 press"}},
		{"alone, held long", "nothing", "nothing", []at{{100, true}, {3000, false}}, []string{"100 press"}},
		{"alone, twice", "nothing", "nothing", append(tap(100), tap(300)...), []string{"100 press", "300 press"}},
		{"with a double, once", "x", "nothing", tap(100), []string{"500 press"}},
		{"with a double, twice", "x", "nothing", append(tap(100), tap(300)...), []string{"300 double"}},
		{"with a double, twice slowly", "x", "nothing", append(tap(100), tap(900)...), []string{"500 press", "1300 press"}},
		{"with a double, held long", "x", "nothing", []at{{100, true}, {2000, false}}, []string{"2320 press"}},
		{"with a hold, short", "nothing", "x", tap(100), []string{"180 press"}},
		{"with a hold, long", "nothing", "x", []at{{100, true}, {2000, false}}, []string{"650 hold"}},
		{"with both, long", "x", "x", []at{{100, true}, {2000, false}}, []string{"650 hold"}},
		{"with both, three", "x", "x", append(append(tap(100), tap(300)...), tap(500)...), []string{"300 double", "900 press"}},
		{"repeating", "nothing", "repeat", []at{{100, true}, {920, false}}, []string{"100 press", "650 again", "780 again", "910 again"}},
		{"repeating, short", "nothing", "repeat", tap(100), []string{"100 press"}},
	} {
		t0 := time.Unix(0, 0)
		var got []string
		ms := 0
		p := &presses{is: map[string]*press{}, does: func(_, kind string) string {
			return map[string]string{"press": "x", "double": c.double, "hold": c.hold}[kind]
		}}
		p.tell = func(_, kind string, again bool) {
			if again {
				kind = "again"
			}
			got = append(got, fmt.Sprintf("%d %s", ms, kind))
		}
		for ; ms < 4000; ms += 10 {
			now := t0.Add(time.Duration(ms) * time.Millisecond)
			for _, k := range c.keys {
				if k.ms == ms {
					p.key(hw.Key{Name: "b", Down: k.down}, now)
				}
			}
			p.tick(now)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, not %v", c.name, got, c.want)
		}
	}
}
