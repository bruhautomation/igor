package ui

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bruhautomation/openigor/internal/hw"
	"github.com/bruhautomation/openigor/internal/kin"
	"github.com/bruhautomation/openigor/internal/surface"
)

// Several fingers tap and swipe; two that slide set the brightness, and two that tap do not.
func TestFingers(t *testing.T) {
	ways := map[string]string{"gesture.two.tap": "mute", "gesture.three.tap": "play", "gesture.four.tap": "stop",
		"gesture.three.up": "talk", "gesture.three.down": "mute", "gesture.three.left": "play", "gesture.three.right": "stop"}
	for _, c := range []struct {
		n, dx, dy int
		after     time.Duration // between one finger and the next
		want      string
		bright    bool
	}{
		{2, 0, 0, 30 * time.Millisecond, "mute", false}, {3, 0, 0, 40 * time.Millisecond, "play", false}, {4, 3, 2, 40 * time.Millisecond, "stop", false}, {5, 0, 0, 0, "stop", false},
		{3, 0, -200, 30 * time.Millisecond, "talk", false}, {3, 0, 200, 0, "mute", false}, {3, -200, 20, 0, "play", false}, {3, 200, 20, 0, "stop", false},
		{2, 0, 200, 0, "", true},
	} {
		b := newBench(t, 1280, 800, false)
		b.run(6 * time.Second)
		for k, v := range ways {
			b.set(k, v)
		}
		b.did = nil
		told := false
		b.Set.Watch(func(k string) { told = told || k == "bright.level" })
		at := func(p hw.Phase, i int, k float64) {
			b.touch(hw.Touch{Phase: p, ID: i, X: 400 + 90*i + int(float64(c.dx)*k), Y: 380 + int(float64(c.dy)*k), At: b.at})
		}
		for i := range c.n {
			at(hw.Down, i, 0)
			b.run(max(c.after, time.Millisecond))
		}
		for f := 1; f <= 6; f++ {
			for i := range c.n {
				at(hw.Move, i, float64(f)/6)
			}
			b.run(20 * time.Millisecond)
		}
		for i := range c.n {
			at(hw.Up, i, 1)
			b.run(10 * time.Millisecond)
		}
		b.run(time.Second)
		if want := []string{c.want}; c.want == "" && len(b.did) != 0 || c.want != "" && !slices.Equal(b.did, want) {
			t.Errorf("%d fingers by %d,%d did %v, not %q", c.n, c.dx, c.dy, b.did, c.want)
		}
		if told != c.bright {
			t.Errorf("%d fingers by %d,%d: the brightness changed: %v", c.n, c.dx, c.dy, told)
		}
		if s := b.many; s != (many{}) || len(b.fingers) != 0 {
			t.Errorf("%d fingers left something behind: %+v", c.n, s)
		}
	}
}

// Taps do the same on a screensaver, at night, and on a screen that is off as on the clock. Whatever they
// are, they wake it, and press nothing that is below.
func TestTapsAtRest(t *testing.T) {
	ways := map[string]string{"gesture.tap": "play", "gesture.double": "stop", "gesture.two.tap": "mute", "gesture.three.tap": "talk", "gesture.four.tap": "restart", "gesture.three.up": "intercom"}
	tap := func(b *bench, n, times, dy int) {
		for range times {
			for i := range n { // in the middle, where the clock is, and on the date and the weather below it
				b.touch(hw.Touch{Phase: hw.Down, ID: i, X: 640, Y: 260 + 90*i, At: b.at})
				b.run(20 * time.Millisecond)
			}
			for i := range n * min(abs(dy), 1) {
				b.touch(hw.Touch{Phase: hw.Move, ID: i, X: 640, Y: 260 + 90*i + dy, At: b.at})
			}
			for i := range n {
				b.touch(hw.Touch{Phase: hw.Up, ID: i, X: 640, Y: 260 + 90*i + dy, At: b.at})
				b.run(20 * time.Millisecond)
			}
			b.run(60 * time.Millisecond)
		}
		time.Sleep(twice + 30*time.Millisecond) // a single tap waits for a second one, by a real clock
		b.run(time.Second)
	}
	for _, how := range []string{"clock", "saver", "night saver", "off"} {
		t.Run(how, func(t *testing.T) {
			t.Parallel()
			for _, c := range []struct {
				n, times, dy int
				want         string
			}{{1, 1, 0, "play"}, {1, 2, 0, "stop"}, {2, 1, 0, "mute"}, {3, 1, 0, "talk"}, {4, 1, 0, "restart"}, {3, 1, -200, "intercom"}, {1, 1, -200, ""}} {
				b := newBench(t, 1280, 800, false)
				b.run(6 * time.Second)
				for k, v := range ways {
					b.set(k, v)
				}
				b.set("saver.kind", "aurora")
				b.Do.Call = func(what, who string) {}
				b.Others = []kin.Peer{{ID: "k", Name: "Kitchen"}}
				switch how {
				case "night saver":
					b.set("night.on", true)
					b.set("night.by", "always")
					b.run(time.Second)
					b.Saver()
				case "saver":
					b.Saver()
				case "off":
					b.Off()
				}
				b.run(2 * time.Second)
				if rests := b.saved.to == 1; rests != (how != "clock") || b.sleeping != (how == "off") {
					t.Fatal(how, "is not how it is")
				}
				b.did = nil
				want := c.want
				if want == "intercom" {
					want = ""
				}
				if how == "off" && c.n*c.times == 1 { // it was dark: the tap was for the light
					want = ""
				}
				tap(b, c.n, c.times, c.dy)
				if got := strings.Join(b.did, " "); got != want || (c.want == "intercom") != b.picking {
					t.Errorf("%s: %d fingers %d times by %d did %q, not %q (%v)", how, c.n, c.times, c.dy, got, want, b.picking)
				}
				if b.sleeping || b.saved.to != 0 || b.nap.lasts(b.at) || len(b.fingers) != 0 {
					t.Errorf("%s: %d fingers left it asleep", how, c.n)
				}
				if k := b.at_().kind; k != "home" {
					t.Errorf("%s: %d fingers pressed what is below, and went to %s", how, c.n, k)
				}
			}
		})
	}
}

// What would only rest again wakes, and photos turn without going away.
func TestTapsBack(t *testing.T) {
	for _, c := range []struct {
		does, kind string
		off        bool // the screen, before
		rests, out bool // afterwards
		turned     int
	}{
		{does: "saver", kind: "clock"}, {does: "saver", kind: "clock", off: true}, {does: "screen", kind: "clock", off: true}, {does: "off", kind: "clock", off: true},
		{does: "screen", kind: "clock", rests: true, out: true}, {does: "nothing", kind: "clock"},
		{does: "photo-next", kind: "photos", rests: true, turned: 1}, {does: "photo-next", kind: "clock"},
	} {
		b := newBench(t, 1280, 800, false)
		b.run(6 * time.Second)
		b.Do.Photo = somePhoto
		turned := 0
		b.Do.Turn = func(bool) bool { turned++; return true }
		b.set("saver.kind", c.kind)
		b.set("gesture.two.tap", c.does)
		if b.Saver(); c.off {
			b.Off()
		}
		b.run(3 * time.Second)
		least := 1.
		for _, p := range []hw.Phase{hw.Down, hw.Up} {
			for i := range 2 {
				b.touch(hw.Touch{Phase: p, ID: i, X: 500 + 100*i, Y: 380, At: b.at})
				b.run(40 * time.Millisecond)
				least = min(least, b.saved.v)
			}
		}
		b.run(time.Second)
		if (b.saved.to == 1) != c.rests || b.sleeping != c.out || turned != c.turned {
			t.Errorf("%+v: rests %v, off %v, turned %d", c, b.saved.to, b.sleeping, turned)
		}
		if c.turned > 0 && least != 1 {
			t.Errorf("the photos went to %v and came back", least)
		}
	}
}

// Behind the screensaver there may be controls: two quick touches wake the screen, and do not reach them.
func TestWakesOnly(t *testing.T) {
	b := newBench(t, 1280, 800, false)
	b.run(6 * time.Second)
	b.set("gesture.tap", "nothing")
	b.set("gesture.double", "nothing")
	b.set("saver.kind", "clock")
	b.Saver()
	b.run(3 * time.Second)
	b.tap(640, 560) // the weather is there
	b.tap(640, 560)
	b.run(time.Second)
	if b.at_().kind != "home" || b.saved.to != 0 {
		t.Error("it went to", b.at_().kind)
	}
	b.tap(640, 560)
	b.run(time.Second)
	if b.at_().kind != "weather" {
		t.Error("awake, it stayed at", b.at_().kind)
	}
}

// Several fingers that slide take the volume or the brightness with them: from where it was, all of it over
// about the whole screen, with one click for the volume at the end. The swipes along that line rest meanwhile.
func TestSlides(t *testing.T) {
	for _, c := range []struct {
		key, does, how string
		n, dx, dy      int
		stagger        time.Duration
		vol, bright    float64 // it was 40 and 50
		did            string
	}{
		{key: "three", does: "volume", n: 3, dy: -278, vol: 80, bright: 50}, {key: "three", does: "volume", n: 3, dy: 700, bright: 50}, {key: "three", does: "bright", n: 3, dy: -278, vol: 40, bright: 90},
		{key: "three", does: "volume", n: 3, dy: -278, stagger: 40 * time.Millisecond, vol: 80, bright: 50},
		{key: "two", does: "volume", n: 2, dy: 118, vol: 25, bright: 50}, {key: "four", does: "bright", n: 4, dy: 118, vol: 40, bright: 35},
		{key: "three.across", does: "volume", n: 3, dx: 422, vol: 80, bright: 50}, {key: "two.across", does: "bright", n: 2, dx: -329, vol: 40, bright: 20},
		{key: "three", does: "volume", n: 3, dx: 422, vol: 40, bright: 50, did: "stop"}, // the other line is still a swipe
		{key: "three", does: "volume", n: 3, dy: -8, vol: 40, bright: 50, did: "play"},  // and a tap is a tap
		{key: "three", does: "nothing", n: 3, dy: -278, vol: 40, bright: 50},
		{key: "three", does: "swipe", n: 3, dy: -278, vol: 40, bright: 50, did: "talk"},
		{key: "three", does: "volume", how: "saver", n: 3, dy: -278, vol: 80, bright: 50}, {key: "three", does: "bright", how: "saver", n: 3, dy: -278, vol: 40, bright: 90},
		{key: "three", does: "volume", how: "off", n: 3, dy: -278, vol: 80, bright: 50},
	} {
		b := newBench(t, 1280, 800, false)
		b.run(6 * time.Second)
		for k, v := range map[string]any{"bright.auto": false, "bright.level": 50, "sound.level": 40, "saver.kind": "clock", "gesture.two.across": "nothing", "sound.click": true,
			"gesture.three.up": "talk", "gesture.three.down": "mute", "gesture.three.right": "stop", "gesture.three.tap": "play", "gesture." + c.key: c.does} {
			b.set(k, v)
		}
		switch c.how {
		case "saver":
			b.Saver()
		case "off":
			b.Off()
		}
		b.run(3 * time.Second)
		clicks, last := 0, 0.
		b.Do.Tick = func(what string, _ int, k float64) {
			clicks++
			last = k
			if tap := strings.HasSuffix(c.key, "tap") || c.key == "double" || c.key == "hold" || c.did == "play"; !tap && what == surface.Tap {
				t.Errorf("%s sounds like a key", c.key)
			}
		}
		b.Do.Sound = func(string) { clicks++ } // how loud it is now
		b.did = nil
		at := func(p hw.Phase, i int, k float64) {
			b.touch(hw.Touch{Phase: p, ID: i, X: 500 + 90*i + int(float64(c.dx)*k), Y: 400 + int(float64(c.dy)*k), At: b.at})
		}
		var seen []float64
		for i := range c.n {
			at(hw.Down, i, 0)
			b.run(max(c.stagger, time.Millisecond))
		}
		steps := 40
		if c.did == "play" { // it is over sooner
			steps = 8
		}
		for f := 1; f <= steps; f++ {
			for i := range c.n {
				at(hw.Move, i, float64(f)/float64(steps))
			}
			b.run(30 * time.Millisecond)
			seen = append(seen, b.Set.Num("sound.level")+b.Set.Num("bright.level"))
		}
		during := clicks
		for i := range c.n {
			at(hw.Up, i, 1)
		}
		b.run(time.Second)
		vol, bright := b.Set.Num("sound.level"), b.Set.Num("bright.level")
		if abs(int(vol-c.vol)) > 5 || abs(int(bright-c.bright)) > 5 || strings.Join(b.did, " ") != c.did {
			t.Errorf("%+v: volume %v, brightness %v, did %v", c, vol, bright, b.did)
		}
		if c.did == "" && (c.does == "volume" || c.does == "bright") {
			slices.Sort(seen)
			if seen = slices.Compact(seen); len(seen) < 12 || !b.hud.till.After(b.at.Add(-2*time.Second)) {
				t.Errorf("%+v: it did not follow, or not show it: %v", c, seen)
			}
			if want := map[string]int{"volume": 1}[c.does]; during != 0 || clicks != want || last > .5 {
				t.Errorf("%+v: %d clicks on the way, %d in all, the last %v", c, during, clicks, last)
			}
		}
		if b.sleeping || b.saved.to != 0 || b.many != (many{}) {
			t.Errorf("%+v: it was left behind, or asleep: %+v", c, b.many)
		}
	}
}

// The device's own volume and brightness go in the steps somebody chose, from wherever they are.
func TestSteps(t *testing.T) {
	b := newBench(t, 1280, 800, false)
	b.run(6 * time.Second)
	b.set("bright.auto", false)
	b.set("sound.level", 43)
	b.Act("volume-up")
	if v := b.Set.Num("sound.level"); v != 48 {
		t.Error("louder as ever:", v)
	}
	b.set("touch.step", "20")
	if b.run(time.Second); b.surf.Stride != 20 {
		t.Error("the panels did not hear of it")
	}
	for _, c := range []struct {
		do   string
		want float64
	}{{"volume-up", 60}, {"volume-up", 80}, {"volume-down", 60}} {
		if b.Act(c.do); b.Set.Num("sound.level") != c.want {
			t.Errorf("%s: %v, not %v", c.do, b.Set.Num("sound.level"), c.want)
		}
	}
	b.set("bright.level", 50)
	if b.Act("brighter"); b.Set.Num("bright.level") != 60 {
		t.Error("brighter:", b.Set.Num("bright.level"))
	}
	b.set("gesture.three", "volume")
	b.set("sound.level", 43)
	b.run(time.Second)
	seen := map[float64]bool{}
	for f := 0; f <= 30; f++ {
		for i := range 3 {
			b.touch(hw.Touch{Phase: map[bool]hw.Phase{true: hw.Down, false: hw.Move}[f == 0], ID: i, X: 500 + 90*i, Y: 400 - 10*f, At: b.at})
		}
		b.run(20 * time.Millisecond)
		seen[b.Set.Num("sound.level")] = true
	}
	if len(seen) != 3 || !seen[43] || !seen[60] || !seen[80] {
		t.Error("the slide went over", seen)
	}
	for i := range 3 {
		b.touch(hw.Touch{Phase: hw.Up, ID: i, X: 500 + 90*i, Y: 100, At: b.at})
	}
	b.Act("panel")
	b.run(time.Second)
	b.tap(900, 160)
	if v := b.Set.Num("sound.level"); math.Mod(v, 20) != 0 || v == 80 {
		t.Error("the quick panel made it", v)
	}
}

// A button on the screen goes down under the finger and comes up with it; a row in a list only once it was a tap.
func TestPressAndLift(t *testing.T) {
	b := newBench(t, 1280, 800, false)
	b.run(6 * time.Second)
	var got []string
	b.Do.Tick = func(string, int, float64) { got = append(got, "down") }
	b.Do.Lift = func(time.Duration) { got = append(got, "up") }
	b.OpenSettings("display")
	b.run(2 * time.Second)
	for _, c := range []struct {
		roll  bool
		press string
		all   string
	}{{false, "down", "down up"}, {true, "", "down up"}} {
		got = nil
		f := &finger{on: onSettings, at: b.at}
		at := hw.Touch{Phase: hw.Down, At: b.at}
		v := b.view(onSettings)
		for i := range v.parts {
			if p := &v.parts[i]; p.tap != nil && p.roll == c.roll && p.r.Min.Y >= 0 && p.r.Max.Y < 800 {
				at.X, at.Y = (p.r.Min.X+p.r.Max.X)/2, (p.r.Min.Y+p.r.Max.Y)/2
				if v.hit(at.X, at.Y, b.u) == p {
					break
				}
			}
		}
		b.press(0, f, at)
		if s := strings.Join(got, " "); s != c.press {
			t.Errorf("roll %v: at first %q", c.roll, s)
		}
		at.Phase = hw.Up
		b.up(0, f, at, b.at)
		if s := strings.Join(got, " "); s != c.all {
			t.Errorf("roll %v: in all %q", c.roll, s)
		}
	}
	b.set("sound.click", false)
	got = nil
	b.click(surface.Tap, 1)
	b.lift(0)
	if len(got) != 0 {
		t.Error("it sounds although that is off:", got)
	}
}

// The sliders of the quick panel have notches of their own all the way, and the volume says how loud it is at the end.
func TestPanelNotches(t *testing.T) {
	b := newBench(t, 1280, 800, false)
	b.set("sound.level", 20.)
	b.run(6 * time.Second)
	b.Act("panel")
	b.run(time.Second)
	n, others, ends := 0, 0, 0
	b.Do.Tick = func(what string, _ int, _ float64) {
		if what == surface.Notch {
			n++
		} else {
			others++
		}
	}
	b.Do.Sound = func(string) { ends++ }
	p := b.view(onPanel)
	for _, id := range []string{"bright", "volume"} {
		n, others, ends = 0, 0, 0
		for i := range p.parts {
			if r := p.parts[i].r; p.parts[i].id == id {
				b.drag(r.Min.X+r.Dx()/4, r.Min.Y+r.Dy()/2, r.Min.X+r.Dx()*3/4, r.Min.Y+r.Dy()/2, 30, true)
				break
			}
		}
		if want := map[string]int{"volume": 1}[id]; n < 12 || others != 0 || ends != want {
			t.Errorf("%s: %d notches on the way, %d other touches, %d sounds at the end", id, n, others, ends)
		}
	}
}
