package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
		{"saver.after", 7.4, 7.}, {"saver.after", 900., 180.}, {"saver.kind", "stars", "stars"}, {"saver.mix", "stars,nonsense,photos", "photos,stars"},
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
	if err != nil || again.Str("saver.kind") != "stars" || again.Num("saver.after") != 180 {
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

func TestNight(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 1, 1, h, 0, 0, 0, time.UTC) }
	s := Memory(map[string]any{})
	if s.Night(at(12)) || !s.Night(at(23)) || !s.Night(at(3)) {
		t.Error("the set times are not kept")
	}
	s.Nightfall(true)
	if !s.Night(at(12)) || !s.Night(at(23)) || s.Night(at(8)) {
		t.Error("what somebody said holds until night comes and goes by itself")
	}
	s = Memory(map[string]any{"night.by": "sun"})
	s.Sun(8*60, 17*60)
	if !s.Night(at(18)) || !s.Night(at(7)) || s.Night(at(9)) {
		t.Error("the sun is not followed")
	}
	s = Memory(map[string]any{"night.by": "dark"})
	if s.Night(at(23)) {
		t.Error("the room is light")
	}
	for sec, c := range []struct {
		lux  float64
		dark bool
	}{0: {2, false}, 30: {2, false}, 40: {8, false}, 50: {2, false}, 80: {2, false}, 96: {2, true}, 100: {8, true}, 110: {13, true}, 144: {13, true}, 146: {13, false}} {
		if c.lux == 0 {
			continue
		}
		s.Gloom(c.lux, at(12).Add(time.Duration(sec)*time.Second))
		if s.Night(at(12)) != c.dark {
			t.Errorf("after %d seconds, at %v lux, dark is %v", sec, c.lux, !c.dark)
		}
	}
	_ = s.Set("night.dark", 20.)
	if s.Dusk() != 20 || s.Dawn() != 40 {
		t.Error("the threshold is not the one that was set")
	}
	d, err := Open(t.TempDir(), func(w string) bool { return w == "screen" })
	if err != nil || d.Set("night.by", "dark") == nil {
		t.Error("without a light sensor there is no telling a dark room")
	}
}

// Buttons turn the photos while they show, and are what they always are otherwise.
func TestButtonsRest(t *testing.T) {
	s, err := Open(t.TempDir(), func(string) bool { return true }, "volume-up", "power")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range [][4]string{{"volume-up", "press", "", "volume-up"}, {"volume-up", "press", "photos", "photo-next"}, {"volume-up", "hold", "photos", "nothing"},
		{"volume-up", "press", "clock", "volume-up"}, {"volume-up", "hold", "clock", "repeat"}, {"power", "press", "photos", "screen"}, {"power", "hold", "photos", "panel"}} {
		if got := s.ButtonDoes(c[0], c[1], c[2]); got != c[3] {
			t.Error(c, "does", got)
		}
	}
	if err := s.Set("button.power.saver.press", "home"); err != nil || s.ButtonDoes("power", "press", "stars") != "home" {
		t.Error("the screensaver's own choice does not count", err)
	}
}

// Each system that the program is a guest of has settings of its own, and no other device has any of them.
func TestGuests(t *testing.T) {
	for system, want := range map[string]string{"android": "app.boot app.front app.off", "ios": "app.guided", "": ""} {
		s, err := Open(t.TempDir(), func(w string) bool {
			return w == "screen" || w == "battery" || system != "" && (w == "guest" || w == system)
		})
		if err != nil {
			t.Fatal(err)
		}
		var is []string
		plug := false
		for _, d := range s.Defs() {
			if d.Group == "app" {
				is = append(is, d.Key)
			}
			plug = plug || d.Key == "battery.plug"
		}
		if got := strings.Join(is, " "); got != want || plug != (system != "") {
			t.Errorf("%q: %s, and the plug %v", system, got, plug)
		}
	}
}
