package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/hw"
	"github.com/bruhautomation/openigor/internal/settings"
)

// Smaller and larger than it was made, everything is still on the glass, on wide screens, on tall ones and on
// those that are nearly square.
func TestSizes(t *testing.T) {
	for _, size := range [][2]int{{1280, 800}, {800, 1280}, {1440, 1080}, {1080, 1440}, {440, 956}} {
		for _, k := range []float64{70, 85, 110} {
			t.Run(fmt.Sprint(size, k), func(t *testing.T) {
				t.Parallel()
				b := newBench(t, size[0], size[1])
				b.set("look.turn", hw.Turn(0).Way(size[0], size[1]))
				b.run(6 * time.Second)
				u := b.u
				b.set("look.size", k)
				b.run(time.Second)
				if got := float64(b.u / u); got < k/100-.001 || got > k/100+.001 {
					t.Fatalf("it is drawn at %v", got)
				}
				name := func(s string) string { return fmt.Sprintf("size%v-%s", k, s) }
				for _, st := range settings.List {
					if st.Key != "home.style" {
						continue
					}
					for _, o := range st.Options {
						b.set("home.style", o.Value)
						b.run(400 * time.Millisecond)
						b.shoot(name("home-" + o.Value))
						b.fits(name(o.Value))
					}
				}
				b.Show("weather")
				b.run(time.Second)
				b.shoot(name("weather"))
				b.Show("home")
				b.run(time.Second)
				b.drag(b.w/2, 5, b.w/2, b.h/3, 8, true)
				b.run(time.Second)
				b.shoot(name("panel"))
				b.tap(b.w/2, b.h-4)
				b.run(time.Second)
				for _, g := range settings.Groups {
					b.OpenSettings(g.ID)
					b.run(700 * time.Millisecond)
					b.shoot(name("set-" + g.ID))
				}
				// Changed there, by hand, it is drawn anew at once and the page stays.
				b.OpenSettings("display")
				b.run(time.Second)
				b.set("look.size", 100.)
				b.run(time.Second)
				if b.u != u || b.setting.to != 1 {
					t.Errorf("back at 100%% it is drawn at %v, and the settings are at %v", b.u/u, b.setting.to)
				}
			})
		}
	}
}
