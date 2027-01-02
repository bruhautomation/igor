package ui

import (
	"fmt"
	"image"
	"math"
	"strings"
	"time"

	"github.com/bruhautomation/igor/internal/ha"
	"github.com/bruhautomation/igor/internal/hw"
	"github.com/bruhautomation/igor/internal/paint"
)

const (
	plain = paint.Regular
	bold  = paint.Bold
)

func (s *Shell) box(x, y, w, h float32) image.Rectangle { return paint.Box(x, y, w, h) }

func (s *Shell) time() time.Time { return s.now.In(s.Zone) }

// clockText is the time, and AM or PM when that belongs to it.
func (s *Shell) clockText() (string, string) {
	t := s.time()
	if s.Set.Is("clock.24") {
		return t.Format("15:04"), ""
	}
	return t.Format("3:04"), t.Format("PM")
}

var numbers = strings.Fields("twelve one two three four five six seven eight nine ten eleven twelve")

// inWords says the time as a person would.
func inWords(t time.Time) [2]string {
	h, m := t.Hour()%12, (t.Minute()+2)/5
	if m >= 7 {
		h++
	}
	hour := numbers[h%12]
	switch m {
	case 0, 12:
		return [2]string{hour, "o'clock"}
	case 3, 9:
		return [2]string{map[int]string{3: "quarter past", 9: "quarter to"}[m], hour}
	case 6:
		return [2]string{"half past", hour}
	}
	n := map[int]string{1: "five", 2: "ten", 4: "twenty", 5: "twenty-five"}
	if m < 6 {
		return [2]string{n[m] + " past", hour}
	}
	return [2]string{n[12-m] + " to", hour}
}

// clockFace draws the time around a middle, in a box about size wide and .46 of that high; a dial is
// round and as high as that box is wide.
func (s *Shell) clockFace(c *paint.Canvas, kind string, cx, cy, size float32, k look) {
	t := s.time()
	switch kind {
	case "dial":
		r := size / 2
		c.Disc(cx, cy, r, k.text.At(.045))
		c.Edge(cx-r, cy-r, 2*r, 2*r, r, size*.006, k.text.At(.22))
		for i := range 60 {
			a := float64(i) * math.Pi / 30
			sn, cs := float32(math.Sin(a)), float32(math.Cos(a))
			long, wide, col := r*.035, r*.012, k.dim.At(.6)
			if i%5 == 0 {
				long, wide, col = r*.10, r*.026, k.text.At(.9)
			}
			c.Line(cx+sn*r*.90, cy-cs*r*.90, cx+sn*(r*.90-long), cy-cs*(r*.90-long), wide, col)
		}
		hand := func(turn float64, long, back, wide float32, col paint.Ink) {
			sn, cs := float32(math.Sin(turn*2*math.Pi)), float32(math.Cos(turn*2*math.Pi))
			c.Line(cx-sn*r*back, cy+cs*r*back, cx+sn*r*long, cy-cs*r*long, r*wide, col)
		}
		m := float64(t.Minute()) + float64(t.Second())/60
		hand((float64(t.Hour()%12)+m/60)/12, .50, .06, .058, k.text)
		hand(m/60, .76, .08, .040, k.text)
		hand(float64(t.Second())/60, .82, .16, .014, k.accent)
		c.Disc(cx, cy, r*.05, k.accent)
		c.Disc(cx, cy, r*.02, k.low)
	case "words":
		w := inWords(t)
		sz := size * .20
		for paint.Width(plain, sz, w[0]) > size*1.02 {
			sz *= .95
		}
		c.Text(plain, size*.075, "It is", cx, cy-sz*1.28, .5, k.dim)
		c.Text(plain, sz, w[0], cx, cy-sz*.36, .5, k.text)
		c.Text(plain, sz, w[1], cx, cy+sz*.78, .5, k.accent)
	default:
		now, half := s.clockText()
		// as large as five signs fit, so that it does not jump at ten o'clock
		sz := size * .40
		room := size * 1.04
		if half != "" {
			room = size * .90
		}
		sz *= room / paint.Digit(plain, sz, "00:00")
		x := cx
		if half != "" {
			x -= size * .06
		}
		wide := c.Digits(plain, sz, now, x, cy, .5, k.text)
		if half != "" {
			c.Text(plain, sz*.17, half, x+wide/2+sz*.05, cy-sz*.27, 0, k.accent)
		}
	}
}

func (s *Shell) clockKey(kind string) string {
	a, b := s.clockText()
	if kind == "dial" {
		return s.time().Format("15:04:05")
	}
	return kind + a + b
}

var skies = map[string][2]string{
	"clear-night": {"moon", "Clear"}, "cloudy": {"cloud", "Cloudy"}, "exceptional": {"wind", "Unusual"}, "fog": {"fog", "Fog"},
	"hail": {"snow", "Hail"}, "lightning": {"storm", "Lightning"}, "lightning-rainy": {"storm", "Thunderstorm"}, "partlycloudy": {"partly", "Partly cloudy"},
	"pouring": {"rain", "Pouring"}, "rainy": {"rain", "Rain"}, "snowy": {"snow", "Snow"}, "snowy-rainy": {"snow", "Sleet"},
	"sunny": {"sun", "Sunny"}, "windy": {"wind", "Windy"}, "windy-variant": {"wind", "Windy"},
}

func sky(s string) (icon, name string) {
	if v, ok := skies[s]; ok {
		return v[0], v[1]
	}
	return "cloud", ""
}

func degrees(v float64) string { return fmt.Sprintf("%.0f°", v) }

// today is the first day of the forecast that is not over.
func (s *Shell) today(w *ha.Weather) *ha.Day {
	for i := range w.Days {
		if d := w.Days[i].At.In(s.Zone); d.YearDay() == s.time().YearDay() {
			return &w.Days[i]
		}
	}
	return nil
}

func left(d time.Duration) string {
	d = max(d, 0).Round(time.Second)
	h, m, sec := int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, sec)
	}
	return fmt.Sprintf("%d:%02d", m, sec)
}

func (t Timer) left(now time.Time) time.Duration {
	if t.Held {
		return t.Left
	}
	return max(t.Ends.Sub(now), 0)
}

// drawHome is the page everything goes back to, in the style that was chosen: see styles.go.
func (s *Shell) drawHome() []image.Rectangle {
	if s.faced = s.own(s.faced, s.Set.Str("home.style")); s.faced != nil {
		return s.ownHome(s.faced)
	}
	style := s.style()
	parts := append(styles[style](s), s.signs(), s.dots())
	return s.home.show(s.w, s.h, s.lookName+" "+style, s.look.backdrop, parts)
}

// onlyClock is the time in the middle, with the day and the weather below it.
func (s *Shell) onlyClock() []part {
	u, w, h := s.u, float32(s.w), float32(s.h)
	face := s.Set.Str("clock.face")
	// where things go: one column, the time first
	cx, cy, size := w/2, h*.335, 860*u
	dateY, infoY, cardY := h*.60, h*.70, h-150*u
	if !s.wide() {
		cy, size = h*.33, 660*u
		dateY, infoY, cardY = h*.455, h*.525, h-170*u
	}
	switch {
	case face == "dial" && s.wide():
		size, cy, dateY, infoY = 380*u, h*.325, h*.655, h*.735
	case face == "dial":
		size, cy, dateY, infoY = 480*u, h*.30, h*.535, h*.60
	case face == "words" && s.wide():
		size = 700 * u
		dateY, infoY = h*.635, h*.725
	case face == "words":
		dateY, infoY = h*.51, h*.575
	}
	// It fills the glass already: what is drawn larger than usual leaves the time as it is.
	size, infoY = size*min(1, min(w, h)/(720*u)), max(infoY, dateY+66*u)
	// What is turned off leaves no gap: the rest moves together, and down into the middle.
	gap, date := infoY-dateY, s.Set.Is("home.date")
	if !date {
		cy, infoY = cy+gap/2, dateY+gap/2
	}
	if s.wet() == nil {
		cy, dateY = cy+gap/2, dateY+gap/2
	}
	parts := []part{s.timed(face, cx, cy, size)}
	if date {
		parts = append(parts, s.dated(cx, dateY, 600*u))
	}
	if p, ok := s.sky(cx, infoY, 600*u); ok {
		parts = append(parts, p)
	}
	low, _ := s.dock(cardY, true, true)
	return append(parts, low...)
}

// timed is the time around a middle.
func (s *Shell) timed(face string, cx, cy, size float32) part {
	tall := size*.5 + 20*s.u
	if face == "dial" {
		tall = size + 16*s.u
	} else if face == "words" {
		tall = size * .74
	}
	k := s.look
	return part{id: "clock", r: s.box(cx-size*.56, cy-tall/2, size*1.12, tall), key: s.clockKey(face), draw: func(c *paint.Canvas) { s.clockFace(c, face, cx, cy, size, k) }}
}

// dated is the day. It opens the calendar.
func (s *Shell) dated(cx, y, room float32) part {
	k, u, date := s.look, s.u, s.time().Format("Monday, January 2")
	size := 34 * u
	if tw := paint.Width(plain, size, date); tw > room {
		size *= room / tw
	}
	wide := min(max(paint.Width(plain, size, date)+60*u, 320*u), 600*u)
	return part{id: "date", r: s.box(cx-wide/2, y-30*u, wide, 60*u), key: date + s.lit("date"), tap: func() { s.Show("calendar") }, draw: func(c *paint.Canvas) {
		if s.isLit("date") {
			tw := paint.Width(plain, size, date) + 56*u
			c.Round(cx-tw/2, y-29*u, tw, 58*u, 29*u, s.press_(k.card, "date"))
		}
		c.Text(plain, size, date, cx, y, .5, k.dim)
	}}
}

// sky is the weather now in a line. It opens the forecast.
func (s *Shell) sky(cx, y, room float32) (part, bool) {
	wt := s.wet()
	if wt == nil {
		return part{}, false
	}
	k, u := s.look, s.u
	icon, name := sky(wt.Sky)
	line := name
	if d := s.today(wt); d != nil {
		line += fmt.Sprintf("   %s / %s", degrees(d.High), degrees(d.Low))
	}
	temp, f := degrees(wt.Temp), float32(1)
	wide := func() float32 {
		return 58*u*f + paint.Width(plain, 40*u*f, temp) + 22*u*f + paint.Width(plain, 27*u*f, line)
	}
	if n := wide(); n > room {
		f = room / n
	}
	pill := wide() + 56*u
	return s.touchable(part{id: "weather", r: s.box(cx-room/2, y-40*u, room, 80*u), key: icon + temp + line, tap: func() { s.Show("weather") }, draw: func(c *paint.Canvas) {
		tw, x := paint.Width(plain, 40*u*f, temp), cx-wide()/2
		c.Icon(icon, x+22*u*f, y, 42*u*f, k.accent)
		c.Text(plain, 40*u*f, temp, x+58*u*f, y, 0, k.text)
		c.Text(plain, 27*u*f, line, x+58*u*f+tw+22*u*f, y, 0, k.dim)
	}}, cx-pill/2, y-34*u, pill, 68*u), true
}

// wet is the weather, when there is any to show.
func (s *Shell) wet() *ha.Weather {
	if s.Weather == nil || !s.Set.Is("weather.on") || s.Weather.Sky == "" {
		return nil
	}
	return s.Weather
}

// drawBattery is a battery that is as full as it says, wide from end to end, around a middle.
func (s *Shell) drawBattery(c *paint.Canvas, b *hw.Battery, cx, cy, wide float32, k, full paint.Ink) {
	tall, line := wide*.5, max(wide*.05, 1.5)
	body := wide * .92
	x, y := cx-wide/2, cy-tall/2
	c.Edge(x, y, body, tall, tall*.28, line, k)
	c.Round(x+body+line*.6, cy-tall*.17, wide*.05, tall*.34, wide*.025, k)
	in := line * 2
	if b.Percent > 0 {
		c.Round(x+in, y+in, max((body-2*in)*float32(min(b.Percent, 100))/100, tall*.2), tall-2*in, tall*.14, full)
	}
	if b.Charging { // a bolt through the middle of it, set off from what is under it
		m := x + body/2
		bolt := [][2]float32{{m + tall*.16, cy - tall*.40}, {m - tall*.18, cy + tall*.06}, {m + tall*.18, cy - tall*.06}, {m - tall*.16, cy + tall*.40}}
		c.Lines(bolt, tall*.30, s.look.low)
		c.Lines(bolt, tall*.12, s.look.text)
	}
}

// empty is a battery that is in use and nearly empty.
func (s *Shell) empty() bool {
	b := s.Battery
	return b != nil && !b.Plugged && b.Percent >= 0 && b.Percent < 20
}

// charge is how the battery shows in the corner: drawn, in words, or both, and how much room that takes.
func (s *Shell) charge() (cell bool, say string, wide float32) {
	b, how := s.Battery, s.Set.Str("battery.show")
	if b == nil || b.Percent < 0 && how != "icon" || how == "low" && !s.empty() {
		return
	}
	if cell = how != "percent"; cell {
		wide = 58 * s.u
	}
	if how != "icon" {
		say = fmt.Sprintf("%d%%", b.Percent)
		wide += paint.Width(plain, 26*s.u, say) + 14*s.u
	}
	return
}

// signed are the marks in the corner of what is off.
func (s *Shell) signed() (signs []string) {
	if s.Set.Is("voice.mute") {
		signs = append(signs, "micoff")
	}
	if s.NoNetwork {
		signs = append(signs, "wifioff")
	}
	return signs
}

// signsWide is the room the corner takes, or 0 when nothing is in it.
func (s *Shell) signsWide() float32 {
	_, _, wide := s.charge()
	return wide + float32(len(s.signed()))*52*s.u
}

func (s *Shell) signs() part {
	k, u, w, signs := s.look, s.u, float32(s.w), s.signed()
	cell, say, wide := s.charge()
	key := fmt.Sprint(signs, cell, say, s.empty())
	if cell {
		key += fmt.Sprint(s.Battery.Percent, s.Battery.Charging)
	}
	return part{id: "signs", r: s.box(w-300*u, 24*u, 264*u, 54*u), key: key, draw: func(c *paint.Canvas) {
		x, col := w-44*u, k.dim
		if s.empty() {
			col = k.hot
		}
		if cell {
			s.drawBattery(c, s.Battery, x-22*u, 51*u, 44*u, col, col)
			x -= 58 * u
		}
		if say != "" {
			c.Text(plain, 26*u, say, x, 51*u, 1, col)
		}
		x = w - 62*u - wide
		for _, n := range signs {
			c.Icon(n, x, 51*u, 34*u, k.hot)
			x -= 52 * u
		}
	}}
}

// dock is the lower edge: what runs and what plays, or a word on what to do. events has it tell of what is
// next too, and talk how to speak to it. It answers where it begins, which is the end when it is empty.
func (s *Shell) dock(cardY float32, events, talk bool) (parts []part, top float32) {
	k, u, w := s.look, s.u, float32(s.w)
	add := func(p part) { parts = append(parts, p) }
	type card struct {
		id, icon, title, line string
		tap                   func()
		icon2                 string
		tap2                  func()
		done                  float32
		color                 string // of the calendar it is from
	}
	var cards []card
	for i, t := range s.Timers {
		name := t.Name
		if name == "" {
			name = "Timer"
		}
		d := t.left(s.now)
		cards = append(cards, card{id: fmt.Sprint("timer", i), icon: "timer", title: left(d + time.Second - 1), line: name, done: float32(1 - d.Seconds()/max(t.Total.Seconds(), 1))})
	}
	if m := s.Media; s.tuneful() {
		title := m.Title
		if title == "" {
			title = "Playing"
		}
		icon, line, to := "pause", "Playing", "pause"
		if m.Paused {
			icon, line, to = "play", "Paused", "play"
		}
		cards = append(cards, card{id: "media", icon: icon, title: title, line: line, tap: func() { s.Do.Music(to) }, icon2: "stop", tap2: func() { s.Do.Music("stop") }})
	}
	most := 3
	if !s.wide() {
		most = 2
	}
	if len(cards) > most {
		cards = cards[:most]
	}
	if events && s.House {
		for i, e := range s.coming(most - len(cards)) {
			cards = append(cards, card{id: fmt.Sprint("event", i), icon: "calendar", title: e.Name, line: s.soon(e), color: e.Color, tap: func() { s.Show("calendar") }})
		}
	}
	if top = cardY; len(cards) == 0 {
		hint := ""
		switch {
		case !s.House && !s.Paired:
			hint = "Open Home Assistant: it has found “" + s.Set.Str("device.name") + "”. Add it there."
		case !s.House:
			hint = "Waiting for Home Assistant"
		case !talk:
			return nil, float32(s.h) - 48*u
		case s.Phrase != "" && !s.Set.Is("voice.mute"):
			hint = "Say “" + s.Phrase + "”"
			if s.Set.Str("gesture.tap") == "talk" {
				hint = "Tap, or say “" + s.Phrase + "”"
			}
		case s.Set.Is("voice.mute"):
			hint = "The microphone is off"
		}
		add(part{id: "hint", r: s.box(40*u, cardY+12*u, w-80*u, 76*u), key: hint, draw: func(c *paint.Canvas) {
			lines := paint.Wrap(plain, 27*u, hint, w-120*u, 2)
			c.Block(plain, 27*u, lines, w/2, cardY+50*u, .5, 36*u, k.dim)
		}})
	} else {
		gap := 18 * u
		cw := min((w-88*u-gap*float32(len(cards)-1))/float32(len(cards)), 470*u)
		x := (w - cw*float32(len(cards)) - gap*float32(len(cards)-1)) / 2
		if !s.wide() { // one above the other
			cw = w - 88*u
			x = 44 * u
			cardY -= 114 * u * float32(len(cards)-1)
		}
		top = cardY
		nextY := cardY
		for _, cd := range cards {
			cd, x0, cardY := cd, x, nextY
			add(part{id: cd.id, r: s.box(x0, cardY, cw, 96*u), key: cd.icon + cd.title + cd.line + cd.color + s.lit(cd.id), tap: cd.tap, draw: func(c *paint.Canvas) {
				c.Round(x0, cardY, cw, 96*u, 26*u, s.press_(k.card, cd.id))
				c.Edge(x0, cardY, cw, 96*u, 26*u, 1.5*u, k.line)
				left := 96 * u
				if cd.color != "" {
					left = 48 * u
					c.Round(x0+24*u, cardY+24*u, 7*u, 48*u, 3.5*u, s.tint(cd.color, k))
				} else if cd.id != "media" {
					c.Arc(x0+50*u, cardY+48*u, 28*u, 5*u, 0, 360, k.text.At(.14))
					c.Arc(x0+50*u, cardY+48*u, 28*u, 5*u, 0, 360*cd.done, k.accent)
					c.Icon(cd.icon, x0+50*u, cardY+48*u, 30*u, k.text)
				} else {
					c.Disc(x0+50*u, cardY+48*u, 30*u, k.accent)
					c.Icon(cd.icon, x0+50*u, cardY+48*u, 34*u, k.on)
				}
				room := cw - left - 24*u
				if cd.icon2 != "" {
					room -= 64 * u
				}
				c.Text(bold, 31*u, paint.Fit(bold, 31*u, cd.title, room), x0+left, cardY+34*u, 0, k.text)
				c.Text(plain, 23*u, paint.Fit(plain, 23*u, cd.line, room), x0+left, cardY+67*u, 0, k.dim)
			}})
			if cd.icon2 != "" {
				bx := x0 + cw - 76*u
				add(part{id: cd.id + "2", r: s.box(bx, cardY+16*u, 64*u, 64*u), key: s.lit(cd.id + "2"), tap: cd.tap2, draw: func(c *paint.Canvas) {
					c.Disc(bx+32*u, cardY+48*u, 28*u, s.press_(k.text.At(.10), cd.id+"2"))
					c.Icon(cd.icon2, bx+32*u, cardY+48*u, 28*u, k.text)
				}})
			}
			if s.wide() {
				x += cw + gap
			} else {
				nextY += 114 * u
			}
		}
	}
	return parts, top
}

// dots say which page this is.
func (s *Shell) dots() part {
	n, at, k, u := len(s.pages), int(math.Round(s.strip.v)), s.look, s.u
	if n < 2 {
		n = 0
	}
	x0, y := float32(s.w)/2-float32(n-1)*13*u, float32(s.h)-24*u
	return part{id: "dots", r: s.box(x0-20*u, y-10*u, float32(n)*26*u+20*u, 20*u), key: fmt.Sprint(n, at), draw: func(c *paint.Canvas) {
		for i := range n {
			x := x0 + float32(i)*26*u
			if i == at {
				c.Round(x-10*u, y-4*u, 20*u, 8*u, 4*u, k.accent)
			} else {
				c.Disc(x, y, 4*u, k.text.At(.28))
			}
		}
	}}
}

// isLit says whether a finger is on a part, or tapped it a moment ago.
func (s *Shell) isLit(id string) bool {
	return s.pressed == id || s.touchedAt.id == id && s.now.Before(s.touchedAt.till)
}

// touchable is a part that lights up where it is touched, x to y+h: a card appears under it.
func (s *Shell) touchable(p part, x, y, w, h float32) part {
	k, u, draw, id := s.look, s.u, p.draw, p.id
	x1, y1 := min(x+w, float32(s.w)-6*u), min(y+h, float32(s.h)-6*u)
	x, y = max(x, 6*u), max(y, 6*u)
	w, h = x1-x, y1-y
	p.key += s.lit(id)
	p.r = p.r.Union(s.box(x, y, w, h))
	p.draw = func(c *paint.Canvas) {
		if s.isLit(id) {
			on := k.card
			on.A = min(on.A*1.7+.02, 1) // a large one need not be as bright as a key
			c.Round(x, y, w, h, min(26*u, h/2), on)
		}
		if draw != nil {
			draw(c)
		}
	}
	return p
}

// lit goes into a part's key: whether a finger is on it.
func (s *Shell) lit(id string) string {
	if s.isLit(id) {
		return "+"
	}
	return ""
}

func (s *Shell) press_(k paint.Ink, id string) paint.Ink {
	if s.isLit(id) {
		k.A = min(k.A*2.4+.04, 1)
	}
	return k
}

func (s *Shell) drawWeather() []image.Rectangle {
	k, u, w, h := s.look, s.u, float32(s.w), float32(s.h)
	wt := s.Weather
	var parts []part
	key := fmt.Sprint(s.lookName, s.strip.to)
	if wt != nil {
		key += fmt.Sprint(wt.Sky, wt.Temp, len(wt.Days), len(wt.Hours), s.time().Format("0215"))
	}
	back := func(c *paint.Canvas) {
		k.backdrop(c)
		if wt == nil {
			return
		}
		icon, name := sky(wt.Sky)
		mx, my := w*.24, h*.30
		if !s.wide() {
			mx, my = w*.5, h*.17
		}
		c.Icon(icon, mx-105*u, my, 170*u, k.accent)
		c.Text(plain, 118*u, degrees(wt.Temp), mx+10*u, my-6*u, 0, k.text)
		c.Text(plain, 38*u, name, mx, my+118*u, .5, k.text)
		line := fmt.Sprintf("Humidity %.0f%%   Wind %.0f %s", wt.Humidity, wt.Wind, wt.WindUnit)
		c.Text(plain, 25*u, line, mx, my+166*u, .5, k.dim)

		// the next hours, as a line that goes up and down
		var hours []ha.Hour
		for _, x := range wt.Hours {
			if x.At.After(s.now.Add(-30*time.Minute)) && len(hours) < 13 {
				hours = append(hours, x)
			}
		}
		x0, x1, y0, tall := w*.50, w-76*u, h*.12, h*.36
		if !s.wide() {
			x0, x1, y0, tall = 76*u, w-76*u, h*.36, h*.20
		}
		if len(hours) > 2 {
			lo, hi := 1e9, -1e9
			for _, x := range hours {
				lo, hi = min(lo, x.Temp), max(hi, x.Temp)
			}
			span := max(hi-lo, 6)
			var pts [][2]float32
			for i, x := range hours {
				px := x0 + (x1-x0)*float32(i)/float32(len(hours)-1)
				py := y0 + 58*u + (tall-150*u)*float32(1-(x.Temp-lo)/span)
				pts = append(pts, [2]float32{px, py})
			}
			for i, p := range pts {
				if x := hours[i]; i%3 == 0 {
					c.Line(p[0], p[1], p[0], y0+tall-72*u, 1.5*u, k.text.At(.10))
					c.Text(bold, 28*u, degrees(x.Temp), p[0], p[1]-34*u, .5, k.text)
					f := "3 PM"
					if s.Set.Is("clock.24") {
						f = "15:04"
					}
					ic, _ := sky(x.Sky)
					c.Icon(ic, p[0], y0+tall-48*u, 34*u, k.dim)
					c.Text(plain, 22*u, x.At.In(s.Zone).Format(f), p[0], y0+tall-10*u, .5, k.dim)
				}
			}
			c.Lines(pts, 5*u, k.accent)
			for i, p := range pts {
				if i%3 == 0 {
					c.Disc(p[0], p[1], 8*u, k.accent)
				}
			}
		}

		// the days
		days := wt.Days
		for len(days) > 0 && days[0].At.In(s.Zone).Before(s.time().Add(-24*time.Hour)) {
			days = days[1:]
		}
		n := min(len(days), 6)
		if n == 0 {
			return
		}
		lo, hi := 1e9, -1e9
		for _, d := range days[:n] {
			lo, hi = min(lo, d.Low), max(hi, d.High)
		}
		if s.wide() {
			gap := 16 * u
			cw := (w - 88*u - gap*float32(n-1)) / float32(n)
			y, ch := h*.60, h*.31
			for i, d := range days[:n] {
				x := 44*u + float32(i)*(cw+gap)
				c.Round(x, y, cw, ch, 26*u, k.card)
				c.Edge(x, y, cw, ch, 26*u, 1.5*u, k.line)
				ic, _ := sky(d.Sky)
				c.Text(bold, 26*u, s.dayName(d.At), x+cw/2, y+32*u, .5, k.text)
				c.Icon(ic, x+cw/2, y+90*u, 58*u, k.accent)
				c.Text(bold, 34*u, degrees(d.High), x+cw/2, y+148*u, .5, k.text)
				if d.Rain < 10 {
					c.Text(plain, 26*u, degrees(d.Low), x+cw/2, y+188*u, .5, k.dim)
				} else {
					c.Text(plain, 26*u, degrees(d.Low), x+cw/2-28*u, y+188*u, .5, k.dim)
					c.Text(plain, 21*u, fmt.Sprintf("%.0f%%", d.Rain), x+cw/2+34*u, y+188*u, .5, k.accent)
				}
			}
			return
		}
		y, rh := h*.635, h*.053
		for i, d := range days[:n] {
			ry := y + float32(i)*rh
			ic, _ := sky(d.Sky)
			c.Text(bold, 27*u, s.dayName(d.At), 50*u, ry, 0, k.text)
			c.Icon(ic, 250*u, ry, 42*u, k.accent)
			if d.Rain >= 10 {
				c.Text(plain, 22*u, fmt.Sprintf("%.0f%%", d.Rain), 300*u, ry, 0, k.accent)
			}
			c.Text(plain, 26*u, degrees(d.Low), 420*u, ry, 1, k.dim)
			bx, bw := 440*u, w-50*u-440*u-70*u
			span := float32(max(hi-lo, 1))
			a, b := bx+bw*float32(d.Low-lo)/span, bx+bw*float32(d.High-lo)/span
			c.Round(bx, ry-5*u, bw, 10*u, 5*u, k.text.At(.10))
			c.Round(a, ry-5*u, max(b-a, 10*u), 10*u, 5*u, k.accent)
			c.Text(bold, 26*u, degrees(d.High), w-50*u, ry, 1, k.text)
		}
	}
	return s.weather.show(s.w, s.h, key, back, append(parts, s.dots()))
}

func (s *Shell) dayName(t time.Time) string {
	if t.In(s.Zone).YearDay() == s.time().YearDay() {
		return "Today"
	}
	return t.In(s.Zone).Format("Mon")
}
