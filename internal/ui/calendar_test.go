package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/ha"
)

func (b *bench) tapOn(id string) {
	b.t.Helper()
	for _, p := range b.calendar.parts {
		if p.id == id {
			c := p.r.Min.Add(p.r.Size().Div(2))
			b.tap(c.X, c.Y)
			b.run(300 * time.Millisecond)
			return
		}
	}
	b.t.Fatal("there is no", id)
}

func (b *bench) has(id string) bool {
	for _, p := range b.calendar.parts {
		if p.id == id {
			return true
		}
	}
	return false
}

func TestCalendar(t *testing.T) {
	for _, size := range [][2]int{{1280, 720}, {720, 1280}, {1280, 800}, {800, 1280}, {960, 480}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			t.Parallel()
			b := newBench(t, size[0], size[1], false)
			b.run(5 * time.Second)
			pages := len(b.pages)
			if b.Show("calendar"); b.Shell.at().kind != "calendar" { // it says what is missing
				t.Fatal("no page to go to")
			}
			b.run(time.Second)
			b.shoot("cal-none")
			b.Show("home")
			b.run(time.Second)
			if len(b.pages) != pages {
				t.Fatal("a page without a calendar stays")
			}
			b.set("calendar.of", "calendar.a, calendar.b,calendar.a")
			if v := b.Set.Str("calendar.of"); v != "calendar.a,calendar.b" {
				t.Fatal(v)
			}
			b.Agenda = sampleAgenda(b.at)
			b.run(time.Second)
			b.shoot("cal-home")
			if b.Shell.at().kind != "home" {
				t.Fatal("it left the clock by itself")
			}
			b.Show("calendar")
			b.run(time.Second)
			for _, look := range []string{"dark", "light"} {
				b.set("look.ground", look)
				for _, v := range []string{"month", "week", "next"} {
					b.tapOn("view" + v)
					b.shoot("cal-" + v + "-" + look)
				}
			}
			b.set("look.ground", "dark")
			// ahead as far as it goes, and back
			for _, v := range []string{"month", "week", "next"} {
				b.tapOn("view" + v)
				if b.has("before") {
					t.Error(v, "goes into the past")
				}
				n := 0
				for ; b.has("after") && n < 200; n++ {
					b.tapOn("after")
				}
				if n < 3 || n > 100 {
					t.Error(v, "goes", n, "ahead")
				}
				b.shoot("cal-" + v + "-last")
				for ; n > 0; n-- {
					b.tapOn("before")
				}
				if b.has("before") {
					t.Error(v, "is not back at today")
				}
			}
			b.tapOn("viewmonth")
			b.tapOn("day20")
			b.shoot("cal-picked")
			if b.plan.day.IsZero() {
				t.Error("no day was picked")
			}
			b.set("night.on", true)
			b.set("night.by", "always")
			b.run(time.Second)
			b.shoot("cal-night")
			b.set("night.on", false)
			b.set("saver.kind", "calendar")
			b.Saver()
			b.run(3 * time.Second)
			b.shoot("cal-saver")
			if !b.plan.day.IsZero() {
				t.Error("it does not go back to today")
			}
			b.Wake()
			b.run(time.Second)
			b.set("saver.kind", "stars")
			b.set("saver.event", true)
			b.Saver()
			b.run(3 * time.Second)
			b.shoot("cal-corner")
		})
	}
}

func TestWhen(t *testing.T) {
	b := newBench(t, 320, 180, false) // Wednesday, June 17, 10:08
	day := time.Date(2026, 6, 17, 0, 0, 0, 0, time.UTC)
	at := func(d, h, m int) time.Time { return time.Date(2026, 6, 17+d, h, m, 0, 0, time.UTC) }
	for _, c := range []struct {
		e          ha.Event
		when, soon string
	}{
		{ha.Event{Start: day, End: at(1, 0, 0), Whole: true}, "All day", "Today"},
		{ha.Event{Start: day, End: at(2, 0, 0), Whole: true}, "Until tomorrow", "Until tomorrow"},
		{ha.Event{Start: at(-3, 0, 0), End: at(3, 0, 0), Whole: true}, "Until Friday", "Until Friday"},
		{ha.Event{Start: day, End: at(20, 0, 0), Whole: true}, "Until July 6", "Until July 6"},
		{ha.Event{Start: at(0, 15, 0), End: at(0, 16, 30)}, "3 – 4:30 PM", "3 – 4:30 PM"},
		{ha.Event{Start: at(0, 11, 0), End: at(0, 13, 0)}, "11 AM – 1 PM", "11 AM – 1 PM"},
		{ha.Event{Start: at(0, 15, 0), End: at(0, 15, 0)}, "3 PM", "3 PM"},
		{ha.Event{Start: at(0, 10, 0), End: at(0, 11, 0)}, "10 – 11 AM", "Now, until 11 AM"},
		{ha.Event{Start: at(-1, 20, 0), End: at(0, 11, 0)}, "Until 11 AM", "Now, until 11 AM"},
		{ha.Event{Start: at(0, 20, 0), End: at(1, 2, 0)}, "From 8 PM", "From 8 PM"},
		{ha.Event{Start: at(1, 9, 0), End: at(1, 10, 0)}, "", "Tomorrow, 9 – 10 AM"},
		{ha.Event{Start: at(1, 0, 0), End: at(2, 0, 0), Whole: true}, "", "Tomorrow"},
	} {
		if got := b.when(c.e, day); c.when != "" && got != c.when {
			t.Errorf("%q, want %q", got, c.when)
		}
		if got := b.soon(c.e); got != c.soon {
			t.Errorf("soon: %q, want %q", got, c.soon)
		}
	}
	// What has a time is told of before what takes all day, and nothing that is over or further off.
	b.Agenda = &ha.Agenda{From: at(-30, 0, 0), To: at(90, 0, 0), Events: []ha.Event{
		{Name: "all", Start: day, End: at(1, 0, 0), Whole: true}, {Name: "over", Start: at(0, 8, 0), End: at(0, 9, 0)},
		{Name: "one", Start: at(0, 12, 0), End: at(0, 13, 0)}, {Name: "two", Start: at(0, 14, 0), End: at(0, 15, 0)},
		{Name: "three", Start: at(1, 14, 0), End: at(1, 15, 0)}, {Name: "off", Start: at(2, 1, 0), End: at(2, 2, 0)}}}
	say := func(n int) (out string) {
		for _, e := range b.next(n) {
			out += e.Name + " "
		}
		return out
	}
	if a, c, d := say(1), say(3), say(9); a != "one " || c != "all one two " || d != "all one two three " {
		t.Errorf("%q %q %q", a, c, d)
	}
}
