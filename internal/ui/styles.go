package ui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/bruhautomation/igor/internal/ha"
	"github.com/bruhautomation/igor/internal/paint"
)

// styles are the ways the home screen can be laid out. They are chosen by "home.style"; each is made of
// the same few pieces, and leaves room for timers and music at the lower edge.
var styles map[string]func(*Shell) []part

func init() { // they lead back to the pages, which draw them
	styles = map[string]func(*Shell) []part{"clock": (*Shell).onlyClock, "big": (*Shell).bigClock, "corner": (*Shell).cornerClock,
		"events": (*Shell).clockEvents, "weather": (*Shell).clockWeather, "all": (*Shell).clockAll, "today": (*Shell).dayPlan, "week": (*Shell).weekPlan}
}

// style is the one that is chosen. Those with a forecast need one.
func (s *Shell) style() string {
	k := s.Set.Str("home.style")
	if _, ok := styles[k]; !ok {
		return "clock"
	}
	if plans(k) && !s.Set.Is("home.calendar") { // what is left of it without the calendar
		k = "weather"
	}
	if k == "all" && len(s.forecastDays(1)) == 0 {
		k = "events"
	}
	if k == "weather" && s.wet() == nil {
		k = "clock"
	}
	return k
}

// plans says whether a style has a list of events of its own.
func plans(style string) bool {
	return style == "events" || style == "all" || style == "today" || style == "week"
}

// face is how the time is written, and how high that is for how wide.
func (s *Shell) face() (kind string, high float32) {
	switch kind = s.Set.Str("clock.face"); kind {
	case "dial":
		return kind, 1
	case "words":
		return kind, .64
	}
	return kind, .29
}

// low is the lower edge of a style, and where it begins.
func (s *Shell) low(events bool) ([]part, float32) {
	y := float32(s.h) - 150*s.u
	if !s.wide() {
		y -= 20 * s.u
	}
	return s.dock(y, events, false)
}

// stack is the time over the day, and the weather when it is wanted, in the middle of a box.
func (s *Shell) stack(x, y, w, h float32, weather bool) []part {
	u := s.u
	face, high := s.face()
	more, date := float32(0), s.Set.Is("home.date")
	if date {
		more = 66 * u
	}
	if weather = weather && s.wet() != nil; weather {
		more += 66 * u
	}
	size := min(w/1.04, (h-more)/high)
	if face == "dial" {
		size = min(size, 420*u)
	}
	cx, top := x+w/2, y+(h-size*high-more)/2
	at := top + size*high + 50*u
	out := []part{s.timed(face, cx, top+size*high/2, size)}
	if date {
		out = append(out, s.dated(cx, at, w))
		at += 66 * u
	}
	if weather {
		if p, ok := s.sky(cx, at, w); ok {
			out = append(out, p)
		}
	}
	return out
}

// noPlans is why there are no events to show.
func (s *Shell) noPlans() string {
	switch {
	case s.Set.Str("calendar.of") == "":
		return "Touch here to choose the calendars"
	case !s.Signed:
		return "Sign in to Home Assistant to see the calendars here"
	}
	return "The calendars are not here yet"
}

// missing is that, in a box. A touch brings up the settings for it.
func (s *Shell) missing(x, y, w, h float32) part {
	k, u, told := s.look, s.u, s.noPlans()
	return part{id: "plans", r: s.box(x, y, w, h), key: told + s.lit("plans"), tap: func() { s.open("calendar") }, draw: func(c *paint.Canvas) {
		if s.isLit("plans") {
			c.Round(x, y, w, h, 26*u, s.press_(k.card, "plans"))
		}
		l := paint.Wrap(plain, 27*u, told, min(w-20*u, 420*u), 3)
		if h < 150*u { // one line, where there is little room
			l = paint.Wrap(plain, 27*u, told, w-20*u, 2)
			c.Block(plain, 27*u, l, x+w/2, y+h/2, .5, 34*u, k.dim)
			return
		}
		c.Icon("calendar", x+w/2, y+h/2-26*u*float32(len(l)-1)-46*u, 46*u, k.dim.At(.7))
		c.Block(plain, 27*u, l, x+w/2, y+h/2+14*u, .5, 38*u, k.dim)
	}}
}

// agenda is what comes up, from a day on, in a box. only stops it after that day; mid puts it in the middle.
func (s *Shell) agenda(id string, from time.Time, x, y, w, h, size float32, only, mid bool) part {
	if s.Agenda == nil {
		return s.missing(x, y, w, h)
	}
	hh, rh := size*2.05, size*2.65
	l, then := s.rows(from, h, hh, rh, false)
	if !only && !then.IsZero() { // as much of the next day as there is room for
		room := h - tall(l, hh, rh) - hh
		if ev, n := s.on(then), int(room/rh); n > 1 && len(ev) > n {
			l = append(l, row_{day: then})
			for i := range ev[:n-1] {
				l = append(l, row_{day: then, e: &ev[i]})
			}
			l = append(l, row_{day: then, more: len(ev) - n + 1})
		}
	}
	if only {
		n := 1
		for n < len(l) && sameDay(l[n].day, from) {
			n++
		}
		l = l[:min(n, len(l))]
	}
	top := y
	if mid {
		top += (h - tall(l, hh, rh)) / 2
	}
	k := s.look
	u, high := s.u, tall(l, hh, rh)
	return s.touchable(part{id: id, r: s.box(x, top, w, high), key: s.agendaKey(), tap: func() { s.Show("calendar") }, draw: func(c *paint.Canvas) { s.listing(c, l, x, top, w, hh, rh, size, k) }},
		x-20*u, top-8*u, w+40*u, high+14*u)
}

// tall is how high such rows are.
func tall(l []row_, headH, rowH float32) (h float32) {
	for _, r := range l {
		if r.e == nil && r.more == 0 {
			h += headH
		} else {
			h += rowH
		}
	}
	return h
}

// rule is a thin line between two sides.
func (s *Shell) rule(x, y0, y1 float32) part {
	r, k := s.box(x, y0, 1.5*s.u, y1-y0), s.look
	return part{id: "rule", r: r, draw: func(c *paint.Canvas) { c.Fill(r, k.line) }}
}

// forecastDays are the days of the forecast from today on.
func (s *Shell) forecastDays(most int) []ha.Day {
	wt := s.wet()
	if wt == nil {
		return nil
	}
	d, today := wt.Days, midnight(s.time())
	for len(d) > 0 && d[0].At.In(s.Zone).Before(today) {
		d = d[1:]
	}
	return d[:min(len(d), most)]
}

func daysKey(l []ha.Day) (k string) {
	for _, d := range l {
		k += fmt.Sprint(d.At.Unix(), d.Sky, degrees(d.High), degrees(d.Low), " ")
	}
	return k
}

// daysCard is the days ahead side by side.
func (s *Shell) daysCard(x, y, w, h float32) part {
	k, u, l := s.look, s.u, s.forecastDays(5)
	return part{id: "days", r: s.box(x, y, w, h), key: daysKey(l) + s.lit("days"), tap: func() { s.Show("weather") }, draw: func(c *paint.Canvas) {
		c.Round(x, y, w, h, 26*u, s.press_(k.card, "days"))
		c.Edge(x, y, w, h, 26*u, 1.5*u, k.line)
		cw, mid := w/float32(len(l)), y+h/2
		for i, d := range l {
			cx := x + cw*(float32(i)+.5)
			ic, _ := sky(d.Sky)
			c.Text(plain, 21*u, s.dayName(d.At), cx, mid-46*u, .5, k.dim)
			c.Icon(ic, cx, mid-4*u, 42*u, k.accent)
			hi, lo := degrees(d.High), degrees(d.Low)
			a, b := paint.Width(bold, 23*u, hi), paint.Width(plain, 21*u, lo)
			c.Text(bold, 23*u, hi, cx-(a+b+8*u)/2, mid+43*u, 0, k.text)
			c.Text(plain, 21*u, lo, cx+(a+b+8*u)/2, mid+43*u, 1, k.dim)
		}
	}}
}

// clockEvents has the time beside what comes up, or above it on an upright screen.
func (s *Shell) clockEvents() []part {
	u, w, today := s.u, float32(s.w), midnight(s.time())
	out, foot := s.low(false)
	if !s.wide() {
		mid := foot * .42
		out = append(out, s.stack(44*u, 64*u, w-88*u, mid-84*u, true)...)
		return append(out, s.agenda("list", today, 64*u, mid+20*u, w-128*u, foot-mid-30*u, 30*u, false, false))
	}
	out = append(out, s.stack(44*u, 60*u, w*.50-88*u, foot-90*u, true)...)
	return append(out, s.rule(w*.50+8*u, foot*.18, foot*.86), s.agenda("list", today, w*.50+56*u, 84*u, w*.50-110*u, foot-108*u, 29*u, false, true))
}

// clockWeather has the time beside the weather and the days ahead.
func (s *Shell) clockWeather() []part {
	u, w := s.u, float32(s.w)
	out, foot := s.low(true)
	if !s.wide() {
		mid := foot * .40
		out = append(out, s.stack(44*u, 64*u, w-88*u, mid-84*u, false)...)
		return append(out, s.forecast(64*u, mid+10*u, w-128*u, foot-mid-20*u))
	}
	out = append(out, s.stack(44*u, 60*u, w*.50-88*u, foot-90*u, false)...)
	return append(out, s.rule(w*.50+8*u, foot*.18, foot*.86), s.forecast(w*.50+56*u, 84*u, w*.50-112*u, foot-108*u))
}

// forecast is the weather now, in the next hours and on the days ahead, as much as there is room for.
func (s *Shell) forecast(x, y, w, h float32) part {
	k, u, wt := s.look, s.u, s.wet()
	var hours []ha.Hour
	for _, o := range wt.Hours {
		if o.At.After(s.now) && len(hours) < 13 {
			hours = append(hours, o)
		}
	}
	headH, hourH, rowH := 138*u, 128*u, 54*u
	if h < headH+hourH+2*rowH || len(hours) < 13 {
		hours, hourH = nil, 0
	}
	days := s.forecastDays(min(max(int((h-headH-hourH)/rowH), 0), 6))
	if rest := h - headH - hourH; len(days) > 0 {
		rowH = min(rest/float32(len(days)), 74*u)
	}
	key := fmt.Sprint(wt.Sky, degrees(wt.Temp), fmt.Sprintf("%.0f", wt.Wind), len(hours), s.time().Format("0215"), s.Set.Is("clock.24"), daysKey(days))
	return s.touchable(part{id: "weather", r: s.box(x, y, w, h), key: key, tap: func() { s.Show("weather") }, draw: func(c *paint.Canvas) {
		top := y + (h-headH-hourH-rowH*float32(len(days)))/2
		icon, name := sky(wt.Sky)
		c.Icon(icon, x+54*u, top+58*u, 104*u, k.accent)
		tw := c.Text(plain, 84*u, degrees(wt.Temp), x+132*u, top+56*u, 0, k.text)
		tx := x + 132*u + tw + 22*u
		c.Text(plain, 30*u, paint.Fit(plain, 30*u, name, x+w-tx), tx, top+38*u, 0, k.text)
		c.Text(plain, 23*u, paint.Fit(plain, 23*u, fmt.Sprintf("Wind %.0f %s", wt.Wind, wt.WindUnit), x+w-tx), tx, top+76*u, 0, k.dim)
		if len(hours) > 0 {
			form := "3 PM"
			if s.Set.Is("clock.24") {
				form = "15:04"
			}
			cw, hy := w/5, top+headH
			for i := range 5 {
				o, cx := hours[i*3], x+cw*(float32(i)+.5)
				ic, _ := sky(o.Sky)
				c.Text(plain, 21*u, o.At.In(s.Zone).Format(form), cx, hy+14*u, .5, k.dim)
				c.Icon(ic, cx, hy+49*u, 34*u, k.text.At(.8))
				c.Text(bold, 24*u, degrees(o.Temp), cx, hy+86*u, .5, k.text)
			}
		}
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, d := range days {
			lo, hi = min(lo, d.Low), max(hi, d.High)
		}
		for i, d := range days {
			ry := top + headH + hourH + rowH*(float32(i)+.5)
			ic, _ := sky(d.Sky)
			c.Text(plain, 26*u, s.dayName(d.At), x, ry, 0, k.text)
			c.Icon(ic, x+118*u, ry, 38*u, k.accent)
			c.Text(plain, 25*u, degrees(d.Low), x+208*u, ry, 1, k.dim)
			bx, bw, span := x+226*u, w-226*u-66*u, float32(max(hi-lo, 1))
			a, b := bx+bw*float32(d.Low-lo)/span, bx+bw*float32(d.High-lo)/span
			c.Round(bx, ry-4*u, bw, 8*u, 4*u, k.text.At(.10))
			c.Round(a, ry-4*u, max(b-a, 8*u), 8*u, 4*u, k.accent)
			c.Text(bold, 25*u, degrees(d.High), x+w, ry, 1, k.text)
		}
	}}, x-22*u, y+(h-headH-hourH-rowH*float32(len(days)))/2-10*u, w+44*u, headH+hourH+rowH*float32(len(days))+20*u)
}

// clockAll has the time, the days' weather and what comes up.
func (s *Shell) clockAll() []part {
	u, w, today := s.u, float32(s.w), midnight(s.time())
	out, foot := s.low(false)
	sh := 150 * u
	if !s.wide() {
		mid := foot * .36
		out = append(out, s.stack(44*u, 60*u, w-88*u, mid-92*u, true)...)
		return append(out, s.daysCard(44*u, mid, w-88*u, sh), s.agenda("list", today, 64*u, mid+sh+22*u, w-128*u, foot-mid-sh-32*u, 29*u, false, false))
	}
	sy := foot - sh - 34*u
	out = append(out, s.stack(44*u, 56*u, w*.50-72*u, sy-76*u, true)...)
	return append(out, s.daysCard(44*u, sy, w*.50-72*u, sh), s.agenda("list", today, w*.50+40*u, 84*u, w*.50-90*u, foot-118*u, 29*u, false, true))
}

// bigClock is the time as large as it can be, and little else.
func (s *Shell) bigClock() []part {
	u, w := s.u, float32(s.w)
	out, foot := s.low(true)
	face, high := s.face()
	date := s.Set.Is("home.date")
	if !date {
		foot += 66 * u
	}
	dated := func(ps []part, y float32) []part {
		if !date {
			return ps
		}
		return append(ps, s.dated(w/2, y, w-88*u))
	}
	if y := foot - 34*u; s.wide() || face == "dial" || face == "words" || y < 800*u {
		size := min((w-80*u)/1.04, (y-140*u)/high)
		return dated(append(out, s.timed(face, w/2, 34*u+(y-90*u)/2, size)), y-30*u)
	}
	// upright, the hours stand over the minutes
	now, half := s.clockText()
	h, m, _ := strings.Cut(now, ":")
	k, sz := s.look, float32(100)
	sz *= min(600*u/paint.Digit(plain, sz, "00"), (foot-250*u)/2/(sz*.80))
	mid := (foot - 40*u) / 2
	draw := func(id, text string, y float32, col paint.Ink) part {
		return part{id: id, r: s.box(20*u, y-sz*.42, w-40*u, sz*.84), key: text + half, draw: func(c *paint.Canvas) {
			tw := c.Digits(plain, sz, text, w/2, y, .5, col)
			if id == "clock" && half != "" {
				c.Text(plain, 40*u, half, min(w/2+tw/2+14*u, w-84*u), y-sz*.33, 0, k.accent)
			}
		}}
	}
	return dated(append(out, draw("clock", h, mid-sz*.42, k.text), draw("minutes", m, mid+sz*.42, k.text.At(.62))), foot-40*u)
}

// cornerClock leaves most of the screen alone: the time is below on the left, the weather above it, and
// what is next on the other side.
func (s *Shell) cornerClock() []part {
	k, u, w := s.look, s.u, float32(s.w)
	out, foot := s.low(false)
	face, high := s.face()
	x, size := 64*u, min(w*.48, 600*u)
	if !s.wide() {
		size = 560 * u
	}
	if face == "dial" {
		size = 330 * u
	} else if face == "words" {
		size = 480 * u
	}
	bottom := foot - 34*u
	cy := bottom - size*high/2
	clock := s.timed(face, x+size/2, cy, size)
	now, half := s.clockText()
	switch face {
	case "dial":
	case "words":
		clock.r = s.box(x-10*u, cy-size*.40, size*1.3, size*.80)
		clock.draw = func(c *paint.Canvas) {
			t, sz := inWords(s.time()), size*.20
			c.Text(plain, size*.075, "It is", x, cy-sz*1.28, 0, k.dim)
			c.Text(plain, sz, t[0], x, cy-sz*.36, 0, k.text)
			c.Text(plain, sz, t[1], x, cy+sz*.78, 0, k.accent)
		}
	default:
		clock.r = s.box(x-20*u, cy-size*.25, size*1.12, size*.5)
		sz := size * .40
		sz *= size * .92 / paint.Digit(plain, sz, "00:00")
		clock.draw = func(c *paint.Canvas) {
			x := x - sz*.05 // the figures have air at their sides
			tw := c.Digits(plain, sz, now, x, cy, 0, k.text)
			if half != "" {
				c.Text(plain, sz*.17, half, x+tw+sz*.05, cy-sz*.27, 0, k.accent)
			}
		}
	}
	top := cy - size*high/2
	date := s.time().Format("Monday, January 2")
	dw := paint.Width(plain, 34*u, date)
	out = append(out, clock)
	if s.Set.Is("home.date") {
		out = append(out, part{id: "date", r: s.box(x-24*u, top-70*u, dw+48*u, 60*u), key: date + s.lit("date"), tap: func() { s.Show("calendar") }, draw: func(c *paint.Canvas) {
			if s.isLit("date") {
				c.Round(x-24*u, top-69*u, dw+48*u, 58*u, 29*u, s.press_(k.card, "date"))
			}
			c.Text(plain, 34*u, date, x+2*u, top-40*u, 0, k.dim)
		}})
	}
	if wt := s.wet(); wt != nil {
		icon, name := sky(wt.Sky)
		temp := degrees(wt.Temp)
		out = append(out, part{id: "weather", r: s.box(x-24*u, 40*u, 460*u, 120*u), key: icon + temp + name + s.lit("weather"), tap: func() { s.Show("weather") }, draw: func(c *paint.Canvas) {
			if s.isLit("weather") {
				c.Round(x-24*u, 40*u, 460*u, 120*u, 30*u, s.press_(k.card, "weather"))
			}
			c.Icon(icon, x+36*u, 100*u, 76*u, k.accent)
			tw := c.Text(plain, 62*u, temp, x+98*u, 98*u, 0, k.text)
			c.Text(plain, 28*u, name, x+98*u+tw+20*u, 104*u, 0, k.dim)
		}})
	}
	if s.Agenda == nil {
		return out
	}
	// what is next goes on the free side, its end level with the time's
	ew, end, most := min(w*.33, 420*u), bottom, 4
	ex := w - 64*u - ew
	if !s.wide() {
		ex, ew, end = x, w-2*x, top-110*u
		most = min(4, int((end-190*u)/(84*u)))
	}
	l := s.coming(most)
	for i, e := range l {
		y := end - 84*u*float32(len(l)-i)
		id := fmt.Sprint("event", i)
		out = append(out, s.touchable(part{id: id, r: s.box(ex, y, ew, 80*u), key: e.Name + s.soon(e) + e.Color, tap: func() { s.Show("calendar") }, draw: func(c *paint.Canvas) {
			c.Round(ex, y+10*u, 6*u, 56*u, 3*u, s.tint(e.Color, k))
			c.Text(bold, 28*u, paint.Fit(bold, 28*u, e.Name, ew-26*u), ex+24*u, y+24*u, 0, k.text)
			c.Text(plain, 23*u, paint.Fit(plain, 23*u, s.soon(e), ew-26*u), ex+24*u, y+56*u, 0, k.dim)
		}}, ex-16*u, y-2*u, ew+32*u, 80*u))
	}
	return out
}

// top is a small time and the day at one side, and the weather at the other. Below it is room.
func (s *Shell) top() ([]part, float32) {
	k, u, w, x, mid := s.look, s.u, float32(s.w), 48*s.u, 66*s.u
	now, half := s.clockText()
	tw := paint.Digit(plain, 72*u, now)
	hw := float32(0)
	if half != "" {
		hw = paint.Width(plain, 22*u, half) + 8*u
	}
	t := s.time()
	day, date := t.Format("Monday"), t.Format("January 2")
	dx := x + tw + hw + 30*u
	dw := max(paint.Width(bold, 28*u, day), paint.Width(plain, 24*u, date))
	dated := s.Set.Is("home.date")
	if !dated {
		dw = 0
	}
	out := []part{{id: "clock", r: s.box(x-10*u, mid-44*u, tw+hw+20*u, 88*u), key: now + half, draw: func(c *paint.Canvas) {
		c.Digits(plain, 72*u, now, x, mid, 0, k.text)
		c.Text(plain, 22*u, half, x+tw+8*u, mid-17*u, 0, k.accent)
	}}, {id: "date", r: s.box(dx-16*u, mid-42*u, dw+32*u, 84*u), key: day + date + s.lit("date"), tap: func() { s.Show("calendar") }, draw: func(c *paint.Canvas) {
		if s.isLit("date") {
			c.Round(dx-16*u, mid-42*u, dw+32*u, 84*u, 22*u, s.press_(k.card, "date"))
		}
		c.Text(bold, 28*u, day, dx, mid-17*u, 0, k.text)
		c.Text(plain, 24*u, date, dx, mid+18*u, 0, k.dim)
	}}}
	if !dated {
		out = out[:1]
	}
	wt := s.wet()
	if wt == nil {
		return out, 124 * u
	}
	icon, name := sky(wt.Sky)
	temp, x1, my, small := degrees(wt.Temp), w-x, mid, float32(1)
	if n := s.signsWide(); n > 0 { // the marks are there
		x1 -= n + 14*u
	}
	if d := s.today(wt); d != nil {
		name = degrees(d.High) + " / " + degrees(d.Low)
	}
	a, b := paint.Width(plain, 46*u, temp), paint.Width(plain, 23*u, name)
	ww := 64*u + a + 18*u + b
	if x1-ww < dx+dw+30*u { // no room for all of it
		name, ww = "", 64*u+a
		if x1-ww < dx+dw+30*u { // the marks have taken it all: it goes below them, smaller
			x1, small, my = w-x, .74, 97*u
			ww = (64*u + a) * small
		}
	}
	tall := 80 * u
	if small < 1 {
		tall = 54 * u
	}
	return append(out, s.touchable(part{id: "weather", r: s.box(x1-ww-10*u, my-tall/2, ww+20*u, tall), key: fmt.Sprint(icon, temp, name, small), tap: func() { s.Show("weather") }, draw: func(c *paint.Canvas) {
		c.Icon(icon, x1-ww+26*u*small, my, 52*u*small, k.accent)
		c.Text(plain, 46*u*small, temp, x1-ww+64*u*small, my, 0, k.text)
		c.Text(plain, 23*u, name, x1, my+3*u, 1, k.dim)
	}}, x1-ww-14*u, my-tall/2, ww+28*u, tall)), 124 * u
}

// dayPlan is today, and beside or below it what comes after.
func (s *Shell) dayPlan() []part {
	k, u, w := s.look, s.u, float32(s.w)
	out, foot := s.low(false)
	head, y := s.top()
	out = append(out, head...)
	x, today := 40*u, midnight(s.time())
	if s.Agenda == nil {
		return append(out, s.missing(x, y+10*u, w-2*x, foot-y-20*u))
	}
	cw, h := (w-2*x)*.54, foot-y-14*u
	lx, ly, lw, lh := x+cw+44*u, y+22*u, w-2*x-cw-54*u, h-30*u
	if !s.wide() { // as high as today needs, within reason
		n := 0
		for _, e := range s.on(today) {
			if !s.over(e) {
				n++
			}
		}
		cw = w - 2*x
		h = min(66*u+84*u*float32(max(n, 1))+40*u, (foot-y)*.58)
		lx, ly, lw, lh = x+30*u, y+h+22*u, w-2*x-60*u, foot-y-h-32*u
	}
	return append(out, part{id: "card", r: s.box(x, y, cw, h), draw: func(c *paint.Canvas) { c.Round(x, y, cw, h, 30*u, k.accent.At(.09)) }},
		s.agenda("list", today, x+30*u, y+20*u, cw-60*u, h-30*u, 32*u, true, false),
		s.agenda("later", today.AddDate(0, 0, 1), lx, ly, lw, lh, 27*u, false, false))
}

// overWeek is the weather of each day, over the week in this box, or at its right side on an upright screen.
func (s *Shell) overWeek(c *paint.Canvas, days []ha.Day, x, y, w, h float32) {
	k, u, today := s.look, s.u, midnight(s.time())
	for _, d := range days {
		i := int(math.Round(midnight(d.At.In(s.Zone)).Sub(today).Hours() / 24))
		if i < 0 || i > 6 {
			continue
		}
		ic, _ := sky(d.Sky)
		if s.wide() {
			cx := x + w/7*(float32(i)+.5)
			c.Icon(ic, cx-24*u, y-25*u, 32*u, k.accent)
			c.Text(plain, 23*u, degrees(d.High), cx+2*u, y-25*u, 0, k.text)
		} else {
			cy := y + h/7*(float32(i)+.5)
			c.Icon(ic, x+w+50*u, cy-16*u, 38*u, k.accent)
			c.Text(plain, 23*u, degrees(d.High), x+w+50*u, cy+22*u, .5, k.text)
		}
	}
}

// weekPlan is the seven days from today on, with their weather.
func (s *Shell) weekPlan() []part {
	k, u, w := s.look, s.u, float32(s.w)
	out, foot := s.low(false)
	head, y := s.top()
	out = append(out, head...)
	if s.Agenda == nil {
		foot -= 76 * u
		out = append(out, s.missing(40*u, foot, w-80*u, 70*u))
	}
	today, days := midnight(s.time()), s.forecastDays(7)
	x, gw, h := 36*u, w-72*u, foot-y-10*u
	if len(days) > 0 && s.wide() {
		y, h = y+46*u, h-46*u
	} else if len(days) > 0 {
		gw -= 92 * u
	}
	out = append(out, part{id: "week", r: s.box(x, y, gw, h), key: s.agendaKey() + today.String(), draw: func(c *paint.Canvas) { s.week(c, today, x, y, gw, h, k) }})
	if len(days) > 0 {
		r := s.box(x, y-46*u, gw, 42*u)
		if !s.wide() {
			r = s.box(x+gw, y, 92*u, h)
		}
		out = append(out, part{id: "days", r: r, key: daysKey(days) + s.lit("days"), tap: func() { s.Show("weather") }, draw: func(c *paint.Canvas) {
			if s.isLit("days") {
				c.Round(float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()), 20*u, s.press_(k.card, "days"))
			}
			s.overWeek(c, days, x, y, gw, h)
		}})
	}
	for i := range 7 { // a day opens as a list
		day := today.AddDate(0, 0, i)
		r := s.box(x+float32(i)*gw/7, y, gw/7, h)
		if !s.wide() {
			r = s.box(x, y+float32(i)*h/7, gw, h/7)
		}
		out = append(out, s.touchable(part{id: fmt.Sprint("day", i), r: r, tap: func() { s.Show("calendar"); s.plan = planner{view: "next", day: day} }}, float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy())))
	}
	return out
}
