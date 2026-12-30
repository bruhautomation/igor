package pages

import (
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strings"
)

// Starter makes a first panel for a room: its scenes and lights and what else it has on one page, and a
// page of its own for each thing there is more of. Every page is there for a glass that stands up too.
// Locks, switches, cameras and alarms are for somebody to add, who knows what they do.
func (b *Book) Starter(room string) (json.RawMessage, error) {
	v := b.l.view()
	f := v.find(v.area(room))
	if f == nil {
		return nil, errors.New("Home Assistant has no such room.")
	}
	return asJSON(v.starter(f)), nil
}

type at struct{ x, y, w, h float64 }

func (a at) list() []any {
	return []any{math.Round(a.x), math.Round(a.y), math.Round(a.w), math.Round(a.h)}
}

// split cuts a place into some side by side, or with down one under the other, by their shares.
func (a at) split(down bool, gap float64, shares ...float64) (out []at) {
	all, sum := a.w, 0.
	if down {
		all = a.h
	}
	for _, s := range shares {
		sum += s
	}
	all -= gap * float64(len(shares)-1)
	for _, s := range shares {
		b, d := a, all*s/sum
		if down {
			b.h = d
			a.y += d + gap
		} else {
			b.w = d
			a.x += d + gap
		}
		out = append(out, b)
	}
	return out
}

// some cuts it into rows of n places alike.
func (a at) some(n, cols int, gap float64) (out []at) {
	rows := (n + cols - 1) / cols
	for i, row := range a.split(true, gap, slices.Repeat([]float64{1}, rows)...) {
		in := min(cols, n-i*cols)
		out = append(out, row.split(false, gap, slices.Repeat([]float64{1}, in)...)...)
	}
	return out
}

func make_(pairs ...any) *dict {
	d := newDict()
	for i := 0; i+1 < len(pairs); i += 2 {
		if pairs[i+1] != nil && pairs[i+1] != "" {
			d.put(pairs[i].(string), pairs[i+1])
		}
	}
	return d
}

// block is something to place: how wide it wants to be against the others, and what it is made of there.
type block struct {
	share float64
	put   func(at) []any
}

func (v *view) starter(f *found) *dict {
	ids := func(of []pick) (out []any) {
		for _, p := range of {
			out = append(out, p.id)
		}
		return out
	}
	part := func(kind string, a at, more ...any) any {
		return make_(append([]any{"kind", kind, "at", a.list()}, more...)...)
	}
	var weather, calendars []any
	for _, id := range sorted(v.things) {
		if v.hidden[id] || v.things[id].away() {
			continue
		}
		switch domain(id) {
		case "weather":
			weather = append(weather, id)
		case "calendar":
			calendars = append(calendars, id)
		}
	}
	scenes := func(a at, cols int) (out []any) {
		for i, c := range a.some(len(f.scenes), cols, 24) {
			c.h -= 12 // a key stands on its foot
			out = append(out, part("key", c, "name", f.scenes[i].name, "run", f.scenes[i].id, "size", 34.))
		}
		return out
	}
	faders := func(a at, all bool) (out []any) {
		n := len(f.lights)
		var share []float64
		if all && n > 1 {
			share = append(share, 1.25)
		}
		share = append(share, slices.Repeat([]float64{1}, n)...)
		for i, c := range a.split(false, 20, share...) {
			if c.w > 180 { // a fader is no wider than a hand
				c.x, c.w = c.x+(c.w-180)/2, 180
			}
			if len(share) > n {
				i--
			}
			if i < 0 {
				out = append(out, part("fader", c, "of", ids(f.lights), "name", "All"))
			} else {
				out = append(out, part("fader", c, "of", f.lights[i].id, "name", f.lights[i].name))
			}
		}
		return out
	}

	// What goes on the first page, and which pages there are besides.
	type page struct {
		name, icon string
		wide, tall func(at) []any
	}
	var home []block
	var more []page
	several := len(f.lights) > 3 || len(f.lights) > 1 && len(f.whites) > 0
	if n := len(f.scenes); n > 0 {
		home = append(home, block{1.2, func(a at) []any { return scenes(a, map[bool]int{true: 2, false: 1}[n > 2]) }})
	}
	if n := len(f.lights); n > 0 {
		home = append(home, block{.45 * float64(map[bool]int{true: 1, false: n}[several]), func(a at) []any {
			if !several {
				return faders(a, false)
			}
			if a.w > 200 {
				a.x, a.w = a.x+(a.w-200)/2, 200
			}
			return []any{part("fader", a, "of", ids(f.lights), "name", "Lights", "page", "Lights")}
		}})
	}
	if several {
		lights := func(a at) []any {
			if len(f.whites) == 0 {
				return faders(a, true)
			}
			two := a.split(true, 24, 5, 1)
			var of []any
			for _, id := range f.whites {
				of = append(of, id)
			}
			return append(faders(two[0], true), part("whites", two[1], "of", of))
		}
		more = append(more, page{"Lights", "mdi:lightbulb-group", lights, lights})
	}
	var side []block // these share a column
	if len(f.fans) > 0 {
		side = append(side, block{1, func(a at) []any { return []any{part("dial", a, "of", f.fans[0].id, "name", "Fan")} }})
	}
	if n := len(f.blinds); n > 0 {
		side = append(side, block{1.1, func(a at) (out []any) {
			for i, c := range a.some(n, n, 14) {
				out = append(out, part("blind", c, "of", f.blinds[i].id, "name", f.blinds[i].name))
			}
			return out
		}})
	}
	if len(f.players) > 0 {
		side = append(side, block{1.2, func(a at) []any { return []any{part("media", a, "of", f.players[0].id, "name", f.players[0].name)} }})
	}
	if len(weather) > 0 && len(side) < 2 {
		side = append(side, block{1, func(a at) []any { return []any{part("weather", a, "of", weather[0])} }})
	}
	if len(calendars) > 0 && len(side) < 2 {
		side = append(side, block{1.2, func(a at) []any { return []any{part("calendar", a, "of", calendars[:min(len(calendars), 4)])} }})
	}
	if len(side) > 0 {
		home = append(home, block{1.3, func(a at) (out []any) {
			var shares []float64
			for _, s := range side {
				shares = append(shares, s.share)
			}
			for i, c := range a.split(true, 20, shares...) {
				out = append(out, side[i].put(c)...)
			}
			return out
		}})
	}
	if n := len(f.heat); n > 0 {
		inks := []any{}
		for i, h := range f.heat {
			inks = append(inks, make_("of", h.id, "name", first(h.name, 14), "color", inksOf(i)))
		}
		chart := func(a at) any {
			d := part("chart", a, "rooms", inks).(*dict)
			d.put("heating", append(slices.Clone(inks), make_("of", "set", "name", "Set to")))
			if len(weather) > 0 {
				d.put("weather", weather[0])
			}
			return d
		}
		heat := func(a at) any { return part("thermostats", a, "of", ids(f.heat)) }
		more = append(more, page{"Climate", "mdi:thermostat", func(a at) []any {
			two := a.split(false, 22, 1, 1.85)
			return []any{heat(two[0]), chart(two[1])}
		}, func(a at) []any { return []any{heat(a), chart(a)} }}) // both at one place: a tall glass has them one over the other
	}

	// And where: over tabs, where there are any.
	low := 760.
	if len(more) > 0 {
		low = 632
	}
	body := at{58, 96, 1164, low - 96}
	top := func() any { return part("header", at{58, 14, 1164, 76}, "name", f.name, "date", true) }
	first := func(a at, down bool) (out []any) {
		if len(home) == 0 {
			return []any{part("text", a, "text", "{room}", "size", 60., "align", "middle")}
		}
		if down && len(home) == 3 { // the lights beside the scenes, the rest under them
			two := a.split(true, 20, 1, 1)
			up := two[0].split(false, 24, home[0].share, home[1].share)
			return slices.Concat(home[0].put(up[0]), home[1].put(up[1]), home[2].put(two[1]))
		}
		var shares []float64
		for _, h := range home {
			shares = append(shares, h.share)
		}
		for i, c := range a.split(down, 28, shares...) {
			out = append(out, home[i].put(c)...)
		}
		return out
	}
	name := "Home"
	pages := []any{make_("name", name, "parts", append([]any{top()}, first(body, false)...)),
		make_("name", name+" tall", "under", name, "parts", append([]any{top()}, first(body, true)...))}
	tabs := []any{make_("name", name, "icon", "mdi:home")}
	for _, p := range more {
		pages = append(pages, make_("name", p.name, "parts", append([]any{top()}, p.wide(body)...)),
			make_("name", p.name+" tall", "under", p.name, "parts", append([]any{top()}, p.tall(body)...)))
		tabs = append(tabs, make_("name", p.name, "icon", p.icon))
	}
	out := make_("name", f.name, "room", f.id, "look", "gray")
	if len(more) > 0 {
		out.put("bar", tabs)
	}
	out.put("pages", pages)
	return out
}

func inksOf(i int) string { return strings.ToLower(inks[i%len(inks)]) }
