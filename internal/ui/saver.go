package ui

import (
	"fmt"
	"image"
	"math"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/bruhautomation/igor/internal/paint"
	"github.com/bruhautomation/igor/internal/settings"
)

// saver is one screensaver. It draws on c, which has what it drew last, and answers where it drew and
// when it wants to be asked again.
type saver interface {
	draw(s *Shell, c *paint.Canvas, first bool) ([]image.Rectangle, time.Duration)
}

// kind is which screensaver it is time for.
func (s *Shell) kind() string {
	k := s.Set.Str("saver.kind")
	if s.night {
		if n := s.Set.Str("night.saver"); n != "same" {
			k = n
		}
	}
	if k == "mix" {
		all := strings.Split(s.Set.Str("saver.mix"), ",")
		if len(all) == 0 || all[0] == "" {
			return "clock"
		}
		n := s.now.Unix() / int64(max(s.Set.Num("saver.mix_every"), 1)*60)
		k = all[int(n)%len(all)]
	}
	return k
}

type saving struct {
	shade  *image.Alpha // behind the time, kept
	shaded [2]float32
	kind   string
	it     saver
	out    *paint.Canvas // with the time on it
	clean  *paint.Canvas // and without
	info   string
	at     image.Rectangle
	first  bool
	spot   image.Point
	roam   time.Time
}

func (g *saving) draw(*Shell, *paint.Canvas, bool) ([]image.Rectangle, time.Duration) { return nil, 0 }

func (s *Shell) drawSaver() (*image.RGBA, []image.Rectangle, time.Duration) {
	kind := s.kind()
	g, _ := s.saver.(*saving)
	if g == nil || g.kind != kind || g.out.W() != s.w || g.out.H() != s.h {
		g = &saving{kind: kind, out: paint.New(s.w, s.h), clean: paint.New(s.w, s.h), first: true}
		switch kind {
		case "photos":
			g.it = &photoSaver{}
		case "aurora":
			g.it = &aurora{}
		case "stars":
			g.it = &stars{}
		case "calendar":
			g.it = &calendarSaver{}
		case "dark":
			g.it = dark{}
		default:
			g.it = &clockSaver{}
			if f, _ := s.Own.Face(kind); f != nil {
				g.it = &ownSaver{id: kind}
			}
		}
		s.saver = g
	}
	dirty, again := g.it.draw(s, g.clean, g.first)
	if g.first {
		dirty = []image.Rectangle{g.out.Rect}
	}
	info, r, draw := s.saverInfo(g)
	if info != g.info || r != g.at {
		if !g.first {
			dirty = join(join(dirty, g.at), r)
		}
		g.info, g.at = info, r
	}
	for _, d := range dirty {
		on := g.out.In(d)
		on.Copy(g.clean.RGBA, 0, 0)
		if draw != nil && r.Overlaps(d) {
			draw(on)
		}
	}
	g.first = false
	return g.out.RGBA, dirty, again
}

// saverInfo is the time and the weather over a screensaver.
func (s *Shell) saverInfo(g *saving) (string, image.Rectangle, func(*paint.Canvas)) {
	mode := s.Set.Str("saver.info")
	if mode == "none" || g.kind == "clock" || g.kind == "calendar" || g.kind == "dark" || settings.OwnFace(g.kind) {
		return "", image.Rectangle{}, nil
	}
	u, w, h := s.u, float32(s.w), float32(s.h)
	now, half := s.clockText()
	line := s.time().Format("Monday, January 2")
	icon, temp := "", ""
	if wt := s.Weather; wt != nil && mode == "corner" && wt.Sky != "" {
		icon, _ = sky(wt.Sky)
		temp = degrees(wt.Temp)
	}
	size := 108 * u
	wide := max(paint.Width(bold, size, "00:00")+70*u, paint.Width(plain, 28*u, line)+20*u) + 40*u
	if temp != "" {
		wide = max(wide, paint.Width(plain, 28*u, line)+paint.Width(bold, 34*u, temp)+130*u)
	}
	tall := 190 * u
	event, when, tone := "", "", ink(0)
	if l := s.next(1); len(l) > 0 && s.Set.Is("saver.event") {
		event, when, tone = l[0].Name, s.soon(l[0]), s.tint(l[0].Color, s.look)
		event = paint.Fit(bold, 28*u, event, min(560*u, w-120*u-paint.Width(plain, 28*u, when)))
		wide = max(wide, paint.Width(bold, 28*u, event)+paint.Width(plain, 28*u, when)+90*u)
		tall += 50 * u
	}
	x, y := 34*u, h-tall-26*u
	switch s.Set.Str("saver.info_at") {
	case "right":
		x = w - wide - 34*u
	case "roam":
		if g.roam.IsZero() || s.now.Sub(g.roam) > time.Minute {
			g.roam = s.now
			g.spot = image.Pt(rand.IntN(max(int(w-wide-68*u), 1)), rand.IntN(max(int(h-tall-60*u), 1)))
		}
		x, y = 34*u+float32(g.spot.X), 30*u+float32(g.spot.Y)
	}
	white := ink(0xffffff)
	if s.night {
		white = looks["night"].text
	}
	key := now + half + line + icon + temp + event + when + fmt.Sprint(s.night)
	return key, s.box(x-60*u, y-50*u, wide+120*u, tall+100*u), func(c *paint.Canvas) {
		if g.kind == "photos" { // enough shade to read it on snow
			if at := [2]float32{wide, tall}; g.shade == nil || g.shaded != at {
				g.shade, g.shaded = paint.ShadowMask(wide-20*u, tall-40*u, 60*u, 60*u), at
			}
			c.Mask(g.shade, int(x-60*u), int(y-40*u), ink(0).At(.42))
		}
		tw := c.Digits(bold, size, now, x+10*u, y+62*u, 0, white)
		if half != "" {
			c.Text(bold, 26*u, half, x+20*u+tw, y+38*u, 0, white.At(.85))
		}
		ly := y + 150*u
		lw := c.Text(plain, 28*u, line, x+14*u, ly, 0, white.At(.92))
		if temp != "" {
			c.Icon(icon, x+14*u+lw+44*u, ly, 40*u, white)
			c.Text(bold, 32*u, temp, x+14*u+lw+74*u, ly, 0, white)
		}
		if event != "" {
			c.Round(x+14*u, ly+34*u, 6*u, 32*u, 3*u, tone)
			tw := c.Text(bold, 28*u, event, x+32*u, ly+50*u, 0, white)
			c.Text(plain, 28*u, when, x+32*u+tw+18*u, ly+50*u, 0, white.At(.85))
		}
	}
}

type dark struct{}

func (dark) draw(s *Shell, c *paint.Canvas, first bool) ([]image.Rectangle, time.Duration) {
	if first {
		c.Fill(c.Rect, ink(0))
		return []image.Rectangle{c.Rect}, time.Second
	}
	return nil, time.Second
}

// photoSaver shows photos.
type photoSaver struct {
	now, next *Photo
	since     time.Time
	came      time.Time // when the next one began to come
	asked     time.Time
	fast      bool // somebody waits for it
	sub       saver
	pan       int
	began     time.Time
}

func (p *photoSaver) draw(s *Shell, c *paint.Canvas, first bool) ([]image.Rectangle, time.Duration) {
	full := []image.Rectangle{c.Rect}
	every := time.Duration(s.Set.Num("photos.every") * float64(time.Second))
	if s.leaf && p.next != nil { // it is asked for faster than they come
		p.now, p.next, p.since, p.sub, p.pan = p.next, nil, p.came, nil, -1
	}
	if p.next == nil && (p.now == nil || s.leaf || s.now.Sub(p.since) > every) && (s.leaf || s.now.Sub(p.asked) > 300*time.Millisecond) {
		p.asked = s.now
		if p.next = s.Do.Photo(s.w, s.h); p.next != nil {
			p.came, p.fast, s.leaf = s.now, s.leaf, false
			if p.now == nil && p.sub == nil { // the first one is there from the start
				p.now, p.next, p.since, p.pan = p.next, nil, s.now, -1
				first = true
			}
		}
	}
	// Without any, the clock keeps the place; one that is on its way is waited for.
	if p.began.IsZero() {
		p.began = s.now
	}
	if p.now == nil && p.next == nil && p.sub == nil && !s.waited && s.now.Sub(p.began) < 4*time.Second {
		if first {
			c.Fill(c.Rect, ink(0))
			return full, 50 * time.Millisecond
		}
		return nil, 50 * time.Millisecond
	}
	if p.now == nil && p.next == nil {
		if p.sub == nil {
			p.sub = &clockSaver{}
			first = true
		}
		return p.sub.draw(s, c, first)
	}
	place := func(m *Photo, t float64) (int, int) {
		b := m.Image.Rect
		ox, oy := b.Dx()-s.w, b.Dy()-s.h
		if ox <= 0 && oy <= 0 {
			return 0, 0
		}
		return -int(float64(ox) * t), -int(float64(oy) * t)
	}
	drift := func(m *Photo, since time.Time) float64 {
		if !s.Set.Is("photos.move") {
			return .5
		}
		return min(s.now.Sub(since).Seconds()/(every.Seconds()+2), 1)
	}
	if p.next != nil {
		t := s.now.Sub(p.came).Seconds() / 1.1
		if p.fast {
			t *= 3
		}
		how := s.Set.Str("photos.change")
		if p.now == nil && how == "slide" {
			how = "fade"
		}
		if t >= 1 || how == "none" {
			p.now, p.next, p.since, p.sub, p.pan = p.next, nil, p.came, nil, -1
			x, y := place(p.now, drift(p.now, p.since))
			c.Copy(p.now.Image, x, y)
			return full, 200 * time.Millisecond
		}
		e := smooth(0, 1, t)
		x, y := place(p.next, drift(p.next, p.came))
		if how == "slide" {
			at := int(float64(s.w) * (1 - e))
			ox, oy := place(p.now, drift(p.now, p.since))
			c.In(image.Rect(0, 0, at, s.h)).Copy(p.now.Image, ox+at-s.w, oy)
			c.In(image.Rect(at, 0, s.w, s.h)).Copy(p.next.Image, x+at, y)
			return full, 0
		}
		if p.now != nil {
			ox, oy := place(p.now, drift(p.now, p.since))
			c.Cross(p.now.Image, ox, oy, p.next.Image, x, y, float32(e))
			return full, 0
		}
		if first || p.sub == nil {
			c.Fill(c.Rect, ink(0))
		} else {
			c.Fill(c.Rect, ink(0).At(.25))
		}
		c.Blend(p.next.Image, x, y, float32(e))
		return full, 0
	}
	if first { // it comes back to what it showed
		p.pan = -1
	}
	if x, y := place(p.now, drift(p.now, p.since)); x*4096+y != p.pan {
		p.pan = x*4096 + y
		c.Copy(p.now.Image, x, y)
		return full, 50 * time.Millisecond
	}
	return nil, 100 * time.Millisecond
}

// clockSaver is a clock that wanders a little, so that no pixel is always lit.
type clockSaver struct{ key string }

func (p *clockSaver) draw(s *Shell, c *paint.Canvas, first bool) ([]image.Rectangle, time.Duration) {
	face := s.Set.Str("clock.saver")
	key := s.clockKey(face)
	if !first && key == p.key {
		return nil, 50 * time.Millisecond
	}
	minute := s.time().Format("1504")
	whole := first || !strings.HasPrefix(strings.ReplaceAll(p.key, ":", ""), minute) || face != "dial"
	p.key = key
	k := s.look
	if k.light {
		k = looks["green"]
	}
	u, w, h := s.u, float32(s.w), float32(s.h)
	n := float64(s.time().Unix() / 60)
	cx, cy := w/2+float32(math.Sin(n*.7))*22*u, h*.47+float32(math.Cos(n*.9))*16*u
	size := min(w*.92, 1000*u)
	if face == "dial" {
		size = min(w, h) * .74
		cy = h*.45 + float32(math.Cos(n*.9))*10*u
	} else if face == "words" {
		size = min(w*.86, 860*u)
	}
	r := c.Rect
	if !whole {
		r = s.box(cx-size/2, cy-size/2, size, size).Intersect(c.Rect)
	}
	on := c.In(r)
	on.Fill(r, ink(0x020304))
	s.clockFace(on, face, cx, cy, size, k)
	y := cy + size*.30
	if face == "dial" {
		y = h - 44*u
	}
	on.Text(plain, 32*u, s.time().Format("Monday, January 2"), w/2, min(y, h-44*u), .5, k.dim)
	return []image.Rectangle{r}, 50 * time.Millisecond
}

// share is a setting in percent, 1 for 100.
func (s *Shell) share(key string) float64 { return s.Set.Num(key) / 100 }

// mood is how fast or strong the aurora or the stars are: at night their own, where night has one of its own.
func (s *Shell) mood(key string) float64 {
	if s.night && s.Set.Str("night.saver") != "same" {
		key = "night." + key
	}
	return s.share(key)
}

// flow is time that runs faster or slower: a new speed goes on from where it was.
type flow struct {
	t    float64
	last time.Time
}

func (p *flow) at(now time.Time, speed float64) float64 {
	if p.last.IsZero() {
		p.t = float64(now.UnixMilli()) / 1000 * speed
	} else {
		p.t += min(max(now.Sub(p.last).Seconds(), 0), .25) * speed
	}
	p.last = now
	return p.t
}

// aurora is slow curtains of light, made small and drawn large.
type aurora struct {
	flow  flow
	small *paint.Canvas
	rows  *paint.Canvas
	sky   *paint.Canvas
}

func (p *aurora) draw(s *Shell, c *paint.Canvas, first bool) ([]image.Rectangle, time.Duration) {
	const k = 8
	sw, sh := s.w/k+2, s.h/k+2
	if p.small == nil {
		p.small = paint.New(sw, sh)
	}
	t, strong := p.flow.at(s.now, s.mood("aurora.speed")), s.mood("aurora.strength")
	a, b := s.look.accent, looks["blue"].accent
	warm := s.night && s.Set.Is("night.red")
	if s.look.light {
		a = looks["green"].accent
	}
	d := looks["violet"].accent
	if warm {
		a, b, d = ink(0xd4683a), ink(0xa03c28), ink(0x7a2a3c)
	}
	col := func(i paint.Ink) [3]float64 { return [3]float64{float64(i.R), float64(i.G), float64(i.B)} }
	ca, cb, cd := col(a), col(b), col(d)
	type curtain struct {
		c              [3]float64
		base, sp, freq float64
		off, bright    float64
	}
	cs := []curtain{{ca, .60, .11, 1.0, 0, .85}, {cb, .48, .083, 1.5, 2.1, .55}, {cd, .70, .067, .8, 4.2, .42}}
	n := len(cs)
	foot, lit := make([]float64, sw*n), make([]float64, sw*n)
	for x := range sw {
		fx := float64(x) / float64(sw) * 2 * math.Pi
		for i, q := range cs {
			foot[x*n+i] = q.base + .10*math.Sin(fx*q.freq+t*q.sp+q.off) + .05*math.Sin(fx*2.7*q.freq-t*q.sp*1.7+q.off)
			ray := .62 + .22*math.Sin(fx*7*q.freq+t*q.sp*5+q.off) + .16*math.Sin(fx*13*q.freq-t*q.sp*7)
			lit[x*n+i] = strong * q.bright * max(ray, 0) * (.72 + .28*math.Sin(t*.23+q.off))
		}
	}
	var fall [256]float64
	for i := range fall {
		fall[i] = math.Exp(-float64(i) / 256 * 5.2)
	}
	paint.Each(p.small.Rect, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			fy := float64(y) / float64(sh)
			row := p.small.Pix[y*p.small.Stride:]
			for x := range sw {
				r, g, bl := 3+5*fy, 6+7*fy, 14+12*fy
				if warm {
					r, g, bl = 9+7*fy, 3+3*fy, 2+3*fy
				}
				for i, q := range cs {
					up := foot[x*n+i] - fy // above the foot it fades slowly, below it at once
					v := 0.
					if up >= 0 {
						if up < .999 {
							v = fall[int(up*256)] * min(up*14+.15, 1)
						}
					} else if up > -.05 {
						v = .15 * (1 + up*20)
					}
					v *= lit[x*n+i]
					r, g, bl = r+q.c[0]*v, g+q.c[1]*v, bl+q.c[2]*v
				}
				row[4*x], row[4*x+1], row[4*x+2] = uint8(min(r, 255)), uint8(min(g, 255)), uint8(min(bl, 255))
			}
		}
	})
	c.Grow(p.small.RGBA, k)
	return []image.Rectangle{c.Rect}, 66 * time.Millisecond
}

// stars come towards you, slowly.
type stars struct {
	at   [][3]float32
	warm bool
	back *paint.Canvas
}

func (p *stars) draw(s *Shell, c *paint.Canvas, first bool) ([]image.Rectangle, time.Duration) {
	w, h, u := float32(s.w), float32(s.h), s.u
	if warm := s.night && s.Set.Is("night.red"); p.at == nil || warm != p.warm {
		p.at, p.warm = make([][3]float32, 0, 420), warm
		p.back = paint.New(s.w, s.h)
		if warm {
			p.back.Fade(p.back.Rect, ink(0x0a0403), ink(0x040101))
			p.back.Glow(w*.3, h*.4, w*.6, ink(0x8a3a1e).At(.13))
		} else {
			p.back.Fade(p.back.Rect, ink(0x04060f), ink(0x010207))
			p.back.Glow(w*.3, h*.4, w*.6, ink(0x3a56b8).At(.16))
			p.back.Glow(w*.75, h*.65, w*.5, ink(0x6a4a9e).At(.10))
		}
	}
	strong := s.mood("stars.strength")
	for many := int(210 * strong); len(p.at) != many; {
		if len(p.at) > many {
			p.at = p.at[:many]
			break
		}
		p.at = append(p.at, [3]float32{rand.Float32()*2 - 1, rand.Float32()*2 - 1, rand.Float32()*.95 + .05})
	}
	c.Copy(p.back.RGBA, 0, 0)
	step, tw := float32(max(s.dt, .04)*.035*s.mood("stars.speed")), float64(s.now.UnixMilli()%3600000)/1000
	warm := s.night && s.Set.Is("night.red")
	for i := range p.at {
		q := &p.at[i]
		if q[2] -= step; q[2] < .04 {
			*q = [3]float32{rand.Float32()*2 - 1, rand.Float32()*2 - 1, 1}
		}
		x, y := w/2+q[0]/q[2]*w*.42, h/2+q[1]/q[2]*h*.42
		if x < -30 || y < -30 || x > w+30 || y > h+30 {
			q[2] = 0
			continue
		}
		near := 1 - q[2]
		a := min((1-q[2])*3, 1) * (.5 + .5*near)
		// Each twinkles a little, at its own pace.
		a = min(a*float32(.55+.45*strong), 1) * (.78 + .22*float32(math.Sin(tw*(1.1+float64(i%9)*.31)+float64(i)*2.4)))
		r := (1.5 + 3.2*near*near) * u
		if near > .72 {
			glow := ink(0xaac8ff)
			if warm {
				glow = ink(0xff9a6a)
			}
			c.Glow(x, y, r*6, glow.At(a*.35*float32(min(strong, 1.6))))
		}
		col := ink(0xffffff)
		if i%7 == 0 {
			col = ink(0xffdcb0)
		} else if i%5 == 0 {
			col = ink(0xb8d2ff)
		}
		if warm {
			col = [...]paint.Ink{ink(0xffc9a0), ink(0xff9a6a), ink(0xe8a583)}[i%3]
		}
		c.Disc(x, y, r, col.At(a))
	}
	return []image.Rectangle{c.Rect}, 50 * time.Millisecond
}
