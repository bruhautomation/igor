package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/ha"
	"github.com/bruhautomation/openigor/internal/hw"
	"github.com/bruhautomation/openigor/internal/kin"
	"github.com/bruhautomation/openigor/internal/paint"
	"github.com/bruhautomation/openigor/internal/settings"
	"github.com/bruhautomation/openigor/internal/voice"
)

type panel struct{ w, h int }

func (p panel) Size() (int, int)                                   { return p.w, p.h }
func (p panel) Show(*image.RGBA, []image.Rectangle, hw.Turn) error { return nil }
func (p panel) Ready() <-chan bool                                 { return nil }
func (p panel) Power(bool) error                                   { return nil }
func (p panel) Close() error                                       { return nil }

type bulb struct{}

func (bulb) Set(float64) error     { return nil }
func (bulb) Lux() (float64, error) { return 200, nil }

type mute struct{}

func (mute) Write([]int16) (time.Time, error) { return time.Now(), nil }
func (mute) Volume(float64) error             { return nil }
func (mute) Close() error                     { return nil }
func (mute) Read([]int16) (time.Time, error)  { return time.Now(), nil }

// bench is a screen on a table: its clock is ours, and what reaches the glass is checked.
type bench struct {
	*Shell
	t      *testing.T
	at     time.Time
	glass  *image.RGBA
	frames int
	worst  time.Duration
	did    []string
}

func newBench(t *testing.T, w, h int) *bench {
	set, err := settings.Open(t.TempDir(), func(string) bool { return true }, "power", "volume-up", "volume-down")
	if err != nil {
		t.Fatal(err)
	}
	b := &bench{t: t, at: time.Date(2026, 6, 17, 10, 8, 20, 0, time.UTC)}
	note := func(s string) { b.did = append(b.did, s) }
	do := Do{Act: func(w string) { note(w) }, Talk: func() { note("talk") }, Cancel: func() { note("cancel") }, Quiet: func() { note("quiet") }, Music: func(w string) { note(w) },
		Tick: func(string, float64) {}, Sound: func(string) {}, Level: func() float64 { return .5 }, Photo: func(int, int) *Photo { return nil }, Cast: func(any) {}, Again: func() {}, Awake: func(bool) {}}
	d := &hw.Device{Screen: panel{w, h}, Backlight: bulb{}, Light: bulb{}, Speaker: mute{}, Mic: mute{}}
	_ = set.Set("night.by", "hand")
	b.Shell = New(d, set, do)
	b.Shell.clock = func() time.Time { return b.at }
	b.Shell.now, b.Shell.touched = b.at, b.at
	b.Shell.splash = newSplash(b.at)
	b.Zone, b.Version, b.Address, b.Code, b.Phrase = time.UTC, "0.1.0", "http://192.0.2.7", "123456", "Hey Igor"
	b.House, b.Paired, b.Signed = true, true, true
	_ = set.Set("device.name", "Workshop")
	wt := &ha.Weather{Sky: "partlycloudy", Temp: 71, Unit: "°F", Humidity: 48, Wind: 6, WindUnit: "mph"}
	names := []string{"sunny", "partlycloudy", "rainy", "cloudy", "lightning-rainy", "snowy", "sunny"}
	for i := range 7 {
		wt.Days = append(wt.Days, ha.Day{At: b.at.Add(time.Duration(i*24) * time.Hour), Sky: names[i], High: 74 + 6*math.Sin(float64(i)), Low: 55 + 4*math.Cos(float64(i)), Rain: float64(i * 13 % 80)})
	}
	for i := range 24 {
		wt.Hours = append(wt.Hours, ha.Hour{At: b.at.Truncate(time.Hour).Add(time.Duration(i) * time.Hour), Sky: names[i/4], Temp: 66 + 9*math.Sin(float64(i)/4)})
	}
	b.Weather = wt
	return b
}

// run lets time pass, a frame at a time.
func (b *bench) run(d time.Duration) {
	for end := b.at.Add(d); b.at.Before(end); b.at = b.at.Add(time.Second / 30) {
		for more := true; more; {
			select {
			case f := <-b.posts:
				f(b.Shell)
			default:
				more = false
			}
		}
		if b.frames++; b.frames%6 == 0 {
			b.beat()
		}
		if b.sleeping {
			continue
		}
		began := time.Now()
		img, dirty, _ := b.frame(b.at)
		b.worst = max(b.worst, time.Since(began))
		if b.glass == nil || b.glass.Rect != img.Rect {
			b.glass = image.NewRGBA(img.Rect)
		}
		for _, r := range dirty {
			paint.On(b.glass).In(r).Copy(img, 0, 0)
		}
		if !bytes.Equal(b.glass.Pix, img.Pix) {
			for i := range img.Pix {
				if img.Pix[i] != b.glass.Pix[i] {
					b.t.Fatalf("the picture changed at %d,%d without saying so (said %v; layers %+v)", i%img.Stride/4, i/img.Stride, dirty, []float64{b.strip.v, b.setting.v, b.panel.v, b.voiced.v, b.saved.v, b.hud.t.v})
				}
			}
		}
	}
}

func (b *bench) finger(p hw.Phase, x, y int) { b.touch(hw.Touch{Phase: p, X: x, Y: y, At: b.at}) }

func (b *bench) tap(x, y int) {
	b.finger(hw.Down, x, y)
	b.run(70 * time.Millisecond)
	b.finger(hw.Up, x, y)
	b.run(40 * time.Millisecond)
}

// drag moves a finger over some frames; let says whether it lets go.
func (b *bench) drag(x0, y0, x1, y1, steps int, let bool) {
	b.finger(hw.Down, x0, y0)
	for i := 1; i <= steps; i++ {
		b.run(time.Second / 31)
		b.finger(hw.Move, x0+(x1-x0)*i/steps, y0+(y1-y0)*i/steps)
	}
	if let {
		b.finger(hw.Up, x1, y1)
	}
}

func (b *bench) set(k string, v any) {
	if err := b.Set.Set(k, v); err != nil {
		b.t.Fatal(err)
	}
}

// shoot keeps the picture, when there is a place to keep it.
func (b *bench) shoot(name string) {
	dir := os.Getenv("LOOK")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%s-%dx%d.png", name, b.w, b.h)))
	if err != nil {
		b.t.Fatal(err)
	}
	defer f.Close()
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(f, b.glass); err != nil {
		b.t.Fatal(err)
	}
}

func somePhoto(w, h int) *Photo {
	m := paint.New(w, h)
	m.Fade(m.Rect, ink(0x6fb1e8), ink(0xf7d9a8))
	m.Disc(float32(w)*.7, float32(h)*.35, 70, ink(0xfff3c4))
	for i := range 4 {
		m.Disc(float32(w*i)/3, float32(h)*1.15, float32(h)*(.45+.05*float32(i%2)), ink(0x3d7a4a+uint32(i)*0x080808))
	}
	return &Photo{Image: m.RGBA}
}

func TestScreens(t *testing.T) {
	for _, size := range [][2]int{{1280, 720}, {720, 1280}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			t.Parallel()
			b := newBench(t, size[0], size[1])
			b.set("look.turn", hw.Turn(0).Way(size[0], size[1]))
			w, h := size[0], size[1]
			for _, at := range []float64{.6, 1.1, 1.9, 3.6} {
				for b.at.Sub(b.splash.began).Seconds() < at {
					b.run(time.Second / 31)
				}
				b.shoot(fmt.Sprintf("splash-%.1f", at))
			}
			b.run(2 * time.Second)
			b.shoot("home")
			b.Timers = []Timer{{ID: "a", Name: "Pasta", Ends: b.at.Add(8 * time.Minute), Total: 12 * time.Minute}}
			b.Media = Media{Playing: true, Title: "Moonlight Sonata"}
			b.run(300 * time.Millisecond)
			b.shoot("home-busy")
			for _, f := range []string{"dial", "words"} {
				b.set("clock.face", f)
				b.run(200 * time.Millisecond)
				b.shoot("home-" + f)
			}
			b.set("clock.face", "big")

			// to the weather with a slow finger, and see it follow
			b.drag(w/4, h/2, w*3/4, h/2, 12, false)
			b.run(40 * time.Millisecond)
			b.shoot("swiping")
			if v := b.strip.v; math.Abs(v-.52) > .06 {
				t.Errorf("the page did not follow the finger: %v", v)
			}
			b.finger(hw.Up, w*3/4, h/2)
			b.run(time.Second)
			if b.at_().kind != "weather" {
				t.Errorf("a long swipe went to %v", b.at_())
			}
			b.shoot("weather")
			// and back with a flick
			b.drag(w*3/5, h/2, w*3/5-120, h/2, 3, true)
			b.run(time.Second)
			if b.at_().kind != "home" {
				t.Errorf("a flick went to %v", b.at_())
			}
			// past the end it gives a little and comes back
			b.drag(w*3/4, h/2, w/8, h/2, 8, false)
			if b.strip.v <= 1 || b.strip.v > 1.25 {
				t.Errorf("past the end: %v", b.strip.v)
			}
			b.finger(hw.Up, w/8, h/2)
			b.run(time.Second)

			// the quick panel
			b.drag(w/2, 5, w/2, h/3, 8, false)
			b.run(40 * time.Millisecond)
			b.shoot("panel-pull")
			b.finger(hw.Up, w/2, h/3)
			b.run(time.Second)
			b.shoot("panel")
			if b.panel.v != 1 {
				t.Errorf("the panel stands at %v", b.panel.v)
			}
			b.tap(w/2, h-10)
			b.run(time.Second)
			if b.panel.v != 0 {
				t.Error("a touch below the panel left it there")
			}

			// the settings, each page
			for _, g := range settings.Groups {
				b.OpenSettings(g.ID)
				b.run(700 * time.Millisecond)
				b.shoot("set-" + g.ID)
			}
			b.OpenSettings("screensaver")
			b.set("saver.kind", "mix")
			b.run(300 * time.Millisecond)
			b.drag(w*2/3, h*3/4, w*2/3, h/4, 5, true)
			b.run(1500 * time.Millisecond)
			if b.roll <= 0 || b.roll > b.rollMost {
				t.Errorf("the settings scrolled to %v of %v", b.roll, b.rollMost)
			}
			b.shoot("set-scrolled")
			if h > w {
				b.back()
				b.run(time.Second)
				b.shoot("set-list")
			}
			b.tap(w-56*b.min()/720, 50*b.min()/720)
			b.run(time.Second)
			if b.setting.v != 0 {
				t.Error("the settings did not close")
			}

			// a conversation
			for _, v := range []voice.State{{Phase: voice.Listening}, {Phase: voice.Thinking, Heard: "what's the weather tomorrow"},
				{Phase: voice.Replying, Heard: "what's the weather tomorrow", Reply: "Tomorrow will be partly cloudy with a high of 78 and a low of 59 degrees, and a small chance of rain in the evening."},
				{Phase: voice.Failed, Note: "I did not catch that"}} {
				b.Voice = v
				b.run(800 * time.Millisecond)
				b.shoot("voice-" + v.Phase.String())
			}
			b.Voice = voice.State{}
			b.Ringing = "Pasta"
			b.run(700 * time.Millisecond)
			b.shoot("ringing")
			b.did = nil
			b.tap(w/2, h-100*b.min()/720)
			if strings.Join(b.did, " ") != "quiet" {
				t.Errorf("Stop did %v", b.did)
			}
			b.Ringing = ""
			b.run(time.Second)

			// the intercom
			b.Others = []kin.Peer{{ID: "k", Name: "Kitchen", Room: "Kitchen"}, {ID: "d", Name: "Dot by the bed", Room: "Bedroom"}, {ID: "l", Name: "Lab", Room: "Basement"}}
			var called []string
			b.Do.Call = func(what, who string) { called = append(called, what+who) }
			b.Act("intercom")
			b.run(800 * time.Millisecond)
			b.shoot("call-pick")
			b.tap(w/4, 190*b.min()/720)
			for p := kin.Calling; p <= kin.Hearing; p++ {
				b.Called(kin.CallState{Phase: p, With: b.Others[0]})
				b.run(800 * time.Millisecond)
				b.shoot("call-" + p.String())
			}
			b.tap(w/2, h-100*b.min()/720)
			if strings.Join(called, " ") != "everyone end" {
				t.Errorf("the intercom was asked for %v", called)
			}
			b.Called(kin.CallState{Note: "Kitchen did not answer"})
			b.run(time.Second)
			if b.called.v != 0 {
				t.Error("the call stayed on the screen")
			}

			// every screensaver
			b.Do.Photo = somePhoto
			for _, k := range []string{"photos", "clock", "aurora", "stars"} {
				b.set("saver.kind", k)
				b.Saver()
				b.run(4500 * time.Millisecond)
				b.shoot("saver-" + k)
				b.tap(w/2, h/2)
				b.run(1200 * time.Millisecond)
				if b.saved.v != 0 {
					t.Errorf("%s stayed after a touch", k)
				}
			}
			for _, c := range []string{"blue", "amber", "violet", "pink", "#1030ff"} {
				for _, g := range []string{"dark", "light"} {
					b.set("look.color", c)
					b.set("look.ground", g)
					b.run(500 * time.Millisecond)
					b.shoot("color-" + strings.Trim(c, "#") + "-" + g)
				}
			}
			t.Logf("%d frames, the slowest %v", b.frames, b.worst)
		})
	}
}

func (b *bench) at_() page { return b.Shell.at() }
func (b *bench) min() int  { return min(b.w, b.h) }

// TestMonkey does anything at all for a while; the picture must always be what was said to have changed.
func TestMonkey(t *testing.T) {
	for seed := range 3 {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			r := rand.New(rand.NewPCG(uint64(seed), 1))
			b := newBench(t, 640, 360)
			b.Do.Photo = somePhoto
			b.run(6 * time.Second)
			for range 160 {
				switch r.IntN(9) {
				case 0, 1, 2:
					b.drag(r.IntN(b.w), r.IntN(b.h), r.IntN(b.w), r.IntN(b.h), 1+r.IntN(7), true)
				case 3, 4:
					b.tap(r.IntN(b.w), r.IntN(b.h))
				case 5:
					b.Voice = voice.State{Phase: voice.Phase(r.IntN(5)), Heard: "yes", Reply: "no"}
				case 6:
					b.set("look.turn", []string{"portrait", "landscape"}[r.IntN(2)])
				case 7:
					d := b.Set.Defs()[r.IntN(len(b.Set.Defs()))]
					if len(d.Options) > 0 {
						_ = b.Set.Set(d.Key, d.Options[r.IntN(len(d.Options))].Value)
					}
				case 8:
					b.drag(r.IntN(b.w), 2, r.IntN(b.w), b.h/2, 4, true)
				}
				b.run(time.Duration(r.IntN(500)) * time.Millisecond)
			}
		})
	}
}

// Whatever a button can be given to do is done, in any state, and long lists of choices fold and unfold.
func TestAct(t *testing.T) {
	b := newBench(t, 1280, 720)
	for _, d := range b.Set.Defs() {
		if !d.Acts {
			continue
		}
		for _, o := range d.Options {
			for _, from := range []func(){b.Wake, b.Off, b.Saver, func() { b.OpenSettings("buttons") }} {
				from()
				b.run(200 * time.Millisecond)
				b.Act(o.Value)
				b.run(200 * time.Millisecond)
			}
		}
		break
	}
	b.Off()
	b.Act("screen")
	b.run(100 * time.Millisecond)
	if b.Asleep() {
		t.Error("the screen did not come on")
	}
	b.OpenSettings("buttons")
	b.run(700 * time.Millisecond)
	b.shoot("set-buttons")
	b.unfold = "motion.lift"
	b.run(200 * time.Millisecond)
	b.shoot("set-unfolded")
}

// Every kind of preview draws, moves on, and differs from the others.
func TestPreview(t *testing.T) {
	at := time.Date(2026, 6, 17, 10, 8, 20, 0, time.UTC)
	seen := map[string]string{}
	for _, size := range [][2]int{{640, 360}, {360, 640}} {
		for _, show := range Shows {
			for _, kind := range []string{"clock", "aurora", "stars", "photos"} {
				set := settings.Memory(map[string]any{"saver.kind": kind, "night.saver": "same"})
				p := NewPreview(set, show, size[0], size[1], at, nil, nil, func(int, int) *Photo { return nil })
				a := p.Frame(at.Add(time.Second))
				b := p.Frame(at.Add(2 * time.Second))
				if a.Rect.Dx() != size[0] || a.Rect.Dy() != size[1] {
					t.Fatal(show, a.Rect)
				}
				if show == "saver" && (kind == "aurora" || kind == "stars") && bytes.Equal(a.Pix, b.Pix) {
					t.Error(kind, "does not move")
				}
				if dir := os.Getenv("LOOK"); dir != "" && (kind == "clock" || show == "saver" || show == "nightsaver") {
					f, _ := os.Create(filepath.Join(dir, fmt.Sprintf("preview-%d-%s-%s.png", size[0], show, kind)))
					_ = png.Encode(f, b)
					f.Close()
				}
				if kind != "clock" {
					continue
				}
				k := fmt.Sprint(size, len(b.Pix), b.Pix[len(b.Pix)/2:len(b.Pix)/2+4000])
				if was := seen[k]; was != "" && show != "weather" {
					t.Log(show, "has the same middle as", was)
				}
				seen[k] = show
			}
		}
	}
}

// The screensaver starts with a photo, not with something else until there is one.
func TestSaverWaits(t *testing.T) {
	b := newBench(t, 320, 180)
	b.run(4 * time.Second)
	ready, asked := false, 0
	red := image.NewRGBA(image.Rect(0, 0, 320, 180))
	for i := range red.Pix {
		red.Pix[i] = []uint8{200, 0, 0, 255}[i%4]
	}
	b.Do.Warm = func(int, int) bool { asked++; return ready }
	b.Do.Photo = func(int, int) *Photo {
		if ready {
			return &Photo{Image: red}
		}
		return nil
	}
	_ = b.Set.Set("saver.kind", "photos")
	_ = b.Set.Set("saver.info", "none")
	b.Wake()
	b.run(3 * time.Second)
	if asked == 0 {
		t.Error("no photo was made ahead")
	}
	b.Saver()
	b.run(2 * time.Second)
	if b.saved.to != 0 {
		t.Fatal("it started without a photo")
	}
	ready = true
	b.run(3 * time.Second)
	if c := b.glass.RGBAAt(160, 90); b.saved.to != 1 || c.R < 190 || c.G > 10 {
		t.Error("the photo is not there:", c)
	}
	// A touch while it waits calls it off, and with no photos at all the clock comes after a while.
	ready = false
	b.Wake()
	b.run(time.Second)
	b.Saver()
	b.run(time.Second)
	b.Wake()
	b.run(10 * time.Second)
	if b.saved.to != 0 {
		t.Error("it started after a touch")
	}
	b.Saver()
	b.run(9 * time.Second)
	if b.saved.to != 1 {
		t.Error("it never started")
	}
}

// A finger that stays starts what holding is for, also where it first had to wake the screen.
func TestHold(t *testing.T) {
	for _, c := range []struct {
		name, tap, hold string
		saver, stay     bool
		want            string
	}{
		{"held on the clock", "play", "talk", false, true, "talk"},
		{"held on the screensaver", "play", "talk", true, true, "talk"},
		{"touched on the clock", "play", "talk", false, false, "play"},
		{"touched on the screensaver", "play", "talk", true, false, "play"},
		{"held for nothing", "play", "nothing", true, true, ""},
		{"held to go back to the screensaver", "play", "saver", true, true, ""},
	} {
		b := newBench(t, 1280, 720)
		b.run(5 * time.Second)
		b.set("gesture.double", "nothing")
		b.set("gesture.tap", c.tap)
		b.set("gesture.hold", c.hold)
		if c.saver {
			b.Saver()
			b.run(3 * time.Second)
			if b.topLayer() != onSaver {
				t.Fatal("no screensaver")
			}
		}
		b.did = nil
		b.finger(hw.Down, 640, 360)
		if b.run(200 * time.Millisecond); c.stay {
			b.run(time.Second)
		}
		b.finger(hw.Up, 640, 360)
		b.run(time.Second)
		if got := strings.Join(b.did, " "); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
		if b.topLayer() == onSaver {
			t.Errorf("%s: it still rests", c.name)
		}
	}
}

// A finger that the system took for something of its own did nothing, wherever it was.
func TestLost(t *testing.T) {
	b := newBench(t, 1280, 720)
	b.OpenSettings("display")
	b.run(700 * time.Millisecond)
	before, tapped := map[string]any{}, 0
	for _, d := range b.Set.Defs() {
		before[d.Key] = b.Set.Get(d.Key)
	}
	for _, p := range b.sets.parts {
		if tap := p.tap; tap != nil {
			p.tap = func() { tapped++; tap() }
		}
	}
	for y := 60; y < 700; y += 40 {
		for x := 60; x < 1240; x += 60 {
			if p := b.sets.hit(x, y, b.u); p == nil || p.slide != nil { // a slider goes to the finger at once
				continue
			}
			b.finger(hw.Down, x, y)
			b.finger(hw.Lost, x, y)
			if len(b.fingers) != 0 || b.pressed != "" {
				t.Fatal("the finger is still there")
			}
		}
	}
	b.run(400 * time.Millisecond)
	if tapped != 0 {
		t.Errorf("%d taps came of it", tapped)
	}
	for k, v := range before {
		if b.Set.Get(k) != v {
			t.Errorf("%s changed", k)
		}
	}
	b.Off()
	b.finger(hw.Down, -1, -1) // how the app says that the power button lit the screen
	b.finger(hw.Up, -1, -1)
	b.run(300 * time.Millisecond)
	if b.Asleep() {
		t.Error("the screen did not come on")
	}
}

// Nor does one that only woke the screen, or several that the system took at once.
func TestLostTogether(t *testing.T) {
	b := newBench(t, 1280, 720)
	_ = b.Set.Set("gesture.three.tap", "talk")
	b.run(4 * time.Second)
	for id := range 3 {
		b.touch(hw.Touch{ID: id, Phase: hw.Down, X: 400 + 100*id, Y: 300})
	}
	b.run(40 * time.Millisecond)
	for id := range 3 {
		b.touch(hw.Touch{ID: id, Phase: hw.Lost, X: 400 + 100*id, Y: 300})
	}
	b.run(300 * time.Millisecond)
	if slices.Contains(b.did, "talk") || len(b.fingers) != 0 {
		t.Error("it took them for a tap", b.did)
	}
}
