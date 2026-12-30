package pages

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bruhautomation/openigor/internal/surface"
)

// What a chart, a forecast and a calendar on a screen are drawn from. Home Assistant has all of it. It is
// asked while somebody has the pages open, at most every five minutes, and made small here.

const (
	freshFor    = 5 * time.Minute
	day         = 1440 // minutes
	each        = 15   // minutes from one point of a line to the next
	mostHours   = 25
	mostDays    = 6
	mostEvents  = 40
	mostKeptOf  = 24 // charts, however many panels there are
	againInCase = time.Minute
)

// spec is what one of them is of.
type spec struct {
	Rows      map[string][]string `json:"rows,omitempty"`    // a line's name, and the things in it
	Weather   []string            `json:"weather,omitempty"` // the one for the hours, the one for the days
	Now       bool                `json:"now,omitempty"`     // how the weather is as well
	Calendars []string            `json:"calendars,omitempty"`
	Days      int                 `json:"days,omitempty"`
}

func (s *spec) key() string { b, _ := json.Marshal(s); return string(b) }

type charts struct {
	l       *Live
	now     func() time.Time
	changed func()

	mu   sync.Mutex
	have map[string]*chart
}

type chart struct {
	is     *surface.Chart // nil until it is there
	asking bool
	next   time.Time
}

func (c *charts) of(s *spec) *surface.Chart {
	c.mu.Lock()
	defer c.mu.Unlock()
	if h := c.have[s.key()]; h != nil {
		return h.is
	}
	return nil
}

// refresh asks for what is not fresh. What it hears it says by changed.
func (c *charts) refresh(ctx context.Context, all map[string]*spec) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, s := range all {
		k := s.key()
		h := c.have[k]
		if h == nil {
			h = &chart{}
			c.have[k] = h
			for len(c.have) > mostKeptOf {
				old := slices.MinFunc(slices.Collect(maps.Keys(c.have)), func(a, b string) int {
					late := func(k string) int64 {
						if c.have[k] == h || c.have[k].asking {
							return math.MaxInt64
						}
						return c.have[k].next.Unix()
					}
					return cmp.Compare(late(a), late(b))
				})
				if c.have[old] == h || c.have[old].asking {
					break
				}
				delete(c.have, old)
			}
		}
		if h.asking || c.now().Before(h.next) {
			continue
		}
		h.asking = true
		go func() {
			is, err := c.make(ctx, s)
			c.mu.Lock()
			h.asking, h.next = false, c.now().Add(freshFor)
			if err != nil {
				slog.Warn("No chart", "why", err)
				h.next = c.now().Add(againInCase)
			}
			if is != nil && (err == nil || h.is == nil) {
				h.is = is
			}
			c.mu.Unlock()
			c.changed()
		}()
	}
}

// make asks for one. With an error it answers what there is all the same.
func (c *charts) make(ctx context.Context, s *spec) (*surface.Chart, error) {
	_, _, loc, half, _ := c.l.glance()
	now := c.now().In(loc)
	out := &surface.Chart{End: now.Hour()*60 + now.Minute(), Half: half, Rows: map[string]surface.Trace{}}
	if len(s.Rows) > 0 {
		if err := c.lines(ctx, s, now, out); err != nil {
			return out, err
		}
	}
	if len(s.Weather) == 2 {
		hourly, err := c.forecast(ctx, s.Weather[0], "hourly")
		daily, wrong := c.forecast(ctx, s.Weather[1], "daily")
		weather(out, hourly, daily, now)
		if s.Now {
			out.Now = outside(c.l.thing(s.Weather[0]), now, out)
		} else if err == nil || wrong == nil {
			return out, nil // half of it is something to draw
		}
		return out, cmp.Or(err, wrong)
	}
	if len(s.Calendars) > 0 {
		var err error
		if out.Events, err = c.events(ctx, s, now); err != nil {
			return nil, err // not a day with nothing planned
		}
		return out, nil
	}
	return out, nil
}

// ------------------------------------------------------------ the last day

type point struct {
	at   float64 // minutes from the start
	v    float64
	some bool
}

func small(v any) (float64, bool) {
	f, ok := num(v)
	if s, is := v.(string); is {
		var err error
		f, err = strconv.ParseFloat(strings.TrimSpace(s), 64)
		ok = err == nil
	}
	return f, ok && math.Abs(f) < 1000
}

// curve is what a thing was every quarter of an hour. Each point is the average of the hour around it, so
// that a sensor which counts in whole degrees is no staircase.
func curve(rows []point) []float64 {
	i := slices.IndexFunc(rows, func(p point) bool { return p.some })
	if i < 0 {
		return nil
	}
	at, next, sums, last := rows[i].v, 0, make([]float64, 1, day+2), 0.
	for minute := range day + 1 {
		for ; next < len(rows) && rows[next].at <= float64(minute); next++ {
			if rows[next].some {
				at = rows[next].v
			}
		}
		last = at
		sums = append(sums, sums[minute]+at)
	}
	var out []float64
	for minute := 0; minute <= day; minute += each {
		low, high := max(minute-2*each, 0), min(minute+2*each, day)
		out = append(out, rounded((sums[high+1]-sums[low])/float64(high-low+1), 1))
	}
	out[len(out)-1] = rounded(last, 1)
	return out
}

// spans is from when to when it ran.
func spans(rows []point) [][2]float64 {
	out, began := [][2]float64{}, -1.
	add := func(to float64) {
		if s := [2]float64{rounded(began, 1), rounded(to, 1)}; s[1]-s[0] >= .5 {
			out = append(out, s)
		}
		began = -1
	}
	for _, p := range rows {
		if p.some && began < 0 {
			began = p.at
		} else if !p.some && began >= 0 {
			add(p.at)
		}
	}
	if began >= 0 {
		add(day)
	}
	return out[max(0, len(out)-80):]
}

func steps(rows []point) (out [][2]float64) {
	for _, p := range rows {
		if p.some && (len(out) == 0 || out[len(out)-1][1] != p.v) {
			out = append(out, [2]float64{rounded(p.at, 1), p.v})
		}
	}
	return out[max(0, len(out)-60):]
}

// target is what a thermostat is set to: where it keeps between two, the one it works towards.
func target(s string, a map[string]any) (float64, bool) {
	switch {
	case s == "off":
		return 0, false
	case a["temperature"] != nil:
		return small(a["temperature"])
	case a["hvac_action"] == "cooling":
		return small(a["target_temp_high"])
	}
	return small(a["target_temp_low"])
}

func (c *charts) lines(ctx context.Context, s *spec, now time.Time, out *surface.Chart) error {
	type was struct {
		S  string         `json:"s"`
		A  map[string]any `json:"a"`
		LU float64        `json:"lu"`
		LC float64        `json:"lc"`
	}
	start, past := now.Add(-day*time.Minute), map[string][]was{}
	for _, full := range []bool{true, false} { // a thermostat's temperatures are in its attributes; a sensor's would be for nothing
		var ids []string
		for _, of := range s.Rows {
			for _, id := range of {
				if (domain(id) == "climate") == full && !slices.Contains(ids, id) {
					ids = append(ids, id)
				}
			}
		}
		if len(ids) == 0 {
			continue
		}
		slices.Sort(ids)
		b, err := c.l.ask(ctx, "history/history_during_period", map[string]any{"start_time": start.UTC().Format(time.RFC3339Nano),
			"end_time": now.UTC().Format(time.RFC3339Nano), "entity_ids": ids, "include_start_time_state": true,
			"significant_changes_only": false, "minimal_response": !full, "no_attributes": !full})
		if err == nil {
			var some map[string][]was
			err = json.Unmarshal(b, &some)
			maps.Copy(past, some)
		}
		if err != nil {
			return err
		}
	}
	for key, of := range s.Rows {
		t := surface.Trace{H: [][]float64{}}
		for _, id := range of {
			heats := domain(id) == "climate"
			var h, set, run []point
			for _, w := range past[id] {
				if w.LU == 0 {
					w.LU = w.LC
				}
				at := max((w.LU-float64(start.UnixNano())/1e9)/60, 0)
				if !heats {
					v, ok := small(w.S)
					h = append(h, point{at, v, ok})
					continue
				}
				v, ok := small(w.A["current_temperature"])
				h = append(h, point{at, v, ok})
				v, ok = target(w.S, w.A)
				set = append(set, point{at, v, ok})
				run = append(run, point{at, 1, slices.Contains([]string{"heating", "preheating", "cooling"}, text(w.A["hvac_action"]))})
			}
			t.H = append(t.H, curve(h))
			if heats {
				t.Set, t.Run = steps(set), spans(run)
			}
		}
		out.Rows[key] = t
	}
	return nil
}

// ------------------------------------------------------------- the weather

type outlook struct {
	When string `json:"datetime"`
	Sky  string `json:"condition"`
	T    any    `json:"temperature"`
	Low  any    `json:"templow"`
	Rain any    `json:"precipitation_probability"`
}

func (c *charts) forecast(ctx context.Context, id, kind string) ([]outlook, error) {
	var is map[string]struct {
		Forecast []outlook `json:"forecast"`
	}
	err := c.l.said(ctx, "weather.get_forecasts", map[string]any{"type": kind}, &is, id)
	return is[id].Forecast, err
}

// moment reads a time as Home Assistant writes them. One without a zone is UTC in a forecast, and in a
// calendar it is a whole day.
func moment(s string, bare *time.Location) (at time.Time, whole, ok bool) {
	for _, f := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05"} {
		if t, err := time.ParseInLocation(f, s, bare); err == nil {
			return t, false, true
		}
	}
	t, err := time.ParseInLocation("2006-01-02", s, bare)
	return t, true, err == nil
}

func atNight(sky string, at time.Time) string {
	if sky == "partlycloudy" && (at.Hour() < 6 || at.Hour() >= 19) {
		return "partly-night"
	}
	return sky
}

func date(t time.Time) int { return t.Year()*1000 + t.YearDay() }

func weather(out *surface.Chart, hourly, daily []outlook, now time.Time) {
	out.Hours, out.Days = []surface.Hour{}, []surface.Day{}
	for _, h := range hourly {
		at, _, ok := moment(h.When, time.UTC)
		t, some := small(h.T)
		if at = at.In(now.Location()); !ok || !some || !at.After(now.Add(-time.Hour)) || len(out.Hours) == mostHours {
			continue
		}
		if len(out.Hours) == 0 {
			out.Hour = at.Hour()
		}
		rain, _ := small(h.Rain)
		out.Hours = append(out.Hours, surface.Hour{T: t, Icon: atNight(h.Sky, at), Rain: min(max(rain, 0), 100)})
	}
	for _, d := range daily {
		at, _, ok := moment(d.When, time.UTC)
		high, some := small(d.T)
		if at = at.In(now.Location()); !ok || !some || date(at) < date(now) || len(out.Days) == mostDays {
			continue
		}
		low, some := small(d.Low)
		if !some {
			low = high
		}
		name := at.Format("Mon")
		if date(at) == date(now) {
			name = "Today"
		}
		out.Days = append(out.Days, surface.Day{Name: name, High: high, Low: low, Icon: d.Sky})
	}
}

var skies = map[string]string{"sunny": "Sunny", "clear-night": "Clear", "partlycloudy": "Partly cloudy", "cloudy": "Cloudy", "fog": "Fog",
	"rainy": "Rain", "pouring": "Heavy rain", "snowy": "Snow", "snowy-rainy": "Sleet", "hail": "Hail", "lightning": "Lightning",
	"lightning-rainy": "Thunderstorms", "windy": "Windy", "windy-variant": "Windy", "exceptional": "Take care"}

// outside is how it is outside, or how it will be this hour where nobody says.
func outside(r *row, now time.Time, is *surface.Chart) *surface.Sky {
	if r.away() {
		return nil
	}
	out := &surface.Sky{Icon: atNight(r.s, now), Says: skies[r.s]}
	if out.Says == "" {
		out.Says = capital(r.s)
	}
	t, ok := small(r.a["temperature"])
	if !ok && len(is.Hours) > 0 {
		t, ok = is.Hours[0].T, true
	}
	if out.T = t; !ok {
		return nil
	}
	return out
}

// ----------------------------------------------------------- the calendars

func (c *charts) events(ctx context.Context, s *spec, now time.Time) ([]surface.Event, error) {
	var is map[string]struct {
		Events []struct {
			Start   string `json:"start"`
			End     string `json:"end"`
			Summary string `json:"summary"`
		} `json:"events"`
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	until := today.AddDate(0, 0, s.Days)
	// A calendar that Home Assistant does not have now would have it refuse the others too.
	there := slices.DeleteFunc(slices.Clone(s.Calendars), func(id string) bool { return c.l.thing(id).away() })
	if len(there) == 0 {
		return nil, errors.New("None of the calendars is there.")
	}
	if err := c.l.said(ctx, "calendar.get_events", map[string]any{"start_date_time": now.Format("2006-01-02 15:04:05"),
		"end_date_time": until.Format("2006-01-02 15:04:05")}, &is, there...); err != nil {
		return nil, err
	}
	_, _, _, half, _ := c.l.glance()
	type one struct {
		at    time.Time
		whole bool
		surface.Event
	}
	var all []one
	for i, id := range s.Calendars {
		for _, e := range is[id].Events {
			at, whole, ok := moment(e.Start, now.Location())
			end, _, ended := moment(e.End, now.Location())
			at, end = at.In(now.Location()), end.In(now.Location())
			if !ok || ended && !end.After(now) || !at.Before(until) {
				continue
			}
			o := one{at, whole, surface.Event{Of: i + 1, Name: first(strings.Join(strings.Fields(e.Summary), " "), 100), Time: "All day"}}
			if o.Name == "" {
				o.Name = "Busy"
			}
			if o.Now = !at.After(now); !whole {
				o.Time = clock(at, half) + map[bool]string{true: " " + ampm(at, half), false: ""}[half]
			}
			if at.Before(today) { // it began before today, and is on
				if at, o.at = today, today; !whole {
					o.Time = "Until " + strings.TrimSpace(clock(end, half)+" "+ampm(end, half))
					if date(end) != date(now) {
						o.Time = "All day"
					}
				}
			}
			switch date(at) {
			case date(today):
				o.Day = "Today"
			case date(today.AddDate(0, 0, 1)):
				o.Day = "Tomorrow"
			default:
				o.Day = at.Format("Monday, Jan 2")
				if !half {
					o.Day = at.Format("Monday 2 Jan")
				}
			}
			all = append(all, o)
		}
	}
	slices.SortStableFunc(all, func(a, b one) int {
		if d := date(a.at) - date(b.at); d != 0 {
			return d
		}
		if a.whole != b.whole {
			return map[bool]int{true: -1, false: 1}[a.whole]
		}
		return a.at.Compare(b.at)
	})
	out := []surface.Event{}
	for _, o := range all[:min(len(all), mostEvents)] {
		out = append(out, o.Event)
	}
	return out, nil
}

// --------------------------------------------------------------- the clock

func clock(t time.Time, half bool) string {
	if half {
		return t.Format("3:04")
	}
	return t.Format("15:04")
}

func ampm(t time.Time, half bool) string {
	if half {
		return t.Format("PM")
	}
	return ""
}

func today(t time.Time, half bool) string {
	if half {
		return t.Format("Monday, January 2")
	}
	return t.Format("Monday 2 January")
}
