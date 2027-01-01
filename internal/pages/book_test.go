package pages

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func page(parts string) string { return `{pages: [{name: Home, parts: [` + parts + `]}]}` }

func TestBook(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	b := openBook(t, h)
	first := doc(t, b, page(`{kind: fader, at: [58, 100, 160, 400], of: light.den_lamp_1}`))
	p, err := b.Save(Panel{Name: "  Den  ", Doc: first})
	if err != nil || p.ID == "" || p.Name != "Den" || p.Undo {
		t.Fatalf("%+v %v", p, err)
	}
	if again, err := b.Save(p); err != nil || again.Undo {
		t.Errorf("saved as it was, it can be undone: %v", err)
	}
	for i := range keptBefore + 5 {
		p.Doc = doc(t, b, page(fmt.Sprintf(`{kind: fader, at: [%d, 100, 160, 400], of: light.den_lamp_1}`, i)))
		if p, err = b.Save(p); err != nil || !p.Undo {
			t.Fatal(p, err)
		}
	}
	if err := errors.Join(b.Give("wall", p.ID), b.Give("desk", p.ID), b.Give("desk", "")); err != nil {
		t.Fatal(err)
	}
	key := b.Key("wall")
	// It is all there after a restart.
	b2, err := Open(filepath.Dir(b.path), b.l)
	if err != nil {
		t.Fatal(err)
	}
	if all := b2.Panels(); len(all) != 1 || string(all[0].Doc) != string(p.Doc) || len(all[0].Used) != 1 || all[0].Used[0] != "wall" || b2.Key("wall") != key {
		t.Errorf("after a restart: %+v", all)
	}
	n := 0
	for ; p.Undo; n++ {
		if p, err = b2.Undo(p.ID); err != nil {
			t.Fatal(err)
		}
	}
	if n != keptBefore || !strings.Contains(string(p.Doc), "[4,100") {
		t.Errorf("%d steps back, to %s", n, p.Doc)
	}
	if _, err := b2.Undo(p.ID); err == nil {
		t.Error("there was nothing to undo")
	}
	for what, err := range map[string]error{"giving one there is not": b2.Give("wall", "nope"), "a device with an odd name": b2.Give("../x", p.ID),
		"removing one there is not": b2.Remove("nope")} {
		if err == nil {
			t.Error(what, "went through")
		}
	}
	if _, err := b2.Save(Panel{ID: "nope", Doc: first}); err == nil {
		t.Error("a panel there is not was saved")
	}
	if err := b2.Remove(p.ID); err != nil || len(b2.Panels()) != 0 || len(b2.given) != 0 {
		t.Error("it is still there", err)
	}
	if err := os.WriteFile(b.path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(filepath.Dir(b.path), b.l); err == nil {
		t.Error("a broken file was opened, and would be written over")
	}
	// What a panel may hold, for a list to pick from.
	things := map[string]Thing{}
	for _, one := range b.Things() {
		things[one.ID] = one
	}
	if got := things["fan.shop_thing_1"]; got != (Thing{"fan.shop_thing_1", "Shop Thing 1", "fan", "Shop", "Downstairs"}) {
		t.Errorf("a fan is %+v", got)
	}
}

// What is wrong is said, and where.
func TestCheck(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	b := openBook(t, h)
	key := `{kind: key, at: [1, 1, 200, 100], name: A, `
	for _, c := range []struct {
		doc        string
		page, part int
		why        string
		gone       bool
	}{
		{`{}`, 0, 0, "pages", false},
		{`{pages: []}`, 0, 0, "pages", false},
		{`{pages: [7]}`, 1, 0, "page 1", false},
		{`{look: pink, pages: [{name: A}]}`, 0, 0, "look", false},
		{page(`{kind: wheel, at: [1, 1, 90, 90]}`), 1, 1, "wheel", false},
		{page(`{kind: header, at: [1, 1, 90, 90]}, {kind: header}`), 1, 2, "at: [x", false},
		{page(`{kind: header, at: [1, 1, 90, 5]}`), 1, 1, "too small", false},
		{page(`{kind: header, at: [1, 1, 90, 90], colour: red}`), 1, 1, "colour", false},
		{page(`{kind: fader, at: [1, 1, 90, 90], of: light.nobody}`), 1, 1, "light.nobody", true},
		{page(`{kind: fader, at: [1, 1, 90, 90], of: lock.bolt_1}`), 1, 1, "lock.bolt_1", false},
		{page(`{kind: blind, at: [1, 1, 90, 90], of: cover.thing_1}`), 1, 1, "way into the house", false},
		{page(key + `do: open, of: cover.thing_1}`), 1, 1, "way into the house", false},
		{page(key + `do: toggle, of: lock.bolt_1}`), 1, 1, "cannot do that", false},
		{page(key + `do: unlock, of: lock.bolt_1}`), 1, 1, "`do` is one of", false},
		{page(key + `do: arm, of: alarm_control_panel.thing_1, with: disarm}`), 1, 1, "disarm", false},
		{page(key + `do: on, of: automation.x}`), 1, 1, "", false},
		{page(key + `run: light.den_lamp_1}`), 1, 1, "run", false},
		{page(key + `page: Nowhere}`), 1, 1, "Nowhere", false},
		{page(key + `set: {light.den_lamp_1: 101}}`), 1, 1, "0 to 100", false},
		{page(key + `run: scene.den_mood_1, icon: mdi:no-such-icon}`), 1, 1, "no icon", false},
		{page(`{kind: text, at: [1, 1, 90, 90], text: "{sensor.gauge_1:access_token}"}`), 1, 1, "not shown", false},
		{page(`{kind: text, at: [1, 1, 90, 90], text: "{person.somebody}"}`), 1, 1, "not shown", false},
		{page(`{kind: box, at: [1, 1, [2, 3], 90]}`), 1, 1, "two ends", false},
		{page(`{kind: path, at: [1, 1, 90, 90], path: "url(x)"}`), 1, 1, "SVG path", false},
		{page(`{kind: weather, at: [1, 1, 500, 300], of: light.den_lamp_1}`), 1, 1, "weather thing", false},
		{page(`{kind: weather, at: [1, 1, 100, 300], of: weather.thing_1}`), 1, 1, "at least", false},
		{page(`{kind: calendar, at: [1, 1, 500, 300], of: [sensor.gauge_1]}`), 1, 1, "not a calendar", false},
		{page(`{kind: calendar, at: [1, 1, 500, 300], of: calendar.nobody}`), 1, 1, "calendar.nobody", true},
		{page(`{kind: media, at: [1, 1, 500, 300], of: light.den_lamp_1}`), 1, 1, "player", false},
		{page(`{kind: fader, at: [1, 1, 200, 300], of: light.den_lamp_1, step: 7}`), 1, 1, "1, 5, 10, 20, 25 and 50", false},
		{page(`{kind: fader, at: [1, 1, 200, 300], of: light.den_lamp_1, step: many}`), 1, 1, "step", false},
		{page(`{kind: slide, at: [1, 1, 500, 300], of: lock.bolt_1, step: 10}`), 1, 1, "step", false},
		{page(key + `do: toggle, of: light.den_lamp_1, step: 10}`), 1, 1, "volume_up", false},
		{page(`{kind: media, at: [1, 1, 500, 300], of: [media_player.thing_1, media_player.thing_2]}`), 1, 1, "one player", false},
	} {
		d, err := b.Read(c.doc)
		if err != nil {
			t.Errorf("%s: %v", c.doc, err)
			continue
		}
		var p *Problem
		if err := b.Check(d); !errors.As(err, &p) || p.Page != c.page || p.Part != c.part || p.Gone != c.gone || !strings.Contains(p.Why, c.why) || strings.HasSuffix(p.Why, "..") {
			t.Errorf("%s\n   %#v", c.doc, p)
		}
		if _, err := b.Save(Panel{Name: "X", Doc: d}); (err == nil) != c.gone {
			t.Errorf("%s: saving it: %v", c.doc, err)
		}
	}
	for _, bad := range []string{"", "- a", "a: &x 1\nb: *x", "a: 1\na: 2", "pages: [", "x: .inf", "a: 1\n---\nb: 2", strings.Repeat("[", 200), "7"} {
		if d, err := b.Read(bad); err == nil {
			t.Errorf("%.20q was read as %s", bad, d)
		}
	}
	if err := b.Check(json.RawMessage(`{"pages":[],"pages":[]}`)); err == nil {
		t.Error("a name that is there twice was taken")
	}
}

// Where Home Assistant is not reached, a layout can still be written, as far as it can be told.
func TestCheckAlone(t *testing.T) {
	t.Parallel()
	b, err := Open(t.TempDir(), &Live{REST: "http://127.0.0.1:1/api"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Save(Panel{Name: "Den", Doc: layout(t, b, "den")}); err != nil {
		t.Error(err)
	}
	if err := b.Check(doc(t, b, page(`{kind: fader, at: [1, 1, 90, 90], of: sensor.x}`))); err == nil {
		t.Error("a fader for a sensor is fine")
	}
}

// What an older layout says of how a slider moves is taken, and means nothing.
func TestOldStep(t *testing.T) {
	t.Parallel()
	b := openBook(t, newHome(t))
	for _, was := range []string{"zoom", "dynamic"} {
		for _, kind := range []string{"fader", "dial"} {
			if err := b.Check(doc(t, b, page(`{kind: `+kind+`, at: [1, 1, 200, 300], of: light.den_lamp_1, step: `+was+`}`))); err != nil {
				t.Errorf("%s, %s: %v", kind, was, err)
			}
		}
	}
}

// A layout written out and read again is the same layout.
func TestText(t *testing.T) {
	t.Parallel()
	b := &Book{}
	odd := `{"pages":[{"name":"yes","parts":[{"a: b":"it's \"so\" # not","on":"off","n":"1.5","z":-0.25,"e":[],"d":{},"q":null,"t":true,"s":" x ","l":"a\nb\u0085","u":"Größe 😀"},[[{"x":1}],2],7,{"m":[{"x":{"y":[{"z":""}]}}]}]}],"~":"-","-":"?"}`
	for name, d := range map[string]json.RawMessage{"den": layout(t, b, "den"), "shop": layout(t, b, "shop"), "more": layout(t, b, "more"), "odd": json.RawMessage(odd), "none": json.RawMessage(`{}`)} {
		out, err := b.Text(d)
		if err != nil {
			t.Fatal(name, err)
		}
		if again, err := b.Read(out); err != nil || !bytes.Equal(again, asJSON(must(fromJSON(d)))) {
			t.Errorf("%s: %v\n%.1500s\n%.500s", name, err, out, again)
		}
	}
	out, _ := b.Text(layout(t, b, "den"))
	if !strings.Contains(out, "\n      - {kind: header, at: [58, 14, 1164, 76], name: Den, date: true}\n") {
		t.Errorf("it does not look like what somebody would write:\n%.600s", out)
	}
}

func must(v any, err error) any {
	if err != nil {
		panic(err)
	}
	return v
}

func FuzzRead(f *testing.F) {
	for _, name := range []string{"more", "shop"} {
		raw, _ := os.ReadFile("testdata/" + name + ".yaml")
		f.Add(string(raw))
	}
	for _, s := range []string{newParts, page(`{kind: key, at: [1, 1, 200, 100], match: [light.a, light.b], when: {none: x.y}}`), `{"pages":[{"parts":[{"kind":"chart","at":[0,0,900,500],"heating":[{"of":"set"}]}]}]}`,
		"a: |\n  x\n", "? [a]\n: b", "a: !!binary aGk=", "<<: {a: 1}"} {
		f.Add(s)
	}
	h := readHouse(f, "testdata")
	b := &Book{}
	f.Fuzz(func(t *testing.T, s string) {
		d, err := b.Read(s)
		if err != nil {
			return
		}
		out, err := b.Text(d)
		if err != nil {
			t.Fatal(err)
		}
		if again, err := b.Read(out); err != nil || !bytes.Equal(again, d) {
			t.Fatalf("%v: %q became %q, and that %q", err, d, out, again)
		}
		v := h.view()
		for _, kept := range []bool{false, true} {
			m, err := build(v, must(fromJSON(d)), asks{name: "Den", when: "day", part: "night", icons: h.Icons, kept: kept})
			var p *Problem
			if err != nil && !errors.As(err, &p) {
				t.Fatal(err)
			} else if err == nil {
				m.states(v.things)
				for name, p := range m.presses { // whatever is written, no way into the house opens
					if strings.HasPrefix(p.action, "lock.") && p.action != "lock.lock" || strings.Contains(p.action, "disarm") || strings.Contains(p.action, "cover") && strings.Contains(name, "cover.thing_1") {
						t.Fatalf("%s: %+v", name, p)
					}
				}
			}
		}
	})
}

// Each room gets a first panel that is good as it is, and it can be drawn.
func TestStarter(t *testing.T) {
	t.Parallel()
	h := withPlans(newHome(t))
	h.Areas["attic"] = "Attic"
	b := openBook(t, h)
	for i, room := range []string{"den", "Shop", "x", "attic"} {
		d, err := b.Starter(room)
		if err != nil {
			t.Fatal(err)
		}
		if err := b.Check(d); err != nil {
			t.Errorf("%s: %v\n%s", room, err, d)
		}
		show(t, b, d, "starter"+fmt.Sprint(i), 0)
	}
	if _, err := b.Starter("nowhere"); err == nil {
		t.Error("a room there is not has a panel")
	}
	if len(h.called()) > 0 {
		t.Error("something was done: ", h.called())
	}
}

// show draws a layout wide and tall, into the folder PAGES_SHOW names where it is set.
func show(t *testing.T, b *Book, d json.RawMessage, name string, only int) {
	t.Helper()
	var is struct{ Pages []struct{ Name string } }
	_ = json.Unmarshal(d, &is)
	for i, p := range is.Pages {
		if strings.HasSuffix(p.Name, " tall") || only > 0 && only != i+1 {
			continue
		}
		for _, z := range [][2]int{{1280, 800}, {800, 1280}} {
			began := time.Now()
			raw, err := b.Picture(d, i+1, z[0], z[1])
			if err != nil {
				t.Errorf("%s, %s: %v", name, p.Name, err)
				continue
			}
			if m, err := png.Decode(bytes.NewReader(raw)); err != nil || m.Bounds().Dx() != z[0] || m.Bounds().Dy() != z[1] {
				t.Errorf("%s, %s: %v", name, p.Name, err)
			}
			if took := time.Since(began); took > 5*time.Second {
				t.Errorf("%s, %s took %v", name, p.Name, took)
			}
			if to := os.Getenv("PAGES_SHOW"); to != "" {
				_ = os.WriteFile(fmt.Sprintf("%s/%s-%d-%d.png", to, name, i+1, z[0]), raw, 0o644)
			}
		}
	}
}

func TestPicture(t *testing.T) {
	t.Parallel()
	h := withPlans(newHome(t))
	b := openBook(t, h)
	show(t, b, doc(t, b, newParts), "new", 0)
	show(t, b, doc(t, b, `
look: day
pages:
  - name: Home
    parts:
      - {kind: weather, at: [58, 20, 300, 400], of: [weather.thing_1, weather.thing_2], name: Outside, days: 6}
      - {kind: weather, at: [380, 20, 842, 180], of: weather.thing_1, days: 6}
      - {kind: calendar, at: [380, 220, 842, 200], of: calendar.family}
      - {kind: media, at: [58, 440, 340, 340], of: media_player.thing_2}
      - {kind: media, at: [420, 440, 800, 180], of: media_player.thing_1}
      - {kind: weather, at: [420, 640, 400, 170], of: weather.thing_1, days: 0}
      - {kind: media, at: [840, 640, 380, 170], of: media_player.nobody}
`), "new2", 0)
	show(t, b, layout(t, b, "den"), "den", 9)
	d := doc(t, b, newParts)
	for _, n := range []int{0, -1, 2} {
		if _, err := b.Picture(d, n, 1280, 800); err == nil {
			t.Error("there is a page", n)
		}
	}
	if len(h.called()) > 0 {
		t.Error("something was done: ", h.called())
	}
}
