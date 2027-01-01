package surface

import (
	"image"
	"image/color"
	"math"

	"golang.org/x/image/draw"
)

// Cameras: one large, the others beside it. The pictures come from the house a few at a time, only while
// they are looked at, and are kept nowhere.

type cameras struct {
	still
	e     Elem
	big   box
	small []box
	mask  *image.Alpha
	masks []*image.Alpha
}

func (l *look) addCameras(e Elem, b box) {
	if len(e.List) == 0 { // nothing to show
		return
	}
	u, n := l.u, len(e.List)
	whole := func(b box) box { return box{math.Round(b.x), math.Round(b.y), math.Round(b.w), math.Round(b.h)} }
	p := &cameras{still: still{b.rect()}, e: e}
	gap := 12 * u
	w := min(b.h*16/9, b.w)
	if n > 1 {
		w = min(w, b.w-120*u-gap)
	}
	p.big = whole(box{b.x, b.y, w, b.h})
	p.mask = mask(p.big.rect(), round(p.big, 16*u))
	if b.h > b.w {
		p.big, p.small = l.camerasUpright(e, b, whole)
		p.mask = mask(p.big.rect(), round(p.big, 16*u))
		for _, at := range p.small {
			p.masks = append(p.masks, mask(at.rect(), round(at, 12*u)))
		}
		l.addPictures(p)
		return
	}
	for i := range n {
		if n == 1 {
			break
		}
		h := (b.h - gap*float64(n-1)) / float64(n)
		at := whole(box{b.x + w + gap, b.y + float64(i)*(h+gap), b.w - w - gap, h})
		p.small, p.masks = append(p.small, at), append(p.masks, mask(at.rect(), round(at, 12*u)))
	}
	l.addPictures(p)
}

// SetFrame is a camera's newest picture. Large is the one that is looked at, or it is one of the small ones.
func (s *Surface) SetFrame(id string, large bool, m *image.RGBA) {
	if large {
		id += "+"
	}
	s.frames[id] = m
	s.frameNo[id]++
}

// Watching is what the page that is up wants pictures of, cameras and what plays, and how large.
func (s *Surface) Watching() map[string][3]int {
	if s.look == nil || s.look.page != s.page {
		return nil
	}
	out := map[string][3]int{}
	for _, p := range s.look.parts {
		if some, ok := p.(*sometime); ok && some.is(s) {
			for _, q := range some.parts {
				if m, ok := q.(*media); ok {
					m.watched(s, out)
				}
			}
		}
		if m, ok := p.(*media); ok {
			m.watched(s, out)
		}
		c, ok := p.(*cameras)
		if !ok {
			continue
		}
		if !s.wide {
			for i, row := range c.e.List {
				if i < len(c.small) {
					out[row.K] = [3]int{int(c.small[i].w), int(c.small[i].h), 0}
				}
			}
		}
		w, h := int(c.big.w), int(c.big.h)
		if s.wide {
			w, h = s.look.w, s.look.w*9/16
		}
		out[c.e.List[c.at(s)].K+"+"] = [3]int{w, h, 1}
	}
	if len(out) > 0 {
		return out
	}
	s.frames = map[string]*image.RGBA{} // off the page they are megabytes for nothing
	return nil
}

// watched adds the picture of what plays.
func (p *media) watched(s *Surface, to map[string][3]int) {
	if c, m := p.of(s); p.art.w > 0 && m.Art != "" && !c.gone {
		to[c.ID] = [3]int{int(p.art.w), int(p.art.h), 0}
	}
}

func (p *cameras) at(s *Surface) int { return min(s.cam, len(p.e.List)-1) }

// The pictures are parts of their own: they change at different times, and one is much work.
func (p *cameras) looks(*Surface) string      { return "" }
func (p *cameras) draw(*Surface, *image.RGBA) {}

// camera is one of its pictures: the large one, or one of the small ones.
type camera struct {
	still
	of    *cameras
	i     int
	large bool
}

func (c *camera) looks(s *Surface) string {
	p := c.of
	if s.wide {
		return "under the one over the whole glass"
	}
	if c.large {
		k := p.e.List[p.at(s)].K
		small := 0
		if s.frames[k+"+"] == nil {
			small = s.frameNo[k] // that stands in for it
		}
		return looks(p.at(s), s.frameNo[k+"+"], small)
	}
	return looks(s.frameNo[p.e.List[c.i].K], c.i == p.at(s))
}

func (c *camera) draw(s *Surface, on *image.RGBA) {
	switch p := c.of; {
	case s.wide:
	case c.large:
		p.one(s, on, p.at(s), true, p.big, p.mask)
	default:
		p.one(s, on, c.i, false, p.small[c.i], p.masks[c.i])
	}
}

func (l *look) addPictures(p *cameras) {
	l.add(p)
	l.add(&camera{still{p.big.rect()}, p, 0, true})
	for i, b := range p.small {
		l.add(&camera{still{b.rect()}, p, i, false})
	}
}

// picture fills b with a frame, or says that it is on its way.
func (s *Surface) picture(on *image.RGBA, id string, b box) bool {
	m := s.frames[id]
	if m == nil {
		return false
	}
	r := b.rect()
	if m.Rect.Dx() == r.Dx() && m.Rect.Dy() == r.Dy() {
		moved := *m
		moved.Rect = r
		copyRect(on, &moved, r)
	} else {
		draw.ApproxBiLinear.Scale(on, r, m, m.Rect, draw.Src, nil)
	}
	return true
}

func (p *cameras) one(s *Surface, on *image.RGBA, i int, large bool, b box, m *image.Alpha) {
	l, u, t, row := s.look, s.look.u, s.look.t, p.e.List[i]
	if !b.rect().Overlaps(on.Rect) {
		return
	}
	id, size, r := row.K, 19*u, 12*u
	if large {
		id, size, r = id+"+", 26*u, 16*u
	}
	there := s.picture(on, id, b) || large && s.picture(on, row.K, b)
	if !there {
		fill(on, b, round(b, 0), flat(t.slot, 1))
	}
	if !there && large {
		l.words.say(on, word{"Waiting for a picture", 28 * u, false, t.dim}, b.x+b.w/2, b.y+b.h/2, .5, b.rect())
	}
	text, size := l.words.fit(row.Name, size, b.w-24*u, true)
	chip := box{b.x + 6*u, b.y + b.h - size*1.4 - 6*u, l.words.width(text, size, true) + 16*u, size * 1.4}
	if large {
		chip = chip.move(8*u, -8*u)
	}
	fill(on, chip, round(chip, 8*u), flat(rgb{}, .6))
	l.words.say(on, word{text, size, true, rgb{255, 255, 255}}, chip.x+8*u, chip.y+chip.h/2, 0, b.rect())
	if !large && i == p.at(s) {
		fill(on, b, func(z pen, ox, oy float64) {
			round(b, r)(z, ox, oy)
			in := b.in(4 * u)
			hollow(in, r-4*u)(z, ox, oy)
		}, flat(t.hot, 1))
	}
	corners(on, l.base, m, int(math.Ceil(r)), b.rect())
}

// hollow is a rounded box drawn the other way round, so it cuts a hole in another.
func hollow(b box, r float64) path {
	return func(z pen, ox, oy float64) {
		mirror := turning{z, 0, -1, float32(b.x + b.w/2 - ox), 0}
		round(b, r)(flip{mirror}, ox, oy)
	}
}

// flip mirrors a path left to right about its middle.
type flip struct{ of turning }

func (p flip) x(x float32) float32             { return 2*p.of.x - x }
func (p flip) MoveTo(x, y float32)             { p.of.pen.MoveTo(p.x(x), y) }
func (p flip) LineTo(x, y float32)             { p.of.pen.LineTo(p.x(x), y) }
func (p flip) CubeTo(a, b, c, d, e, f float32) { p.of.pen.CubeTo(p.x(a), b, p.x(c), d, p.x(e), f) }
func (p flip) ClosePath()                      { p.of.pen.ClosePath() }

func (p *cameras) grab(s *Surface, x, y float64) *finger {
	if p.big.has(x, y) {
		return s.tapped(func() { s.wide = true })
	}
	for i, b := range p.small {
		if b.grow(6*s.look.u, 6*s.look.u, 6*s.look.u, 6*s.look.u).has(x, y) {
			return s.tapped(func() {
				if i != s.cam {
					s.cam = i
					delete(s.frames, p.e.List[i].K+"+")
				}
			})
		}
	}
	return nil
}

// wide is the camera that is looked at over the whole glass.
type wide struct {
	still
	of *cameras
}

func (l *look) addWide(Elem) {
	for _, p := range l.parts {
		if c, ok := p.(*cameras); ok {
			l.add(&wide{still{l.base.Rect}, c})
			return
		}
	}
}

func (p *wide) looks(s *Surface) string {
	if !s.wide {
		return ""
	}
	k := p.of.e.List[p.of.at(s)].K
	small := 0
	if s.frames[k+"+"] == nil {
		small = s.frameNo[k]
	}
	return looks(p.of.at(s), s.frameNo[k+"+"], small)
}

func (p *wide) draw(s *Surface, on *image.RGBA) {
	if !s.wide {
		return
	}
	l, u, row := s.look, s.look.u, p.of.e.List[p.of.at(s)]
	all := box{0, 0, float64(l.w), float64(l.h)}
	h := float64(l.w * 9 / 16)
	b := box{0, math.Round((all.h - h) / 2), all.w, h}
	black := &image.Uniform{color.Black}
	if !s.picture(on, row.K+"+", b) && !s.picture(on, row.K, b) {
		draw.Draw(on, all.rect(), black, image.Point{}, draw.Src)
	}
	if b.y > 0 {
		draw.Draw(on, box{0, 0, all.w, b.y}.rect(), black, image.Point{}, draw.Src)
		draw.Draw(on, box{0, b.y + h, all.w, all.h - b.y - h}.rect(), black, image.Point{}, draw.Src)
	}
	w := l.words.width(row.Name, 30*u, true) + 32*u
	chip := box{58 * u, all.h - 84*u, w, 48 * u}
	fill(on, chip, round(chip, 12*u), flat(rgb{}, .6))
	l.words.say(on, word{row.Name, 30 * u, true, rgb{255, 255, 255}}, chip.x+16*u, chip.y+24*u, 0, p.r)
}

func (p *wide) grab(s *Surface, _, _ float64) *finger {
	if !s.wide {
		return nil
	}
	return s.tapped(func() { s.wide = false })
}
