// Package settings keeps what the owner chose. It writes only when something changed, and then only
// once things have been quiet for a while: a device's old storage may be near the end of its life.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Store is the settings as they are.
type Store struct {
	mu     sync.Mutex
	path   string
	defs   []Def
	at     map[string]int
	is     map[string]any
	watch  []func(key string)
	timer  *time.Timer
	quiet  time.Duration
	saved  string
	Writes int // how often it was written since the start

	forced     *bool // night or day, as somebody said
	dark       bool
	since      time.Time // the light has been on the other side since then
	turns      time.Time
	rise, sets float64
}

// Open reads the settings kept in dir. has says which hardware is there; settings for other hardware
// are left out.
func Open(dir string, has func(string) bool, buttons ...string) (*Store, error) {
	s := &Store{path: filepath.Join(dir, "settings.json"), at: map[string]int{}, is: map[string]any{}, quiet: 4 * time.Second}
	list := List
	if i := slices.IndexFunc(list, func(d Def) bool { return d.Group == "buttons" }); len(buttons) > 0 {
		list = slices.Insert(slices.Clone(list), i, Buttons(buttons, has)...)
	}
	for _, d := range list {
		if d.Acts {
			d.Options = actionsFor(has)
		}
		if has != nil && slices.ContainsFunc(d.Options, func(o Option) bool { return !met(o.Needs, has) }) {
			d.Options = slices.DeleteFunc(slices.Clone(d.Options), func(o Option) bool { return !met(o.Needs, has) })
		}
		if has != nil && !fits(d, has) {
			continue
		}
		s.at[d.Key] = len(s.defs)
		s.defs = append(s.defs, d)
	}
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	} else if err != nil {
		return s, err
	}
	var kept map[string]any
	if err := json.Unmarshal(b, &kept); err != nil {
		// A broken file is put aside, not lost, and the device starts anyway.
		_ = os.Rename(s.path, s.path+".broken")
		return s, fmt.Errorf("the settings could not be read, so they start afresh: %w", err)
	}
	// Which way up was once counted in degrees.
	if s.def("look.turn") != nil {
		if v, ok := map[any]string{"0": "portrait", "90": "landscape", "180": "portrait-flipped", "270": "landscape-flipped"}[kept["look.turn"]]; ok {
			kept["look.turn"] = v
		}
	}
	Renew(kept)
	for k, v := range kept {
		if Retired(k) {
			continue
		} else if d := s.def(k); d == nil {
			s.is[k] = v // of a newer version, or of hardware that is away: keep it
		} else if v, err := d.clean(v); err == nil {
			s.is[k] = v
		}
	}
	// The light look was a color once.
	if kept["look.color"] == "light" && kept["look.ground"] == nil && s.def("look.ground") != nil {
		s.is["look.ground"] = "light"
	}
	if s.is[held] == true && s.Str("night.by") == "hand" {
		on := true
		s.forced = &on
	}
	s.saved = s.text()
	// These were the same by day and by night once.
	for _, k := range []string{"aurora.speed", "aurora.strength", "stars.speed", "stars.strength"} {
		if d := s.def(k); d != nil && kept["night."+k] == nil && s.def("night."+k) != nil {
			if s.is["night."+k] = d.Default; s.is[k] != nil {
				s.is["night."+k] = s.is[k]
			}
		}
	}
	return s, nil
}

// fits says whether a device has a use for a setting: its own hardware, and that of the setting it depends on.
func fits(d Def, has func(string) bool) bool {
	up, _, _ := strings.Cut(d.When, "=")
	i := slices.IndexFunc(List, func(o Def) bool { return o.Key == up })
	return met(d.Needs, has) && (i < 0 || fits(List[i], has))
}

func met(needs string, has func(string) bool) bool {
	if needs == "" {
		return true
	}
	return slices.ContainsFunc(strings.Split(needs, "|"), func(one string) bool {
		return !slices.ContainsFunc(strings.Split(one, "&"), func(w string) bool { return !has(w) })
	})
}

func (s *Store) def(key string) *Def {
	if i, ok := s.at[key]; ok {
		return &s.defs[i]
	}
	return nil
}

// Defs are the settings this device has.
func (s *Store) Defs() []Def {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.defs)
}

// Offer gives a choice its options, for those only known once the device runs.
func (s *Store) Offer(key string, options []Option) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d := s.def(key); d != nil {
		d.Options = options
	}
}

// Default is what a setting is when nobody changed it.
func (s *Store) Default(key string) any {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d := s.def(key); d != nil {
		return d.Default
	}
	return nil
}

// Begin gives a setting another default, for what only the device itself knows.
func (s *Store) Begin(key string, v any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d := s.def(key); d != nil {
		d.Default = v
	}
}

// near is the stop closest to a number.
func (d *Def) near(n float64) (at int) {
	for i, v := range d.Stops {
		if math.Abs(v-n) < math.Abs(d.Stops[at]-n) {
			at = i
		}
	}
	return at
}

// Along is where on its slider a number stands, from 0 to 1, and At the number that stands there.
func (d Def) Along(v float64) float64 {
	if len(d.Stops) > 1 {
		return float64(d.near(v)) / float64(len(d.Stops)-1)
	}
	return (v - d.Min) / (d.Max - d.Min)
}

func (d Def) At(part float64) float64 {
	part = min(max(part, 0), 1)
	if len(d.Stops) > 1 {
		return d.Stops[int(math.Round(part*float64(len(d.Stops)-1)))]
	}
	return d.Min + part*(d.Max-d.Min)
}

// Say is a number of it in words: "80%", "Never", "1 h 30 min".
func (d Def) Say(v float64) string {
	n := func(v float64) string { return strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64) }
	big := map[string]string{"s": "min", "min": "h"}[d.Unit]
	switch {
	case v == 0 && d.None != "":
		return d.None
	case v >= 60 && big != "":
		if d.Unit == "s" && v >= 3600 {
			return n(v/3600) + " h"
		}
		rest := math.Mod(v, 60)
		if rest == 0 {
			return n(v/60) + " " + big
		}
		return n(math.Floor(v/60)) + " " + big + " " + n(rest) + " " + d.Unit
	case d.Unit == "%":
		return n(v) + "%"
	}
	return strings.TrimSpace(n(v) + " " + d.Unit)
}

// clean makes a value one the setting can hold, or says why it cannot.
func (d *Def) clean(v any) (any, error) {
	switch d.Kind {
	case Switch:
		switch v := v.(type) {
		case bool:
			return v, nil
		case string:
			return v == "true" || v == "on", nil
		}
	case Range, Time:
		n, ok := v.(float64)
		if i, is := v.(int); is {
			n, ok = float64(i), true
		}
		if !ok || math.IsNaN(n) || math.IsInf(n, 0) {
			break
		}
		if d.Kind == Time {
			return math.Mod(math.Mod(math.Round(n), 1440)+1440, 1440), nil
		}
		if len(d.Stops) > 0 {
			return d.Stops[d.near(n)], nil
		}
		if d.Step > 0 {
			n = d.Min + math.Round((n-d.Min)/d.Step)*d.Step
		}
		return min(max(n, d.Min), d.Max), nil
	case Choice:
		if v, ok := v.(string); ok {
			if now, was := d.Was[v]; was {
				v = now
			}
			if len(d.Options) == 0 || d.Sound != "" && d.Sound != Theme && OwnSound(v) { // an own sound may still be on its way
				return v, nil
			}
			for _, o := range d.Options {
				if o.Value == v {
					return v, nil
				}
			}
			return nil, fmt.Errorf("%s has no choice %q", d.Name, v)
		}
	case Color:
		if v, ok := v.(string); ok {
			v = strings.ToLower(strings.TrimSpace(v))
			if _, ok := rgb(v); ok || slices.ContainsFunc(d.Options, func(o Option) bool { return o.Value == v }) {
				return v, nil
			}
			return nil, fmt.Errorf("%s: %q is not a color", d.Name, v)
		}
	case Note:
		if v == "" {
			return v, nil
		}
	case Many:
		if v, ok := v.(string); ok && d.Open {
			var out []string
			for _, p := range strings.Split(v, ",") {
				if p = strings.TrimSpace(p); p != "" && len(p) <= 120 && len(out) < 40 && !slices.Contains(out, p) {
					out = append(out, p)
				}
			}
			return strings.Join(out, ","), nil
		}
		if v, ok := v.(string); ok {
			var out []string
			for _, o := range d.Options {
				if slices.Contains(strings.Split(v, ","), o.Value) {
					out = append(out, o.Value)
				}
			}
			return strings.Join(out, ","), nil
		}
	case Text:
		if v, ok := v.(string); ok {
			if r := []rune(strings.TrimSpace(v)); len(r) <= 200 {
				return string(r), nil
			}
			return nil, fmt.Errorf("%s is too long", d.Name)
		}
	}
	return nil, fmt.Errorf("%s cannot be %v", d.Name, v)
}

// Get is a setting's value, or its default.
func (s *Store) Get(key string) any {
	s.mu.Lock()
	defer s.mu.Unlock()
	if v, ok := s.is[key]; ok {
		return v
	}
	if d := s.def(key); d != nil {
		return d.Default
	}
	return nil
}

// Is is a switch; Num a number; Str a text or a choice.
func (s *Store) Is(key string) bool     { v, _ := s.Get(key).(bool); return v }
func (s *Store) Num(key string) float64 { v, _ := s.Get(key).(float64); return v }
func (s *Store) Str(key string) string  { v, _ := s.Get(key).(string); return v }

// Stride is what sliders go in, in percent; 1 is as fine as each is. 0 has those for lights open up at the low end, and -1
// has them dynamic.
func (s *Store) Stride() float64 {
	if s.Str("touch.step") == "dynamic" {
		return -1
	}
	n, _ := strconv.ParseFloat(s.Str("touch.step"), 64)
	return n
}

// Nudge is one step up or down from a number of percent: by as much as is usual, or to the next of the
// steps somebody chose.
func (s *Store) Nudge(v, usual float64, up bool) float64 {
	step := s.Stride()
	switch {
	case step > 1 && up:
		v = math.Floor(v/step+1.01) * step
	case step > 1:
		v = math.Ceil(v/step-1.01) * step
	case up:
		v += usual
	default:
		v -= usual
	}
	return min(max(v, 0), 100)
}

func rgb(v string) (c [3]uint8, ok bool) {
	if len(v) != 7 || v[0] != '#' {
		return c, false
	}
	n, err := strconv.ParseUint(v[1:], 16, 24)
	return [3]uint8{uint8(n >> 16), uint8(n >> 8), uint8(n)}, err == nil
}

// Color is what a color setting holds; false when it says to be the same as another.
func (s *Store) Color(key string) ([3]uint8, bool) {
	v := s.Str(key)
	s.mu.Lock()
	defer s.mu.Unlock()
	if d := s.def(key); d != nil {
		for _, o := range d.Options {
			if o.Value == v {
				v = o.Color
			}
		}
	}
	return rgb(v)
}

// Night says whether it is night: by the settings, or as somebody said until that changes by itself.
func (s *Store) Night(t time.Time) bool {
	auto := s.night(t)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.forced != nil && *s.forced == auto {
		s.forced = nil
	}
	if s.forced != nil {
		return *s.forced
	}
	return auto
}

// held is kept beside the settings: night mode was turned on by hand, and a restart does not end it.
const held = "night.held"

// Nightfall makes it night now, or day, until the settings would change it anyway.
func (s *Store) Nightfall(on bool) {
	hand := s.Str("night.by") == "hand"
	s.mu.Lock()
	s.forced = &on
	if was := s.is[held] == true; was != (on && hand) {
		if delete(s.is, held); !was {
			s.is[held] = true
		}
		s.later()
	}
	s.mu.Unlock()
	s.tell("night.now")
}

// Dusk is the lux up to which a room is dark, and Dawn those above which it is light again. They are apart,
// so that a room in between does not go back and forth.
func (s *Store) Dusk() float64 { return s.Num("night.dark") }
func (s *Store) Dawn() float64 { d := s.Dusk(); return d + max(d, min(9, 2+4*d)) }

// Gloom is told how light the room is, again and again, and decides whether it is dark: once it has been
// so for as long as the settings say.
func (s *Store) Gloom(lux float64, now time.Time) {
	least, most := s.Dusk(), s.Dawn()
	until := func(key string) time.Duration { return time.Duration(s.Num(key) * float64(time.Second)) }
	long, bright := until("night.dark.for"), until("night.light.for")
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dark {
		long = bright
	}
	lux = math.Round(lux*10) / 10 // as it is shown
	turns := lux <= least && !s.dark || lux > most && s.dark
	if s.since.IsZero() || !turns {
		s.since = now
	}
	if turns && now.Sub(s.since) >= long {
		s.dark, s.since, turns = !s.dark, time.Time{}, false
	}
	s.turns = time.Time{}
	if turns {
		s.turns = s.since.Add(long)
	}
}

// Dim is whether the room counts as dark, and when that is about to change; the zero time when it is not.
func (s *Store) Dim() (dark bool, turns time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dark, s.turns
}

// Sun is told when it rises and sets today, in minutes after midnight.
func (s *Store) Sun(rise, set float64) {
	s.mu.Lock()
	s.rise, s.sets = rise, set
	s.mu.Unlock()
}

func (s *Store) night(t time.Time) bool {
	a, b := s.Num("night.from"), s.Num("night.to")
	s.mu.Lock()
	dark, rise, set := s.dark, s.rise, s.sets
	s.mu.Unlock()
	switch s.Str("night.by") {
	case "always":
		return true
	case "hand":
		return false
	case "dark":
		return dark
	case "sun":
		if a, b = set, rise; a == b { // nobody said yet
			a, b = 20*60, 7*60
		}
	}
	m := float64(t.Hour()*60 + t.Minute())
	if a <= b {
		return m >= a && m < b
	}
	return m >= a || m < b
}

// Set changes a setting, tells whoever watches, and has it kept.
func (s *Store) Set(key string, v any) error {
	s.mu.Lock()
	d := s.def(key)
	if d == nil {
		s.mu.Unlock()
		return fmt.Errorf("there is no setting %q", key)
	}
	v, err := d.clean(v)
	if err != nil {
		s.mu.Unlock()
		return err
	}
	was, ok := s.is[key]
	if !ok {
		was = d.Default
	}
	if was == v {
		s.mu.Unlock()
		return nil
	}
	if s.is[key] = v; key == "night.by" {
		delete(s.is, held)
	}
	s.later()
	s.mu.Unlock()
	s.tell(key)
	return nil
}

// later keeps what changed, once nothing more does. It is called with the lock held.
func (s *Store) later() {
	if s.timer == nil {
		s.timer = time.AfterFunc(s.quiet, func() { _ = s.Save() })
	} else {
		s.timer.Reset(s.quiet)
	}
}

func (s *Store) tell(key string) {
	s.mu.Lock()
	watch := slices.Clone(s.watch)
	s.mu.Unlock()
	for _, f := range watch {
		f(key)
	}
}

// SetAll changes many at once, and says what went wrong with which.
func (s *Store) SetAll(all map[string]any) map[string]string {
	bad := map[string]string{}
	for _, d := range s.Defs() { // in the list's order
		if v, ok := all[d.Key]; ok {
			if err := s.Set(d.Key, v); err != nil {
				bad[d.Key] = err.Error()
			}
		}
	}
	for k := range all {
		if s.def(k) == nil && !Retired(k) {
			bad[k] = "this device has no such setting"
		}
	}
	return bad
}

// Memory is settings that are kept nowhere, with these values: to see what they would look like.
func Memory(all map[string]any) *Store {
	s := &Store{at: map[string]int{}, is: map[string]any{}, quiet: 1000 * time.Hour, defs: slices.Clone(List)}
	for i, d := range s.defs {
		s.at[d.Key] = i
		if v, err := d.clean(all[d.Key]); err == nil && all[d.Key] != nil {
			s.is[d.Key] = v
		}
	}
	return s
}

// Watch calls f whenever a setting changed.
func (s *Store) Watch(f func(key string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.watch = append(s.watch, f)
}

// Shown says whether a setting makes sense as the others are.
func (s *Store) Shown(d Def) bool {
	if d.When == "" {
		return true
	}
	key, want, _ := strings.Cut(d.When, "=")
	if up := s.def(key); up != nil && !s.Shown(*up) {
		return false
	}
	is := fmt.Sprint(s.Get(key))
	return want == "*" && is != "" || slices.Contains(strings.Split(want, "|"), is)
}

func (s *Store) text() string {
	b, _ := json.MarshalIndent(s.is, "", " ")
	return string(b)
}

// Save writes the settings, when they are not what was written last.
func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.text()
	if now == s.saved {
		return nil
	}
	if err := Write(s.path, []byte(now)); err != nil {
		slog.Error("The settings could not be kept", "err", err)
		return err
	}
	s.saved = now
	s.Writes++
	return nil
}

// Write replaces a file whole: after a power cut there is the old one or the new one.
func Write(path string, b []byte) error {
	f, err := os.OpenFile(path+".new", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	err = errors.Join(err, f.Sync(), f.Close())
	if err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

// Dir is where the settings are kept.
func (s *Store) Dir() string { return filepath.Dir(s.path) }
