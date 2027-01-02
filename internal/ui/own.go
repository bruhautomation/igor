package ui

import (
	"fmt"
	"image"
	"image/draw"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"time"

	xdraw "golang.org/x/image/draw"

	"github.com/bruhautomation/igor/internal/face"
	"github.com/bruhautomation/igor/internal/ha"
	"github.com/bruhautomation/igor/internal/paint"
)

// Faces and themes of the owner's own: see internal/face. Here they are drawn, out of the same pieces as Igor's.

// drawn is a face as it lies on this screen.
type drawn struct {
	f       *face.Face
	id, key string
	parts   []face.Part
	pics    map[string]*image.RGBA // at the size they are shown
	w, h    int
	kx, ky  float64 // pixels of a unit, across and down
	u       float32 // and for what has to keep its shape
	dx, dy  float32 // how far all of it is moved, so that no pixel is always lit
	x0, y0  float64 // where the page begins, when it is fitted in
}

// own is the face that is chosen for home or screensaver, laid out for this screen; nil when it is not one of those,
// or when it cannot be had.
func (s *Shell) own(was *drawn, id string) *drawn {
	f, version := s.Own.Face(id)
	if f == nil {
		return nil
	}
	key := id + version
	if was != nil && was.key == key && was.w == s.w && was.h == s.h {
		return was
	}
	d := &drawn{f: f, id: id, key: key, parts: f.Parts, pics: map[string]*image.RGBA{}, w: s.w, h: s.h}
	w, h, pw, ph := float64(s.w), float64(s.h), 1280., 800.
	if h > w && len(f.Tall) > 0 {
		d.parts, pw, ph = f.Tall, ph, pw
	}
	d.kx, d.ky = w/pw, h/ph
	k := min(d.kx, d.ky)
	if h > w && len(f.Tall) == 0 { // a wide page on an upright screen keeps its shape, in the middle
		d.kx, d.ky, d.y0 = k, k, (h-k*ph)/2
	}
	d.u = float32(k)
	return d
}

func (d *drawn) box(p *face.Part) (x, y, w, h float32) {
	x, y, w, h = float32(d.x0+p.At[0]*d.kx)+d.dx, float32(d.y0+p.At[1]*d.ky)+d.dy, float32(p.At[2]*d.kx), float32(p.At[3]*d.ky)
	if (p.Kind == "box" || p.Kind == "image") && (d.dx != 0 || d.dy != 0) { // what reaches the edge still does when all of it is moved
		const near = .5
		pw, ph, by := float64(d.w)/d.kx, (float64(d.h)-2*d.y0)/d.ky, 13*d.u
		if p.At[0] < near {
			x, w = x-by, w+by
		}
		if p.At[1] < near && d.y0 == 0 {
			y, h = y-by, h+by
		}
		if p.At[0]+p.At[2] > pw-near {
			w += by
		}
		if p.At[1]+p.At[3] > ph-near && d.y0 == 0 {
			h += by
		}
	}
	return x, y, w, h
}

// inked is a color of a face. At night, with warm colors, every other one turns into a warm one as bright.
func (s *Shell) inked(c string, other paint.Ink) paint.Ink {
	k := s.look
	switch c {
	case "":
		return other
	case "top":
		return k.top
	case "low":
		return k.low
	case "card":
		return k.card
	case "line":
		return k.line
	case "text":
		return k.text
	case "quiet":
		return k.dim
	case "accent":
		return k.accent
	case "on_accent":
		return k.on
	case "bad":
		return k.bad
	case "warm":
		return k.hot
	}
	is, _ := face.Ink(c)
	if s.reddened() {
		a := is.A
		is = paint.Mix(k.low, k.text, float32(math.Pow(bright([3]uint8{is.R, is.G, is.B}), .45)))
		is.A = a
	}
	return is
}

// reddened says whether the night's warm colors are up.
func (s *Shell) reddened() bool { return s.night && s.Set.Is("night.red") }

// word is what stands for a name in braces; "" when there is nothing to say.
func (s *Shell) word(name string) string {
	t, hour := s.time(), "3"
	if s.Set.Is("clock.24") {
		hour = "15"
	}
	wt := s.wet()
	today := func() *ha.Day {
		if wt == nil {
			return nil
		}
		return s.today(wt)
	}
	switch name {
	case "time":
		return t.Format(hour + ":04")
	case "hour":
		return t.Format(hour)
	case "minute":
		return t.Format("04")
	case "second":
		return t.Format("05")
	case "ampm":
		_, half := s.clockText()
		return half
	case "weekday", "day_short", "day", "month", "month_short", "month_number", "date", "year", "week":
		return s.dayWord(name, t)
	case "temp", "sky", "humidity", "wind":
		if wt == nil {
			return ""
		}
		switch name {
		case "temp":
			return degrees(wt.Temp)
		case "humidity":
			return fmt.Sprintf("%.0f%%", wt.Humidity)
		case "wind":
			return fmt.Sprintf("%.0f %s", wt.Wind, wt.WindUnit)
		}
		_, n := sky(wt.Sky)
		return n
	case "high", "low", "rain":
		d := today()
		if d == nil {
			return ""
		}
		switch name {
		case "high":
			return degrees(d.High)
		case "low":
			return degrees(d.Low)
		}
		return fmt.Sprintf("%.0f%%", d.Rain)
	case "event", "event_when":
		l := s.coming(1)
		if len(l) == 0 {
			return ""
		}
		if name == "event" {
			return l[0].Name
		}
		return s.soon(l[0])
	case "playing":
		if s.tuneful() {
			return s.Media.Title
		}
	case "timer":
		if len(s.Timers) > 0 {
			return left(s.Timers[0].left(s.now) + time.Second - 1)
		}
	case "timer_name":
		if len(s.Timers) > 0 {
			if n := s.Timers[0].Name; n != "" {
				return n
			}
			return "Timer"
		}
	case "battery":
		if s.Battery != nil && s.Battery.Percent >= 0 {
			return fmt.Sprintf("%d%%", s.Battery.Percent)
		}
	case "name":
		return s.Set.Str("device.name")
	}
	return ""
}

// dayWord is a word about the day, for those who want to see the date.
func (s *Shell) dayWord(name string, t time.Time) string {
	if !s.Set.Is("home.date") {
		return ""
	}
	switch name {
	case "weekday":
		return t.Format("Monday")
	case "day_short":
		return t.Format("Mon")
	case "day":
		return t.Format("2")
	case "month":
		return t.Format("January")
	case "month_short":
		return t.Format("Jan")
	case "month_number":
		return t.Format("01")
	case "date":
		return t.Format("Monday, January 2")
	case "year":
		return t.Format("2006")
	}
	_, n := t.ISOWeek()
	return strconv.Itoa(n)
}

// amount is a value from 0 to 1, and whether there is one.
func (s *Shell) amount(name string) (float64, bool) {
	t := s.time()
	sec := float64(t.Second())
	m := float64(t.Minute()) + sec/60
	hour := float64(t.Hour()) + m/60
	switch name {
	case "hour":
		return math.Mod(hour, 12) / 12, true
	case "hour24":
		return hour / 24, true
	case "minute":
		return m / 60, true
	case "second":
		return sec / 60, true
	case "sweep": // ten steps a second look smooth, and leave the processor alone
		return (sec + float64(t.Nanosecond()/1e8)/10) / 60, true
	case "week":
		return (float64((int(t.Weekday())+6)%7) + hour/24) / 7, true
	case "month":
		first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
		return float64(t.Sub(first)) / float64(first.AddDate(0, 1, 0).Sub(first)), true
	case "year":
		first := time.Date(t.Year(), 1, 1, 0, 0, 0, 0, t.Location())
		return float64(t.Sub(first)) / float64(first.AddDate(1, 0, 0).Sub(first)), true
	case "humidity":
		if wt := s.wet(); wt != nil {
			return wt.Humidity / 100, true
		}
	case "rain":
		if wt := s.wet(); wt != nil {
			if d := s.today(wt); d != nil {
				return d.Rain / 100, true
			}
		}
	case "battery":
		if s.Battery != nil && s.Battery.Percent >= 0 {
			return float64(s.Battery.Percent) / 100, true
		}
	case "timer":
		if len(s.Timers) > 0 {
			q := s.Timers[0]
			return q.left(s.now).Seconds() / max(q.Total.Seconds(), 1), true
		}
	}
	return 0, false
}

// tuneful says whether there is music, and somebody wants to see that on the home screen.
func (s *Shell) tuneful() bool {
	return (s.Media.Playing || s.Media.Paused) && s.Set.Is("home.playing")
}

// coming are the next events, when the calendar is to be seen on the home screen.
func (s *Shell) coming(most int) []ha.Event {
	if !s.Set.Is("home.calendar") {
		return nil
	}
	return s.next(most)
}

// shows says whether what a part waits for is so.
func (s *Shell) shows(when string) bool {
	if a, b, more := strings.Cut(when, "+"); more {
		return s.shows(a) && s.shows(b)
	}
	switch when {
	case "timer":
		return len(s.Timers) > 0
	case "event":
		return len(s.coming(1)) > 0
	case "playing":
		return s.tuneful()
	case "weather":
		return s.wet() != nil
	case "battery":
		return s.Battery != nil
	case "calendar":
		return s.Set.Is("home.calendar")
	case "no_calendar":
		return !s.Set.Is("home.calendar")
	case "no_weather":
		return s.wet() == nil
	case "date":
		return s.Set.Is("home.date")
	case "no_date":
		return !s.Set.Is("home.date")
	case "day":
		return !s.night
	case "night":
		return s.night
	}
	return true
}

// steady runs what draws a face. If that fails, the face is given up, and the device goes on with its own.
func (s *Shell) steady(id string, f func()) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("A face could not be drawn", "face", id, "why", r)
			s.Own.Spoil(id)
		}
	}()
	f()
}

// backdrop is what lies under everything, with the parts that never change on it.
func (s *Shell) ownBack(d *drawn, c *paint.Canvas, still []face.Part) {
	b := d.f.Background
	s.look.backdrop(c)
	switch {
	case b.Image != "":
		s.lay(d, c, b.Image, "fill", 0, 0, float32(d.w), float32(d.h))
	case len(b.Fade) == 2:
		c.Fade(c.Rect, paint.Mix(s.look.top, s.inked(b.Fade[0], s.look.top), 1), paint.Mix(s.look.low, s.inked(b.Fade[1], s.look.low), 1))
	case b.Color != "":
		c.Fill(c.Rect, s.inked(b.Color, s.look.low))
	}
	for i := range still {
		x, y, w, h := d.box(&still[i])
		s.ownPart(d, &still[i], c, x, y, w, h)
	}
}

// lay puts a picture into a box.
func (s *Shell) lay(d *drawn, c *paint.Canvas, name, fit string, x, y, w, h float32) {
	m := d.f.Pictures[name]
	if m == nil || w < 1 || h < 1 {
		return
	}
	mw, mh := float32(m.Rect.Dx()), float32(m.Rect.Dy())
	iw, ih := int(w+.5), int(h+.5)
	from := m.Rect
	if fit == "fill" { // the middle of it, as much as has the shape of the box
		k := min(mw/w, mh/h)
		cw, ch := max(int(w*k), 1), max(int(h*k), 1)
		from = image.Rect(0, 0, cw, ch).Add(image.Pt((m.Rect.Dx()-cw)/2, (m.Rect.Dy()-ch)/2))
	} else {
		k := min(w/mw, h/mh)
		iw, ih = max(int(mw*k+.5), 1), max(int(mh*k+.5), 1)
		x, y = x+(w-float32(iw))/2, y+(h-float32(ih))/2
	}
	red := s.reddened()
	key := fmt.Sprint(name, fit, iw, "x", ih, red)
	p := d.pics[key]
	if p == nil {
		p = image.NewRGBA(image.Rect(0, 0, iw, ih))
		xdraw.ApproxBiLinear.Scale(p, p.Rect, m, from, draw.Src, nil)
		if red {
			for i := 0; i+3 < len(p.Pix); i += 4 {
				l := (uint32(p.Pix[i])*54 + uint32(p.Pix[i+1])*183 + uint32(p.Pix[i+2])*19) >> 8
				p.Pix[i], p.Pix[i+1], p.Pix[i+2] = uint8(l*7/10), uint8(l*4/10), uint8(l*3/10)
			}
		}
		if len(d.pics) > 12 {
			clear(d.pics)
		}
		d.pics[key] = p
	}
	to := p.Rect.Add(image.Pt(int(x+.5), int(y+.5))).Intersect(c.Clip)
	draw.Draw(c.RGBA, to, p, to.Min.Sub(image.Pt(int(x+.5), int(y+.5))), draw.Over)
}

// ownParts are the parts of a face that change, and how many of the first ones do not.
func (s *Shell) ownParts(d *drawn, home bool) (parts []part, still int) {
	for still < len(d.parts) && d.parts[still].Still() {
		still++
	}
	for i := still; i < len(d.parts); i++ {
		p := &d.parts[i]
		if p.Off || !s.shows(p.When) {
			continue
		}
		id, key := "own"+strconv.Itoa(i), p.When
		x, y, w, h := d.box(p)
		switch p.Kind {
		case "text":
			t := face.Fill(p.Text, s.word)
			if t == "" {
				continue
			}
			key += t
		case "clock":
			key += s.clockKey(p.Style)
		case "hand", "ring", "bar":
			v, ok := s.amount(p.Value)
			if !ok {
				continue
			}
			key += strconv.FormatFloat(v, 'f', 4, 64)
		case "icon":
			if p.Icon == "{sky}" {
				if s.wet() == nil {
					continue
				}
				key += s.wet().Sky
			}
		case "events":
			if s.Agenda == nil && !home || !s.Set.Is("home.calendar") {
				continue
			}
			from := midnight(s.time())
			if p.From > 0 {
				from = from.AddDate(0, 0, 1)
			}
			q := s.agenda(id, from, x, y, w, h, 26*d.u*max(float32(p.Size)/26, .5), p.Count == 1, p.Align == "middle")
			if !home {
				q.tap = nil
			}
			parts = append(parts, q)
			continue
		case "week":
			if s.Agenda == nil || !s.Set.Is("home.calendar") {
				continue
			}
			key += s.agendaKey() + daysKey(s.forecastDays(7))
		case "weather":
			q, ok := s.sky(x+w/2, y+h/2, w)
			if !ok {
				continue
			}
			if q.id = id; !home {
				q.tap = nil
			}
			parts = append(parts, q)
			continue
		case "forecast":
			if s.wet() == nil {
				continue
			}
			q := s.forecast(x, y, w, h)
			if q.id = id; !home {
				q.tap = nil
			}
			parts = append(parts, q)
			continue
		case "days":
			if len(s.forecastDays(1)) == 0 {
				continue
			}
			q := s.daysCard(x, y, w, h)
			q.id = id
			if !home {
				q.tap = nil
			}
			parts = append(parts, q)
			continue
		}
		r := s.box(x, y, w, h)
		if p.Kind == "line" { // it may go up, and is as thick as it is
			r = s.box(min(x, x+w), min(y, y+h), float32(math.Abs(float64(w))), float32(math.Abs(float64(h)))).Inset(-int(float32(p.Wide)*d.u) - 2)
		} else if p.Kind == "text" || p.Kind == "clock" { // letters reach out a little
			r = r.Inset(-int(6 * d.u))
		}
		one := part{id: id, r: r.Intersect(image.Rect(0, 0, d.w, d.h)), key: key, draw: func(c *paint.Canvas) { s.steady(d.id, func() { s.ownPart(d, p, c, x, y, w, h) }) }}
		if home && p.Opens != "" {
			one.tap = func() { s.Show(p.Opens) }
			one = s.touchable(one, x, y, w, h)
		}
		parts = append(parts, one)
	}
	return parts, still
}

// ownPart draws one part into its box.
func (s *Shell) ownPart(d *drawn, p *face.Part, c *paint.Canvas, x, y, w, h float32) {
	k, u := s.look, d.u
	cx, cy, r := x+w/2, y+h/2, min(w, h)/2
	wide := float32(p.Wide) * u
	thick := func(other float32) float32 {
		if wide > 0 {
			return wide
		}
		return other * u
	}
	turned := func(v float64) (sn, cs float32) {
		return float32(math.Sin(v * 2 * math.Pi)), float32(math.Cos(v * 2 * math.Pi))
	}
	switch p.Kind {
	case "text":
		t := face.Fill(p.Text, s.word)
		if p.Caps {
			t = strings.ToUpper(t)
		}
		f, size, col := d.f.Typed[p.Font], float32(p.Size)*u, s.inked(p.Color, k.text)
		at, tx := float32(.5), cx
		switch p.Align {
		case "left":
			at, tx = 0, x
		case "right":
			at, tx = 1, x+w
		}
		if p.Lines > 1 {
			lines := paint.Wrap(f, size, t, w, p.Lines)
			c.Block(f, size, lines, tx, cy, at, size*1.3, col)
			return
		}
		wide := func() float32 {
			if p.Digits {
				return paint.Digit(f, size, t)
			}
			return paint.Width(f, size, t)
		}
		if n := wide(); n > w { // what is too long gets smaller, and is never cut
			size *= w / n
		}
		if p.Digits {
			c.Digits(f, size, t, tx, cy, at, col)
		} else {
			c.Text(f, size, t, tx, cy, at, col)
		}
	case "clock":
		k.text, k.accent = s.inked(p.Color, k.text), s.inked(p.Accent, k.accent)
		if p.Color != "" {
			k.dim = k.text.At(.7)
		}
		high := map[string]float32{"dial": 1, "words": .64}[p.Style]
		if high == 0 {
			high = .29
		}
		s.clockFace(c, p.Style, cx, cy, min(w/1.04, h/high), k)
	case "hand":
		v, _ := s.amount(p.Value)
		sn, cs := turned(v)
		long, back := r*float32(p.Long), r*float32(p.Back)
		if long == 0 {
			long = r
		}
		t := thick(8)
		long, back = max(long-t/2, 1), max(back-t/2, 0)
		c.Line(cx-sn*back, cy+cs*back, cx+sn*long, cy-cs*long, t, s.inked(p.Color, k.text))
	case "ring":
		v, _ := s.amount(p.Value)
		from, to := float32(p.From), float32(p.To)
		if from == to {
			to = from + 360
		}
		t := thick(14)
		c.Arc(cx, cy, r-t/2, t, from, to, s.inked(p.Accent, k.text.At(.12)))
		if v > 0 {
			c.Arc(cx, cy, r-t/2, t, from, from+(to-from)*float32(min(v, 1)), s.inked(p.Color, k.accent))
		}
	case "bar":
		v, _ := s.amount(p.Value)
		n := float32(min(max(v, 0), 1))
		round := min(float32(p.Round)*u, r)
		if p.Round == 0 {
			round = r
		}
		c.Round(x, y, w, h, round, s.inked(p.Accent, k.text.At(.12)))
		if w >= h {
			c.Round(x, y, max(w*n, min(2*round, w)), h, round, s.inked(p.Color, k.accent))
		} else {
			long := max(h*n, min(2*round, h))
			c.Round(x, y+h-long, w, long, round, s.inked(p.Color, k.accent))
		}
	case "marks":
		n := p.Count
		if n == 0 {
			n = 60
		}
		long := r * float32(p.Long)
		if long == 0 {
			long = r * .08
		}
		t := thick(3)
		for i := range n {
			sn, cs := turned(float64(i) / float64(n))
			c.Line(cx+sn*(r-t/2), cy-cs*(r-t/2), cx+sn*max(r-long, 0), cy-cs*max(r-long, 0), t, s.inked(p.Color, k.dim))
		}
	case "box":
		round := min(float32(p.Round)*u, r)
		if p.Color != "" || p.Accent == "" {
			c.Round(x, y, w, h, round, s.inked(p.Color, k.card))
		}
		if p.Accent != "" {
			c.Edge(x, y, w, h, round, thick(2), s.inked(p.Accent, k.line))
		}
	case "circle":
		if p.Color != "" || p.Accent == "" {
			c.Disc(cx, cy, r, s.inked(p.Color, k.card))
		}
		if p.Accent != "" {
			c.Edge(cx-r, cy-r, 2*r, 2*r, r, thick(2), s.inked(p.Accent, k.line))
		}
	case "line":
		c.Line(x, y, x+w, y+h, thick(2), s.inked(p.Color, k.line))
	case "icon":
		name := p.Icon
		if name == "{sky}" {
			name, _ = sky(s.wet().Sky)
		}
		c.Icon(name, cx, cy, 2*r, s.inked(p.Color, k.accent))
	case "week":
		if days := s.forecastDays(7); len(days) > 0 && w >= h {
			y, h = y+46*s.u, h-46*s.u
			s.overWeek(c, days, x, y, w, h)
		} else if len(days) > 0 {
			w -= 92 * s.u
			s.overWeek(c, days, x, y, w, h)
		}
		s.week(c, midnight(s.time()), x, y, w, h, k)
	case "image":
		s.lay(d, c, p.Image, p.Fit, x, y, w, h)
	}
}

// ownHome is the home screen as a face draws it. Timers, music and what Igor has to say lie on top of it, at the
// lower edge, for they have to be there whatever somebody draws.
func (s *Shell) ownHome(d *drawn) (dirty []image.Rectangle) {
	s.steady(d.id, func() {
		parts, still := s.ownParts(d, true)
		was := s.look
		card := was.card // nothing of the face shows through what lies on it
		if a := card.A; a < 1 {
			card.A = 1
			card = paint.Mix(was.low, card, a)
		}
		s.look.card = card
		low, _ := s.low(d.f.Next)
		for i := range low {
			if p := &low[i]; p.id == "hint" {
				say, r := p.draw, p.r
				p.draw = func(c *paint.Canvas) {
					c.Round(float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()), 26*s.u, card)
					say(c)
				}
			}
		}
		if c := d.f.Signs; c != "" {
			s.look.dim = s.inked(c, was.dim)
			s.look.accent, s.look.text = s.look.dim, s.look.dim
		}
		parts = append(append(parts, low...), s.signs(), s.dots())
		s.look = was
		dirty = s.home.show(s.w, s.h, s.lookName+" "+d.key, func(c *paint.Canvas) { s.ownBack(d, c, d.parts[:still]) }, parts)
	})
	return dirty
}

// ownSaver is a face as a screensaver. Every minute it stands a little elsewhere.
type ownSaver struct {
	id string
	d  *drawn
	v  view
	in *clockSaver // when the face cannot be had
}

func (p *ownSaver) draw(s *Shell, c *paint.Canvas, first bool) (dirty []image.Rectangle, again time.Duration) {
	p.d = s.own(p.d, p.id)
	done := false
	if p.d != nil {
		s.steady(p.id, func() {
			n := float64(s.time().Unix() / 60)
			p.d.dx, p.d.dy = float32(math.Round(math.Sin(n*.7)*12*float64(p.d.u))), float32(math.Round(math.Cos(n*.9)*12*float64(p.d.u)))
			parts, still := s.ownParts(p.d, false)
			if first {
				p.v.lose()
			}
			dirty = p.v.show(s.w, s.h, fmt.Sprint(s.lookName, p.d.key, p.d.dx, p.d.dy), func(c *paint.Canvas) { s.ownBack(p.d, c, p.d.parts[:still]) }, parts)
			for _, r := range dirty {
				c.In(r).Copy(p.v.out.RGBA, 0, 0)
			}
			done = true
		})
	}
	if f, _ := s.Own.Face(p.id); done && f != nil {
		return dirty, 50 * time.Millisecond
	}
	if p.in == nil {
		p.in, first = &clockSaver{}, true
	}
	return p.in.draw(s, c, first)
}

// themed is a theme as the look of everything.
func themed(t *face.Theme) look {
	k := dusk(0, 0, 0, 0)
	if t.Light {
		k = lookOf("light", [3]uint8{})
	}
	for name, to := range map[string]*paint.Ink{"top": &k.top, "low": &k.low, "card": &k.card, "line": &k.line, "text": &k.text, "quiet": &k.dim,
		"accent": &k.accent, "on_accent": &k.on, "bad": &k.bad, "warm": &k.hot} {
		if c, ok := face.Ink(t.Colors[name]); ok {
			*to = c
		}
	}
	return k
}

// plansOwn says whether a face that is chosen shows events.
func (s *Shell) plansOwn() bool {
	for _, k := range []string{"home.style", "saver.kind", "night.saver"} {
		if f, _ := s.Own.Face(s.Set.Str(k)); f != nil && f.Wants() {
			return true
		}
	}
	return false
}
