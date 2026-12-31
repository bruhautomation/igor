package ui

import (
	"fmt"
	"image"
	"math"

	"github.com/bruhautomation/openigor/internal/paint"
	"github.com/bruhautomation/openigor/internal/voice"
)

// light is a conversation as moving light: a wave, an orb, or a glow along the edge of the screen. The
// bars are the fourth way to show one. Each has four stages: it flares up when it begins to listen, breathes
// until somebody speaks, moves with the voice, and runs while it thinks.
type light struct {
	t     float64 // its clock, which goes faster while more happens
	loud  float64 // how loud it is, smoothed
	busy  float64 // 1 while it thinks
	round float64 // how far the glow has run round the edge, 0 to 1
	n     int
	flare float64 // 1 when it begins to listen, and gone within a second
	calm  float64 // 1 while it listens and nobody speaks yet
	near  float64 // 1 when it hears somebody
	was   voice.Phase
	old   [64]float64 // how loud it was, 60 a second and rounded off, so that a voice travels
	oldAt int
	since float64
	veil  [4]paint.Veil
	rim   [4][]spot // where the dots of the glow are, which stays
	rimOf image.Rectangle
}

func (l *light) step(dt float64, p voice.Phase, level float64, ringing bool) {
	loud, busy := 0., 0.
	switch {
	case ringing:
		loud = .25 + .6*math.Pow(math.Max(0, math.Sin(l.t*4)), 2)
	case p == voice.Listening || p == voice.Replying:
		loud = math.Min(level*1.15, 1)
	case p == voice.Thinking:
		busy = 1
	}
	if p == voice.Listening && l.was != p && !ringing {
		l.flare, l.near = 1, 0
	}
	l.was = p
	l.flare *= math.Exp(-dt * 3.2)
	if p == voice.Listening && level > .3 {
		l.near += (1 - l.near) * math.Min(dt*9, 1)
	} else {
		l.near *= math.Exp(-dt * .9)
	}
	calm := 0.
	if p == voice.Listening && !ringing {
		calm = 1 - l.near
	}
	l.calm += (calm - l.calm) * math.Min(dt*6, 1)
	quick := 20. // up fast, down slowly, as a voice sounds
	if loud < l.loud {
		quick = 6
	}
	l.loud += (loud - l.loud) * math.Min(dt*quick, 1)
	l.busy += (busy - l.busy) * math.Min(dt*4, 1)
	for l.since += dt; l.since >= 1./60; l.since -= 1. / 60 {
		l.oldAt = (l.oldAt + 1) % len(l.old)
		last := l.old[(l.oldAt+len(l.old)-1)%len(l.old)]
		l.old[l.oldAt] = last + (l.loud-last)*.3
		if l.since > 1 {
			l.since = 1
		}
	}
	l.t += dt * (1 + .9*l.loud + .5*l.busy)
	l.round = math.Mod(l.round+dt*(.06+.42*l.busy), 1)
	l.n++
}

// past is how loud it was some seconds ago, up to one.
func (l *light) past(ago float64) float64 {
	at := math.Min(math.Max(ago, 0)*60, float64(len(l.old)-2))
	i := int(at)
	f := at - float64(i)
	n := len(l.old)
	return l.old[(l.oldAt-i+n)%n]*(1-f) + l.old[(l.oldAt-i-1+n)%n]*f
}

// breath is slow, from 0 to 1, and only there while it waits for somebody to speak.
func (l *light) breath() float64 { return l.calm * (.5 + .5*math.Sin(l.t*2.4)) }

// tones are three colors beside each other: the one that was chosen, and one to each side of it.
func (k look) tones(night bool) (a, b, c paint.Ink) {
	far := float32(48)
	if night {
		far = 12
	}
	return k.accent, paint.Turned(k.accent, far), paint.Turned(k.accent, -far*.8)
}

func fsin(v float64) float32 { return float32(math.Sin(v)) }

// The sine and the falling exponential, out of tables: they are asked for some hundred thousand times a
// second.
var sines, falls = func() (s, f [1025]float32) {
	for i := range s {
		s[i], f[i] = fsin(float64(i)*2*math.Pi/1024), fexp(-float32(i)/100)
	}
	return
}()

func qsin(v float32) float32 {
	v *= 1024 / (2 * math.Pi)
	i := int(math.Floor(float64(v)))
	f := v - float32(i)
	return sines[i&1023]*(1-f) + sines[i&1023+1]*f
}

// fall is e to the power of -v.
func fall(v float32) float32 {
	v = max(v, 0) * 100
	if v >= 1023 {
		return 0
	}
	i := int(v)
	f := v - float32(i)
	return falls[i]*(1-f) + falls[i+1]*f
}

// spot is a dot of the glow: how far it is from the edge, and in which direction from the middle, of 1024.
type spot struct {
	deep float32
	way  uint16
}

// ease goes from 0 at a to 1 at b, softly.
func ease(a, b, v float32) float32 { v = paint.Clamp((v - a) / (b - a)); return v * v * (3 - 2*v) }

func fexp(v float32) float32 { return float32(math.Exp(float64(v))) }

// talking is what shows a conversation, in the way that was chosen, around a middle.
func (s *Shell) talking(k look, how string, cx, cy, size float32) []part {
	w, h, u, l := float32(s.w), float32(s.h), s.u, &s.glow
	key := fmt.Sprint(l.n)
	night := s.night && s.Set.Is("night.red")
	switch how {
	case "wave":
		r := s.box(0, cy-size*.75, w, size*1.5)
		return []part{{id: "wave", r: r, key: key, draw: func(c *paint.Canvas) {
			c.Veil(r, l.wave(l.veil[0].Size(r.Dx()/5, r.Dy()/3), k, night))
		}}}
	case "orb":
		out := size * 1.05
		r := s.box(cx-out, cy-out, out*2, out*2)
		return []part{{id: "orb", r: r, key: key, draw: func(c *paint.Canvas) {
			c.Veil(r, l.orb(l.veil[0].Size(r.Dx()/5, r.Dy()/5), k, night))
		}}}
	case "edge":
		deep := int(150 * u)
		l.rims(s.w, s.h)
		var parts []part
		for i, r := range []image.Rectangle{image.Rect(0, 0, s.w, deep), image.Rect(0, s.h-deep, s.w, s.h), image.Rect(0, deep, deep, s.h-deep), image.Rect(s.w-deep, deep, s.w, s.h-deep)} {
			parts = append(parts, part{id: fmt.Sprint("edge", i), r: r, key: key, draw: func(c *paint.Canvas) {
				c.Veil(r, l.edge(l.veil[i].Size(r.Dx()/6, r.Dy()/6), i, k, night, r, w, h, u))
			}})
		}
		return parts
	}
	b := s.bars
	return []part{{id: "bars", r: s.box(cx-size*.6, cy-size*.55, size*1.2, size*1.1), key: b.key(), draw: func(c *paint.Canvas) { b.draw(c, cx, cy, size, k.accent) }}}
}

// wave is four ribbons of light across the screen that swing with the voice.
func (l *light) wave(v *paint.Veil, k look, night bool) *paint.Veil {
	a, b, c := k.tones(night)
	type ribbon struct {
		at, thick []float32
		k         paint.Ink
	}
	var all [4]ribbon
	high := make([]float64, v.W) // the voice goes from the middle to both sides
	for x := range high {
		p := float64(x) / float64(v.W-1)
		high[x] = .10 + .10*l.breath() + .16*l.near + .95*l.past(math.Abs(p-.5)*.3) + .10*l.busy + .45*l.flare
	}
	for i := range all {
		r := ribbon{make([]float32, v.W), make([]float32, v.W), [4]paint.Ink{a, b, c, a}[i]}
		n := float64(i)
		for x := range r.at {
			p := float64(x) / float64(v.W-1)
			env := math.Pow(math.Sin(p*math.Pi), 2.2)
			y := math.Sin(p*(7+n*1.9)+l.t*(2.1+n*.55)+n*1.7) * .62
			y += math.Sin(p*(13-n*1.3)-l.t*(1.6+n*.4)+n) * .30
			r.at[x] = float32(y*env*math.Min(high[x], 1)*(1-n*.17))*.43 + .5
			r.thick[x] = float32(.010+.012*env) * [4]float32{1, .8, .8, 2.6}[i]
		}
		all[i] = r
	}
	much := [4]float32{1, .75, .75, .28}
	sides := make([]float32, v.W)
	for i := range sides {
		x := float32(i) / float32(v.W-1)
		run := x - (float32(math.Mod(l.round*2, 1))*1.5 - .25) // while it thinks, a light runs along them
		sides[i] = ease(0, .34, min(x, 1-x)) * (1 - .6*float32(l.busy)*(1-fall(run*run*22)))
	}
	v.Each(func(i int, x, y float32) paint.Ink {
		i %= v.W
		side := sides[i]
		up := paint.Clamp(min(y, 1-y) * 8)
		var red, green, blue, sum float32
		for n := range all {
			r := &all[n]
			d := (y - r.at[i]) / r.thick[i]
			g := much[n] / (1 + d*d*.55)
			red, green, blue, sum = red+float32(r.k.R)*g, green+float32(r.k.G)*g, blue+float32(r.k.B)*g, sum+g
		}
		if sum < .004 {
			return paint.Ink{}
		}
		return paint.Ink{R: uint8(red / sum), G: uint8(green / sum), B: uint8(blue / sum), A: min(sum, 1) * side * up}
	})
	return v
}

// orb is a drop of light that breathes, and swells with the voice.
func (l *light) orb(v *paint.Veil, k look, night bool) *paint.Veil {
	a, b, c := k.tones(night)
	white := paint.Ink{R: 255, G: 255, B: 255, A: 1}
	if night {
		white = paint.Mix(a, white, .3)
	}
	loud, busy, t := float32(l.loud), float32(l.busy), float32(math.Mod(l.t, 2000*math.Pi))
	breath, flare := float32(l.breath()), float32(l.flare)
	wild := .35 + 1.1*loud + .35*busy
	var ring [65]float32 // the voice goes outward from it
	for i := range ring {
		ring[i] = float32(l.past(.10 + float64(i)/64*.5))
	}
	var run [256]float32 // while it thinks, a light runs round it
	for i := range run {
		ago := float32(math.Mod(l.round*2-float64(i)/256+3, 1))
		run[i] = busy * max(fall(ago*4), ease(.86, 1, ago))
	}
	var far [256]float32 // how far it reaches in each direction
	for i := range far {
		at := float32(i) * 2 * math.Pi / 256
		far[i] = (.44 + .02*qsin(t*1.6) + .05*breath + .23*loud + .08*flare) * (1 + wild*(.050*qsin(2*at+t*1.3)+.042*qsin(3*at-t*1.9)+.022*qsin(5*at+t*2.6)))
	}
	v.Each(func(_ int, x, y float32) paint.Ink {
		x, y = x*2-1, y*2-1
		d := float32(math.Sqrt(float64(x*x + y*y)))
		if d > 1 {
			return paint.Ink{}
		}
		at := float32(math.Atan2(float64(y), float64(x)))*256/(2*math.Pi) + 256
		i := int(at)
		q := d / (far[i&255]*(1-at+float32(i)) + far[(i+1)&255]*(at-float32(i)))
		body := 1 - ease(.93, 1.05, q)
		around := (fall((q-1)*4.2)*(.30+.14*breath+.25*loud+.4*flare+.6*run[i&255]) + .42*ring[int(d*64)]*(1-busy)) * (1 - ease(.72, 1, d))
		// two slow streams of color inside it
		p := .5 + .5*qsin(x*2.6+t*.9+1.3*qsin(y*2.4-t*.8))
		m := .5 + .5*qsin(y*3.1-t*.7+1.1*qsin(x*2.1+t*.6))
		k := paint.Mix(paint.Mix(a, b, p), c, m*.65)
		k = paint.Mix(k, white, .42*fall(((x+.17)*(x+.17)+(y+.22)*(y+.22))*11)*body)
		k.A = body*(.86+.14*ease(.35, 1, q)) + around*(1-body)
		return k
	})
	return v
}

// rims finds out where the dots of the glow are, once for a screen.
func (l *light) rims(w, h int) {
	if of := image.Rect(0, 0, w, h); l.rimOf != of {
		l.rimOf, l.rim = of, [4][]spot{}
	}
}

// edge is light that comes in from all round the screen. Thinking, it runs round.
func (l *light) edge(v *paint.Veil, n int, k look, night bool, r image.Rectangle, w, h, u float32) *paint.Veil {
	if len(l.rim[n]) != len(v.Dots) {
		l.rim[n] = make([]spot, len(v.Dots))
		curve := 70 * u
		for i := range l.rim[n] {
			px := float32(r.Min.X) + float32(i%v.W)*float32(r.Dx()-1)/float32(v.W-1)
			py := float32(r.Min.Y) + float32(i/v.W)*float32(r.Dy()-1)/float32(v.H-1)
			ix, iy := min(px, w-1-px), min(py, h-1-py)
			d := min(ix, iy)
			if ix < curve && iy < curve { // round the corner
				d = curve - float32(math.Hypot(float64(curve-ix), float64(curve-iy)))
			}
			at := math.Atan2(float64(py-h/2)/float64(h), float64(px-w/2)/float64(w)) // round the middle
			l.rim[n][i] = spot{max(d, 0) / u, uint16(int(math.Round(at*1024/(2*math.Pi))) & 1023)}
		}
	}
	a, b, c := k.tones(night)
	busy, t := float32(l.busy), float32(math.Mod(l.t, 2000*math.Pi))
	breath, flare := float32(l.breath()), float32(l.flare)
	var ks [1024]paint.Ink
	var much, wide [1024]float32
	for i := range ks {
		at := float32(i) * 2 * math.Pi / 1024
		swell := .5 + .28*qsin(at*3+t*1.4) + .22*qsin(at*5-t*2.1)
		run := float32(math.Mod(l.round-float64(i)/1024+2, 1)) // how long ago the light ran past here
		// The voice comes in at the bottom and goes up both sides.
		loud := float32(.3*l.near + .8*l.past(math.Abs(math.Mod(float64(i)/1024-.25+1.5, 1)-.5)*.4))
		still := (.42 + .20*breath + .58*loud) * (.66 + .34*swell)
		much[i] = min(still*(1-busy)+(.20+.80*max(fall(run*3.6), ease(.93, 1, run)))*busy+.55*flare, 1)
		wide[i] = 18 + 10*breath + 50*loud*(.5+.5*swell) + 18*busy + 30*flare
		ks[i] = paint.Mix(paint.Mix(a, b, .5+.5*qsin(at*2-t*.9)), c, .5+.5*qsin(at+t*.6))
	}
	spots := l.rim[n]
	v.Each(func(i int, _, _ float32) paint.Ink {
		s := spots[i]
		if s.deep > 145 {
			return paint.Ink{}
		}
		k := ks[s.way]
		k.A = much[s.way] * (.95*fall(s.deep/wide[s.way]) + .55*fall(s.deep/5)) * (1 - ease(95, 145, s.deep))
		return k
	})
	return v
}
