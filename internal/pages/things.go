package pages

import (
	"errors"
	"fmt"
	"hash/fnv"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/bruhautomation/openigor/internal/surface"
)

// What the things of a house are to a screen: how it moves them, how they are, and what is done when a
// finger asked for something. Everything a screen sends is held to its range here.

// wayIn are the covers somebody could come in by. No screen moves them.
var wayIn = []string{"garage", "gate", "door"}

var (
	moves  = []string{"light", "fan", "media_player", "cover", "climate"} // what has a place between 0 and 100
	flips  = []string{"switch", "input_boolean", "light", "fan"}
	worked = []string{"light", "fan", "media_player", "cover", "climate", "switch", "input_boolean", "lock", "scene",
		"script", "remote", "button", "input_button", "alarm_control_panel", "camera"}
	modes = []string{"off", "heat", "cool", "heat_cool", "auto"}
)

func domain(id string) string { d, _, _ := strings.Cut(id, "."); return d }

func num(v any) (float64, bool) { f, ok := v.(float64); return f, ok }

// or is a number of an attribute, or another where there is none.
func or(v any, other float64) float64 {
	if f, ok := num(v); ok && f != 0 {
		return f
	}
	return other
}

func words(v any) (out []string) {
	list, _ := v.([]any)
	for _, one := range list {
		if s, ok := one.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func first(s string, most int) string {
	if r := []rune(s); len(r) > most {
		return string(r[:most])
	}
	return s
}

func capital(s string) string {
	_, n := utf8.DecodeRuneInString(s)
	return strings.ToUpper(s[:n]) + s[n:]
}

// short is a thing's name without its room's: "Kitchen Island" in the Kitchen is "Island".
func short(name, room string) string {
	left, is := strings.Fields(strings.ToLower(room)), strings.Fields(name)
	for len(is) > 1 && slices.Contains(left, strings.ToLower(is[0])) {
		is = is[1:]
	}
	return first(strings.Join(is, " "), 30)
}

// item is a thing as a screen moves it: a surface.Item, with only what it has.
type item = map[string]any

func (r *row) item(id string) item {
	a, kind := r.a, domain(id)
	out, can := item{"id": id, "name": first(r.name(id), 40), "kind": kind}, int(or(a["supported_features"], 0))
	switch kind {
	case "light":
		ways := words(a["supported_color_modes"])
		out["dim"] = slices.ContainsFunc(ways, func(w string) bool { return w != "onoff" })
		out["warm"] = slices.Contains(ways, "color_temp")
		low, high := or(a["min_color_temp_kelvin"], 0), or(a["max_color_temp_kelvin"], 0)
		if out["warm"] == true && low != 0 && high > low {
			out["kelvin"] = []any{low, high}
		}
	case "cover":
		out["kind"], out["dim"], out["late"] = "blind", can&4 != 0, true
	case "fan":
		if can&1 == 0 {
			return nil
		}
		out["steps"] = max(1, min(20, math.RoundToEven(100/or(a["percentage_step"], 100./3))))
	case "media_player":
		if can&4 == 0 {
			return nil
		}
		out["kind"], out["steps"] = "volume", 20.
	case "climate":
		low, some := num(a["min_temp"])
		high, more := num(a["max_temp"])
		if can&3 == 0 || !some || !more || high <= low {
			return nil
		}
		step := or(a["target_temp_step"], 1)
		out["low"], out["high"], out["unit"], out["late"] = low, high, "°", true
		out["steps"] = max(1, min(200, math.RoundToEven((high-low)/step)))
	case "switch", "input_boolean":
		out["kind"] = "switch"
	case "alarm_control_panel":
		out["kind"] = "alarm"
	case "lock":
	default:
		return nil
	}
	return out
}

// standIn is what is drawn for a thing that is not there.
func standIn(id string) item {
	_, name, _ := strings.Cut(id, ".")
	name = strings.TrimSpace(strings.ReplaceAll(name, "_", " "))
	out := item{"id": id, "name": first(capital(name), 40)}
	switch kind := domain(id); kind {
	case "light":
		out["kind"], out["dim"] = kind, true
	case "cover":
		out["kind"], out["dim"], out["late"] = "blind", true, true
	case "fan":
		out["kind"], out["steps"] = kind, 3.
	case "media_player":
		out["kind"], out["steps"] = "volume", 20.
	case "climate":
		out["kind"], out["steps"], out["late"] = kind, 20., true
	case "lock":
		out["kind"] = kind
	case "alarm_control_panel":
		out["kind"] = "alarm"
	default:
		out["kind"] = "switch"
	}
	return out
}

func (v *view) item(id string) item {
	r := v.things[id]
	if it := v.items[id]; it != nil && r.away() { // it may say less of itself than when it was here
		return maps.Clone(it)
	}
	if r == nil {
		return nil
	}
	return r.item(id)
}

func (v *view) name(id string) string {
	if r := v.things[id]; r != nil {
		return r.name(id)
	}
	return text(standIn(id)["name"])
}

// fits says whether a screen may work a thing at all.
func (r *row) fits(id string) bool {
	switch kind := domain(id); kind {
	case "cover":
		return !slices.Contains(wayIn, text(r.a["device_class"]))
	case "lock":
		return text(r.a["code_format"]) == "" // there is nowhere to type one
	case "alarm_control_panel":
		return text(r.a["code_format"]) == "" && int(or(r.a["supported_features"], 0))&7 != 0
	default:
		return slices.Contains(worked, kind)
	}
}

// -------------------------------------------------------------- how it is

var activity = map[string]string{"heating": "Heating", "preheating": "Heating", "cooling": "Cooling", "idle": "Idle", "fan": "Fan",
	"drying": "Drying", "defrosting": "Defrosting", "off": "Off"}

func state(id string, r *row) surface.State {
	kind, gone := domain(id), surface.State{Gone: true}
	if r == nil || r.away() && !slices.Contains([]string{"scene", "script", "button", "input_button"}, kind) {
		return gone
	}
	s, a := r.s, r.a
	is := func(yes bool, v float64) surface.State {
		if !yes {
			v = 0
		}
		return surface.State{V: v}
	}
	switch kind {
	case "light":
		if s != "on" {
			return surface.State{}
		}
		out := surface.State{V: 100}
		if v, ok := num(a["brightness"]); ok {
			out.V = max(1, math.RoundToEven(v/2.55))
		}
		low, high, now := or(a["min_color_temp_kelvin"], 0), or(a["max_color_temp_kelvin"], 0), or(a["color_temp_kelvin"], 0)
		if low != 0 && high > low && now != 0 {
			out.W = new(rounded(min(max((high-now)/(high-low), 0), 1), 3))
		}
		return out
	case "fan":
		v, ok := num(a["percentage"])
		if !ok {
			v = 100
		}
		return is(s == "on", v)
	case "media_player":
		v, ok := num(a["volume_level"])
		if !ok {
			return gone
		}
		return is(a["is_volume_muted"] != true, math.RoundToEven(v*100))
	case "cover":
		if at, ok := num(a["current_position"]); ok {
			return surface.State{V: 100 - at}
		}
		return is(s == "closed" || s == "opening", 100)
	case "lock":
		return is(s == "locked" || s == "unlocking", 1)
	case "climate":
		low, some := num(a["min_temp"])
		high, more := num(a["max_temp"])
		if !some || !more || high <= low {
			return gone
		}
		at, one := num(a["temperature"])
		c := &surface.Climate{Lo: or(a["target_temp_low"], low), Hi: or(a["target_temp_high"], high), To: low, Min: low, Max: high,
			Step: or(a["target_temp_step"], 1), Mode: s, Doing: activity[text(a["hvac_action"])], Modes: []string{}}
		if now, ok := num(a["current_temperature"]); ok {
			c.Now = &now
		}
		for _, m := range words(a["hvac_modes"]) {
			if slices.Contains(modes, m) {
				c.Modes = append(c.Modes, m)
			}
		}
		if !one { // it keeps between two, or is off: nothing for one fader to move
			return surface.State{Gone: true, C: c}
		}
		c.To = at
		return surface.State{V: rounded(min(max((at-low)/(high-low), 0), 1)*100, 2), C: c}
	case "alarm_control_panel":
		return is(s != "disarmed", 1)
	}
	return is(s == "on", 1)
}

var onWords = []string{"on", "open", "playing", "home", "unlocked", "heat", "cool", "active", "triggered", "arming", "pending"}

// reading is how far along a thing is that is only read: a percentage, or on.
func reading(r *row) float64 {
	if r == nil {
		return 0
	}
	if v, err := strconv.ParseFloat(strings.TrimSpace(r.s), 64); err == nil {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return 0
		}
		return rounded(min(max(v, 0), 100), 1)
	}
	if slices.Contains(onWords, r.s) || strings.HasPrefix(r.s, "armed_") {
		return 100
	}
	return 0
}

// says is a thing that is only read, or an attribute of it, in words.
func says(r *row, what string, most int) string {
	if r == nil || r.away() && what == "" {
		return "–"
	}
	v := any(r.s)
	if what != "" {
		v = r.a[what]
	}
	said := text(v)
	if said == "" {
		return ""
	}
	if n, err := strconv.ParseFloat(said, 64); err != nil {
		said = capital(strings.ReplaceAll(said, "_", " "))
	} else if !math.IsNaN(n) && !math.IsInf(n, 0) && strings.Contains(said, ".") {
		said = strings.TrimSuffix(strconv.FormatFloat(n, 'f', 1, 64), ".0")
	}
	if unit := text(r.a["unit_of_measurement"]); what == "" && unit != "" {
		if !slices.Contains([]string{"%", "°", "°C", "°F"}, unit) {
			said += " "
		}
		said += unit
	}
	return first(said, most)
}

// ------------------------------------------------------- what a finger did

// asked is what a screen wants of a thing: a surface.Command as it came.
type asked struct {
	V    *float64 `json:"v"`
	W    *float64 `json:"w"`
	Lo   *float64 `json:"lo"`
	Hi   *float64 `json:"hi"`
	To   *float64 `json:"to"`
	Mode string   `json:"mode"`
	Step float64  `json:"step"` // of a key that makes it louder or quieter, in percent
}

// job is one action of Home Assistant's, and what goes with it.
type job struct {
	action string
	data   map[string]any
}

var errAsked = errors.New("That was not understood.")

func held(v *float64, low, high float64) float64 { return min(max(*v, low), high) }

// doing is what has to be done for what a finger asked of a thing.
func doing(id string, want asked, r *row) ([]job, error) {
	kind, a := domain(id), map[string]any(nil)
	if r != nil {
		a = r.a
	}
	can := int(or(a["supported_features"], 0))
	if kind == "climate" && (want.Lo != nil || want.Hi != nil || want.To != nil || want.Mode != "") {
		return heating(want, r)
	}
	v := 0.
	if want.V != nil {
		v = held(want.V, 0, 100)
	}
	one := func(action string, data map[string]any) ([]job, error) { return []job{{action, data}}, nil }
	if kind == "light" {
		if want.V != nil && v == 0 {
			return one("light.turn_off", nil)
		}
		data := map[string]any{}
		if want.V != nil && slices.ContainsFunc(words(a["supported_color_modes"]), func(w string) bool { return w != "onoff" }) {
			data["brightness_pct"] = max(1, math.RoundToEven(v))
		}
		if low, high := or(a["min_color_temp_kelvin"], 0), or(a["max_color_temp_kelvin"], 0); want.W != nil && low != 0 && high != 0 {
			data["color_temp_kelvin"] = math.RoundToEven(high - held(want.W, 0, 1)*(high-low))
		}
		if len(data) == 0 && want.V == nil {
			return nil, nil
		}
		return one("light.turn_on", data)
	}
	if want.V == nil {
		return nil, nil
	}
	switch kind {
	case "fan":
		if v == 0 {
			return one("fan.turn_off", nil)
		}
		return one("fan.set_percentage", map[string]any{"percentage": math.RoundToEven(v)})
	case "media_player":
		var out []job
		if v > 0 && a["is_volume_muted"] == true {
			out = append(out, job{"media_player.volume_mute", map[string]any{"is_volume_muted": false}})
		}
		return append(out, job{"media_player.volume_set", map[string]any{"volume_level": rounded(v/100, 2)}}), nil
	case "cover":
		if slices.Contains(wayIn, text(a["device_class"])) {
			return nil, errors.New("That is a way into the house, so a screen may not move it.")
		}
		if can&4 != 0 {
			return one("cover.set_cover_position", map[string]any{"position": 100 - math.RoundToEven(v)})
		}
		return one(map[bool]string{true: "cover.close_cover", false: "cover.open_cover"}[v >= 50], nil)
	case "lock":
		if v != 0 && v != 1 || text(a["code_format"]) != "" {
			return nil, errAsked
		}
		return one(map[bool]string{true: "lock.lock", false: "lock.unlock"}[v == 1], nil)
	case "alarm_control_panel":
		if v != 0 && v != 1 || text(a["code_format"]) != "" {
			return nil, errAsked
		}
		if v == 0 {
			return one("alarm_control_panel.alarm_disarm", nil)
		}
		action, err := arming(a, "")
		if err != nil {
			return nil, err
		}
		return one(action, nil)
	case "climate":
		low, some := num(a["min_temp"])
		high, more := num(a["max_temp"])
		if !some || !more {
			return nil, nil
		}
		step := or(a["target_temp_step"], 1)
		at := low + math.RoundToEven(v/100*(high-low)/step)*step
		return one("climate.set_temperature", map[string]any{"temperature": rounded(min(at, high), 2)})
	case "switch", "input_boolean":
		return one(kind+map[bool]string{true: ".turn_on", false: ".turn_off"}[v > 0], nil)
	}
	return nil, nil
}

// heating is what was tapped on a thermostat: a mode it has, or temperatures in its range.
func heating(want asked, r *row) ([]job, error) {
	if r.away() {
		return nil, errors.New("The thermostat does not answer.")
	}
	a := r.a
	if want.Mode != "" {
		if !slices.Contains(modes, want.Mode) || !slices.Contains(words(a["hvac_modes"]), want.Mode) {
			return nil, errors.New("The thermostat has no such mode.")
		}
		return []job{{"climate.set_hvac_mode", map[string]any{"hvac_mode": want.Mode}}}, nil
	}
	low, some := num(a["min_temp"])
	high, more := num(a["max_temp"])
	if !some || !more {
		return nil, errors.New("The thermostat does not answer.")
	}
	step := or(a["target_temp_step"], 1)
	at := func(v *float64) float64 {
		return rounded(min(max(math.RoundToEven(held(v, low, high)/step)*step, low), high), 2)
	}
	if want.Lo != nil || want.Hi != nil {
		if want.Lo == nil || want.Hi == nil || int(or(a["supported_features"], 0))&2 == 0 {
			return nil, errAsked
		}
		cold, warm := at(want.Lo), at(want.Hi)
		if cold >= warm {
			return nil, errors.New("The heat has to be set lower than the cooling.")
		}
		return []job{{"climate.set_temperature", map[string]any{"target_temp_low": cold, "target_temp_high": warm}}}, nil
	}
	return []job{{"climate.set_temperature", map[string]any{"temperature": at(want.To)}}}, nil
}

// arming is what turns an alarm on: the way asked for, or the first one it has.
func arming(a map[string]any, how string) (string, error) {
	ways, bits, can := []string{"home", "away", "night"}, []int{1, 2, 4}, int(or(a["supported_features"], 0))
	var has []string
	for i, w := range ways {
		if can&bits[i] != 0 {
			has = append(has, w)
		}
	}
	if how == "" && len(has) > 0 {
		how = has[0]
	}
	if !slices.Contains(has, how) {
		return "", fmt.Errorf("The alarm has no %.20q. It has %s.", how, strings.Join(has, ", "))
	}
	return "alarm_control_panel.alarm_arm_" + how, nil
}

// ------------------------------------------------------------------ a room

// found is what a room has for a panel, sorted out.
type found struct {
	id, name                      string
	lights, fans, players, blinds []pick
	heat, scenes                  []pick
	whites                        []string // lights that have more than one white
}

type pick struct{ id, name string }

var sceneOrder = []string{"bright", "evening", "relax", "movie", "dim", "night", "off"}

func (v *view) find(id string) *found {
	where := v.areas[id]
	if where == nil {
		return nil
	}
	var out = &found{id: id, name: where.name}
	some := func(kind string, need int) (ids []string) {
		for _, e := range where.has {
			if r := v.things[e]; r != nil && domain(e) == kind && r.fits(e) {
				if can := int(or(r.a["supported_features"], 0)); need == 0 || can&need != 0 || v.items[e] != nil {
					ids = append(ids, e)
				}
			}
		}
		return ids
	}
	// A group stands for its members, unless it is the whole room.
	groups := func(ids []string) (out []string) {
		whole, inside := map[string]bool{}, map[string]bool{}
		for _, e := range ids {
			var in []string
			for _, m := range words(v.things[e].a["entity_id"]) {
				if slices.Contains(ids, m) && !slices.Contains(in, m) {
					in = append(in, m)
				}
			}
			if len(in) > 1 && len(in) >= len(ids)-1 {
				whole[e] = true
				continue
			}
			for _, m := range in {
				inside[m] = true
			}
		}
		for _, e := range ids {
			if !whole[e] && !inside[e] {
				out = append(out, e)
			}
		}
		return out
	}
	named := func(ids []string, most int) (out []pick) {
		for _, e := range ids[:min(len(ids), most)] {
			out = append(out, pick{e, short(v.name(e), where.name)})
		}
		return out
	}
	out.lights = named(groups(some("light", 0)), 8)
	out.fans, out.players = named(some("fan", 1), 1), named(some("media_player", 4), 1)
	out.blinds, out.heat = named(groups(some("cover", 0)), 3), named(some("climate", 3), 3)
	for i, b := range out.blinds {
		if strings.Trim(b.name, "0123456789") == "" {
			out.blinds[i].name = "Blind " + b.name
		}
	}
	for _, l := range out.lights {
		if it := v.item(l.id); it["kelvin"] != nil {
			out.whites = append(out.whites, l.id)
		}
	}
	scenes := some("scene", 0)
	rank := func(e string) (int, []string) {
		is := strings.Fields(strings.ToLower(v.name(e)))
		n := slices.IndexFunc(sceneOrder, func(w string) bool { return slices.Contains(is, w) })
		if n < 0 {
			n = len(sceneOrder)
		}
		return n, is
	}
	slices.SortStableFunc(scenes, func(a, b string) int {
		n, one := rank(a)
		m, two := rank(b)
		if n != m {
			return n - m
		}
		return slices.Compare(one, two)
	})
	out.scenes = named(scenes, 4)
	return out
}

// area is a room by its id or its name, or "".
func (v *view) area(name string) string {
	if v.areas[name] != nil {
		return name
	}
	plain := strings.Join(strings.Fields(strings.ToLower(name)), " ")
	ids := slices.Sorted(maps.Keys(v.areas))
	for _, id := range ids {
		if plain != "" && strings.ToLower(v.areas[id].name) == plain {
			return id
		}
	}
	return ""
}

// timely is the key that changes with the time of day.
type timely struct{ name, sub, run, blinds string }

func (v *view) now(f *found, part string) *timely {
	if f == nil {
		return nil
	}
	out := timely{name: map[string]string{"morning": "Good morning", "day": "All off", "evening": "Wind down", "night": "Bedtime"}[part]}
	var said []string
	for _, want := range map[string][]string{"day": {"off"}, "evening": {"evening", "relax", "dim"}, "night": {"off"}}[part] {
		for _, s := range f.scenes {
			if out.run == "" && slices.Contains(strings.Fields(strings.ToLower(v.name(s.id))), want) {
				out.run, said = s.id, []string{s.name}
				if strings.EqualFold(s.name, "off") {
					said[0] = "Lights off"
				}
			}
		}
	}
	if len(f.blinds) > 0 {
		out.blinds = map[string]string{"morning": "open", "evening": "close", "night": "close"}[part]
		if out.blinds != "" {
			said = append(said, map[string]string{"open": "blinds up", "close": "blinds down"}[out.blinds])
		}
	}
	if len(said) == 0 {
		return nil
	}
	out.sub = capital(strings.Join(said, ", "))
	return &out
}

// playing is what a player plays.
func playing(r *row) *surface.Media {
	if r == nil {
		return nil
	}
	a, can := r.a, int(or(r.a["supported_features"], 0))
	line := func(names ...string) string {
		for _, n := range names {
			if s := first(strings.Join(strings.Fields(text(a[n])), " "), 100); s != "" {
				return s
			}
		}
		return ""
	}
	out := &surface.Media{Is: r.s, Title: line("media_title", "media_channel", "app_name", "source"), By: line("media_artist", "media_series_title", "media_album_name"),
		Back: can&16 != 0, Next: can&32 != 0, Art: art(r)}
	if out.Is != "playing" && out.Is != "paused" && out.Is != "buffering" {
		out.Title, out.By = "", ""
	}
	return out
}

// art names the picture of what plays. Its address holds a key of Home Assistant's, so it is not told.
func art(r *row) string {
	if at := text(r.a["entity_picture"]); at != "" && !r.away() {
		h := fnv.New32a()
		_, _ = h.Write([]byte(at))
		return strconv.FormatUint(uint64(h.Sum32()), 36)
	}
	return ""
}
