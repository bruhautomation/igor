package pages

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/bruhautomation/igor/internal/surface"
)

// A layout made into what a screen draws, with every name, number and right in it checked.

const (
	mostPages, mostParts, mostControls, mostShapes = 16, 80, 30, 600
	mostTabs, mostRows, mostCameras, mostCharts    = 8, 7, 8, 2
	mostAsked                                      = 6         // of weather and calendars
	mostSent                                       = 200 << 10 // a screen takes a little more in one message
)

var (
	themes = []string{"day", "evening", "night", "medium", "dark"}
	colors = []string{"plate", "light_edge", "dark_edge", "hole", "text", "quiet", "key", "key_low", "accent", "main",
		"main_text", "hole_text", "cap", "heat", "cool", "good", "bad"}
	hardware = []string{"header", "fader", "dial", "blind", "slide", "switches", "key", "whites", "thermostats", "chart", "cameras",
		"weather", "calendar", "media"}
	newer  = []string{"weather", "calendar", "media"} // what a screen before 0.4 cannot draw
	shapes = []string{"box", "circle", "arc", "line", "path", "icon", "text"}
	ways   = []string{"up", "down", "left", "right", "turn", "tap", "none"}
	showns = []string{"always", "on", "off", "held", "gone"}
	unread = []string{"camera", "image", "device_tracker", "person", "conversation", "update"}
	inks   = []string{"#7f8ff0", "#c98a2b", "#2fa898", "#d9685a", "#b56fd6", "#86a83a", "#c6ccd3"}

	pathed  = regexp.MustCompile(`^[MmLlHhVvCcSsQqTtAaZz0-9eE+\-., \n]+$`)
	iconed  = regexp.MustCompile(`^mdi:[a-z0-9-]{1,60}$`)
	hexed   = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	named   = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
	braced  = regexp.MustCompile(`\{([^{}]*)\}`)
	thing   = regexp.MustCompile(`^([a-z_]+\.[a-z0-9_]{1,200})(?::([a-z0-9_]{1,60}))?$`)
	private = regexp.MustCompile(`token|password|code|picture|url|latitude|longitude|gps`)

	sky = map[string]string{"sunny": "weather-sunny", "clear-night": "weather-night", "partlycloudy": "weather-partly-cloudy",
		"partly-night": "weather-night-partly-cloudy", "cloudy": "weather-cloudy", "fog": "weather-fog", "rainy": "weather-rainy",
		"pouring": "weather-pouring", "snowy": "weather-snowy", "snowy-rainy": "weather-snowy-rainy", "hail": "weather-hail",
		"lightning": "weather-lightning", "lightning-rainy": "weather-lightning-rainy", "windy": "weather-windy",
		"windy-variant": "weather-windy-variant", "exceptional": "alert-circle-outline"}

	shape  = []string{"at", "of", "color", "alpha", "show", "turn", "spin"}
	fields = map[string][]string{
		"header": {"at", "name", "date"}, "fader": {"at", "of", "name", "page", "step"}, "dial": {"at", "of", "name", "step"},
		"blind": {"at", "of", "name", "step"}, "slide": {"at", "of", "name"}, "switches": {"at", "of", "names"},
		"key": {"at", "name", "sub", "main", "color", "run", "page", "do", "of", "with", "lamp", "icon", "size", "set", "match",
			"wait", "does", "over", "step"},
		"whites": {"at", "of", "names", "across"}, "thermostats": {"at", "of", "names"}, "chart": {"at", "rooms", "heating", "weather"},
		"cameras": {"at", "of", "names"}, "control": {"at", "of", "name", "run", "page", "do", "with", "step"},
		"weather": {"at", "of", "name", "days"}, "calendar": {"at", "of", "name", "names", "colors", "days"}, "media": {"at", "of", "name", "step"},
		"box": append([]string{"round", "look"}, shape...), "circle": append([]string{"look"}, shape...),
		"arc": append([]string{"from", "to", "wide"}, shape...), "line": append([]string{"wide"}, shape...),
		"path": append([]string{"path", "view"}, shape...), "icon": append([]string{"icon"}, shape...),
		"text": {"at", "of", "color", "alpha", "show", "text", "size", "bold", "align", "lines"},
	}
)

// verb is what a key can do to a thing, and to which kinds. takes is what the key's `with` is.
type verb struct {
	name, action, takes string
	kinds               []string
}

// A lock is only locked and an alarm only turned on by a key: the other way takes a slide.
var verbs = []verb{
	{"toggle", "*.toggle", "", append(slices.Clone(flips), "media_player")},
	{"on", "*.turn_on", "", append(slices.Clone(flips), "media_player")},
	{"off", "*.turn_off", "", append(slices.Clone(flips), "media_player")},
	{"play_pause", "media_player.media_play_pause", "", []string{"media_player"}},
	{"next", "media_player.media_next_track", "", []string{"media_player"}},
	{"previous", "media_player.media_previous_track", "", []string{"media_player"}},
	{"stop", "", "", []string{"media_player", "cover"}},
	{"volume_up", "media_player.volume_up", "", []string{"media_player"}},
	{"volume_down", "media_player.volume_down", "", []string{"media_player"}},
	{"source", "media_player.select_source", "source", []string{"media_player"}},
	{"open", "cover.open_cover", "", []string{"cover"}},
	{"close", "cover.close_cover", "", []string{"cover"}},
	{"send", "remote.send_command", "command", []string{"remote"}},
	{"press", "*.press", "", []string{"button", "input_button"}},
	{"run", "*.turn_on", "", []string{"scene", "script"}},
	{"lock", "lock.lock", "", []string{"lock"}},
	{"arm", "", "", []string{"alarm_control_panel"}},
}

// Problem is what is wrong with a layout, and where: Page and Part count from 1, and are 0 where it is
// about no page or no part of one.
type Problem struct {
	Page, Part int
	Why        string // a sentence that names the place as well
	Gone       bool   // the layout is right, but Home Assistant has no such thing now: it is drawn as gone
}

func (p *Problem) Error() string { return p.Why }

// reach is how a finger may move a thing, by the parts it is on.
type reach struct {
	level, warm, heat bool
	to                []float64 // or only to one of these
}

type press struct {
	job
	of  []string
	now *timely // the key that changes with the day
}

type attribute struct {
	key, id, what string
}

// elem is a part as a screen is told of it: a surface.Elem, with only what it has.
type elem = map[string]any

// made is a layout as a screen has it, and what that screen may do.
type made struct {
	room    []byte // as it is sent
	pages   []string
	moves   map[string]*reach
	presses map[string]press
	things  []string // what is drawn as itself, in order
	reads   []attribute
	long    map[string]bool // what is read over more than one line
	gone    map[string]bool
	cameras map[string]bool
	players map[string]bool
	charts  map[string]*spec
	wants   []string // icons not at hand
	uses    map[string]bool
	wrong   *Problem // the first that can be lived with
}

// asks is what a layout is made with.
type asks struct {
	name, theme string // the panel's; a theme goes before the layout's own look
	when, part  string // the theme of the hour, and the part of the day
	icons       map[string]string
	kept        bool // it is on a screen: leave out what is wrong, rather than all of it
	old         bool // for a screen that cannot draw the newer parts
}

type maker struct {
	made
	asks
	v        *view
	area     *found
	now      *timely
	items    map[string]item
	names    []string
	under    []int
	controls map[string]elem
	pg, pt   int
	where    string
	count    int
}

// build makes a layout. What cannot be used at all is an error.
func build(v *view, doc any, with asks) (out *made, err error) {
	m := &maker{asks: with, v: v, items: map[string]item{}, controls: map[string]elem{}, where: "The layout"}
	m.moves, m.presses, m.long, m.gone = map[string]*reach{}, map[string]press{}, map[string]bool{}, map[string]bool{}
	m.cameras, m.players, m.charts, m.uses = map[string]bool{}, map[string]bool{}, map[string]*spec{}, map[string]bool{}
	defer func() {
		if p, is := recover().(*Problem); is {
			out, err = nil, p
		} else if p != nil {
			panic(p)
		}
	}()
	m.all(doc)
	return &m.made, nil
}

// no gives up on what is being made.
func (m *maker) no(why string, with ...any) {
	panic(&Problem{Page: m.pg, Part: m.pt, Why: m.where + ": " + fmt.Sprintf(why, with...) + "."})
}

// lost is a thing that cannot be there now, though it may be there again: it is drawn as gone.
func (m *maker) lost(id, why string) {
	m.gone[id] = true
	if m.wrong == nil {
		m.wrong = &Problem{Page: m.pg, Part: m.pt, Why: m.where + ": " + why + ".", Gone: true}
	}
}

func (m *maker) all(doc any) {
	d, ok := doc.(*dict)
	if !ok {
		m.no("it starts with `pages:`")
	}
	m.only(d, []string{"name", "room", "look", "colors", "controls", "bar", "pages"})
	look, theme := "auto", m.when
	if v := d.is["look"]; v != nil {
		look = text(v)
	}
	if !slices.Contains(themes, look) && look != "auto" && look != "vesper" && look != "gray" {
		m.no("`look` is auto, gray, day, evening, night, medium or dark")
	}
	if m.theme != "" {
		look = m.theme
	}
	switch look {
	case "vesper", "gray":
		theme = map[bool]string{true: "dark", false: "medium"}[theme == "night" || theme == "dark"]
	case "auto":
	default:
		theme = look
	}
	pages, _ := d.is["pages"].([]any)
	if len(pages) == 0 {
		m.no("it needs `pages:`, a list with at least one page")
	}
	if len(pages) > mostPages {
		m.no("there can be %d pages", mostPages)
	}
	for i, p := range pages {
		page, ok := p.(*dict)
		if m.pg = i + 1; !ok {
			m.no("page %d needs `name:` and `parts:`", i+1)
		}
		name := m.words(page.is["name"], 30)
		if name == "" {
			name = fmt.Sprint("Page ", i+1)
		}
		m.names = append(m.names, name)
	}
	for i, p := range pages {
		under := 0
		if m.pg = i + 1; p.(*dict).is["under"] != nil {
			under = m.page(p.(*dict).is["under"])
		}
		m.under = append(m.under, under)
	}
	m.pg, m.pages = 0, m.names

	name := m.words(d.is["name"], 40)
	m.area = m.v.find(m.v.area(m.words(d.is["room"], 100)))
	if m.area == nil {
		m.area = m.v.find(m.v.area(m.name))
	}
	if m.area == nil {
		m.area = m.v.find(m.v.area(name))
	}
	switch {
	case m.area == nil:
		m.area = &found{name: m.name}
	case m.part != "":
		m.now = m.v.now(m.area, m.part)
	}
	for _, other := range []string{m.name, m.area.name, "Room"} {
		if name == "" {
			name = other
		}
	}

	if v := d.is["controls"]; v != nil {
		rows, ok := v.(*dict)
		if !ok || len(rows.keys) > mostControls {
			m.no("`controls` is a list of names, %d at most, each with its parts", mostControls)
		}
		for _, k := range rows.keys {
			m.where = "Control " + first(k, 40)
			if _, taken := fields[k]; taken || !named.MatchString(k) {
				m.no("a control's name is small letters, digits and _, and not one of the ready-made kinds")
			}
			m.controls[k] = m.control(rows.is[k])
		}
	}
	room := elem{"name": name, "theme": theme, "colors": m.colors(d.is["colors"], theme)}
	bar, done := m.bar(d.is["bar"]), []any{}
	for i, p := range pages {
		page := p.(*dict)
		m.pg, m.pt, m.where = i+1, 0, "Page "+m.names[i]
		m.only(page, []string{"name", "parts", "under"})
		parts, ok := page.is["parts"].([]any)
		if !ok && page.is["parts"] != nil || len(parts) > mostParts {
			m.no("`parts` is a list, %d at most", mostParts)
		}
		out := []any{}
		for n, part := range parts {
			m.pt, m.where = n+1, fmt.Sprintf("Page %s, part %d", m.names[i], n+1)
			if one := m.try(part); one != nil {
				out = append(out, one)
			}
		}
		for _, tab := range bar {
			if at, _ := tab["page"].(int); at != 0 && (at == i+1 || at == m.under[i]) {
				tab = maps.Clone(tab)
				tab["here"] = true
			}
			out = append(out, tab)
		}
		one := elem{"name": m.names[i], "parts": out}
		if m.under[i] > 0 {
			one["under"] = m.under[i]
		}
		done = append(done, one)
	}
	things := []any{}
	for _, id := range m.things {
		things = append(things, m.items[id])
	}
	for _, r := range m.reads {
		things = append(things, item{"id": r.key, "name": "", "kind": "text"})
	}
	room["pages"], room["things"] = done, things
	m.room, _ = json.Marshal(room)
	if m.pg, m.pt, m.where = 0, 0, "The layout"; len(m.room) > mostSent {
		m.no("it is too large to send to a screen. Use fewer or shorter paths")
	}
}

// try makes a part. On a screen one that is wrong is left out.
func (m *maker) try(v any) (out elem) {
	defer func() {
		switch p := recover().(type) {
		case nil:
		case *Problem:
			if !m.kept {
				panic(p)
			}
			if out = nil; m.wrong == nil {
				m.wrong = p
			}
		default:
			panic(p)
		}
	}()
	return m.element(v)
}

// states is how everything on it is, as a screen shows it.
func (m *made) states(things map[string]*row) map[string]surface.State {
	out := map[string]surface.State{}
	for _, id := range m.things {
		if out[id] = state(id, things[id]); m.gone[id] {
			out[id] = surface.State{Gone: true}
		}
		if m.players[id] {
			s := out[id]
			if s.M = playing(things[id]); s.Gone && !m.gone[id] && !things[id].away() {
				s = surface.State{M: s.M} // off, it does not say how loud it is
			}
			out[id] = s
		}
	}
	for _, r := range m.reads {
		most := 120
		if m.long[r.key] {
			most = 500
		}
		out[r.key] = surface.State{V: reading(things[r.id]), T: says(things[r.id], r.what, most)}
	}
	return out
}

// ------------------------------------------------------------------- small

func (m *maker) only(d *dict, known []string) {
	for _, k := range d.keys {
		if !slices.Contains(known, k) {
			m.no("`%s` is not something it can have. It can have %s", first(k, 40), strings.Join(slices.Sorted(slices.Values(known)), ", "))
		}
	}
}

func (m *maker) words(v any, most int) string {
	return first(strings.Join(strings.Fields(text(v)), " "), most)
}

func (m *maker) number(v any, what string, low, high float64) float64 {
	f, ok := num(v)
	if !ok || f < low || f > high {
		m.no("`%s` is a number from %g to %g", what, low, high)
	}
	return f
}

// num is a number, or in a shape [at the bottom, at the top].
func (m *maker) num(v any, what string, moves bool, low, high float64) any {
	two, ok := v.([]any)
	if !ok {
		return m.number(v, what, low, high)
	}
	if !moves {
		m.no("`%s` is one number here. Two belong to a shape's", what)
	}
	if len(two) != 2 {
		m.no("`%s` is one number, or two: at 0 and at 100", what)
	}
	return []any{m.number(two[0], what, low, high), m.number(two[1], what, low, high)}
}

func (m *maker) at(d *dict, moves bool) []any {
	at, _ := d.is["at"].([]any)
	if len(at) != 4 {
		m.no("it needs `at: [x, y, width, height]`")
	}
	out := make([]any, 4)
	for i, v := range at {
		out[i] = m.num(v, "at", moves, -4000, 4000)
	}
	if !moves && (out[2].(float64) < 20 || out[3].(float64) < 20) {
		m.no("it is too small to touch: `at` is [x, y, width, height], and 20 is the least")
	}
	return out
}

// least is what a part needs to be drawn in at all. On a page for a glass that stands up a unit across is
// smaller than one down.
func (m *maker) least(d *dict, w, h float64) {
	if m.pg > 0 && strings.HasSuffix(m.names[m.pg-1], " tall") {
		w, h = w*1.6, h/1.6
	}
	if at := m.at(d, false); at[2].(float64) < w || at[3].(float64) < h {
		m.no("it needs a place at least %g wide and %g high", w, h)
	}
}

func (m *maker) color(v any) any {
	if two, ok := v.([]any); ok && len(two) == 2 {
		return []any{m.one(two[0]), m.one(two[1])}
	}
	return m.one(v)
}

func (m *maker) one(v any) string {
	s, _ := v.(string)
	if !slices.Contains(colors, s) && !hexed.MatchString(s) {
		m.no("a color is one color, \"#rrggbb\" in quotation marks, or one of %s", strings.Join(colors, ", "))
	}
	return s
}

func (m *maker) colors(v any, theme string) elem {
	m.where = "Colors"
	out := elem{}
	if v == nil {
		return out
	}
	d, ok := v.(*dict)
	if !ok {
		m.no("they are listed under all, day, evening, night, medium or dark")
	}
	m.only(d, append([]string{"all"}, themes...))
	for _, when := range append([]string{"all"}, themes...) {
		if d.is[when] == nil {
			continue
		}
		rows, ok := d.is[when].(*dict)
		if !ok {
			m.no("`%s` lists names and colors", when)
		}
		m.only(rows, colors)
		for _, name := range rows.keys {
			c, _ := rows.is[name].(string)
			if !hexed.MatchString(c) {
				m.no("%s is \"#rrggbb\", in quotation marks", name)
			}
			if when == "all" || when == theme {
				out[name] = c
			}
		}
	}
	return out
}

// ------------------------------------------------------------------ things

func (m *maker) entity(v any) string {
	id := text(v)
	if t := thing.FindStringSubmatch(id); t == nil || t[2] != "" {
		if id == "" {
			id = "nothing"
		}
		m.no("%s is not the name of a thing, like light.lamp", first(id, 80))
	}
	if m.uses[id] = true; m.v.things[id] == nil {
		m.lost(id, "Home Assistant has no "+first(id, 80))
	}
	return id
}

func (m *maker) touch(v any, kinds []string, what string, by reach) string {
	id := m.entity(v)
	if !slices.Contains(kinds, domain(id)) {
		m.no("%s cannot be %s. That takes a %s", id, what, strings.Join(kinds, ", "))
	}
	m.allowed(id)
	it := m.v.item(id)
	if it == nil {
		if it = standIn(id); !m.gone[id] && !m.v.things[id].away() {
			m.lost(id, id+" has nothing that can be set from 0 to 100")
		}
	}
	it["name"] = short(text(it["name"]), m.area.name)
	m.put(id, it)
	if !m.gone[id] {
		r := m.moves[id]
		if r == nil {
			r = &reach{}
			m.moves[id] = r
		}
		r.level, r.warm, r.heat, r.to = r.level || by.level, r.warm || by.warm, r.heat || by.heat, append(r.to, by.to...)
	}
	return id
}

// player is a thing that plays, whether or not its volume can be set.
func (m *maker) player(d *dict) string {
	of := some(d.is["of"])
	if len(of) != 1 {
		m.no("`of` is one player")
	}
	id := m.entity(of[0])
	if r := m.v.things[id]; r != nil && domain(id) == "media_player" && m.items[id] == nil && m.v.item(id) == nil {
		m.put(id, item{"id": id, "name": short(first(r.name(id), 40), m.area.name), "kind": "text"})
		return id
	}
	return m.touch(id, []string{"media_player"}, "a player", reach{level: true})
}

func (m *maker) put(id string, it item) {
	if m.items[id] == nil {
		m.things = append(m.things, id)
	}
	m.items[id] = it
}

// allowed: some things no screen may work, whatever a layout says.
func (m *maker) allowed(id string) {
	r := m.v.things[id]
	if r == nil || r.fits(id) {
		return
	}
	why := id + " cannot be worked from a screen"
	switch domain(id) {
	case "cover":
		why = id + " is a way into the house, so a screen may not move it"
	case "lock", "alarm_control_panel":
		if text(r.a["code_format"]) != "" {
			why = id + " wants a code, and a screen has nowhere to type one"
		} else if r.away() { // what it can do is not known now
			m.lost(id, id+" does not answer")
			return
		}
	}
	if !m.kept {
		m.no("%s", why)
	}
	m.lost(id, why)
}

func some(v any) []any {
	if list, ok := v.([]any); ok {
		return list
	}
	return []any{v}
}

func (m *maker) of(d *dict, most int, kinds []string, what string, by reach) (out []any) {
	of := some(d.is["of"])
	if len(of) < 1 || len(of) > most {
		m.no("`of` is %s", map[bool]string{true: "one thing", false: fmt.Sprintf("1 to %d things", most)}[most == 1])
	}
	for _, e := range of {
		out = append(out, m.touch(e, kinds, what, by))
	}
	return out
}

// icon is an icon's path, or none until it is at hand.
func (m *maker) icon(v any) string {
	name := text(v)
	if !iconed.MatchString(name) {
		m.no("`icon` is a Material Design icon, like mdi:television")
	}
	path, have := m.icons[name]
	if !have && !slices.Contains(m.wants, name) {
		m.wants = append(m.wants, name)
	} else if have && path == "" {
		m.no("there is no icon %s", name)
	}
	return path
}

func (m *maker) page(v any) int {
	name := m.words(v, 30)
	i := slices.Index(m.names, name)
	if i < 0 {
		m.no("there is no page %q. There are %s", name, strings.Join(m.names, ", "))
	}
	return i + 1
}

// read is a thing that is only shown.
func (m *maker) read(id, what string) string {
	if slices.Contains(unread, domain(id)) || private.MatchString(what) {
		m.no("%s is not shown on a screen", strings.TrimSuffix(id+":"+what, ":"))
	}
	key := id + ":" + what
	if !slices.ContainsFunc(m.reads, func(r attribute) bool { return r.key == key }) {
		m.reads = append(m.reads, attribute{key, id, what})
	}
	return key
}

func (m *maker) text(v any) string {
	return braced.ReplaceAllStringFunc(m.words(v, 200), func(s string) string {
		name := strings.TrimSpace(s[1 : len(s)-1])
		switch name {
		case "ampm":
			return "{half}"
		case "room", "clock", "date", "status", "name", "value":
			return "{" + name + "}"
		}
		t := thing.FindStringSubmatch(name)
		if t == nil {
			m.no("{%s} is not known. Use {room}, {clock}, {ampm}, {date}, {status}, {name}, {value}, {sensor.name} or {media_player.name:media_title}", first(name, 60))
		}
		return "{" + m.read(m.entity(t[1]), t[2]) + "}"
	})
}

// ------------------------------------------------------------------- parts

func (m *maker) element(v any) elem {
	d, ok := v.(*dict)
	if !ok {
		m.no("it needs `kind:` and `at:`")
	}
	kind, _ := d.is["kind"].(string)
	made := m.controls[kind]
	if made == nil && !slices.Contains(hardware, kind) && !slices.Contains(shapes, kind) {
		m.no("there is no kind %q. There are %s, and what `controls:` makes", first(text(d.is["kind"]), 40), strings.Join(append(slices.Clone(hardware), shapes...), ", "))
	}
	if m.old && slices.Contains(newer, kind) {
		return nil
	}
	rest := d.without("kind", "when")
	var when elem
	if d.is["when"] != nil {
		when = m.whenOf(d.is["when"])
	}
	var out elem
	if slices.Contains(shapes, kind) {
		out = m.shape(kind, rest, true)
	} else {
		out = m.piece(kind, made, rest)
	}
	if out != nil && when != nil {
		out["when"] = when
	}
	return out
}

// whenOf: a part is there while any of these are on, or while none is.
func (m *maker) whenOf(v any) elem {
	d, ok := v.(*dict)
	if !ok || len(d.keys) != 1 || d.keys[0] != "any" && d.keys[0] != "none" {
		m.no("`when` is `any:` or `none:`, with the things to look at: it is there while any of them is on, or none")
	}
	of := some(d.is[d.keys[0]])
	if len(of) < 1 || len(of) > 12 {
		m.no("`when` looks at 1 to 12 things")
	}
	keys := []any{}
	for _, e := range of {
		keys = append(keys, m.read(m.entity(e), ""))
	}
	out := elem{"of": keys}
	if d.keys[0] == "none" {
		out["off"] = true
	}
	return out
}

func (m *maker) piece(kind string, made elem, d *dict) elem {
	m.where += " (" + kind + ")"
	is := kind
	if made != nil {
		is = "control"
	}
	m.only(d, fields[is])
	out := elem{"kind": is, "at": m.at(d, false)}
	has := func(k string) bool { return d.is[k] != nil }
	if has("step") {
		step := surface.Dynamic
		switch d.is["step"] {
		case "zoom":
			if step = surface.Zooming; is != "fader" {
				m.no("only a fader can have `step: zoom`")
			}
		case "dynamic":
			if is == "key" {
				m.no("only what is slid or turned can have `step: dynamic`")
			}
		default:
			if step = m.number(d.is["step"], "step", 1, 50); !slices.Contains(surface.Strides, step) {
				m.no("`step` is zoom, dynamic, or one of 1, 5, 10, 20, 25 and 50, in percent")
			}
		}
		if do := d.is["do"]; is == "key" && do != "volume_up" && do != "volume_down" {
			m.no("`step` belongs to a key with `do: volume_up` or `do: volume_down`, and to what is slid or turned")
		}
		out["step"] = step
	}
	all := reach{level: true, warm: true}
	switch is {
	case "control":
		m.count += len(made["parts"].([]any))
		m.enough()
		maps.Copy(out, made)
		by := made["by"].(string)
		out["name"] = m.words(d.is["name"], 40)
		touched := by != "tap" && by != "none"
		if has("of") && !has("do") {
			kinds := append(slices.Clone(moves), flips...)
			if made["warmth"] == true {
				kinds = []string{"light"}
			} else if touched {
				kinds = moves
			}
			if by == "none" {
				all = reach{}
			}
			of := m.of(d, 1, kinds, "moved by it", all)
			if out["of"] = of; by == "tap" && domain(of[0].(string)) == "climate" {
				m.no("a tap does nothing to a thermostat")
			}
			if out["name"] == "" {
				out["name"] = m.items[of[0].(string)]["name"]
			}
		} else if touched {
			m.no("it is moved by a finger, so it needs `of:`")
		}
		if has("run") || has("page") || has("do") {
			if by == "none" {
				m.no("its control has `by: none`, so nothing touches it")
			}
			maps.Copy(out, m.press(d))
			delete(out, "light")
			if has("do") && has("of") {
				of := []any{}
				for _, e := range some(d.is["of"]) {
					of = append(of, m.read(m.entity(e), ""))
				}
				out["of"] = of[:1]
			}
		}
	case "header":
		if has("name") || has("date") {
			out["name"], out["date"] = m.words(d.is["name"], 40), d.is["date"] == true
		}
	case "whites":
		maps.Copy(out, m.whites(d))
	case "thermostats":
		if at := m.at(d, false); at[2].(float64) < 340 || at[3].(float64) < 480 {
			m.no("it needs a place at least 340 wide and 480 high")
		}
		out["list"] = m.list(d, m.of(d, 3, []string{"climate"}, "a thermostat", reach{heat: true}))
	case "chart":
		maps.Copy(out, m.chart(d))
	case "cameras":
		of := slices.Clone(some(d.is["of"]))
		if len(of) < 1 || len(of) > mostCameras {
			m.no("`of` is 1 to %d cameras", mostCameras)
		}
		for i, e := range of {
			id := m.entity(e)
			if domain(id) != "camera" {
				m.no("%s is not a camera", id)
			}
			of[i], m.cameras[id] = id, true
		}
		out["list"] = m.list(d, of)
	case "weather":
		maps.Copy(out, m.weather(d))
	case "calendar":
		maps.Copy(out, m.calendar(d))
	case "media":
		m.least(d, 340, 170)
		id := m.player(d)
		of := []any{id}
		if out["of"], m.players[id] = of, true; !m.gone[id] {
			for _, v := range []string{"play_pause", "next", "previous"} {
				i := slices.IndexFunc(verbs, func(one verb) bool { return one.name == v })
				m.presses[v+"|"+id] = press{job: job{action: verbs[i].action}, of: []string{id}}
			}
		}
	case "fader":
		out["of"] = m.of(d, 12, moves, "a fader", all)
		if has("page") {
			out["page"] = m.page(d.is["page"])
		}
	case "dial":
		out["of"] = m.of(d, 1, moves, "a dial", all)
	case "blind":
		out["of"] = m.of(d, 1, []string{"cover"}, "a blind", all)
	case "slide":
		out["of"] = m.of(d, 1, []string{"lock", "alarm_control_panel"}, "a slide", all)
	case "switches":
		of := m.of(d, 6, flips, "a switch", all)
		names, ok := d.is["names"].([]any)
		if !ok && has("names") || len(names) > len(of) {
			m.no("`names` is a list, one for each thing")
		}
		for i, name := range names {
			it := maps.Clone(m.items[of[i].(string)])
			it["name"] = m.words(name, 30)
			m.items[of[i].(string)] = it
		}
		out["of"] = of
	case "key":
		return m.key(d, out)
	}
	if of, _ := out["of"].([]any); slices.Contains([]string{"fader", "dial", "blind", "slide", "media"}, is) {
		if out["name"] = m.words(d.is["name"], 40); out["name"] == "" {
			if out["name"] = any("Room"); len(of) == 1 {
				out["name"] = m.items[of[0].(string)]["name"]
			}
		}
	}
	return out
}

func (m *maker) key(d *dict, out elem) elem {
	has := func(k string) bool { return d.is[k] != nil }
	out["main"], out["sub"], out["name"] = d.is["main"] == true, m.words(d.is["sub"], 60), m.words(d.is["name"], 40)
	maps.Copy(out, m.press(d))
	if has("icon") {
		out["path"], out["view"] = m.icon(d.is["icon"]), 24
	}
	if has("size") {
		out["size"] = m.number(d.is["size"], "size", 16, 120)
	}
	if has("wait") {
		over := slices.Clone(some(d.is["over"]))
		if len(over) != 4 {
			m.no("a key with `wait:` needs `over: [x, y, width, height]`, where its countdown is shown")
		}
		for i, v := range over {
			over[i] = m.number(v, "over", 0, 1280)
		}
		if over[2].(float64) < 500 || over[3].(float64) < 240 {
			m.no("`over` has to be at least 500 wide and 240 high")
		}
		does, ok := d.is["does"].([]any)
		if !ok && has("does") || len(does) > 8 {
			m.no("`does` is a list of what it does, 8 lines at most")
		}
		if out["press"] == nil {
			m.no("`wait` is for a key with `run:` or `do:`")
		}
		said := []any{}
		for _, one := range does {
			said = append(said, m.words(one, 60))
		}
		out["wait"], out["over"], out["does"] = math.Trunc(m.number(d.is["wait"], "wait", 1, 60)), over, said
	} else if has("does") || has("over") {
		m.no("`does` and `over` belong to a key with `wait:`")
	}
	if has("color") {
		out["color"] = m.one(d.is["color"])
	}
	if out["press"] == "now" {
		if m.now == nil {
			return nil // at this time of day there is nothing for it to do
		}
		if out["name"] == "" {
			out["name"] = m.now.name
		}
		if out["sub"] == "" {
			out["sub"] = m.now.sub
		}
	}
	if d.is["lamp"] == "none" {
		delete(out, "light")
	} else if has("lamp") {
		out["light"] = m.read(m.entity(d.is["lamp"]), "")
	}
	if out["name"] == "" {
		m.no("a key needs a `name:`")
	}
	return out
}

// press is what a tap does. A screen sends only the name of it, and only names given here are done.
func (m *maker) press(d *dict) elem {
	var how []string
	for _, k := range []string{"run", "page", "do", "set", "match"} {
		if d.is[k] != nil {
			how = append(how, k)
		}
	}
	if len(how) != 1 {
		m.no("it needs one of `run:` (a scene, a script or now), `page:` (another page's name), `do:` with `of:`, " +
			"`set:` (things and how far each is) or `match:` (lights to bring to one level)")
	}
	do := ""
	switch v := d.is[how[0]]; how[0] {
	case "page":
		return elem{"page": m.page(v), "light": "page"}
	case "set":
		rows, ok := v.(*dict)
		if !ok || len(rows.keys) < 1 || len(rows.keys) > 20 {
			m.no("`set` lists 1 to 20 things, each with a number from 0 to 100")
		}
		out := elem{}
		for _, k := range rows.keys {
			to := m.number(rows.is[k], "set", 0, 100)
			// A light that is only on or off is sent all the way.
			out[m.touch(k, append([]string{"light", "fan", "media_player"}, flips...), "set by a key", reach{to: []float64{rounded(to, 1), 100 * math.Ceil(to/100)}})] = to
		}
		return elem{"set": out, "light": "set"}
	case "match":
		of, _ := v.([]any)
		if len(of) < 2 || len(of) > 12 {
			m.no("`match` is a list of 2 to 12 lights")
		}
		out := []any{}
		for _, e := range of {
			out = append(out, m.touch(e, []string{"light"}, "matched", reach{level: true}))
		}
		return elem{"match": out}
	case "run":
		if v == "now" {
			if m.now != nil {
				p := press{now: m.now}
				for _, b := range m.area.blinds {
					p.of = append(p.of, b.id)
				}
				m.presses["now"] = p
			}
			return elem{"press": "now"}
		}
		do = "run"
	case "do":
		if do = text(v); v == true { // YAML's yes and no
			do = "on"
		} else if v == false {
			do = "off"
		}
	}
	i := slices.IndexFunc(verbs, func(v verb) bool { return v.name == do })
	if i < 0 || do == "run" && how[0] == "do" {
		var all []string
		for _, v := range verbs {
			if v.name != "run" {
				all = append(all, v.name)
			}
		}
		m.no("`do` is one of %s", strings.Join(all, ", "))
	}
	v, of := verbs[i], d.is["of"]
	if how[0] == "run" {
		of = d.is["run"]
	}
	list, many := of.([]any)
	if many && !slices.Contains([]string{"on", "off", "lock"}, do) {
		m.no("%s works on one thing", do)
	}
	if many && (len(list) < 1 || len(list) > 12) {
		m.no("%s works on 1 to 12 things at once", do)
	}
	var ids []string
	for _, e := range some(of) {
		id := m.entity(e)
		if !slices.Contains(v.kinds, domain(id)) {
			m.no("%s cannot do that. %s takes a %s", id, do, strings.Join(v.kinds, ", "))
		}
		if m.allowed(id); len(ids) > 0 && domain(id) != domain(ids[0]) {
			m.no("things of one kind at a time")
		}
		ids = append(ids, id)
	}
	id, name := ids[0], ids[0]
	done := press{job: job{strings.Replace(v.action, "*", domain(id), 1), map[string]any{}}, of: ids}
	if do != "run" {
		name = strings.Join(append([]string{do}, ids...), "|")
	}
	// What is gone is not asked for anything; the others are.
	done.of = slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return m.gone[id] })
	switch {
	case do == "arm":
		if r := m.v.things[id]; r != nil && !m.gone[id] {
			var err error
			if done.action, err = arming(r.a, m.words(d.is["with"], 20)); err != nil {
				m.no("%s", strings.TrimSuffix(err.Error(), "."))
			}
		}
	case do == "stop":
		done.action = map[bool]string{true: "cover.stop_cover", false: "media_player.media_stop"}[domain(id) == "cover"]
	case v.takes != "":
		with := m.words(d.is["with"], 100)
		if with == "" {
			m.no("%s needs `with:`, the %s", do, v.takes)
		}
		done.data[v.takes], name = with, name+"|"+with
	}
	if len(done.of) > 0 {
		m.presses[name] = done
	}
	out := elem{"press": name}
	if do == "run" {
		out["light"] = "last"
	} else if !many && (do == "toggle" || do == "on") {
		out["light"] = m.read(id, "")
	}
	return out
}

// ------------------------------------------------------------- the larger ones

// bar is the row of tabs at the foot of every page.
func (m *maker) bar(v any) []elem {
	if v == nil {
		return nil
	}
	m.where = "Bar"
	rows, _ := v.([]any)
	if len(rows) < 2 || len(rows) > mostTabs {
		m.no("it is a list of 2 to %d tabs", mostTabs)
	}
	out := []elem{{"kind": "box", "at": []any{58, 645, 1164, 3}, "color": "light_edge", "round": 2}}
	wide := (1164 - 12*float64(len(rows)-1)) / float64(len(rows))
	for i, one := range rows {
		m.where = fmt.Sprint("Bar, tab ", i+1)
		d, ok := one.(*dict)
		if !ok {
			m.no("it needs `name:` and `page:`")
		}
		m.only(d, []string{"name", "page", "icon", "text", "tones"})
		to := d.is["page"]
		if to == nil {
			to = d.is["name"]
		}
		page := m.page(to)
		if m.under[page-1] > 0 {
			m.no("a tab opens a page that is not under another")
		}
		if (d.is["icon"] == nil) == (d.is["text"] == nil) {
			m.no("it needs an `icon:` or a `text:`")
		}
		tones := []any{}
		if v := d.is["tones"]; v != nil {
			list, ok := v.(*dict)
			if !ok || len(list.keys) > 12 {
				m.no("`tones` lists things and the color the tab has while each is on")
			}
			for _, k := range list.keys {
				tones = append(tones, []any{m.read(m.entity(k), ""), m.one(list.is[k])})
			}
		}
		name := m.words(d.is["name"], 20)
		if name == "" {
			name = m.names[page-1]
		}
		tab := elem{"kind": "tab", "at": []any{rounded(58+float64(i)*(wide+12), 1), 660, rounded(wide, 1), 106}, "page": page, "name": name, "tones": tones}
		if d.is["icon"] != nil {
			tab["path"], tab["view"] = m.icon(d.is["icon"]), 24
		} else {
			tab["text"] = m.text(d.is["text"])
		}
		out = append(out, tab)
	}
	return out
}

// list names the things of a part that has several.
func (m *maker) list(d *dict, of []any) (out []any) {
	names, ok := d.is["names"].([]any)
	if !ok && d.is["names"] != nil || len(names) > len(of) {
		m.no("`names` is a list, one for each thing")
	}
	for i, e := range of {
		name := ""
		if i < len(names) {
			name = m.words(names[i], 30)
		}
		if name == "" {
			name = short(m.v.name(e.(string)), m.area.name)
		}
		out = append(out, elem{"k": e, "name": name})
	}
	return out
}

func (m *maker) whites(d *dict) elem {
	names, ok := d.is["names"].(*dict)
	if d.is["names"] == nil {
		names, ok = newDict(), true
		for _, n := range []struct {
			name string
			k    float64
		}{{"Candle", 2200}, {"Warm", 2700}, {"White", 4000}, {"Daylight", 6000}} {
			names.put(n.name, n.k)
		}
	}
	if !ok || len(names.keys) < 2 || len(names.keys) > 8 {
		m.no("`names` is 2 to 8 names, each with its color temperature, like Warm: 2700")
	}
	list, cols := []any{}, 4.
	for _, n := range names.keys {
		list = append(list, elem{"k": "", "name": m.words(n, 20), "kelvin": m.number(names.is[n], first(n, 20), 1000, 12000)})
	}
	if d.is["across"] != nil {
		cols = math.Trunc(m.number(d.is["across"], "across", 1, 8))
	}
	return elem{"of": m.of(d, 12, []string{"light"}, "a light", reach{warm: true}), "cols": cols, "list": list}
}

// chart is what is drawn of the last day; charts.go asks Home Assistant for it.
func (m *maker) chart(d *dict) elem {
	n := 1
	for k := range m.charts {
		if strings.HasPrefix(k, "chart") {
			n++
		}
	}
	if n > mostCharts {
		m.no("there can be %d charts", mostCharts)
	}
	views, is, icons := []any{}, &spec{}, elem{}
	for _, kind := range []string{"rooms", "heating"} {
		if d.is[kind] == nil {
			continue
		}
		given, _ := d.is[kind].([]any)
		if len(given) < 1 || len(given) > mostRows {
			m.no("`%s` is a list of 1 to %d lines", kind, mostRows)
		}
		rows := []any{}
		for i, v := range given {
			one, ok := v.(*dict)
			if !ok {
				m.no("each of `%s` needs `of:`", kind)
			}
			m.only(one, []string{"of", "name", "short", "color", "shown"})
			of, name := some(one.is["of"]), m.words(one.is["name"], 14)
			on := one.is["shown"] != false
			if len(of) == 1 && of[0] == "set" {
				if kind != "heating" {
					m.no("`of: set`, what the thermostats are set to, belongs in `heating`")
				}
				if name == "" {
					name = "Set to"
				}
				rows = append(rows, elem{"k": "set", "name": name, "on": on})
				continue
			}
			if len(of) < 1 || len(of) > 3 {
				m.no("a line is of one thing, or of 3 at most")
			}
			var ids []string
			for _, e := range of {
				id := m.entity(e)
				if kind := domain(id); kind != "sensor" && kind != "climate" {
					m.no("%s is not a sensor or a thermostat", id)
				}
				ids = append(ids, id)
			}
			color := inks[i%len(inks)]
			if one.is["color"] != nil {
				color = m.one(one.is["color"])
			}
			if name == "" {
				name = first(short(m.v.name(ids[0]), ""), 14)
			}
			brief := m.words(one.is["short"], 8)
			if brief == "" {
				brief = first(name, 8)
			}
			key := strings.Join(ids, "+")
			if is.Rows == nil {
				is.Rows = map[string][]string{}
			}
			is.Rows[key] = ids
			rows = append(rows, elem{"k": key, "name": name, "short": brief, "color": color, "on": on})
		}
		views = append(views, elem{"kind": kind, "name": capital(kind), "rows": rows})
	}
	if d.is["weather"] != nil {
		is.Weather = m.forecasts(d.is["weather"], "weather")
		views, icons = append(views, elem{"kind": "weather", "name": "Weather"}), m.sky()
	}
	if len(views) == 0 {
		m.no("it needs `rooms:`, `heating:` or `weather:`")
	}
	key := fmt.Sprint("chart", n)
	m.charts[key] = is
	return elem{"name": key, "views": views, "icons": icons}
}

func (m *maker) forecasts(v any, what string) (out []string) {
	of, list := v.([]any)
	if !list {
		of = []any{v, v}
	} else if len(of) == 1 {
		of = []any{of[0], of[0]}
	}
	for _, e := range of {
		if id := m.entity(e); len(of) != 2 || domain(id) != "weather" {
			m.no("`%s` is a weather thing, or two: the one for the hours and the one for the days", what)
		} else {
			out = append(out, id)
		}
	}
	if len(out) != 2 {
		m.no("`%s` is a weather thing, or two: the one for the hours and the one for the days", what)
	}
	return out
}

func (m *maker) sky() elem {
	out := elem{}
	for _, k := range slices.Sorted(maps.Keys(sky)) {
		out[k] = m.icon("mdi:" + sky[k])
	}
	return out
}

// ask gives a part the data of others that ask for the same, or data of its own.
func (m *maker) ask(kind string, is *spec) string {
	n := 0
	for k, have := range m.charts {
		if strings.HasPrefix(k, kind) {
			if n++; have.key() == is.key() {
				return k
			}
		}
	}
	if n >= mostAsked {
		m.no("there can be %d different ones", mostAsked)
	}
	key := fmt.Sprint(kind, n+1)
	m.charts[key] = is
	return key
}

// weather is how it is now, and the next days.
func (m *maker) weather(d *dict) elem {
	m.least(d, 260, 170)
	is, days := &spec{Weather: m.forecasts(d.is["of"], "of"), Now: true}, 5.
	if d.is["days"] != nil {
		days = math.Trunc(m.number(d.is["days"], "days", 0, 7))
	}
	return elem{"list": []any{elem{"k": m.ask("weather", is), "name": m.words(d.is["name"], 30)}}, "cols": days, "icons": m.sky()}
}

// calendar is what comes next in some calendars.
func (m *maker) calendar(d *dict) elem {
	m.least(d, 260, 170)
	of, is := slices.Clone(some(d.is["of"])), &spec{Days: 7}
	if len(of) < 1 || len(of) > 8 {
		m.no("`of` is 1 to 8 calendars")
	}
	for i, e := range of {
		id := m.entity(e)
		if domain(id) != "calendar" {
			m.no("%s is not a calendar", id)
		}
		of[i], is.Calendars = id, append(is.Calendars, id)
	}
	if d.is["days"] != nil {
		is.Days = int(m.number(d.is["days"], "days", 1, 31))
	}
	tones, ok := d.is["colors"].([]any)
	if !ok && d.is["colors"] != nil || len(tones) > len(of) {
		m.no("`colors` is a list, one for each calendar")
	}
	rows := m.list(d, of)
	for i, r := range rows {
		c := inks[i%len(inks)]
		if i < len(tones) {
			c = m.one(tones[i])
		}
		r.(elem)["color"] = c
	}
	return elem{"list": append([]any{elem{"k": m.ask("calendar", is), "name": m.words(d.is["name"], 30)}}, rows...)}
}

// ------------------------------------------------------------------ shapes

func (m *maker) enough() {
	if m.count > mostShapes {
		m.no("that is more than %d shapes, which is too much to draw at once", mostShapes)
	}
}

func (m *maker) shape(kind string, d *dict, onPage bool) elem {
	m.where += " (" + kind + ")"
	known := fields[kind]
	if !onPage {
		known = slices.DeleteFunc(slices.Clone(known), func(k string) bool { return k == "of" })
	}
	m.only(d, known)
	m.count++
	m.enough()
	of := onPage && d.is["of"] != nil
	moves, two := !onPage || of, false
	out := elem{"kind": kind, "at": m.at(d, true)}
	for _, v := range out["at"].([]any) {
		_, is := v.([]any)
		two = two || is
	}
	if of {
		id := m.entity(d.is["of"])
		r := m.v.things[id]
		var it item
		if r != nil && domain(id) != "alarm_control_panel" && r.fits(id) {
			it = m.v.item(id)
		}
		if it != nil { // it follows a finger that is on the thing elsewhere
			if m.items[id] == nil {
				m.put(id, it)
			}
			out["of"] = []any{id}
		} else {
			out["of"] = []any{m.read(id, "")}
		}
	}
	for _, n := range []struct {
		name      string
		low, high float64
	}{{"round", 0, 2000}, {"wide", 0, 1000}, {"from", -720, 720}, {"to", -720, 720}, {"turn", -720, 720}, {"spin", -3600, 3600},
		{"size", 6, 400}, {"alpha", 0, 1}} {
		if d.is[n.name] != nil {
			out[n.name] = m.num(d.is[n.name], n.name, true, n.low, n.high)
			_, is := out[n.name].([]any)
			two = two || is
		}
	}
	if two && !moves {
		m.no("a number with two ends needs `of:`, the thing that moves it")
	}
	if d.is["color"] != nil {
		out["color"] = m.color(d.is["color"])
	}
	if v := d.is["show"]; v != nil {
		show := text(v)
		if yes, is := v.(bool); is { // YAML may read on and off as yes and no
			show = map[bool]string{true: "on", false: "off"}[yes]
		}
		if !slices.Contains(showns, show) {
			m.no("`show` is one of %s", strings.Join(showns, ", "))
		}
		out["show"] = show
	}
	if v := d.is["look"]; v != nil {
		if v != "flat" && v != "raised" && v != "sunk" {
			m.no("`look` is flat, raised or sunk")
		}
		out["look"] = v
	}
	switch kind {
	case "arc", "line":
		if out["wide"] == nil {
			out["wide"] = 6
		}
		if kind == "arc" && (out["from"] == nil || out["to"] == nil) {
			m.no("it needs `from:` and `to:`, in degrees with 0 at the top")
		}
	case "path":
		path := text(d.is["path"])
		if len(path) > 8000 || !pathed.MatchString(path) {
			m.no("`path` is an SVG path, like \"M4 4H20V20H4Z\"")
		}
		if out["path"], out["view"] = path, 24; d.is["view"] != nil {
			out["view"] = m.number(d.is["view"], "view", 1, 4000)
		}
	case "icon":
		out["kind"], out["path"], out["view"] = "path", m.icon(d.is["icon"]), 24
	case "text":
		said := m.text(d.is["text"])
		if out["text"] = said; said == "" {
			m.no("it needs `text:`")
		}
		if out["size"] == nil {
			out["size"] = 28
		}
		if d.is["lines"] != nil {
			out["lines"] = math.Trunc(m.number(d.is["lines"], "lines", 1, 12))
			for _, t := range braced.FindAllStringSubmatch(said, -1) {
				m.long[t[1]] = true
			}
		}
		out["bold"], out["align"] = d.is["bold"] == true, "start"
		if v := d.is["align"]; v != nil {
			if v != "start" && v != "middle" && v != "end" {
				m.no("`align` is start, middle or end")
			}
			out["align"] = v
		}
	}
	return out
}

func (m *maker) control(v any) elem {
	d, ok := v.(*dict)
	if !ok {
		m.no("it needs `box:`, `by:` and `parts:`")
	}
	m.only(d, []string{"box", "by", "span", "sets", "parts"})
	box, _ := d.is["box"].([]any)
	if len(box) != 2 {
		m.no("it needs `box: [width, height]`, the size its parts are placed in")
	}
	w, h := m.number(box[0], "box", 10, 2000), m.number(box[1], "box", 10, 2000)
	by, sets := "none", "level"
	if d.is["by"] != nil {
		by = text(d.is["by"])
	}
	if !slices.Contains(ways, by) {
		m.no("`by` is how a finger moves it: %s", strings.Join(ways, ", "))
	}
	if d.is["sets"] != nil {
		sets = text(d.is["sets"])
	}
	if sets != "level" && sets != "warmth" {
		m.no("`sets` is level or warmth")
	}
	parts, _ := d.is["parts"].([]any)
	if len(parts) < 1 || len(parts) > mostParts {
		m.no("`parts` is a list of shapes, %d at most", mostParts)
	}
	where, before, out := m.where, m.count, []any{}
	for i, p := range parts {
		m.where = fmt.Sprintf("%s, part %d", where, i+1)
		one, ok := p.(*dict)
		kind := ""
		if ok {
			kind, _ = one.is["kind"].(string)
		}
		if !slices.Contains(shapes, kind) {
			m.no("a control is made of %s", strings.Join(shapes, ", "))
		}
		out = append(out, m.shape(kind, one.without("kind"), false))
	}
	m.where, m.count = where, before // they count where they are used
	span := h
	if by == "left" || by == "right" {
		span = w
	}
	if d.is["span"] != nil {
		span = m.number(d.is["span"], "span", 10, 4000)
	}
	made := elem{"box": []any{w, h}, "by": by, "span": m.number(span, "span", 10, 4000), "parts": out}
	if sets == "warmth" {
		made["warmth"] = true
	}
	return made
}
