package main

import (
	"slices"
	"testing"

	"github.com/bruhautomation/openigor/internal/audio"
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
