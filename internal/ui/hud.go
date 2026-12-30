package ui

import (
	"fmt"
	"image"
	"math"
	"time"

	"github.com/bruhautomation/openigor/internal/paint"
)

// hud is a small pill over everything, for a moment: a level that changed, or a few words.
type hud struct {
	icon, text string
	level      float64
	till       time.Time
	t          glide
	on, sign   bool
	was        image.Rectangle
	lastKey    string
}

func (h *hud) bar(icon string, level float64, now time.Time) {
	h.icon, h.level, h.text, h.till = icon, level, "", now.Add(1300*time.Millisecond)
}

// Say shows a few words.
func (s *Shell) Say(icon, text string) {
	s.hud.icon, s.hud.text, s.hud.till = icon, text, s.clock().Add(3500*time.Millisecond)
}

func (h *hud) lay(s *Shell, img *image.RGBA, dirty []image.Rectangle, moving *bool) (*image.RGBA, []image.Rectangle) {
	h.t.to = 0
	if s.now.Before(h.till) {
		h.t.to, h.sign = 1, false
	} else if s.Watched { // a small sign, for as long as the camera is on
		h.t.to, h.sign, h.icon, h.text = 1, true, "camera", ""
	}
	if h.t.v == 0 && h.t.to == 0 {
		h.on = false
		return img, dirty
	}
	if h.t.step(s.dt, 14) {
		*moving = true
	}
	if h.t.v == 0 {
		h.on = false
		return img, dirty
	}
	u := s.u
	wide, tall := 380*u, 74*u
	if h.text != "" {
		wide = min(paint.Width(paint.Regular, 28*u, h.text)+130*u, float32(s.w)-40*u)
	}
	if h.sign {
		wide, tall = 52*u, 52*u
	}
	x, y := (float32(s.w)-wide)/2, -tall+(tall+34*u)*float32(h.t.v)
	r := paint.Box(x-24*u, y-24*u, wide+48*u, tall+60*u).Intersect(image.Rect(0, 0, s.w, s.h))
	key := fmt.Sprint(h.icon, h.text, math.Round(h.level*200), h.sign, r)
	if h.on && key == h.lastKey && len(dirty) == 0 && s.shown == s.mixed.RGBA {
		return s.mixed.RGBA, nil
	}
	c := s.mixed
	if img != c.RGBA {
		if !h.on || s.shown != c.RGBA {
			c.Copy(img, 0, 0)
			dirty = []image.Rectangle{c.Rect}
		} else {
			dirty = join(join(dirty, h.was), r)
			for _, d := range dirty {
				c.In(d).Copy(img, 0, 0)
			}
		}
	}
	h.on, h.was, h.lastKey = true, r, key
	k := s.look
	c.Shadow(x, y+8*u, wide, tall, tall/2, 22*u, ink(0).At(.5))
	c.Round(x, y, wide, tall, tall/2, paint.Mix(k.top, k.text, .10))
	c.Edge(x, y, wide, tall, tall/2, 1.5*u, k.text.At(.16))
	if h.sign {
		c.Icon(h.icon, x+tall/2, y+tall/2, 28*u, k.accent)
		return c.RGBA, dirty
	}
	c.Icon(h.icon, x+44*u, y+tall/2, 36*u, k.accent)
	if h.text != "" {
		c.Text(paint.Regular, 28*u, paint.Fit(paint.Regular, 28*u, h.text, wide-120*u), x+78*u, y+tall/2, 0, k.text)
	} else {
		bx, bw := x+84*u, wide-84*u-40*u
		c.Round(bx, y+tall/2-6*u, bw, 12*u, 6*u, k.text.At(.18))
		c.Round(bx, y+tall/2-6*u, max(bw*float32(h.level), 12*u), 12*u, 6*u, k.accent)
	}
	return c.RGBA, dirty
}

// lamp is the light behind the picture.
type lamp struct {
	now, share float64
	lux        float64
	at         time.Time
}

func (l *lamp) beat(s *Shell, now time.Time) {
	b := s.dev.Backlight
	if b == nil || s.sleeping {
		if b != nil && l.now != 0 {
			l.now = 0
			_ = b.Set(0)
		}
		return
	}
	if s.dev.Light != nil && now.Sub(l.at) > 900*time.Millisecond {
		l.at = now
		if v, err := s.dev.Light.Lux(); err == nil {
			if l.lux == 0 {
				l.lux = v + .01
			}
			l.lux += (v - l.lux) * .3
		}
	}
	want := s.Set.Num("bright.level") / 100
	l.share = 1
	if s.night {
		want = s.Set.Num("night.bright") / 100
	} else if s.dev.Light != nil && s.Set.Is("bright.auto") {
		// What the eye calls half as bright is a tenth of the light.
		l.share = min(max(.22+.78*math.Log10(1+l.lux)/math.Log10(1+350), .22), 1)
		want = max(want*l.share, s.Set.Num("bright.least")/100)
	}
	if s.saved.to == 1 {
		want *= s.Set.Num("saver.bright") / 100
	}
	if b := s.Battery; b != nil && !b.Plugged && b.Percent >= 0 && b.Percent < 20 && s.Set.Is("battery.save") {
		want *= .5
	}
	if l.now < 0 {
		l.now = want
	}
	if d := want - l.now; math.Abs(d) > .004 {
		k := .16
		if len(s.fingers) > 0 || d > .3 {
			k = .6
		}
		l.now += d * k
	} else {
		l.now = want
	}
	_ = b.Set(max(l.now, .004))
}
