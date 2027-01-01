package ui

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bruhautomation/igor/internal/hw"
	"github.com/bruhautomation/igor/internal/surface"
)

// How a page turns under a finger, on a device that is quick and on one that needs a while for each picture.
func TestSwipes(t *testing.T) {
	t.Parallel()
	const ms = time.Millisecond
	for _, c := range []struct {
		name   string
		dx, dy int // in hundredths of the screen's smaller side
		over   time.Duration
		rest   time.Duration // before the finger is lifted
		turns  bool
	}{
		{"a short flick", 9, 0, 80 * ms, 0, true},
		{"a very short one", 5, 0, 60 * ms, 0, true},
		{"a natural swipe", 25, 4, 160 * ms, 0, true},
		{"a thumb's curve", 14, 15, 120 * ms, 0, true},
		{"a flick whose end is noticed late", 12, 0, 100 * ms, 140 * ms, true},
		{"a touch that only trembles", 1, 0, 100 * ms, 0, false},
		{"a slow one, a quarter of the way", 45, 0, 900 * ms, 200 * ms, true},
		{"a little, slowly, and back", 15, 0, 900 * ms, 200 * ms, false},
		{"up", 3, 30, 120 * ms, 0, false},
	} {
		for _, frame := range []time.Duration{16 * ms, 45 * ms, 120 * ms} {
			b := newBench(t, 1280, 720)
			b.run(6 * time.Second)
			if b.at_().kind != "home" || b.strip.v != 1 || b.topLayer() != onBase {
				t.Fatalf("it starts at %v of %v", b.at_(), b.strip.v)
			}
			swipe(b, c.dx, c.dy, c.over, c.rest, frame)
			b.run(time.Second)
			if got := b.at_().kind == "weather"; got != c.turns {
				t.Errorf("%s, with %v for a picture: turned %v", c.name, frame, got)
			}
			swipe(b, -c.dx, c.dy, c.over, c.rest, frame)
			b.run(time.Second)
			if b.at_().kind != "home" {
				t.Errorf("%s, with %v for a picture: the way back went to %v", c.name, frame, b.at_().kind)
			}
		}
	}
}

// swipe has a finger go by, 100 times a second. The shell hears of it once a picture, of all that came since.
func swipe(b *bench, dx, dy int, over, rest, frame time.Duration) {
	at, x, y := b.at, 640, 360
	all := []hw.Touch{{ID: 1, Phase: hw.Down, X: x, Y: y, At: at}}
	n := int(over / (10 * time.Millisecond))
	for i := 1; i <= n; i++ {
		all = append(all, hw.Touch{ID: 1, Phase: hw.Move, X: x + dx*720/100*i/n, Y: y + dy*720/100*i/n, At: at.Add(time.Duration(i) * 10 * time.Millisecond)})
	}
	last := all[len(all)-1]
	last.Phase, last.At = hw.Up, last.At.Add(rest+8*time.Millisecond)
	all = append(all, last)
	for len(all) > 0 {
		b.at = b.at.Add(frame)
		for len(all) > 0 && !all[0].At.After(b.at) {
			b.touch(all[0])
			all = all[1:]
		}
	}
}

// Somebody who swipes again while the page still moves gets one further, or back to where they were.
func TestSwipeAgain(t *testing.T) {
	t.Parallel()
	b := newBench(t, 1280, 720)
	b.set("calendar.page", true)
	b.run(6 * time.Second)
	for i := range b.pages {
		if b.pages[i].kind == "home" {
			b.strip.set(float64(i))
		}
	}
	was := b.strip.to
	if was < 1 {
		t.Skip("nothing before home")
	}
	swipe(b, 10, 0, 80*time.Millisecond, 0, 16*time.Millisecond)
	b.run(60 * time.Millisecond)
	if b.strip.v == b.strip.to || b.strip.to != was-1 {
		t.Fatalf("at %v, on the way to %v", b.strip.v, b.strip.to)
	}
	swipe(b, -10, 0, 80*time.Millisecond, 0, 16*time.Millisecond)
	if b.strip.to != was {
		t.Errorf("back at once went to %v, not %v", b.strip.to, was)
	}
	b.run(time.Second)
	b.strip.set(0)
	if len(b.pages) < 3 {
		return
	}
	for range 2 {
		swipe(b, -10, 0, 80*time.Millisecond, 0, 16*time.Millisecond)
		b.run(60 * time.Millisecond)
	}
	if b.strip.to != 2 {
		t.Errorf("two swipes in a row went to %v", b.strip.to)
	}
}

// A swipe that begins on a button does not sound like one. A tap does, and so does a finger that stays.
func TestSwipeIsNoPress(t *testing.T) {
	t.Parallel()
	const ms = time.Millisecond
	b := newBench(t, 1280, 720)
	b.run(6 * time.Second)
	var got []string
	b.Do.Tick = func(what string, _ float64) { got = append(got, what) }
	b.Do.Lift = func(time.Duration) { got = append(got, "up") }
	b.Act("panel")
	b.run(time.Second)
	x, y := 0, 0
	for _, p := range b.view(onPanel).parts {
		if p.tap != nil && p.slide == nil && !p.roll {
			x, y = (p.r.Min.X+p.r.Max.X)/2, (p.r.Min.Y+p.r.Max.Y)/2
		}
	}
	if x == 0 {
		t.Fatal("there is no button")
	}
	for _, c := range []struct {
		name         string
		dx, dy       int
		before, over time.Duration // it rests, then goes there
		want         string
	}{
		{"a swipe across", 200, 0, 0, 120 * ms, ""},
		{"a slow one", 200, 0, 0, 700 * ms, ""},
		{"a swipe up", 0, -200, 0, 120 * ms, ""},
		{"one after a rest", 200, 0, 400 * ms, 120 * ms, "tap"},
	} {
		b.panel.set(1)
		b.run(300 * ms)
		got = nil
		b.finger(hw.Down, x, y)
		b.run(c.before)
		for i := 1; i <= 10; i++ {
			b.run(c.over / 10)
			b.finger(hw.Move, x+c.dx*i/10, y+c.dy*i/10)
		}
		b.finger(hw.Up, x+c.dx, y+c.dy)
		b.run(300 * ms)
		if s := strings.Join(got, " "); s != c.want {
			t.Errorf("%s: heard %q, not %q", c.name, s, c.want)
		}
	}
	for _, long := range []time.Duration{60 * ms, 400 * ms} {
		b.panel.set(1)
		b.run(300 * ms)
		got = nil
		b.finger(hw.Down, x, y)
		b.run(long)
		b.finger(hw.Up, x, y)
		if s := strings.Join(got, " "); s != "tap up" {
			t.Errorf("a tap of %v: heard %q", long, s)
		}
		b.run(300 * ms)
	}
}

// The same on a room's page, whose keys belong to the panel: the page turns, and the key is neither heard nor pressed.
func TestSwipeOverKeys(t *testing.T) {
	t.Parallel()
	b := newBench(t, 1280, 800)
	b.run(6 * time.Second)
	if err := json.Unmarshal([]byte(`{"name":"Lab","theme":"evening","pages":[{"name":"One","parts":[{"kind":"key","name":"Bright","press":"scene.bright","at":[340,100,600,600]}]},{"name":"Two","parts":[]}]}`), &b.room); err != nil {
		t.Fatal(err)
	}
	b.from, b.castUp, b.castHouse = "igor", true, true
	b.refreshRoom()
	var got []string
	b.Do.Tick = func(what string, _ float64) { got = append(got, what) }
	b.Do.Lift = func(time.Duration) { got = append(got, "up") }
	b.surf.Send = func(surface.Command) { got = append(got, "sent") }
	for i := 0; i < 400 && b.surf.Building(); i++ {
		b.run(40 * time.Millisecond)
		time.Sleep(5 * time.Millisecond)
	}
	for _, c := range []struct {
		dx   int
		over time.Duration
		want string
		page float64
	}{{0, 60 * time.Millisecond, "tap up sent", 0}, {0, 500 * time.Millisecond, "tap up sent", 0}, {15, 90 * time.Millisecond, "swipe", -1}, {30, 500 * time.Millisecond, "swipe", -1}} {
		b.Show("room")
		b.run(2 * time.Second)
		was := b.strip.to
		if b.at_().kind != "room" {
			t.Fatalf("at %v", b.at_())
		}
		got = nil
		swipe(b, c.dx, 0, c.over, 0, 16*time.Millisecond)
		if b.strip.to != was+c.page {
			t.Errorf("%+v: from page %v to %v", c, was, b.strip.to)
		}
		b.run(500 * time.Millisecond)
		if s := strings.Join(got, " "); s != c.want {
			t.Errorf("%+v: %q", c, s)
		}
	}
}

// Between the pages of a room's panel only its keys go. A swipe back from any of them leads to the clock, one
// the other way nowhere, and from the clock the panel opens with its first page.
func TestPanelSwipes(t *testing.T) {
	t.Parallel()
	b := newBench(t, 1280, 800)
	b.run(6 * time.Second)
	if err := json.Unmarshal([]byte(`{"name":"Lab","theme":"evening","pages":[{"name":"One","parts":[]},{"name":"Two","parts":[]},{"name":"Two tall","under":2,"parts":[]},{"name":"Three","parts":[]}]}`), &b.room); err != nil {
		t.Fatal(err)
	}
	b.from, b.castUp, b.castHouse = "igor", true, true
	b.refreshRoom()
	ready := func() {
		for i := 0; i < 400 && b.surf.Building(); i++ {
			b.run(40 * time.Millisecond)
			time.Sleep(5 * time.Millisecond)
		}
		b.run(2 * time.Second)
	}
	at := func(why, kind string, n int) {
		t.Helper()
		if got := b.at_().kind; got != kind || b.surf.At() != n {
			t.Errorf("%s: at %s with page %d of the panel, not %s with %d", why, got, b.surf.At(), kind, n)
		}
	}
	ready()
	go_ := func(dx int) {
		swipe(b, dx, 0, 120*time.Millisecond, 0, 16*time.Millisecond)
		b.run(2 * time.Second)
	}
	for n := range b.room.Pages {
		go_(-20)
		at("from the clock", "room", 0)
		b.surf.Page(n) // as a key does
		ready()
		at("a key", "room", n)
		go_(-20)
		at("a swipe past the end", "room", n)
		go_(20)
		at("a swipe back", "home", 0)
	}
	// who thinks better of it stays, and past the end it only gives a little
	b.Show("room")
	b.surf.Page(3)
	ready()
	for _, to := range []int{300, 980} {
		b.drag(640, 400, to, 400, 10, false)
		b.run(40 * time.Millisecond)
		if v := b.strip.v - 2; to > 640 && v > -.2 || to < 640 && (v <= 0 || v > .22) {
			t.Errorf("a finger from 640 to %d moved it by %v", to, v)
		}
		b.shoot("panel-and-clock-" + strconv.Itoa(to))
		for i := range 10 {
			b.finger(hw.Move, to+(640-to)*(i+1)/10, 400)
			b.run(30 * time.Millisecond)
		}
		b.run(300 * time.Millisecond)
		b.finger(hw.Up, 640, 400)
		b.run(time.Second)
		at("back again", "room", 3)
	}
	go_(20)
	at("and back", "home", 0)
	// a button that was given the next page comes by all of them, but not by one that is under another
	for i, n := range []int{0, 1, 3, 3} {
		b.Act("next")
		ready()
		at("next "+string(rune('1'+i)), "room", n)
	}
	for i, n := range []int{1, 0} {
		b.Act("previous")
		ready()
		at("previous "+string(rune('1'+i)), "room", n)
	}
	b.Act("previous")
	ready()
	at("before the first", "home", 0)
}

// The demo has the weather, the calendar, the clock and a panel whose sliders move, and stays as it was left.
func TestDemo(t *testing.T) {
	t.Parallel()
	for _, size := range [][2]int{{1280, 800}, {800, 1280}} {
		b := newBench(t, size[0], size[1])
		b.Weather, b.House = nil, false
		b.Demo()
		for i := 0; i < 400 && (i < 20 || b.surf.Building()); i++ {
			b.run(40 * time.Millisecond)
			time.Sleep(5 * time.Millisecond)
		}
		if want := []page{{"calendar"}, {"weather"}, {"home"}, {"room"}}; !slices.Equal(b.pages, want) {
			t.Errorf("%v: pages %v", size, b.pages)
		}
		if !b.House || len(b.room.Pages) != 4 || // two rooms, each also for a screen that stands upright
			len(b.charts) != 1 || len(b.states) != len(b.room.Things) {
			t.Errorf("%v: house %v, %d pages, %d states of %d things", size, b.House, len(b.room.Pages), len(b.states), len(b.room.Things))
		}
		for _, id := range []string{"media_player.living_room", "media_player.kitchen"} {
			if b.states[id].M == nil || b.states[id].M.Art == "" {
				t.Errorf("%v: nothing plays on %s", size, id)
			}
		}
		b.Show("room")
		b.run(2 * time.Second)
		b.step(1) // past the living room's upright version, to the kitchen
		b.Demo()
		b.run(time.Second)
		if b.at_().kind != "room" || b.surf.At() != 2 {
			t.Errorf("%v: it does not stay where it was: %s, page %d", size, b.at_().kind, b.surf.At())
		}
	}
}
