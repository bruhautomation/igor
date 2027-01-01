package pages

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/bruhautomation/openigor/internal/cast"
	"github.com/bruhautomation/openigor/internal/surface"
)

// glass is a device's end of the line, by the code the devices have.
type glass struct {
	t    *testing.T
	link *cast.Link

	room    *surface.Room
	states  map[string]surface.State
	charts  map[string]surface.Chart
	frames  map[string]*cast.Frame
	notes   []string
	problem string
	clock   string
	house   *bool
	up      bool
	rooms   int
}

func newGlass(t *testing.T, srv *httptest.Server, key, version string) *glass {
	g := &glass{t: t, link: cast.New(cast.Hello{Secret: key, Name: "A glass", Width: 1280, Height: 800, Version: version}),
		states: map[string]surface.State{}, charts: map[string]surface.Chart{}, frames: map[string]*cast.Frame{}}
	g.link.To(strings.TrimPrefix(srv.URL, "http://"))
	go g.link.Run(t.Context())
	return g
}

// until takes in what is said until something is so.
func (g *glass) until(what string, is func() bool) {
	g.t.Helper()
	late := time.After(10 * time.Second)
	for !is() {
		select {
		case <-late:
			g.t.Fatal("it never was so: " + what)
		case m := <-g.link.Said():
			if m.Up != nil {
				g.up = *m.Up
			}
			if m.Room != nil {
				g.room, g.states, g.charts = m.Room, map[string]surface.State{}, map[string]surface.Chart{}
				g.problem = ""
				g.rooms++
			}
			for id, s := range m.States {
				g.states[id] = s
			}
			for k, c := range m.Charts {
				g.charts[k] = c
			}
			if m.Frame != nil {
				name := m.Frame.Camera
				if m.Frame.Large {
					name += "+"
				}
				g.frames[name] = m.Frame
			}
			if m.Note != "" {
				g.notes = append(g.notes, m.Note)
			}
			if m.Problem != "" {
				g.problem = m.Problem
			}
			if m.Clock != "" {
				g.clock = m.Clock
			}
			if m.House != nil {
				g.house = m.House
			}
		}
	}
}

func layout(t testing.TB, b *Book, name string) json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name + ".yaml")
	if err != nil {
		t.Fatal(err)
	}
	return doc(t, b, string(raw))
}

func doc(t testing.TB, b *Book, text string) json.RawMessage {
	t.Helper()
	d, err := b.Read(text)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func served(t *testing.T, b *Book, device string, d json.RawMessage) (*httptest.Server, Panel) {
	t.Helper()
	srv := httptest.NewServer(b.Handler())
	t.Cleanup(srv.Close)
	p, err := b.Save(Panel{Name: "Den", Doc: d})
	if err == nil {
		err = b.Give(device, p.ID)
	}
	if err != nil {
		t.Fatal(err)
	}
	return srv, p
}

func v(x float64) *float64 { return &x }

// A device shows its panel, follows the house, and does what is on it and nothing else.
func TestEndToEnd(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	b := openBook(t, h)
	srv, p := served(t, b, "wall", layout(t, b, "den"))
	g := newGlass(t, srv, b.Key("wall"), cast.Speaks)
	g.until("the room is there", func() bool { return g.room != nil && len(g.states) > 20 && g.clock != "" && g.house != nil && *g.house })
	if g.room.Name != "Den" || len(g.room.Pages) != 16 {
		t.Errorf("the room is %q with %d pages", g.room.Name, len(g.room.Pages))
	}
	if g.states["light.den_lamp_1"].V != 59 {
		t.Errorf("a light is %+v", g.states["light.den_lamp_1"])
	}
	// The house changes.
	h.becomes("light.den_lamp_1", "on", map[string]any{"brightness": 255})
	g.until("the light is brighter", func() bool { return g.states["light.den_lamp_1"].V == 100 })
	if g.rooms != 1 {
		t.Errorf("the room was sent %d times", g.rooms)
	}
	// A key does one thing, once.
	var key string
	for _, e := range g.room.Pages[0].Parts {
		if e.Kind == "key" && strings.HasPrefix(e.Press, "scene.") {
			key = e.Press
			break
		}
	}
	g.link.Send(surface.Command{ID: key, Press: true})
	soon(t, "the scene is on", func() bool { return len(h.called()) > 0 })
	g.link.Send(surface.Command{ID: "light.den_lamp_9", V: v(30), W: v(.5)})
	soon(t, "the light is set", func() bool { return len(h.called()) > 1 })
	time.Sleep(200 * time.Millisecond)
	want := []string{"scene.turn_on {} [" + key + "]", `light.turn_on {"brightness_pct":30,"color_temp_kelvin":4250} [light.den_lamp_9]`}
	if got := h.called(); !slices.Equal(got, want) {
		t.Errorf("Home Assistant was asked for %q", got)
	}
	// What is not on it is refused: other things, other ways, and what is only read there.
	for _, bad := range []any{
		surface.Command{ID: "scene.mood_99", Press: true}, surface.Command{ID: "fan.shop_thing_1", V: v(50)},
		surface.Command{ID: "lock.bolt_1", V: v(0)}, surface.Command{ID: "alarm_control_panel.thing_1", Press: true},
		surface.Command{ID: "unlock|lock.bolt_1", Press: true}, surface.Command{ID: "toggle|cover.thing_1", Press: true},
		surface.Command{ID: "climate.thing_1", V: v(100)}, surface.Command{ID: "light.lamp_99", V: v(5)},
		map[string]any{"id": "homeassistant.restart", "press": true},
	} {
		n := len(g.notes)
		g.link.Send(bad)
		g.until(fmt.Sprintf("%+v is refused", bad), func() bool { return len(g.notes) > n })
	}
	if got := h.called(); len(got) != 2 {
		t.Errorf("refused, and still: %q", got[2:])
	}
	// What did not work is said, and the control goes back.
	h.mu.Lock()
	h.refuse = "light.turn_on"
	h.mu.Unlock()
	delete(g.states, "light.den_lamp_9")
	g.link.Send(surface.Command{ID: "light.den_lamp_9", V: v(80)})
	g.until("the light is told again", func() bool {
		_, ok := g.states["light.den_lamp_9"]
		return ok && strings.Contains(g.notes[len(g.notes)-1], "stuck")
	})

	// A change of the panel is there at once, and with it what may be done.
	began := time.Now()
	n := 0
	p.Doc = doc(t, b, `{name: Den, pages: [{name: One, parts: [{kind: dial, at: [58, 100, 300, 300], of: fan.shop_thing_1}]}]}`)
	if _, err := b.Save(p); err != nil {
		t.Fatal(err)
	}
	g.until("the new page is there", func() bool { return len(g.room.Pages) == 1 && len(g.states) == 1 })
	if took := time.Since(began); took > time.Second {
		t.Errorf("a change took %v", took)
	}
	g.link.Send(surface.Command{ID: "fan.shop_thing_1", V: v(75)})
	soon(t, "the fan is set", func() bool { c := h.called(); return strings.HasPrefix(c[len(c)-1], "fan.set_percentage") })
	n = len(g.notes)
	g.link.Send(surface.Command{ID: key, Press: true})
	g.until("the old key is refused", func() bool { return len(g.notes) > n })

	// What goes away in the house stays on the page as gone, and comes back.
	h.becomes("fan.shop_thing_1", "", nil)
	g.until("the fan is gone", func() bool { return g.states["fan.shop_thing_1"].Gone })
	n = len(g.notes)
	g.link.Send(surface.Command{ID: "fan.shop_thing_1", V: v(75)})
	g.until("a thing that is gone is refused", func() bool { return len(g.notes) > n })
	h.becomes("fan.shop_thing_1", "on", map[string]any{"supported_features": 49., "percentage": 25., "percentage_step": 25.})
	g.until("the fan is back", func() bool { s, ok := g.states["fan.shop_thing_1"]; return ok && !s.Gone && s.V == 25 })

	// Home Assistant goes, and comes back.
	h.hangUp()
	g.until("no house", func() bool { return !*g.house })
	g.until("a house", func() bool { return *g.house })

	// No panel, and no device any more.
	if err := b.Remove(p.ID); err != nil {
		t.Fatal(err)
	}
	g.until("it says why there is nothing", func() bool { return g.problem != "" })
}

// Who has no secret of ours is turned away, and soon not even heard.
func TestStrangers(t *testing.T) {
	t.Parallel()
	b, err := Open(t.TempDir(), &Live{})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()
	key := b.Key("wall")
	if len(key) < 32 || key != b.Key("wall") || key == b.Key("desk") {
		t.Error("a key is long, stays, and is a device's own")
	}
	at := "ws" + strings.TrimPrefix(srv.URL, "http") + "/controls"
	say := func(first string) (string, int) {
		c, resp, err := websocket.DefaultDialer.Dial(at, nil)
		if err != nil {
			return "", resp.StatusCode
		}
		defer c.Close()
		_ = c.WriteMessage(websocket.TextMessage, []byte(first))
		_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
		_, raw, _ := c.ReadMessage()
		return string(raw), 101
	}
	if got, _ := say(`{"secret":"` + key + `","version":"0.4.0"}`); !strings.Contains(got, "clock") {
		t.Errorf("the device heard %q", got)
	}
	for _, bad := range []string{`{"secret":""}`, `{"secret":"` + key[:31] + `"}`, `{"secret":"` + key + `x"}`, `{}`, `[`, `{"secret":7}`, strings.Repeat("x", 9000)} {
		if got, code := say(bad); got != "" || code != 101 {
			t.Errorf("%.40q heard %q, %d", bad, got, code)
		}
	}
	code := 0
	for range mostWrong + 1 {
		_, code = say(`{"secret":"no"}`)
	}
	if code != http.StatusTooManyRequests {
		t.Errorf("after many wrong ones it still answers %d", code)
	}
	for path, want := range map[string]int{"/": 404, "/pages.json": 404, "/controls/x": 404} {
		if resp, err := http.Get(srv.URL + path); err != nil || resp.StatusCode != want {
			t.Errorf("%s: %v %v", path, resp, err)
		}
	}
}

const newParts = `
name: Den
pages:
  - name: Home
    parts:
      - {kind: weather, at: [58, 90, 560, 240], of: weather.thing_1}
      - {kind: calendar, at: [640, 90, 582, 540], of: [calendar.family, calendar.work], names: [All of us, Work], name: Coming up}
      - {kind: media, at: [58, 350, 560, 280], of: media_player.thing_1, name: Speaker}
      - {kind: key, at: [58, 660, 300, 90], name: Bright, run: scene.den_mood_1}
`

func withPlans(h *home) *home {
	for id, name := range map[string]string{"calendar.family": "Family", "calendar.work": "Work"} {
		h.becomes(id, "off", map[string]any{"friendly_name": name})
	}
	h.becomes("media_player.thing_1", "playing", map[string]any{"media_title": "A Song With Quite a Long Name", "media_artist": "Somebody and the Others",
		"entity_picture": "/api/media_player_proxy/media_player.thing_1?token=abc&cache=1", "volume_level": .35, "supported_features": 8320575.})
	return h
}

// The weather, the calendar and the player reach a device that can draw them; an older one gets the rest.
func TestNewParts(t *testing.T) {
	t.Parallel()
	h := withPlans(newHome(t))
	b := openBook(t, h)
	srv, p := served(t, b, "wall", doc(t, b, newParts))
	if err := b.Give("old", p.ID); err != nil {
		t.Fatal(err)
	}
	g := newGlass(t, srv, b.Key("wall"), cast.Speaks)
	g.until("the page is there", func() bool { return g.room != nil && len(g.states) > 0 })
	if len(g.room.Pages[0].Parts) != 4 {
		t.Fatalf("there are %d parts", len(g.room.Pages[0].Parts))
	}
	m := g.states["media_player.thing_1"]
	if m.M == nil || m.M.Title != "A Song With Quite a Long Name" || m.M.Is != "playing" || m.M.Art == "" || strings.Contains(m.M.Art, "abc") || m.V != 35 {
		t.Errorf("what plays is %+v %+v", m, m.M)
	}
	if len(g.charts) != 0 {
		t.Error("nobody looks, and the weather was asked for")
	}
	g.link.Send(map[string]bool{"up": true})
	g.until("the weather and the calendar are there", func() bool { return len(g.charts) == 2 })
	if w := g.charts["weather1"]; w.Now == nil || w.Now.Says != "Cloudy" || len(w.Days) != mostDays || w.Days[0].Name != "Today" {
		t.Errorf("the weather is %+v", w)
	}
	c := g.charts["calendar1"]
	if len(c.Events) != 6 || c.Events[0].Name != "Under way 1" || !c.Events[0].Now || c.Events[0].Day != "Today" || c.Events[1].Of != 2 {
		t.Errorf("the calendar is %+v", c)
	}
	g.link.Send(map[string]any{"watch": map[string][3]int{"media_player.thing_1": {120, 120, 0}, "camera.view_1+": {300, 200, 1}}})
	g.until("the cover is there", func() bool { return g.frames["media_player.thing_1"] != nil })
	if f := g.frames["media_player.thing_1"]; f.Image.Rect.Dx() != 120 || f.Image.Rect.Dy() != 120 {
		t.Errorf("the cover is %v", f.Image.Rect)
	}
	g.link.Send(surface.Command{ID: "play_pause|media_player.thing_1", Press: true})
	soon(t, "it is paused", func() bool { return len(h.called()) > 0 })
	h.becomes("media_player.thing_1", "playing", map[string]any{"media_title": "The Next One", "entity_picture": "/api/media_player_proxy/media_player.thing_1?token=abc&cache=2"})
	was := g.frames["media_player.thing_1"]
	g.until("the next cover is there", func() bool {
		return g.frames["media_player.thing_1"] != was && g.states["media_player.thing_1"].M.Title == "The Next One"
	})
	h.mu.Lock()
	covers, views := h.asked["media_player.thing_1"], h.asked["camera.view_1"]
	h.mu.Unlock()
	if got := h.called(); covers != 2 || views != 0 || len(got) != 1 || got[0] != "media_player.media_play_pause {} [media_player.thing_1]" {
		t.Errorf("%d covers and %d pictures of a camera that is not on it; %q", covers, views, got)
	}
	old := newGlass(t, srv, b.Key("old"), "0.3.3")
	old.until("the old one has its page", func() bool { return old.room != nil })
	if parts := old.room.Pages[0].Parts; len(parts) != 1 || parts[0].Kind != "key" {
		t.Errorf("an old one was sent %+v", parts)
	}
}

// A camera's pictures come one after the other as they are drawn, and only while they are looked at.
func TestCameras(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	b := openBook(t, h)
	srv, _ := served(t, b, "wall", layout(t, b, "den"))
	g := newGlass(t, srv, b.Key("wall"), cast.Speaks)
	g.until("the room is there", func() bool { return g.room != nil && len(g.states) > 0 })
	g.link.Send(map[string]any{"watch": map[string][3]int{"camera.view_1+": {320, 180, 1}, "camera.view_1": {160, 90, 0}, "camera.view_2": {160, 90, 0}}})
	g.until("all three are there", func() bool { return len(g.frames) == 3 })
	first := g.frames["camera.view_1+"]
	if first.Image.Rect.Dx() != 320 || first.Image.Rect.Dy() != 180 {
		t.Errorf("it is %v", first.Image.Rect)
	}
	time.Sleep(600 * time.Millisecond) // it was not drawn yet, so no other comes
	h.mu.Lock()
	n := h.asked["camera.view_1"]
	h.mu.Unlock()
	if n != 2 {
		t.Errorf("asked for %d times before the first was drawn", n)
	}
	g.link.Send(map[string]bool{"got": true})
	g.until("the next is there", func() bool { return g.frames["camera.view_1+"] != first })
	g.link.Send(map[string]any{"watch": map[string][3]int{}})
	time.Sleep(200 * time.Millisecond)
	h.mu.Lock()
	n = h.asked["camera.view_1"]
	h.mu.Unlock()
	time.Sleep(600 * time.Millisecond)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.asked["camera.view_1"] != n {
		t.Error("nobody looks, and it is still asked for")
	}
}

// The one key that changes with the day does all it says, and nothing of what it does not.
func TestNow(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	b := openBook(t, h)
	d := layout(t, b, "more")
	for _, part := range []string{"evening", "night"} {
		h.mu.Lock()
		h.calls = nil
		h.mu.Unlock()
		v := b.l.view()
		m, err := build(&v, must(fromJSON(d)), asks{name: "Den", when: "day", part: part, icons: h.Icons})
		if err != nil {
			t.Fatal(part, err)
		}
		p, ok := m.presses["now"]
		if !ok || p.now.blinds != "close" || p.now.run == "" || len(p.of) == 0 {
			t.Fatalf("%s: %+v %+v", part, p, p.now)
		}
		(&session{b: b}).press(t.Context(), p, 0)
		got := h.called()
		if len(got) != 1+len(p.of) || !strings.HasPrefix(got[0], "scene.turn_on") {
			t.Errorf("%s: %q", part, got)
		}
		for _, c := range got[1:] {
			if !strings.HasPrefix(c, "cover.close_cover") && !strings.HasPrefix(c, `cover.set_cover_position {"position":0}`) {
				t.Errorf("%s: %q", part, c)
			}
		}
	}
}

// A device that comes twice, and a file with a page that is no good any more.
func TestStays(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	b := openBook(t, h)
	srv, _ := served(t, b, "wall", layout(t, b, "den"))
	one := newGlass(t, srv, b.Key("wall"), cast.Speaks)
	one.until("a room", func() bool { return one.room != nil })
	two := newGlass(t, srv, b.Key("wall"), cast.Speaks)
	two.until("a room too", func() bool { return two.room != nil && len(two.states) > 0 })
	h.becomes("light.den_lamp_1", "off", nil)
	two.until("it follows the house", func() bool { return two.states["light.den_lamp_1"].V == 0 })

	// As another hand left it in the file: the good part is shown, the other is left out.
	raw, err := os.ReadFile(b.path)
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]any
	_ = json.Unmarshal(raw, &file)
	bad := `{"pages":[{"name":"One","parts":[{"kind":"wheel","at":[1,1,90,90]},{"kind":"fader","at":[58,100,160,400],"of":"light.den_lamp_1"}]}]}`
	for _, one := range file["panels"].([]any) {
		one.(map[string]any)["doc"] = json.RawMessage(bad)
	}
	raw, _ = json.Marshal(file)
	if err := os.WriteFile(b.path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	again, err := Open(filepath.Dir(b.path), b.l)
	if err != nil {
		t.Fatal(err)
	}
	srv = httptest.NewServer(again.Handler())
	defer srv.Close()
	three := newGlass(t, srv, b.Key("wall"), cast.Speaks)
	three.until("what is good of it", func() bool { return three.room != nil })
	if parts := three.room.Pages[0].Parts; len(parts) != 1 || parts[0].Kind != "fader" {
		t.Errorf("it shows %+v", parts)
	}
	if len(h.called()) > 0 {
		t.Error("something was done: ", h.called())
	}
}

// Without its calendars there is nothing to say, least of all that nothing is planned.
func TestNoCalendar(t *testing.T) {
	t.Parallel()
	h := withPlans(newHome(t))
	b := openBook(t, h)
	c := &charts{l: b.l, now: time.Now}
	if is, err := c.make(t.Context(), &spec{Calendars: []string{"calendar.nobody"}, Days: 3}); err == nil || is != nil {
		t.Errorf("%+v %v", is, err)
	}
	if is, err := c.make(t.Context(), &spec{Calendars: []string{"calendar.nobody", "calendar.family"}, Days: 3}); err != nil || len(is.Events) == 0 {
		t.Errorf("one of them is there: %+v %v", is, err)
	}
}

// A part has steps of its own when its layout says so, and a key for louder makes one: from where the
// player is to the next. With none, or one nobody offers, the player does what it does by itself.
func TestSteps(t *testing.T) {
	t.Parallel()
	h := withPlans(newHome(t))
	b := openBook(t, h)
	srv, _ := served(t, b, "wall", doc(t, b, `{pages: [{name: Home, parts: [{kind: fader, at: [58, 100, 160, 400], of: light.den_lamp_1, step: 20},
		{kind: dial, at: [300, 100, 300, 300], of: light.den_lamp_1}, {kind: key, at: [700, 100, 300, 100], name: Louder, do: volume_up, of: media_player.thing_1, step: 10},
		{kind: key, at: [700, 300, 300, 100], name: Quieter, do: volume_down, of: media_player.thing_1}]}]}`))
	g := newGlass(t, srv, b.Key("wall"), cast.Speaks)
	g.until("the page is there", func() bool { return g.room != nil && len(g.states) > 0 })
	if p := g.room.Pages[0].Parts; len(p) != 4 || p[0].Step != 20 || p[1].Step != 0 || p[2].Step != 10 || p[3].Step != 0 {
		t.Fatalf("%+v", p)
	}
	for _, c := range []struct {
		key  string
		step float64
		want string
	}{
		{"volume_up", 10, `media_player.volume_set {"volume_level":0.4} [media_player.thing_1]`}, {"volume_down", 20, `media_player.volume_set {"volume_level":0.2} [media_player.thing_1]`},
		{"volume_up", 0, `media_player.volume_up {} [media_player.thing_1]`}, {"volume_up", 100, `media_player.volume_up {} [media_player.thing_1]`},
	} {
		n := len(h.called())
		g.link.Send(surface.Command{ID: c.key + "|media_player.thing_1", Press: true, Step: c.step})
		soon(t, "it is asked for", func() bool { return len(h.called()) > n })
		if got := h.called()[n]; got != c.want {
			t.Errorf("%s by %v: %s", c.key, c.step, got)
		}
	}
}
