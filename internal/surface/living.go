package surface

import (
	"image"
	"math"
	"strconv"
)

// The weather, what is planned, and what plays.

// data is what a part was told that is in a Chart: its first row says which.
func (s *Surface) data(e Elem) *Chart {
	if len(e.List) == 0 {
		return nil
	}
	return s.charts[e.List[0].K]
}

func title(e Elem) string {
	if len(e.List) == 0 {
		return ""
	}
	return e.List[0].Name
}

// waiting is a part that has nothing to show yet.
func (l *look) waiting(on *image.RGBA, b box, text string) {
	text, size := l.words.fit(text, 26*l.u, b.w-30*l.u, false)
	l.words.say(on, word{text, size, false, l.t.dim}, b.x+b.w/2, b.y+b.h/2, .5, on.Rect)
}

// titled lays a tile, and its name over what it holds; it answers where that goes.
func (l *look) titled(on *image.RGBA, b box, name string) box {
	u := l.u
	l.tile(on, b, 20*u, false)
	in := b.in(18 * u)
	if name != "" {
		text, size := l.words.fit(name, 24*u, in.w, true)
		l.words.say(on, word{text, size, true, l.t.dim}, in.x, in.y+10*u, 0, on.Rect)
		in.y, in.h = in.y+34*u, in.h-34*u
	}
	return in
}

// ------------------------------------------------------------- the weather

type weather struct {
	still
	e     Elem
	b     box
	icons map[string][]stroke
}

func (l *look) addWeather(e Elem, b box) {
	p := &weather{still{b.rect()}, e, b, map[string][]stroke{}}
	for name, d := range e.Icons {
		p.icons[name] = readPath(d)
	}
	l.add(p)
}

func (p *weather) looks(s *Surface) string { return looks(s.chartNo, s.data(p.e) != nil) }

func (p *weather) sign(l *look, on *image.RGBA, name string, x, y, size float64) {
	b := box{x - size/2, y - size/2, size, size}
	fill(on, b, drawn(p.icons[name], b, 24), flat(l.t.txt, 1))
}

func (p *weather) draw(s *Surface, on *image.RGBA) {
	l, u, t, c := s.look, s.look.u, s.look.t, s.data(p.e)
	in := l.titled(on, p.b, title(p.e))
	if c == nil {
		l.waiting(on, in, "Asking for the weather")
		return
	}
	days := c.Days[:min(len(c.Days), p.e.Cols)]
	if c.Now == nil && len(days) == 0 {
		l.waiting(on, in, "No weather now")
		return
	}
	now, next := in, in
	beside := in.w > in.h*1.9
	switch {
	case len(days) == 0:
	case c.Now == nil:
	case beside:
		now.w = min(in.w*.36, 330*u)
		next.x, next.w = in.x+now.w+16*u, in.w-now.w-16*u
	default:
		now.h = min(in.h*.4, 170*u)
		next.y, next.h = in.y+now.h+12*u, in.h-now.h-12*u
	}
	if c.Now != nil {
		size := min(now.h*.62, now.w*.4, 118*u)
		text := whole(c.Now.T)
		big := min(size*.95, 96*u)
		gap := 12 * u
		x, y := now.x+max(0, (now.w-size-gap-l.words.width(text, big, true))/2), now.y+now.h*.4
		p.sign(l, on, c.Now.Icon, x+size/2, y, size)
		l.words.say(on, word{text, big, true, t.txt}, x+size+gap, y, 0, on.Rect)
		says, high := l.words.fit(c.Now.Says, 27*u, now.w, false)
		l.words.say(on, word{says, high, false, t.dim}, now.x+now.w/2, now.y+now.h-16*u, .5, on.Rect)
	}
	if len(days) == 0 {
		return
	}
	if next.h >= float64(len(days))*42*u && next.w < float64(len(days))*150*u {
		p.rows(l, on, next, days)
		return
	}
	n := min(len(days), max(int(next.w/(74*u)), 1))
	for i, d := range days[:n] {
		w := (next.w - 10*u*float64(n-1)) / float64(n)
		b := box{next.x + float64(i)*(w+10*u), next.y, w, next.h}
		fill(on, b, round(b, 16*u), flat(t.key, 1))
		x, k := b.x+b.w/2, min(b.h/150/u, 1.25)*u
		name, size := l.words.fit(d.Name, 23*k, b.w-8*u, false)
		l.words.say(on, word{name, size, false, t.dim}, x, b.y+b.h*.15, .5, on.Rect)
		p.sign(l, on, d.Icon, x, b.y+b.h*.42, min(48*k, b.w*.7))
		high, size := l.words.fit(whole(d.High), 29*k, b.w-8*u, true)
		l.words.say(on, word{high, size, true, t.txt}, x, b.y+b.h*.7, .5, on.Rect)
		low, size := l.words.fit(whole(d.Low), 23*k, b.w-8*u, false)
		l.words.say(on, word{low, size, false, t.dim}, x, b.y+b.h*.88, .5, on.Rect)
	}
}

// rows are the days one under the other, each with where it lies in all of them.
func (p *weather) rows(l *look, on *image.RGBA, b box, days []Day) {
	u, t := l.u, l.t
	low, high := days[0].Low, days[0].High
	for _, d := range days {
		low, high = min(low, d.Low), max(high, d.High)
	}
	h := min(b.h/float64(len(days)), 74*u)
	size := min(h*.5, 28*u)
	for i, d := range days {
		y := b.y + h*(float64(i)+.5)
		name, high1 := l.words.fit(d.Name, size, 76*u, true)
		l.words.say(on, word{name, high1, true, t.txt}, b.x+4*u, y, 0, on.Rect)
		p.sign(l, on, d.Icon, b.x+106*u, y, min(h*.72, 40*u))
		l.words.say(on, word{whole(d.Low), size, false, t.dim}, b.x+186*u, y, 1, on.Rect)
		l.words.say(on, word{whole(d.High), size, true, t.txt}, b.x+b.w-4*u, y, 1, on.Rect)
		lane := box{b.x + 200*u, y - 4*u, b.w - 200*u - 62*u, 8 * u}
		if lane.w < 20*u {
			continue
		}
		fill(on, lane, round(lane, 4*u), flat(t.slot, 1))
		all := max(high-low, 1)
		is := box{lane.x + lane.w*(d.Low-low)/all, lane.y, max(lane.w*(d.High-d.Low)/all, 8*u), 8 * u}
		is.x = min(is.x, lane.x+lane.w-is.w)
		fill(on, is, round(is, 4*u), flat(t.heat, 1))
	}
}

// --------------------------------------------------------- what is planned

type calendar struct {
	still
	e Elem
	b box
}

func (l *look) addCalendar(e Elem, b box) { l.add(&calendar{still{b.rect()}, e, b}) }

func (p *calendar) looks(s *Surface) string { return looks(s.chartNo, s.data(p.e) != nil) }

func (p *calendar) draw(s *Surface, on *image.RGBA) {
	l, u, t, c := s.look, s.look.u, s.look.t, s.data(p.e)
	in := l.titled(on, p.b, title(p.e))
	switch {
	case c == nil:
		l.waiting(on, in, "Asking for the calendar")
		return
	case len(c.Events) == 0:
		l.waiting(on, in, "Nothing planned")
		return
	}
	const head, row = 40., 50.
	cols := max(int(in.w/(430*u)), 1)
	gap := 26 * u
	w := (in.w - gap*float64(cols-1)) / float64(cols)
	col, y, day := 0, 0., ""
	for i, e := range c.Events {
		need := row * u
		if e.Day != day {
			need += head * u
		}
		if y > 0 && y+need > in.h+4*u {
			if col++; col == cols {
				// The last place says how many had none.
				text := "and " + strconv.Itoa(len(c.Events)-i) + " more"
				l.words.say(on, word{text, 21 * u, false, t.dim}, p.b.x+p.b.w-18*u, p.b.y+28*u, 1, on.Rect)
				return
			}
			y = 0
		}
		x := in.x + float64(col)*(w+gap)
		if e.Day != day || y == 0 {
			day = e.Day
			text, size := l.words.fit(day, 25*u, w-100*u, true)
			l.words.say(on, word{text, size, true, t.txt}, x, in.y+y+14*u, 0, on.Rect)
			y += head * u
		}
		ink := t.hot
		if e.Of > 0 && e.Of < len(p.e.List) {
			ink = t.color(p.e.List[e.Of].Color, t.hot)
		}
		mid := in.y + y + (row-8)/2*u
		if e.Now {
			b := box{x, in.y + y - 1*u, w, (row - 6) * u}
			fill(on, b, round(b, 10*u), flat(t.key, 1))
		}
		b := box{x + 4*u, mid - 15*u, 6 * u, 30 * u}
		fill(on, b, round(b, 3*u), flat(ink, 1))
		left := x + 20*u
		when, size := l.words.fit(e.Time, 23*u, 104*u, false)
		l.words.say(on, word{when, size, false, t.dim}, left, mid, 0, on.Rect)
		left += 114 * u
		name, size := l.words.fit(e.Name, 26*u, x+w-left-6*u, true)
		l.words.say(on, word{name, size, true, t.txt}, left, mid, 0, on.Rect)
		y += row * u
	}
}

// -------------------------------------------------------------- what plays

const (
	signPlay  = "M8 5V19L19 12Z"
	signPause = "M6 5H10V19H6ZM14 5H18V19H14Z"
	signNext  = "M6 6V18L14.5 12ZM16 6H18V18H16Z"
	signBack  = "M18 6V18L9.5 12ZM6 6H8V18H6Z"
	signNote  = "M21 3V15.5A3.5 3.5 0 1 1 19 12.34V6.47L9 8.6V17.5A3.5 3.5 0 1 1 7 14.34V6Z"
)

type media struct {
	still
	e        Elem
	id       string
	b        box
	art, say box
	mask     *image.Alpha
	keys     [3]box // back, play or pause, next
	up, down [3]*image.RGBA
	signs    map[string][]stroke
	bar      box // the volume
}

func (l *look) addMedia(e Elem, id string, b box) {
	u := l.u
	p := &media{still: still{b.rect()}, e: e, id: id, b: b, signs: map[string][]stroke{}}
	for _, d := range []string{signPlay, signPause, signNext, signBack, signNote} {
		p.signs[d] = readPath(d)
	}
	in := b.in(16 * u)
	p.art, p.say = in, in
	if in.w > in.h*1.35 { // the picture beside the rest, or over it
		side := min(in.h, in.w*.38)
		p.art = box{in.x, in.y + (in.h-side)/2, side, side}
		p.say.x, p.say.w = in.x+side+20*u, in.w-side-20*u
	} else {
		side := min(in.w, in.h-230*u)
		p.art = box{in.x + (in.w-side)/2, in.y, side, side}
		p.say.y, p.say.h = in.y+side+12*u, in.h-side-12*u
	}
	p.art = box{math.Round(p.art.x), math.Round(p.art.y), math.Round(p.art.w), math.Round(p.art.h)}
	if p.art.w < 60*u { // no room for it
		p.art.w, p.say = 0, in
	} else {
		p.mask = mask(p.art.rect(), round(p.art, 14*u))
	}
	low := p.say.y + p.say.h
	p.bar = box{p.say.x + 4*u, low - 26*u, p.say.w - 70*u, 14 * u}
	high := min(max((p.say.h-34*u)*.4, 48*u), 86*u)
	w := min((p.say.w-24*u)/3, high*1.7)
	x := p.say.x
	if p.art.w == 0 || p.say.y > in.y {
		x += (p.say.w - 3*w - 24*u) / 2
	}
	for i := range 3 {
		p.keys[i] = box{math.Round(x + float64(i)*(w+12*u)), math.Round(low - 46*u - high), math.Round(w), math.Round(high - 9*u)}
		for k, to := range []*[3]*image.RGBA{&p.up, &p.down} {
			to[i] = image.NewRGBA(p.keys[i].grow(16*u, 4*u, 16*u, 26*u).rect().Intersect(l.base.Rect))
			l.face(to[i], p.keys[i], 16*u, k == 1)
		}
	}
	p.say.h = p.keys[0].y - p.say.y - 8*u
	l.add(p)
}

func (p *media) of(s *Surface) (*control, Media) {
	c := s.thing(p.e.Of[0])
	if c.media == nil {
		return c, Media{}
	}
	return c, *c.media
}

func (p *media) looks(s *Surface) string {
	c, m := p.of(s)
	down := -1
	if s.down == part(p) {
		down = s.downAt
	}
	return looks(m, c.gone, math.Round(c.v), c.held > 0, s.fine(p.id), c.Kind, " ", down, " ", s.frameNo[c.ID], p.pictured(s, c, m))
}

func (p *media) pictured(s *Surface, c *control, m Media) bool {
	return p.art.w > 0 && m.Art != "" && !c.gone && s.frames[c.ID] != nil
}

func (p *media) draw(s *Surface, on *image.RGBA) {
	l, u, t := s.look, s.look.u, s.look.t
	c, m := p.of(s)
	l.tile(on, p.b, 20*u, false)
	if p.art.w > 0 {
		if p.pictured(s, c, m) {
			s.picture(on, c.ID, p.art)
			p.round(on, t.key2)
		} else {
			fill(on, p.art, round(p.art, 14*u), flat(t.slot, 1))
			b := p.art.in(p.art.w * .3)
			fill(on, b, drawn(p.signs[signNote], b, 24), flat(t.dim, .7))
		}
	}
	name, by := m.Title, m.By
	switch {
	case c.gone:
		name, by = "Not there", ""
	case name == "" && (m.Is == "playing" || m.Is == "paused" || m.Is == "buffering"):
		name = capital(m.Is)
	case m.Is == "off":
		name = "Off"
	case name == "":
		name = "Nothing plays"
	}
	x, at := p.say.x, 0.
	if p.keys[0].x > p.say.x+1 { // all of it is in the middle
		x, at = p.say.x+p.say.w/2, .5
	}
	say := func(text string, y, size float64, heavy bool, c rgb) {
		text, size = l.words.fit(text, size, p.say.w, heavy)
		l.words.say(on, word{text, size, heavy, c}, x, y, at, on.Rect)
	}
	k := min(max(p.say.h/(104*u), .6), 1.25) * u
	mid := p.say.y + p.say.h/2
	say(p.e.Name, mid-37*k, 21*k, false, t.dim)
	say(name, mid-4*k, 33*k, true, t.txt)
	say(by, mid+30*k, 24*k, false, t.dim)
	for i, b := range p.keys {
		can := !c.gone && (i == 1 || i == 0 && m.Back || i == 2 && m.Next)
		of, f := p.up[i], b
		if s.down == part(p) && s.downAt == i {
			of, f = p.down[i], b.move(0, 7*u)
		}
		blit(on, of, 0, 0, on.Rect)
		sign := []string{signBack, signPlay, signNext}[i]
		if i == 1 && (m.Is == "playing" || m.Is == "buffering") {
			sign = signPause
		}
		size := min(f.h*.72, 46*u)
		at := box{f.x + (f.w-size)/2, f.y + (f.h-size)/2, size, size}
		ink, a := t.txt, 1.
		if !can {
			a = .25
		}
		fill(on, at, drawn(p.signs[sign], at, 24), flat(ink, a))
	}
	if c.Kind != "volume" || c.gone {
		return
	}
	b := p.bar
	fill(on, b, round(b, b.h/2), flat(t.slot, 1))
	is := b
	is.w = max(b.w*c.v/100, b.h)
	fill(on, is, round(is, b.h/2), flat(t.hot, 1))
	r := 13 * u
	if c.held > 0 {
		r = 16 * u
	}
	knob := box{min(b.x+is.w-b.h/2, b.x+b.w) - r, b.y + b.h/2 - r, 2 * r, 2 * r}
	fill(on, knob, round(knob, r), flat(t.txt, 1))
	if s.fine(p.id) {
		l.ones(on, min(max(knob.x+r, b.x+60*u), b.x+b.w-60*u), b.y-34*u, b.w)
	}
	l.words.say(on, word{strconv.Itoa(int(math.Round(c.v))), 24 * u, true, t.txt}, p.say.x+p.say.w-4*u, b.y+b.h/2, 1, on.Rect)
}

// round cuts the corners off a picture that lies on a tile.
func (p *media) round(on *image.RGBA, c rgb) {
	r := p.mask.Rect.Intersect(on.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			a := uint32(p.mask.Pix[p.mask.PixOffset(x, y)])
			if a == 255 {
				continue
			}
			d := on.Pix[on.PixOffset(x, y):]
			for i, v := range [3]uint8{c.r, c.g, c.b} {
				d[i] = uint8((uint32(d[i])*a + uint32(v)*(255-a)) / 255)
			}
		}
	}
}

func capital(s string) string { return string(s[0]-32) + s[1:] }

func (p *media) grab(s *Surface, x, y float64) *finger {
	c, m := p.of(s)
	u := s.look.u
	if c.gone || !p.b.has(x, y) {
		return nil
	}
	for i, b := range p.keys {
		if !b.grow(6*u, 8*u, 6*u, 12*u).has(x, y) {
			continue
		}
		if i == 0 && !m.Back || i == 2 && !m.Next {
			return nil
		}
		s.down, s.downAt = p, i
		f := s.tapped(func() { s.Send(Command{ID: []string{"previous", "play_pause", "next"}[i] + "|" + c.ID, Press: true}) })
		up := f.up
		f.up = func() { up(); s.down = nil }
		return f
	}
	if c.Kind != "volume" || !p.bar.grow(16*u, 20*u, 66*u, 26*u).has(x, y) {
		return nil
	}
	s.Click(Grip, .8)
	c.held++
	from := c.v
	to := from
	stride := s.stride(p.e)
	feel := s.feel(stride, from, -p.bar.w, x, float64(s.Canvas.Rect.Dx()))
	set := func(v, stride float64) {
		v = Snap(to, v, stride)
		s.ticks(to, v, stride)
		to = v
		s.drag(c, v)
	}
	return s.felt(p.id, &finger{
		feel: feel,
		move: func(dx, dy, _, _ float64) { set(feel.at(from+dx/p.bar.w*100, math.Abs(dy)/s.look.u, to)) },
		tap: func() { // a little towards the finger
			right := x-p.bar.x > p.bar.w*from/100
			if stride > 0 {
				set(Next(from, stride, right), stride)
				return
			}
			set(from+map[bool]float64{true: 5, false: -5}[right], 0)
		},
		up: func() { s.drop(c, from, to) },
	})
}
