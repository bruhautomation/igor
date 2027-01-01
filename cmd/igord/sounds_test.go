package main

import (
	"slices"
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/audio"
	"github.com/bruhautomation/openigor/internal/hw"
	"github.com/bruhautomation/openigor/internal/settings"
)

// Every moment has the sound that was chosen for it, or none; one of the owner's own can be chosen for any, and
// when it goes, the moment goes back to how it began.
func TestMoments(t *testing.T) {
	set, err := settings.Open(t.TempDir(), func(string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	g := &igor{set: set, shelf: audio.Shelf(t.TempDir())}
	const id = "own-0123456789"
	if err := g.shelf.Learn(id, "Mine", audio.Wav(audio.Shelf("").Sound("pop"))); err != nil {
		t.Fatal(err)
	}
	g.offer()
	all := set.Moments()
	if len(all) < 15 {
		t.Fatal("only", len(all))
	}
	for _, d := range all {
		is, _ := d.Default.(string)
		if (g.sound(d.Key) == nil) != (is == "none" || is == "home") {
			t.Errorf("%s begins with %q", d.Key, is)
		}
		for _, v := range []string{"none", id} {
			if err := set.Set(d.Key, v); err != nil {
				t.Errorf("%s cannot be %q: %v", d.Key, v, err)
			}
			if (g.sound(d.Key) == nil) != (v == "none") {
				t.Errorf("%s with %q", d.Key, v)
			}
		}
	}
	if err := (tunes{g}).Learn("own-00", "x", nil); err == nil {
		t.Error("nonsense was taken in")
	}
	g.offer()
	_ = g.shelf.Forget(id)
	g.offer()
	for _, d := range set.Moments() {
		if set.Str(d.Key) != d.Default || slices.ContainsFunc(d.Options, func(o settings.Option) bool { return o.Value == id }) {
			t.Errorf("%s still is %q", d.Key, set.Str(d.Key))
		}
	}
}

// A device keeps still when it starts at night, and where it cannot know whether it is night.
func TestGreets(t *testing.T) {
	day, night, unknown := time.Date(2026, 12, 31, 14, 0, 0, 0, time.Local), time.Date(2026, 12, 31, 3, 0, 0, 0, time.Local), time.Date(2010, 1, 1, 3, 0, 0, 0, time.Local)
	for _, c := range []struct {
		on, battery bool
		by          string
		at          time.Time
		want        bool
	}{
		{false, false, "clock", night, true}, {false, false, "clock", unknown, true}, {true, false, "clock", day, true}, {true, false, "clock", night, false},
		{true, false, "clock", unknown, false}, {true, true, "clock", unknown, true}, {true, true, "always", unknown, false}, {true, false, "dark", unknown, true},
	} {
		set, err := settings.Open(t.TempDir(), func(string) bool { return true })
		if err != nil {
			t.Fatal(err)
		}
		g := &igor{set: set, dev: &hw.Device{}}
		if c.battery {
			g.dev.Power = cell{}
		}
		if bad := set.SetAll(map[string]any{"night.on": c.on, "night.by": c.by}); len(bad) > 0 {
			t.Fatal(bad)
		}
		if got := g.greets(c.at); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}

type cell struct{ hw.Power }
