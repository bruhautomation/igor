package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every entry has to hold its own default, be on a page there is, and hang on a setting there is.
func TestList(t *testing.T) {
	groups, keys := map[string]bool{}, map[string]bool{}
	for _, g := range Groups {
		groups[g.ID] = true
	}
	for _, d := range List {
		if keys[d.Key] {
			t.Errorf("%s is there twice", d.Key)
		}
		keys[d.Key] = true
	}
	for _, d := range List {
		if !groups[d.Group] {
			t.Errorf("%s is on no page", d.Key)
		}
		if d.Acts {
			d.Options = actionsFor(nil)
		}
		if v, err := d.clean(d.Default); err != nil || v != d.Default {
			t.Errorf("%s cannot hold its default %v: %v %v", d.Key, d.Default, v, err)
		}
		if key, _, _ := strings.Cut(d.When, "="); d.When != "" && !keys[key] {
			t.Errorf("%s hangs on %s, which is not there", d.Key, key)
		}
	}
}

func TestStore(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir, func(what string) bool { return what != "light" })
	if err != nil {
		t.Fatal(err)
	}
	if s.def("bright.auto") != nil {
		t.Error("a setting for a sensor that is not there")
	}
	told := ""
	s.Watch(func(k string) { told += k + " " })
	for _, c := range []struct {
		key      string
		set, get any
	}{
		{"saver.after", 7.4, 7.}, {"saver.after", 900., 60.}, {"saver.kind", "stars", "stars"}, {"saver.mix", "stars,nonsense,photos", "photos,stars"},
		{"night.from", -30., 1410.}, {"device.name", "  Lab ", "Lab"}, {"saver.on", false, false},
	} {
		if err := s.Set(c.key, c.set); err != nil || s.Get(c.key) != c.get {
			t.Errorf("%s: set %v, got %v %v", c.key, c.set, s.Get(c.key), err)
		}
	}
	if s.Set("saver.kind", "nonsense") == nil || s.Set("nonsense", 1.) == nil || s.Set("saver.on", 3.) == nil {
		t.Error("nonsense was taken")
	}
	if want := 8; strings.Count(told, " ") != want-1 {
		t.Errorf("told of %q", told)
	}
	for _, d := range s.Defs() {
		if d.Key == "photos.every" && s.Shown(d) {
			t.Error("photo settings with the screensaver off")
		}
	}
	if err := s.Save(); err != nil || s.Writes != 1 {
		t.Fatal(err, s.Writes)
	}
	_ = s.Save()
	if s.Writes != 1 {
		t.Error("written again with nothing new")
	}
	again, err := Open(dir, nil)
	if err != nil || again.Str("saver.kind") != "stars" || again.Num("saver.after") != 60 {
		t.Error("not kept", err)
	}
	_ = os.WriteFile(filepath.Join(dir, "settings.json"), []byte("{half"), 0o600)
	if s, err := Open(dir, nil); err == nil || s.Str("saver.kind") != "photos" {
		t.Error("a broken file must be said, and the defaults used")
	}
}

func TestFits(t *testing.T) {
	s, err := Open(t.TempDir(), func(w string) bool { return w == "ring" || w == "mic" || w == "speaker" })
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"saver.kind", "photos.every", "weather.of", "voice.stay", "look.color"} {
		if s.def(k) != nil {
			t.Errorf("a speaker without a screen has %s", k)
		}
	}
	if s.def("lights.idle_color") == nil || s.def("night.from") == nil {
		t.Error("a ring lacks its own settings")
	}
}
