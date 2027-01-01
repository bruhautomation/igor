package ha

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
)

// Calendar is one of Home Assistant's.
type Calendar struct {
	ID, Name string
	Color    string // "#rrggbb"
}

// Event is one entry of a calendar. A whole day begins at midnight and ends at the midnight after it.
type Event struct {
	Name, Where string
	Color       string // its calendar's
	Start, End  time.Time
	Whole       bool // all day
}

// Agenda is what the chosen calendars hold from one moment to another, in order.
type Agenda struct {
	Events   []Event
	From, To time.Time
	No       int64 // another one for each that is different
}

// Asker asks Home Assistant one thing.
type Asker func(ctx context.Context, cmd map[string]any) (json.RawMessage, error)

// hues are what calendars are colored with that have no color in Home Assistant, by their place among all.
var hues = []string{"#5b8def", "#f2b84b", "#ff7a66", "#4fc4ae", "#ab7bf5", "#ff8ab7", "#b98a63", "#8fbcf5", "#3fb56f", "#7a86d8"}

// named are the colors Home Assistant has names for.
var named = map[string]string{"red": "#f44336", "pink": "#e91e63", "purple": "#926bc7", "deep-purple": "#7e57c2", "indigo": "#5c6bc0", "blue": "#2196f3", "light-blue": "#03a9f4",
	"cyan": "#00bcd4", "teal": "#009688", "green": "#4caf50", "light-green": "#8bc34a", "lime": "#cddc39", "yellow": "#ffeb3b", "amber": "#ffc107", "orange": "#ff9800",
	"deep-orange": "#ff6f22", "brown": "#8d6e63", "light-grey": "#bdbdbd", "grey": "#9e9e9e", "dark-grey": "#757575", "blue-grey": "#78909c", "black": "#5f6664", "white": "#ffffff"}

// Tint gives every calendar its color: the one it has in Home Assistant, or one by its place among all of them,
// so that a calendar looks the same on every device.
func Tint(ctx context.Context, all []Calendar, ask Asker) {
	slices.SortFunc(all, func(a, b Calendar) int { return strings.Compare(a.ID, b.ID) })
	ids := make([]string, len(all))
	for i := range all {
		ids[i], all[i].Color = all[i].ID, hues[i%len(hues)]
	}
	var has map[string]*struct {
		Options struct {
			Calendar struct {
				Color string `json:"color"`
			} `json:"calendar"`
		} `json:"options"`
	}
	if b, err := ask(ctx, map[string]any{"type": "config/entity_registry/get_entries", "entity_ids": ids}); err == nil {
		_ = json.Unmarshal(b, &has)
	}
	for i := range all {
		if e := has[all[i].ID]; e != nil {
			c := strings.ToLower(e.Options.Calendar.Color)
			if c = cmp.Or(named[c], c); len(c) == 7 && c[0] == '#' {
				if _, err := strconv.ParseUint(c[1:], 16, 24); err == nil {
					all[i].Color = c
				}
			}
		}
	}
}

// plain leaves out what the screens have no letters for, such as pictures.
func plain(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.So, r) || unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Sk, r) && r > 0x2000 || r >= 0xfe00 && r <= 0xfe0f || r >= 0x1f000 || r == 0x20e3 {
			return ' '
		}
		return r
	}, s)
	r := []rune(strings.Join(strings.Fields(s), " "))
	return string(r[:min(len(r), 120)])
}

var made atomic.Int64

// moment reads a time as Home Assistant writes them; one with nothing but the date is a whole day.
func moment(s string, z *time.Location) (at time.Time, whole, ok bool) {
	for _, f := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05"} {
		if t, err := time.ParseInLocation(f, s, z); err == nil {
			return t.In(z), false, true
		}
	}
	t, err := time.ParseInLocation("2006-01-02", s, z)
	return t, true, err == nil
}

// Events asks for what the calendars hold. One that does not answer leaves the others be; it is an error when
// none does.
func Events(ctx context.Context, of []Calendar, from, to time.Time, ask Asker) (*Agenda, error) {
	out, good := &Agenda{From: from, To: to, No: made.Add(1)}, 0
	var bad error
	for _, c := range of {
		b, err := ask(ctx, map[string]any{"type": "call_service", "domain": "calendar", "service": "get_events", "return_response": true, "target": map[string]any{"entity_id": c.ID},
			"service_data": map[string]any{"start_date_time": from.Format(time.RFC3339), "end_date_time": to.Format(time.RFC3339)}})
		var is struct {
			Response map[string]struct {
				Events []struct {
					Start, End, Summary, Location, Status string
				} `json:"events"`
			} `json:"response"`
		}
		if err == nil {
			err = json.Unmarshal(b, &is)
		}
		if err != nil {
			bad = fmt.Errorf("%s: %w", c.ID, err)
			continue
		}
		good++
		for _, e := range is.Response[c.ID].Events {
			o := Event{Name: cmp.Or(plain(e.Summary), "Busy"), Color: c.Color}
			o.Where, _, _ = strings.Cut(e.Location, "\n")
			o.Where = plain(o.Where)
			var ok bool
			if o.Start, o.Whole, ok = moment(e.Start, from.Location()); !ok || strings.EqualFold(e.Status, "cancelled") || len(out.Events) >= 4000 {
				continue
			}
			if o.End, _, ok = moment(e.End, from.Location()); !ok || o.End.Before(o.Start) {
				o.End = o.Start
			}
			if o.Whole && !o.End.After(o.Start) {
				o.End = o.Start.AddDate(0, 0, 1)
			}
			out.Events = append(out.Events, o)
		}
	}
	if good == 0 && len(of) > 0 {
		return nil, bad
	}
	slices.SortStableFunc(out.Events, func(a, b Event) int {
		if a.Whole != b.Whole && a.Start.YearDay() == b.Start.YearDay() && a.Start.Year() == b.Start.Year() {
			return map[bool]int{true: -1, false: 1}[a.Whole]
		}
		return a.Start.Compare(b.Start)
	})
	return out, nil
}

// Span is what a screen can show of a calendar, as it is now: this month from its first week on, and three more.
func Span(now time.Time) (from, to time.Time) {
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	return first.AddDate(0, 0, -7), first.AddDate(0, 4, 7)
}

// Calendars are those Home Assistant has, with their colors.
func (c *Client) Calendars(ctx context.Context) ([]Calendar, error) {
	acc, token, err := c.bearer()
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, acc.URL+"/api/calendars", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the calendars could not be listed: %s", resp.Status)
	}
	var is []struct {
		ID   string `json:"entity_id"`
		Name string `json:"name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&is); err != nil {
		return nil, err
	}
	var out []Calendar
	for _, k := range is {
		out = append(out, Calendar{ID: k.ID, Name: cmp.Or(k.Name, k.ID)})
	}
	Tint(ctx, out, c.ask)
	return out, nil
}

func (c *Client) ask(ctx context.Context, cmd map[string]any) (json.RawMessage, error) {
	return c.Call(ctx, cmd, nil)
}

// every is how often calendars are asked for by themselves: Home Assistant tells when an event begins or
// ends, but not when one far ahead is new.
const every = 5 * time.Minute

// Follow tells what the chosen calendars hold, again whenever it may have changed, until ctx is done.
// known is told all there are.
func (c *Client) Follow(ctx context.Context, ids []string, zone func() *time.Location, known func([]Calendar), tell func(*Agenda)) {
	news := make(chan struct{}, 1)
	if len(ids) > 0 {
		_, err := c.Call(ctx, map[string]any{"type": "subscribe_entities", "entity_ids": ids}, func(json.RawMessage) {
			select {
			case news <- struct{}{}:
			default:
			}
		})
		if err != nil {
			slog.Info("The calendars do not say when they change", "why", err)
		}
	}
	var of []Calendar
	var was *Agenda
	for n := 0; ctx.Err() == nil; n++ {
		wait := every
		err := errors.New("none of the calendars is there")
		if len(of) < len(ids) || n%12 == 0 { // now and then there is a new one, or another color
			var all []Calendar
			if all, err = c.Calendars(ctx); err == nil {
				known(all)
				of = slices.DeleteFunc(slices.Clone(all), func(k Calendar) bool { return !slices.Contains(ids, k.ID) })
			}
		}
		if len(ids) == 0 {
			return
		}
		if len(of) > 0 {
			from, to := Span(time.Now().In(zone()))
			var a *Agenda
			if a, err = Events(ctx, of, from, to, c.ask); err == nil && ctx.Err() == nil {
				if was == nil || !was.From.Equal(a.From) || !slices.Equal(was.Events, a.Events) {
					tell(a)
				}
				was = a
			}
		}
		if err != nil {
			slog.Info("No calendar", "why", err)
			wait = time.Minute
		}
		select {
		case <-ctx.Done():
		case <-news:
			select { // several of them often change at once
			case <-ctx.Done():
			case <-time.After(2 * time.Second):
			}
			select {
			case <-news:
			default:
			}
		case <-time.After(wait):
		}
	}
}
