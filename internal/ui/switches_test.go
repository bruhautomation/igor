package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/bruhautomation/igor/internal/settings"
)

// What is turned off is in no style, and what is left lies well.
func TestSwitches(t *testing.T) {
	gone := map[string][]string{"weather.on": {"sky", "forecast"}, "home.calendar": {"event", "list", "later", "plans", "week"}, "home.date": {"date"}}
	for _, size := range [][2]int{{1280, 800}, {800, 1280}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			t.Parallel()
			b := newBench(t, size[0], size[1])
			b.Agenda = sampleAgenda(b.at)
			b.set("calendar.of", "calendar.a")
			b.run(6 * time.Second)
			for _, d := range settings.List {
				if d.Key != "home.style" {
					continue
				}
				for _, o := range d.Options {
					b.set("home.style", o.Value)
					for off := range 8 {
						var are []string
						for i, k := range []string{"weather.on", "home.calendar", "home.date"} {
							if b.set(k, off>>i&1 == 0); off>>i&1 == 1 {
								are = append(are, gone[k]...)
							}
						}
						b.run(300 * time.Millisecond)
						name := fmt.Sprint(o.Value, "-off", off)
						b.shoot(name)
						b.fits(name)
						for _, p := range b.home.parts {
							for _, no := range are {
								if strings.HasPrefix(p.id, no) {
									t.Errorf("%s still has %s", name, p.id)
								}
							}
						}
					}
				}
			}
			b.set("home.playing", false)
			if b.Media = (Media{Playing: true, Title: "A song"}); b.tuneful() || b.word("playing") != "" {
				t.Error("the music is off, and shown")
			}
			if b.shows("no_weather+no_date") != true || b.shows("no_weather+date") {
				t.Error("two conditions are not both asked")
			}
		})
	}
}
