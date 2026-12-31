package ui

import (
	"fmt"
	"image"
	"slices"
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/settings"
)

// Every way to lay out the home screen fits, with whatever there is to show, and leads to the calendar.
func TestStyles(t *testing.T) {
	i := slices.IndexFunc(settings.List, func(d settings.Def) bool { return d.Key == "home.style" })
	for _, o := range settings.List[i].Options {
		if styles[o.Value] == nil {
			t.Error("nothing draws", o.Value)
		}
	}
	if len(settings.List[i].Options) != len(styles) {
		t.Error("a style nobody can choose")
	}
	for _, size := range [][2]int{{1280, 720}, {720, 1280}, {1280, 800}, {800, 1280}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			t.Parallel()
			b := newBench(t, size[0], size[1], false)
			b.run(6 * time.Second)
			agenda, weather := sampleAgenda(b.at), b.Weather
			look := func(name string) {
				t.Helper()
				b.run(400 * time.Millisecond)
				b.shoot("style-" + name)
				b.fits(name)
			}
			for _, o := range settings.List[i].Options {
				st := o.Value
				b.set("home.style", st)
				b.set("calendar.of", "calendar.a,calendar.b")
				b.Agenda, b.Weather, b.Timers, b.Media = agenda, weather, nil, Media{}
				look(st)
				for _, face := range []string{"dial", "words"} {
					b.set("clock.face", face)
					look(st + "-" + face)
				}
				b.set("clock.face", "big")
				b.set("look.ground", "light")
				look(st + "-light")
				b.set("look.ground", "dark")
				b.set("night.on", true)
				b.set("night.by", "always")
				look(st + "-night")
				b.set("night.on", false)
				b.Timers = []Timer{{Name: "Tea", Total: 5 * time.Minute, Ends: b.at.Add(3 * time.Minute)}}
				b.Media = Media{Playing: true, Title: "A Song With Quite a Long Name"}
				look(st + "-busy")
				b.Timers, b.Media, b.Weather = nil, Media{}, nil
				look(st + "-dry")
				b.Agenda = nil
				b.set("calendar.of", "")
				look(st + "-bare")
				b.Weather = weather
				look(st + "-none")
				b.touchPart("date", "week", "day0")
				if b.run(time.Second); b.Shell.at().kind != "calendar" {
					t.Error(st, "does not lead to the calendar")
				}
				b.Show("home")
				if b.run(time.Second); slices.ContainsFunc(b.pages, func(p page) bool { return p.kind == "calendar" }) {
					t.Error(st, "leaves a page without a calendar")
				}
			}
		})
	}
}

// touchPart touches the first of these that the home screen has.
func (b *bench) touchPart(ids ...string) {
	b.t.Helper()
	for _, id := range ids {
		for _, p := range b.home.parts {
			if p.id == id && p.tap != nil {
				c := p.r.Min.Add(p.r.Size().Div(2))
				b.tap(c.X, c.Y)
				return
			}
		}
	}
	b.t.Error("there is none of", ids)
}

// fits says that what is on the home screen is on the glass, and that nothing to touch or read is
// over something else.
func (b *bench) fits(name string) {
	b.t.Helper()
	glass := image.Rect(0, 0, b.w, b.h)
	var l []part
	for _, p := range b.home.parts {
		switch p.id {
		case "clock", "minutes": // their boxes are larger than what is in them
			continue
		}
		if !p.r.In(glass) {
			b.t.Errorf("%s: %s is at %v", name, p.id, p.r)
		}
		switch p.id {
		case "card", "signs", "week", "day0", "day1", "day2", "day3", "day4", "day5", "day6": // these lie over others
			continue
		}
		l = append(l, p)
	}
	for i, p := range l {
		for _, q := range l[i+1:] {
			over := p.r.Intersect(q.r)
			if q.id == p.id+"2" || over.Empty() || over.Dx() < 16 || over.Dy() < 16 {
				continue
			}
			b.t.Errorf("%s: %s %v is over %s %v", name, p.id, p.r, q.id, q.r)
		}
	}
}
