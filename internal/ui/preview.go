package ui

import (
	"image"
	"math"
	"slices"
	"time"

	"github.com/bruhautomation/igor/internal/face"
	"github.com/bruhautomation/igor/internal/ha"
	"github.com/bruhautomation/igor/internal/hw"
	"github.com/bruhautomation/igor/internal/paint"
	"github.com/bruhautomation/igor/internal/settings"
	"github.com/bruhautomation/igor/internal/voice"
)

// Preview is a screen that is nowhere: what a device would show with these settings, drawn by the very
// code that draws it there.
type Preview struct {
	s    *Shell
	show string
	at   time.Time // its own clock, for what moves
	last time.Time // when it was looked at
}

// Shows are what a preview can be of.
var Shows = []string{"home", "saver", "night", "nightsaver", "panel", "talk", "think", "reply", "weather", "calendar"}

type sheetGlass struct{ w, h int }

func (p sheetGlass) Size() (int, int)                                   { return p.w, p.h }
func (p sheetGlass) Show(*image.RGBA, []image.Rectangle, hw.Turn) error { return nil }
func (p sheetGlass) Ready() <-chan bool                                 { return nil }
func (p sheetGlass) Power(bool) error                                   { return nil }
func (p sheetGlass) Close() error                                       { return nil }

type noLamp struct{}

func (noLamp) Set(float64) error { return nil }

// NewPreview makes one of a screen this large. photo is where the screensaver's pictures come from.
func NewPreview(set *settings.Store, show string, w, h int, now time.Time, weather *ha.Weather, agenda *ha.Agenda, photo func(w, h int) *Photo) *Preview {
	return NewPreviewOf(nil, set, show, w, h, now, weather, agenda, photo)
}

// NewPreviewOf is the same with faces and themes of the owner's own.
func NewPreviewOf(own *face.Shelf, set *settings.Store, show string, w, h int, now time.Time, weather *ha.Weather, agenda *ha.Agenda, photo func(w, h int) *Photo) *Preview {
	if show == "night" || show == "nightsaver" {
		set.Nightfall(true)
	} else {
		set.Nightfall(false)
	}
	no := func(string) {}
	do := Do{Act: no, Talk: func() {}, Cancel: func() {}, Quiet: func() {}, Music: no, Tick: func(string, float64) {}, Sound: no, Cast: func(any) {}, Again: func() {}, Off: func() {}, Awake: func(bool) {}, Photo: photo}
	p := &Preview{show: show, at: now, last: now}
	do.Level = func() float64 { // it waits for a moment, then somebody speaks
		t := p.at.Sub(now).Seconds()
		if show == "talk" && math.Mod(t, 7) < 2.2 {
			return 0
		}
		return spoken(t)
	}
	s := New(&hw.Device{Screen: sheetGlass{w, h}, Backlight: noLamp{}}, set, do)
	s.Own = own
	s.clock = func() time.Time { return p.at }
	s.now, s.touched, s.Zone = now, now, now.Location()
	s.House, s.Paired, s.Signed, s.Phrase, s.Weather = true, true, true, "Hey Igor", weather
	if weather == nil {
		s.Weather = sampleWeather(now)
	}
	if agenda != nil {
		s.Agenda = agenda
	} else if set.Str("calendar.of") != "" || show == "calendar" || s.kind() == "calendar" || plans(set.Str("home.style")) || s.plansOwn() {
		s.Agenda = sampleAgenda(now)
	}
	if slices.ContainsFunc(set.Defs(), func(d settings.Def) bool { return d.Key == "battery.show" }) {
		s.Battery = &hw.Battery{Volts: 3.9, Percent: 76, Celsius: 26, Plugged: true}
	}
	p.s, s.waited = s, true
	s.beat()
	s.list()
	switch show {
	case "saver", "nightsaver":
		s.sleep(true)
		s.saved.set(1)
	case "panel":
		s.panel.set(1)
	case "talk":
		s.Voice = voice.State{Phase: voice.Listening}
	case "think":
		s.Voice = voice.State{Phase: voice.Thinking, Heard: "Turn on the lights in the kitchen"}
	case "reply":
		s.Voice = voice.State{Phase: voice.Replying, Heard: "Turn on the lights in the kitchen", Reply: "The kitchen lights are on."}
	case "weather", "calendar":
		s.Show(show)
		s.strip.set(s.strip.to)
	default:
		s.Show("home")
		s.strip.set(s.strip.to)
	}
	return p
}

// spoken is how loud a sentence is: syllables, and words between short pauses.
func spoken(t float64) float64 {
	return math.Pow(math.Abs(math.Sin(t*11)), 1.5) * (.55 + .45*math.Sin(t*2.7)) * (.8 + .2*math.Sin(t*17))
}

// Frame is how it looks now. Between two of them its clock goes as fast as ours, up to half a second.
func (p *Preview) Frame(now time.Time) *image.RGBA {
	s, to := p.s, p.at.Add(min(max(now.Sub(p.last), 0), 500*time.Millisecond))
	p.last = now
	var m *image.RGBA
	for first := true; first || p.at.Before(to); first = false {
		p.at = p.at.Add(50 * time.Millisecond)
		s.touched = p.at // it never goes to sleep by itself
	drain:
		for {
			select {
			case f := <-s.posts:
				f(s)
			default:
				break drain
			}
		}
		s.beat()
		m, _, _ = s.frame(p.at)
	}
	out := image.NewRGBA(m.Rect)
	copy(out.Pix, m.Pix)
	if p.show != "home" && p.show != "weather" && p.show != "calendar" { // darker, the way it would be, yet still to be seen
		if v := s.lampFor(p.show); v < 1 {
			paint.On(out).Fill(out.Rect, paint.Hex(0).At(float32((1-v)*.5)))
		}
	}
	return out
}

// lampFor is how bright the panel would be, of the brightest.
func (s *Shell) lampFor(show string) float64 {
	v := 1.
	if show == "saver" || show == "nightsaver" {
		v = s.Set.Num("saver.bright") / 100
	}
	if s.night {
		v = min(v, s.Set.Num("night.bright")/100)
	}
	return v
}

func sampleWeather(now time.Time) *ha.Weather {
	w := &ha.Weather{Sky: "partlycloudy", Temp: 71, Unit: "°F", Humidity: 48, Wind: 6, WindUnit: "mph"}
	sky := []string{"sunny", "partlycloudy", "rainy", "cloudy", "partlycloudy", "sunny", "sunny"}
	for i, k := range sky {
		w.Days = append(w.Days, ha.Day{At: now.AddDate(0, 0, i), Sky: k, High: 74 + 6*math.Sin(float64(i)), Low: 55 + 4*math.Cos(float64(i)), Rain: float64(i * 13 % 80)})
	}
	for i := range 24 {
		w.Hours = append(w.Hours, ha.Hour{At: now.Truncate(time.Hour).Add(time.Duration(i) * time.Hour), Sky: sky[i/4], Temp: 66 + 9*math.Sin(float64(i)/4)})
	}
	return w
}
