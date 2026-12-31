package ui

import (
	"cmp"
	"fmt"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bruhautomation/openigor/internal/ha"
	"github.com/bruhautomation/openigor/internal/paint"
)

// planner is what somebody looks at on the calendar page. Left alone, it goes back to today.
type planner struct {
	view  string    // month, week or next; "" is the one that was chosen in the settings
	day   time.Time // the first day of the list, and the one that is marked; none is today
	month int       // how many months ahead
	week  int
	past  []time.Time // the lists before this one, to go back to
}

func midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func sameDay(a, b time.Time) bool { return a.YearDay() == b.YearDay() && a.Year() == b.Year() }

// tint is a calendar's color, so that it can be told from the others on this ground.
func (s *Shell) tint(color string, k look) paint.Ink {
	n, err := strconv.ParseUint(strings.TrimPrefix(color, "#"), 16, 24)
	if err != nil {
		return k.accent
	}
	c := ink(uint32(n))
	if s.night && s.Set.Is("night.red") {
		return paint.Mix(k.accent, c, .22)
	}
	is := func(c paint.Ink) float64 { return bright([3]uint8{c.R, c.G, c.B}) }
	for i := 0; i < 30 && k.light && is(c) > .42; i++ {
		c = paint.Mix(c, ink(0), .06)
	}
	for i := 0; i < 30 && !k.light && is(c) < .13; i++ {
		c = paint.Mix(c, ink(0xffffff), .06)
	}
	return c
}

// on is what a day holds, whole days first.
func (s *Shell) on(day time.Time) (out []ha.Event) {
	if s.Agenda == nil {
		return nil
	}
	next := day.AddDate(0, 0, 1)
	for _, e := range s.Agenda.Events {
		if a, b := e.Start.In(s.Zone), e.End.In(s.Zone); a.Before(next) && (b.After(day) || !a.Before(day)) {
			out = append(out, e)
		}
	}
	slices.SortStableFunc(out, func(a, b ha.Event) int {
		if w := s.whole(a, day); w != s.whole(b, day) {
			return map[bool]int{true: -1, false: 1}[w]
		}
		return a.Start.Compare(b.Start)
	})
	return out
}

// whole says whether an event takes all of a day.
func (s *Shell) whole(e ha.Event, day time.Time) bool {
	return e.Whole || !e.Start.In(s.Zone).After(day) && !e.End.In(s.Zone).Before(day.AddDate(0, 0, 1))
}

func (s *Shell) over(e ha.Event) bool { return !e.End.After(s.now) && e.Start.Before(s.now) }

// hour is a time of day as short as it can be said.
func (s *Shell) hour(t time.Time) string {
	t = t.In(s.Zone)
	if s.Set.Is("clock.24") {
		return t.Format("15:04")
	}
	if t.Minute() == 0 {
		return t.Format("3 PM")
	}
	return t.Format("3:04 PM")
}

// when is an event's time on one of its days.
func (s *Shell) when(e ha.Event, day time.Time) string {
	a, b, next := e.Start.In(s.Zone), e.End.In(s.Zone), day.AddDate(0, 0, 1)
	switch {
	case s.whole(e, day):
		if last := b.Add(-time.Second); last.After(next) {
			if sameDay(last, next) {
				return "Until tomorrow"
			}
			if last.Sub(day) < 6*24*time.Hour {
				return "Until " + last.Format("Monday")
			}
			return "Until " + last.Format("January 2")
		}
		return "All day"
	case a.Before(day):
		return "Until " + s.hour(b)
	case b.After(next):
		return "From " + s.hour(a)
	case !b.After(a):
		return s.hour(a)
	}
	from, to := s.hour(a), s.hour(b)
	if x, y := from[len(from)-2:], to[len(to)-2:]; x == y && (x == "AM" || x == "PM") {
		from = from[:len(from)-3]
	}
	return from + " – " + to
}

func (s *Shell) dayTitle(d time.Time) string {
	switch today := midnight(s.time()); {
	case sameDay(d, today):
		return "Today"
	case sameDay(d, today.AddDate(0, 0, 1)):
		return "Tomorrow"
	}
	return d.Format("Monday")
}

// next are the events to tell of now, today's and tomorrow's: what has a time goes before what takes all
// day, when there is no room for both.
func (s *Shell) next(most int) (out []ha.Event) {
	if s.Agenda == nil || most < 1 {
		return nil
	}
	today := midnight(s.time())
	end := today.AddDate(0, 0, 2)
	var timed, days []ha.Event
	for _, e := range s.Agenda.Events {
		switch {
		case s.over(e) || !e.Start.In(s.Zone).Before(end):
		case s.whole(e, today) || e.Whole:
			days = append(days, e)
		default:
			timed = append(timed, e)
		}
	}
	keep := len(timed)
	if keep >= most {
		if keep = most; len(days) > 0 && most > 1 && !days[0].Start.In(s.Zone).After(today) {
			keep--
		}
	}
	out = append(out, days[:min(len(days), most-keep)]...)
	out = append(out, timed[:keep]...)
	slices.SortStableFunc(out, func(a, b ha.Event) int { // by day, and whole days first in each
		x, y := midnight(a.Start.In(s.Zone)), midnight(b.Start.In(s.Zone))
		if x.Before(today) {
			x = today
		}
		if y.Before(today) {
			y = today
		}
		if a.Whole != b.Whole && x.Equal(y) {
			return map[bool]int{true: -1, false: 1}[a.Whole]
		}
		return cmp.Or(x.Compare(y), a.Start.Compare(b.Start))
	})
	return out
}

// soon says when an event is, for a line of its own.
func (s *Shell) soon(e ha.Event) string {
	today := midnight(s.time())
	if a := e.Start.In(s.Zone); a.Before(today.AddDate(0, 0, 1)) {
		if !e.Whole && e.Start.Before(s.now) && e.End.After(s.now) {
			return "Now, " + strings.ToLower(s.when(ha.Event{Start: today.Add(-1), End: e.End}, today)[:1]) + s.when(ha.Event{Start: today.Add(-1), End: e.End}, today)[1:]
		}
		if w := s.when(e, today); w == "All day" {
			return "Today"
		} else {
			return w
		}
	}
	day := midnight(e.Start.In(s.Zone))
	if w := s.when(e, day); w != "All day" && !e.Whole {
		return "Tomorrow, " + w
	}
	return "Tomorrow"
}

// agendaKey changes when anything of the calendars may look different.
func (s *Shell) agendaKey() string {
	if s.Agenda == nil {
		return "none"
	}
	return fmt.Sprint(s.Agenda.No, s.time().Format("0102 1504"), s.Set.Is("clock.24"), s.lookName, s.night)
}

// row_ is a line of a list of days: a day's name, or one of its events.
type row_ struct {
	day  time.Time
	e    *ha.Event
	more int // so many did not fit
}

// rows are the days from one on, for as many lines as there are. every has days without an event in it
// too. It answers the first day that is not there.
func (s *Shell) rows(from time.Time, room, headH, rowH float32, every bool) (out []row_, then time.Time) {
	day, last := from, midnight(s.time())
	if s.Agenda != nil {
		last = s.Agenda.To.In(s.Zone)
	}
	for ; day.Before(last); day = day.AddDate(0, 0, 1) {
		var l []ha.Event
		for _, e := range s.on(day) {
			if !s.over(e) || !sameDay(day, s.time()) || every {
				l = append(l, e)
			}
		}
		if len(l) == 0 && !day.Equal(from) {
			continue
		}
		need := headH + rowH*float32(max(len(l), 1))
		if room < need {
			if n := int((room - headH) / rowH); len(out) == 0 && n > 1 { // a day so full that it alone is too much
				out = append(out, row_{day: day})
				for i := range l[:n-1] {
					out = append(out, row_{day: day, e: &l[i]})
				}
				return append(out, row_{day: day, more: len(l) - n + 1}), day.AddDate(0, 0, 1)
			}
			return out, day
		}
		room -= need
		out = append(out, row_{day: day})
		for i := range l {
			out = append(out, row_{day: day, e: &l[i]})
		}
		if len(l) == 0 {
			out = append(out, row_{day: day, more: -1})
		}
	}
	return out, time.Time{}
}

// listing draws such rows from the top of a box down.
func (s *Shell) listing(c *paint.Canvas, l []row_, x, y, w, headH, rowH, size float32, k look) {
	for _, r := range l {
		switch {
		case r.e != nil:
			e, col := *r.e, s.tint(r.e.Color, k)
			text, dim := k.text, k.dim
			if s.over(e) {
				text, dim, col = text.At(.5), dim.At(.6), col.At(.45)
			}
			c.Round(x, y+rowH*.12, size*.2, rowH*.70, size*.1, col)
			line := s.when(e, r.day)
			if e.Where != "" {
				line += "  ·  " + e.Where
			}
			c.Text(bold, size, paint.Fit(bold, size, e.Name, w-size*.8), x+size*.75, y+rowH*.29, 0, text)
			c.Text(plain, size*.82, paint.Fit(plain, size*.82, line, w-size*.8), x+size*.75, y+rowH*.67, 0, dim)
			y += rowH
		case r.more < 0:
			c.Text(plain, size*.92, "Nothing planned", x, y+rowH*.36, 0, k.dim)
			y += rowH
		case r.more > 0:
			c.Text(plain, size*.92, fmt.Sprintf("and %d more", r.more), x+size*.75, y+rowH*.36, 0, k.dim)
			y += rowH
		default:
			col := k.text
			if sameDay(r.day, s.time()) {
				col = k.accent
			}
			tw := c.Text(bold, size*1.02, s.dayTitle(r.day), x, y+headH*.5, 0, col)
			c.Text(plain, size*.92, r.day.Format("January 2"), x+tw+size*.55, y+headH*.5, 0, k.dim)
			y += headH
		}
	}
}

func (s *Shell) drawCalendar() []image.Rectangle {
	k, u, w, h := s.look, s.u, float32(s.w), float32(s.h)
	p := &s.plan
	today := midnight(s.time())
	view := cmp.Or(p.view, s.Set.Str("calendar.view"))
	pick := p.day
	if pick.IsZero() || pick.Before(today) && view == "next" {
		pick = today
	}
	pad := 40 * u
	headH := 104 * u
	if !s.wide() { // the views have a line of their own
		headH = 172 * u
	}
	foot := h - 48*u // the dots are below
	var parts []part
	add := func(id string, r image.Rectangle, key string, tap func(), draw func(c *paint.Canvas)) {
		parts = append(parts, part{id: id, r: r, key: key + s.lit(id), tap: tap, draw: draw})
	}
	var back []func(c *paint.Canvas)
	title, away := "", p.month != 0 || p.week != 0 || len(p.past) > 0 || !p.day.IsZero() && !sameDay(p.day, today)
	var before, after func() // the arrows; nil when there is no more that way

	starts := time.Sunday
	if s.Set.Str("calendar.starts") == "monday" {
		starts = time.Monday
	}
	weekOf := func(t time.Time) time.Time { return t.AddDate(0, 0, -int(t.Weekday()-starts+7)%7) }
	last := today.AddDate(0, 3, 0)
	if s.Agenda != nil {
		last = s.Agenda.To.In(s.Zone)
	}

	switch view {
	case "week":
		first := weekOf(today).AddDate(0, 0, 7*p.week)
		end := first.AddDate(0, 0, 6)
		if s.Agenda == nil {
			foot -= 80 * u
			parts = append(parts, s.missing(pad, foot+6*u, w-2*pad, 70*u))
		}
		title = first.Format("January 2") + " – " + end.Format("2")
		if first.Month() != end.Month() {
			title = first.Format("Jan 2") + " – " + end.Format("Jan 2")
		}
		if p.week > 0 {
			before = func() { p.week-- }
		}
		if first.AddDate(0, 0, 14).Before(last) {
			after = func() { p.week++ }
		}
		back = append(back, func(c *paint.Canvas) { s.week(c, first, pad, headH, w-2*pad, foot-headH, k) })
		for i := range 7 { // a day opens as a list
			day := first.AddDate(0, 0, i)
			r := s.box(pad+float32(i)*(w-2*pad)/7, headH, (w-2*pad)/7, foot-headH)
			if !s.wide() {
				r = s.box(pad, headH+float32(i)*(foot-headH)/7, w-2*pad, (foot-headH)/7)
			}
			parts = append(parts, part{id: fmt.Sprint("day", i), r: r, tap: func() { *p = planner{view: "next", day: day} }})
		}
	case "next":
		title = "Coming up"
		cols, colW := 1, w-2*pad
		if s.wide() {
			cols, colW = 2, (w-2*pad-56*u)/2
		}
		size, hh, rh := 28*u, 58*u, 74*u
		from := pick
		lists := make([][]row_, cols)
		for i := range cols {
			if !from.IsZero() {
				lists[i], from = s.rows(from, foot-headH, hh, rh, false)
			}
		}
		if n := len(p.past); n > 0 {
			before = func() { p.day, p.past = p.past[n-1], p.past[:n-1] }
		} else if pick.After(today) {
			before = func() { p.day = time.Time{} }
		}
		if !from.IsZero() {
			after = func() { p.past, p.day = append(p.past, pick), from }
		}
		if s.Agenda == nil {
			lists = nil
			parts = append(parts, s.missing(pad, headH, w-2*pad, foot-headH))
		}
		back = append(back, func(c *paint.Canvas) {
			for i, l := range lists {
				s.listing(c, l, pad+float32(i)*(colW+56*u), headH, colW, hh, rh, size, k)
			}
		})
	default:
		view = "month"
		first := time.Date(today.Year(), today.Month()+time.Month(p.month), 1, 0, 0, 0, 0, s.Zone)
		title = first.Format("January 2006")
		if p.month > 0 {
			before = func() { p.month-- }
		}
		if first.AddDate(0, 2, 0).Before(last) {
			after = func() { p.month++ }
		}
		// the month beside the list of the day that is marked, or above it
		x, y, gw, gh := pad, headH, w*.64-pad, foot-headH
		lx, ly, lw, lh := w*.64+36*u, headH, w*.36-36*u-pad, foot-headH
		if !s.wide() {
			gw, gh = w-2*pad, (foot-headH)*.60
			lx, ly, lw, lh = pad, headH+gh+26*u, w-2*pad, foot-headH-gh-26*u
		}
		from := weekOf(first)
		weeks := 5
		if !from.AddDate(0, 0, 35).After(first.AddDate(0, 1, -1)) {
			weeks = 6
		} else if from.AddDate(0, 0, 28).After(first.AddDate(0, 1, -1)) {
			weeks = 4
		}
		names := 34 * u
		cw, ch := gw/7, (gh-names)/float32(weeks)
		list := pick
		if p.day.IsZero() && p.month != 0 {
			list = first
		}
		l, _ := s.rows(list, lh, 54*u, 70*u, true)
		if s.Agenda == nil {
			l = nil
			parts = append(parts, s.missing(lx, ly, lw, lh))
		}
		back = append(back, func(c *paint.Canvas) {
			for i := range 7 {
				c.Text(plain, 20*u, from.AddDate(0, 0, i).Format("Mon"), x+cw*(float32(i)+.5), y+names*.38, .5, k.dim)
			}
			for i := range weeks * 7 {
				s.cell(c, from.AddDate(0, 0, i), first.Month(), i%7 == 0, x+cw*float32(i%7), y+names+ch*float32(i/7), cw, ch, list, k)
			}
			s.listing(c, l, lx, ly, lw, 54*u, 70*u, 26*u, k)
		})
		for i := range weeks * 7 {
			day := from.AddDate(0, 0, i)
			parts = append(parts, part{id: fmt.Sprint("day", i), r: s.box(x+cw*float32(i%7), y+names+ch*float32(i/7), cw, ch), tap: func() { p.day = day }})
		}
	}

	// the title, the views to choose from and the arrows
	key := fmt.Sprint(s.agendaKey(), view, pick.Unix(), p.month, p.week, starts)
	mid := 56 * u
	back = append(back, func(c *paint.Canvas) { c.Text(bold, 38*u, title, pad, mid, 0, k.text) })
	names := [][2]string{{"month", "Month"}, {"week", "Week"}, {"next", "Coming up"}}
	rx := w - pad
	arrow := func(id, icon string, do func()) {
		x := rx - 28*u
		rx -= 64 * u
		if do == nil {
			back = append(back, func(c *paint.Canvas) { c.Icon(icon, x, mid, 28*u, k.dim.At(.35)) })
			return
		}
		add(id, s.box(x-28*u, mid-28*u, 56*u, 56*u), "", func() { s.click(.4); do() }, func(c *paint.Canvas) {
			c.Disc(x, mid, 27*u, s.press_(k.text.At(.08), id))
			c.Icon(icon, x, mid, 28*u, k.text)
		})
	}
	arrow("after", "right", after)
	arrow("before", "left", before)
	free := rx - 8*u - pad - paint.Width(bold, 38*u, title) // beside the title
	at := mid                                               // where the views are
	if rx -= 8 * u; !s.wide() {
		at = 124 * u
		rx = pad + 12*u - 18*u
		for _, n := range names {
			rx += paint.Width(plain, 23*u, n[1]) + 40*u
		}
	}
	for i := len(names) - 1; i >= 0; i-- {
		n, x1 := names[i], rx
		tw := paint.Width(plain, 23*u, n[1]) + 36*u
		rx -= tw + 4*u
		add("view"+n[0], s.box(x1-tw, at-25*u, tw, 50*u), fmt.Sprint(view == n[0]), func() { s.click(.4); *p = planner{view: n[0]} }, func(c *paint.Canvas) {
			col := k.dim
			if view == n[0] {
				c.Round(x1-tw, at-23*u, tw, 46*u, 23*u, k.accent.At(.18))
				col = k.text
			} else if s.pressed == "view"+n[0] {
				c.Round(x1-tw, at-23*u, tw, 46*u, 23*u, k.card)
			}
			c.Text(plain, 23*u, n[1], x1-tw/2, at, .5, col)
		})
	}
	if tw := paint.Width(plain, 23*u, "Today") + 36*u; away && (!s.wide() || free > tw+500*u) {
		x := rx - tw - 6*u
		if !s.wide() {
			x = w - pad - tw
		}
		add("today", s.box(x, at-25*u, tw, 50*u), "", func() { s.click(.4); *p = planner{view: view} }, func(c *paint.Canvas) {
			c.Edge(x, at-23*u, tw, 46*u, 23*u, 1.5*u, s.press_(k.text.At(.22), "today"))
			c.Text(plain, 23*u, "Today", x+tw/2, at, .5, k.accent)
		})
	}
	return s.calendar.show(s.w, s.h, key, func(c *paint.Canvas) {
		k.backdrop(c)
		for _, f := range back {
			f(c)
		}
	}, append(parts, s.dots()))
}

// cell is one day of the month.
func (s *Shell) cell(c *paint.Canvas, day time.Time, month time.Month, newWeek bool, x, y, w, h float32, picked time.Time, k look) {
	u := s.u
	in, now := day.Month() == month, sameDay(day, s.time())
	c = c.In(image.Rect(int(x), int(y), int(x+w), int(y+h))) // shares no pixel with the next one
	g := 3 * u
	if sameDay(day, picked) {
		c.Round(x+g, y+g, w-2*g, h-2*g, 14*u, k.accent.At(.13))
	} else if in {
		c.Round(x+g, y+g, w-2*g, h-2*g, 14*u, k.card.At(.62))
	}
	num, ny := k.text, y+24*u
	if !in {
		num = k.dim.At(.45)
	}
	if now {
		c.Disc(x+26*u, ny, 16*u, k.accent)
		num = k.on
	}
	c.Text(map[bool]paint.Face{true: bold, false: plain}[now], 20*u, day.Format("2"), x+26*u, ny, .5, num)
	l := s.on(day)
	if len(l) == 0 {
		return
	}
	line, top := 20*u, y+42*u
	room := int((y + h - 4*u - top) / line)
	if room < 1 { // low cells have only dots
		for i := range min(len(l), 4) {
			c.Disc(x+w-16*u-float32(i)*13*u, ny, 4.5*u, s.tint(l[i].Color, k))
		}
		return
	}
	show := min(len(l), room)
	if len(l) > room {
		more := fmt.Sprintf("+%d", len(l)-room)
		c.Text(plain, 17*u, more, x+w-12*u, ny, 1, k.dim)
	}
	for i, e := range l[:show] {
		col, text := s.tint(e.Color, k), k.text
		if !in || s.over(e) {
			col, text = col.At(.45), text.At(.5)
		}
		cy := top + line*float32(i)
		if s.whole(e, day) {
			x0, x1, on := x+7*u, x+w-7*u, e.Start.In(s.Zone).Before(day) // one that goes on reaches into the next cell
			if on {
				x0 = x - 10*u
			}
			if e.End.In(s.Zone).After(day.AddDate(0, 0, 1)) {
				x1 = x + w + 10*u
			}
			c.Round(x0, cy, x1-x0, line-2.5*u, 5*u, col.At(.30))
			if on && !newWeek {
				continue // it has its name where it begins
			}
		} else {
			c.Round(x+9*u, cy+2*u, 4*u, line-6.5*u, 2*u, col)
		}
		c.Text(plain, 15.5*u, paint.Fit(plain, 15.5*u, e.Name, w-28*u), x+17*u, cy+line*.45, 0, text)
	}
}

// week draws seven days: side by side, or one under the other on an upright screen.
func (s *Shell) week(c *paint.Canvas, first time.Time, x, y, w, h float32, k look) {
	u := s.u
	event := func(c *paint.Canvas, e ha.Event, day time.Time, x, y, w, h float32) {
		col, text, dim := s.tint(e.Color, k), k.text, k.dim
		if s.over(e) {
			col, text, dim = col.At(.45), text.At(.5), dim.At(.6)
		}
		c.Round(x, y, w, h, 12*u, col.At(.17))
		c.Round(x+7*u, y+9*u, 4.5*u, h-18*u, 2*u, col)
		room := w - 28*u
		if h < 50*u { // only a line of it
			c.Text(plain, 20*u, paint.Fit(plain, 20*u, e.Name, room), x+20*u, y+h/2, 0, text)
			return
		}
		lines := paint.Wrap(bold, 20*u, e.Name, room, 2)
		c.Block(bold, 20*u, lines, x+20*u, y+22*u+12.5*u*float32(len(lines)-1), 0, 25*u, text)
		ty := y + 22*u + 25*u*float32(len(lines))
		at := s.when(e, day)
		if paint.Width(plain, 17.5*u, at) > room && !e.Start.In(s.Zone).Before(day) {
			at = s.hour(e.Start)
		}
		c.Text(plain, 17.5*u, paint.Fit(plain, 17.5*u, at, room), x+20*u, ty, 0, dim)
	}
	if s.wide() {
		g := 5 * u
		cw := w / 7
		for i := range 7 {
			day := first.AddDate(0, 0, i)
			dx, now := x+cw*float32(i), sameDay(day, s.time())
			fill, name, num := k.card.At(.62), k.dim, k.text
			if now {
				fill, name, num = k.accent.At(.10), k.accent, k.accent
			}
			c.Round(dx+g, y, cw-2*g, h, 20*u, fill)
			on := c.In(s.box(dx+g, y, cw-2*g, h))
			on.Text(plain, 20*u, day.Format("Mon"), dx+cw/2, y+26*u, .5, name)
			on.Text(bold, 34*u, day.Format("2"), dx+cw/2, y+62*u, .5, num)
			l, ey := s.on(day), y+94*u
			for j, e := range l {
				eh := 38 * u
				if !s.whole(e, day) {
					eh = 62*u + 25*u*float32(len(paint.Wrap(bold, 20*u, e.Name, cw-2*g-42*u, 2))-1)
				}
				room := y + h - 10*u
				if j < len(l)-1 {
					room -= 26 * u // for how many more there are
				}
				if ey+eh > room {
					on.Text(plain, 19*u, fmt.Sprintf("+%d more", len(l)-j), dx+cw/2, min(ey+14*u, y+h-18*u), .5, k.dim)
					break
				}
				event(on, e, day, dx+g+7*u, ey, cw-2*g-14*u, eh)
				ey += eh + 6*u
			}
		}
		return
	}
	rh := h / 7
	for i := range 7 {
		day := first.AddDate(0, 0, i)
		dy, now := y+rh*float32(i), sameDay(day, s.time())
		fill, name, num := k.card.At(.62), k.dim, k.text
		if now {
			fill, name, num = k.accent.At(.10), k.accent, k.accent
		}
		c.Round(x, dy+4*u, w, rh-8*u, 20*u, fill)
		on := c.In(s.box(x, dy+4*u, w, rh-8*u))
		on.Text(bold, 40*u, day.Format("2"), x+58*u, dy+rh/2-13*u, .5, num)
		on.Text(plain, 20*u, day.Format("Mon"), x+58*u, dy+rh/2+25*u, .5, name)
		l := s.on(day)
		cols := 2 // as large as they fit
		ew := (w - 116*u - 14*u - 8*u) / 2
		lines := int((rh - 24*u) / (44 * u))
		show := len(l)
		if show > cols*lines {
			show = cols*lines - 1
		}
		if len(l) == 0 && s.Agenda != nil {
			on.Text(plain, 21*u, "Nothing planned", x+122*u, dy+rh/2, 0, k.dim.At(.7))
		}
		top := dy + rh/2 - float32((min(show+1, len(l))+1)/2)*22*u
		for j, e := range l[:show] {
			ex, ey := x+116*u+float32(j%2)*(ew+8*u), top+float32(j/2)*44*u
			if !s.whole(e, day) && !e.Start.In(s.Zone).Before(day) {
				e.Name = s.hour(e.Start) + "  " + e.Name
			}
			event(on, e, day, ex, ey+2*u, ew, 40*u)
		}
		if show < len(l) {
			on.Text(plain, 20*u, fmt.Sprintf("+%d more", len(l)-show), x+116*u+ew+28*u, top+float32(lines-1)*44*u+22*u, 0, k.dim)
		}
	}
}

// calendarSaver is the time beside what comes up. It wanders a little, as the clock does.
type calendarSaver struct{ key string }

func (p *calendarSaver) draw(s *Shell, c *paint.Canvas, first bool) ([]image.Rectangle, time.Duration) {
	now, half := s.clockText()
	key := fmt.Sprint(now, s.agendaKey(), s.Weather != nil)
	if wt := s.Weather; wt != nil {
		key += wt.Sky + degrees(wt.Temp)
	}
	if !first && key == p.key {
		return nil, 200 * time.Millisecond
	}
	p.key = key
	k := s.look
	if k.light {
		k = looks["green"]
	}
	u, w, h := s.u, float32(s.w), float32(s.h)
	n := float64(s.time().Unix() / 60)
	ox, oy := float32(math.Sin(n*.7))*16*u, float32(math.Cos(n*.9))*12*u
	c.Fill(c.Rect, ink(0x020304))

	cx, cy, size := w*.27+ox, h*.42+oy, w*.42
	lx, ly, lw, lh := w*.55+ox, 60*u+oy, w*.45-70*u, h-120*u
	if !s.wide() {
		cx, cy, size = w/2+ox, h*.18+oy, 600*u
		lx, ly, lw, lh = 64*u+ox, h*.38+oy, w-128*u, h*.62-60*u
	}
	sz := size * .40
	room := size
	if half != "" {
		room = size * .88
	}
	sz *= room / paint.Digit(plain, sz, "00:00")
	x := cx
	if half != "" {
		x -= size * .06
	}
	tw := c.Digits(plain, sz, now, x, cy, .5, k.text)
	if half != "" {
		c.Text(plain, sz*.19, half, x+tw/2+sz*.05, cy-sz*.27, 0, k.accent)
	}
	c.Text(plain, 32*u, s.time().Format("Monday, January 2"), cx, cy+sz*.62, .5, k.dim)
	if wt := s.Weather; wt != nil && wt.Sky != "" {
		icon, name := sky(wt.Sky)
		t := degrees(wt.Temp) + "   " + name
		ww := paint.Width(plain, 28*u, t)
		c.Icon(icon, cx-ww/2-6*u, cy+sz*.62+54*u, 38*u, k.accent)
		c.Text(plain, 28*u, t, cx+24*u, cy+sz*.62+54*u, .5, k.dim)
	}
	if s.Agenda == nil {
		told := "Choose calendars for this screen in Igor"
		if s.Set.Str("calendar.of") != "" {
			told = "The calendars are not here yet"
		}
		c.Block(plain, 26*u, paint.Wrap(plain, 26*u, told, lw, 3), lx, ly+lh/2-16*u, 0, 36*u, k.dim)
		return []image.Rectangle{c.Rect}, 200 * time.Millisecond
	}
	hh, rh := 58*u, 76*u
	l, _ := s.rows(midnight(s.time()), lh, hh, rh, false)
	tall := float32(0)
	for _, r := range l {
		tall += map[bool]float32{true: hh, false: rh}[r.e == nil && r.more == 0]
	}
	if s.wide() { // in the middle of its side
		ly += (lh - tall) / 2
		c.Fill(s.box(w*.55+ox-44*u, h*.2+oy, 1.5*u, h*.6), k.line)
	}
	s.listing(c, l, lx, ly, lw, hh, rh, 28*u, k)
	return []image.Rectangle{c.Rect}, 200 * time.Millisecond
}

// sampleAgenda is a made-up week or two, for pictures.
func sampleAgenda(now time.Time) *ha.Agenda {
	from, to := ha.Span(now)
	a := &ha.Agenda{From: from, To: to, No: 1}
	home, school, work, fun := "#5b8def", "#f2b84b", "#4fc4ae", "#ab7bf5"
	today := midnight(now)
	put := func(day int, h, m, long int, name, where, color string) {
		at := time.Date(today.Year(), today.Month(), today.Day()+day, h, m, 0, 0, now.Location())
		a.Events = append(a.Events, ha.Event{Name: name, Where: where, Color: color, Start: at, End: at.Add(time.Duration(long) * time.Minute)})
	}
	days := func(day, n int, name, color string) {
		at := today.AddDate(0, 0, day)
		a.Events = append(a.Events, ha.Event{Name: name, Color: color, Start: at, End: at.AddDate(0, 0, n), Whole: true})
	}
	next := func(day time.Weekday) int { return int(day-today.Weekday()+7) % 7 }
	for i := -28; i < 110; i += 7 {
		put(i+next(time.Tuesday), 16, 0, 60, "Swimming", "Pool", school)
		put(i+next(time.Thursday), 9, 30, 45, "Team meeting", "", work)
		put(i+next(time.Saturday), 10, 0, 90, "Farmers market", "", home)
		days(i+next(time.Wednesday), 1, "Recycling", home)
	}
	put(0, now.Hour()+1, 30, 60, "Lunch with friends", "The corner café", fun)
	put(0, 19, 0, 90, "Book club", "", fun)
	put(1, 8, 15, 30, "Dentist", "", home)
	put(1, 17, 30, 60, "Piano lesson", "", school)
	put(3, 18, 0, 180, "Birthday dinner", "", fun)
	put(6, 14, 0, 60, "Car service", "", home)
	put(12, 11, 0, 120, "Museum", "", fun)
	days(4, 3, "At the lake", fun)
	days(9, 1, "No school", school)
	days(17, 5, "Visitors", home)
	days(24, 1, "Library books due", school)
	slices.SortStableFunc(a.Events, func(x, y ha.Event) int { return x.Start.Compare(y.Start) })
	return a
}
