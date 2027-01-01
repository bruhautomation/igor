package surface

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/image/vector"
)

// The ready-made pieces of hardware.

func looks(of ...any) string { return fmt.Sprint(of...) }

func (l *look) hole(b box, r float64) {
	u := l.u
	fill(l.base, b.move(0, 2*u), round(b.move(0, 2*u), r), flat(l.t.lip, 1))
	fill(l.base, b, round(b, r), flat(l.t.slot, 1))
	inset(l.base, b, r, 5*u, 9*u, .4)
}

// ------------------------------------------------------------------- fader

// A fader is one light's, or several things' at once: then each keeps its share of their level.
type fader struct {
	e       Elem
	id      string
	r       image.Rectangle
	hit     box
	value   box
	slot    box
	mask    *image.Alpha
	cap     [3]*image.RGBA // at rest, held, and held finely, with the slot's foot at 0
	edge    *image.Alpha   // what is lit around the slot while a finger is fine
	capH    float64
	corners int
}

func (l *look) addFader(e Elem, id string, at box) {
	u, t := l.u, l.t
	foot := 88 * u
	if e.Page > 0 { // its name is a key to a page of its own
		foot = 116 * u
	}
	slot := box{math.Round(at.x), math.Round(at.y + 48*u), math.Round(at.w), math.Round(at.h - foot)}
	r := min(20*u, slot.w/2)
	f := &fader{e: e, id: id, hit: at.grow(8*u, 0, 8*u, 0), value: box{at.x - 8*u, at.y - 4*u, at.w + 16*u, 50 * u},
		slot: slot, capH: min(58*u, slot.h/3), corners: int(math.Ceil(r))}
	f.r = f.value.rect().Union(slot.rect())
	l.hole(slot, r)
	f.mask = mask(slot.rect(), round(slot, r))
	f.cap = [3]*image.RGBA{l.cap(slot.w-10*u, f.capH, 1, 1, false), l.cap(slot.w-10*u, f.capH, 1.08, 1.16, false), l.cap(slot.w-10*u, f.capH, 1.08, 1.16, true)}
	f.edge = mask(slot.rect(), brink(slot, r, 5*u))
	if e.Page > 0 {
		f.hit.h = 48*u + slot.h + 4*u
		l.add(f)
		l.addMore(e, box{at.x, at.y + at.h - 58*u, at.w, 56 * u})
		return
	}
	text, size := l.words.fit(e.Name, 24*u, at.w+16*u, false)
	l.words.say(l.base, word{text, size, false, t.txt}, slot.x+slot.w/2, at.y+at.h-14*u, .5, l.base.Rect)
	l.add(f)
}

// cap is a fader's cap round 0, 0.
func (l *look) cap(w, h, sx, sy float64, fine bool) *image.RGBA {
	u, t := l.u, l.t
	top, middle, foot, line := t.lip, t.key, t.key2, t.cap
	if fine {
		top, middle, foot, line = mix(t.hot, rgb{255, 255, 255}, .2), t.hot, mix(t.hot, rgb{}, .12), over(t.hot)
	}
	b := box{-w / 2 * sx, -h / 2 * sy, w * sx, h * sy}
	s := sprite(b.grow(12*u, 8*u, 12*u, 20*u))
	shadow(s, b, 14*u, 7*u, 12*u, .45)
	fill(s, b, round(b, 14*u), grade(b.y, b.y+b.h, []float64{0, .3, 1}, []rgb{top, middle, foot}))
	for i := -2.0; i <= 2; i++ {
		g := box{-w * .31 * sx, math.Round(i*7*u) - u, w * .62 * sx, 2 * u}
		fill(s, g, round(g, 0), flat(rgb{}, .13))
	}
	g := box{-w * .38 * sx, -2 * u, w * .76 * sx, 4 * u}
	fill(s, g, round(g, 2*u), flat(line, 1))
	return s
}

func (f *fader) of(s *Surface) (out []*control) {
	for _, id := range f.e.Of {
		if c := s.byID[id]; c != nil {
			out = append(out, c)
		}
	}
	return out
}

func average(of []*control) float64 {
	sum, n := 0.0, 0
	for _, c := range of {
		if !c.gone {
			sum, n = sum+c.v, n+1
		}
	}
	return math.Round(sum / float64(max(n, 1)))
}

func (f *fader) now(s *Surface) (v float64, held bool, one *control) {
	of := f.of(s)
	if len(of) == 1 {
		return of[0].v, of[0].held > 0, of[0]
	}
	return average(of), s.groups[f.id] > 0, nil
}

func (f *fader) area() image.Rectangle { return f.r }

func (f *fader) step(s *Surface, dt float64) bool {
	v, held, _ := f.now(s)
	for _, c := range f.of(s) { // a fader of several moves the others' caps with it
		held = held || c.held > 0
	}
	to := 0.
	if s.fine(f.id) {
		to = 1
	}
	more := s.place(f.id+"/fine").go_(to, dt, false, 260)
	return s.place(f.id).go_(v, dt, held, 150) || more
}

// lamp is what a light of that warmth looks like in its slot.
func lamp(w float64) rgb {
	cool, middle, warm := rgb{214, 232, 255}, rgb{255, 224, 170}, rgb{255, 160, 72}
	if w < .5 {
		return mix(cool, middle, w*2)
	}
	return mix(middle, warm, w*2-1)
}

// shine is the color of these lights together: of those that say how warm they are, or else plain white.
func shine(of []*control) rgb {
	var sum [3]float64
	n := 0.
	for _, c := range of {
		if c.Kind == "light" && c.Warm && !c.gone {
			k := c.lamp(c.wx)
			sum, n = [3]float64{sum[0] + float64(k.r), sum[1] + float64(k.g), sum[2] + float64(k.b)}, n+1
		}
	}
	if n == 0 {
		return rgb{240, 242, 244}
	}
	return rgb{uint8(sum[0] / n), uint8(sum[1] / n), uint8(sum[2] / n)}
}

func (f *fader) state(s *Surface) (text string, foot int, color rgb, lit float64, held int, gone bool, fine float64) {
	v, h, one := f.now(s)
	x := min(max(s.place(f.id).x, -2), 102)
	color = shine(f.of(s))
	if of := f.of(s); len(of) > 0 && !slices.ContainsFunc(of, func(c *control) bool { return c.Kind == "light" }) {
		color = s.look.t.hot
	}
	if h {
		held = 1
	}
	if one != nil {
		gone, text = one.gone, one.says()
		if gone {
			text = "–"
		}
	} else if text = "Off"; v > 0 {
		text = strconv.Itoa(max(int(v), 1)) + "%"
	}
	fine = math.Round(min(max(s.place(f.id+"/fine").x, 0), 1)*50) / 50
	foot = int(math.Round(f.slot.y + f.slot.h - f.capH/2 - min(x/100, 1.02)*(f.slot.h-f.capH)))
	if x >= .6 && !gone {
		lit = math.Round(s.look.t.glow*(.35+.65*min(x, 100)/100)*200) / 200
	}
	return
}

func (f *fader) looks(s *Surface) string { return looks(f.state(s)) }

func (f *fader) draw(s *Surface, on *image.RGBA) {
	l, u, t := s.look, s.look.u, s.look.t
	text, foot, color, lit, held, gone, fine := f.state(s)
	size, ink := 34*u, t.txt
	if held > 0 {
		size, ink = 45*u, t.hot
	}
	words, size := l.words.fit(text, size, f.value.w, true)
	l.words.say(on, word{words, size, true, ink}, f.value.x+f.value.w/2, f.value.y+f.value.h*.5, .5, f.value.rect())
	r := f.slot.rect()
	tint(on, image.Rect(r.Min.X, foot, r.Max.X, r.Max.Y), color, lit)
	f.rule(s, on, fine)
	if !gone {
		if fine > .5 {
			held = 2
		}
		blit(on, f.cap[held], int(f.slot.x+f.slot.w/2), foot, r)
	}
	if fine > 0 {
		paint(on, f.edge, flat(t.hot, fine))
	}
	if fine > .5 { // at the end that the cap is away from
		y := f.slot.y + 34*u
		if float64(foot) < f.slot.y+f.slot.h/2 {
			y = f.slot.y + f.slot.h - 34*u
		}
		l.ones(on, f.slot.x+f.slot.w/2, y, f.slot.w-10*u)
	}
	corners(on, l.base, f.mask, f.corners, r)
}

func (f *fader) grab(s *Surface, x, y float64) *finger {
	if !f.hit.has(x, y) {
		return nil
	}
	of, run := f.of(s), f.slot.h-f.capH
	v, _, _ := f.now(s)
	feel := s.feel(s.stride(f.e), v, run, y, float64(s.Canvas.Rect.Dy()))
	var g *finger
	if len(of) == 1 {
		g = s.slider(of[0], run, feel)
	} else {
		g = f.grabAll(s, of, feel)
	}
	return s.felt(f.id, g)
}

// rule draws the scale: every step, and every two percent at the sides while a finger is fine.
func (f *fader) rule(s *Surface, on *image.RGBA, fine float64) {
	u, r := s.look.u, f.slot.rect()
	line := func(v, from, to float64, c rgb, much float64) {
		y := int(math.Round(f.slot.y + f.slot.h - f.capH/2 - v/100*(f.slot.h-f.capH)))
		w := float64(r.Dx())
		tint(on, image.Rect(r.Min.X+int(w*from), y-int(math.Ceil(u)), r.Min.X+int(math.Round(w*to)), y+int(u)), c, much)
	}
	each := max(s.stride(f.e), 10)
	for v := 0.; v <= 100; v += each {
		line(v, 0, 1, rgb{}, .2)
	}
	if fine > 0 {
		for v := 2.; v < 100; v += 2 {
			if math.Mod(v, each) != 0 {
				line(v, 0, .17, s.look.t.hot, fine)
				line(v, .83, 1, s.look.t.hot, fine)
			}
		}
	}
}

// slider is a finger that takes a thing up and down over run pixels.
func (s *Surface) slider(c *control, run float64, feel *feel) *finger {
	if c.gone {
		return nil
	}
	s.Click(Grip, .8)
	c.held++
	v0 := c.v
	to := v0
	feel.never = c.few()
	return &finger{
		feel:    feel,
		upright: true,
		move: func(dx, dy, _, _ float64) {
			s.lit = ""
			raw, step := feel.at(v0-dy/run*100, math.Abs(dx)/s.look.u, to)
			to = s.stepped_(c, to, raw, step)
			s.drag(c, to)
		},
		tap: func() {
			s.Click(Tap, .9)
			s.lit = ""
			to = c.other()
			s.drag(c, to)
		},
		up: func() { s.drop(c, v0, to) },
	}
}

// stepped_ is where a finger at raw has a thing that was at was, with its clicks: on or off, on one of
// its steps or of the stride it is given, or anywhere with a catch at the quarters.
func (s *Surface) stepped_(c *control, was, raw, stride float64) float64 {
	raw = min(max(raw, 0), 100)
	if c.plain() {
		v := 100.0
		if raw < 50 {
			v = 0
		}
		if c.Kind == "switch" {
			v /= 100
		}
		if v != was {
			s.Click(Tap, 1)
		}
		return v
	}
	if stride > 0 && c.strides() {
		v := Snap(was, raw, stride)
		s.ticks(was, v, stride)
		return v
	}
	if c.Steps > 0 {
		one := 100 / float64(c.Steps)
		v := math.Round(raw/one) * one
		if math.Abs(v-was) > .01 {
			i, to := math.Round(was/one), math.Round(v/one)
			if i == to {
				i-- // it was between two
			}
			for i != to {
				i += math.Copysign(1, to-i)
				s.Click(Notch, map[bool]float64{true: 1, false: .75}[i < .5 || i > float64(c.Steps)-.5])
			}
		}
		return v
	}
	v := catch(raw)
	s.ticks(was, v, 0)
	return v
}

// other is what a tap makes of a thing. What was on comes back as it was.
func (c *control) other() float64 {
	switch c.Kind {
	case "switch":
		return 1 - min(c.v, 1)
	case "blind":
		if c.v > 50 {
			return 0
		}
		return 100
	case "climate":
		return c.v
	}
	if c.v > 0 {
		return 0
	}
	if c.Steps > 0 && !c.strides() {
		one := 100 / float64(c.Steps)
		return max(one, math.Round(c.last/one)*one)
	}
	return max(c.last, 1)
}

// drag moves a thing with a finger. What is late is only shown to move until the finger goes.
func (s *Surface) drag(c *control, v float64) {
	if c.Late {
		c.v = v
	} else {
		s.set(c, v)
	}
}

func (s *Surface) drop(c *control, from, to float64) {
	c.held--
	c.calm = s.now + quiet
	if c.Late {
		if c.v = from; to != from {
			s.lit = ""
			s.set(c, to)
			if c.Kind == "blind" {
				c.calm = s.now + 45 // it takes a while to get there
			}
		}
	}
}

func (f *fader) grabAll(s *Surface, of []*control, feel *feel) *finger {
	s.Click(Grip, .8)
	s.groups[f.id]++
	from, sum, most := make([]float64, len(of)), 0.0, 0.0
	for i, c := range of {
		c.held++
		if !c.gone {
			from[i] = c.v
			sum, most = sum+c.v, max(most, c.v)
		}
	}
	level := average(of)
	prev := level
	return &finger{
		feel:    feel,
		upright: true,
		move: func(dx, dy, _, _ float64) {
			s.lit = ""
			v, stride := feel.at(level-dy/(f.slot.h-f.capH)*100, math.Abs(dx)/s.look.u, prev)
			if v = min(max(v, 0), 100); stride > 0 {
				v = Snap(prev, v, stride)
			} else {
				v = catch(v)
			}
			s.ticks(prev, v, stride)
			prev = v
			for i, c := range of {
				to := v
				if most > 0 {
					to = min(from[i]*v/max(level, 1), 100)
				}
				if v == 100 {
					to = 100
				}
				if c.plain() && to > 0 {
					to = 100
				}
				s.set(c, to)
			}
		},
		tap: func() {
			s.Click(Tap, .9)
			s.lit = ""
			some := false
			for _, c := range of {
				some = some || c.was > 0
			}
			for _, c := range of {
				switch {
				case sum > 0:
					c.was = c.v
					s.set(c, 0)
				case some:
					s.set(c, max(c.was, 0))
				default:
					s.set(c, max(c.last, 1))
				}
			}
		},
		up: func() {
			s.groups[f.id]--
			for _, c := range of {
				c.held--
				c.calm = s.now + quiet
			}
		},
	}
}

// -------------------------------------------------------------------- dial

type dial struct {
	e      Elem
	id     string
	r      image.Rectangle
	at     box
	ring   [8]*image.RGBA
	face   [2]*image.RGBA
	lab    box
	ticks  []path
	cx, cy float64
}

func (l *look) addDial(e Elem, id string, at box, things map[string]Item) {
	u, t := l.u, l.t
	d := min(at.w, at.h)
	k := &dial{e: e, id: id, at: box{math.Round(at.x), math.Round(at.y + (at.h-d)/2), d, d}}
	k.cx, k.cy = k.at.mid()
	k.r = k.at.rect()
	v := d / 218
	steps := max(things[e.Of[0]].Steps, 1)
	marks := steps
	if things[e.Of[0]].Steps == 0 || steps > 30 {
		marks = 10
	}
	for i := 0; i <= marks; i++ {
		a := (-135 + 270*float64(i)/float64(marks) - 90) * math.Pi / 180
		c, s := math.Cos(a), math.Sin(a)
		p := bar(k.cx+95.5*v*c, k.cy+95.5*v*s, k.cx+104.5*v*c, k.cy+104.5*v*s, 6*v)
		k.ticks = append(k.ticks, p)
		fill(l.base, k.at, p, flat(t.dip, 1))
	}
	grip, face := k.at.in(27*v), k.at.in(39*v)
	shadow(l.base, grip, grip.w/2, 10*v, 18*v, .45)
	disc := mask(grip.rect(), round(grip, grip.w/2))
	for n := range k.ring {
		s := sprite(grip)
		paint(s, disc, func(x, y int) (rgb, float64) {
			in := 0.0
			for _, o := range [4][2]float64{{.25, .25}, {.75, .25}, {.25, .75}, {.75, .75}} {
				a := math.Atan2(float64(y)+o[1]-k.cy, float64(x)+o[0]-k.cx)*180/math.Pi - float64(n) + 360
				if math.Mod(a, 8) < 4 {
					in += .25
				}
			}
			return mix(t.lip, t.key2, in), 1
		})
		k.ring[n] = s
	}
	for n, grown := range []float64{0, -4 * v} {
		f := face.in(grown)
		k.face[n] = sprite(f)
		fill(k.face[n], f, round(f, f.w/2), grade(f.y, f.y+f.h, []float64{0, 1}, []rgb{t.lip, t.key2}))
	}
	if lx := k.at.x + d + 24*u; at.x+at.w-lx > 60*u { // the words go beside it, where there is room
		k.lab = box{lx, k.cy - 44*u, at.x + at.w - lx, 54 * u}
		k.r = k.r.Union(k.lab.rect())
		text, size := l.words.fit(e.Name, 24*u, k.lab.w, false)
		l.words.say(l.base, word{text, size, false, t.dim}, lx, k.cy+30*u, 0, l.base.Rect)
	}
	l.add(k)
}

func (k *dial) area() image.Rectangle { return k.r }

func (k *dial) step(s *Surface, dt float64) bool {
	c := s.thing(k.e.Of[0])
	if c.Steps == 0 {
		return s.place(k.id).go_(c.v, dt, c.held > 0, 150)
	}
	one := 100 / float64(c.Steps)
	return s.place(k.id).go_(c.v+c.pull*.35*one, dt, false, 520)
}

func (k *dial) state(s *Surface) (at, turned float64, held int, text string) {
	c := s.thing(k.e.Of[0])
	return c.v, math.Round((-135+2.7*s.place(k.id).x)*4) / 4, min(c.held, 1), c.says()
}

func (k *dial) looks(s *Surface) string {
	at, g, held, text := k.state(s)
	return looks(at, g, held, text, s.fine(k.id))
}

func (k *dial) draw(s *Surface, on *image.RGBA) {
	l, u, t := s.look, s.look.u, s.look.t
	at, g, held, text := k.state(s)
	if at > 0 {
		for i, p := range k.ticks {
			if float64(i)/float64(len(k.ticks)-1)*100 <= at+.01 {
				fill(on, k.at, p, flat(t.hot, 1))
			}
		}
	}
	r := k.at.rect()
	blit(on, k.ring[int(math.Mod(math.Round(g)+360, 8))], 0, 0, r)
	blit(on, k.face[held], 0, 0, r)
	a, v := (g-90)*math.Pi/180, k.at.w/218
	x, y := math.Cos(a), math.Sin(a)
	fill(on, k.at.in(39*v), bar(k.cx+31.5*v*x, k.cy+31.5*v*y, k.cx+55*v*x, k.cy+55*v*y, 9*v), flat(t.hot, 1))
	if s.fine(k.id) {
		rim := k.at.in(27 * v)
		fill(on, rim, brink(rim, rim.w/2, 6*v), flat(t.hot, 1))
		l.ones(on, k.cx, k.at.y+k.at.h-24*v, k.at.w)
	}
	if k.lab.w > 0 {
		words, size := l.words.fit(text, 50*u, k.lab.w, true)
		l.words.say(on, word{words, size, true, t.txt}, k.lab.x, k.lab.y+k.lab.h/2, 0, k.lab.rect())
	}
}

func (k *dial) grab(s *Surface, x, y float64) *finger {
	if !k.at.grow(10*s.look.u, 10*s.look.u, 10*s.look.u, 10*s.look.u).has(x, y) {
		return nil
	}
	return s.felt(k.id, s.turner(s.thing(k.e.Of[0]), k.cx, k.cy, k.at.w/2, x, y, s.stride(k.e)))
}

// turner is a finger that turns a thing round cx, cy: 270 degrees for all of it, step by step where it
// has steps, with a pull towards the next. Well outside its rim a finger is fine.
func (s *Surface) turner(c *control, cx, cy, rim, x, y, stride float64) *finger {
	if c.gone {
		return nil
	}
	s.Click(Grip, .8)
	c.held++
	angle := func(x, y float64) float64 { return math.Atan2(y-cy, x-cx) * 180 / math.Pi }
	v0 := c.v
	a0, turn, to, feel := angle(x, y), 0.0, v0, s.feel(stride, v0, 0, 0, 0)
	feel.never = c.few()
	rim = max(rim, math.Hypot(x-cx, y-cy))
	return &finger{
		feel: feel,
		move: func(_, _, x, y float64) {
			a := angle(x, y)
			d := a - a0
			d -= 360 * math.Round(d/360)
			a0 = a
			turn = min(max(turn+d, -v0*2.7-20), (100-v0)*2.7+20)
			raw, step := feel.at(v0+turn/2.7, (math.Hypot(x-cx, y-cy)-rim)/s.look.u, to)
			s.lit = ""
			to = s.stepped_(c, to, raw, step)
			s.drag(c, to)
			if c.Steps > 0 {
				c.pull = min(max((raw-to)/100*float64(c.Steps), -.5), .5)
			}
		},
		tap: func() {
			s.Click(Tap, 1)
			s.lit = ""
			to = c.other()
			s.drag(c, to)
		},
		up: func() { c.pull = 0; s.drop(c, v0, to) },
	}
}

// ------------------------------------------------------------------- blind

type blind struct {
	still
	e           Elem
	id          string
	at          box
	mask        *image.Alpha
	view, slats *image.RGBA
}

func (l *look) addBlind(e Elem, id string, outer box) {
	u, t := l.u, l.t
	fill(l.base, outer, round(outer, 18*u), flat(t.lip, 1))
	b := outer.in(7 * u)
	b = box{math.Round(b.x), math.Round(b.y), math.Round(b.w), math.Round(b.h)}
	out := &blind{still: still{b.rect()}, e: e, id: id, at: b, mask: mask(b.rect(), round(b, 12*u)), view: sprite(b), slats: sprite(b)}
	fill(out.view, b, round(b, 0), grade(b.y, b.y+b.h, []float64{0, 1}, []rgb{t.sky1, t.sky2}))
	d := t.sunSize * u
	sun := box{b.x + b.w*.58, b.y + b.h*t.sunAt, d, d}
	fill(out.view, sun, round(sun, d/2), flat(t.sun, 1))
	hill := box{b.x - b.w*.1, b.y + b.h*.74, b.w * 1.2, b.h * .48}
	paint(out.view, mask(b.rect(), ellipse(hill)), flat(t.hill, 1))
	s := out.slats
	fill(s, b, round(b, 0), flat(t.key, 1))
	for y := b.y; y < b.y+b.h; y += 21 * u {
		a, c := box{b.x, y + 15*u, b.w, 3 * u}, box{b.x, y + 18*u, b.w, 3 * u}
		fill(s, a, round(a, 0), flat(t.lip, 1))
		fill(s, c, round(c, 0), flat(t.dip, 1))
	}
	foot := box{b.x, b.y + b.h - 28*u, b.w, 24 * u}
	fill(s, foot, round(foot, 0), grade(foot.y, foot.y+foot.h, []float64{0, 1}, []rgb{t.lip, t.key2}))
	line := box{b.x, b.y + b.h - 4*u, b.w, 4 * u}
	fill(s, line, round(line, 0), flat(t.hot, 1))
	l.add(out)
}

func ellipse(b box) path {
	const n = 72
	return func(z pen, ox, oy float64) {
		cx, cy := b.mid()
		for i := range n {
			a := 2 * math.Pi * float64(i) / n
			x, y := float32(cx+b.w/2*math.Cos(a)-ox), float32(cy+b.h/2*math.Sin(a)-oy)
			if i == 0 {
				z.MoveTo(x, y)
			} else {
				z.LineTo(x, y)
			}
		}
		z.ClosePath()
	}
}

var _ pen = (*vector.Rasterizer)(nil)

func (b *blind) step(s *Surface, dt float64) bool {
	c := s.thing(b.e.Of[0])
	return s.place(b.id).go_(c.v, dt, c.held > 0, 70)
}

func (b *blind) state(s *Surface) (up int, text string) {
	c := s.thing(b.e.Of[0])
	return int(math.Round(min(0, -.88*(1-s.place(b.id).x/100)) * b.at.h)), b.e.Name + " " + strings.ToLower(c.says())
}

func (b *blind) looks(s *Surface) string {
	up, text := b.state(s)
	return looks(up, text, s.fine(b.id))
}

func (b *blind) draw(s *Surface, on *image.RGBA) {
	l, u, r := s.look, s.look.u, b.r
	up, text := b.state(s)
	below := r
	below.Min.Y = max(r.Min.Y, r.Max.Y+up)
	copyRect(on, b.view, below)
	blit(on, b.slats, 0, up, r)
	words, size := l.words.fit(text, 22*u, b.at.w-46*u, false)
	chip := box{b.at.x + 12*u, b.at.y + 10*u, l.words.width(words, size, false) + 22*u, 33 * u}
	fill(on, chip, round(chip, 8*u), flat(l.t.body, 1))
	l.words.say(on, word{words, size, false, l.t.txt}, chip.x+11*u, chip.y+chip.h/2, 0, r)
	if s.fine(b.id) {
		fill(on, b.at, brink(b.at, 12*u, 5*u), flat(l.t.hot, 1))
		l.ones(on, b.at.x+b.at.w/2, b.at.y+b.at.h-34*u, b.at.w)
	}
	corners(on, l.base, b.mask, int(13*u), r)
}

func (b *blind) grab(s *Surface, x, y float64) *finger {
	c := s.thing(b.e.Of[0])
	if !b.at.has(x, y) || c.gone {
		return nil
	}
	return s.felt(b.id, s.slider(c, -b.at.h, s.feel(s.stride(b.e), c.v, -b.at.h, y, float64(s.Canvas.Rect.Dy()))))
}

// -------------------------------------------------------------------- bolt

// slide is a lock's bolt. A door is not unlocked by a brush of the glass: a finger has to take the bolt
// itself and slide it nearly all the way, or it springs back. Beside the bolt a swipe turns the page.
type slide struct {
	still
	e     Elem
	id    string
	at    box
	mask  *image.Alpha
	grip  *image.RGBA
	gripW float64
}

func (l *look) addSlide(e Elem, id string, b box) {
	u, t := l.u, l.t
	b = box{math.Round(b.x), math.Round(b.y), math.Round(b.w), math.Round(b.h)}
	l.hole(b, 24*u)
	w := min(140*u, b.w*.4)
	g := box{0, 7 * u, w, b.h - 14*u}
	s := sprite(g.grow(12*u, 7*u, 12*u, 16*u))
	shadow(s, g, 18*u, 5*u, 12*u, .5)
	fill(s, g, round(g, 18*u), grade(g.y, g.y+g.h, []float64{0, 1}, []rgb{t.lip, t.key2}))
	for i := -3.0; i <= 3; i++ {
		m := box{w/2 + math.Round(i*9*u) - 1.5*u, b.h * .24, 3 * u, b.h * .52}
		fill(s, m, round(m, 0), flat(rgb{}, .13))
	}
	l.add(&slide{still: still{b.rect()}, e: e, id: id, at: b, mask: mask(b.rect(), round(b, 24*u)), grip: s, gripW: w})
}

func (b *slide) step(s *Surface, dt float64) bool {
	c := s.thing(b.e.Of[0])
	at := 1 - min(c.v, 1)
	if c.slide >= 0 {
		at = c.slide
	}
	return s.place(b.id).go_(at, dt, c.slide >= 0, 260)
}

func (b *slide) state(s *Surface) (x int, text string, open bool) {
	c, u := s.thing(b.e.Of[0]), s.look.u
	text = "Slide to unlock " + b.e.Name
	if c.v == 0 {
		text = b.e.Name + " unlocked"
	}
	if c.Kind == "alarm" {
		text = "Slide to turn it off"
		if c.v == 0 {
			text = "Slide to turn it on"
		}
	}
	if c.gone {
		text = b.e.Name + " not there"
	}
	return int(math.Round(b.at.x + 7*u + s.place(b.id).x*(b.at.w-b.gripW-14*u))), text, s.place(b.id).x > .5
}

func (b *slide) looks(s *Surface) string { return looks(b.state(s)) }

func (b *slide) draw(s *Surface, on *image.RGBA) {
	l, u := s.look, s.look.u
	x, text, open := b.state(s)
	mid := b.at.x + b.gripW + (b.at.w-b.gripW)/2
	if open {
		mid = b.at.x + (b.at.w-b.gripW)/2
	}
	words, size := l.words.fit(text, 25*u, b.at.w-b.gripW-40*u, false)
	l.words.say(on, word{words, size, false, l.t.onSlot}, mid, b.at.y+b.at.h/2, .5, b.r)
	blit(on, b.grip, x, int(b.at.y), b.r)
	corners(on, l.base, b.mask, int(25*u), b.r)
}

func (b *slide) grab(s *Surface, x, y float64) *finger {
	c := s.thing(b.e.Of[0])
	if !b.at.has(x, y) || c.gone || c.slide >= 0 {
		return nil
	}
	if at, _, _ := b.state(s); x < float64(at)-8*s.look.u || x > float64(at)+b.gripW+8*s.look.u {
		return nil
	}
	s.Click(Grip, .8)
	from := 1 - min(c.v, 1)
	c.slide = from
	c.held++
	return &finger{
		move: func(dx, _, _, _ float64) {
			v := min(max(from+dx/(b.at.w-b.gripW-14*s.look.u), 0), 1)
			s.ticks(c.slide*100, v*100, 0)
			c.slide = v
		},
		up: func() {
			open := c.slide > .92
			if from == 1 {
				open = c.slide > .3
			}
			c.slide = -1
			c.held--
			if open != (from == 1) {
				s.Click(Tap, 1)
				s.set(c, map[bool]float64{true: 0, false: 1}[open])
				c.calm = s.now + 8
			}
		},
	}
}

// ---------------------------------------------------------------- switches

type switches struct {
	still
	e    Elem
	each []box
	on   []*image.RGBA
}

func (l *look) addSwitches(e Elem, b box, things map[string]Item) {
	u, t := l.u, l.t
	l.hole(b, 20*u)
	y := &switches{still: still{b.rect()}, e: e}
	in := b.in(6 * u)
	n := float64(len(e.Of))
	for i, id := range e.Of {
		at := box{math.Round(in.x + in.w*float64(i)/n), in.y, math.Round(in.w / n), in.h}
		s := sprite(at.grow(0, 0, 0, 6*u))
		shadow(s, at, 15*u, 4*u, 8*u, .45)
		fill(s, at, round(at, 15*u), grade(at.y, at.y+at.h, []float64{0, 1}, []rgb{t.lip, t.key2}))
		y.each, y.on = append(y.each, at), append(y.on, s)
		text, size := l.words.fit(things[id].Name, 24*u, at.w-16*u, false)
		cx, cy := at.mid()
		l.words.say(s, word{text, size, false, t.txt}, cx, cy, .5, s.Rect)
		l.words.say(l.base, word{text, size, false, t.onSlot}, cx, cy, .5, l.base.Rect)
	}
	l.add(y)
}

func (y *switches) is(s *Surface) []bool {
	out := make([]bool, len(y.on))
	for i, id := range y.e.Of {
		out[i] = s.thing(id).v > 0 && !s.thing(id).gone
	}
	return out
}

func (y *switches) looks(s *Surface) string { return looks(y.is(s)) }

func (y *switches) draw(s *Surface, on *image.RGBA) {
	for i, lit := range y.is(s) {
		if lit {
			blit(on, y.on[i], 0, 0, y.r)
		}
	}
}

func (y *switches) grab(s *Surface, px, py float64) *finger {
	for i, b := range y.each {
		if c := s.thing(y.e.Of[i]); b.has(px, py) && !c.gone {
			s.Click(Tap, .8)
			return &finger{tap: func() { s.set(c, c.other()); s.lit = "" }}
		}
	}
	return nil
}

// --------------------------------------------------------------------- key

type key struct {
	still
	e        Elem
	hit      box
	up, down *image.RGBA
	led      box
}

func (l *look) addKey(e Elem, b box) {
	u, t := l.u, l.t
	b = box{math.Round(b.x), b.y, math.Round(b.w), b.h}
	k := &key{e: e, hit: b.grow(9*u, 6*u, 9*u, 20*u), led: box{b.x + b.w/2 - 22*u, b.y + 14*u, 44 * u, 6 * u}}
	area := b.grow(28*u, 2*u, 28*u, 32*u)
	k.r = area.rect().Intersect(l.base.Rect)
	for down := range 2 {
		s := image.NewRGBA(k.r)
		f, foot, dy, soft, much := b, 11*u, 18*u, 20*u, .33
		if down == 1 {
			f, foot, dy, soft = b.move(0, 9*u), 2*u, 4*u, 6*u
		}
		shadow(s, f, 20*u, dy, soft, much)
		under := f.move(0, foot)
		fill(s, under, round(under, 20*u), flat(t.dip, 1))
		c, ink := grade(f.y, f.y+f.h, []float64{0, .12, 1}, []rgb{t.lip, t.key, t.key2}), t.txt
		if e.Main {
			c, ink = flat(t.big, 1), t.bigTxt
		}
		if e.Color.a != "" {
			ink = t.color(e.Color.a, ink)
		}
		fill(s, f, round(f, 20*u), c)
		cx, cy := f.mid()
		if e.Light != "" {
			led := k.led.move(0, f.y-b.y)
			fill(s, led, round(led, 3*u), flat(t.dip, 1))
			cy += 3 * u
		}
		big := 31 * u
		if e.Type.a > 0 {
			big = e.Type.a * u
		}
		text, size := l.words.fit(e.Name, big, b.w-22*u, true)
		if sub, high := l.words.wrap(e.Sub, max(22*u, big*.42), b.w-44*u, 2, false); e.Path != "" {
			d := min(big*1.5, b.h*.6)
			fill(s, box{cx - d/2, cy - d/2, d, d}, drawn(readPath(e.Path), box{cx - d/2, cy - d/2, d, d}, max(e.View, 1)), flat(ink, 1))
		} else if e.Sub != "" && e.Type.a > 0 {
			all := size + float64(len(sub))*high*1.3
			l.words.say(s, word{text, size, true, ink}, cx, cy-all/2+size*.5, .5, s.Rect)
			for i, line := range sub {
				l.words.lay(s, line, cx, cy-all/2+size+high*(.9+1.3*float64(i)), .5, high, ink, s.Rect)
			}
		} else if e.Sub == "" {
			l.words.say(s, word{text, size, true, ink}, cx, cy, .5, s.Rect)
		} else {
			l.words.say(s, word{text, size, true, ink}, cx, cy-15*u, .5, s.Rect)
			text, size = l.words.fit(e.Sub, 22*u, b.w-24*u, false)
			l.words.say(s, word{text, size, false, ink}, cx, cy+18*u, .5, s.Rect)
		}
		if down == 1 {
			k.down = s
		} else {
			k.up = s
		}
	}
	l.add(k)
}

func (k *key) alight(s *Surface) bool {
	switch k.e.Light {
	case "":
		return false
	case "set":
		for id, v := range k.e.Set {
			c := s.byID[id]
			if c == nil || v == 0 && c.v > 0 || math.Abs(c.v-v) > 2 && !(v > 0 && c.v > 0 && !c.Dim) {
				return false
			}
		}
		return true
	case "last":
		return k.e.Press != "" && s.lit == k.e.Press
	case "page":
		return s.look.page == k.e.Page-1
	}
	c := s.byID[k.e.Light]
	return c != nil && c.v > 0 && !c.gone
}

func (k *key) looks(s *Surface) string { return looks(s.down == part(k), k.alight(s)) }

func (k *key) draw(s *Surface, on *image.RGBA) {
	led, of := k.led, k.up
	if s.down == part(k) {
		of, led = k.down, led.move(0, 9*s.look.u)
	}
	blit(on, of, 0, 0, k.r)
	if k.alight(s) {
		fill(on, led, round(led, 3*s.look.u), flat(s.look.t.hot, 1))
	}
}

func (k *key) grab(s *Surface, x, y float64) *finger {
	if !k.hit.has(x, y) {
		return nil
	}
	s.Click(Tap, 1)
	s.down = k
	return &finger{
		tap: func() { s.press(k.e) },
		up:  func() { s.Lift(); s.down = nil },
	}
}
